package control

import (
	"os"
	"path/filepath"
	"time"

	"baker/internal/install"
	"baker/internal/power"
)

type missRecord struct {
	cycle, count, level int64
	seen, incident      time.Time
	code, problem       string
}

// Увеличение счётчика отмечаем только внутри одного цикла и профиля.
// Рассказываем, какой сбой наблюдали рядом с пропуском, без вывода о причине.
func (c *Controller) trackInterruptionLocked(now time.Time) {
	m, s := &c.health.misses, &c.s
	if m.seen.IsZero() || s.Config.WatchOnly || now.Sub(m.seen) > 2*time.Minute {
		return
	}
	problem := ""
	switch {
	case s.Phase != "ready" || !s.Node.Synced || s.Node.Peers == 0 || now.Sub(s.Node.HeadTime) > time.Minute:
		problem = "missNode"
	case s.ManagedSigner == "failed" || s.ManagedSigner == "ready" && s.Signer == "unavailable":
		problem = "missSigner"
	case s.DAL == "waiting" || c.health.dalFailure:
		problem = "missDal"
	case s.Baker != "running":
		problem = "missBaker"
	}
	if problem != "" {
		m.problem, m.incident = problem, now
	}
}

func (c *Controller) observeMissesLocked(now time.Time) {
	m, r := &c.health.misses, c.s.Report
	if !c.freshReportLocked(now) || r.Missed < 0 {
		return
	}
	c.trackInterruptionLocked(now)
	switch {
	case m.seen.IsZero() || m.cycle != r.Cycle || r.Level < m.level || r.Missed < m.count:
		m.code = "missUnknown"
	case r.Missed > m.count:
		m.code = "missUnknown"
		if !c.s.Config.WatchOnly && now.Sub(m.seen) >= 0 && now.Sub(m.seen) <= 2*time.Minute &&
			!m.incident.Before(m.seen) && now.Sub(m.incident) >= 0 && now.Sub(m.incident) <= time.Minute && m.problem != "" {
			m.code = m.problem
		}
	}
	m.cycle, m.count, m.level, m.seen = r.Cycle, r.Missed, r.Level, now
	m.problem, m.incident = "", time.Time{}
}

func (c *Controller) diagnosticItemsLocked(now time.Time, p healthProbeResult) []DiagnosticCheck {
	s, d := &c.s, &c.health
	items := make([]DiagnosticCheck, 0, 14)
	add := func(id, severity, code string, val int64) {
		items = append(items, DiagnosticCheck{ID: id, Severity: severity, Code: code, Value: val})
	}
	switch s.Machine.Network {
	case "ok":
		add("network", "ok", "ok", 0)
	case "offline", "error":
		add("network", "warning", "publicRpc", 0)
	default:
		add("network", "info", "unknown", 0)
	}
	switch s.Machine.Clock {
	case "ok":
		add("clock", "ok", "ok", 0)
	case "check":
		add("clock", "warning", "clock", 0)
	default:
		add("clock", "info", "unknown", 0)
	}
	n := s.Machine.Disk
	switch {
	case n < 0:
		add("disk", "warning", "unknown", -1)
	case n < reserve:
		add("disk", "error", "diskCritical", n)
	case n < 10<<30:
		add("disk", "warning", "diskLow", n)
	default:
		add("disk", "ok", "ok", n)
	}
	switch {
	case power.Critical(s.Battery):
		add("power", "error", "battery", 0)
	case s.Protection == "failed":
		add("power", "warning", "guard", 0)
	case s.Protection == "active":
		add("power", "ok", "ok", 0)
	default:
		add("power", "info", "idle", 0)
	}
	switch {
	case c.exe == "":
		if _, err := os.Lstat(filepath.Join(c.home, "bin", "octez-node")); !os.IsNotExist(err) || c.s.Version != "" {
			add("octez", "error", "invalid", 0)
		} else {
			add("octez", "info", "missing", 0)
		}
	case p.Binary == "missing" || octezStatus(s.Version, install.OctezVersion) == "invalid":
		add("octez", "error", "invalid", 0)
	case c.exe != filepath.Join(c.home, "bin", "octez-node"):
		add("octez", "info", "external", 0)
	case octezStatus(s.Version, install.OctezVersion) == "available":
		add("octez", "info", "update", 0)
	case !c.installedServices():
		add("octez", "info", "services", 0)
	default:
		add("octez", "ok", "ok", 0)
	}
	port := func(id, code string, num int) {
		severity := "ok"
		switch code {
		case "ok", "free":
		case "busy", "wrong", "unavailable":
			severity = "error"
		default:
			code, severity = "unknown", "info"
		}
		add(id, severity, code, int64(num))
	}
	rpc := p.RPC
	if d.nodeFailure == "wrong" || s.Node.ChainID != "" && s.Node.ChainID != s.NetworkID {
		rpc = "wrong"
	}
	if s.Phase == "reconnect" && rpc == "" {
		rpc = "unavailable"
	}
	if rpc == "free" && p.NodeP2P == "busy" {
		port("rpc", "busy", 19732)
	} else {
		port("rpc", rpc, rpcPort)
	}
	switch {
	case s.Task != "node":
		if d.nodeFailure != "" {
			add("node", "error", "stopped", 0)
		} else {
			add("node", "info", "idle", 0)
		}
	case s.Phase == "starting" || s.Phase == "retry":
		add("node", "info", "starting", 0)
	case rpc == "unavailable" || rpc == "wrong" || s.Node.ChainID == "" || s.Phase == "stopping":
		add("node", "info", "unknown", -1)
	case s.Node.Peers == 0 || p.RPC == "ok" && p.Node.Peers == 0:
		add("node", "warning", "offline", s.Node.Level)
	case !d.levelAt.IsZero() && now.Sub(d.levelAt) >= 2*time.Minute && s.Node.Level == d.lastLevel && now.Sub(s.Node.HeadTime) > time.Minute:
		add("node", "warning", "stalled", s.Node.Level)
	case !s.Node.Synced || s.Phase == "sync" || p.RPC == "ok" && !p.Node.Synced:
		add("node", "info", "sync", s.Node.Level)
	case s.Phase == "ready" && s.Node.ChainID == s.NetworkID && now.Sub(s.Node.HeadTime) <= time.Minute && now.Sub(s.Node.HeadTime) >= -15*time.Second:
		add("node", "ok", "ok", s.Node.Level)
	default:
		add("node", "info", "unknown", -1)
	}
	dalRPC, p2p := p.DAL, p.P2P
	waiting := s.DAL == "waiting" && (d.dalWaiting.IsZero() || now.Sub(d.dalWaiting) < time.Minute)
	if dalRPC == "offline" {
		dalRPC = "ok"
	}
	if waiting && dalRPC == "unavailable" {
		dalRPC = ""
	}
	if s.DAL == "ready" && p.DAL == "ok" && p.DALPeers > 0 && (s.DALPort == 11732 || s.DALPort == 11734) {
		p2p = "ok"
	}
	port("dalRpc", dalRPC, dalPort)
	port("dalP2P", p2p, s.DALPort)
	switch {
	case s.DAL == "off":
		if d.dalFailure {
			add("dal", "error", "stopped", 0)
		} else {
			add("dal", "info", "idle", 0)
		}
	case waiting:
		add("dal", "info", "waiting", 0)
	case !s.Node.Synced:
		add("dal", "info", "unknown", -1)
	case p.DAL == "offline" || p.DAL == "unavailable" || s.DAL == "waiting" || s.DALPeers <= 0:
		add("dal", "warning", "offline", 0)
	case s.DAL == "ready" && p.DAL == "ok" && p.DALPeers > 0:
		add("dal", "ok", "ok", int64(p.DALPeers))
	default:
		add("dal", "info", "unknown", -1)
	}
	r := s.Report
	known := r != nil && r.Address == s.Config.Address && s.Config.Address != "" && s.Node.Synced && s.Node.ChainID == s.NetworkID && s.Phase == "ready" &&
		now.Sub(r.HeadTime) >= -15*time.Second && now.Sub(r.HeadTime) <= time.Minute && now.Sub(s.Node.HeadTime) <= time.Minute && now.Sub(s.Node.HeadTime) >= -15*time.Second && rpc != "wrong" && rpc != "unavailable"
	switch {
	case s.Config.Address == "":
		add("delegate", "info", "unconfigured", 0)
	case !known:
		add("delegate", "info", "unknown", 0)
	case r.Forbidden:
		add("delegate", "error", "forbidden", 0)
	case !r.Ready || r.Delegate != "active":
		add("delegate", "warning", "notReady", 0)
	case r.Pending != "" || r.PendingCount > 0:
		add("delegate", "info", "pending", 0)
	default:
		add("delegate", "ok", "ok", 0)
	}
	switch {
	case s.Config.WatchOnly:
		add("signer", "info", "unknown", 0)
	case known && s.LocalKey.State == "ready" && s.LocalKey.Address != r.Consensus && r.Consensus != "":
		add("signer", "warning", "mismatch", 0)
	case p.Signer == "unavailable" || s.ManagedSigner == "failed" || known && s.Signer == "unavailable" && s.ManagedSigner == "ready":
		add("signer", "error", "unavailable", 0)
	case known && p.Signer == "ok" && s.Signer == "ready":
		add("signer", "ok", "ok", 0)
	case s.ManagedSigner == "off" && s.Signer != "ready":
		add("signer", "info", "idle", 0)
	default:
		add("signer", "info", "unknown", 0)
	}
	switch {
	case s.Config.WatchOnly:
		add("baker", "info", "watchOnly", 0)
	case s.Baker == "running":
		add("baker", "ok", "ok", 0)
	case s.Baker == "starting":
		add("baker", "info", "starting", 0)
	case d.bakerFailure || c.watch.wantBaker && !c.watch.stoppingBaker:
		add("baker", "error", "stopped", 0)
	default:
		add("baker", "info", "idle", 0)
	}
	switch {
	case !known || r.Delegate != "active" || r.Missed < 0:
		add("attestation", "info", "unknown", -1)
	case r.Missed == 0:
		add("attestation", "ok", "ok", 0)
	default:
		code := "missUnknown"
		m := d.misses
		if m.cycle == r.Cycle && m.count == r.Missed && m.code != "" {
			code = m.code
		}
		add("attestation", "warning", code, r.Missed)
	}
	return items
}
