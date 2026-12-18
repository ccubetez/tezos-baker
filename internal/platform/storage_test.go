package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func allocated(t *testing.T, paths ...string) int64 {
	t.Helper()
	var size int64
	for _, path := range paths {
		var stat syscall.Stat_t
		if err := syscall.Lstat(path, &stat); err != nil {
			t.Fatal(err)
		}
		size += stat.Blocks * 512
	}
	return size
}

func TestNodeUsageSparseAndLinks(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "node")
	store := filepath.Join(dir, "store")
	if err := os.MkdirAll(store, 0700); err != nil {
		t.Fatal(err)
	}

	sparse := filepath.Join(store, "blocks")
	f, err := os.Create(sparse)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("test"), 32<<20); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(sparse, filepath.Join(dir, "copy")); err != nil {
		t.Fatal(err)
	}

	other := filepath.Join(root, "other")
	if err := os.Mkdir(other, 0700); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(other, "data")
	if err := os.WriteFile(external, make([]byte, 8192), 0600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"loop": dir, "outside": other, "file": external, "missing": filepath.Join(root, "absent")} {
		if err := os.Symlink(target, filepath.Join(store, name)); err != nil {
			t.Fatal(err)
		}
	}

	got, err := NodeUsage(t.Context(), dir)
	want := allocated(t, dir, store, sparse)
	if err != nil || got != want {
		t.Fatalf("на диске %d байт, получили %d, ошибка %v", want, got, err)
	}
	for _, path := range []string{"", filepath.Join(root, "absent"), filepath.Join(store, "outside") + "/"} {
		if n, err := NodeUsage(t.Context(), path); n != 0 || err != nil {
			t.Errorf("путь %q: получили %d, ошибка %v", path, n, err)
		}
	}
	if n, err := NodeUsage(t.Context(), sparse); n != 0 || !errors.Is(err, syscall.ENOTDIR) {
		t.Fatalf("обычный файл вместо каталога: %d %v", n, err)
	}
}

func TestNodeUsageBatches(t *testing.T) {
	dir := t.TempDir()
	var want int64
	for i := range 300 {
		path := filepath.Join(dir, fmt.Sprint(i))
		if err := os.WriteFile(path, []byte("blocks"), 0600); err != nil {
			t.Fatal(err)
		}
		want += allocated(t, path)
	}
	want += allocated(t, dir)
	if got, err := NodeUsage(t.Context(), dir); err != nil || got != want {
		t.Fatalf("ожидали %d, получили %d, ошибка %v", want, got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := NodeUsage(ctx, dir); got != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("отмена: %d %v", got, err)
	}
}

func TestNodeUsageDirectoryRotation(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "old")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	before, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, filepath.Join(root, "retired")); err != nil {
		t.Fatal(err)
	}
	// Имитация смены каталога после получения его метаданных.
	check := func() {
		t.Helper()
		s := usageScan{seen: make(map[inode]struct{})}
		if err := s.walk(t.Context(), dir, before); err != nil || s.bytes != 0 {
			t.Fatalf("исчезнувшая папка: %d %v", s.bytes, err)
		}
	}
	check()
	if err := os.Symlink(root, dir); err != nil {
		t.Fatal(err)
	}
	check()
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	check()
}
