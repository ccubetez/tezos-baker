package control

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/install"
	"baker/internal/updates"
)

func updateFixture(t *testing.T) *Controller {
	t.Helper()
	c := testController(t)
	c.InitUpdates("0.2.6")
	if err := c.Do("wizard", "dashboard"); err != nil {
		t.Fatal(err)
	}
	c.updates.check = func(ctx context.Context, current string, preview bool) (updates.Release, error) {
		if current != "0.2.6" {
			t.Error(current)
		}
		return updates.Release{Version: "0.2.7", Name: "example.deb", SHA256: strings.Repeat("a", 64), Size: 12, Preview: preview}, nil
	}
	c.updates.download = func(ctx context.Context, r updates.Release, dir string, progress func(int64)) (string, error) {
		progress(r.Size)
		return filepath.Join(dir, r.Name), nil
	}
	c.updates.upgrade = func(context.Context, string, bool, func(int64, int64)) error {
		t.Error("незапрошенная установка Octez")
		return install.ErrUnsafeBin
	}
	c.updates.apply = func(context.Context, string, updates.Release) error {
		t.Error("незапрошенная установка приложения")
		return updates.ErrManual
	}
	return c
}

func updateAction(t *testing.T, c *Controller, cmd, value string) UpdateState {
	t.Helper()
	if err := c.Do(cmd, value); err != nil {
		t.Fatal(cmd, err)
	}
	c.wg.Wait()
	return c.Read().Updates
}

func TestUpdatesOptInAndChannel(t *testing.T) {
	c := updateFixture(t)
	v := c.Read().Updates
	if v.Automatic || v.Daily || v.Download || v.Previews || v.Octez != "available" || v.Installed != "26.0" || v.Target != install.OctezVersion || v.Block != "" {
		t.Fatal(v)
	}
	c.scheduleUpdateLocked(time.Now())
	if v != c.Read().Updates || c.Do("updateDownload", "on") == nil || c.Do("updateDaily", "yes") == nil {
		t.Fatal("неявное согласие")
	}
	v = updateAction(t, c, "updateDaily", "on")
	if !v.Daily || v.Ready || v.Latest != "0.2.7" || v.Checked == 0 || v.Nonce == "" || v.Error != "" {
		t.Fatal(v)
	}
	v = updateAction(t, c, "updateDownload", "on")
	if !v.Ready || v.Restart || v.Preview || v.Total != 12 || v.Done != v.Total {
		t.Fatal(v)
	}
	approval := v.Nonce
	v = updateAction(t, c, "updatePreviews", "on")
	if !v.Ready || !v.Preview || v.Nonce == approval || c.Do("updateApply", approval) == nil {
		t.Fatal(v)
	}
	v = updateAction(t, c, "updatePreviews", "off")
	if !v.Ready || v.Preview || v.Previews {
		t.Fatal(v)
	}
	v = updateAction(t, c, "updateDaily", "off")
	if v.Daily || v.Download {
		t.Fatal(v)
	}
	c.InitUpdates("0.2.6")
	b, _ := json.Marshal(c.Read().Updates)
	if strings.Contains(string(b), c.home) || strings.Contains(string(b), "example.deb") || !strings.Contains(string(b), `"Daily":false`) || c.Read().Updates.Ready {
		t.Fatal(string(b))
	}
}

// Версия 1.0.0 опубликована между фоновой загрузкой 0.3.3 и установкой.
// Согласие на установку старого пакета нельзя переносить на новую версию.
func TestUpdatesStableSupersedesDownloadedPreview(t *testing.T) {
	c := updateFixture(t)
	c.updates.view.Current = "0.3.2"
	preview := updates.Release{Version: "0.3.3", Name: "preview.deb", Preview: true, Size: 10}
	stable := updates.Release{Version: "1.0.0", Name: "stable.deb", Size: 12}
	published := false
	c.updates.check = func(_ context.Context, current string, includePreviews bool) (updates.Release, error) {
		if current != "0.3.2" {
			t.Error(current)
		}
		if published {
			return stable, nil
		}
		if includePreviews {
			return preview, nil
		}
		return updates.Release{}, nil
	}
	updateAction(t, c, "updatePreviews", "on")
	updateAction(t, c, "updateDaily", "on")
	old := updateAction(t, c, "updateDownload", "on")
	if !old.Ready || !old.Preview || old.Latest != preview.Version {
		t.Fatal(old)
	}
	published = true
	if v := updateAction(t, c, "updateApply", old.Nonce); v.Error != "stale" || v.Ready || v.Restart {
		t.Fatal(v)
	}
	v := updateAction(t, c, "updatePreviews", "off")
	if !v.Ready || v.Preview || v.Previews || v.Latest != stable.Version || v.Error != "" || v.Restart ||
		v.Done != stable.Size || c.Do("updateApply", old.Nonce) == nil {
		t.Fatal(v)
	}
	c.updates.apply = func(_ context.Context, path string, r updates.Release) error {
		if r != stable || filepath.Base(path) != stable.Name {
			t.Error("выбран другой пакет")
		}
		return nil
	}
	if result := updateAction(t, c, "updateApply", v.Nonce); !result.Restart || result.Error != "" {
		t.Fatal(result)
	}
}

func TestUpdatesApplyRechecksReleaseAndLocksSession(t *testing.T) {
	for _, mode := range []string{"changed", "cancel", "manual", "success", "integrity"} {
		t.Run(mode, func(t *testing.T) {
			c := updateFixture(t)
			check := updateAction(t, c, "updateCheck", "")
			v := updateAction(t, c, "updateFetch", check.Nonce)
			if !v.Ready || c.Do("updateApply", check.Nonce) == nil || c.Do("updateApply", "/tmp/file") == nil {
				t.Fatal(v)
			}
			if mode == "changed" {
				c.updates.check = func(context.Context, string, bool) (updates.Release, error) { return updates.Release{}, nil }
			} else {
				c.updates.apply = func(ctx context.Context, path string, r updates.Release) error {
					if filepath.Base(path) != r.Name || r.Version != v.Latest || c.Do("start", "") == nil || c.Do("updateCancel", "") == nil || c.Do("updateApply", v.Nonce) == nil || c.SwitchProfile(func() error { return nil }) == nil {
						t.Error("установка не изолирована")
					}
					return map[string]error{"manual": updates.ErrManual, "integrity": updates.ErrIntegrity, "cancel": context.Canceled}[mode]
				}
			}
			v = updateAction(t, c, "updateApply", v.Nonce)
			if v.Error != map[string]string{"manual": "manual", "integrity": "integrity", "cancel": "cancelled", "changed": "stale"}[mode] || v.Restart != (mode == "success") || v.Manual != (mode == "manual") {
				t.Fatal(v)
			}
			if mode == "success" && (c.Do("start", "") == nil || c.Do("updateCheck", "") == nil || c.SwitchProfile(func() error { return nil }) == nil) {
				t.Fatal(v)
			}
			if (mode == "changed" || mode == "integrity") && (v.Ready || v.Latest != "") {
				t.Fatal(v)
			}
			if mode == "manual" && updateAction(t, c, "updateCheck", "").Manual {
				t.Fatal("повторная установка недоступна")
			}
		})
	}
}

func TestUpdatesIdleAndSessionGuards(t *testing.T) {
	for name, block := range map[string]func(*Controller){
		"node":     func(c *Controller) { c.s.Task = "node" },
		"baker":    func(c *Controller) { c.s.Baker = "running" },
		"DAL":      func(c *Controller) { c.s.DAL = "ready" },
		"signer":   func(c *Controller) { c.s.ManagedSigner = "starting" },
		"unlock":   func(c *Controller) { c.unlock.busy = true },
		"key":      func(c *Controller) { c.s.LocalKey.State = "creating" },
		"wallet":   func(c *Controller) { c.s.Wallet.Busy = true },
		"pending":  func(c *Controller) { c.s.Wallet.Pending = "bind" },
		"launch":   func(c *Controller) { c.launch = &launchAttempt{} },
		"planning": func(c *Controller) { c.s.Offer = &Offer{} },
		"chain":    func(c *Controller) { c.s.NetworkID = "other" },
		"battery":  func(c *Controller) { c.s.Battery.Source = "battery"; c.s.Battery.Percent = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			c := updateFixture(t)
			v := updateAction(t, c, "updateCheck", "")
			v = updateAction(t, c, "updateFetch", v.Nonce)
			block(c)
			if c.updateBlockLocked() == "" || c.Do("updateApply", v.Nonce) == nil || c.Do("updateOctez", v.Nonce) == nil {
				t.Fatal(name)
			}
			c.updates.view.Automatic = true
			c.scheduleUpdateLocked(time.Now())
			if c.updates.view.Task != "" {
				t.Fatal(c.updates.view)
			}
		})
	}
}

func TestUpdatesOctezOnlyWhenIdle(t *testing.T) {
	c := updateFixture(t)
	if c.Do("planServices", "") == nil || c.Do("planSetup", "") == nil {
		t.Fatal("несовместимая версия служб")
	}
	c.s.Task = "node"
	v := updateAction(t, c, "updateAutomatic", "on")
	if !v.Automatic || v.Block != "running" {
		t.Fatal(v)
	}
	c.s.Task = ""
	c.updates.upgrade = func(ctx context.Context, home string, full bool, progress func(int64, int64)) error {
		if home != c.home || full || c.Do("wizard", "new") == nil || c.Do("createConsensusKey", "") == nil || c.SwitchProfile(func() error { return nil }) == nil || c.Do("updateCheck", "") == nil {
			t.Error("гонка с установкой")
		}
		progress(2, 2)
		return os.WriteFile(filepath.Join(home, "bin", "octez-node"), []byte("#!/bin/sh\necho '(Octez "+install.OctezVersion+")'\n"), 0700)
	}
	c.mu.Lock()
	c.scheduleUpdateLocked(time.Now())
	c.mu.Unlock()
	c.wg.Wait()
	v = c.Read().Updates
	if !v.Updated || v.Octez != "current" || v.Installed != v.Target || v.Done != 2 || v.Error != "" || c.s.Task != "" || c.s.Baker != "off" {
		t.Fatal(v)
	}
	if c.Do("updateOctez", v.Nonce) == nil {
		t.Fatal("повторная установка")
	}
	c.InitUpdates("0.2.6")
	if !c.Read().Updates.Automatic {
		t.Fatal("нет настройки")
	}
}

func TestUpdatesCancelAndCadence(t *testing.T) {
	c := updateFixture(t)
	var n atomic.Int32
	c.updates.upgrade = func(ctx context.Context, _ string, _ bool, _ func(int64, int64)) error {
		n.Add(1)
		<-ctx.Done()
		return ctx.Err()
	}
	if err := c.Do("updateAutomatic", "on"); err != nil {
		t.Fatal(err)
	}
	v := updateAction(t, c, "updateCancel", "")
	if v.Error != "cancelled" || v.Updated || v.Installed != "26.0" {
		t.Fatal(v)
	}
	c.scheduleUpdateLocked(time.Now().Add(time.Hour))
	if n.Load() != 1 || c.updates.view.Task != "" {
		t.Fatal("повтор после отмены")
	}
	c.updates.check = func(context.Context, string, bool) (updates.Release, error) {
		n.Add(1)
		return updates.Release{}, updates.ErrNetwork
	}
	v = updateAction(t, c, "updateDaily", "on")
	if n.Load() != 2 || v.Error != "network" {
		t.Fatal(v)
	}
	c.mu.Lock()
	c.scheduleUpdateLocked(c.updates.next.Add(-time.Millisecond))
	if c.updates.view.Task != "" {
		t.Error("преждевременная проверка")
	}
	c.scheduleUpdateLocked(c.updates.next)
	c.mu.Unlock()
	c.wg.Wait()
	if n.Load() != 3 {
		t.Fatal(n.Load())
	}
}

func TestUpdatesLocalVersionSafety(t *testing.T) {
	c := updateFixture(t)
	for version, status := range map[string]string{"26.1.0": "current", "26.10": "newer", "26.0.9": "available", "26.1-rc1": "invalid", "v26.1": "invalid", "27.0": "newer", "26.01": "invalid"} {
		if got := octezStatus(version, "26.1"); got != status {
			t.Errorf("%s: %s", version, got)
		}
	}
	c.s.Config.WatchOnly = true
	if c.Do("updateAutomatic", "on") == nil || c.Do("updateOctez", c.Read().Updates.Nonce) == nil {
		t.Fatal("наблюдатель")
	}
	c.s.Config.WatchOnly = false
	c.exe = "/usr/bin/octez-node"
	if c.Read().Updates.Octez != "external" || c.Do("updateOctez", c.Read().Updates.Nonce) == nil {
		t.Fatal("системный узел")
	}
	c.exe = filepath.Join(c.home, "bin", "octez-node")
	if err := os.WriteFile(filepath.Join(c.home, "bin", "mine"), []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if c.Read().Updates.Octez != "blocked" || c.Do("updateOctez", c.Read().Updates.Nonce) == nil {
		t.Fatal("чужой файл")
	}
	if err := os.WriteFile(filepath.Join(c.home, settingsFile), []byte(`{"Automatic":true,"Daily":true,`), 0600); err != nil {
		t.Fatal(err)
	}
	c.InitUpdates("0.2.6")
	if v := c.Read().Updates; v.Automatic || v.Daily || v.Error != "config" {
		t.Fatal(v)
	}
}

func TestUpdatesPreserveUnknownArchive(t *testing.T) {
	c := updateFixture(t)
	r := updates.Release{Name: "test.deb"}
	dir, err := updateFolder(c.home, r)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, r.Name)
	if err = os.WriteFile(path, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	fresh, err := updateFolder(c.home, r)
	if err != nil || fresh == dir {
		t.Fatal(fresh, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "other" {
		t.Fatal("заменили старый файл")
	}
	c.updates.check = func(context.Context, string, bool) (updates.Release, error) {
		return updates.Release{}, errors.New("mock")
	}
	if v := updateAction(t, c, "updateCheck", ""); v.Latest != "" || v.Checked != 0 {
		t.Fatal(v)
	}
}
