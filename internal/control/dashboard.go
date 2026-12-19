package control

import (
	"context"
	"errors"
	"time"

	"baker/internal/account"
	"baker/internal/resources"
	"baker/internal/rewards"
)

// DashboardState — снимок для чтения. Ни одно поле не разрешает подпись.
type DashboardState struct {
	Resources                    []resources.Sample
	Rewards                      []rewards.Sample
	RewardStatus                 string
	RewardTime, Updated, Started int64
	Vote                         string
	Totals                       *account.Totals
	Counting                     bool
}

type rewardCache struct {
	cancel  context.CancelFunc
	next    time.Time
	samples []rewards.Sample
	updated int64
	status  string
}
type dashboardSession struct {
	history           resources.History
	started           int64
	rewards           *rewardCache
	totals            *account.Totals
	counting, pending bool
	fetch             func(context.Context, string, string) ([]rewards.Sample, error)
}

func (c *Controller) dashboardLocked(now time.Time) DashboardState {
	d, s := &c.dashboard, &c.s
	v := DashboardState{Updated: now.Unix(), Resources: d.history.Read(), Rewards: []rewards.Sample{}, RewardStatus: "off"}
	if s.Baker == "running" {
		v.Started = d.started
		v.Vote = c.unlock.vote
	}
	if r := s.Report; c.freshReportLocked(now) {
		if t := d.totals; t != nil && t.Cycle == r.Cycle && t.Level <= r.Level && r.Level-t.Level <= 16 {
			copy := *t
			v.Totals = &copy
		}
		v.Counting = v.Totals == nil && (d.pending || d.counting)
	}
	if s.Config.Address != "" && s.Config.RewardsAddress == s.Config.Address {
		v.RewardStatus = "waiting"
		if cache := d.rewards; cache != nil {
			v.RewardStatus = cache.status
			v.RewardTime = cache.updated
			if cache.status == "ready" && (now.Unix()-cache.updated > 15*60 || now.Unix() < cache.updated) {
				v.RewardStatus = "stale"
			}
			if v.RewardStatus == "ready" {
				v.Rewards = copyRewards(cache.samples)
			}
		}
	}
	return v
}

// В снимке сохраняем разницу между нулём и отсутствием данных,
// не передавая вызывающему коду указатели в кэш.
func copyRewards(samples []rewards.Sample) []rewards.Sample {
	optional := func(n *int64) *int64 {
		if n == nil {
			return nil
		}
		return new(*n)
	}
	out := make([]rewards.Sample, len(samples))
	for i, r := range samples {
		r.OwnStake = optional(r.OwnStake)
		r.Attested = optional(r.Attested)
		r.MissedAttestations = optional(r.MissedAttestations)
		r.Missed = optional(r.Missed)
		out[i] = r
	}
	return out
}

func (c *Controller) freshReportLocked(now time.Time) bool {
	s := &c.s
	if s.Report == nil || s.Config.Address == "" || s.Report.Address != s.Config.Address || s.Report.Delegate != "active" || s.Phase != "ready" || !s.Node.Synced || s.Node.ChainID != s.NetworkID {
		return false
	}
	for _, stamp := range []time.Time{s.Node.HeadTime, s.Report.HeadTime} {
		age := now.Sub(stamp)
		if age < -15*time.Second || age > time.Minute {
			return false
		}
	}
	return true
}

func (c *Controller) clearRewardsLocked() {
	if cache := c.dashboard.rewards; cache != nil && cache.cancel != nil {
		cache.cancel()
	}
	c.dashboard.rewards = nil
}

// Нет фонового опроса TzKT без отдельного согласия для этого адреса.
// Сетевые запросы не блокируют проверку подписанта и остановку служб.
func (c *Controller) refreshRewardsLocked() {
	cfg, d := c.s.Config, &c.dashboard
	now := time.Now()
	if c.ctx.Err() != nil || c.switching || cfg.RewardsAddress == "" || cfg.RewardsAddress != cfg.Address || !account.Valid(cfg.Address) || !c.freshReportLocked(now) {
		return
	}
	if d.rewards == nil {
		d.rewards = &rewardCache{status: "loading"}
	}
	cache := d.rewards
	if cache.cancel != nil || now.Before(cache.next) {
		return
	}
	fetch := d.fetch
	if fetch == nil {
		fetch = rewards.Fetch
	}
	ctx, cancel := context.WithTimeout(c.ctx, 25*time.Second)
	cache.cancel = cancel
	c.spawn(func() {
		defer cancel()
		data, err := fetch(ctx, cfg.Network, cfg.Address)
		c.mu.Lock()
		defer c.mu.Unlock()
		if cache != d.rewards || c.ctx.Err() != nil || c.switching {
			return
		}
		cache.cancel = nil
		cache.samples = nil
		cache.next = time.Now().Add(2 * time.Minute)
		switch {
		case errors.Is(err, rewards.ErrStale):
			cache.status = "stale"
		case err != nil || ctx.Err() != nil:
			cache.status = "error"
		default:
			cache.samples = data
			cache.status = "ready"
			cache.updated = time.Now().Unix()
			cache.next = time.Now().Add(10 * time.Minute)
		}
	})
}

// Один ограниченный запрос на снимок. Подсчёт прав может занять несколько проходов.
func (c *Controller) refreshTotalsLocked(parent context.Context) {
	d := &c.dashboard
	if d.counting || parent.Err() != nil || !c.freshReportLocked(time.Now()) {
		return
	}
	report := *c.s.Report
	if d.totals != nil && d.totals.Cycle != report.Cycle {
		d.totals = nil
	}
	d.counting = true
	c.spawn(func() {
		ctx, cancel := context.WithTimeout(parent, 4*time.Second)
		defer cancel()
		totals, err := account.AttestationTotals(ctx, rpcPort, report)
		c.mu.Lock()
		defer c.mu.Unlock()
		d.counting = false
		r := c.s.Report
		if parent.Err() != nil || r == nil || r.Address != report.Address || r.Cycle != report.Cycle || !c.freshReportLocked(time.Now()) {
			return
		}
		d.pending = errors.Is(err, account.ErrTotalsPending)
		if err == nil && totals.Cycle == r.Cycle && totals.Level <= r.Level {
			d.totals = &totals
		} else if !d.pending {
			d.totals = nil
		}
	})
}
