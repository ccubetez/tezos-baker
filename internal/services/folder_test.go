package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRunNodeFolder(t *testing.T) {
	root := t.TempDir()
	baker := filepath.Join(root, "baker")
	run := func(path string) error {
		return Run(context.Background(), "", baker, path, "", "", "pass", 18732, 18733, nil)
	}
	// Неверные ключи завершают проверку до RPC и запуска дочерних процессов.
	for _, name := range []string{"node", "node-snapshot-887721"} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := run(dir); err == nil || err.Error() == "Неверные параметры запуска бейкера" {
			t.Errorf("ошибка проверки %q: %v", dir, err)
		}
	}
	for _, path := range []string{root + "/node-snapshot-a", root + "/other/node", root + "/../node", root + "/node-snapshot-55/", root + "/tmp/../node", root + "/baker"} {
		if err := run(path); err == nil || err.Error() != "Неверные параметры запуска бейкера" {
			t.Errorf("недопустимая папка %q: %v", path, err)
		}
	}
	link := filepath.Join(root, "node-snapshot-1")
	if err := os.Symlink(filepath.Join(root, "node"), link); err != nil {
		t.Fatal(err)
	}
	if err := run(link); err != errState {
		t.Fatalf("не заблокирована ссылка: %v", err)
	}
}
