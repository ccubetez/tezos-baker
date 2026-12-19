package control

import (
	"context"
	"errors"
	"slices"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/rewards"
)

// Доверенная часть сеанса — сохранённый план. Вкладка не определяет
// получателей, не передаёт суммы и не получает доступ к ключу консенсуса.
type WalletPayout struct {
	ID, Total     string
	Cycle, FeeBPS int64
	Lines         []rewards.Transfer
}

func (c *Controller) startPayoutLocked(id, batchID string) error {
	if id == "" || batchID == "" || !c.walletReadyForLocked("payout") {
		return payoutChanged
	}
	v := c.payoutViewLocked()
	if v.Next == nil || v.Next.ID != batchID {
		return payoutChanged
	}
	c.wallet = walletSession{intent: "payout", id: id, manager: c.s.Config.Address, payout: v.Next, expires: time.Now().Add(WalletTTL)}
	c.s.Wallet = WalletStatus{Address: c.wallet.manager, Cycle: c.s.Report.Cycle}
	return nil
}

func (c *Controller) validPaymentSession(id string) bool {
	w := &c.wallet
	cfg := c.s.Config
	return id != "" && w.id == id && w.intent == "payout" && w.payout != nil && w.manager == cfg.Address &&
		cfg.Network == chain.Current().Name && cfg.Payments.Enabled && cfg.Payments.valid(cfg) && time.Now().Before(w.expires) &&
		!c.switching && c.ctx.Err() == nil
}

func (c *Controller) payoutReplyLocked(w account.WalletInfo) WalletView {
	a := c.wallet.payout
	net := chain.Current()
	return WalletView{WalletStatus: c.s.Wallet, Intent: "payout", Chain: net.ID, RPC: net.RPC, Language: c.s.Language, Info: w,
		PayoutReadOnly: c.wallet.recovery, Payout: &WalletPayout{ID: a.ID, Total: a.Total, Cycle: a.Cycle, FeeBPS: a.FeeBPS, Lines: slices.Clone(a.Lines)}}
}

// Даже при временной потере RPC сохраняем результат уже выданного запроса.
// Любая неопределённость оставляет резерв до проверки, без повторной подписи.
func (c *Controller) payoutResultLocked(d WalletAction) (WalletView, error) {
	var empty WalletView
	if d != (WalletAction{Cmd: d.Cmd, Manager: d.Manager, ID: d.ID, Hash: d.Hash}) ||
		d.ID == "" || c.wallet.request != d.ID || c.wallet.recovery || c.wallet.payout.ID != d.ID ||
		(d.Cmd != "submitted" && d.Hash != "") || (d.Cmd == "submitted" && !account.ValidOperationHash(d.Hash)) {
		return empty, payoutChanged
	}
	p := c.paymentCacheLocked()
	if p.book == nil {
		return empty, payoutStorage
	}
	if err := p.accept(p.book.Result(d.ID, d.Cmd, d.Hash)); err != nil {
		return empty, err
	}
	c.wallet.request = ""
	c.wallet.recovery = true
	c.s.Wallet.Busy = false
	c.refreshPayoutsLocked()
	return c.payoutReplyLocked(account.WalletInfo{}), nil
}

func (c *Controller) payoutCall(ctx context.Context, id string, d WalletAction) (WalletView, error) {
	var empty WalletView
	c.mu.Lock()
	if !c.validPaymentSession(id) {
		c.mu.Unlock()
		return empty, walletExpired
	}
	addr := c.wallet.manager
	if d.Cmd != "info" && d.Manager != addr {
		c.mu.Unlock()
		return empty, payoutChanged
	}
	switch d.Cmd {
	case "submitted", "unknown", "rejected":
		defer c.mu.Unlock()
		return c.payoutResultLocked(d)
	case "disconnect", "connected", "info":
		if d != (WalletAction{Cmd: d.Cmd, Manager: d.Manager}) || d.Cmd == "info" && d.Manager != "" && d.Manager != addr {
			c.mu.Unlock()
			return empty, payoutChanged
		}
		if d.Cmd == "disconnect" {
			c.s.Wallet.Connected = false
			defer c.mu.Unlock()
			return c.payoutReplyLocked(account.WalletInfo{}), nil
		}
	case "prepare":
		if d.Kind != "payout" || d.ID != c.wallet.payout.ID || d.Amount != "" || d.KeyAddress != "" || d.Policy != nil || d.Hash != "" || d.Signature != "" || c.wallet.recovery || !c.s.Wallet.Connected || c.s.Wallet.Busy {
			c.mu.Unlock()
			return empty, payoutChanged
		}
		if chain.Current().Name == "mainnet" && !d.MainnetConfirmed {
			c.mu.Unlock()
			return empty, errors.New("Подтвердите операцию с реальными XTZ в Mainnet")
		}
	default:
		c.mu.Unlock()
		return empty, payoutChanged
	}
	if !c.walletReadyForLocked("payout") {
		c.mu.Unlock()
		return empty, payoutChanged
	}
	c.mu.Unlock()
	if d.Cmd == "prepare" || d.Cmd == "connected" {
		if err := c.verifyWalletRPC(ctx); err != nil {
			return empty, err
		}
	}
	info, err := c.inspectWallet(ctx, rpcPort, addr)
	if err != nil {
		return empty, payoutChanged
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil || !c.validPaymentSession(id) || !c.walletReadyForLocked("payout") || info.Level < 1 || info.Cycle <= c.wallet.payout.Cycle {
		return empty, payoutChanged
	}
	if d.Cmd == "connected" {
		c.s.Wallet.Connected = true
	}
	if d.Cmd != "prepare" {
		if c.s.Wallet.Connected && !c.s.Wallet.Busy {
			c.wallet.expected = info
		}
		return c.payoutReplyLocked(info), nil
	}
	v := c.payoutViewLocked()
	before := c.wallet.expected
	if !c.s.Wallet.Connected || c.wallet.recovery || v.Next == nil || v.Next.ID != d.ID || info.Level < before.Level ||
		before.Level == 0 || before.Pending != info.Pending || before.Active != info.Active || d.Active != info.Active ||
		info.Cycle != d.Cycle || info.Cycle != before.Cycle || info.Cycle != c.s.Report.Cycle || info.Staked != d.Staked ||
		info.Staked != before.Staked || info.Balance != d.Balance || info.Balance != before.Balance ||
		!slices.Equal(v.Next.Lines, c.wallet.payout.Lines) || v.Next.Total != c.wallet.payout.Total {
		return empty, payoutChanged
	}
	balance, ok := parseMutez(info.Balance)
	total, amountOK := parseMutez(v.Next.Total)
	if !ok || !amountOK || total <= 0 || total >= balance {
		return empty, payoutBalance
	}
	p := c.paymentCacheLocked()
	if p.book == nil {
		return empty, payoutStorage
	}
	if err := p.accept(p.book.Prepare(d.ID, c.s.Config.Payments.Minimum, info.Level)); err != nil {
		return empty, err
	}
	c.s.Wallet.Busy = true
	c.wallet.request = d.ID
	c.wallet.signingUntil = time.Now().Add(3 * time.Minute)
	return c.payoutReplyLocked(info), nil
}
