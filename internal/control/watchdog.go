package control

import (
	"crypto/rand"
	"strings"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/power"
)

// В интерфейс и Telegram передаём только известные коды событий.
// Разрешение на подпись и история живут до выхода из текущего профиля.
type WatchEvent struct {
	At   int64
	Code string
}
type WatchdogState struct {
	Enabled, Recovery, Armed, CanArm bool
	Status, Reason, Vote             string
	Attempts                         int
	Since, Next                      int64
	History                          []WatchEvent
}
type watchGrant struct {
	network, manager, root, folder, vote string
	key                                  account.LocalKey
	vault                                vaultRef
	level                                int64
	deadline                             time.Time
}
type watchSession struct {
	nodeStable                                     bool
	stoppingDAL, stoppingBaker                     bool
	view                                           WatchdogState
	grant                                          *watchGrant
	hadNode, wantDAL, wantBaker, lowDisk, lowPower bool
	block                                          string
	lastLevel, cycle, missed                       int64
	lastProgress, dalLost, stable, next            time.Time
	attempts                                       int
	payout                                         string
}

func (c *Controller) watchStateLocked() WatchdogState {
	w, cfg := &c.watch, c.s.Config
	v := w.view
	v.Enabled, v.Recovery = cfg.Watchdog, cfg.Watchdog && cfg.Recovery && !cfg.WatchOnly && !c.s.Ledger.Selected
	v.Armed = w.grant != nil && v.Recovery
	v.CanArm = !v.Armed && c.watchCanArmLocked()
	v.Vote = c.unlock.vote
	if v.Armed {
		v.Vote = w.grant.vote
	}
	if !cfg.Watchdog {
		v.Status, v.Reason = "off", ""
	} else if v.Status == "" {
		v.Status = "idle"
	}
	v.History = append([]WatchEvent{}, v.History...)
	return v
}

func (c *Controller) watchCanArmLocked() bool {
	s := &c.s
	if !s.Config.Watchdog || !s.Config.Recovery || s.Config.WatchOnly || s.Baker != "running" || c.stopSigning == nil || c.watch.stoppingBaker || c.watch.stoppingDAL ||
		s.DAL != "ready" || s.DALPeers <= 0 || c.stopAux == nil || s.ManagedSigner != "ready" || c.managed.cancel == nil ||
		s.Signer != "ready" || c.launch != nil || c.unlock.busy || !validVote(c.unlock.vote) || s.LaunchNonce == "" ||
		!c.watchSafeLocked() || !c.freshReportLocked(time.Now()) || s.Report.Level <= 0 || s.Report.Companion != "" {
		return false
	}
	return c.validLaunchLocked(&launchAttempt{network: s.NetworkName, address: s.Config.Address, key: s.LocalKey})
}

func (c *Controller) watchSafeLocked() bool {
	s, r := &c.s, c.s.Config.Vault
	return r.matches(s) && r.Mode == "auto" && c.unlock.store != nil && c.unlock.store.Capabilities().Automatic &&
		s.Node.Protocol == account.BindProtocol && s.Node.Peers > 0 && s.Node.Level > 0 &&
		s.Machine.Clock != "check" && s.Machine.Disk >= reserve && !power.Critical(s.Battery)
}

func (c *Controller) watchCommandLocked(cmd, value string) error {
	cfg := c.s.Config
	if cfg.Network != chain.Current().Name || cfg.Network != c.s.NetworkName {
		return notReady
	}
	if cmd == "watchArm" {
		if value == cfg.Network+":off" {
			c.watchDisarmLocked("disarmed")
			return nil
		}
		prefix := "watch-confirmed"
		if cfg.Network == "mainnet" {
			prefix += "-mainnet"
		}
		s := &c.s
		if c.watch.grant != nil || !c.watchCanArmLocked() ||
			value != strings.Join([]string{prefix, s.NetworkID, cfg.Address, s.LocalKey.Address, c.unlock.vote, cfg.Network, s.LaunchNonce}, ":") {
			return notReady
		}
		c.watch.grant = &watchGrant{network: cfg.Network, manager: cfg.Address, key: s.LocalKey, vault: cfg.Vault,
			root: cfg.Root, folder: cfg.NodeFolder, vote: c.unlock.vote, level: max(s.Node.Level, s.Report.Level)}
		c.watch.wantDAL, c.watch.wantBaker = true, true
		c.watch.block = ""
		c.watchResetBudgetLocked()
		s.LaunchNonce = rand.Text()
		c.watchLogLocked(time.Now(), "armed", false)
		return nil
	}
	on := value == cfg.Network+":on"
	if !on && value != cfg.Network+":off" {
		return notReady
	}
	switch cmd {
	case "watchdog":
		if cfg.Watchdog == on {
			return nil
		}
		cfg.Watchdog = on
		if !on {
			cfg.Recovery = false
		}
	case "watchRecovery":
		if on && (!cfg.Watchdog || cfg.WatchOnly || c.s.Ledger.Selected || c.ledgerActiveLocked()) {
			return notReady
		}
		if cfg.Recovery == on {
			return nil
		}
		cfg.Recovery = on
	default:
		return notReady
	}
	if err := c.save(cfg); err != nil {
		return err
	}
	now := time.Now()
	c.s.LaunchNonce = rand.Text()
	if cmd == "watchdog" {
		c.watchResetLocked()
		if on {
			c.watchLogLocked(now, "enabled", false)
		} else {
			c.watchLogLocked(now, "disabled", false)
		}
	} else {
		c.watchResetBudgetLocked()
		c.watch.block = ""
		// Включение опции не запускает ранее остановленные службы.
		c.watch.wantDAL = !c.watch.stoppingDAL && c.s.DAL == "ready" && c.stopAux != nil
	}
	if cfg.Watchdog {
		c.watchTickLocked(now)
	}
	return nil
}

func (c *Controller) watchLogLocked(now time.Time, code string, notify bool) {
	v := &c.watch.view
	if code == "" {
		return
	}
	v.History = append(v.History, WatchEvent{At: now.Unix(), Code: code})
	if len(v.History) > 32 {
		v.History = v.History[1:]
	}
	if notify && c.s.Config.Watchdog && c.ctx.Err() == nil {
		c.alertLocked(code)
	}
}
func (c *Controller) watchStatusLocked(now time.Time, status, reason string) {
	v := &c.watch.view
	v.Attempts = c.watch.attempts
	v.Next = 0
	if !c.watch.next.IsZero() && status == "retry" {
		v.Next = c.watch.next.Unix()
	}
	if v.Status == status && v.Reason == reason {
		return
	}
	previous, old := v.Status, v.Reason
	v.Status, v.Reason, v.Since = status, reason, now.Unix()
	if reason != "" && reason != old && reason != "disk" && reason != "battery" {
		c.watchLogLocked(now, reason, status != "recovering")
	}
	if status == "healthy" && (previous == "recovering" || previous == "retry" || previous == "warning" || previous == "waiting" && old != "") {
		c.watchLogLocked(now, "recovered", true)
	}
}

func (c *Controller) watchResetBudgetLocked() {
	w := &c.watch
	w.attempts, w.view.Attempts, w.view.Next = 0, 0, 0
	w.next, w.stable, w.dalLost = time.Time{}, time.Time{}, time.Time{}
}
func (c *Controller) watchDisarmLocked(code string) {
	w := &c.watch
	if w.grant == nil {
		return
	}
	w.grant = nil
	c.s.LaunchNonce = rand.Text()
	if c.launch != nil && c.launch.watch != nil {
		c.cancelLaunchLocked("interrupted")
	}
	c.watchLogLocked(time.Now(), code, false)
}
func (c *Controller) watchResetLocked() {
	c.watchDisarmLocked("disarmed")
	c.watch = watchSession{stoppingDAL: c.watch.stoppingDAL, stoppingBaker: c.watch.stoppingBaker}
}
func (c *Controller) watchStopLocked(critical bool) {
	if !c.s.Config.Watchdog {
		return
	}
	c.watchDisarmLocked("disarmed")
	w := &c.watch
	w.wantDAL, w.wantBaker, w.hadNode = false, false, false
	w.nodeStable = false
	w.lastProgress = time.Time{}
	c.watchResetBudgetLocked()
	if !critical {
		w.block = ""
		c.watchStatusLocked(time.Now(), "idle", "")
	}
}
func (c *Controller) watchManualLocked(cmd string) {
	w := &c.watch
	// Остановку самой попытки выполняет launchCommandLocked. Её ресурсы
	// должны быть известны до отмены, чтобы сохранить отдельно запущенный DAL.
	ownDAL := c.launch != nil && c.launch.ownDAL
	w.stoppingBaker = c.stopSigning != nil
	if cmd == "dalStop" || cmd == "stop" || ownDAL {
		w.wantDAL = false
		w.stoppingDAL = c.stopAux != nil
	}
	if !c.s.Config.Watchdog {
		return
	}
	if w.grant != nil {
		w.grant = nil
		c.watchLogLocked(time.Now(), "disarmed", false)
	}
	c.stopAlertsLocked()
	c.s.LaunchNonce = rand.Text()
	w.wantBaker = false
	w.block = ""
	c.watchResetBudgetLocked()
	c.watchLogLocked(time.Now(), "manual", false)
}
func (c *Controller) watchWakeLocked(now time.Time) {
	if !c.s.Config.Watchdog || c.s.Task != "node" {
		return
	}
	c.watch.lastProgress = time.Time{}
	c.watch.stable = time.Time{}
	c.watch.dalLost = time.Time{}
	c.watchInterruptLocked(now, "wake")
}

// Увеличение счётчика подтверждает пропуск. Первый замер в каждом
// цикле — точка отсчёта, а не повод отправить старые события.
func (c *Controller) watchReportsLocked(now time.Time) {
	s, w := &c.s, &c.watch
	if !c.freshReportLocked(now) {
		return
	}
	r := s.Report
	if r.Missed >= 0 {
		if r.Cycle == w.cycle && w.missed >= 0 && r.Missed > w.missed && w.cycle > 0 {
			c.watchLogLocked(now, "missed", true)
		}
		if r.Cycle != w.cycle || r.Missed > w.missed {
			w.cycle, w.missed = r.Cycle, r.Missed
		}
	}
	if p := c.payments.cache; s.Config.Payments.Enabled && p != nil && p.book != nil && p.cancel == nil &&
		p.problem == "" && p.network == s.Config.Network && p.address == s.Config.Address && len(p.book.Cycles) > 0 &&
		p.book.Cycles[len(p.book.Cycles)-1].Cycle == r.Cycle-1 {
		if b := p.book.Next(s.Config.Payments.Minimum); b != nil && w.payout != b.ID {
			w.payout = b.ID
			c.watchLogLocked(now, "payout", true)
		}
	}
}
