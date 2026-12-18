package control

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/install"
	"baker/internal/octez"
)

func TestStateDoesNotMixSources(t *testing.T) {
	c := testController(t)
	now := time.Now()
	c.samples.observeLocal(now.Add(-12*time.Second), 40)
	c.samples.observeLocal(now, 88)
	c.s.Node = octez.Status{ChainID: octez.ChainID, Level: 88, Peers: 1}
	c.samples.observeNetwork(now.Add(-12*time.Second), 98)
	c.samples.observeNetwork(now, 100)
	c.headTime = now
	c.s.Metrics = Metrics{NodeBytes: 2345, Source: "test.invalid"}
	got := c.Read().Metrics
	if got.NetworkLevel != 100 || got.Progress != 88 || got.Speed != 4 || got.ETA != 4 || got.Source != "test.invalid" || got.NodeBytes != 2345 || got.Remaining != 12 {
		t.Fatal(got)
	}
	c.s.Node.Peers = 0
	if got = c.Read().Metrics; got.ETA != -1 {
		t.Fatal(got)
	}
	c.headTime = now.Add(-65 * time.Second)
	if got = c.Read().Metrics; got.NetworkLevel != -1 || got.Speed != 4 || got.Progress != -1 || got.ETA != -1 || got.NodeBytes != 2345 || got.Source != "" {
		t.Fatal(got)
	}
	c.wakeLocked()
	if got = c.Read().Metrics; got.Speed != -1 || got.Progress != -1 || got.NodeBytes != 2345 {
		t.Fatal(got)
	}
}

func TestUsageTracksActiveFolder(t *testing.T) {
	c := testController(t)
	folder := nodeDir(c.s.Config)
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "data"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	c.spawn(c.monitorStorage)
	for deadline := time.Now().Add(3 * time.Second); c.Read().Metrics.NodeBytes < 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if c.Read().Metrics.NodeBytes <= 0 {
		t.Fatal("не учтены данные узла")
	}
	if err := c.Choose(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(3 * time.Second); c.Read().Metrics.NodeBytes < 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if c.Read().Metrics.NodeBytes != 0 {
		t.Fatal("показан размер прежней папки")
	}
}

func TestSwitchFromGenesisNeedsConfirmation(t *testing.T) {
	c := authorizedNode(t)
	old := nodeDir(c.s.Config)
	if err := os.MkdirAll(filepath.Join(old, "store"), 0700); err != nil {
		t.Fatal(err)
	}
	var downloaded, stopped atomic.Bool
	c.run = func(ctx context.Context, _ string, dir string, _ int, _ func(string)) error {
		if dir != old {
			return errors.New("путь изменился до импорта")
		}
		<-ctx.Done()
		stopped.Store(true)
		return nil
	}
	c.probe = func(context.Context, int) (octez.Status, error) {
		return octez.Status{ChainID: octez.ChainID, Level: 0, Peers: 17}, nil
	}
	c.planSnapshot = func(context.Context) (install.Plan, error) {
		if !stopped.Load() {
			return install.Plan{}, errors.New("узел ещё работает")
		}
		return install.Plan{Title: "test", Size: 50, Hash: octez.Genesis}, nil
	}
	c.fetchSnapshot = func(context.Context, install.Plan, string, func(int64)) error {
		downloaded.Store(true)
		return errors.New("загрузка не подтверждена")
	}
	if err := c.Do("start", ""); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, c, "sync")
	if err := c.Do("switchSnapshot", ""); err != nil {
		t.Fatal(err)
	}
	state := waitPhase(t, c, "idle")
	if state.Offer == nil || state.Offer.Kind != "planSnapshot" || state.Offer.Size != 50 || state.Fresh || state.Config.Resume || state.Task != "" || state.Metrics.Speed != -1 || downloaded.Load() {
		t.Fatal("нет подтверждения или преждевременная загрузка")
	}
	if err := c.Do("cancelOffer", ""); err != nil {
		t.Fatal(err)
	}
	if err := c.Do("confirm", "planSnapshot"); err == nil || downloaded.Load() {
		t.Fatal("принято устаревшее согласие")
	}
	if _, err := os.Stat(filepath.Join(old, "store")); err != nil {
		t.Fatal(err)
	}
}

func TestSwitchGuardsAndSnapshotPolicy(t *testing.T) {
	c := testController(t)
	c.s.Offer = &Offer{Kind: "planSnapshot", Size: 100}
	if err := c.Do("confirm", "planSnapshot"); err == nil {
		t.Fatal("не выбран режим питания")
	}
	c.s.Task = "node"
	c.s.Phase = "sync"
	c.stop = func() { t.Error("нельзя прерывать работающий узел") }
	for _, st := range []octez.Status{{}, {Level: 1, ChainID: octez.ChainID}, {Level: 0, ChainID: "foreign"}, {Level: 0, ChainID: octez.ChainID, Synced: true}} {
		c.s.Node = st
		if c.Do("switchSnapshot", "") == nil || c.snapshotAfterStop {
			t.Fatal(st)
		}
	}
	c.stop = nil
}

func TestRejectInvalidFolderOnRestart(t *testing.T) {
	c := testController(t)
	cfg := c.s.Config
	cfg.NodeFolder = "../other"
	if err := c.save(cfg); err != nil {
		t.Fatal(err)
	}
	if again, err := New(c.home); err == nil {
		again.Close()
		t.Fatal("ошибка имени папки пропущена")
	}
}
