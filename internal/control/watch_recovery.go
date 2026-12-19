package control

import (
	"strings"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/power"
)

// Не запускаем цепочку служб из произвольного состояния. После паузы
// дожидаемся двух новых уровней и повторной проверки активного ключа.
func (g *watchGrant) matches(c *Controller) bool {
	s := &c.s
	return g != nil && g == c.watch.grant && s.Config.Watchdog && s.Config.Recovery &&
		g.network == chain.Current().Name && s.NetworkID == chain.Current().ID && g.manager == s.Config.Address &&
		g.root == s.Config.Root && g.folder == s.Config.NodeFolder && g.key == s.LocalKey && g.vault == s.Config.Vault &&
		g.vault.matches(s) && validVote(g.vote) && c.ctx.Err() == nil && !c.switching
}

func (c *Controller) watchLaunchAllowedLocked(g *watchGrant, now time.Time) bool {
	s := &c.s
	return g.matches(c) && !c.unlock.busy && !g.deadline.IsZero() && now.Before(g.deadline) &&
		c.watchSafeLocked() && c.freshReportLocked(now) && s.Report.Level-g.level >= 2 && s.Node.Level-g.level >= 2 &&
		s.Report.Consensus == g.key.Address && s.Report.Companion == "" && s.DAL == "ready" && c.stopAux != nil && s.DALPeers > 0
}

func (c *Controller) watchBlockedLocked(now time.Time, reason string) {
	if !c.s.Config.Watchdog {
		return
	}
	w := &c.watch
	w.block = reason
	w.next = time.Time{}
	c.watchDisarmLocked("")
	c.watchStatusLocked(now, "blocked", reason)
}

func (c *Controller) watchInterruptLocked(now time.Time, reason string) {
	w := &c.watch
	if !c.s.Config.Watchdog || w.block != "" || c.ctx.Err() != nil || c.s.Phase == "stopping" {
		return
	}
	w.stable = time.Time{}
	if g := w.grant; g != nil && g.deadline.IsZero() {
		g.deadline = now.Round(0).Add(8 * time.Minute)
		g.level = max(g.level, c.s.Node.Level)
		if c.s.Report != nil {
			g.level = max(g.level, c.s.Report.Level)
		}
	}
	c.watchStatusLocked(now, "waiting", reason)
}

func (c *Controller) watchStartedLocked(now time.Time) {
	if !c.s.Config.Watchdog {
		return
	}
	w := &c.watch
	if !w.wantBaker || w.block != "" {
		c.watchLogLocked(now, "started", true)
	}
	w.wantBaker, w.wantDAL, w.hadNode = true, true, true
	w.block = ""
	if w.grant != nil {
		w.grant.deadline = time.Time{}
		w.grant.level = c.s.Node.Level
	}
}

func (c *Controller) watchTickLocked(now time.Time) {
	c.watchWithLocked(now, c.launchServiceLocked)
}

// Используем существующий цикл питания, в том числе когда окно свёрнуто.
// Проверки сети и запуск дочерних процессов выполняются вне этого цикла.
func (c *Controller) watchWithLocked(now time.Time, start func(string, string) error) {
	s, w := &c.s, &c.watch
	if !s.Config.Watchdog || c.ctx.Err() != nil || c.switching {
		return
	}
	if s.Task != "node" || s.Phase == "stopping" || c.stop == nil {
		if w.block == "" {
			c.watchStatusLocked(now, "idle", "")
		}
		return
	}
	lowPower := s.Battery.Source == "battery" && s.Battery.Percent >= 0 && s.Battery.Percent <= 15
	lowDisk := s.Machine.Disk >= 0 && s.Machine.Disk < 10<<30
	if lowPower && !w.lowPower {
		c.watchLogLocked(now, "battery", true)
	}
	if lowDisk && !w.lowDisk {
		c.watchLogLocked(now, "disk", true)
	}
	w.lowPower, w.lowDisk = lowPower, lowDisk
	if power.Critical(s.Battery) || lowDisk && s.Machine.Disk < reserve {
		code := "disk"
		if power.Critical(s.Battery) {
			code = "battery"
		}
		c.watchBlockedLocked(now, code)
		return
	}
	c.watchReportsLocked(now)
	if g := w.grant; g != nil {
		if !g.matches(c) || (s.Baker == "running" && c.unlock.vote != g.vote) ||
			(s.Node.ChainID != "" && s.Node.ChainID != s.NetworkID) || (s.Node.Synced && s.Node.Protocol != account.BindProtocol) ||
			s.Machine.Clock == "check" || (s.Report != nil && (s.Report.Consensus != g.key.Address || s.Report.Companion != "" ||
			s.Report.Address != g.manager || s.Report.Pending != "" || s.Report.PendingCount != 0 || s.Report.Forbidden || !s.Report.Ready)) {
			c.watchBlockedLocked(now, "changed")
		} else if !g.deadline.IsZero() && !now.Round(0).Before(g.deadline) {
			c.watchBlockedLocked(now, "exhausted")
		}
	}
	if w.block != "" {
		return
	}
	if s.Phase != "ready" || !s.Node.Synced || s.Node.ChainID != s.NetworkID {
		if !w.hadNode && s.Phase != "retry" {
			c.watchStatusLocked(now, "waiting", "")
			return
		}
		reason := "node"
		switch {
		case s.Phase == "retry" || s.Phase == "starting":
			reason = "node"
		case s.Phase == "reconnect":
			reason = "rpc"
		case s.Node.Peers == 0:
			reason = "offline"
		case s.Node.Level > 0 && now.Sub(s.Node.HeadTime) > time.Minute:
			reason = "stalled"
		}
		c.watchInterruptLocked(now, reason)
		return
	}
	w.hadNode = true
	if s.Node.Peers == 0 || now.Sub(s.Node.HeadTime) > time.Minute {
		code := "stalled"
		if s.Node.Peers == 0 {
			code = "offline"
		}
		c.watchInterruptLocked(now, code)
		return
	}
	if w.stoppingDAL || w.stoppingBaker {
		return
	}
	if s.Baker == "running" && c.stopSigning != nil && !w.wantBaker {
		c.watchStartedLocked(now)
	}
	if s.DAL == "ready" && s.DALPeers > 0 && c.stopAux != nil {
		w.wantDAL = true
		w.dalLost = time.Time{}
	}
	if c.launch != nil {
		if c.launch.watch != nil {
			c.watchStatusLocked(now, "recovering", "baker")
		}
		return
	}
	needsDAL := w.wantDAL && (s.DAL != "ready" || s.DALPeers < 1 || c.stopAux == nil)
	needsBaker := w.wantBaker && (s.Baker != "running" || c.stopSigning == nil)
	if needsDAL || needsBaker {
		code := "baker"
		if needsDAL {
			code = "dal"
		}
		if w.view.Reason != code || (w.grant != nil && w.grant.deadline.IsZero()) {
			c.watchInterruptLocked(now, code)
		}
		if needsDAL && c.stopAux != nil {
			if w.dalLost.IsZero() {
				w.dalLost = now
			}
			// Не прерываем начальную настройку. Период ожидания относится
			// только к службе, которая уже была подключена в этом сеансе.
			if s.Config.Recovery && !s.Config.WatchOnly && now.Sub(w.dalLost) >= 2*time.Minute && c.stopSigning == nil && s.DAL == "waiting" {
				c.stopAux()
				w.dalLost = now
			}
			return
		}
		if !s.Config.Recovery || s.Config.WatchOnly || (!needsDAL && w.grant == nil) {
			c.watchStatusLocked(now, "blocked", code)
			return
		}
		if c.stopSigning != nil || c.unlock.busy || c.s.ManagedSigner == "starting" || s.Wallet.Busy || s.Baker != "off" ||
			!c.freshReportLocked(now) || s.Report.Forbidden || s.Node.Peers <= 0 || s.Machine.Disk < reserve ||
			s.Machine.Clock == "check" || s.Node.Protocol != account.BindProtocol {
			return
		}
		if !needsDAL {
			g := w.grant
			if s.ManagedSigner == "failed" || (s.Signer == "ready" && c.managed.cancel == nil) ||
				s.Wallet.Pending != "" || !c.walletSettledLocked() {
				c.watchBlockedLocked(now, "blocked")
				return
			}
			if !c.watchLaunchAllowedLocked(g, now) {
				return
			}
		}
		if !c.watchRetryLocked(now, code) {
			return
		}
		if needsDAL {
			w.dalLost = time.Time{}
			if err := start("dal", ""); err != nil {
				c.watchStatusLocked(now, "waiting", "dal")
			}
			return
		}
		g := w.grant
		approval := strings.Join([]string{"confirmed", s.NetworkID, g.manager, g.key.Address, "", g.vote, g.network, s.LaunchNonce}, ":")
		if err := c.openLaunchLocked(approval, false, start, g); err != nil {
			c.watchBlockedLocked(now, "blocked")
		}
		return
	}
	if g := w.grant; g != nil && s.Baker == "running" && s.Signer == "ready" && s.ManagedSigner == "ready" && c.freshReportLocked(now) {
		// Краткая задержка могла пройти без остановки процесса.
		g.deadline = time.Time{}
		g.level = max(g.level, s.Node.Level, s.Report.Level)
	}
	if w.stable.IsZero() {
		w.stable = now
	}
	if now.Sub(w.stable) >= 5*time.Minute {
		if s.Config.Recovery {
			w.nodeStable = true
		}
		if w.attempts > 0 {
			c.watchResetBudgetLocked()
		}
	}
	switch {
	case lowDisk:
		c.watchStatusLocked(now, "warning", "disk")
	case lowPower:
		c.watchStatusLocked(now, "warning", "battery")
	default:
		c.watchStatusLocked(now, "healthy", "")
	}
}

func (c *Controller) watchRetryLocked(now time.Time, reason string) bool {
	delays := [...]time.Duration{5 * time.Second, 15 * time.Second, 45 * time.Second}
	w := &c.watch
	if w.attempts >= len(delays) {
		c.watchBlockedLocked(now, "exhausted")
		return false
	}
	if w.next.IsZero() {
		w.next = now.Add(delays[w.attempts])
	}
	if now.Before(w.next) {
		c.watchStatusLocked(now, "retry", reason)
		return false
	}
	w.attempts++
	w.next = time.Time{}
	c.watchLogLocked(now, "retry", false)
	c.watchStatusLocked(now, "recovering", reason)
	return true
}

// При начальной синхронизации, без пиров или свежей внешней высоты
// ничего не прерываем. Публичный RPC не разрешает возобновление подписи.
func (c *Controller) watchStalledLocked(now time.Time) bool {
	s, w := &c.s, &c.watch
	if !s.Config.Watchdog || !s.Config.Recovery || s.Config.WatchOnly || w.block != "" ||
		s.Node.ChainID != s.NetworkID || s.Node.Level <= 0 || s.Node.Peers <= 0 || !w.hadNode ||
		w.lastLevel != s.Node.Level || w.lastProgress.IsZero() {
		w.lastLevel, w.lastProgress = s.Node.Level, now
		return false
	}
	if now.Sub(w.lastProgress) < 2*time.Minute || now.Sub(s.Node.HeadTime) < time.Minute ||
		c.currentMetrics(now).NetworkLevel-s.Node.Level < 3 {
		return false
	}
	w.lastProgress = now
	c.watchInterruptLocked(now, "stalled")
	return true
}
