package control

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/payouts"
	"baker/internal/rewards"
)

const maxPayout = 1<<53 - 1

var (
	payoutChanged  = errors.New("Данные выплат изменились. Обновите раздел «Выплаты» и проверьте пакет заново")
	payoutStorage  = errors.New("Не удалось проверить журнал выплат. Восстановите папку профиля из резервной копии и перезапустите приложение")
	payoutBalance  = errors.New("Недостаточно свободных XTZ для пакета и сетевых комиссий")
	payoutSettings = errors.New("Проверьте сеть, адрес, комиссию, минимум и первый завершённый цикл")
)

// Согласие на расчёт не даёт прав на отправку. Оно привязано к профилю.
type payoutProfile struct {
	Network, Address string
	Enabled          bool
	Start, Minimum   int64
}

func (p payoutProfile) valid(cfg Config) bool {
	return p.Network == cfg.Network && account.Valid(cfg.Address) && p.Address == cfg.Address && p.Start >= 0 && p.Start < 1<<31 &&
		p.Minimum >= 0 && p.Minimum <= maxPayout && (!p.Enabled || !cfg.WatchOnly && localPercent.MatchString(cfg.PayoutFee))
}

type PayoutState struct {
	Enabled, Busy, Ready bool
	Minimum, Problem     string
	Start                int64
	Cycles               []rewards.Split
	Batches              []payouts.Batch
	Due                  []payouts.Debt
	Next, Pending        *payouts.Batch
}
type payoutService struct {
	cache     *payoutCache
	calculate func(context.Context, string, string, int64, int64) (rewards.Split, error)
	confirm   func(context.Context, string, string, string, []rewards.Transfer, int, int64) (bool, error)
}
type payoutCache struct {
	network, address    string
	book                *payouts.Book
	cancel              context.CancelFunc
	nextCalc, nextCheck time.Time
	problem             string
}

func (c *Controller) clearPayoutsLocked() {
	if p := c.payments.cache; p != nil && p.cancel != nil {
		p.cancel()
	}
	c.payments.cache = nil
	// При смене условий старый запрос на проверку нельзя отправить.
	if c.wallet.intent == "payout" && !c.s.Wallet.Busy {
		c.clearWalletLocked()
	}
}
func (c *Controller) paymentCacheLocked() *payoutCache {
	cfg := c.s.Config
	p := c.payments.cache
	if p == nil || p.network != cfg.Network || p.address != cfg.Address {
		c.clearPayoutsLocked()
		p = &payoutCache{network: cfg.Network, address: cfg.Address}
		c.payments.cache = p
		if account.Valid(cfg.Address) && cfg.Network == chain.Current().Name {
			b, err := payouts.Load(c.home, cfg.Network, cfg.Address)
			if err != nil {
				p.problem = "ledger"
			} else {
				p.book = b
			}
		}
	}
	return p
}
func (p *payoutCache) accept(book *payouts.Book, err error) error {
	if err != nil {
		if errors.Is(err, payouts.ErrStorage) {
			p.problem = "ledger"
			p.book = nil
			return payoutStorage
		}
		p.problem = "invalid"
		return payoutChanged
	}
	p.book = book
	p.problem = ""
	return nil
}
func (c *Controller) payoutReadyLocked() bool {
	return !c.switching && c.ctx.Err() == nil && c.s.Task == "node" && c.policyReadyLocked() && account.Valid(c.s.Config.Address) && !c.s.Config.WatchOnly
}

func (c *Controller) payoutViewLocked() *PayoutState {
	cfg := c.s.Config
	p := c.paymentCacheLocked()
	v := &PayoutState{Ready: c.payoutReadyLocked(), Busy: p.cancel != nil, Minimum: "1000000", Problem: p.problem}
	if v.Ready && c.s.Report.Cycle > 0 {
		v.Start = c.s.Report.Cycle - 1
	}
	if cfg.Payments.valid(cfg) {
		v.Start = cfg.Payments.Start
		v.Enabled = cfg.Payments.Enabled
		v.Minimum = strconv.FormatInt(cfg.Payments.Minimum, 10)
	}
	if p.book == nil {
		return v
	}
	v.Cycles = p.book.Cycles
	v.Batches = p.book.Batches
	if len(v.Cycles) > 0 {
		v.Start = v.Cycles[0].Cycle
	}
	v.Due = p.book.Due()
	v.Pending = p.book.Pending()
	if v.Enabled && v.Ready && !v.Busy && !c.s.Wallet.Busy && v.Problem == "" && len(v.Cycles) > 0 &&
		v.Cycles[len(v.Cycles)-1].Cycle == c.s.Report.Cycle-1 && c.walletSettledLocked() {
		v.Next = p.book.Next(cfg.Payments.Minimum)
	}
	return v
}

func payoutBasisPoints(value string) (int64, bool) {
	if !localPercent.MatchString(value) {
		return 0, false
	}
	whole, frac, _ := strings.Cut(value, ".")
	num, e := strconv.ParseInt(whole+(frac + "00")[:2], 10, 64)
	return num, e == nil && num >= 0 && num <= 10000
}

func (c *Controller) payoutCommandLocked(cmd, value string) error {
	cfg := c.s.Config
	if cfg.WatchOnly || !account.Valid(cfg.Address) || cfg.Network != chain.Current().Name || c.s.Wallet.Busy {
		return payoutChanged
	}
	p := c.paymentCacheLocked()
	parts := strings.Split(value, ":")
	if cmd == "payoutSetup" {
		if len(parts) != 6 || parts[0] != cfg.Network || parts[1] != cfg.Address || (parts[2] != "on" && parts[2] != "off") || parts[5] != cfg.PayoutFee {
			return payoutSettings
		}
		if parts[2] == "off" {
			cfg.Payments.Enabled = false
			return c.save(cfg)
		}
		if p.book == nil {
			return payoutStorage
		}
		start, ok := parseMutez(parts[3])
		min, valid := parseMutez(parts[4])
		if !c.payoutReadyLocked() || !ok || !valid || min > maxPayout || !localPercent.MatchString(cfg.PayoutFee) || start >= c.s.Report.Cycle {
			return payoutSettings
		}
		if len(p.book.Cycles) == 0 {
			if start < c.s.Report.Cycle-60 {
				return payoutSettings
			}
		} else if start != p.book.Cycles[0].Cycle {
			return payoutSettings
		}
		cfg.Payments = payoutProfile{Network: cfg.Network, Address: cfg.Address, Enabled: true, Start: start, Minimum: min}
		if err := c.save(cfg); err != nil {
			return err
		}
		c.refreshPayoutsLocked()
		return nil
	}
	if p.book == nil {
		return payoutStorage
	}
	if p.cancel != nil {
		return busy
	}
	a := p.book.Pending()
	if cmd == "payoutDismiss" {
		if len(parts) != 2 || parts[1] != "NOT_PAID" || a == nil || a.ID != parts[0] || a.Hash != "" {
			return payoutChanged
		}
		if err := p.accept(p.book.Resolve(a.ID)); err != nil {
			return err
		}
		if c.wallet.intent == "payout" {
			c.clearWalletLocked()
		}
		return nil
	}
	if !cfg.Payments.Enabled || !cfg.Payments.valid(cfg) || !c.payoutReadyLocked() {
		return payoutChanged
	}
	switch cmd {
	case "payoutRefresh":
		if value != cfg.Network+":"+cfg.Address {
			return payoutChanged
		}
		p.nextCalc, p.nextCheck = time.Time{}, time.Time{}
		p.problem = ""
		c.refreshPayoutsLocked()
	case "payoutVerify":
		if len(parts) != 2 || a == nil || a.ID != parts[0] {
			return payoutChanged
		}
		hash := parts[1]
		if hash == "" {
			hash = a.Hash
		}
		if !account.ValidOperationHash(hash) || (a.Hash != "" && a.Hash != hash) {
			return payoutChanged
		}
		c.verifyPayoutLocked(p, a, hash)
	default:
		return payoutChanged
	}
	return nil
}

// Очередь следует за локальным циклом. Один запрос за раз, без пропусков.
// Пока TzKT отвечает, подпись, остановка узла и интерфейс остаются доступны.
func (c *Controller) refreshPayoutsLocked() {
	cfg := c.s.Config
	opts := cfg.Payments
	if !opts.Enabled || !opts.valid(cfg) || !c.payoutReadyLocked() || c.s.Wallet.Busy {
		return
	}
	p := c.paymentCacheLocked()
	if p.cancel != nil || p.book == nil {
		return
	}
	now := time.Now()
	if a := p.book.Pending(); a != nil && a.Hash != "" && !now.Before(p.nextCheck) {
		c.verifyPayoutLocked(p, a, a.Hash)
		return
	}
	cycle := opts.Start
	if n := len(p.book.Cycles); n > 0 {
		cycle = p.book.Cycles[n-1].Cycle + 1
	}
	if cycle >= c.s.Report.Cycle || now.Before(p.nextCalc) {
		return
	}
	bps, valid := payoutBasisPoints(cfg.PayoutFee)
	if !valid {
		return
	}
	calc := c.payments.calculate
	if calc == nil {
		calc = rewards.Calculate
	}
	ctx, cancel := context.WithTimeout(c.ctx, 55*time.Second)
	p.cancel = cancel
	c.spawn(func() {
		defer cancel()
		split, err := calc(ctx, cfg.Network, cfg.Address, cycle, bps)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.payments.cache != p {
			return
		}
		p.cancel = nil
		p.nextCalc = time.Now().Add(60 * time.Second)
		switch {
		case c.ctx.Err() != nil || !c.payoutReadyLocked() || c.s.Report.Cycle <= cycle:
			p.problem = "offline"
		case errors.Is(err, rewards.ErrNotFinal):
			p.problem = "notFinal"
		case errors.Is(err, rewards.ErrInvalid) || errors.Is(err, rewards.ErrNetwork):
			p.problem = "invalid"
		case ctx.Err() != nil || err != nil:
			p.problem = "unavailable"
		case split.Cycle != cycle || split.FeeBPS != bps:
			p.problem = "invalid"
		default:
			if p.accept(p.book.Append(split)) == nil {
				p.nextCalc = time.Time{}
				c.refreshPayoutsLocked()
			}
		}
	})
}

func (c *Controller) verifyPayoutLocked(p *payoutCache, a *payouts.Batch, hash string) {
	check := c.payments.confirm
	if check == nil {
		check = rewards.ConfirmPayout
	}
	ctx, cancel := context.WithTimeout(c.ctx, 35*time.Second)
	p.cancel = cancel
	c.spawn(func() {
		defer cancel()
		ok, err := check(ctx, p.network, p.address, hash, a.Lines, rpcPort, a.Level)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.payments.cache != p {
			return
		}
		p.cancel = nil
		p.nextCheck = time.Now().Add(30 * time.Second)
		if ctx.Err() != nil || !c.payoutReadyLocked() || p.book == nil {
			p.problem = "verify"
			return
		}
		// Вручную введённый хеш принимаем лишь для подтверждения платежа.
		// Освободить пакет после отката может только хеш, полученный от Temple.
		status := "paid"
		if errors.Is(err, rewards.ErrFailed) && a.Hash == hash && !ok {
			status = "failed"
		} else if err != nil || !ok {
			p.problem = "verify"
			return
		}
		if p.accept(p.book.Result(a.ID, status, hash)) == nil {
			p.nextCheck = time.Time{}
			c.refreshPayoutsLocked()
		}
	})
}
