// Package install загружает файлы только после подтверждения плана контроллером.
package install

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Plan хранится в памяти контроллера. Из интерфейса принимается только согласие.
type Plan struct {
	Size      int64
	Title     string
	Hash      string
	level     int64
	etag, crc string
	networkID string
}

type asset struct {
	url  string
	size int64
	sha  string
}

func redirects(req *http.Request, via []*http.Request) error {
	// RPC для проверки блока не должен перенаправлять запросы на хост снимка.
	if len(via) > 0 && strings.Contains(via[0].URL.Path, "/chains/main/") {
		return http.ErrUseLastResponse
	}
	if len(via) > 4 || req.URL.Scheme != "https" || req.URL.User != nil {
		return errors.New("переадресация отклонена")
	}
	switch req.URL.Host {
	case "release-assets.githubusercontent.com", "objects.githubusercontent.com",
		"storage.googleapis.com", "gitlab.com", "github.com", "octez.tezos.com",
		"snapshots.tzinit.org", "snapshots.eu.tzinit.org", "snapshots.us.tzinit.org",
		"snapshots.asia.tzinit.org", "packages.nomadic-labs.com", "download.z.cash":
		return nil
	}
	return errors.New("источник загрузки не подтверждён")
}

var client = &http.Client{Timeout: 2 * time.Hour, CheckRedirect: redirects}

func request(ctx context.Context, method, url, etag string, offset int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if etag != "" {
		req.Header.Set("If-Match", etag)
	}
	code := http.StatusOK
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		code = http.StatusPartialContent
	}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("не удалось связаться с %s, проверьте подключение", req.URL.Hostname())
	}
	if res.StatusCode != code {
		res.Body.Close()
		return nil, fmt.Errorf("%s вернул HTTP %d. Обновите сведения о загрузке", req.URL.Hostname(), res.StatusCode)
	}
	return res, nil
}

type meter struct {
	n, last  int64
	progress func(int64)
}

func (m *meter) Write(buf []byte) (int, error) {
	m.n += int64(len(buf))
	if m.n-m.last >= 256*1024 {
		m.report()
	}
	return len(buf), nil
}
func (m *meter) report() {
	m.last = m.n
	if m.progress != nil {
		m.progress(m.n)
	}
}

// Сервер может обновить rolling в промежутке между HEAD и GET.
func download(ctx context.Context, a asset, path, etag, crc string, m *meter) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	sha := sha256.New()
	check := crc32.New(crc32.MakeTable(crc32.Castagnoli))
	n, err := receive(ctx, a, etag, io.MultiWriter(f, sha, check, m))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n != a.size || (a.sha != "" && hex.EncodeToString(sha.Sum(nil)) != a.sha) ||
		(crc != "" && base64.StdEncoding.EncodeToString(check.Sum(nil)) != crc) {
		return errors.New("размер или контрольная сумма не совпадают. Файл отклонён")
	}
	m.report()
	return ctx.Err()
}

// Разрешаем дозагрузить только ту же версию снимка, которую одобрил пользователь.
// При смене ETag или игнорировании Range никогда не склеиваем два разных файла.
func receive(ctx context.Context, a asset, etag string, dest io.Writer) (int64, error) {
	var offset int64
	for attempt := 0; attempt < 3; attempt++ {
		res, err := request(ctx, http.MethodGet, a.url, etag, offset)
		if err != nil {
			return offset, err
		}
		remain := a.size - offset
		if remain <= 0 || (res.ContentLength >= 0 && res.ContentLength != remain) ||
			(etag != "" && res.Header.Get("ETag") != etag) ||
			(offset > 0 && res.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", offset, a.size-1, a.size)) {
			res.Body.Close()
			return offset, errors.New("файл на сервере изменился. Обновите сведения о загрузке")
		}
		n, readErr := io.Copy(dest, io.LimitReader(res.Body, remain+1))
		res.Body.Close()
		if ctx.Err() != nil {
			return offset, ctx.Err()
		}
		offset += n
		if readErr == nil && offset == a.size {
			return offset, nil
		}
		var local *os.PathError
		if offset >= a.size || etag == "" || n == 0 || errors.As(readErr, &local) {
			break
		}
	}
	return offset, errors.New("передача прервана. Проверьте сеть и свободное место")
}

func tempDir(folder string) (string, error) {
	if err := os.MkdirAll(folder, 0700); err != nil {
		return "", err
	}
	st, err := os.Lstat(folder)
	if err != nil || !st.IsDir() {
		return "", errors.New("для установки нужна отдельная папка приложения")
	}
	return os.MkdirTemp(folder, ".download-")
}

// Не перезаписываем существующие файлы даже при одновременных запусках.
func publish(src, dest string) error {
	if err := os.Link(src, dest); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("файл %s уже существует. Проверьте установку", filepath.Base(dest))
		}
		return err
	}
	return nil
}

func crcHeader(h http.Header) string {
	for _, line := range h.Values("X-Goog-Hash") {
		for _, part := range strings.Split(line, ",") {
			if data, ok := strings.CutPrefix(strings.TrimSpace(part), "crc32c="); ok {
				return data
			}
		}
	}
	return ""
}
