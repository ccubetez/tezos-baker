package control

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"baker/internal/rewards"
)

const sampleContract = "KT1RJ6PbjHpwc3M5rw5s2Nbmefwbuwbdxton"

func observationTime() time.Time {
	return time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
}

func observe(t *testing.T, prev *participantHistory, at time.Time, members ...rewards.Participant) *participantHistory {
	t.Helper()
	if members == nil {
		members = []rewards.Participant{}
	}
	v := rewards.Roster{Time: at.Unix(), Level: at.Unix() / 5, Rows: members}
	got, err := mergeParticipants(t.Context(), prev, "shadownet", walletManager, v, at)
	if err != nil || got == nil || !got.valid("shadownet", walletManager, at) {
		t.Fatalf("merge at %v: %v", at, err)
	}
	return got
}

func TestParticipantHistoryUTCAndChurn(t *testing.T) {
	// Обе первые проверки приходятся на одну местную дату, но разные дни UTC.
	at := observationTime().In(time.FixedZone("MSK", 3*3600))
	user := rewards.Participant{Address: walletOther, Delegated: 10, Staked: 3, Joined: at.Add(-24 * time.Hour).Unix()}
	contract := rewards.Participant{Address: sampleContract, Delegated: 4}
	first := observe(t, nil, at.Add(-time.Second), user, contract)
	if first.Rows[0].Address != sampleContract || first.Rows[1].Role != "both" || first.Samples[0] != (participantSample{Time: at.Unix() - 1, Count: 2, Delegated: 14, Staked: 3}) {
		t.Fatal("initial roles, sorting or totals", first)
	}
	// Смена роли, выход и повторное делегирование на тот же адрес.
	user.Delegated = 0
	second := observe(t, first, at, user)
	if len(second.Samples) != 2 || second.Rows[1].Role != "staker" || !slices.Equal(second.Rows[0].Balances, []int64{4, 0}) || second.Rows[0].Seen != at.Unix()-1 {
		t.Fatal("UTC boundary or departed participant", second)
	}
	third := observe(t, second, at.Add(time.Hour), contract)
	if len(third.Samples) != 2 || third.end() != at.Add(time.Hour).Unix() || third.Samples[1].Count != 1 || !slices.Equal(third.Rows[0].Balances, []int64{4, 4}) ||
		!slices.Equal(third.Rows[1].Balances, []int64{13, 0}) || third.Rows[1].Role != "staker" || third.Rows[1].Seen != at.Unix() {
		t.Fatal("same-day replacement", third)
	}
	if !slices.Equal(second.Rows[1].Balances, []int64{13, 3}) || second.Samples[1].Staked != 3 || second.Rows[0].Delegated != 0 {
		t.Fatal("previous snapshot was mutated")
	}
	user.Joined = at.AddDate(0, 0, 4).Unix()
	user.Staked = 1
	next := observe(t, third, at.AddDate(0, 0, 7), user)
	if len(next.Samples) != 3 || len(next.Rows) != 2 || next.Rows[1].Joined != user.Joined ||
		!slices.Equal(next.Rows[1].Balances, []int64{13, 0, 1}) || !slices.Equal(next.Rows[0].Balances, []int64{4, 4, 0}) {
		t.Fatal("gap was filled, duplicate participant or wrong rejoin", next)
	}
	// Снимки доступны читателям независимо от последующих обновлений.
	next.Rows[0].Balances[0] = 100
	next.Samples[0].Count = 80
	if third.Rows[0].Balances[0] != 4 || third.Samples[0].Count != 2 {
		t.Fatal("shared slices")
	}
}

func TestParticipantHistoryRetention(t *testing.T) {
	at := observationTime()
	contract := rewards.Participant{Address: sampleContract, Delegated: 1}
	user := rewards.Participant{Address: walletOther, Staked: 2}
	h := observe(t, nil, at, user, contract)
	for d := 1; d <= 60; d++ {
		user.Staked++
		h = observe(t, h, at.AddDate(0, 0, d), user)
	}
	if len(h.Samples) != 61 || len(h.Rows) != 2 || h.Rows[0].Seen != at.Unix() || h.Rows[0].Balances[0] != 1 {
		t.Fatal("60-day endpoint dropped")
	}
	h = observe(t, h, at.AddDate(0, 0, 61), user)
	if len(h.Samples) != 61 || h.Samples[0].Time != at.AddDate(0, 0, 1).Unix() || len(h.Rows) != 1 ||
		h.Rows[0].Address != walletOther || len(h.Rows[0].Balances) != 61 || h.Rows[0].Balances[0] != 3 {
		t.Fatal("old sample or row retained", h)
	}
	h = observe(t, h, at.AddDate(0, 0, 122))
	if len(h.Samples) != 1 || h.Rows == nil || len(h.Rows) != 0 || h.Samples[0].Count != 0 {
		t.Fatal("empty roster after a long gap", h)
	}
	h = observe(t, h, at.AddDate(0, 0, 123), contract)
	if !slices.Equal(h.Rows[0].Balances, []int64{0, 1}) {
		t.Fatal("new row missing historical zero")
	}
}

// Детерминированная отмена при обходе строк, без гонки с таймером.
type cancelWhileMerging struct {
	context.Context
	cancel context.CancelFunc
	checks int
}

func (c *cancelWhileMerging) Err() error {
	c.checks++
	if c.checks == 2 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestParticipantHistoryMergeGuards(t *testing.T) {
	at := observationTime()
	user := rewards.Participant{Address: walletOther, Delegated: 1}
	old := observe(t, nil, at, user)
	before, _ := json.Marshal(old)
	for name, change := range map[string]func(*rewards.Roster){
		"nil rows":          func(v *rewards.Roster) { v.Rows = nil },
		"oversize":          func(v *rewards.Roster) { v.Rows = make([]rewards.Participant, maxHistoryRows+1) },
		"old time":          func(v *rewards.Roster) { v.Time-- },
		"old block":         func(v *rewards.Roster) { v.Level-- },
		"invalid level":     func(v *rewards.Roster) { v.Level = 1 << 31 },
		"future":            func(v *rewards.Roster) { v.Time += 61 },
		"duplicate":         func(v *rewards.Roster) { v.Rows = append(v.Rows, user) },
		"self":              func(v *rewards.Roster) { v.Rows[0].Address = walletManager },
		"bad checksum":      func(v *rewards.Roster) { v.Rows[0].Address = walletOther[:35] + "0" },
		"negative":          func(v *rewards.Roster) { v.Rows[0].Delegated = -1 },
		"empty participant": func(v *rewards.Roster) { v.Rows[0].Delegated = 0 },
		"invalid joined":    func(v *rewards.Roster) { v.Rows[0].Joined = v.Time + 1 },
		"overflow":          func(v *rewards.Roster) { v.Rows[0].Staked = maxPayout },
		"unsafe aggregate": func(v *rewards.Roster) {
			v.Rows = append(v.Rows, rewards.Participant{Address: sampleContract, Delegated: maxPayout})
		},
	} {
		t.Run(name, func(t *testing.T) {
			v := rewards.Roster{Time: at.Unix(), Level: old.Level, Rows: []rewards.Participant{user}}
			change(&v)
			got, err := mergeParticipants(t.Context(), old, old.Network, old.Baker, v, at)
			if err == nil || got != nil {
				t.Fatal("invalid merge accepted", got)
			}
			after, _ := json.Marshal(old)
			if !slices.Equal(after, before) {
				t.Fatal("failed merge mutated original snapshot")
			}
		})
	}
	valid := rewards.Roster{Time: at.Unix(), Level: old.Level, Rows: []rewards.Participant{user}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := mergeParticipants(ctx, old, old.Network, old.Baker, valid, at); !errors.Is(err, context.Canceled) || got != nil {
		t.Fatal("cancellation ignored", err)
	}
	for _, prev := range []*participantHistory{nil, old} {
		interrupted, stop := context.WithCancel(t.Context())
		during := &cancelWhileMerging{Context: interrupted, cancel: stop}
		got, err := mergeParticipants(during, prev, old.Network, old.Baker, valid, at)
		stop()
		if !errors.Is(err, context.Canceled) || got != nil {
			t.Fatal("cancellation during merge ignored", err)
		}
	}
	for _, p := range [][2]string{{"mainnet", walletManager}, {"shadownet", walletOther}} {
		if got, err := mergeParticipants(t.Context(), old, p[0], p[1], valid, at); !errors.Is(err, rewards.ErrStale) || got != nil {
			t.Fatal("merged across profiles", err)
		}
	}
	if got, err := mergeParticipants(t.Context(), nil, old.Network, old.Baker, valid, at.Add(301*time.Second)); err == nil || got != nil {
		t.Fatal("old index accepted")
	}
}

func TestParticipantHistoryValidation(t *testing.T) {
	at := observationTime()
	members := []rewards.Participant{{Address: walletOther, Staked: 2}, {Address: sampleContract, Delegated: 1}}
	if new(participantHistory).end() != 0 || (*participantHistory)(nil).end() != 0 {
		t.Fatal("missing history has timestamp")
	}
	base := observe(t, nil, at.AddDate(0, 0, -1), members...)
	unsupported := *base
	unsupported.Network = "unsupported"
	if unsupported.valid(unsupported.Network, unsupported.Baker, at) {
		t.Fatal("unknown network accepted")
	}
	for name, corrupt := range map[string]func(*participantHistory){
		"network":                func(h *participantHistory) { h.Network = "mainnet" },
		"baker":                  func(h *participantHistory) { h.Baker = walletOther },
		"zero block":             func(h *participantHistory) { h.Level = 0 },
		"missing samples":        func(h *participantHistory) { h.Samples = nil },
		"missing rows":           func(h *participantHistory) { h.Rows = nil },
		"same day":               func(h *participantHistory) { h.Samples[0].Time = h.end() },
		"retention":              func(h *participantHistory) { h.Samples[0].Time = h.end() - 61*utcDay },
		"future":                 func(h *participantHistory) { h.Samples[1].Time += 61 },
		"negative":               func(h *participantHistory) { h.Samples[0].Staked = -1 },
		"bad count":              func(h *participantHistory) { h.Samples[0].Count++ },
		"bad total":              func(h *participantHistory) { h.Samples[0].Delegated++ },
		"wrong split":            func(h *participantHistory) { h.Samples[1].Delegated++; h.Samples[1].Staked-- },
		"length":                 func(h *participantHistory) { h.Rows[0].Balances = nil },
		"unsorted":               func(h *participantHistory) { slices.Reverse(h.Rows) },
		"duplicate":              func(h *participantHistory) { h.Rows[1].Address = sampleContract },
		"unknown role":           func(h *participantHistory) { h.Rows[0].Role = "none" },
		"wrong role":             func(h *participantHistory) { h.Rows[0].Role = "both" },
		"join after observation": func(h *participantHistory) { h.Rows[0].Joined = h.end() + 1 },
		"past seen":              func(h *participantHistory) { h.Rows[1].Seen-- },
		"wrong balance":          func(h *participantHistory) { h.Rows[0].Balances[1]++ },
		"negative historical":    func(h *participantHistory) { h.Rows[1].Balances[0] = -1 },
		"unsafe aggregate":       func(h *participantHistory) { h.Rows[1].Balances[0] = maxPayout },
	} {
		t.Run(name, func(t *testing.T) {
			h := observe(t, base, at, members...)
			corrupt(h)
			if h.valid("shadownet", walletManager, at) {
				t.Fatalf("invalid history accepted: %+v", h)
			}
		})
	}
}

func TestParticipantHistoryDiskIsolation(t *testing.T) {
	home := filepath.Join(t.TempDir(), "profile")
	at := observationTime()
	h := observe(t, nil, at, rewards.Participant{Address: walletOther, Delegated: 17})
	tmp, err := stageParticipants(home, h)
	if err != nil || filepath.Dir(tmp) != home || strings.Contains(filepath.Base(tmp), walletManager) {
		t.Fatal("stage", tmp, err)
	}
	for path, mode := range map[string]os.FileMode{home: 0700, tmp: 0600} {
		if s, err := os.Lstat(path); err != nil || s.Mode().Perm() != mode {
			t.Fatal("permissions", path, err)
		}
	}
	if pending, err := loadParticipants(home, h.Network, h.Baker, at); err != nil || pending != nil {
		t.Fatal("uncommitted data visible", err)
	}
	path := historyPath(home, h.Network, h.Baker)
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadParticipants(home, h.Network, h.Baker, at.Add(time.Hour))
	if err != nil || !reflect.DeepEqual(h, loaded) {
		t.Fatal("disk roundtrip", loaded, err)
	}
	next := observe(t, h, at.Add(time.Minute))
	newPath, err := stageParticipants(home, next)
	if err != nil {
		t.Fatal(err)
	}
	if current, err := loadParticipants(home, h.Network, h.Baker, at); err != nil || !reflect.DeepEqual(current, h) {
		t.Fatal("staging overwrote old snapshot", err)
	}
	if err := os.Rename(newPath, path); err != nil {
		t.Fatal(err)
	}
	if updated, err := loadParticipants(home, h.Network, h.Baker, at.Add(time.Minute)); err != nil || !reflect.DeepEqual(updated, next) {
		t.Fatal("new snapshot not visible", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range [][2]string{{"mainnet", walletManager}, {"shadownet", walletOther}} {
		if got, err := loadParticipants(home, p[0], p[1], at); err != nil || got != nil {
			t.Fatal("foreign history visible", err)
		}
		if err := os.WriteFile(historyPath(home, p[0], p[1]), raw, 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := loadParticipants(home, p[0], p[1], at); !errors.Is(err, historyErr) || got != nil {
			t.Fatal("foreign file accepted", err)
		}
	}
}

func TestParticipantHistoryDiskGuards(t *testing.T) {
	at := observationTime()
	h := observe(t, nil, at, rewards.Participant{Address: walletOther, Staked: 2})
	raw, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"symlink", "hardlink", "directory", "oversize", "permissions", "corrupt", "trailing", "unknown", "null", "truncated", "home symlink", "home permissions"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			home := filepath.Join(dir, "profile")
			if err := os.Mkdir(home, 0700); err != nil {
				t.Fatal(err)
			}
			path := historyPath(home, h.Network, h.Baker)
			data := raw
			switch kind {
			case "corrupt":
				data = []byte(strings.Replace(string(raw), `"count":1`, `"count":2`, 1))
			case "trailing":
				data = append(slices.Clone(raw), ' ', '{', '}')
			case "unknown":
				data = append([]byte(`{"unexpected":0,`), raw[1:]...)
			case "null":
				data = []byte("null")
			case "truncated":
				data = raw[:len(raw)-1]
			}
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			var err error
			switch kind {
			case "symlink":
				target := filepath.Join(dir, "target")
				if err := os.Rename(path, target); err != nil {
					t.Fatal(err)
				}
				err = os.Symlink(target, path)
			case "hardlink":
				err = os.Link(path, filepath.Join(dir, "other"))
			case "directory":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				err = os.Mkdir(path, 0700)
			case "oversize":
				err = os.Truncate(path, maxHistoryFile+1)
			case "permissions":
				err = os.Chmod(path, 0644)
			case "home symlink":
				link := filepath.Join(dir, "link")
				err = os.Symlink(home, link)
				home = link
			case "home permissions":
				err = os.Chmod(home, 0755)
			}
			if err != nil {
				t.Fatal(err)
			}
			if got, err := loadParticipants(home, h.Network, h.Baker, at); !errors.Is(err, historyErr) || got != nil {
				t.Fatal("invalid file accepted", err)
			}
			if strings.HasPrefix(kind, "home ") {
				if tmp, err := stageParticipants(home, h); tmp != "" || !errors.Is(err, historyErr) {
					t.Fatal("unsafe staging allowed", err)
				}
			}
		})
	}
	for _, p := range [][2]string{{"../bad", walletManager}, {"shadownet", "../bad"}} {
		if got, err := loadParticipants(t.TempDir(), p[0], p[1], at); !errors.Is(err, historyErr) || got != nil {
			t.Fatal("invalid profile accepted", err)
		}
	}
}
