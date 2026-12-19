package control

import (
	"slices"
	"testing"
	"time"

	"baker/internal/power"
)

// Вместо запуска Octez записываем команды. Все переходы, согласие
// пользователя и привязка ключа проверяются настоящим контроллером.
func watchArmedRig(t *testing.T) *launchRig {
	t.Helper()
	f := watchdogRunningFixture(t)
	if err := f.Do("watchArm", "watch-"+f.grantRequest()); err != nil {
		t.Fatal(err)
	}
	return f
}
func (f *launchRig) watchLost(at time.Time) {
	f.watchInterruptLocked(at, "offline")
	f.stopSigning, f.s.Baker, f.unlock.vote = nil, "off", ""
	f.managed.cancel, f.s.ManagedSigner, f.s.Signer = nil, "off", "unknown"
	f.s.Phase = "sync"
	f.s.Node.Peers, f.s.Node.Synced = 0, false
}
func (f *launchRig) watchAdvance(at time.Time, n int64) {
	f.s.Phase = "ready"
	f.s.Node.Level += n
	f.s.Node.Peers, f.s.Node.Synced = 2, true
	f.s.Node.HeadTime = at
	f.s.Report.HeadTime, f.s.Report.Level = at, f.s.Node.Level
}
func TestRecoveryResumesOnlyAfterFreshSignerCheck(t *testing.T) {
	f := watchArmedRig(t)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	f.watchLost(now)
	f.watchWithLocked(now.Add(time.Second), f.start)
	if f.watch.view.Reason != "offline" || f.watch.grant == nil {
		t.Fatal(f.watch.view)
	}
	f.watchAdvance(now, 1)
	f.watchWithLocked(now.Add(2*time.Second), f.start)
	f.watchWithLocked(now.Add(10*time.Second), f.start)
	if len(f.calls) != 0 || !f.watch.next.IsZero() {
		t.Fatal("недостаточно блоков", f.calls)
	}
	f.watchAdvance(now, 1)
	f.watchWithLocked(now.Add(11*time.Second), f.start)
	f.watchWithLocked(now.Add(17*time.Second), f.start)
	if f.launch == nil || f.launch.watch == nil || !slices.Equal(f.calls, []string{"startSigner:confirmed"}) {
		t.Fatal(f.calls, f.watch.view)
	}
	f.unlocked()
	f.advanceLaunchLocked(nil)
	if len(f.calls) != 1 || f.s.LaunchStage != "verify" {
		t.Fatal("нет свежей проверки", f.calls)
	}
	f.advanceLaunchLocked(f.launch)
	if !slices.Equal(f.calls, []string{"startSigner:confirmed", "bake:confirmed:pass"}) {
		t.Fatal(f.calls, f.s.LaunchError)
	}
	f.advanceLaunchLocked(f.launch)
	if len(f.calls) != 2 {
		t.Fatal("повторная подпись")
	}
	f.finishLaunchLocked("")
	f.watchStartedLocked(now)
	f.s.Baker, f.unlock.vote = "running", "pass"
	f.watchWithLocked(now.Add(18*time.Second), f.start)
	if f.watch.view.Status != "healthy" || f.watch.grant == nil || !f.watch.grant.deadline.IsZero() {
		t.Fatal(f.watch.view)
	}
}
func TestRecoveryNeverStartsWithChangedScope(t *testing.T) {
	for name, change := range map[string]func(*launchRig){
		"changedKey":     func(f *launchRig) { f.s.Report.Consensus = f.s.Report.Address },
		"pending":        func(f *launchRig) { f.s.Report.PendingCount = 1 },
		"clock":          func(f *launchRig) { f.s.Machine.Clock = "check" },
		"forbidden":      func(f *launchRig) { f.s.Report.Forbidden = true },
		"protocol":       func(f *launchRig) { f.s.Node.Protocol = "other" },
		"vault":          func(f *launchRig) { f.s.Config.Vault.Token = "other" },
		"disk":           func(f *launchRig) { f.s.Machine.Disk = reserve - 1 },
		"power":          func(f *launchRig) { f.s.Battery = power.Battery{Source: "battery", Percent: 5} },
		"externalSigner": func(f *launchRig) { f.s.Signer = "ready" },
		"signerFailure":  func(f *launchRig) { f.s.ManagedSigner = "failed" },
		"expired":        func(f *launchRig) { f.watch.grant.deadline = time.Now().Add(-time.Second) },
	} {
		t.Run(name, func(t *testing.T) {
			f := watchArmedRig(t)
			f.mu.Lock()
			defer f.mu.Unlock()
			now := time.Now()
			f.watchLost(now)
			f.watchAdvance(now, 3)
			change(f)
			for _, d := range []time.Duration{1, 8, 35} {
				f.watchWithLocked(now.Add(d*time.Second), f.start)
			}
			if f.watch.grant != nil || len(f.calls) > 0 || f.watch.view.Status != "blocked" {
				t.Fatalf("опасное восстановление %v %v", f.calls, f.watch.view)
			}
		})
	}
}
func TestRecoveryPermissionRevokedDuringLaunch(t *testing.T) {
	f := watchArmedRig(t)
	f.mu.Lock()
	now := time.Now()
	f.watchLost(now)
	f.watchAdvance(now, 2)
	f.watchWithLocked(now, f.start)
	f.watchWithLocked(now.Add(6*time.Second), f.start)
	active := f.launch != nil
	f.mu.Unlock()
	if !active {
		t.Fatal("нет попытки")
	}
	if err := f.Do("watchArm", "shadownet:off"); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.advanceLaunchLocked(nil)
	if !f.stopped["startSigner"] || f.launch != nil || f.watch.grant != nil || len(f.calls) != 1 {
		t.Fatal("разрешение действует после отмены")
	}
}
func TestRecoveryRetryBudget(t *testing.T) {
	f := watchdogFixture(t)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.watch.wantDAL = true
	f.fail = "dal"
	now := time.Now()
	for _, dt := range []time.Duration{0, 4, 5, 6, 20, 21, 22, 66, 67, 68, 101} {
		stamp := now.Add(dt * time.Second)
		f.watchAdvance(stamp, 2)
		f.watchWithLocked(stamp, f.start)
	}
	if len(f.calls) != 3 || f.watch.view.Reason != "exhausted" {
		t.Fatal(f.calls, f.watch.view)
	}
}
func TestRecoveryOnlyPreviouslySyncedStalledNode(t *testing.T) {
	f := watchdogFixture(t)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	level := f.s.Node.Level
	f.watch.lastProgress = now.Add(-3 * time.Minute)
	f.watch.lastLevel = level
	f.s.Node.HeadTime = now.Add(-4 * time.Minute)
	f.samples.observeLocal(now, level)
	f.samples.observeNetwork(now, level+30)
	f.headTime = now
	for _, fail := range []string{"initial", "noPeers", "unconfirmed", "advanced", "tooSoon", "watchOnly", "stalled"} {
		f.watch.hadNode = fail != "initial"
		f.watch.lastProgress = now.Add(-3 * time.Minute)
		f.s.Node.Peers = 3
		f.headTime = now
		f.watch.lastLevel = level
		f.s.Config.WatchOnly = fail == "watchOnly"
		switch fail {
		case "noPeers":
			f.s.Node.Peers = 0
		case "unconfirmed":
			f.headTime = now.Add(-4 * time.Minute)
		case "advanced":
			f.watch.lastLevel--
		case "tooSoon":
			f.watch.lastProgress = now.Add(-time.Minute)
		}
		if f.watchStalledLocked(now) != (fail == "stalled") {
			t.Fatal(fail)
		}
	}
}
func TestRecoveryMonitorsOnceAndRetainsNoSecret(t *testing.T) {
	f := watchdogFixture(t)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	f.s.Report.Cycle = 44
	f.s.Report.Missed = 3
	f.s.Machine.Disk = 9 << 30
	f.watchWithLocked(now, f.start)
	f.s.Report.Missed = 4
	f.watchWithLocked(now, f.start)
	f.s.Report.Cycle++
	f.s.Report.Missed = 5
	f.watchWithLocked(now, f.start)
	got := map[string]int{}
	for _, event := range f.watch.view.History {
		got[event.Code]++
	}
	if got["missed"] != 1 || got["disk"] != 1 {
		t.Fatal(got)
	}
	for i := 0; i < 60; i++ {
		f.watchLogLocked(now, "wake", false)
	}
	view := f.watchStateLocked()
	if len(view.History) != 32 {
		t.Fatal("неограниченная история")
	}
	view.History[0].Code = "tamper"
	if f.watch.view.History[0].Code != "wake" {
		t.Fatal("снимок изменил историю")
	}
}

// 72 часа по 3 секунды логического времени. Проверяем, что одинаковые
// состояния не размножают события и здоровые службы не перезапускаются.
func TestRecoveryThreeDaysSimulated(t *testing.T) {
	f := watchArmedRig(t)
	f.mu.Lock()
	defer f.mu.Unlock()
	start := time.Now()
	for i := 0; i < 72*60*20; i++ {
		now := start.Add(time.Duration(i) * 3 * time.Second)
		f.watchAdvance(now, int64(i%2))
		f.s.Report.Cycle = 44 + int64(i/1200)
		f.s.Report.Missed = int64(i % 1200 / 600)
		if i%1200 == 0 {
			f.s.Machine.Disk = 8 << 30
		}
		if i%1200 == 12 {
			f.s.Machine.Disk = 30 << 30
		}
		f.watchWithLocked(now, f.start)
		if f.watch.grant == nil || f.watch.attempts != 0 || len(f.watch.view.History) > 32 || len(f.calls) > 0 {
			t.Fatal(i, f.watch.view, f.calls)
		}
	}
	if f.watch.view.Status != "healthy" || len(f.watch.view.History) != 32 {
		t.Fatal(f.watch.view)
	}
}
func TestRecoveryPayoutEventOnlyOnce(t *testing.T) {
	c, _, prefix := paymentFixture(t)
	enablePayments(t, c, prefix)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.s.Config.Watchdog = true
	for n := 0; n < 6; n++ {
		c.watchReportsLocked(time.Now())
	}
	if len(c.watch.view.History) != 1 || c.watch.view.History[0].Code != "payout" || c.s.Wallet.Busy || c.wallet.id != "" || c.payments.cache.book.Pending() != nil {
		t.Fatal(c.watch.view.History)
	}
}
func TestRecoveryUnarmedAndNoGrantAfterManualStop(t *testing.T) {
	f := watchdogRunningFixture(t)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	f.watchLost(now)
	f.watchAdvance(now, 30)
	for n := 0; n < 12; n++ {
		f.watchWithLocked(now.Add(time.Duration(n)*time.Second), f.start)
	}
	if f.watch.view.Status != "blocked" || len(f.calls) > 0 || f.launch != nil {
		t.Fatal(f.watch.view, f.calls)
	}
}
func TestRecoveryDALReconnectGrace(t *testing.T) {
	f := watchdogFixture(t)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	stops := 0
	f.s.DAL = "waiting"
	f.stopAux = func() { stops++ }
	for _, dt := range []time.Duration{0, 180, 360} {
		at := now.Add(dt * time.Second)
		f.watchAdvance(at, 1)
		f.watchWithLocked(at, f.start)
	}
	if stops != 0 {
		t.Fatal("прерван начальный запуск")
	}
	f.s.DAL, f.s.DALPeers = "ready", 2
	f.watchAdvance(now, 1)
	f.watchWithLocked(now, f.start)
	f.s.DAL, f.s.DALPeers = "waiting", 0
	for _, dt := range []time.Duration{1, 120, 121, 123} {
		at := now.Add(dt * time.Second)
		f.watchAdvance(at, 1)
		f.watchWithLocked(at, f.start)
		if (dt < 121 && stops != 0) || (dt >= 121 && stops != 1) {
			t.Fatal(dt, stops)
		}
	}
}
