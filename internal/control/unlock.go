package control

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/desktop"
	"baker/internal/vault"
)

// В профиле только публичные ссылки. Пароль и разрешение на автозапуск
// лежат в разных записях хранилища ОС.
type vaultRef struct {
	Mode, Manager, Key, Token string
	Disabled                  bool
	Grant, Vote               string
}

type UnlockState struct {
	Mode, Error, Vote                                                          string
	Automatic, Biometric, Saved, Busy, Login, CanEnable, CanLogin, RetryDelete bool
}

type unlockSession struct {
	store       vault.Store
	pending     vaultRef
	busy        bool
	issue, vote string
}

func vaultID(fields ...string) string {
	h := sha256.Sum256([]byte(strings.Join(fields, "\x00")))
	return hex.EncodeToString(h[:])
}

func (r vaultRef) id() string {
	return vaultID("tezos-baker/v1/signer", chain.Current().ID, r.Manager, r.Key, r.Mode, r.Token)
}

func (r vaultRef) grantID() string {
	return vaultID("tezos-baker/v1/login", r.id(), r.Vote, r.Grant)
}

func (r vaultRef) matches(s *State) bool {
	n := chain.Current()
	return !s.Ledger.Selected && !s.Ledger.Busy && !r.Disabled && r.Token != "" && (r.Mode == "touch" || r.Mode == "auto") &&
		s.Config.Network == n.Name && s.NetworkID == n.ID && s.NetworkName == n.Name && !s.Config.WatchOnly &&
		account.Valid(r.Manager) && r.Manager == s.Config.Address && account.Valid(r.Key) && r.Key == s.LocalKey.Address &&
		r.Manager != r.Key && s.LocalKey.State == "ready" && s.LocalKey.PublicKey != ""
}

func (c *Controller) hasUnlockLocked() bool {
	return c.s.Config.Vault != (vaultRef{}) || c.unlock.pending != (vaultRef{}) || c.unlock.busy
}

func (c *Controller) unlockStateLocked() UnlockState {
	s, u := &c.s, &c.unlock
	if s.Ledger.Selected || c.ledgerActiveLocked() {
		return UnlockState{Mode: "manual", Busy: c.ledgerActiveLocked() || s.ManagedSigner == "starting" || c.launch != nil}
	}
	var caps vault.Caps
	if u.store != nil {
		caps = u.store.Capabilities()
	}
	r := s.Config.Vault
	view := UnlockState{Mode: "manual", Automatic: caps.Automatic, Biometric: caps.Biometric,
		Busy: u.busy || s.ManagedSigner == "starting" || c.launch != nil, Error: u.issue, Vote: u.vote}
	if r != (vaultRef{}) {
		if r.Disabled {
			view.RetryDelete = true
			if view.Error == "" && !u.busy {
				view.Error = "delete"
			}
		} else {
			view.Saved = true
			view.Mode = r.Mode
			view.Login = r.Grant != "" && s.Config.Login
			if view.Login {
				view.Vote = r.Vote
			}
			if !r.matches(s) {
				view.Error = "profile"
			}
		}
	} else if u.pending.Token != "" {
		view.Mode = u.pending.Mode
	}
	view.CanEnable = !view.Busy && !view.Saved && !view.RetryDelete && !s.Wallet.Busy &&
		c.managed.cancel == nil && c.stopSigning == nil && !c.switching &&
		(vaultRef{Mode: "auto", Token: "check", Manager: s.Config.Address, Key: s.LocalKey.Address}).matches(s)
	view.CanLogin = !view.Busy && c.canGrantLocked()
	return view
}

func (c *Controller) unlockCommandLocked(cmd, value string) error {
	s, u := &c.s, &c.unlock
	if s.Ledger.Selected || c.ledgerActiveLocked() {
		return notReady
	}
	view := c.unlockStateLocked()
	if view.Busy {
		return busy
	}
	if cmd == "forgetUnlock" && value == "" {
		return c.forgetLocked()
	}
	if cmd == "autoBake" && value == "off" {
		return c.revokeLoginLocked()
	}
	prefix := "confirmed"
	if s.NetworkName == "mainnet" {
		prefix = "confirmed-mainnet"
	}
	if s.LaunchNonce == "" || !c.walletSettledLocked() {
		return notReady
	}
	if cmd == "autoBake" {
		if !view.CanLogin || value != strings.Join([]string{prefix, s.NetworkID, s.Config.Address, s.LocalKey.Address, u.vote, s.NetworkName, s.LaunchNonce}, ":") {
			return notReady
		}
		return c.grantLoginLocked()
	}
	if cmd != "unlockMode" || !view.CanEnable {
		return notReady
	}
	fields := strings.Split(value, ":")
	if len(fields) != 6 || fields[1] != s.NetworkID || fields[2] != s.Config.Address || fields[3] != s.LocalKey.Address ||
		fields[5] != s.LaunchNonce || !(fields[4] == "auto" && view.Automatic && fields[0] == prefix ||
		fields[4] == "touch" && view.Biometric && fields[0] == "confirmed") {
		return notReady
	}
	// Решение до проверки пароля живёт только в этом процессе.
	u.pending = vaultRef{Mode: fields[4], Manager: fields[2], Key: fields[3], Token: rand.Text()}
	u.issue = ""
	s.LaunchNonce = rand.Text()
	return nil
}

// Сначала запрещаем чтение, затем удаляем. Если связка заблокирована,
// сохраняем ссылку для повтора удаления, но больше не используем её для входа.
func (c *Controller) forgetLocked() error {
	cfg := c.s.Config
	u := &c.unlock
	if cfg.Vault == (vaultRef{}) {
		u.pending, u.issue = vaultRef{}, ""
		c.s.LaunchNonce = rand.Text()
		return nil
	}
	cfg.Vault.Disabled = true
	if err := c.save(cfg); err != nil {
		return err
	}
	r := cfg.Vault
	u.busy, u.issue = true, ""
	c.s.LaunchNonce = rand.Text()
	c.spawn(func() {
		err := c.deleteItem(r.id(), r.Mode)
		if r.Grant != "" && c.deleteItem(r.grantID(), "auto") != nil {
			err = vault.ErrUnavailable
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		u.busy = false
		cfg := c.s.Config
		cfg.Vault = vaultRef{}
		if err != nil || c.save(cfg) != nil {
			u.issue = "delete"
		}
	})
	return nil
}

func (c *Controller) deleteItem(id, mode string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if c.unlock.store == nil {
		return vault.ErrUnavailable
	}
	err := c.unlock.store.Delete(ctx, id, mode)
	if errors.Is(err, vault.ErrMissing) {
		return nil
	}
	return err
}

func validPassword(pass []byte) bool {
	return len(pass) > 0 && len(pass) <= 512 && utf8.Valid(pass) && utf8.RuneCount(pass) <= 128 &&
		len(bytes.TrimSpace(pass)) != 0 && bytes.IndexFunc(pass, unicode.IsControl) == -1
}

// Один ответ в анонимный канал Octez. Параметры процесса и окружение не содержат пароль.
func signerInput(pass []byte) (*os.File, error) {
	if !validPassword(pass) {
		return nil, vault.ErrUnavailable
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, vault.ErrUnavailable
	}
	if _, err = w.Write(pass); err == nil {
		_, err = w.Write([]byte{'\n'})
	}
	w.Close()
	if err != nil {
		r.Close()
		return nil, vault.ErrUnavailable
	}
	return r, nil
}

func readPassword(in *os.File) ([]byte, error) {
	buf := make([]byte, 514)
	n, err := io.ReadFull(in, buf)
	if err != io.ErrUnexpectedEOF || n < 2 || buf[n-1] != '\n' || !validPassword(buf[:n-1]) {
		clear(buf)
		return nil, vault.ErrUnavailable
	}
	return buf[:n-1], nil
}

func (c *Controller) unlockError(err error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case errors.Is(err, vault.ErrCancelled):
		c.unlock.issue = "cancelled"
		return desktop.ErrPasswordCancelled
	case errors.Is(err, vault.ErrMissing):
		c.unlock.issue = "missing"
	default:
		c.unlock.issue = "unavailable"
	}
	return errors.New("Не удалось разблокировать локальный ключ. Проверьте системное хранилище в настройках.")
}

func (c *Controller) loadPassword(ctx context.Context, r vaultRef, login bool) (*os.File, error) {
	c.mu.Lock()
	store := c.unlock.store
	allowed := r == c.s.Config.Vault && r.matches(&c.s)
	c.mu.Unlock()
	if store == nil || !allowed {
		return nil, vault.ErrUnavailable
	}
	if login {
		marker, err := store.Load(ctx, r.grantID(), "auto")
		ok := bytes.Equal(marker, []byte(loginMarker))
		clear(marker)
		if err != nil || !ok || ctx.Err() != nil {
			return nil, vault.ErrUnavailable
		}
	}
	pass, err := store.Load(ctx, r.id(), r.Mode)
	defer clear(pass)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, vault.ErrCancelled
	}
	return signerInput(pass)
}

// Вызывается однократно, когда Octez подтвердил ожидаемый открытый ключ.
// За время обращения к ОС узел может потерять синхронизацию.
func (c *Controller) rememberPassword(ctx context.Context, r vaultRef, pass []byte) bool {
	defer clear(pass)
	c.mu.Lock()
	cfg := c.s.Config
	if ctx.Err() != nil || c.unlock.pending != r || !r.matches(&c.s) || cfg.Vault != (vaultRef{}) || c.unlock.store == nil {
		c.mu.Unlock()
		return false
	}
	// После аварийного закрытия незавершённую запись можно только удалить.
	cfg.Vault = r
	cfg.Vault.Disabled = true
	if c.save(cfg) != nil {
		c.unlock.issue = "save"
		c.mu.Unlock()
		return false
	}
	c.unlock.pending = vaultRef{}
	c.unlock.busy = true
	c.mu.Unlock()
	op, cancel := context.WithTimeout(ctx, 15*time.Second)
	err := c.unlock.store.Save(op, r.id(), r.Mode, pass)
	clear(pass)
	ok := err == nil && op.Err() == nil
	cancel()
	c.mu.Lock()
	cfg = c.s.Config
	cfg.Vault = r
	if ok && ctx.Err() == nil && r.matches(&c.s) && c.signerEligibleLocked(r.Manager, c.s.LocalKey) && c.save(cfg) == nil {
		c.unlock.busy = false
		c.mu.Unlock()
		return true
	}
	c.mu.Unlock()
	err = c.deleteItem(r.id(), r.Mode)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.unlock.busy = false
	cfg = c.s.Config
	cfg.Vault = vaultRef{}
	if err != nil || c.save(cfg) != nil {
		c.unlock.issue = "delete"
	} else {
		c.unlock.issue = "save"
	}
	return false
}
