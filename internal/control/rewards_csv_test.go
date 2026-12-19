package control

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"baker/internal/chain"
	"baker/internal/rewards"
)

func rewardsCSVFixture(t *testing.T) (*Controller, string) {
	t.Helper()
	n := chain.Current()
	c := &Controller{ctx: t.Context()}
	c.s.NetworkName, c.s.NetworkID = n.Name, n.ID
	c.s.Config = Config{Network: n.Name, Address: walletManager, RewardsAddress: walletManager}
	end := time.Now().Unix()
	c.dashboard.rewards = &rewardCache{status: "ready", updated: end, samples: []rewards.Sample{
		{Time: end - 60*86400, Cycle: 100},
		{Time: end - 30*86400, Cycle: 101},
		{Time: end - 7*86400, Cycle: 102},
		{Time: end - 7*86400 + 1, Cycle: 103},
		{Time: end, Cycle: 104, Amount: 1000001, Own: 900000, Edge: 1, Delegated: 100000,
			Blocks: 800000, Attestations: 100000, DAL: 100000, Revelations: 1,
			OwnStake: new(int64(6000000000)), Attested: new(int64(10)), MissedAttestations: new(int64(0)), Missed: new(int64(3))},
		{Time: end + 1, Cycle: 105},
	}}
	return c, fmt.Sprintf("%s:%s:%d:", n.Name, walletManager, end)
}

func TestRewardsCSV(t *testing.T) {
	c, prefix := rewardsCSVFixture(t)
	for days, count := range map[string]int{"7": 2, "30": 3, "60": 4} {
		dir := t.TempDir()
		for range 2 {
			if err := c.exportRewards(t.Context(), prefix+days, func(context.Context) (string, error) {
				return dir, nil
			}); err != nil {
				t.Fatal(err)
			}
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 2 {
			t.Fatal("перезапись CSV", err)
		}
		for _, file := range files {
			info, err := file.Info()
			if err != nil || info.Mode() != 0600 || !strings.HasSuffix(file.Name(), ".csv") || strings.Contains(file.Name(), walletManager) {
				t.Fatal("права или имя отчёта", err)
			}
			data, err := os.ReadFile(filepath.Join(dir, file.Name()))
			if err != nil {
				t.Fatal(err)
			}
			rows, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
			if err != nil || len(rows) != count+1 {
				t.Fatal("неверный диапазон", rows, err)
			}
			end := time.Unix(c.dashboard.rewards.updated, 0).UTC().Format(time.RFC3339)
			if !slices.Equal(rows[1], []string{c.s.NetworkName, walletManager, "104", end, "1000001", "900000", "1", "100000", "800000", "100000", "100000", "1", "6000000000", "10", "0", "3"}) ||
				rows[count][2] != fmt.Sprint(105-count) || !slices.Equal(rows[2][12:], []string{"", "", "", ""}) {
				t.Fatal("неверный порядок, суммы или пропуски", rows)
			}
		}
	}
	if c.dashboard.rewards.samples[0].Cycle != 100 {
		t.Fatal("экспорт изменил исходные данные")
	}
}

func TestRewardsCSVGuards(t *testing.T) {
	c, prefix := rewardsCSVFixture(t)
	query := prefix + "7"
	unexpectedChoice := func(context.Context) (string, error) {
		t.Fatal("диалог открыт без доступных наград")
		return "", nil
	}
	for _, value := range []string{"", prefix + "07", prefix + "14", query + ":extra",
		strings.Replace(query, walletManager, walletOther, 1),
		strings.Replace(query, c.s.NetworkName, "mainnet", 1),
		fmt.Sprintf("%s:%s:%d:7", c.s.NetworkName, walletManager, c.dashboard.rewards.updated-1),
	} {
		if err := c.exportRewards(t.Context(), value, unexpectedChoice); err != rewardsChanged {
			t.Fatal("приняты неверные параметры", value, err)
		}
	}
	dir := t.TempDir()
	for _, change := range []func(*Controller){
		func(c *Controller) { c.s.Config.RewardsAddress = "" },
		func(c *Controller) { c.s.Config.Address = walletOther },
		func(c *Controller) { c.s.Config.Network = "mainnet" },
		func(c *Controller) { c.switching = true },
		func(c *Controller) { c.dashboard.rewards.status = "error" },
		func(c *Controller) { c.dashboard.rewards.updated-- },
		func(c *Controller) { clone := *c.dashboard.rewards; c.dashboard.rewards = &clone },
	} {
		c, prefix := rewardsCSVFixture(t)
		err := c.exportRewards(t.Context(), prefix+"7", func(context.Context) (string, error) {
			change(c)
			return dir, nil
		})
		if err != rewardsChanged {
			t.Fatal("снимок устарел во время выбора папки", err)
		}
	}
	if err := c.exportRewards(t.Context(), query, func(context.Context) (string, error) { return "", nil }); err != exportCancelled {
		t.Fatal(err)
	}
	if err := c.exportRewards(t.Context(), query, func(context.Context) (string, error) { return ".", nil }); err != exportError {
		t.Fatal(err)
	}
	c.dashboard.rewards.samples = nil
	if err := c.exportRewards(t.Context(), query, unexpectedChoice); err != rewardsChanged {
		t.Fatal("пустой отчёт", err)
	}
	c, _ = rewardsCSVFixture(t)
	c.dashboard.rewards.updated -= 16 * 60
	stale := fmt.Sprintf("%s:%s:%d:7", c.s.NetworkName, walletManager, c.dashboard.rewards.updated)
	if err := c.exportRewards(t.Context(), stale, unexpectedChoice); err != rewardsChanged {
		t.Fatal("устаревший отчёт", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("лишние файлы", files, err)
	}
}
