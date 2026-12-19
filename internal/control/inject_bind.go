package control

import (
	"context"
	"errors"
	"time"

	"baker/internal/account"
	"baker/internal/octez"
)

// Ответ относится к одной вкладке и одному сохранённому намерению.
// Подпись живёт только до завершения вызова, не попадает в состояние и журнал.
func (c *Controller) submitBind(ctx context.Context, id string, d WalletAction) (WalletView, error) {
	var empty WalletView
	if d.Signature == "" || len(d.Signature) > 99 || d != (WalletAction{Cmd: "injectBind", Manager: d.Manager, ID: d.ID, Signature: d.Signature}) {
		return empty, errors.New("Неверный формат ответа Temple")
	}
	ctx, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	c.mu.Lock()
	if !c.walletValidLocked(id) || d.Manager != c.wallet.manager || !c.s.Wallet.Busy || !c.s.Wallet.Connected ||
		!time.Now().Before(c.wallet.signingUntil) || d.ID == "" || d.ID != c.wallet.request || c.stopSigning != nil || ctx.Err() != nil {
		c.mu.Unlock()
		return empty, walletExpired
	}
	key, plan, expected := c.s.LocalKey, c.wallet.plan, c.wallet.expected
	a, err := c.attemptLocked()
	if err != nil || a == nil || a.Kind != "bind" || a.Status != "review" || a.ID != d.ID || a.KeyAddress != key.Address ||
		account.ReadLocalKey(c.keyDir()) != key || plan.Payload == "" {
		c.mu.Unlock()
		return empty, attemptError
	}
	// Сначала блокируем повтор при сбое приложения или потерянном ответе узла.
	a.Status = "unknown"
	if err := c.recordLocked(*a); err != nil {
		c.mu.Unlock()
		return empty, err
	}
	c.wallet.request = ""
	c.wallet.plan = account.BindPlan{}
	c.wallet.expected = account.WalletInfo{}
	c.wallet.signingUntil = time.Now().Add(25 * time.Second)
	c.s.Wallet.Message = "Проверяем подпись и состояние Shadownet."
	c.mu.Unlock()

	allowed := func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		if ctx.Err() != nil || !c.walletValidLocked(id) || !c.s.Wallet.Connected || !c.s.Wallet.Busy || c.stopSigning != nil ||
			c.s.LocalKey != key || account.ReadLocalKey(c.keyDir()) != key || time.Now().After(c.wallet.signingUntil) {
			return false
		}
		cur, e := c.attemptLocked()
		return e == nil && cur != nil && *cur == *a
	}
	var hash string
	w, err := c.inspectWallet(ctx, rpcPort, d.Manager)
	// Между просмотром параметров и подтверждением допускается только рост высоты.
	if err != nil || w.Level < expected.Level {
		err = errors.New("Не удалось повторно проверить делегата. Операция не отправлена")
	} else {
		expected.Level = w.Level
		// Показатели стейкинга не входят в проверяемую смену ключа.
		expected.Policy, w.Policy = nil, nil
		if w != expected || w.Pending != "" || w.Active == key.Address || !allowed() {
			err = errors.New("Данные делегата или сеанс изменились. Операция не отправлена")
		} else {
			hash, err = c.injectBind(ctx, rpcPort, d.Manager, key, plan, d.Signature, allowed)
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.wallet.id != id || c.s.Config.Address != d.Manager || c.wallet.key != key.Address {
		return empty, walletExpired
	}
	st := &c.s.Wallet
	st.Busy = false
	st.Message = "Результат не подтверждён. Проверьте назначение ключа в Shadownet перед повторной попыткой."
	cur, readErr := c.attemptLocked()
	if readErr != nil || cur == nil || *cur != *a {
		return empty, attemptError
	}
	if account.ValidOperationHash(hash) {
		a.Hash = hash
		if err == nil {
			a.Status = "submitted"
		}
		if storeErr := c.recordLocked(*a); storeErr != nil {
			return empty, storeErr
		}
	} else if err == nil {
		err = attemptError
	}
	if err != nil {
		c.event(st.Message)
		return empty, err
	}
	st.Message = "Узел принял операцию. Ждём подтверждения назначения ключа в Shadownet."
	c.event(st.Message)
	return WalletView{WalletStatus: *st, Chain: octez.ChainID, KeyAddress: key.Address, PublicKey: key.PublicKey, Info: w, Attempt: a}, nil
}
