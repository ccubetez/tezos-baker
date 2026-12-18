package install

import (
	"context"
	"os"
	"testing"
)

// Живая проверка запускается отдельно. Тело снимка не загружается.
func TestLivePlan(t *testing.T) {
	if os.Getenv("OCTEZ_LIVE_PLAN") != "1" {
		t.Skip("укажите OCTEZ_LIVE_PLAN=1 для проверки метаданных снимка")
	}
	p, err := PlanSnapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Log(p.Title, p.Hash, p.Size)
}

func TestLiveInstall(t *testing.T) {
	if os.Getenv("OCTEZ_LIVE_INSTALL") != "1" {
		t.Skip("укажите OCTEZ_LIVE_INSTALL=1 для загрузки проверенной версии Octez и параметров Sapling")
	}
	p, err := PlanNode(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Log(p.Title, p.Size)
	var n int64
	if err := InstallNode(context.Background(), p, t.TempDir(), func(now int64) { n = now }); err != nil {
		t.Fatal(err)
	}
	if n != p.Size {
		t.Fatalf("скачано %d из %d", n, p.Size)
	}
}

func TestLiveInstallServices(t *testing.T) {
	if os.Getenv("OCTEZ_LIVE_SERVICES") != "1" {
		t.Skip("укажите OCTEZ_LIVE_SERVICES=1 для загрузки сервисов Octez")
	}
	p, err := PlanServices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Log(p.Title, p.Size)
	var n int64
	if err := InstallServices(context.Background(), p, t.TempDir(), func(now int64) { n = now }); err != nil {
		t.Fatal(err)
	}
	if n != p.Size {
		t.Fatalf("скачано %d из %d", n, p.Size)
	}
}
