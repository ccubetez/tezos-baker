package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// ErrManual означает, что заменять файлы автоматически в этой среде нельзя.
var ErrManual = errors.New("manual installation required")

// Apply вызывается после подтверждения пользователем и остановки служб.
// Возврат nil не запускает обновлённый файл в обход диспетчера приложений ОС.
func Apply(ctx context.Context, path string, r Release) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := Verify(path, r); err != nil {
		return err
	}
	if err := markDownloaded(path); err != nil {
		return ErrDisk
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return ErrIntegrity
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() != r.Size {
		return ErrIntegrity
	}
	// Для распаковки и установки берём одни и те же проверенные байты.
	// Во время запроса разрешения в ОС путь загрузки мог измениться.
	data, err := io.ReadAll(io.LimitReader(file, r.Size+1))
	sum := sha256.Sum256(data)
	if err != nil || int64(len(data)) != r.Size || hex.EncodeToString(sum[:]) != r.SHA256 {
		return ErrIntegrity
	}
	exe, err := os.Executable()
	if err != nil {
		return ErrManual
	}
	return applySystem(ctx, exe, data, r)
}

// Reveal показывает место загрузки. Установщик при этом не запускается.
func Reveal(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return ErrIntegrity
	}
	if st, err := os.Lstat(path); err != nil || !st.Mode().IsRegular() {
		return ErrIntegrity
	}
	if err := markDownloaded(path); err != nil {
		return ErrDisk
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/xdg-open", filepath.Dir(path))
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "/usr/bin/open", "-R", path)
	}
	if cmd.Run() != nil {
		return ErrManual
	}
	return nil
}
