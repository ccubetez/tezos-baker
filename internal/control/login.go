package control

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"time"

	"baker/internal/power"
)

const loginMarker = "Tezos Baker login approval v1"

func validVote(vote string) bool { return vote == "pass" || vote == "on" || vote == "off" }

func (c *Controller) canGrantLocked() bool {
	s, r := &c.s, c.s.Config.Vault
	return r.matches(s) && r.Mode == "auto" && r.Grant == "" && s.Config.Login && s.Config.Resume &&
		c.unlock.store != nil && c.unlock.store.Capabilities().Automatic && validVote(c.unlock.vote) &&
		s.Baker == "running" && c.stopSigning != nil && s.ManagedSigner == "ready" && c.managed.cancel != nil &&
		s.Signer == "ready" && s.DAL == "ready" && s.DALPeers > 0 && c.stopAux != nil && c.launch == nil &&
		c.validLaunchLocked(&launchAttempt{network: s.NetworkName, address: s.Config.Address, key: s.LocalKey})
}

// Вторая запись в хранилище привязана к голосу и профилю. Изменения
// config.json недостаточно для перехода от сохранения пароля к подписи при входе.
func (c *Controller) grantLoginLocked() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// Обновляем и старую запись 0.2.0, которая запускала только узел.
	if err = power.SetLogin(true, exe); err != nil {
		return err
	}
	r := c.s.Config.Vault
	r.Grant, r.Vote = rand.Text(), c.unlock.vote
	c.unlock.busy, c.unlock.issue = true, ""
	nonce := rand.Text()
	c.s.LaunchNonce = nonce
	c.spawn(func() {
		op, cancel := context.WithTimeout(c.ctx, 15*time.Second)
		err := c.unlock.store.Save(op, r.grantID(), "auto", []byte(loginMarker))
		ok := err == nil && op.Err() == nil
		cancel()
		c.mu.Lock()
		cfg := c.s.Config
		cfg.Vault = r
		if ok && c.s.LaunchNonce == nonce && c.canGrantLocked() && c.unlock.vote == r.Vote && c.save(cfg) == nil {
			c.unlock.busy = false
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()
		_ = c.deleteItem(r.grantID(), "auto")
		c.mu.Lock()
		c.unlock.busy, c.unlock.issue = false, "login"
		c.mu.Unlock()
	})
	return nil
}

func (c *Controller) revokeLoginLocked() error {
	cfg := c.s.Config
	r := cfg.Vault
	if r.Grant == "" || r.Disabled {
		return nil
	}
	cfg.Vault.Grant, cfg.Vault.Vote = "", ""
	err := c.save(cfg)
	// При ошибке записи запрещаем автоматический вход в памяти и удаляем
	// подтверждение из связки независимо от состояния диска.
	c.s.Config.Vault = cfg.Vault
	c.s.LaunchNonce = rand.Text()
	c.unlock.busy, c.unlock.issue = true, ""
	c.spawn(func() {
		failure := c.deleteItem(r.grantID(), "auto")
		c.mu.Lock()
		defer c.mu.Unlock()
		c.unlock.busy = false
		if failure != nil || err != nil {
			c.unlock.issue = "login"
		}
		if failure != nil && err != nil && power.SetLogin(false, "") == nil {
			c.s.Config.Login = false
		}
	})
	return err
}

func (c *Controller) loginAllowedLocked(r vaultRef) bool {
	s := &c.s
	return r == s.Config.Vault && r.matches(s) && r.Mode == "auto" && r.Grant != "" && validVote(r.Vote) &&
		s.Config.Login && s.Config.Resume && c.unlock.store != nil && c.unlock.store.Capabilities().Automatic && !c.unlock.busy
}

// Только новая запись ОС. Обычный запуск, открытие окна, смена профиля
// и старый --background не получают права подписи.
func (c *Controller) startAtLoginLocked(start func(string, string) error) bool {
	s, r := &c.s, c.s.Config.Vault
	if s.Ledger.Selected || s.Ledger.Busy || r.Grant == "" || r.Disabled || !s.Config.Login || !s.Config.Resume {
		return false
	}
	request := strings.Join([]string{"confirmed", s.NetworkID, s.Config.Address, s.LocalKey.Address, "", r.Vote, s.NetworkName, s.LaunchNonce}, ":")
	if !c.loginAllowedLocked(r) || c.startLaunchLocked(request, true, start) != nil {
		c.unlock.issue = "login"
		return false
	}
	c.launch.login = r
	return true
}
