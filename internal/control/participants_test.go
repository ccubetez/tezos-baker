package control

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/rewards"
)

const (
	directoryTarget = "shadownet:" + walletManager
	directoryKT     = "KT1RJ6PbjHpwc3M5rw5s2Nbmefwbuwbdxton"
)

func directoryRoster(level int64) rewards.Roster {
	return rewards.Roster{Time: time.Now().Unix(), Level: level, Rows: []rewards.Participant{
		{Address: walletOther, Delegated: 1000001, Staked: 2000000},
		{Address: directoryKT, Delegated: 500000},
	}}
}

func pollDirectory(c *Controller) {
	c.mu.Lock()
	c.refreshParticipantsLocked()
	c.mu.Unlock()
	c.wg.Wait()
}

func enableDirectory(t *testing.T, c *Controller) {
	t.Helper()
	if err := c.Do("delegators", "on:"+directoryTarget); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
}

func TestDelegatorsConsentAndRead(t *testing.T) {
	c := newLaunchRig(t).Controller
	var calls atomic.Int32
	c.participants.fetch = func(_ context.Context, network, address string) (rewards.Roster, error) {
		calls.Add(1)
		if network != "shadownet" || address != walletManager {
			t.Error("передан адрес другого профиля")
		}
		return directoryRoster(101), nil
	}
	// Доступ к истории наград сам по себе не разрешает запрос участников.
	c.s.Config.RewardsAddress = walletManager
	pollDirectory(c)
	for _, cmd := range []string{"on", "on:mainnet:" + walletManager, "on:shadownet:" + walletOther, "refresh:" + directoryTarget, "on:" + directoryTarget + ":extra"} {
		if c.Do("delegators", cmd) == nil {
			t.Fatal("неверная команда", cmd)
		}
	}
	if calls.Load() != 0 || c.Read().Delegators.Status != "off" || c.Directory() != nil {
		t.Fatal("запрос без согласия")
	}
	c.s.Report.HeadTime = time.Now().Add(-2 * time.Minute)
	enableDirectory(t, c)
	pollDirectory(c)
	if s := c.Read().Delegators; calls.Load() != 0 || s.Status != "waiting" || !s.Enabled || s.Busy || s.CanRefresh ||
		c.Do("delegators", "refresh:"+directoryTarget) == nil {
		t.Fatal("запрос по устаревшему отчёту", s)
	}
	cfg, err := loadConfig(c.home, "shadownet")
	if err != nil || cfg.ParticipantsAddress != walletManager || cfg.RewardsAddress != walletManager {
		t.Fatal("согласия не сохранены", err)
	}
	c.s.Report.HeadTime = time.Now()
	c.s.Node.Synced = false
	pollDirectory(c)
	if calls.Load() != 0 {
		t.Fatal("запрос до синхронизации")
	}
	c.s.Node.Synced = true
	pollDirectory(c)
	pollDirectory(c)
	s := c.Read()
	if calls.Load() != 1 || s.Delegators.Status != "ready" || s.Delegators.Revision == "" || s.Delegators.CanRefresh ||
		s.Config.ParticipantsAddress != "" || c.Do("delegators", "refresh:"+directoryTarget) == nil {
		t.Fatal("неверный статус или повторный запрос", s.Delegators)
	}
	raw, err := json.Marshal(s)
	if err != nil || bytes.Contains(raw, []byte(directoryKT)) || bytes.Contains(raw, []byte("ParticipantsAddress")) {
		t.Fatal("адрес участника или согласие попали в общий опрос", err)
	}
	d := c.Directory()
	if d == nil || d.Revision != s.Delegators.Revision || d.Network != "shadownet" || d.Baker != walletManager ||
		d.Payouts != nil || len(d.Rows) != 2 || len(d.Samples) != 1 || d.Revision != c.Read().Delegators.Revision {
		t.Fatal("содержимое каталога", d)
	}
	data, err := json.Marshal(d)
	var wire struct {
		Revision, Network, Baker string
		Rows                     []participantRow
		Samples                  []participantSample
	}
	if err != nil || json.Unmarshal(data, &wire) != nil || wire.Network != "shadownet" || wire.Baker != walletManager ||
		wire.Revision != d.Revision || len(wire.Rows) != 2 || wire.Rows[0].Address != directoryKT || wire.Rows[1].Role != "both" ||
		len(wire.Samples) != 1 || wire.Samples[0].Count != 2 {
		t.Fatal("JSON каталога", string(data), err)
	}
	if err = c.Do("delegators", "off:"+directoryTarget); err != nil {
		t.Fatal(err)
	}
	cfg, err = loadConfig(c.home, "shadownet")
	if err != nil || cfg.ParticipantsAddress != "" || cfg.RewardsAddress != walletManager ||
		c.Read().Delegators.Status != "off" || c.Directory() != nil {
		t.Fatal("отзыв согласия затронул награды или оставил каталог", err)
	}
}

func TestDelegatorsRefreshAndRestart(t *testing.T) {
	c := newLaunchRig(t).Controller
	var calls atomic.Int32
	c.participants.fetch = func(context.Context, string, string) (rewards.Roster, error) {
		switch calls.Add(1) {
		case 1:
			return directoryRoster(101), nil
		case 2:
			v := directoryRoster(102)
			v.Rows = v.Rows[:1]
			v.Rows[0].Staked = 7
			return v, nil
		case 3:
			return rewards.Roster{}, rewards.ErrStale
		default:
			return rewards.Roster{}, rewards.ErrUnavailable
		}
	}
	enableDirectory(t, c)
	initial := c.Directory()
	if initial == nil || len(initial.Rows) != 2 {
		t.Fatal("нет снимка")
	}
	// Имитируем истечение интервала автоматической проверки без ожидания.
	c.participants.cache.next = time.Time{}
	pollDirectory(c)
	next := c.Directory()
	if next == nil || next.Revision == initial.Revision || next.Level != 102 || len(next.Rows) != 2 ||
		next.Rows[0].Delegated != 0 || next.Rows[1].Staked != 7 || initial.Rows[0].Delegated == 0 || initial.Rows[1].Staked != 2000000 {
		t.Fatal("обновление изменило старый снимок или потеряло ушедшего участника")
	}
	for _, want := range []string{"stale", "error"} {
		c.participants.cache.manual = time.Time{}
		if err := c.Do("delegators", "refresh:"+directoryTarget); err != nil {
			t.Fatal(err)
		}
		c.wg.Wait()
		pollDirectory(c)
		v := c.Read().Delegators
		if v.Status != want || v.Revision != next.Revision || v.Busy || c.Directory() == nil || c.Directory().Level != 102 {
			t.Fatal("ошибка повредила последний снимок", v)
		}
		if err := c.exportParticipants(t.Context(), directoryTarget+":"+next.Revision+":30", func(context.Context) (string, error) {
			t.Fatal("открыт выбор папки для устаревшего снимка")
			return "", nil
		}); err != notReady {
			t.Fatal("разрешён экспорт устаревшего снимка", err)
		}
	}
	if calls.Load() != 4 {
		t.Fatal("повторный запрос без задержки", calls.Load())
	}
	c.close()
	restarted, err := New(c.home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restarted.Close)
	restarted.participants.fetch = func(context.Context, string, string) (rewards.Roster, error) {
		t.Error("запрос при перезапуске без узла")
		return rewards.Roster{}, rewards.ErrUnavailable
	}
	pollDirectory(restarted)
	d := restarted.Directory()
	if d == nil || d.Level != 102 || d.Revision == next.Revision || len(d.Rows) != 2 || d.Rows[1].Staked != 7 ||
		restarted.Read().Delegators.CanRefresh {
		t.Fatal("локальный снимок не восстановлен", d)
	}
	if status := restarted.participantStatusLocked(time.Now().Add(21 * time.Minute)); status.Status != "stale" || status.Revision != d.Revision {
		t.Fatal("неверный статус устаревшего снимка", status)
	}
	if err := restarted.Do("address", walletOther); err != nil {
		t.Fatal(err)
	}
	if restarted.Directory() != nil || restarted.Read().Delegators.Enabled || restarted.Do("delegators", "on:"+directoryTarget) == nil {
		t.Fatal("данные доступны другому бейкеру")
	}
}

func TestDelegatorsStorageError(t *testing.T) {
	c := newLaunchRig(t).Controller
	path := historyPath(c.home, "shadownet", walletManager)
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	c.participants.fetch = func(context.Context, string, string) (rewards.Roster, error) {
		calls.Add(1)
		return directoryRoster(101), nil
	}
	enableDirectory(t, c)
	pollDirectory(c)
	if s := c.Read().Delegators; s.Status != "storage" || s.Busy || s.CanRefresh || calls.Load() != 0 || c.Directory() != nil {
		t.Fatal("доступ к повреждённой истории", s)
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "{" {
		t.Fatal("повреждённая история перезаписана", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	c.participants.cache.manual = time.Time{}
	if err := c.Do("delegators", "refresh:"+directoryTarget); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
	if s := c.Read().Delegators; s.Status != "ready" || calls.Load() != 1 || c.Directory() == nil {
		t.Fatal("не удалось восстановить загрузку", s)
	}
}

func TestDelegatorsLostSyncInFlight(t *testing.T) {
	c := newLaunchRig(t).Controller
	c.participants.fetch = func(context.Context, string, string) (rewards.Roster, error) {
		c.mu.Lock()
		c.s.Node.Synced = false
		c.mu.Unlock()
		return directoryRoster(101), nil
	}
	enableDirectory(t, c)
	if s := c.Read().Delegators; s.Status != "waiting" || s.Busy || s.CanRefresh || c.Directory() != nil {
		t.Fatal("снимок принят после потери синхронизации", s)
	}
	if _, err := os.Stat(historyPath(c.home, "shadownet", walletManager)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("снимок сохранён", err)
	}
	if matches, err := filepath.Glob(filepath.Join(c.home, ".participants-*")); err != nil || len(matches) > 0 {
		t.Fatal("остался временный снимок", matches, err)
	}
}

func TestDelegatorsRevokeInFlight(t *testing.T) {
	for _, action := range []struct{ cmd, value string }{{"delegators", "off:" + directoryTarget}, {"address", walletOther}} {
		t.Run(action.cmd, func(t *testing.T) {
			c := newLaunchRig(t).Controller
			started := make(chan context.Context, 1)
			late := make(chan struct{})
			release := sync.OnceFunc(func() { close(late) })
			defer release()
			var calls atomic.Int32
			c.participants.fetch = func(ctx context.Context, _, _ string) (rewards.Roster, error) {
				if calls.Add(1) == 1 {
					started <- ctx
					<-late
					return directoryRoster(103), nil
				}
				return directoryRoster(102), nil
			}
			if err := c.Do("delegators", "on:"+directoryTarget); err != nil {
				t.Fatal(err)
			}
			var ctx context.Context
			select {
			case ctx = <-started:
			case <-time.After(3 * time.Second):
				t.Fatal("нет запроса")
			}
			if s := c.Read().Delegators; !s.Busy || s.Status != "loading" || s.CanRefresh {
				t.Fatal(s)
			}
			if err := c.Do(action.cmd, action.value); err != nil {
				t.Fatal(err)
			}
			if !errors.Is(ctx.Err(), context.Canceled) || c.Read().Delegators.Enabled || c.Directory() != nil {
				t.Fatal("запрос не отменён")
			}
			if action.cmd == "delegators" {
				if err := c.Do("delegators", "on:"+directoryTarget); err != nil {
					t.Fatal(err)
				}
			}
			release()
			c.wg.Wait()
			disk, err := loadParticipants(c.home, "shadownet", walletManager, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if action.cmd == "address" {
				if calls.Load() != 1 || disk != nil || c.Directory() != nil {
					t.Fatal("ответ после смены адреса принят")
				}
			} else if d := c.Directory(); calls.Load() != 2 || disk == nil || disk.Level != 102 || d == nil || d.Level != 102 {
				t.Fatal("запоздавший ответ затёр новый снимок")
			}
		})
	}
}

func TestDelegatorsCSVAndLedgerRevision(t *testing.T) {
	c := newLaunchRig(t).Controller
	c.participants.fetch = func(context.Context, string, string) (rewards.Roster, error) { return directoryRoster(101), nil }
	enableDirectory(t, c)
	d := c.Directory()
	if d == nil {
		t.Fatal("нет снимка")
	}
	query := directoryTarget + ":" + d.Revision + ":7"
	if err := c.ExportParticipants(t.Context(), ""); err != notReady {
		t.Fatal("команда без параметров", err)
	}
	noChoice := func(context.Context) (string, error) {
		t.Fatal("неожиданный выбор папки")
		return "", nil
	}
	for _, bad := range []string{"", query + ":7", strings.Replace(query, walletManager, walletOther, 1), strings.Replace(query, "shadownet", "mainnet", 1), query + "0", query[:len(query)-1] + "07"} {
		if err := c.exportParticipants(t.Context(), bad, noChoice); err != notReady {
			t.Fatal("приняты неверные параметры", bad, err)
		}
	}
	if err := c.exportParticipants(t.Context(), query, func(context.Context) (string, error) { return "", nil }); err != exportCancelled {
		t.Fatal("отмена", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := c.exportParticipants(ctx, query, func(context.Context) (string, error) { cancel(); return t.TempDir(), nil }); err != exportError {
		t.Fatal("отмена во время выбора папки", err)
	}
	if err := c.exportParticipants(t.Context(), query, func(context.Context) (string, error) { return ".", nil }); err != exportError {
		t.Fatal("относительный путь", err)
	}
	dir := t.TempDir()
	// Обновление локального журнала во время выбора папки аннулирует экспорт.
	split, err := sampleSplit(t.Context(), "shadownet", walletManager, 482, 500)
	if err != nil {
		t.Fatal(err)
	}
	err = c.exportParticipants(t.Context(), query, func(context.Context) (string, error) {
		p := c.paymentCacheLocked()
		if err := p.accept(p.book.Append(split)); err != nil {
			t.Fatal(err)
		}
		return dir, nil
	})
	if err != exportError {
		t.Fatal("запись после изменения журнала", err)
	}
	if err = c.exportParticipants(t.Context(), query, noChoice); err != notReady {
		t.Fatal("экспорт по старой ревизии", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("лишний файл", files, err)
	}
	updated := c.Directory()
	if updated == nil || updated.Revision == d.Revision || updated.Payouts == nil || updated.Payouts.Next != nil ||
		len(updated.Payouts.Due) != 1 || updated.Payouts.Due[0].Amount != 950000 || d.Payouts != nil {
		t.Fatal("неверная проекция выплат")
	}
	query = directoryTarget + ":" + updated.Revision + ":30"
	if err := c.exportParticipants(t.Context(), query, func(context.Context) (string, error) { return dir, nil }); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatal("количество файлов", err)
	}
	file := files[0]
	if info, err := file.Info(); err != nil || info.Mode() != 0600 || strings.Contains(file.Name(), walletManager) ||
		!strings.HasSuffix(file.Name(), ".csv") {
		t.Fatal("имя или права файла", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, file.Name()))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil || len(rows) != 3 || len(rows[0]) != 14 {
		t.Fatal("CSV", rows, err)
	}
	stamp := time.Unix(updated.end(), 0).UTC().Format(time.RFC3339)
	if rows[1][4] != directoryKT || rows[1][13] != "0" ||
		!slices.Equal(rows[2], []string{"shadownet", walletManager, stamp, "101", walletOther, "both", "active", "1000001", "2000000", "3000001", "30", "", "", "950000"}) {
		t.Fatal("суммы, начисления и неизвестные значения", rows)
	}
}

func TestDelegatorsCSVIncludesFormer(t *testing.T) {
	const end int64 = 1751234567
	d := &Directory{participantHistory: &participantHistory{Network: "shadownet", Baker: walletManager, Level: 101,
		Samples: []participantSample{{Time: end - 60*utcDay}, {Time: end}},
		Rows: []participantRow{
			{Address: directoryKT, Role: "delegate", Balances: []int64{1000, 0}},
			{Address: walletOther, Role: "staker", Staked: 6001, Joined: end - utcDay, Balances: []int64{0, 6001}},
		},
	}}
	var buf bytes.Buffer
	if err := writeParticipantsCSV(&buf, d, 60); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 3 || len(rows[0]) != 14 || rows[1][4] != directoryKT || rows[1][6] != "left" ||
		rows[1][11] != "-1000" || rows[2][6] != "new" || rows[2][11] != "6001" || rows[2][13] != "" {
		t.Fatal(rows, err)
	}
}
