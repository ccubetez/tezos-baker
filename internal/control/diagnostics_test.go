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

	"baker/internal/octez"
	"baker/internal/power"
)

func findDiagnostic(t *testing.T, v DiagnosticState, id string) DiagnosticCheck {
	t.Helper()
	for _, item := range v.Items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("нет результата %s", id)
	return DiagnosticCheck{}
}

func diagnosticsFixture(t *testing.T) *Controller {
	t.Helper()
	c := testController(t)
	c.InitUpdates("0.2.7")
	c.s.Machine.Disk = 30 << 30
	c.s.Machine.Network, c.s.Machine.Clock = "ok", "ok"
	c.s.Config.Consent = true
	c.health.probe = func(_ context.Context, s State, _ string) healthProbeResult {
		p := healthProbeResult{RPC: "free", NodeP2P: "free", DAL: "free", P2P: "free", Binary: "ok", DALPeers: -1}
		if s.Node.Synced {
			p.RPC, p.Node = "ok", s.Node
		}
		return p
	}
	c.scanDiagnostics(true)
	return c
}

func TestDiagnosticsIsReadOnlyAndProfileBound(t *testing.T) {
	c := diagnosticsFixture(t)
	d := c.Read().Diagnostics
	if len(d.Items) != 14 || d.Checked == 0 || d.Nonce == "" || d.Busy {
		t.Fatal(d)
	}
	for _, item := range d.Items {
		if item.Fix != "" {
			t.Fatal("не запущено вручную", item)
		}
	}
	for _, name := range []string{"node", "dal", "power", "bake", "signer", "update", ""} {
		if c.Do("diagnosticRepair", name+":"+d.Nonce) == nil {
			t.Fatal(name)
		}
	}
	if c.Do("diagnosticCheck", "shadownet") == nil {
		t.Fatal("неверная проверка")
	}
	// Пока запрос выполняется, UI по-прежнему может сменить адрес.
	started, done := make(chan struct{}), make(chan struct{})
	c.health.probe = func(ctx context.Context, s State, _ string) healthProbeResult {
		close(started)
		select {
		case <-done:
		case <-ctx.Done():
		}
		return healthProbeResult{RPC: "busy"}
	}
	c.spawn(func() { c.scanDiagnostics(true) })
	<-started
	if !c.Read().Diagnostics.Busy || c.Do("diagnosticCheck", "") == nil || c.Do("diagnosticRepair", "node:"+d.Nonce) == nil {
		t.Fatal("перекрывающиеся действия")
	}
	if err := c.Do("address", walletOther); err != nil {
		t.Fatal(err)
	}
	close(done)
	c.wg.Wait()
	v := c.Read().Diagnostics
	if v.Nonce != "" || v.Checked != 0 || findDiagnostic(t, v, "rpc").Code == "busy" {
		t.Fatal("принят ответ из другого профиля", v)
	}
}

func TestDiagnosticsSafety(t *testing.T) {
	c := diagnosticsFixture(t)
	c.health.nodeFailure = "stopped"
	c.scanDiagnostics(true)
	if findDiagnostic(t, c.Read().Diagnostics, "node").Fix != "node" {
		t.Fatal(c.Read().Diagnostics)
	}
	for name, change := range map[string]func(*Controller){
		"stale":       func(c *Controller) { c.health.checked = time.Now().Add(-time.Minute) },
		"port":        func(c *Controller) { c.health.sample.RPC = "busy" },
		"p2p":         func(c *Controller) { c.health.sample.NodeP2P = "busy" },
		"signature":   func(c *Controller) { c.stopSigning = func() {} },
		"watchdog":    func(c *Controller) { c.watch.grant = &watchGrant{} },
		"observation": func(c *Controller) { c.s.Config.WatchOnly = true },
		"disk":        func(c *Controller) { c.s.Machine.Disk = reserve - 1 },
		"power":       func(c *Controller) { c.s.Battery = power.Battery{Source: "battery", Percent: 5} },
		"wrong":       func(c *Controller) { c.health.nodeFailure = "wrong" },
		"network":     func(c *Controller) { c.s.NetworkID = "another" },
		"key":         func(c *Controller) { c.s.LocalKey.Address = walletManager },
		"update":      func(c *Controller) { c.updates.view.Task = "octez" },
		"payment":     func(c *Controller) { c.s.Wallet.Busy = true; c.wallet.signingUntil = time.Now().Add(time.Minute) },
		"manual":      func(c *Controller) { c.diagnosticManualLocked("stop") },
		"foreign":     func(c *Controller) { c.exe = "/usr/bin/octez-node" },
		"switch":      func(c *Controller) { c.switching = true },
		"launch":      func(c *Controller) { c.launch = &launchAttempt{} },
	} {
		t.Run(name, func(t *testing.T) {
			c := diagnosticsFixture(t)
			c.health.nodeFailure = "stopped"
			v := c.Read().Diagnostics
			change(c)
			if findDiagnostic(t, c.Read().Diagnostics, "node").Fix != "" || c.Do("diagnosticRepair", "node:"+v.Nonce) == nil || c.stop != nil {
				t.Fatal("недопустимый повтор", name)
			}
		})
	}
}

func TestDiagnosticsNodeRestartSingleUse(t *testing.T) {
	c := diagnosticsFixture(t)
	if !freePort(rpcPort) {
		t.Skip("порт занят")
	}
	c.delays = nil
	var count atomic.Int32
	c.run = func(ctx context.Context, _, _ string, _ int, _ func(string)) error {
		if count.Add(1) == 1 {
			return errors.New("тест остановки")
		}
		<-ctx.Done()
		return nil
	}
	c.probe = func(context.Context, int) (octez.Status, error) {
		return octez.Status{ChainID: octez.ChainID, HeadTime: time.Now(), Level: 22, Synced: true, Peers: 4}, nil
	}
	if err := c.Do("start", ""); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
	c.scanDiagnostics(true)
	v := c.Read().Diagnostics
	if item := findDiagnostic(t, v, "node"); item.Fix != "node" || item.Severity != "error" {
		t.Fatal(item)
	}
	c.scanDiagnostics(true)
	if c.Do("diagnosticRepair", "node:"+v.Nonce) == nil {
		t.Fatal("использована старая проверка")
	}
	key := "node:" + c.Read().Diagnostics.Nonce
	if err := c.Do("diagnosticRepair", key); err != nil {
		t.Fatal(err)
	}
	if c.Do("diagnosticRepair", key) == nil {
		t.Fatal("повторное подтверждение")
	}
	waitPhase(t, c, "ready")
	c.scanDiagnostics(true)
	s := c.Read()
	if count.Load() != 2 || s.Diagnostics.Result != "recovered" || s.Baker != "off" || s.ManagedSigner != "off" || s.DAL != "off" {
		t.Fatal(count.Load(), s.Diagnostics)
	}
	if err := c.Do("stop", ""); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
	c.scanDiagnostics(true)
	if item := findDiagnostic(t, c.Read().Diagnostics, "node"); item.Fix != "" || item.Code != "idle" {
		t.Fatal("повтор после остановки", item)
	}
}

func TestDiagnosticsDALAndPower(t *testing.T) {
	f := watchdogFixture(t)
	f.s.Config.Recovery = false
	f.s.ManagedSigner, f.managed.cancel = "off", nil
	f.health.dalFailure = true
	f.health.probe = func(_ context.Context, s State, _ string) healthProbeResult {
		return healthProbeResult{RPC: "ok", Binary: "ok", Node: s.Node, DAL: "free", P2P: "free"}
	}
	f.scanDiagnostics(true)
	item := func(id string) DiagnosticCheck { return findDiagnostic(t, f.Read().Diagnostics, id) }
	if item("dal").Fix != "dal" {
		t.Fatal("нельзя повторить", f.Read().Diagnostics)
	}
	f.s.Config.Recovery, f.watch.wantDAL = true, true
	if item("dal").Fix != "" {
		t.Fatal("конкуренция с Watchdog")
	}
	f.watch.wantDAL = false
	f.s.Report.Forbidden = true
	if item("dal").Fix != "" {
		t.Fatal("запрет сети")
	}
	f.s.Report.Forbidden = false
	f.health.sample.P2P = "busy"
	if item("dal").Fix != "" || item("dalP2P").Severity != "error" {
		t.Fatal("конфликт P2P")
	}
	f.s.Config.Policy = "ac"
	f.s.Protection = "failed"
	f.s.Battery.Source = "battery"
	if item("power").Fix != "" {
		t.Fatal("нарушена политика")
	}
	f.s.Battery.Source = "ac"
	if item("power").Fix != "power" {
		t.Fatal(item("power"))
	}
	key := "power:" + f.Read().Diagnostics.Nonce
	if err := f.Do("diagnosticRepair", key); err != nil {
		t.Fatal(err)
	}
	f.wg.Wait()
	f.s.Protection = "active"
	f.scanDiagnostics(true)
	if r := f.Read().Diagnostics; r.Result != "recovered" || r.Repair != "power" || f.s.Config.Policy != "ac" || f.Do("diagnosticRepair", key) == nil {
		t.Fatal(r)
	}
}

func TestDiagnosticsMissHistory(t *testing.T) {
	f := watchdogRunningFixture(t)
	c := f.Controller
	now := time.Now()
	r := c.s.Report
	r.Cycle, r.Missed = 85, 1
	verify := func(when time.Time, code string) {
		t.Helper()
		c.observeMissesLocked(when)
		v := c.diagnosticViewLocked(when)
		if got := findDiagnostic(t, v, "attestation"); got.Code != code {
			t.Fatalf("ожидали %s, получили %+v", code, got)
		}
	}
	verify(now, "missUnknown")
	c.s.DAL = "waiting"
	c.trackInterruptionLocked(now.Add(time.Second))
	c.s.DAL = "ready"
	r.Missed++
	r.Level++
	verify(now.Add(2*time.Second), "missDal")
	r.Missed++
	r.Level++
	verify(now.Add(3*time.Second), "missUnknown")
	c.s.ManagedSigner = "failed"
	r.Missed++
	r.Level++
	verify(now.Add(4*time.Second), "missSigner")
	r.Cycle++
	r.Missed = 1
	verify(now.Add(5*time.Second), "missUnknown")
	r.Missed = 0
	verify(now.Add(6*time.Second), "ok")
	r.Missed = -1
	verify(now.Add(7*time.Second), "unknown")
	c.s.ManagedSigner = "ready"
	r.Missed = 1
	c.s.Config.WatchOnly = true
	verify(now.Add(9*time.Second), "missUnknown")
	verify(now.Add(10*time.Minute), "unknown")
}

func TestDiagnosticExportAllowlist(t *testing.T) {
	c := diagnosticsFixture(t)
	dir := t.TempDir()
	selectFolder := func(context.Context) (string, error) { return dir, nil }
	c.s.Config.Address = walletOther
	c.s.Problem = "sensitive data"
	c.s.Events = []Entry{{"now", "sensitive data"}}
	c.s.Node.Protocol = "sensitive data"
	c.s.Config.Vault.Token = "sensitive data"
	c.s.LocalKey.PublicKey = "sensitive data"
	c.scanDiagnostics(true)
	before := c.Read().Diagnostics
	if c.exportDiagnostics(t.Context(), "mainnet", selectFolder) == nil {
		t.Fatal("неверная сеть")
	}
	if err := c.exportDiagnostics(t.Context(), "shadownet", func(context.Context) (string, error) { return "", nil }); err != exportCancelled {
		t.Fatal(err)
	}
	for range 2 {
		if err := c.exportDiagnostics(t.Context(), "shadownet", selectFolder); err != nil {
			t.Fatal(err)
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatal(err, len(files))
	}
	for _, file := range files {
		path := filepath.Join(dir, file.Name())
		fi, err := os.Stat(path)
		if err != nil || fi.Mode().Perm()&0077 != 0 {
			t.Fatal(err, fi)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{"sensitive data", walletOther, c.home, before.Nonce, "secret", "token", "launch", "password", "path", "Events"} {
			if strings.Contains(string(data), banned) {
				t.Fatal("лишнее поле отчёта", banned)
			}
		}
		var report diagnosticReport
		if err := json.Unmarshal(data, &report); err != nil || len(report.Checks) != 14 || report.Network != "shadownet" || report.Application != "0.2.7" || report.Octez != "26.0" {
			t.Fatal(err, report)
		}
	}
	if c.exportDiagnostics(t.Context(), "shadownet", func(context.Context) (string, error) { c.resetDiagnosticsLocked(); return dir, nil }) == nil {
		t.Fatal("смена профиля в окне сохранения")
	}
}

func TestDiagnosticsVersion(t *testing.T) {
	dir := t.TempDir()
	if previousVersion(dir, "0.2.6") != "" || previousVersion(dir, "0.2.7") != "0.2.6" || previousVersion(dir, "0.2.7") != "" {
		t.Fatal("отметка обновления")
	}
	if err := os.WriteFile(filepath.Join(dir, "diagnostic-version.json"), []byte(`"wallet-secret"`), 0600); err != nil {
		t.Fatal(err)
	}
	if previousVersion(dir, "0.2.7") != "" {
		t.Fatal("произвольная строка в статусе")
	}
}
