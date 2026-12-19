package control

import (
	"context"
	"errors"
	"os"
	"time"

	"baker/internal/account"
	"baker/internal/desktop"
	"baker/internal/octez"
	"baker/internal/services"
)

type managedProcess struct {
	cancel context.CancelFunc
	prompt func(context.Context) (*os.File, error)
}

// Проверяем делегата отдельно от стейка и активации ключа. До активации
// подписант можно проверить, но разрешение на бейкинг это не даёт.
func (c *Controller) signerEligibleLocked(addr string, key account.LocalKey) bool {
	st := &c.s
	rep := st.Report
	age := time.Since(st.Node.HeadTime)
	return !st.Config.WatchOnly && (st.Config.Network != "mainnet" || (rep != nil && rep.Ready && !rep.Forbidden && time.Since(rep.HeadTime) <= time.Minute && time.Since(rep.HeadTime) >= -15*time.Second && rep.Consensus == key.Address && rep.PendingCount == 0 && rep.Pending == "" && st.Node.Protocol == account.BindProtocol)) && c.stop != nil && st.Task == "node" && st.Phase == "ready" && st.Node.Synced &&
		st.Node.ChainID == octez.ChainID && age <= time.Minute && age >= -15*time.Second &&
		rep != nil && rep.Delegate == "active" && rep.Address == addr && addr == st.Config.Address &&
		account.Valid(addr) && key.State == "ready" && key.Address != addr && st.LocalKey == key
}

// Вызывается под c.mu. Входные данные API не содержат пароль или путь к ключу.
func (c *Controller) manageSigner(cmd, value string) error {
	if cmd == "stopSigner" && value == "" {
		if c.stopSigning != nil {
			return errors.New("Сначала остановите бейкер")
		}
		c.stopManagedSignerLocked()
		return nil
	}
	if cmd != "startSigner" || value != "confirmed" {
		return errors.New("Подтвердите условия запуска локального подписанта")
	}
	if c.managed.cancel != nil || c.stopSigning != nil {
		return busy
	}
	addr, key := c.s.Config.Address, c.s.LocalKey
	if !c.signerEligibleLocked(addr, key) {
		return errors.New("Нужны синхронизированный узел Shadownet, активный делегат и отдельный локальный ключ консенсуса")
	}

	if c.unlock.busy {
		return busy
	}
	c.unlock.issue = ""
	prompt := c.managed.prompt
	if prompt == nil {
		prompt = desktop.UnlockPassword
	}
	ctx, cancel := context.WithCancel(c.ctx)
	c.managed.cancel = cancel
	c.s.ManagedSigner = "starting"
	c.s.Signer = "unknown"
	c.s.ManagedSignerInfo = "Проверяем Octez Signer и локальный ключ…"
	c.spawn(func() {
		defer cancel()
		// За время диалога или работы статус сети и профиль могли измениться.
		valid := func(ready bool) bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			if ctx.Err() != nil || !c.signerEligibleLocked(addr, key) {
				return false
			}
			if ready && c.s.ManagedSigner != "ready" {
				c.s.ManagedSigner = "ready"
				c.s.ManagedSignerInfo = "Локальный подписант подтвердил публичный ключ. Адрес 127.0.0.1:6732."
				if c.s.NetworkName == "mainnet" {
					c.s.ManagedSignerInfo = "Octez Signer · Mainnet · UNIX"
				}
				c.event(c.s.ManagedSignerInfo)
				c.advanceLaunchLocked(nil)
				if ctx.Err() != nil {
					return false
				}
			}
			return true
		}
		err := c.unlockSigner(ctx, key, prompt, valid)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.stopSigning != nil {
			c.stopSigning()
		}
		if c.s.Config.Watchdog && c.watch.wantBaker && (ctx.Err() == nil || err != nil && !errors.Is(err, context.Canceled)) {
			c.watchBlockedLocked(time.Now(), "signer")
		}
		if errors.Is(err, desktop.ErrPasswordCancelled) {
			c.cancelLaunchLocked("cancelled")
		} else {
			c.cancelLaunchLocked("signer")
		}
		c.s.Signer = "unknown"
		c.managed.cancel = nil
		c.s.ManagedSigner = "off"
		switch {
		case errors.Is(err, desktop.ErrPasswordCancelled):
			c.s.ManagedSignerInfo = "Запуск подписанта отменён."
		case err != nil && !errors.Is(err, context.Canceled):
			c.s.ManagedSigner = "failed"
			c.s.ManagedSignerInfo = err.Error()
		default:
			c.s.ManagedSignerInfo = "Локальный подписант остановлен."
		}
		c.event(c.s.ManagedSignerInfo)
	})
	return nil
}

func (c *Controller) unlockSigner(ctx context.Context, key account.LocalKey, prompt func(context.Context) (*os.File, error), valid func(bool) bool) error {
	if err := services.CheckManaged(c.home, key); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return c.runWithPassword(ctx, key, prompt, valid, services.RunManaged)
}

type runSigner func(context.Context, string, account.LocalKey, *os.File, func(bool) bool) error

func (c *Controller) runWithPassword(ctx context.Context, key account.LocalKey, prompt func(context.Context) (*os.File, error), valid func(bool) bool, run runSigner) error {
	c.mu.Lock()
	saved, pending := c.s.Config.Vault, c.unlock.pending
	login := c.launch != nil && c.launch.login.Grant != ""
	useVault := saved != (vaultRef{}) && !saved.Disabled
	if (login && (!c.loginAllowedLocked(c.launch.login) || !useVault)) ||
		useVault && !saved.matches(&c.s) || pending.Token != "" && !pending.matches(&c.s) {
		c.unlock.issue = "profile"
		c.mu.Unlock()
		return errors.New("Проверьте профиль и настройки разблокировки ключа")
	}
	c.s.ManagedSignerInfo = "Введите пароль локального ключа в системном окне."
	if useVault {
		c.s.ManagedSignerInfo = "Проверяем доступ к локальному ключу…"
	}
	c.mu.Unlock()
	if !valid(false) {
		return context.Canceled
	}
	dialog, stop := context.WithTimeout(ctx, 5*time.Minute)
	var input *os.File
	var err error
	if useVault {
		input, err = c.loadPassword(dialog, saved, login)
	} else {
		input, err = prompt(dialog)
	}
	timedOut := dialog.Err() == context.DeadlineExceeded
	stop()
	if input != nil {
		defer input.Close()
	}
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case useVault && (err != nil || timedOut || input == nil):
		return c.unlockError(err)
	case timedOut:
		return errors.New("Время ввода пароля истекло. Повторите запуск подписанта.")
	case errors.Is(err, desktop.ErrPasswordCancelled):
		return desktop.ErrPasswordCancelled
	case err != nil || input == nil:
		return errors.New("Не удалось получить пароль из системного окна. Повторите запуск подписанта.")
	}
	if !valid(false) {
		return context.Canceled
	}
	c.mu.Lock()
	c.s.ManagedSignerInfo = "Запускаем Octez Signer и проверяем публичный ключ…"
	c.mu.Unlock()
	if pending.Token == "" {
		return run(ctx, c.home, key, input, valid)
	}
	pass, err := readPassword(input)
	if err != nil {
		return c.unlockError(err)
	}
	defer clear(pass)
	pipe, err := signerInput(pass)
	if err != nil {
		return c.unlockError(err)
	}
	defer pipe.Close()
	return run(ctx, c.home, key, pipe, func(ready bool) bool {
		if !ready {
			return valid(false)
		}
		return valid(false) && c.rememberPassword(ctx, pending, pass) && valid(true)
	})
}

func (c *Controller) stopManagedSignerLocked() {
	if c.managed.cancel != nil {
		if c.stopSigning != nil {
			c.stopSigning()
		}
		// До завершения дочернего процесса нельзя открыть вторую сессию
		// или запускать бейкер по прежнему результату проверки.
		c.s.ManagedSigner = "starting"
		c.s.ManagedSignerInfo = "Останавливаем локальный подписант…"
		c.managed.cancel()
	}
}
