package control

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/desktop"
	"baker/internal/platform"
)

const maxInbox = 100

var centerKinds = []string{"baked", "rewards", "delegator", "vote", "missed", "stopped", "disk", "octez", "activation", "payout", "summary"}

type CalendarItem struct {
	Kind               string
	Time, Level, Value int64
}
type EventItem struct {
	ID, Time, Value int64
	Kind            string
	Read            bool
}
type EventState struct {
	Scope, Status, Problem     string
	Testing, Tested, Native    bool
	Enabled                    []string
	PayoutAt, PayoutDays       int64
	Calendar                   []CalendarItem
	Items                      []EventItem
	Unread                     int
	Today, Yesterday           DayReport
	Phase, Proposal, Readiness string
	Updated                    int64
}

// В журнал пишутся коды, счётчики и время. Нет сырого RPC, текстов
// команд, кошелька и адресов делегаторов. Настройки относятся к профилю.
type eventBook struct {
	Version                         int
	Network, Address                string
	Native                          bool
	Disabled                        []string
	PayoutAt, PayoutDays            int64
	LastID                          int64
	Items                           []EventItem
	Report                          eventReportTracker
	Voting, Activation, LastBlock   int64
	MissCycle, MissLevel, MissCount int64
	RewardCycle                     int64
	DiskLow                         bool
	OctezTarget                     string
}

type eventSession struct {
	scope                                                           string
	book                                                            eventBook
	schedule                                                        *account.Schedule
	cancel                                                          context.CancelFunc
	next, lastManual, lastWrite, lastTest                           time.Time
	failed, dirty, broken, writeError, notifyError, testing, tested bool
	cooldown                                                        map[string]time.Time
	roster                                                          *participantHistory
	rosterCount                                                     int64
}

func (b *eventBook) file() string {
	return "events-" + b.Network + "-" + b.Address + ".json"
}

func payoutInterval(days int64) bool {
	return days == 0 || days == 1 || days == 7 || days == 14 || days == 30
}

func (b *eventBook) valid(network, address string) bool {
	if b.Version != 1 || b.Network != network || b.Address != address || !payoutInterval(b.PayoutDays) || b.PayoutAt < 0 || b.PayoutAt > 253402300799 || b.PayoutAt == 0 && b.PayoutDays != 0 ||
		len(b.Items) > maxInbox || len(b.Disabled) > len(centerKinds) || b.LastID < 0 || b.LastID >= 1<<53-1 || !b.Report.valid() || b.LastBlock < 0 || b.MissCount < 0 || b.MissLevel < 0 || b.MissCycle < 0 || b.Voting < -1 || b.Activation < -1 || b.RewardCycle < -1 || len(b.OctezTarget) > 32 {
		return false
	}
	for i, k := range b.Disabled {
		if !slices.Contains(centerKinds, k) || slices.Contains(b.Disabled[:i], k) {
			return false
		}
	}
	for i, e := range b.Items {
		if e.ID <= 0 || e.ID != b.LastID-int64(i) || e.Time <= 0 || e.Time > 253402300799 || e.Value < 0 || e.Value >= 1<<53 || !slices.Contains(centerKinds, e.Kind) {
			return false
		}
	}
	return true
}

func (c *Controller) loadEventBook(b *eventBook) error {
	if b.Network != chain.Current().Name || b.Address != "" && !account.Valid(b.Address) || c.home == "" || platform.PrivateDir(c.home) != nil {
		return notReady
	}
	f, err := os.OpenFile(filepath.Join(c.home, b.file()), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return notReady
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 64<<10 {
		return notReady
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Nlink != 1 || st.Uid != uint32(os.Getuid()) {
		return notReady
	}
	var saved eventBook
	dec := json.NewDecoder(io.LimitReader(f, (64<<10)+1))
	dec.DisallowUnknownFields()
	if dec.Decode(&saved) != nil || dec.Decode(new(any)) != io.EOF || !saved.valid(b.Network, b.Address) {
		return notReady
	}
	*b = saved
	return nil
}

func (c *Controller) centerLocked() *eventSession {
	cfg := c.s.Config
	if e := c.center; e != nil && e.book.Network == cfg.Network && e.book.Address == cfg.Address {
		return e
	}
	c.clearCenterLocked()
	e := &eventSession{scope: rand.Text(), book: eventBook{Network: cfg.Network, Address: cfg.Address, Version: 1, Voting: -1, Activation: -1, RewardCycle: -1}, cooldown: map[string]time.Time{}, rosterCount: -1}
	e.broken = c.loadEventBook(&e.book) != nil
	// При повторном добавлении адреса старые согласия на запросы не переносятся.
	if !e.broken && e.book.Report.Today.Date != "" {
		noRewards := cfg.RewardsAddress == "" || cfg.RewardsAddress != cfg.Address
		noPeople := cfg.ParticipantsAddress == "" || cfg.ParticipantsAddress != cfg.Address
		if noRewards || noPeople {
			e.revoke(noRewards, noPeople)
		}
	}
	c.center = e
	return e
}

func (c *Controller) flushCenterLocked(e *eventSession, now time.Time) bool {
	if e == nil || e.broken || e != c.center {
		return false
	}
	if !e.dirty {
		return true
	}
	b := &e.book
	e.lastWrite = now
	e.writeError = !b.valid(c.s.Config.Network, c.s.Config.Address) || platform.PrivateDir(c.home) != nil || platform.Store(c.home, b.file(), b) != nil
	e.dirty = e.writeError
	return !e.writeError
}

func (c *Controller) clearCenterLocked() {
	if e := c.center; e != nil {
		if e.cancel != nil {
			e.cancel()
		}
		c.flushCenterLocked(e, time.Now())
		c.center = nil
	}
}

func (c *Controller) centerViewLocked(now time.Time) EventState {
	e := c.centerLocked()
	b := &e.book
	v := EventState{Scope: e.scope, Status: "waiting", Native: b.Native, Enabled: []string{}, Items: append([]EventItem{}, b.Items...), Calendar: []CalendarItem{}, Tested: e.tested, Testing: e.testing, PayoutAt: b.PayoutAt, PayoutDays: b.PayoutDays, Today: b.Report.Today, Yesterday: b.Report.Yesterday, Readiness: "none"}
	if e.broken || e.writeError {
		v.Problem = "storage"
	} else if e.notifyError {
		v.Problem = "notify"
	}
	for _, k := range centerKinds {
		if !slices.Contains(b.Disabled, k) {
			v.Enabled = append(v.Enabled, k)
		}
	}
	for _, item := range v.Items {
		if !item.Read {
			v.Unread++
		}
	}
	c.fillCalendarLocked(e, &v, now)
	return v
}

// Одна очередь ОС для каждого типа. Повторные сбои видны в центре, но
// при циклических перезапусках не создают непрерывный поток баннеров.
func (c *Controller) deliverEventLocked(e *eventSession, kind string, now time.Time) {
	if !e.book.Native || e.broken || e.writeError || slices.Contains(e.book.Disabled, kind) || c.ctx.Err() != nil || c.switching {
		return
	}
	if kind != "test" {
		if now.Before(e.cooldown[kind]) {
			return
		}
		e.cooldown[kind] = now.Add(time.Minute)
	}
	notify := c.centerNotify
	if notify == nil {
		notify = desktop.NotifyEvent
	}
	lang, title := c.s.Language, chain.Current().Title
	c.spawn(func() {
		c.mu.Lock()
		ok := c.center == e && c.ctx.Err() == nil && !c.switching && e.book.Native && !slices.Contains(e.book.Disabled, kind)
		c.mu.Unlock()
		var err error
		if ok {
			err = notify(lang, title, kind)
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.center != e {
			return
		}
		if kind == "test" {
			e.testing = false
			e.tested = ok && err == nil
		}
		if ok && e.book.Native {
			e.notifyError = err != nil
		}
	})
}

func (c *Controller) addInboxLocked(e *eventSession, kind string, value int64, now time.Time) {
	if e == nil || e != c.center || c.switching || c.ctx.Err() != nil || !slices.Contains(centerKinds, kind) || value < 0 {
		return
	}
	b := &e.book
	b.LastID++
	row := EventItem{ID: b.LastID, Kind: kind, Value: value, Time: now.Unix()}
	b.Items = append([]EventItem{row}, b.Items[:min(len(b.Items), maxInbox-1)]...)
	e.dirty = true
	c.deliverEventLocked(e, kind, now)
}

func (c *Controller) centerCommandLocked(cmd, value string) error {
	e := c.centerLocked()
	args := strings.Split(value, ":")
	if len(args) == 0 || args[0] != e.scope || c.s.Config.Network != chain.Current().Name {
		return notReady
	}
	now := time.Now()
	if cmd == "eventRefresh" && len(args) == 1 {
		if now.Sub(e.lastManual) >= 3*time.Second {
			e.lastManual = now
			c.refreshScheduleLocked(e, now, true)
		}
		return nil
	}
	if e.broken {
		return notReady
	}
	b := &e.book
	prev := *b
	prev.Items = slices.Clone(b.Items)
	prev.Disabled = slices.Clone(b.Disabled)
	switch cmd {
	case "eventNative":
		if len(args) != 2 || args[1] != "on" && args[1] != "off" {
			return notReady
		}
		b.Native = args[1] == "on"
	case "eventToggle":
		if len(args) != 3 || !slices.Contains(centerKinds, args[1]) || args[2] != "on" && args[2] != "off" {
			return notReady
		}
		i := slices.Index(b.Disabled, args[1])
		if i < 0 && args[2] == "off" {
			b.Disabled = append(b.Disabled, args[1])
		} else if i >= 0 && args[2] == "on" {
			b.Disabled = slices.Delete(b.Disabled, i, i+1)
		}
	case "eventRead":
		if len(args) != 2 {
			return notReady
		}
		found := args[1] == "all"
		for i := range b.Items {
			if args[1] == "all" || args[1] == strconv.FormatInt(b.Items[i].ID, 10) {
				b.Items[i].Read = true
				found = true
			}
		}
		if !found {
			return notReady
		}
	case "eventTest":
		if len(args) != 1 || !b.Native || e.testing || e.writeError || now.Sub(e.lastTest) < 3*time.Second {
			return notReady
		}
		e.lastTest = now
		e.testing = true
		e.tested = false
		e.notifyError = false
		c.deliverEventLocked(e, "test", now)
		return nil
	case "eventPayout":
		if len(args) != 3 {
			return notReady
		}
		at, err := strconv.ParseInt(args[1], 10, 64)
		days, err2 := strconv.ParseInt(args[2], 10, 64)
		if err != nil || err2 != nil || strconv.FormatInt(at, 10) != args[1] || strconv.FormatInt(days, 10) != args[2] || !payoutInterval(days) || at == 0 && days != 0 || at != 0 && (at <= now.Unix() || at > now.Add(366*24*time.Hour).Unix()) {
			return notReady
		}
		b.PayoutAt = at
		b.PayoutDays = days
	default:
		return notReady
	}
	e.dirty = true
	if !c.flushCenterLocked(e, now) {
		*b = prev
		return notReady
	}
	if !b.Native {
		e.notifyError = false
		e.tested = false
	}
	return nil
}
