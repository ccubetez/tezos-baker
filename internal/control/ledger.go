package control

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/ledger"
	"baker/internal/services"
)

// В профиле сохраняется только открытая привязка. Наличие USB, разрешение
// устройства и идентификаторы сеанса после перезапуска проверяются заново.
type ledgerRef struct {
	Network, Manager, Address, PublicKey, URI string
}
type LedgerState struct {
	Scope, Stage, Problem, Block         string
	Selected, Busy, Authorized, Verified bool
	Model, Version, Address, PublicKey   string
	Index                                int
}
type ledgerSession struct {
	candidate ledger.Device
	until     time.Time
	cancel    context.CancelFunc
	scan      func(context.Context, string, string, int) (ledger.Device, error)
	authorize func(context.Context, string, string, ledger.Device) (ledger.Device, error)
	check     func(context.Context, string, string, ledger.Device) error
	watch     func(context.Context) (<-chan struct{}, error)
	run       func(context.Context, string, account.LocalKey, string, func(bool) bool) error
}

func ledgerIndex(network string) int {
	if network == "mainnet" {
		return 1
	}
	return 2
}
func (r ledgerRef) device() ledger.Device {
	return ledger.Device{URI: r.URI, Key: account.LocalKey{State: "ready", Address: r.Address, PublicKey: r.PublicKey}, Authorized: true}
}
func validLedgerDevice(d ledger.Device, network, addr string) bool {
	i, ok := ledger.Index(d.URI)
	return ok && i == ledgerIndex(network) && ledger.Valid(d) && account.Valid(addr) && addr != d.Key.Address
}
func (c *Controller) selectedKeyLocked() account.LocalKey {
	cfg := c.s.Config
	r := cfg.Hardware
	if r == (ledgerRef{}) {
		if !c.s.Ledger.Selected {
			return account.ReadLocalKey(c.keyDir())
		}
	} else if d := r.device(); r.Network == cfg.Network && r.Manager == cfg.Address && validLedgerDevice(d, cfg.Network, cfg.Address) && services.LedgerMatches(c.home, d.Key, d.URI) {
		return d.Key
	}
	return account.LocalKey{State: "blocked"}
}
func (c *Controller) initLedgerLocked() {
	c.ledger = ledgerSession{scan: ledger.Scan, authorize: ledger.Authorize, check: ledger.Check, watch: ledger.WatchUSB, run: services.RunLedger}
	c.s.LocalKey = c.selectedKeyLocked()
	c.resetLedgerLocked("")
}
func (c *Controller) resetLedgerLocked(problem string) {
	cfg := c.s.Config
	c.ledger.candidate, c.ledger.until = ledger.Device{}, time.Time{}
	s := LedgerState{Scope: rand.Text(), Index: ledgerIndex(cfg.Network), Stage: "idle", Problem: problem, Selected: cfg.Hardware != (ledgerRef{})}
	if s.Selected {
		if c.s.LocalKey.State == "ready" {
			s.Address, s.PublicKey = c.s.LocalKey.Address, c.s.LocalKey.PublicKey
		} else {
			s.Problem = "storage"
		}
		if s.Problem != "" {
			s.Stage = "lost"
		}
	}
	c.s.Ledger = s
}
func (c *Controller) ledgerActiveLocked() bool {
	return c.s.Ledger.Busy || c.s.Ledger.Stage == "review"
}
func (c *Controller) expireLedgerLocked() {
	if c.s.Ledger.Stage == "review" && !time.Now().Before(c.ledger.until) {
		c.resetLedgerLocked("timeout")
	}
}
func (c *Controller) ledgerBlockLocked(local bool) string {
	s := &c.s
	n := chain.Current()
	switch {
	case c.ctx.Err() != nil || c.switching || c.updatingLocked() || s.Config.Network != n.Name || s.NetworkName != n.Name || s.NetworkID != n.ID ||
		c.setup != nil || s.Offer != nil || s.Task != "" && s.Task != "node" || s.LocalKey.State == "creating" || c.unlock.busy || c.stopSigning != nil || c.managed.cancel != nil || c.launch != nil || s.Baker != "off" || c.watch.grant != nil:
		return "busy"
	case s.Wallet.Busy || s.Wallet.Pending != "" || !c.walletSettledLocked():
		return "pending"
	case !local && s.Config.WatchOnly:
		return "watch"
	case !local && !account.Valid(s.Config.Address):
		return "account"
	case !local && c.hasUnlockLocked():
		return "vault"
	case !local && !c.installedServices():
		return "install"
	}
	return ""
}
func (c *Controller) chooseLedgerLocked(ref ledgerRef) error {
	cfg := c.s.Config
	cfg.Hardware = ref
	cfg.Recovery = false
	cfg.RemindKey, cfg.RemindCycle = "", 0
	return c.save(cfg)
}
func (c *Controller) ledgerCommandLocked(cmd, scope string) error {
	s := &c.s.Ledger
	if scope == "" || scope != s.Scope {
		return notReady
	}
	if cmd == "ledgerCancel" {
		if s.Busy && s.Stage != "authorize" && c.ledger.cancel != nil {
			c.ledger.cancel()
			return nil
		}
		if s.Stage == "review" {
			c.resetLedgerLocked("")
			return nil
		}
		return notReady
	}
	if s.Busy || c.ledgerBlockLocked(cmd == "ledgerLocal") != "" {
		return busy
	}
	cfg := c.s.Config
	expected := cfg.Hardware.device()
	switch cmd {
	case "ledgerLocal":
		if !s.Selected {
			return notReady
		}
		c.clearWalletLocked()
		if err := c.chooseLedgerLocked(ledgerRef{}); err != nil {
			c.resetLedgerLocked("storage")
			return err
		}
		return nil
	case "ledgerScan":
		if s.Selected || s.Stage == "review" {
			return notReady
		}
		s.Stage = "scan"
	case "ledgerPair":
		if s.Selected || s.Stage != "review" || !validLedgerDevice(c.ledger.candidate, cfg.Network, cfg.Address) {
			return notReady
		}
		expected = c.ledger.candidate
		s.Stage = "authorize"
	case "ledgerCheck":
		if !s.Selected || c.s.LocalKey.State != "ready" || c.selectedKeyLocked() != c.s.LocalKey {
			return notReady
		}
		s.Stage = "check"
	default:
		return notReady
	}
	// Вкладка Temple может оставаться открытой после завершения операции.
	// Отзываем её разрешение до проверки ключа или смены подписанта.
	c.clearWalletLocked()
	s.Scope, s.Problem, s.Busy, s.Verified = rand.Text(), "", true, false
	nonce, index := s.Scope, s.Index
	ctx, cancel := context.WithTimeout(c.ctx, 2*time.Minute)
	c.ledger.cancel = cancel
	c.spawn(func() {
		defer cancel()
		var d ledger.Device
		problem := c.withUSB(ctx, func(op context.Context) error {
			var err error
			switch cmd {
			case "ledgerScan":
				d, err = c.ledger.scan(op, c.home, cfg.Network, index)
			case "ledgerPair":
				d, err = c.ledger.authorize(op, c.home, cfg.Network, expected)
			case "ledgerCheck":
				d = expected
				err = c.ledger.check(op, c.home, cfg.Network, expected)
			}
			return err
		})
		c.mu.Lock()
		defer c.mu.Unlock()
		c.ledger.cancel = nil
		if s.Scope != nonce {
			return
		}
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				problem = "timeout"
			} else {
				problem = ""
			}
			c.resetLedgerLocked(problem)
			return
		}
		if cfg.Address != c.s.Config.Address || cfg.Network != c.s.Config.Network || cfg.Hardware != c.s.Config.Hardware || c.ledgerBlockLocked(false) != "" {
			problem = "changed"
		}
		if problem != "" {
			c.resetLedgerLocked(problem)
			return
		}
		if !validLedgerDevice(d, cfg.Network, cfg.Address) || cmd != "ledgerScan" && (!d.Authorized || d.URI != expected.URI || d.Key != expected.Key) {
			c.resetLedgerLocked("changed")
			return
		}
		if cmd == "ledgerPair" {
			if services.PrepareLedger(c.home, d.Key, d.URI) != nil || c.chooseLedgerLocked(ledgerRef{Network: cfg.Network, Manager: cfg.Address, Address: d.Key.Address, PublicKey: d.Key.PublicKey, URI: d.URI}) != nil {
				c.resetLedgerLocked("storage")
				return
			}
		}
		if cmd != "ledgerScan" && (c.s.LocalKey != d.Key || c.selectedKeyLocked() != d.Key) {
			c.resetLedgerLocked("storage")
			return
		}
		s.Scope, s.Busy = rand.Text(), false
		s.Address, s.PublicKey, s.Authorized = d.Key.Address, d.Key.PublicKey, d.Authorized
		if d.Model != "" {
			s.Model, s.Version = d.Model, d.Version
		}
		if cmd == "ledgerScan" {
			c.ledger.candidate, c.ledger.until = d, time.Now().Add(5*time.Minute)
			s.Stage = "review"
			return
		}
		s.Stage, s.Verified = "ready", true
	})
	return nil
}

// Один сеанс привязан к одному подключению. Даже если устройство быстро
// вернули на тот же порт, старое разрешение на запуск больше не действует.
func (c *Controller) withUSB(ctx context.Context, fn func(context.Context) error) string {
	op, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	lost, err := c.ledger.watch(op)
	if err != nil {
		switch {
		case errors.Is(err, ledger.ErrUSBMissing):
			return "missing"
		case errors.Is(err, ledger.ErrUSBMultiple):
			return "multiple"
		case errors.Is(err, ledger.ErrUSBUnsupported):
			return "unsupported"
		default:
			return "failed"
		}
	}
	gone := errors.New("USB disconnected")
	go func() {
		select {
		case <-lost:
			cancel(gone)
		case <-op.Done():
		}
	}()
	err = fn(op)
	if ctx.Err() != nil {
		return ledger.Code(ctx.Err())
	}
	select {
	case <-lost:
		return "lost"
	default:
	}
	if context.Cause(op) == gone {
		return "lost"
	}
	if code := ledger.Code(err); code == "missing" {
		// Устройство видно системе, но Octez не обнаружил Tezos Baking.
		return "app"
	} else {
		return code
	}
}
