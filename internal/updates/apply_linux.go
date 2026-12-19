package updates

import (
	"archive/tar"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func markDownloaded(path string) error { return nil }

// Один запечатанный файл для проверки и dpkg. Подмена исходного .deb во время
// диалога авторизации не меняет байты, которые получит пакетный менеджер.
func sealedPackage(data []byte) (*os.File, error) {
	fd, err := unix.MemfdCreate("tezos-baker.deb", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return nil, ErrManual
	}
	f := os.NewFile(uintptr(fd), "tezos-baker.deb")
	if _, err = f.Write(data); err != nil {
		f.Close()
		return nil, ErrDisk
	}
	const seals = unix.F_SEAL_WRITE | unix.F_SEAL_GROW | unix.F_SEAL_SHRINK | unix.F_SEAL_SEAL
	if _, err = unix.FcntlInt(f.Fd(), unix.F_ADD_SEALS, seals); err != nil {
		f.Close()
		return nil, ErrManual
	}
	return f, nil
}

func debCmd(ctx context.Context, exe string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, "/usr/bin/"+exe, args...)
	c.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C"}
	return c
}

func debStatus(ctx context.Context) string {
	out, err := debCmd(ctx, "dpkg-query", "-W", "-f=${Status} ${Version} ${Architecture}", "tezos-baker").Output()
	parts := strings.Fields(string(out))
	if err != nil || len(parts) != 5 || strings.Join(parts[:3], " ") != "install ok installed" || parts[4] != runtime.GOARCH {
		return ""
	}
	return parts[3]
}

// Принимаем только структуру scripts/package.py, без скриптов установки,
// дополнительных файлов, ссылок и особых прав.
func debTar(reader io.Reader, control bool) bool {
	const program = "./usr/bin/tezos-baker"
	files := map[string]bool{
		program: true, "./usr/share/applications/tezos-baker.desktop": true,
		"./usr/share/doc/tezos-baker/copyright":                  true,
		"./usr/share/icons/hicolor/512x512/apps/tezos-baker.png": true,
	}
	if control {
		files = map[string]bool{"./control": true}
	}
	dirs := map[string]bool{}
	for file := range files {
		for i, c := range file {
			if c == '/' {
				dirs[file[:i+1]] = true
			}
		}
	}
	tr := tar.NewReader(io.LimitReader(reader, 128<<20))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return len(files) == 0
		}
		if err != nil || h.Uid != 0 || h.Gid != 0 || h.Linkname != "" || len(h.PAXRecords) > 0 {
			return false
		}
		if h.Typeflag == tar.TypeDir {
			if !dirs[h.Name] || h.Mode != 0755 || h.Size != 0 {
				return false
			}
			delete(dirs, h.Name)
			continue
		}
		if h.Typeflag != tar.TypeReg || h.Size <= 0 || !files[h.Name] {
			return false
		}
		delete(files, h.Name)
		if h.Name == program {
			var hdr [20]byte
			machine := uint16(62)
			if runtime.GOARCH == "arm64" {
				machine = 183
			}
			if h.Mode != 0755 || h.Size > 96<<20 {
				return false
			}
			if _, err := io.ReadFull(tr, hdr[:]); err != nil || string(hdr[:6]) != "\x7fELF\x02\x01" || binary.LittleEndian.Uint16(hdr[18:]) != machine {
				return false
			}
		} else if h.Mode != 0644 || h.Size > 8<<20 {
			return false
		}
	}
}

func checkDeb(ctx context.Context, path string, version string) error {
	out, err := debCmd(ctx, "dpkg-deb", "--showformat=${Package} ${Version} ${Architecture}", "--show", path).Output()
	if err != nil || string(out) != "tezos-baker "+version+" "+runtime.GOARCH {
		return ErrIntegrity
	}
	for _, flag := range []string{"--ctrl-tarfile", "--fsys-tarfile"} {
		cmd := debCmd(ctx, "dpkg-deb", flag, path)
		rd, err := cmd.StdoutPipe()
		if err != nil || cmd.Start() != nil {
			return ErrManual
		}
		ok := debTar(rd, flag == "--ctrl-tarfile")
		if ok {
			// tar может завершиться до конца нулевого выравнивания.
			_, err = io.CopyN(io.Discard, rd, 64<<10)
			ok = err == io.EOF
		}
		rd.Close()
		if err := cmd.Wait(); err != nil || !ok {
			return ErrIntegrity
		}
	}
	return nil
}

func applySystem(ctx context.Context, exe string, data []byte, r Release) error {
	if exe != "/usr/bin/tezos-baker" || os.Geteuid() == 0 {
		return ErrManual
	}
	check, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	old := debStatus(check)
	if old == "" {
		return ErrManual
	}
	if !upgradeFrom(old, r.Version) {
		return ErrIntegrity
	}
	f, err := sealedPackage(data)
	if err != nil {
		return err
	}
	defer f.Close()
	path := fmt.Sprintf("/proc/%d/fd/%d", os.Getpid(), f.Fd())
	if err := checkDeb(check, path, r.Version); err != nil {
		return err
	}
	if err := check.Err(); err != nil {
		return err
	}
	// Запрос прав показывает только polkit. После подтверждения не прерываем
	// пакетный менеджер посреди транзакции при закрытии приложения.
	cmd := exec.Command("/usr/bin/pkexec", "--disable-internal-agent", "/usr/bin/dpkg", "--refuse-downgrade", "--skip-same-version", "--install", path)
	if cmd.Run() != nil {
		if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 126 {
			return context.Canceled
		}
		return ErrManual
	}
	post, done := context.WithTimeout(context.Background(), 15*time.Second)
	defer done()
	if debStatus(post) != r.Version {
		return ErrManual
	}
	return nil
}
