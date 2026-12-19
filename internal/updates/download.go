package updates

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

func (r Release) validPackage() bool {
	_, ok := feedVersion(r.Version)
	return ok && r.Name != "" && r.Name == feedPackage(r.Version, runtime.GOOS, runtime.GOARCH) &&
		r.Size > 0 && r.Size <= maxPackageSize && feedHash.MatchString(r.SHA256)
}

func feedRoot(dir string) (*os.Root, error) {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return nil, ErrDisk
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, ErrDisk
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, ErrDisk
	}
	info, err := root.Stat(".")
	if err != nil || !os.SameFile(st, info) {
		root.Close()
		return nil, ErrDisk
	}
	return root, nil
}

// Verify повторно проверяет фактический файл непосредственно перед установкой.
func Verify(path string, r Release) error {
	if !r.validPackage() || filepath.Clean(path) != path || filepath.Base(path) != r.Name {
		return ErrIntegrity
	}
	root, err := feedRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(r.Name)
	if err != nil || !info.Mode().IsRegular() || info.Size() != r.Size ||
		info.Mode()&^os.FileMode(0600) != 0 || info.Sys().(*syscall.Stat_t).Nlink != 1 ||
		info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return ErrIntegrity
	}
	f, err := root.OpenFile(r.Name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return ErrDisk
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(info, st) {
		return ErrIntegrity
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, r.Size+1))
	if err != nil {
		return ErrDisk
	}
	now, err := os.Lstat(path)
	if err != nil || !os.SameFile(now, info) || now.Mode() != info.Mode() || now.Size() != r.Size ||
		!now.ModTime().Equal(info.ModTime()) || now.Sys().(*syscall.Stat_t).Nlink != 1 ||
		n != r.Size || hex.EncodeToString(h.Sum(nil)) != r.SHA256 {
		return ErrIntegrity
	}
	return nil
}

// Сначала сверяем сам SHA256SUMS.txt с digest из API, затем единственную
// запись выбранного пакета с его отдельным digest. Оба источника — GitHub.
func (r Release) verifySums(data []byte) bool {
	found := false
	for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		hash, name, ok := strings.Cut(line, "  ")
		if !ok || !feedHash.MatchString(hash) || name == "" || strings.ContainsAny(name, " \t/\\\r") {
			return false
		}
		if name == r.Name {
			if found || hash != r.SHA256 {
				return false
			}
			found = true
		}
	}
	return found
}

func feedReceive(ctx context.Context, client *http.Client, target string, size int64, digest string, dst io.Writer, progress func(int64)) error {
	resp, err := feedGet(ctx, client, target)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.ContentLength >= 0 && resp.ContentLength != size {
		return ErrIntegrity
	}
	body := io.LimitReader(resp.Body, size+1)
	h := sha256.New()
	buf := make([]byte, 64<<10)
	var done, last int64
	for {
		n, err := body.Read(buf)
		if ctx.Err() != nil {
			return feedFailure(ctx)
		}
		done += int64(n)
		if done > size {
			return ErrIntegrity
		}
		if n > 0 {
			if written, e := dst.Write(buf[:n]); e != nil || written != n {
				return ErrDisk
			}
			h.Write(buf[:n])
			if progress != nil && done < size && done-last >= 256<<10 {
				progress(done)
				last = done
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return feedFailure(ctx)
		}
	}
	if done != size || hex.EncodeToString(h.Sum(nil)) != digest {
		return ErrIntegrity
	}
	return nil
}

// Download публикует полностью проверенный пакет в закрытом каталоге.
// Ранее загруженный файл можно использовать только после повторной проверки.
func Download(ctx context.Context, r Release, dir string, progress func(done int64)) (string, error) {
	return feedDownload(ctx, feedClient, r, dir, progress)
}

func feedDownload(ctx context.Context, client *http.Client, r Release, dir string, progress func(int64)) (string, error) {
	if !r.validPackage() || !feedHash.MatchString(r.sumsHash) || r.sumsSize <= 0 || r.sumsSize > maxSumsSize {
		return "", ErrIntegrity
	}
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return "", ErrDisk
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	base := feedBase + r.Version + "/"
	var sums bytes.Buffer
	if err := feedReceive(ctx, client, base+feedSums, r.sumsSize, r.sumsHash, &sums, nil); err != nil {
		return "", err
	}
	if !r.verifySums(sums.Bytes()) {
		return "", ErrIntegrity
	}

	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", ErrDisk
	}
	root, err := feedRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	path := filepath.Join(dir, r.Name)
	_, err = root.Lstat(r.Name)
	cached := err == nil
	if errors.Is(err, os.ErrNotExist) {
		temporary := ".download-" + rand.Text()
		f, e := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return "", ErrDisk
		}
		defer func() {
			if temporary != "" {
				root.Remove(temporary)
			}
		}()
		e = feedReceive(ctx, client, base+r.Name, r.Size, r.SHA256, f, progress)
		if e != nil {
			f.Close()
			return "", e
		}
		if syncErr, closeErr := f.Sync(), f.Close(); syncErr != nil || closeErr != nil {
			return "", ErrDisk
		}
		if ctx.Err() != nil {
			return "", feedFailure(ctx)
		}
		if markDownloaded(filepath.Join(dir, temporary)) != nil {
			return "", ErrDisk
		}
		if ctx.Err() != nil {
			return "", feedFailure(ctx)
		}
		// В отличие от rename, Link не заменит файл, созданный параллельно.
		if root.Link(temporary, r.Name) != nil || root.Remove(temporary) != nil {
			return "", ErrDisk
		}
		temporary = ""
	} else if err != nil {
		return "", ErrDisk
	}
	if err := Verify(path, r); err != nil {
		return "", err
	}
	if ctx.Err() != nil {
		return "", feedFailure(ctx)
	}
	if cached && markDownloaded(path) != nil {
		return "", ErrDisk
	}
	if progress != nil {
		progress(r.Size)
	}
	return path, nil
}
