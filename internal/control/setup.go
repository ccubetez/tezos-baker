package control

import (
	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/octez"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func ValidLanguage(lang string) bool {
	switch lang {
	case "ru", "en", "es", "fr", "ja":
		return true
	}
	return false
}
func (c *Controller) SetLanguage(lang string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ValidLanguage(lang) {
		c.s.Language = lang
	}
}

func wizardMode(mode string) bool {
	switch mode {
	case "welcome", "new", "existing", "dashboard":
		return true
	}
	return false
}
func loadConfig(home, name string) (Config, error) {
	cfg := Config{Root: filepath.Join(home, name), Policy: "off", Wizard: "welcome"}
	if _, err := chain.Lookup(name); err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(filepath.Join(home, "config.json"))
	if os.IsNotExist(err) {
		return cfg, nil
	}
	cfg.Wizard = "new"
	if err != nil || json.Unmarshal(data, &cfg) != nil || !wizardMode(cfg.Wizard) ||
		!filepath.IsAbs(cfg.Root) || filepath.Clean(cfg.Root) != cfg.Root || filepath.Base(cfg.Root) != name ||
		!octez.ValidNodeFolder(cfg.NodeFolder) || cfg.Address != "" && !account.Valid(cfg.Address) ||
		cfg.Wizard == "existing" && !cfg.WatchOnly || cfg.Wizard == "new" && cfg.WatchOnly ||
		cfg.Network != "" && cfg.Network != name || name == "mainnet" && cfg.Network != "mainnet" {
		return cfg, errors.New("Проверьте сохранённые настройки профиля")
	}
	if cfg.Address == "" || !localPercent.MatchString(cfg.PayoutFee) {
		cfg.PayoutFee = ""
	}
	if !cfg.Watchdog || cfg.WatchOnly || cfg.Hardware != (ledgerRef{}) {
		cfg.Recovery = false
	}
	if cfg.Network != name || cfg.ParticipantsAddress != cfg.Address {
		cfg.ParticipantsAddress = ""
	}
	if !cfg.Payments.valid(cfg) {
		cfg.Payments = payoutProfile{}
	}
	return cfg, nil
}
func ValidateProfile(home, name string) error {
	_, e := loadConfig(home, name)
	return e
}

// Перезапуск меняет процесс и оба токена. Старый контроллер не принимает команд.
func (c *Controller) SwitchProfile(persist func() error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expireSigningLocked()
	if c.ledgerActiveLocked() || c.updates.view.Task != "" || c.updates.view.Restart || c.alerts.busy || c.unlock.busy || c.switching || c.ctx.Err() != nil || c.stop != nil || c.stopSigning != nil || c.stopAux != nil || c.managed.cancel != nil || c.s.Phase != "idle" || c.s.Task != "" || c.s.Offer != nil || c.s.Wallet.Busy || c.s.LocalKey.State == "creating" || c.s.Baker != "off" || c.s.DAL != "off" {
		return busy
	}
	if !c.walletSettledLocked() {
		return attemptError
	}
	if e := persist(); e != nil {
		return e
	}
	c.clearWalletLocked()
	c.stopAlertsLocked()
	c.clearParticipantsLocked()
	c.clearGovernanceLocked()
	c.clearCenterLocked()
	c.switching = true
	return nil
}

// До сверки результата операции нельзя скрывать запись изменением адреса или профиля.
func (c *Controller) walletSettledLocked() bool {
	if c.s.Config.Address == "" {
		return true
	}
	a, err := c.attemptLocked()
	return err == nil && a == nil
}

func (c *Controller) wizardLocked(mode string) error {
	cfg := c.s.Config
	if !wizardMode(mode) {
		return errors.New("Неизвестный режим настройки")
	}
	if mode == "existing" && (c.stopSigning != nil || c.stopAux != nil || c.managed.cancel != nil || c.s.Wallet.Busy || c.s.LocalKey.State == "creating") {
		return busy
	}
	if mode == "existing" || mode == "new" && cfg.WatchOnly {
		if c.hasUnlockLocked() {
			return busy
		}
		if !c.walletSettledLocked() {
			return attemptError
		}
		if mode == "new" && cfg.Wizard != "welcome" {
			return errors.New("Сначала выйдите из режима наблюдения")
		}
		if mode == "new" {
			// Не переводим наблюдаемый адрес в режим подписи автоматически.
			cfg.Address = ""
			cfg.FirstEvidence = ""
			cfg.RemindCycle = 0
			cfg.RemindKey = ""
			c.s.Report = nil
			c.s.Signer = "unknown"
			c.s.AccountError = ""
		}
		cfg.WatchOnly = mode == "existing"
		c.clearWalletLocked()
	}
	cfg.Wizard = mode
	return c.save(cfg)
}

// И настройка, и доставка напоминания требуют свежего блока выбранной сети.
func (c *Controller) reminderReadyLocked(r account.Report) bool {
	age := time.Since(c.s.Node.HeadTime)
	return c.s.Phase == "ready" && c.s.Node.Synced && c.s.Node.ChainID == octez.ChainID &&
		age >= -15*time.Second && age <= time.Minute && c.s.LocalKey.State == "ready" &&
		r.Address != "" && r.Address == c.s.Config.Address
}

func (c *Controller) remindLocked(value string) error {
	cfg, r := c.s.Config, c.s.Report
	if value == "off" {
		cfg.RemindCycle = 0
		cfg.RemindKey = ""
	} else {
		if value != "on" || r == nil || !c.reminderReadyLocked(*r) ||
			r.Pending == "" || r.Pending != c.s.LocalKey.Address || r.PendingCount != 1 || r.PendingCycle <= r.Cycle {
			return notReady
		}
		cfg.RemindCycle = r.PendingCycle
		cfg.RemindKey = r.Pending
	}
	c.s.Notification = ""
	return c.save(cfg)
}
func (c *Controller) onDelegateLocked(r account.Report) {
	cfg := c.s.Config
	c.s.Wallet.Cycle = r.Cycle
	if cfg.RemindCycle > 0 && r.Cycle >= cfg.RemindCycle && r.Consensus != "" &&
		r.Consensus == cfg.RemindKey && r.Consensus == c.s.LocalKey.Address && c.reminderReadyLocked(r) {
		cycle, lang := cfg.RemindCycle, c.s.Language
		cfg.RemindCycle = 0
		cfg.RemindKey = ""
		if err := c.save(cfg); err == nil {
			c.s.Notification = "active"
			notify := c.notifyActivation
			c.spawn(func() {
				if notify == nil || notify(lang, chain.Current().Title, cycle) != nil {
					c.mu.Lock()
					defer c.mu.Unlock()
					if c.s.Config.Address == r.Address && c.s.Notification == "active" {
						c.s.Notification = "inApp"
					}
				}
			})
		}
	}
	// Сверяем запись даже если пользователь закрыл вкладку сразу после подписи.
	if c.s.Wallet.Busy || r.Level <= 0 || r.Address != cfg.Address {
		return
	}
	a, err := c.attemptLocked()
	if err != nil || a == nil || r.Level <= a.Level {
		return
	}
	w := account.WalletInfo{Level: r.Level, Pending: r.Pending, Active: r.Consensus, Policy: r.Policy}
	if a.Kind == "stake" {
		whole, part, _ := strings.Cut(r.Staked, ".")
		if whole == "" || len(part) > 6 {
			return
		}
		w.Staked = strings.TrimLeft(whole+part+strings.Repeat("0", 6-len(part)), "0")
		if w.Staked == "" {
			w.Staked = "0"
		}
	}
	if reflects(w, a) && c.recordLocked(WalletAttempt{Status: "cleared"}) == nil {
		if a.Kind == "policy" && c.wallet.intent == "policy" {
			c.wallet.recovery = true
		}
		c.s.Wallet.Message = "Локальный узел подтвердил изменение состояния делегата."
		c.event(c.s.Wallet.Message)
	}
}

func networkText(text string) string {
	if chain.Current().Name != "mainnet" {
		return text
	}
	return strings.NewReplacer("Shadownet", "Mainnet", "shadownet", "mainnet", "тестовых XTZ", "XTZ", "тестовые XTZ", "XTZ").Replace(text)
}

func LocalMessage(err error) string { return networkText(err.Error()) }
