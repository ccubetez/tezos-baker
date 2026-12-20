package control

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/payouts"
	"baker/internal/rewards"
)

type participantService struct {
	cache *participantCache
	fetch func(context.Context, string, string) (rewards.Roster, error)
}

type participantCache struct {
	loaded       bool
	history      *participantHistory
	next, manual time.Time
	cancel       context.CancelFunc
	problem      string
	revision     string
	ledger       *payouts.Book
}

// При обычном опросе интерфейса не передаём историю тысяч адресов.
// Новая ревизия нужна только при смене данных или журнала выплат.
type DirectoryStatus struct {
	Enabled, Busy, CanRefresh bool
	Status, Revision          string
}
type Directory struct {
	*participantHistory
	Revision string
	Payouts  *PayoutState `json:",omitempty"`
}

func (c *Controller) participantsEnabledLocked() bool {
	cfg := c.s.Config
	return cfg.ParticipantsAddress != "" && cfg.ParticipantsAddress == cfg.Address && cfg.Network == c.s.NetworkName && cfg.Network == chain.Current().Name && c.s.NetworkID == chain.Current().ID && !c.switching && c.ctx.Err() == nil
}

func (c *Controller) participantStatusLocked(now time.Time) DirectoryStatus {
	if !c.participantsEnabledLocked() {
		return DirectoryStatus{Status: "off"}
	}
	s := DirectoryStatus{Enabled: true, Status: "waiting"}
	p := c.participants.cache
	if p == nil {
		return s
	}
	s.Busy = p.cancel != nil
	s.CanRefresh = !s.Busy && !now.Before(p.manual) && c.freshReportLocked(now)
	if p.history != nil {
		var book *payouts.Book
		if cache := c.payments.cache; cache != nil && cache.network == c.s.Config.Network && cache.address == c.s.Config.Address {
			book = cache.book
		}
		if p.ledger != book {
			p.ledger = book
			p.revision = rand.Text()
		}
		s.Revision = p.revision
		s.Status = "ready"
		age := now.Unix() - p.history.end()
		if age > 20*60 || age < -60 {
			s.Status = "stale"
		}
	}
	if p.problem != "" {
		s.Status = p.problem
	}
	if s.Busy {
		s.Status = "loading"
	}
	return s
}

func (c *Controller) clearParticipantsLocked() {
	if p := c.participants.cache; p != nil && p.cancel != nil {
		p.cancel()
	}
	c.participants.cache = nil
}

func (c *Controller) participantCommandLocked(value string) error {
	cfg := c.s.Config
	if cfg.Network != chain.Current().Name || !account.Valid(cfg.Address) {
		return notReady
	}
	target := ":" + cfg.Network + ":" + cfg.Address
	switch value {
	case "on" + target:
		cfg.ParticipantsAddress = cfg.Address
	case "off" + target:
		cfg.ParticipantsAddress = ""
	case "refresh" + target:
		if !c.participantStatusLocked(time.Now()).CanRefresh {
			return notReady
		}
		c.participants.cache.next = time.Time{}
		c.refreshParticipantsLocked()
		return nil
	default:
		return notReady
	}
	if err := c.save(cfg); err != nil {
		return err
	}
	c.refreshParticipantsLocked()
	return nil
}

// Первое чтение локального журнала возможно до запуска узла. Публичный
// адрес уходит в TzKT только после согласия и проверки свежего узла.
func (c *Controller) refreshParticipantsLocked() {
	if !c.participantsEnabledLocked() {
		return
	}
	now := time.Now()
	cfg := c.s.Config
	if c.participants.cache == nil {
		c.participants.cache = &participantCache{}
	}
	p := c.participants.cache
	if p.cancel != nil || now.Before(p.next) {
		return
	}
	fetch := c.participants.fetch
	if fetch == nil {
		fetch = rewards.Participants
	}
	load := !p.loaded
	if !load && !c.freshReportLocked(now) {
		return
	}
	ctx, cancel := context.WithTimeout(c.ctx, time.Minute)
	p.cancel = cancel
	old := p.history
	c.spawn(func() {
		defer cancel()
		var err error
		if load {
			old, err = loadParticipants(c.home, cfg.Network, cfg.Address, time.Now())
		}
		c.mu.Lock()
		live := func() bool {
			return c.participants.cache == p && c.participantsEnabledLocked() && cfg.Network == c.s.Config.Network && cfg.Address == c.s.Config.Address
		}
		if !live() {
			c.mu.Unlock()
			return
		}
		if err != nil {
			p.cancel = nil
			p.problem = "storage"
			p.next = time.Now().Add(2 * time.Minute)
			p.manual = time.Now().Add(15 * time.Second)
			c.mu.Unlock()
			return
		}
		if load {
			p.loaded = true
			p.problem = ""
			if old != nil {
				p.history = old
				p.revision = rand.Text()
				p.next = time.Unix(old.end(), 0).Add(15 * time.Minute)
			}
		}
		if !c.freshReportLocked(time.Now()) || time.Now().Before(p.next) {
			p.cancel = nil
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()
		roster, err := fetch(ctx, cfg.Network, cfg.Address)
		var next *participantHistory
		if err == nil {
			next, err = mergeParticipants(ctx, old, cfg.Network, cfg.Address, roster, time.Now())
		}
		var stage string
		if err == nil && ctx.Err() == nil {
			stage, err = stageParticipants(c.home, next)
			if stage != "" {
				defer os.Remove(stage)
			}
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if !live() {
			return
		}
		p.cancel = nil
		p.next = time.Now().Add(2 * time.Minute)
		p.manual = time.Now().Add(15 * time.Second)
		if !c.freshReportLocked(time.Now()) {
			p.problem = "waiting"
			return
		}
		switch {
		case errors.Is(err, historyErr):
			p.problem = "storage"
		case errors.Is(err, rewards.ErrRosterLimit):
			p.problem = "limitExceeded"
			p.next = time.Now().Add(15 * time.Minute)
		case errors.Is(err, rewards.ErrStale):
			p.problem = "stale"
		case err != nil || ctx.Err() != nil:
			p.problem = "error"
		case os.Rename(stage, historyPath(c.home, cfg.Network, cfg.Address)) != nil:
			p.problem = "storage"
		default:
			// После перезапуска первый ответ может прийти до опроса календаря.
			// Сравним с последней локальной выборкой, если она есть.
			if old != nil && next != old {
				if e := c.centerLocked(); e.roster == nil {
					e.roster = old
				}
			}
			p.history = next
			p.problem = ""
			p.revision = rand.Text()
			p.next = time.Now().Add(15 * time.Minute)
		}
	})
}

// Привязка журнала к ревизии не даёт старому окну экспортировать
// изменившиеся суммы. Для просмотра не создаём пакет операций Temple.
func (c *Controller) Directory() *Directory {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.participantsEnabledLocked() || c.participants.cache == nil || c.participants.cache.history == nil {
		return nil
	}
	// Первая загрузка книги уточняет содержимое ещё не выданного снимка.
	initial := c.payments.cache == nil && c.participants.cache.ledger == nil
	cache := c.paymentCacheLocked()
	if initial {
		c.participants.cache.ledger = cache.book
	}
	status := c.participantStatusLocked(time.Now())
	d := &Directory{participantHistory: c.participants.cache.history, Revision: status.Revision}
	if book := cache.book; book != nil && len(book.Cycles) > 0 {
		d.Payouts = &PayoutState{Due: book.Due(), Batches: book.Batches}
	}
	return d
}
