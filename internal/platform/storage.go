package platform

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

// NodeUsage возвращает байты на диске, включая блоки каталогов.
// Сканирование не читает содержимое файлов. Во время записи оценка может меняться.
func NodeUsage(ctx context.Context, nodeDir string) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if nodeDir == "" {
		return 0, nil
	}
	dir := filepath.Clean(nodeDir)
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return 0, nil
	}
	if !info.IsDir() {
		return 0, &os.PathError{Op: "stat", Path: dir, Err: syscall.ENOTDIR}
	}
	s := usageScan{seen: make(map[inode]struct{})}
	if err := s.walk(ctx, dir, info); err != nil {
		return 0, err
	}
	return s.bytes, nil
}

type inode struct{ dev, ino uint64 }

type usageScan struct {
	seen  map[inode]struct{}
	bytes int64
}

func (s *usageScan) count(info os.FileInfo) bool {
	stat := info.Sys().(*syscall.Stat_t)
	// Обычные файлы с единственным именем не занимают место в таблице обхода.
	if info.IsDir() || stat.Nlink > 1 {
		key := inode{uint64(stat.Dev), uint64(stat.Ino)}
		if _, ok := s.seen[key]; ok {
			return false
		}
		s.seen[key] = struct{}{}
	}
	// В Linux и macOS st_blocks измеряется в единицах по 512 байт, включая sparse-файлы.
	s.bytes += stat.Blocks * 512
	return true
}

func (s *usageScan) walk(ctx context.Context, path string, expected os.FileInfo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.ELOOP) {
		// Octez мог удалить или заменить каталог после чтения его родителя.
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(info, expected) || !s.count(info) {
		return nil
	}

	// Читаем метаданные небольшими порциями без сортировки и параллельных запросов.
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := f.Readdir(128)
		for _, entry := range entries {
			switch {
			case entry.IsDir():
				if e := s.walk(ctx, filepath.Join(path, entry.Name()), entry); e != nil {
					return e
				}
			case entry.Mode().IsRegular():
				s.count(entry)
			}
		}
		if err == io.EOF || errors.Is(err, os.ErrNotExist) {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		runtime.Gosched()
	}
}
