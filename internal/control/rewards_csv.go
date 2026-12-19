package control

import (
	"cmp"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/desktop"
	"baker/internal/rewards"
)

var rewardsChanged = errors.New("Награды изменились или недоступны. Проверьте период и повторите экспорт")

func (c *Controller) ExportRewards(ctx context.Context, value string) error {
	return c.exportRewards(ctx, value, desktop.ChooseRewardsFolder)
}

// Берём строки только из снимка, на котором нажали «Экспорт». Новый
// запрос к TzKT не нужен. Выбор папки не блокирует работу контроллера.
func (c *Controller) exportRewards(ctx context.Context, value string, choose func(context.Context) (string, error)) error {
	parts := strings.Split(value, ":")
	if len(parts) != 4 {
		return rewardsChanged
	}
	network, address := parts[0], parts[1]
	end, ok := parseMutez(parts[2])
	days, valid := parseMutez(parts[3])
	if !ok || end == 0 || !valid || (days != 7 && days != 30 && days != 60) || network != chain.Current().Name || !account.Valid(address) {
		return rewardsChanged
	}

	c.mu.Lock()
	cache := c.dashboard.rewards
	c.mu.Unlock()
	current := func() []rewards.Sample {
		c.mu.Lock()
		defer c.mu.Unlock()
		if ctx.Err() != nil || c.ctx.Err() != nil || c.switching || c.dashboard.rewards != cache ||
			c.s.NetworkID != chain.Current().ID || c.s.NetworkName != network || c.s.Config.Network != network || c.s.Config.Address != address {
			return nil
		}
		v := c.dashboardLocked(time.Now())
		if v.RewardStatus != "ready" || v.RewardTime != end {
			return nil
		}
		return v.Rewards
	}
	start := end - days*86400
	rows := slices.DeleteFunc(current(), func(r rewards.Sample) bool { return r.Time <= start || r.Time > end })
	if len(rows) == 0 {
		return rewardsChanged
	}
	slices.SortFunc(rows, func(a, b rewards.Sample) int { return cmp.Compare(b.Cycle, a.Cycle) })

	dir, err := choose(ctx)
	if err != nil || ctx.Err() != nil {
		return exportError
	}
	if dir == "" {
		return exportCancelled
	}
	if !filepath.IsAbs(dir) {
		return exportError
	}
	if current() == nil {
		return rewardsChanged
	}
	f, err := os.CreateTemp(dir, "Tezos-Baker-"+network+"-rewards-"+parts[3]+"d-*.csv")
	if err != nil {
		return exportError
	}
	err = writeRewardsCSV(f, network, address, rows)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil || current() == nil {
		_ = os.Remove(f.Name())
		if err != nil {
			return exportError
		}
		return rewardsChanged
	}
	return nil
}

// Суммы в целых мьютезах. Пустое поле отличается от подтверждённого нуля.
func writeRewardsCSV(out io.Writer, network, address string, rows []rewards.Sample) error {
	w := csv.NewWriter(out)
	w.UseCRLF = true
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	optional := func(v *int64) string {
		if v == nil {
			return ""
		}
		return n(*v)
	}
	if err := w.Write([]string{
		"network", "baker", "cycle", "end_utc", "gross_mutez", "own_rewards_mutez", "edge_mutez", "delegated_rewards_mutez",
		"block_rewards_mutez", "attestation_rewards_mutez", "dal_rewards_mutez", "revelation_rewards_mutez", "own_stake_mutez",
		"attested_slots", "missed_attestation_slots", "missed_pool_rewards_mutez",
	}); err != nil {
		return err
	}
	for _, r := range rows {
		if err := w.Write([]string{
			network, address, n(r.Cycle), time.Unix(r.Time, 0).UTC().Format(time.RFC3339),
			n(r.Amount), n(r.Own), n(r.Edge), n(r.Delegated), n(r.Blocks), n(r.Attestations), n(r.DAL), n(r.Revelations),
			optional(r.OwnStake), optional(r.Attested), optional(r.MissedAttestations), optional(r.Missed),
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
