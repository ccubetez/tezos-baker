package control

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/rewards"
)

func eventFixture(t *testing.T) (*Controller, *eventSession, time.Time) {
	t.Helper()
	c := newLaunchRig(t).Controller
	now := time.Now()
	c.s.Machine.Disk = 30 << 30
	c.s.Node.Level = 500
	c.s.Node.HeadTime = now
	r := c.s.Report
	r.Level, r.BlockDelay, r.Cycle, r.Missed, r.HeadTime = 500, 6, 10, 0, now
	e := c.centerLocked()
	e.schedule = &account.Schedule{Address: walletManager, Protocol: account.BindProtocol, Level: 500, HeadTime: now, Cycle: 10, CyclePosition: 45, BlocksPerCycle: 100, BlockDelay: 6, Period: 7, Phase: "promotion", Remaining: 35, Baked: []int64{495}, BakedChecked: true}
	if e.broken || !c.centerFreshLocked(e, now) {
		t.Fatal("не готов профиль")
	}
	return c, e, now
}

func TestEventCalendarOrderingAndFreshness(t *testing.T) {
	c, e, now := eventFixture(t)
	r := c.s.Report
	r.Attestation = account.Duty{Level: 501, Time: now.Unix() + 6}
	r.Baking = account.Duty{Level: 516, Time: now.Unix() + 96}
	r.Reserve = account.Duty{Level: 508, Time: now.Unix() + 48, Round: 1}
	e.book.PayoutAt = now.Unix() + 60
	v := c.centerViewLocked(now)
	if v.Status != "ready" || v.Readiness != "none" || len(v.Calendar) != 6 {
		t.Fatal(v)
	}
	for i, k := range []string{"attestation", "reserve", "payout", "baking", "vote", "cycle"} {
		if v.Calendar[i].Kind != k {
			t.Fatal(v.Calendar)
		}
	}
	if v.Calendar[5].Level != 554 || v.Calendar[5].Time != now.Unix()+324 || v.Calendar[4].Level != 535 {
		t.Fatal(v.Calendar)
	}
	c.s.Node.Level = 501
	r.Reserve.Level = 517
	e.schedule.Phase = "adoption"
	v = c.centerViewLocked(now)
	if len(v.Calendar) != 3 || v.Readiness != "none" {
		t.Fatal(v)
	}
	e.schedule.Proposal = "unknown"
	e.schedule.ActivationLevel = 535
	v = c.centerViewLocked(now)
	if len(v.Calendar) != 4 || v.Readiness != "unknown" || v.Calendar[2].Kind != "activation" {
		t.Fatal(v)
	}
	v = c.centerViewLocked(now.Add(2 * time.Minute))
	if v.Status != "stale" || v.Readiness != "none" || len(v.Calendar) != 1 || v.Calendar[0].Kind != "payout" {
		t.Fatal(v)
	}
}

func TestEventInboxObservationsAndRestart(t *testing.T) {
	c, e, now := eventFixture(t)
	e.schedule.Baked = []int64{490, 495, 497, 499, 500}
	c.collectEventsLocked(e, now)
	c.collectEventsLocked(e, now)
	v := c.centerViewLocked(now)
	if v.Unread != 3 || v.Native || v.Today.Baked != 2 || v.Items[0].Value != 497 || v.Items[2].Kind != "vote" {
		t.Fatal(v)
	}
	v.Items[0].Read = true
	if e.book.Items[0].Read {
		t.Fatal("список не скопирован")
	}
	c.s.Report.Level++
	c.s.Report.Missed = 3
	c.s.Machine.Disk = 9 << 30
	c.collectEventsLocked(e, now)
	c.collectEventsLocked(e, now)
	if e.book.LastID != 5 || e.book.Items[0].Kind != "missed" || e.book.Items[0].Value != 3 || e.book.Items[1].Kind != "disk" {
		t.Fatal(e.book)
	}
	c.s.Machine.Disk = 11 << 30
	c.collectEventsLocked(e, now)
	c.s.Machine.Disk = 10 << 30
	c.collectEventsLocked(e, now)
	if e.book.LastID != 5 {
		t.Fatal("дубль предупреждения о диске")
	}
	c.s.Machine.Disk = 14 << 30
	c.collectEventsLocked(e, now)
	c.s.Machine.Disk = 10 << 30
	e.schedule.Phase, e.schedule.Proposal, e.schedule.ActivationLevel, e.schedule.Period = "adoption", "unknown", 535, 8
	c.collectEventsLocked(e, now)
	c.s.Baker = "running"
	c.bakerStopRequested = true
	c.bakerExitEventLocked()
	c.bakerStopRequested = false
	c.bakerExitEventLocked()
	if e.book.LastID != 8 || e.book.Items[0].Kind != "stopped" || e.book.Items[1].Kind != "activation" {
		t.Fatal(e.book)
	}
	if c.Do("eventRead", e.scope+":8") != nil || c.Do("eventRead", e.scope+":9") == nil || c.Read().Center.Unread != 7 {
		t.Fatal("прочтение")
	}
	c.clearCenterLocked()
	path := filepath.Join(c.home, e.book.file())
	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0600 {
		t.Fatal(st, err)
	}
	current := c.centerLocked()
	current.schedule = e.schedule
	c.collectEventsLocked(current, now)
	if current.scope == e.scope || current.broken || c.centerViewLocked(now).Unread != 7 || current.book.LastID != 8 || current.book.Report.Today.Baked != 2 {
		t.Fatal(current.book)
	}
	if c.Do("eventRead", e.scope+":all") == nil || c.Do("eventRead", current.scope+":all") != nil || c.Read().Center.Unread != 0 {
		t.Fatal("старый профиль / счётчик")
	}
}

func TestEventPayoutAndBoundedInbox(t *testing.T) {
	c, e, now := eventFixture(t)
	e.schedule = nil
	for _, bad := range []string{"0:7", "-1:0", "1:0", "0:-1", "1:2:1", "000:0", strconv.FormatInt(now.Add(367*24*time.Hour).Unix(), 10) + ":7"} {
		if c.Do("eventPayout", e.scope+":"+bad) == nil {
			t.Fatalf("принято %q", bad)
		}
	}
	due := now.Add(time.Hour)
	if err := c.Do("eventPayout", e.scope+":"+strconv.FormatInt(due.Unix(), 10)+":7"); err != nil {
		t.Fatal(err)
	}
	c.collectEventsLocked(e, due.AddDate(0, 0, 16))
	if e.book.PayoutAt != due.AddDate(0, 0, 21).Unix() || e.book.LastID != 1 || e.book.Items[0].Kind != "payout" {
		t.Fatal(e.book)
	}
	if err := c.Do("eventPayout", e.scope+":0:0"); err != nil || e.book.PayoutAt != 0 {
		t.Fatal(err)
	}
	for i := 0; i < 110; i++ {
		c.addInboxLocked(e, "vote", int64(i), now)
	}
	c.clearCenterLocked()
	v := c.Read().Center
	if v.Problem != "" || len(v.Items) != maxInbox || v.Unread != maxInbox || v.Items[0].Value != 109 || v.Items[maxInbox-1].Value != 10 {
		t.Fatal(v)
	}
}

func TestEventObserverConsentAndProfile(t *testing.T) {
	c, e, now := eventFixture(t)
	e.schedule = nil
	c.dashboard.rewards = &rewardCache{status: "ready", updated: now.Unix(), samples: []rewards.Sample{{Time: now.Unix(), Cycle: 5, Amount: 10}}}
	h := &participantHistory{Network: e.book.Network, Baker: walletManager, Level: 1, Samples: []participantSample{{Time: now.Unix()}}, Rows: []participantRow{{Address: "a", Delegated: 1}, {Address: "b", Staked: 2}}}
	c.participants.cache = &participantCache{history: h}
	c.collectEventsLocked(e, now)
	if e.book.RewardCycle != -1 || e.roster != nil || e.book.LastID != 0 {
		t.Fatal("чтение без разрешения")
	}
	c.s.Config.RewardsAddress, c.s.Config.ParticipantsAddress = walletManager, walletManager
	c.collectEventsLocked(e, now)
	if e.book.RewardCycle != 5 || e.rosterCount != 1 || e.book.LastID != 0 {
		t.Fatal("первое наблюдение")
	}
	h2 := *h
	h2.Level++
	h2.Rows = []participantRow{{Address: "a", Delegated: 2}, {Address: "b", Delegated: 1}, {Address: "c", Staked: 3}, {Address: "d", Delegated: 4}}
	c.participants.cache.history = &h2
	c.dashboard.rewards.samples = append(c.dashboard.rewards.samples, rewards.Sample{Time: now.Unix(), Cycle: 6, Amount: 5})
	c.collectEventsLocked(e, now)
	c.collectEventsLocked(e, now)
	if e.book.LastID != 2 || e.book.Items[0].Kind != "rewards" || e.book.Items[1].Kind != "delegator" || e.book.Items[1].Value != 2 {
		t.Fatal(e.book)
	}
	cfg := c.s.Config
	cfg.RewardsAddress, cfg.ParticipantsAddress = "", ""
	if err := c.save(cfg); err != nil || e.book.RewardCycle != -1 || e.roster != nil || e.book.Report.Today.Delegators != -1 || e.book.Report.Today.Rewards != -1 {
		t.Fatal(e.book, err)
	}
	cfg.Address = walletOther
	if err := c.save(cfg); err != nil {
		t.Fatal(err)
	}
	if v := c.Read().Center; v.Scope == e.scope || v.Unread != 0 || v.Native || v.PayoutAt != 0 || v.Problem != "" {
		t.Fatal(v)
	}
}

func TestEventNotificationOptIn(t *testing.T) {
	c, e, now := eventFixture(t)
	calls := make(chan string, 5)
	c.centerNotify = func(lang, n, k string) error {
		if lang != "ru" || n != "Shadownet" {
			t.Error(lang, n)
		}
		calls <- k
		if k == "disk" {
			return errors.New("unavailable")
		}
		return nil
	}
	if c.Do("eventTest", e.scope) == nil {
		t.Fatal("выключено")
	}
	if c.Do("eventNative", e.scope+":on") != nil || c.Do("eventTest", e.scope) != nil || c.Do("eventTest", e.scope) == nil {
		t.Fatal("тест")
	}
	c.wg.Wait()
	if !c.Read().Center.Tested || len(calls) != 1 || <-calls != "test" {
		t.Fatal("не проверено")
	}
	if c.Do("eventToggle", e.scope+":vote:off") != nil || slices.Contains(c.Read().Center.Enabled, "vote") {
		t.Fatal("фильтр")
	}
	c.mu.Lock()
	for _, k := range []string{"vote", "disk", "disk"} {
		c.addInboxLocked(e, k, 0, now)
	}
	c.mu.Unlock()
	c.wg.Wait()
	if len(calls) != 1 || <-calls != "disk" || c.Read().Center.Problem != "notify" || c.Read().Center.Unread != 3 {
		t.Fatal("частота уведомлений")
	}
	if c.Do("eventNative", e.scope+":off") != nil || c.Read().Center.Problem != "" {
		t.Fatal("выключение")
	}
}

func TestEventRejectDamagedJournal(t *testing.T) {
	c, e, now := eventFixture(t)
	path := filepath.Join(c.home, e.book.file())
	c.clearCenterLocked()
	for _, raw := range []string{string([]byte{0}), "{}", "{\"Native\":true}"} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		e = c.centerLocked()
		if v := c.centerViewLocked(now); v.Problem != "storage" || v.Native || c.Do("eventNative", e.scope+":on") == nil {
			t.Fatal(v)
		}
		c.collectEventsLocked(e, now)
		c.clearCenterLocked()
		if got, err := os.ReadFile(path); err != nil || string(got) != raw {
			t.Fatal("перезапись повреждённого файла", err)
		}
	}
}

func TestEventScheduleCancellation(t *testing.T) {
	c, e, now := eventFixture(t)
	result := *e.schedule
	e.schedule = nil
	began := make(chan struct{})
	c.centerRead = func(ctx context.Context, port int, addr string) (account.Schedule, error) {
		if port != rpcPort || addr != walletManager {
			t.Error(port, addr)
		}
		close(began)
		<-ctx.Done()
		return result, nil
	}
	if err := c.Do("eventRefresh", e.scope); err != nil {
		t.Fatal(err)
	}
	select {
	case <-began:
	case <-time.After(2 * time.Second):
		t.Fatal("опрос не начался")
	}
	c.mu.Lock()
	c.clearCenterLocked()
	fresh := c.centerLocked()
	c.mu.Unlock()
	c.wg.Wait()
	if fresh.schedule != nil || fresh.book.LastID != 0 {
		t.Fatal("ответ после смены профиля")
	}
	c.centerRead = func(context.Context, int, string) (account.Schedule, error) { return result, nil }
	c.mu.Lock()
	c.refreshScheduleLocked(fresh, now, true)
	c.mu.Unlock()
	c.wg.Wait()
	if fresh.schedule == nil || fresh.book.LastID != 2 {
		t.Fatal(fresh.book)
	}
}
