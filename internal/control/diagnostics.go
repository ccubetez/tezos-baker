package control

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/platform"
	"baker/internal/power"
)

const diagnosticInterval = 30 * time.Second

// У интерфейса и отчёта общий словарь кодов. Сырые ошибки в него не попадают.
type DiagnosticCheck struct {
	ID, Severity, Code string
	Value              int64
	Fix                string
}
type DiagnosticState struct {
	Busy                        bool
	Checked                     int64
	Nonce                       string
	Items                       []DiagnosticCheck
	Repair, Result, UpdatedFrom string
	OctezUpdated                bool
}

type diagnosticSession struct {
	request                                         chan struct{}
	probe                                           func(context.Context, State, string) healthProbeResult
	sample                                          healthProbeResult
	key                                             probeKey
	lastLevel                                       int64
	levelAt                                         time.Time
	generation                                      uint64
	checked, repairStarted, dalWaiting              time.Time
	busy, dalFailure, bakerFailure                  bool
	nonce, nodeFailure, repair, result, updatedFrom string
	misses                                          missRecord
}

// Результат проверки неприменим к другой службе, сети или ключу.
// Уровень блока намеренно не входит в идентификатор.
type probeKey struct {
	generation                                                    uint64
	network, id, address, root, folder, exe, version, phase, task string
	dal, signer, managed, baker, local, consensus, companion      string
	watchOnly, updating                                           bool
	dalPort                                                       int
}

func (c *Controller) probeKeyLocked() probeKey {
	s := &c.s
	k := probeKey{
		generation: c.health.generation, network: s.Config.Network, id: s.NetworkID, address: s.Config.Address,
		root: s.Config.Root, folder: s.Config.NodeFolder, exe: c.exe, version: s.Version, phase: s.Phase, task: s.Task,
		dal: s.DAL, dalPort: s.DALPort, signer: s.Signer, managed: s.ManagedSigner, baker: s.Baker, local: s.LocalKey.Address,
		watchOnly: s.Config.WatchOnly, updating: c.updatingLocked(),
	}
	if s.Report != nil {
		k.consensus = s.Report.Consensus
		k.companion = s.Report.Companion
	}
	return k
}

// Прежняя кнопка недействительна даже при быстром падении и возврате в idle.
func (c *Controller) invalidateProbeLocked() {
	c.health.generation++
	c.health.nonce = ""
	signal(c.health.request)
}

func (c *Controller) resetDiagnosticsLocked() {
	d := &c.health
	*d = diagnosticSession{probe: d.probe, request: d.request, generation: d.generation + 1, updatedFrom: d.updatedFrom}
	signal(d.request)
}

var appVersionPattern = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

// Номер версии в отдельном файле. Первая установка или отсутствие отметки
// у старого клиента не позволяют определить предыдущую версию.
func previousVersion(home, current string) string {
	if !appVersionPattern.MatchString(current) {
		return ""
	}
	const name = "diagnostic-version.json"
	path := filepath.Join(home, name)
	var previous string
	if st, err := os.Lstat(path); err == nil {
		if !st.Mode().IsRegular() || st.Size() > 64 {
			return ""
		}
		if b, e := os.ReadFile(path); e == nil {
			_ = json.Unmarshal(b, &previous)
		}
	} else if !os.IsNotExist(err) {
		return ""
	}
	if previous == current {
		return ""
	}
	_ = platform.Store(home, name, current)
	if !appVersionPattern.MatchString(previous) {
		return ""
	}
	return previous
}

func (c *Controller) monitorDiagnostics() {
	c.mu.Lock()
	version := c.updates.view.Current
	request := c.health.request
	c.mu.Unlock()
	from := previousVersion(c.home, version)
	c.mu.Lock()
	c.health.updatedFrom = from
	c.mu.Unlock()
	// При смене состояния службы обновляем результат до очередного опроса.
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for forced := true; c.ctx.Err() == nil; {
		c.scanDiagnostics(forced)
		select {
		case <-c.ctx.Done():
			return
		case <-request:
			forced = true
		case <-tick.C:
			forced = false
		}
	}
}

func (c *Controller) scanDiagnostics(forced bool) {
	c.mu.Lock()
	d, s := &c.health, c.s
	key := c.probeKeyLocked()
	now := time.Now()
	if s.Node.ChainID == "" || s.Task != "node" {
		d.levelAt = time.Time{}
	} else if d.lastLevel != s.Node.Level || d.levelAt.IsZero() {
		d.lastLevel, d.levelAt = s.Node.Level, now
	}
	c.trackInterruptionLocked(now)
	c.finishRepairLocked(now)
	if s.DAL != "waiting" {
		d.dalWaiting = time.Time{}
	} else if d.dalWaiting.IsZero() {
		d.dalWaiting = now
	}
	if c.ctx.Err() != nil || c.switching || key.updating || d.probe == nil {
		d.busy = false
		c.mu.Unlock()
		return
	}
	if !forced && !d.busy && key == d.key && now.Sub(d.checked) < diagnosticInterval {
		c.mu.Unlock()
		return
	}
	if s.Report != nil {
		r := *s.Report
		s.Report = &r
	}
	d.busy = true
	probe := d.probe
	c.mu.Unlock()

	// Не задерживаем «Остановить» и работу Watchdog на сетевых запросах.
	sample := probe(c.ctx, s, key.exe)
	c.mu.Lock()
	defer c.mu.Unlock()
	d.busy = false
	if c.ctx.Err() != nil || c.switching || key != c.probeKeyLocked() {
		return
	}
	d.key, d.checked, d.sample, d.nonce = key, time.Now(), sample, rand.Text()
	c.finishRepairLocked(d.checked)
}

func (c *Controller) diagnosticViewLocked(now time.Time) DiagnosticState {
	d := &c.health
	v := DiagnosticState{Busy: d.busy, Repair: d.repair, Result: d.result, UpdatedFrom: d.updatedFrom, OctezUpdated: c.updates.view.Updated, Items: []DiagnosticCheck{}}
	if !d.checked.IsZero() {
		v.Checked = d.checked.Unix()
	}
	sample := healthProbeResult{DALPeers: -1}
	if !d.checked.IsZero() && now.Sub(d.checked) >= 0 && now.Sub(d.checked) <= 45*time.Second && d.key == c.probeKeyLocked() {
		sample = d.sample
		v.Nonce = d.nonce
	}
	v.Items = c.diagnosticItemsLocked(now, sample)
	if !v.Busy && v.Nonce != "" && d.result != "started" {
		for i := range v.Items {
			item := &v.Items[i]
			if c.canRepairLocked(item.ID, now) {
				item.Fix = item.ID
			}
		}
	}
	return v
}

func (c *Controller) diagnosticCommandLocked(cmd, value string) error {
	d := &c.health
	if d.busy || c.s.Config.Network != chain.Current().Name || c.s.NetworkName != chain.Current().Name || c.s.NetworkID != chain.Current().ID {
		return notReady
	}
	if cmd == "diagnosticCheck" && value == "" {
		d.busy = true
		signal(d.request)
		signal(c.check)
		signal(c.clientCheck)
		signal(c.refreshHead)
		return nil
	}
	if cmd != "diagnosticRepair" {
		return notReady
	}
	kind, nonce, ok := strings.Cut(value, ":")
	if !ok || nonce == "" || nonce != d.nonce || d.result == "started" || !c.canRepairLocked(kind, time.Now()) {
		return notReady
	}
	c.invalidateProbeLocked()
	d.repair, d.result, d.repairStarted = kind, "started", time.Now()
	// Только фиксированные действия. Запуск подписанта и бейкера сюда не входит.
	var err error
	switch kind {
	case "node":
		if !freePort(rpcPort) || platform.Free(c.s.Config.Root) < reserve {
			err = notReady
		} else {
			err = c.beginTaskLocked("node")
		}
	case "dal":
		if platform.Free(c.s.Config.Root) < reserve {
			err = notReady
		} else {
			err = c.services("dal", "")
		}
	case "power":
		c.spawn(func() { c.guard.Retry(); signal(c.clientCheck) })
	}
	if err != nil {
		d.result = "failed"
	}
	signal(d.request)
	return nil
}

func (c *Controller) canRepairLocked(kind string, now time.Time) bool {
	s, d := &c.s, &c.health
	if kind != "node" && kind != "dal" && kind != "power" {
		return false
	}
	if d.nonce == "" || d.checked.IsZero() || now.Sub(d.checked) < 0 || now.Sub(d.checked) > 45*time.Second || d.key != c.probeKeyLocked() ||
		c.ctx.Err() != nil || c.switching || c.updatingLocked() || s.Config.WatchOnly || c.launch != nil || c.setup != nil || c.unlock.busy ||
		s.Config.Network != chain.Current().Name || s.NetworkName != s.Config.Network || s.NetworkID != chain.Current().ID ||
		s.Offer != nil || s.LocalKey.State == "creating" || power.Critical(s.Battery) || s.Wallet.Busy || s.Wallet.Pending != "" || c.wallet.id != "" {
		return false
	}
	if kind == "power" {
		return s.Config.Consent && s.Protection == "failed" && c.stop != nil && s.Task == "node" && s.Phase != "stopping" &&
			(s.Config.Policy == "always" || s.Config.Policy == "ac" && s.Battery.Source == "ac")
	}
	if kind == "node" && d.nodeFailure != "stopped" || kind == "dal" && !d.dalFailure {
		return false
	}
	if c.stopSigning != nil || s.Baker != "off" || c.stopAux != nil || s.DAL != "off" || c.watch.grant != nil ||
		c.watch.stoppingDAL || c.watch.stoppingBaker || c.managed.cancel != nil || s.ManagedSigner != "off" ||
		d.sample.Binary != "ok" || c.exe != filepath.Join(c.home, "bin", "octez-node") || !s.Config.Consent || s.Machine.Disk < reserve ||
		s.Machine.Clock == "check" || !c.walletSettledLocked() || s.Config.Address != "" && c.paymentPendingLocked() {
		return false
	}
	if kind == "node" {
		return d.sample.RPC == "free" && d.sample.NodeP2P == "free" && c.stop == nil && s.Phase == "idle" && s.Task == ""
	}
	return d.sample.DAL == "free" && d.sample.P2P == "free" && d.sample.RPC == "ok" &&
		d.sample.Node.ChainID == s.NetworkID && d.sample.Node.Synced && d.sample.Node.Peers > 0 && c.stop != nil && s.Task == "node" && c.freshReportLocked(now) &&
		account.Valid(s.Config.Address) && !s.Report.Forbidden && s.Node.Peers > 0 && s.Node.Protocol == account.BindProtocol &&
		!(s.Config.Watchdog && s.Config.Recovery && c.watch.wantDAL && c.watch.block == "")
}

func (c *Controller) paymentPendingLocked() bool {
	p := c.paymentCacheLocked()
	return p.cancel != nil || p.problem == "ledger" || p.book != nil && p.book.Pending() != nil
}

func (c *Controller) diagnosticManualLocked(cmd string) {
	d := &c.health
	c.invalidateProbeLocked()
	if cmd == "stop" {
		d.nodeFailure = ""
	}
	if cmd == "dalStop" || cmd == "stop" {
		d.dalFailure = false
	}
	if cmd == "bakeStop" || cmd == "dalStop" || cmd == "stop" {
		d.bakerFailure = false
	}
	if d.result == "started" && (cmd == "stop" || cmd == "dalStop" && d.repair == "dal") {
		d.result = "cancelled"
	}
	signal(d.request)
}

func (c *Controller) finishRepairLocked(now time.Time) {
	s, d := &c.s, &c.health
	if d.result != "started" {
		return
	}
	verified := d.key == c.probeKeyLocked() && d.checked.After(d.repairStarted)
	switch d.repair {
	case "node":
		if c.stop == nil || s.Phase == "idle" {
			d.result = "failed"
		} else if verified && d.sample.RPC == "ok" && d.sample.Node.ChainID == s.NetworkID && (s.Phase == "sync" || s.Phase == "ready") {
			d.result = "recovered"
		}
	case "dal":
		if c.stopAux == nil || s.DAL == "off" {
			d.result = "failed"
		} else if verified && s.DAL == "ready" && s.DALPeers > 0 && d.sample.DAL == "ok" && d.sample.DALPeers > 0 {
			d.result = "recovered"
		}
	case "power":
		if s.Protection == "active" {
			d.result = "recovered"
		} else if c.stop == nil || s.Config.Policy == "off" {
			d.result = "cancelled"
		} else if now.Sub(d.repairStarted) > 8*time.Second {
			d.result = "failed"
		}
	}
	if d.result == "started" && now.Sub(d.repairStarted) > 3*time.Minute {
		d.result = "failed"
	}
}
