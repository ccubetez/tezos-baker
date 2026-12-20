package control

import (
	"crypto/rand"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/platform"
	"baker/internal/power"
)

// Каждая попытка действует только в текущем сеансе. Для входа в ОС
// дополнительно проверяем сохранённое разрешение выбранного профиля.
type launchAttempt struct {
	watch                             *watchGrant
	login                             vaultRef
	ledger                            bool
	network, address, companion, vote string
	key                               account.LocalKey
	deadline                          time.Time
	done                              chan struct{}
	start                             func(string, string) error
	ownDAL, ownSigner, ownBaker       bool
}

func (c *Controller) launchServiceLocked(cmd, value string) error {
	if cmd == "node" {
		return c.beginTaskLocked("node")
	}
	if cmd == "startSigner" {
		return c.manageSigner(cmd, value)
	}
	return c.services(cmd, value)
}

func (c *Controller) launchCommandLocked(cmd, value string) (bool, error) {
	switch cmd {
	case "cancelLaunch":
		if value != "" || c.launch == nil {
			return true, notReady
		}
		c.cancelLaunchLocked("cancelled")
		return true, nil
	case "launch", "launchCold":
		return true, c.startLaunchLocked(value, cmd == "launchCold", c.launchServiceLocked)
	}
	if c.launch != nil {
		switch cmd {
		case "dalStop", "stopSigner", "bakeStop":
			c.cancelLaunchLocked("cancelled")
		case "stop", "theme", "check", "policy", "login":
		case "wizard":
			if value != "dashboard" && value != "new" {
				return true, busy
			}
		default:
			return true, busy
		}
	}
	return false, nil
}

func (c *Controller) launchProfileLocked(a *launchAttempt) bool {
	s := &c.s
	w, n := s.Wallet, chain.Current()
	if c.ctx.Err() != nil || c.switching || n.Name != a.network || n.ID != s.NetworkID ||
		c.ledgerActiveLocked() || s.Ledger.Selected != a.ledger || (a.ledger && (a.watch != nil || a.login != (vaultRef{}) || a.companion != "")) ||
		s.NetworkName != n.Name || s.Config.Network != n.Name || s.Config.WatchOnly ||
		s.Config.Address != a.address || !account.Valid(a.address) || a.key != s.LocalKey ||
		a.key.State != "ready" || a.key.Address == a.address || w.Busy || w.Pending != "" ||
		(w.Connected && w.Address != a.address) || !c.walletSettledLocked() {
		return false
	}
	return account.Valid(a.key.Address) && a.key.PublicKey != "" &&
		c.exe == filepath.Join(c.home, "bin", "octez-node") && c.installedServices()
}

func (c *Controller) validLaunchLocked(a *launchAttempt) bool {
	if a.watch != nil && !c.watchLaunchAllowedLocked(a.watch, time.Now()) {
		return false
	}
	if a.login.Grant != "" && !c.loginAllowedLocked(a.login) {
		return false
	}
	if !c.launchProfileLocked(a) || !c.signerEligibleLocked(a.address, a.key) {
		return false
	}
	r := c.s.Report
	age := time.Since(r.HeadTime)
	return r.Ready && !r.Forbidden && r.Pending == "" && r.PendingCount == 0 &&
		age >= -15*time.Second && age <= time.Minute && r.Consensus == a.key.Address &&
		r.Companion == a.companion && r.Companion != a.address
}

// Для настроенного профиля можно запустить и сам узел. До получения
// свежего отчёта никаких предположений об активации ключа не делаем.
func (c *Controller) coldLaunchLocked(a *launchAttempt) error {
	s := &c.s
	if !c.launchProfileLocked(a) || !s.Config.Consent ||
		(s.Config.Wizard != "new" && s.Config.Wizard != "dashboard") ||
		s.Task != "" || s.Phase != "idle" || c.stop != nil || c.setup != nil || s.Offer != nil ||
		c.stopAux != nil || c.managed.cancel != nil || s.Report != nil || a.companion != "" || c.fresh() {
		return notReady
	}
	if power.Critical(s.Battery) {
		return errors.New("Подключите питание")
	}
	if err := checkSpace(platform.Free(s.Config.Root), reserve); err != nil {
		return err
	}
	return a.start("node", "")
}

func (c *Controller) startLaunchLocked(value string, cold bool, start func(string, string) error) error {
	return c.openLaunchLocked(value, cold, start, nil)
}
func (c *Controller) openLaunchLocked(value string, cold bool, start func(string, string) error, grant *watchGrant) error {
	s := &c.s
	if c.launch != nil || c.stopSigning != nil || s.Baker != "off" || s.ManagedSigner == "starting" ||
		(s.Signer == "ready" && s.ManagedSigner != "ready") ||
		(s.ManagedSigner == "ready") != (c.managed.cancel != nil) || (s.DAL != "off") != (c.stopAux != nil) {
		return busy
	}
	fields := strings.Split(value, ":")
	if len(fields) != 8 || fields[7] == "" || fields[7] != s.LaunchNonce || fields[0] != "confirmed" || fields[1] != s.NetworkID || fields[3] != s.LocalKey.Address ||
		(fields[5] != "pass" && fields[5] != "on" && fields[5] != "off") {
		return notReady
	}
	a := &launchAttempt{watch: grant, ledger: s.Ledger.Selected, network: fields[6], address: fields[2], key: s.LocalKey, companion: fields[4], vote: fields[5],
		deadline: time.Now().Add(8 * time.Minute), done: make(chan struct{}), start: start}
	if cold {
		if err := c.coldLaunchLocked(a); err != nil {
			return err
		}
	} else if !c.validLaunchLocked(a) {
		return notReady
	}
	if grant == nil {
		c.watchDisarmLocked("disarmed")
	} else {
		a.deadline = grant.deadline
	}
	c.launch = a
	s.LaunchNonce, s.LaunchError, s.ServiceError = rand.Text(), "", ""
	if cold {
		s.LaunchStage = "node"
	} else {
		s.LaunchStage = "dal"
		c.advanceLaunchLocked(nil)
	}
	if c.launch == a {
		c.spawn(func() {
			select {
			case <-a.done:
				return
			case <-c.ctx.Done():
			case <-time.After(time.Until(a.deadline)):
			}
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.launch == a {
				reason := "timeout"
				if c.ctx.Err() != nil {
					reason = "interrupted"
				}
				c.cancelLaunchLocked(reason)
			}
		})
	}
	return nil
}

// Переходы вызываются только событиями служб под c.mu. Проверка, начатая
// до разблокировки подписанта или для другой попытки, не разрешает подпись.
func (c *Controller) advanceLaunchLocked(verified *launchAttempt) {
	a, s := c.launch, &c.s
	if a == nil {
		return
	}
	if !time.Now().Before(a.deadline) {
		c.cancelLaunchLocked("timeout")
		return
	}
	if !c.validLaunchLocked(a) {
		c.cancelLaunchLocked("changed")
		return
	}
	if s.Signer == "ready" && c.managed.cancel == nil {
		c.cancelLaunchLocked("signer")
		return
	}
	if s.LaunchStage == "node" {
		s.LaunchStage = "dal"
	}
	if s.DAL != "ready" || s.DALPeers <= 0 || c.stopAux == nil {
		if s.LaunchStage != "dal" {
			c.cancelLaunchLocked("dal")
			return
		}
		if c.stopAux == nil {
			if a.ownDAL || a.start("dal", "") != nil {
				c.cancelLaunchLocked("dal")
				return
			}
			a.ownDAL = true
		}
		return
	}
	if s.ManagedSigner != "ready" || c.managed.cancel == nil {
		if s.LaunchStage != "dal" && s.LaunchStage != "signer" {
			c.cancelLaunchLocked("signer")
			return
		}
		s.LaunchStage = "signer"
		if c.managed.cancel == nil {
			if a.ownSigner || a.start("startSigner", "confirmed") != nil {
				c.cancelLaunchLocked("signer")
				return
			}
			a.ownSigner = true
		}
		return
	}
	if a.ownBaker {
		return
	}
	s.LaunchStage = "verify"
	if verified != a {
		return
	}
	if s.Signer != "ready" || a.ledger && !c.ledgerReadyLocked(s.Report, c.managed.done) {
		c.cancelLaunchLocked("signer")
		return
	}
	if a.start("bake", "confirmed:"+a.vote) != nil {
		c.cancelLaunchLocked("failed")
		return
	}
	a.ownBaker = true
	s.LaunchStage = "baker"
}

func (c *Controller) finishLaunchLocked(code string) {
	close(c.launch.done)
	c.launch = nil
	c.s.LaunchStage, c.s.LaunchError = "", code
}

func (c *Controller) cancelLaunchLocked(code string) {
	a := c.launch
	if a == nil {
		return
	}
	c.finishLaunchLocked(code)
	if a.watch != nil && a.watch == c.watch.grant {
		c.watchBlockedLocked(time.Now(), "blocked")
	}
	// Уже запущенные вручную службы оставляем работать.
	if a.ownBaker && c.stopSigning != nil {
		c.stopSigning()
	}
	if a.ownSigner {
		c.stopManagedSignerLocked()
	}
	if a.ownDAL && c.stopAux != nil {
		c.stopAux()
	}
}
