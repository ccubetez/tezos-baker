package install

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"baker/internal/octez"
)

// Большая загрузка возможна только при явном выборе размера.
func TestSnapshotImport(t *testing.T) {
	if os.Getenv("BAKER_TEST_SNAPSHOT") != "1" {
		t.Skip("Нужен BAKER_TEST_SNAPSHOT=1. Загрузка до 1.5 ГБ во временный каталог.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	exe, version, err := octez.Detect(os.Getenv("BAKER_TEST_BIN"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := PlanSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p.Size > 1500000000 {
		t.Fatal("Снимок превышает лимит загрузки")
	}
	t.Log(version, p.Title, p.Hash, p.Size)
	dir := t.TempDir()
	path := filepath.Join(dir, "rolling")
	next := int64(100000000)
	if err := FetchSnapshot(ctx, p, path, func(n int64) {
		if n >= next || n == p.Size {
			t.Log(n)
			next += 100000000
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := octez.Import(ctx, exe, filepath.Join(dir, "node"), path, p.Hash, func(s string) { t.Log(s) }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "node", "store")); err != nil {
		t.Fatal(err)
	}
}
