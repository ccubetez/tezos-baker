package control

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/rewards"
)

func TestDashboardPreferences(t *testing.T) {
	c := newLaunchRig(t).Controller
	var calls atomic.Int32
	c.dashboard.fetch = func(_ context.Context, network, address string) ([]rewards.Sample, error) {
		calls.Add(1)
		if network != "shadownet" || address != walletManager {
			t.Error("Запрошены награды другого профиля")
		}
		return []rewards.Sample{}, nil
	}
	refresh := func() {
		c.mu.Lock()
		c.refreshRewardsLocked()
		c.mu.Unlock()
		c.wg.Wait()
	}
	if s := c.Read(); s.Config.Advanced || s.Dashboard.RewardStatus != "off" {
		t.Fatal("Профиль должен начинаться с простого режима без TzKT")
	}
	if c.Do("dashboardMode", "unknown") == nil || c.Do("rewards", "on") == nil || c.Do("rewards", "on:shadownet:"+walletOther) == nil || c.Do("rewards", "on:mainnet:"+walletManager) == nil {
		t.Fatal("Принята неверная команда")
	}
	if err := c.Do("dashboardMode", "advanced"); err != nil {
		t.Fatal(err)
	}
	refresh()
	if calls.Load() != 0 {
		t.Fatal("Переключение режима отправило адрес без согласия")
	}

	// Согласие сохраняется, но запрос ждёт свежего отчёта своего узла.
	c.s.Report.HeadTime = time.Now().Add(-2 * time.Minute)
	if err := c.Do("rewards", "on:shadownet:"+walletManager); err != nil {
		t.Fatal(err)
	}
	refresh()
	if calls.Load() != 0 || c.Read().Dashboard.RewardStatus != "waiting" {
		t.Fatal("Отправлен адрес по устаревшему отчёту")
	}
	cfg, err := loadConfig(c.home, "shadownet")
	if err != nil || !cfg.Advanced || cfg.RewardsAddress != walletManager {
		t.Fatal("Не сохранены режим или согласие для адреса", err)
	}
	c.s.Report.HeadTime = time.Now()
	refresh()
	refresh()
	s := c.Read()
	if calls.Load() != 1 || s.Dashboard.RewardStatus != "ready" || s.Dashboard.RewardTime <= 0 ||
		s.Dashboard.Rewards == nil || len(s.Dashboard.Rewards) != 0 || s.Config.RewardsAddress != "" {
		t.Fatal("Пустой ответ нужен в виде массива без повторного запроса и без адреса согласия")
	}
	if err := c.Do("dashboardMode", "simple"); err != nil {
		t.Fatal(err)
	}
	if err := c.Do("address", ""); err != nil {
		t.Fatal(err)
	}
	if c.Do("rewards", "on:shadownet:"+walletManager) == nil {
		t.Fatal("Разрешены запросы без адреса")
	}
	cfg, err = loadConfig(c.home, "shadownet")
	if err != nil || cfg.Advanced || cfg.RewardsAddress != "" {
		t.Fatal("После удаления адреса остались неверные настройки", err)
	}
}

func TestDashboardRevoke(t *testing.T) {
	for _, action := range []struct{ cmd, value string }{{"rewards", "off"}, {"address", walletOther}} {
		t.Run(action.cmd, func(t *testing.T) {
			c := newLaunchRig(t).Controller
			request := make(chan context.Context, 1)
			late := make(chan struct{})
			release := sync.OnceFunc(func() { close(late) })
			defer release()
			var calls atomic.Int32
			c.dashboard.fetch = func(ctx context.Context, _, _ string) ([]rewards.Sample, error) {
				if calls.Add(1) == 1 {
					request <- ctx
					<-late
					return []rewards.Sample{{Amount: 100}}, nil
				}
				return []rewards.Sample{{Amount: 200}}, nil
			}
			if err := c.Do("rewards", "on:shadownet:"+walletManager); err != nil {
				t.Fatal(err)
			}
			var ctx context.Context
			select {
			case ctx = <-request:
			case <-time.After(3 * time.Second):
				t.Fatal("Нет запроса")
			}
			if c.Read().Dashboard.RewardStatus != "loading" {
				t.Fatal("Нет статуса загрузки")
			}
			if err := c.Do(action.cmd, action.value); err != nil {
				t.Fatal(err)
			}
			cfg, err := loadConfig(c.home, "shadownet")
			if err != nil || cfg.RewardsAddress != "" || ctx.Err() != context.Canceled ||
				c.Read().Dashboard.RewardStatus != "off" {
				t.Fatal("Запрос или согласие не отменены", err)
			}
			// Старый ответ не должен заменять результат нового запроса даже для того же адреса.
			if action.cmd == "rewards" {
				if err := c.Do("rewards", "on:shadownet:"+walletManager); err != nil {
					t.Fatal(err)
				}
			}
			release()
			c.wg.Wait()
			v := c.Read().Dashboard
			if action.cmd == "address" {
				if calls.Load() != 1 || v.RewardStatus != "off" || len(v.Rewards) != 0 {
					t.Fatal("После смены адреса сохранились данные старого делегата")
				}
			} else if calls.Load() != 2 || v.RewardStatus != "ready" || len(v.Rewards) != 1 || v.Rewards[0].Amount != 200 {
				t.Fatal("Поздний ответ заменил новые данные")
			}
		})
	}
}

func TestDashboardSnapshot(t *testing.T) {
	c := newLaunchRig(t).Controller
	now := time.Now()
	c.s.Report.Cycle, c.s.Report.Level = 10, 1000
	c.s.Config.RewardsAddress = walletManager
	c.dashboard.rewards = &rewardCache{status: "ready", updated: now.Unix(), samples: []rewards.Sample{{
		Amount: 2, OwnStake: new(int64(500)), Attested: new(int64(3)),
		MissedAttestations: new(int64(1)), Missed: new(int64(0)),
	}}}
	c.dashboard.totals = &account.Totals{Cycle: 10, Level: 998, Assigned: 12, Successful: 11, Missed: 1}
	c.dashboard.started, c.unlock.vote = now.Unix()-10, "pass"
	v := c.dashboardLocked(now)
	if v.Totals == nil || len(v.Rewards) != 1 || v.Vote != "" || v.Started != 0 {
		t.Fatal("Показано неверное состояние остановленного бейкера")
	}
	v.Totals.Assigned, v.Rewards[0].Amount = 0, 0
	row := v.Rewards[0]
	*row.OwnStake, *row.Attested, *row.MissedAttestations, *row.Missed = 9, 9, 9, 9
	c.s.Baker = "running"
	v = c.dashboardLocked(now)
	row = v.Rewards[0]
	if v.Totals.Assigned != 12 || row.Amount != 2 || v.Vote != "pass" || v.Started != now.Unix()-10 ||
		*row.OwnStake != 500 || *row.Attested != 3 || *row.MissedAttestations != 1 || *row.Missed != 0 {
		t.Fatal("Снимок затронул исходные данные или потерял параметры запуска")
	}
	for _, at := range []time.Time{now.Add(16 * time.Minute), now.Add(-time.Minute)} {
		v := c.dashboardLocked(at)
		if v.Totals != nil || v.RewardStatus != "stale" || len(v.Rewards) != 0 {
			t.Fatal("Не скрыты устаревшие данные")
		}
	}
	c.dashboard.pending = true
	for _, totals := range []account.Totals{{Cycle: 9, Level: 998}, {Cycle: 10, Level: 983}, {Cycle: 10, Level: 1001}} {
		c.dashboard.totals = &totals
		if v := c.dashboardLocked(now); v.Totals != nil || !v.Counting {
			t.Fatal("Итоги не относятся к текущему отчёту", totals)
		}
	}
}
