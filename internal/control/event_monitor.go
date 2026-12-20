package control

import (
	"cmp"
	"context"
	"slices"
	"time"

	"baker/internal/account"
	"baker/internal/install"
	"baker/internal/rewards"
)

// Опрос работает и со свёрнутым окном. Нет новых обращений к внешним
// индексаторам. Данные наград и участников берутся из разрешённых кэшей.
func (c *Controller) monitorCenter() {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for c.ctx.Err() == nil {
		c.mu.Lock()
		if !c.switching && c.ctx.Err() == nil {
			now := time.Now()
			e := c.centerLocked()
			c.collectEventsLocked(e, now)
			c.refreshScheduleLocked(e, now, false)
		}
		c.mu.Unlock()
		select {
		case <-c.ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (c *Controller) refreshScheduleLocked(e *eventSession, now time.Time, manual bool) {
	if !c.votingNodeLocked(now) || e.cancel != nil || (!manual && now.Before(e.next)) {
		return
	}
	read := c.centerRead
	if read == nil {
		read = account.InspectSchedule
	}
	addr := e.book.Address
	ctx, cancel := context.WithTimeout(c.ctx, 9*time.Second)
	e.cancel = cancel
	c.spawn(func() {
		defer cancel()
		s, err := read(ctx, rpcPort, addr)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.center != e {
			return
		}
		now := time.Now()
		e.cancel = nil
		e.next = now.Add(10 * time.Second)
		if err != nil || ctx.Err() != nil || !c.votingNodeLocked(now) || s.Address != addr || s.Protocol != c.s.Node.Protocol || !voteFresh(now, s.HeadTime) || s.Level < 1 || e.schedule != nil && s.Level < e.schedule.Level {
			e.failed = true
			return
		}
		e.schedule = &s
		e.failed = false
		c.collectEventsLocked(e, now)
	})
}

func (c *Controller) centerFreshLocked(e *eventSession, now time.Time) bool {
	s := e.schedule
	return s != nil && !e.failed && s.Protocol == c.s.Node.Protocol && s.Address == c.s.Config.Address && voteFresh(now, s.HeadTime) && c.votingNodeLocked(now)
}

func (c *Controller) fillCalendarLocked(e *eventSession, v *EventState, now time.Time) {
	if v.PayoutAt > 0 {
		v.Calendar = append(v.Calendar, CalendarItem{Kind: "payout", Time: v.PayoutAt})
	}
	online := c.votingNodeLocked(now)
	s := e.schedule
	if s != nil {
		v.Updated = s.HeadTime.Unix()
	}
	switch {
	case c.centerFreshLocked(e, now):
		v.Status = "ready"
	case s != nil:
		v.Status = "stale"
	case !online:
		v.Status = "waiting"
	case e.cancel != nil:
		v.Status = "loading"
	case e.failed:
		v.Status = "error"
	default:
		v.Status = "loading"
	}
	// До свежего снимка оставляем только локальное напоминание.
	if v.Status != "ready" {
		return
	}
	head := max(c.s.Node.Level, s.Level)
	eta := func(level, base, delay int64, t time.Time) int64 {
		if delay < 1 || delay > 86400 || level <= base || level-base > 1<<31 {
			return 0
		}
		stamp := t.Unix() + (level-base)*delay
		if stamp <= now.Unix() || stamp > 253402300799 {
			return 0
		}
		return stamp
	}
	if r := c.s.Report; c.freshReportLocked(now) {
		add := func(kind string, d account.Duty) {
			if d.Level <= max(head, r.Level) || d.Level > r.Level+16 {
				return
			}
			ts := d.Time
			if ts <= now.Unix() {
				ts = eta(d.Level, r.Level, r.BlockDelay, r.HeadTime)
			}
			v.Calendar = append(v.Calendar, CalendarItem{Kind: kind, Level: d.Level, Time: ts, Value: d.Round})
		}
		add("attestation", r.Attestation)
		add("baking", r.Baking)
		add("reserve", r.Reserve)
	}
	add := func(kind string, level, value int64) {
		if level > head {
			v.Calendar = append(v.Calendar, CalendarItem{Kind: kind, Level: level, Time: eta(level, s.Level, s.BlockDelay, s.HeadTime), Value: value})
		}
	}
	// Последний блок текущего цикла. Первый блок следующего идёт за ним.
	if s.BlocksPerCycle > 0 {
		add("cycle", s.Level+s.BlocksPerCycle-s.CyclePosition-1, s.Cycle)
	}
	if s.Phase != "" && s.Remaining > 0 && s.Level+s.Remaining > head {
		v.Phase, v.Proposal = s.Phase, s.Proposal
		if s.Phase == "adoption" {
			if s.ActivationLevel > head && s.Proposal != "" {
				add("activation", s.ActivationLevel, s.Period)
				v.Readiness = protocolReadiness(s.Protocol, s.Proposal, s.Phase, c.s.Version)
			}
		} else {
			add("vote", s.Level+s.Remaining, s.Period)
		}
	}
	slices.SortStableFunc(v.Calendar, func(a, b CalendarItem) int {
		if a.Time == 0 && b.Time != 0 {
			return 1
		}
		if b.Time == 0 && a.Time != 0 {
			return -1
		}
		if diff := cmp.Compare(a.Time, b.Time); diff != 0 {
			return diff
		}
		return cmp.Compare(a.Level, b.Level)
	})
}

func (c *Controller) observeScheduleLocked(e *eventSession, now time.Time) (checked bool, baked int64) {
	if !c.centerFreshLocked(e, now) {
		return false, 0
	}
	b, s := &e.book, e.schedule
	switch s.Phase {
	case "proposal", "exploration", "promotion":
		if s.Period > b.Voting && s.Remaining > 1 && s.Level+s.Remaining > c.s.Node.Level {
			b.Voting = s.Period
			c.addInboxLocked(e, "vote", s.Period, now)
		}
	case "adoption":
		if s.ActivationLevel > max(c.s.Node.Level, s.Level) && s.Proposal != "" && s.Period > b.Activation {
			b.Activation = s.Period
			c.addInboxLocked(e, "activation", s.Period, now)
		}
	}
	if b.Address == "" {
		return false, 0
	}
	for _, level := range s.Baked {
		if level > 0 && level > b.LastBlock && level <= s.Level-2 && level >= s.Level-8 {
			b.LastBlock = level
			baked++
			c.addInboxLocked(e, "baked", level, now)
		}
	}
	return s.BakedChecked || baked > 0, baked
}

func (c *Controller) observeDelegatorsLocked(e *eventSession, now time.Time) (count, joined int64) {
	p := c.participants.cache
	if !c.participantsEnabledLocked() || p == nil || p.history == nil || p.problem != "" || p.history.Network != e.book.Network || p.history.Baker != e.book.Address ||
		p.history.end() < now.Unix()-20*60 || p.history.end() > now.Unix()+60 {
		return -1, -1
	}
	h := p.history
	if h == e.roster {
		return e.rosterCount, 0
	}
	prior := e.roster
	e.roster = h
	// В истории строки отсортированы по адресу, включая ушедших участников.
	// Первое наблюдение является базой, новый стейкер без делегации не считается.
	i := 0
	for _, row := range h.Rows {
		if row.Delegated <= 0 {
			continue
		}
		count++
		if prior == nil || h.Level <= prior.Level {
			continue
		}
		for i < len(prior.Rows) && prior.Rows[i].Address < row.Address {
			i++
		}
		if i == len(prior.Rows) || prior.Rows[i].Address != row.Address || prior.Rows[i].Delegated == 0 {
			joined++
		}
	}
	e.rosterCount = count
	if joined > 0 {
		c.addInboxLocked(e, "delegator", joined, now)
	}
	return count, joined
}

func (c *Controller) observeRewardsLocked(e *eventSession, now time.Time) []rewards.Sample {
	d := c.dashboard.rewards
	if e.book.Address == "" || c.s.Config.RewardsAddress != e.book.Address || d == nil || d.status != "ready" || d.updated > now.Unix() || d.updated < now.Unix()-15*60 {
		return nil
	}
	latest := int64(-1)
	for _, sample := range d.samples {
		if sample.Time <= now.Unix() {
			latest = max(latest, sample.Cycle)
		}
	}
	if latest > e.book.RewardCycle {
		if e.book.RewardCycle >= 0 {
			c.addInboxLocked(e, "rewards", latest, now)
		}
		e.book.RewardCycle = latest
	}
	return d.samples
}

// Отзыв разрешения прекращает учёт сведений из соответствующего источника.
func (e *eventSession) revoke(reward, people bool) {
	b := &e.book
	if reward {
		b.RewardCycle = -1
	}
	if people {
		e.roster = nil
		e.rosterCount = -1
	}
	for _, day := range []*DayReport{&b.Report.Today, &b.Report.Yesterday} {
		if day.Date != "" {
			if reward {
				day.Rewards = -1
			}
			if people {
				day.Delegators = -1
				day.Joined = -1
			}
		}
	}
	e.dirty = true
}

func (c *Controller) collectEventsLocked(e *eventSession, now time.Time) {
	if c.ctx.Err() != nil || c.switching || e != c.center {
		return
	}
	b := &e.book
	lastID := b.LastID
	if b.PayoutAt > 0 && b.PayoutAt <= now.Unix() {
		// Если приложение долго не работало, показываем только одно напоминание.
		if b.PayoutDays == 0 {
			b.PayoutAt = 0
		} else {
			at := time.Unix(b.PayoutAt, 0).In(now.Location())
			for !at.After(now) {
				at = at.AddDate(0, 0, int(b.PayoutDays))
			}
			b.PayoutAt = at.Unix()
		}
		c.addInboxLocked(e, "payout", 0, now)
	}
	if free := c.s.Machine.Disk; free >= 0 {
		if free <= 10<<30 && !b.DiskLow {
			b.DiskLow = true
			c.addInboxLocked(e, "disk", free>>30, now)
		} else if free > 12<<30 {
			b.DiskLow = false
		}
	}
	if c.updates.view.Current != "" && b.OctezTarget != install.OctezVersion && c.octezUpdateLocked() == "available" {
		b.OctezTarget = install.OctezVersion
		c.addInboxLocked(e, "octez", 0, now)
	}
	var totals *account.Totals
	if r := c.s.Report; c.freshReportLocked(now) {
		if t := c.dashboard.totals; t != nil && t.Cycle == r.Cycle && t.Level <= r.Level && r.Level-t.Level <= 16 {
			totals = t
		}
		if r.Missed >= 0 && r.Level > b.MissLevel && r.Cycle >= b.MissCycle {
			if b.MissLevel != 0 && r.Cycle == b.MissCycle && r.Missed > b.MissCount {
				c.addInboxLocked(e, "missed", r.Missed-b.MissCount, now)
			}
			if r.Cycle != b.MissCycle || r.Missed > b.MissCount {
				b.MissCount = r.Missed
			}
			b.MissCycle, b.MissLevel = r.Cycle, r.Level
		}
	}
	checked, baked := c.observeScheduleLocked(e, now)
	count, joined := c.observeDelegatorsLocked(e, now)
	samples := c.observeRewardsLocked(e, now)
	if b.Report.observe(now, c.s.Baker == "running", checked, baked, totals, count, joined, samples) {
		c.addInboxLocked(e, "summary", 0, now)
	}
	e.dirty = true
	if b.LastID != lastID || now.Sub(e.lastWrite) >= 5*time.Minute {
		c.flushCenterLocked(e, now)
	}
}

func (c *Controller) bakerExitEventLocked() {
	if c.s.Baker != "running" || c.bakerStopRequested || c.ctx.Err() != nil || c.switching {
		return
	}
	now := time.Now()
	e := c.centerLocked()
	c.addInboxLocked(e, "stopped", 0, now)
	c.flushCenterLocked(e, now)
}
