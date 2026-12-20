package control

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/platform"
	"baker/internal/rewards"
)

// Снимки в целых мьютезах. На день UTC хранится последняя полная выборка.
// Пропущенные дни не интерполируются. Ноль на известную дату означает, что
// в этот день у адреса не было средств в выборке данного бейкера.
const (
	utcDay         = int64(86400)
	historyWindow  = 60
	maxHistoryRows = 60000
	maxHistoryFile = 80 << 20
)

var historyErr = errors.New("Не удалось прочитать или сохранить историю участников")

type participantSample struct {
	Time      int64 `json:"time"`
	Count     int   `json:"count"`
	Delegated int64 `json:"delegated"`
	Staked    int64 `json:"staked"`
}
type participantRow struct {
	Address, Role                   string
	Joined, Seen, Delegated, Staked int64
	Balances                        []int64
}
type participantHistory struct {
	Network, Baker string
	Level          int64
	Samples        []participantSample
	Rows           []participantRow
}

func participantRole(delegated, staked int64) string {
	switch {
	case delegated > 0 && staked > 0:
		return "both"
	case staked > 0:
		return "staker"
	default:
		return "delegate"
	}
}

func (h *participantHistory) end() int64 {
	if h == nil || len(h.Samples) == 0 {
		return 0
	}
	return h.Samples[len(h.Samples)-1].Time
}
func (h *participantHistory) valid(network, baker string, now time.Time) bool {
	if h.Network != network || h.Baker != baker || !account.Valid(baker) || h.Level <= 0 || h.Level > 1<<31-1 || h.Rows == nil || len(h.Rows) > maxHistoryRows || len(h.Samples) < 1 || len(h.Samples) > historyWindow+1 || h.end() > now.Unix()+60 {
		return false
	}
	if _, err := chain.Lookup(network); err != nil {
		return false
	}
	totals := make([]int64, len(h.Samples))
	counts := make([]int, len(h.Samples))
	var lastDay int64
	for _, s := range h.Samples {
		day := s.Time / utcDay
		if day <= lastDay || day > h.end()/utcDay || h.end()/utcDay-day > historyWindow || s.Delegated < 0 || s.Staked < 0 || s.Delegated > maxPayout-s.Staked {
			return false
		}
		lastDay = day
	}
	var previous string
	var delegated, staked int64
	for _, r := range h.Rows {
		if r.Address <= previous || r.Address == baker || (!account.Valid(r.Address) && !account.ValidContract(r.Address)) || len(r.Balances) != len(h.Samples) || r.Joined < 0 || r.Joined > r.Seen || r.Seen > h.end() || r.Seen/utcDay < h.end()/utcDay-historyWindow {
			return false
		}
		previous = r.Address
		if r.Role != "delegate" && r.Role != "both" && r.Role != "staker" || r.Delegated < 0 || r.Delegated > maxPayout-delegated || r.Staked < 0 || r.Staked > maxPayout-staked {
			return false
		}
		delegated += r.Delegated
		staked += r.Staked
		amount := r.Delegated + r.Staked
		if r.Balances[len(r.Balances)-1] != amount || amount > 0 && (r.Seen != h.end() || r.Role != participantRole(r.Delegated, r.Staked)) {
			return false
		}
		for i, b := range r.Balances {
			if b < 0 || b > maxPayout-totals[i] {
				return false
			}
			totals[i] += b
			if b > 0 {
				counts[i]++
			}
		}
	}
	for i, s := range h.Samples {
		if s.Count != counts[i] || s.Delegated+s.Staked != totals[i] {
			return false
		}
	}
	last := h.Samples[len(h.Samples)-1]
	return delegated == last.Delegated && staked == last.Staked
}

// Готовим независимый снимок. Уже открытый экран или CSV продолжает
// читать предыдущую версию без блокировки работы узла.
func mergeParticipants(ctx context.Context, h *participantHistory, network, address string, roster rewards.Roster, now time.Time) (*participantHistory, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if roster.Time <= 0 || roster.Time > now.Unix()+60 || roster.Time < now.Unix()-300 || roster.Rows == nil || len(roster.Rows) > maxHistoryRows {
		return nil, rewards.ErrInvalid
	}
	next := &participantHistory{Network: network, Baker: address, Level: roster.Level}
	day := roster.Time / utcDay
	first, cut := 0, 0
	if h != nil {
		if h.Network != network || h.Baker != address || roster.Time < h.end() || roster.Level < h.Level {
			return nil, rewards.ErrStale
		}
		cut = len(h.Samples)
		if day == h.end()/utcDay {
			cut--
		}
		for first < cut && h.Samples[first].Time/utcDay < day-historyWindow {
			first++
		}
		next.Samples = slices.Clone(h.Samples[first:cut])
	}
	positions := make(map[string]int, len(roster.Rows))
	next.Rows = make([]participantRow, 0, len(roster.Rows))
	if h != nil {
		for _, row := range h.Rows {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if row.Seen/utcDay < day-historyWindow {
				continue
			}
			row.Delegated = 0
			row.Staked = 0
			balances := make([]int64, cut-first+1)
			copy(balances, row.Balances[first:cut])
			row.Balances = balances
			positions[row.Address] = len(next.Rows)
			next.Rows = append(next.Rows, row)
		}
	}
	sample := participantSample{Time: roster.Time, Count: len(roster.Rows)}
	for _, p := range roster.Rows {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if p.Delegated < 0 || p.Staked < 0 || p.Delegated > maxPayout-sample.Delegated || p.Staked > maxPayout-sample.Staked || p.Delegated+p.Staked == 0 {
			return nil, rewards.ErrInvalid
		}
		idx, found := positions[p.Address]
		if !found {
			if len(next.Rows) >= maxHistoryRows {
				return nil, rewards.ErrInvalid
			}
			idx = len(next.Rows)
			positions[p.Address] = idx
			next.Rows = append(next.Rows, participantRow{Address: p.Address, Balances: make([]int64, cut-first+1)})
		}
		r := &next.Rows[idx]
		if r.Delegated+r.Staked > 0 {
			return nil, rewards.ErrInvalid
		}
		r.Joined = p.Joined
		r.Seen = roster.Time
		r.Delegated = p.Delegated
		r.Staked = p.Staked
		r.Role = participantRole(p.Delegated, p.Staked)
		r.Balances[cut-first] = p.Delegated + p.Staked
		sample.Delegated += p.Delegated
		sample.Staked += p.Staked
	}
	next.Samples = append(next.Samples, sample)
	slices.SortFunc(next.Rows, func(a, b participantRow) int { return cmp.Compare(a.Address, b.Address) })
	if !next.valid(network, address, now) {
		return nil, rewards.ErrInvalid
	}
	return next, nil
}

func historyPath(home, network, address string) string {
	return filepath.Join(home, "participants-"+network+"-"+address+".json")
}
func loadParticipants(home, network, address string, now time.Time) (*participantHistory, error) {
	if !account.Valid(address) {
		return nil, historyErr
	}
	if _, err := chain.Lookup(network); err != nil {
		return nil, historyErr
	}
	if platform.PrivateDir(home) != nil {
		return nil, historyErr
	}
	path := historyPath(home, network, address)
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, historyErr
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > maxHistoryFile {
		return nil, historyErr
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Nlink != 1 || st.Uid != uint32(os.Getuid()) {
		return nil, historyErr
	}
	var h participantHistory
	d := json.NewDecoder(io.LimitReader(f, maxHistoryFile+1))
	d.DisallowUnknownFields()
	if d.Decode(&h) != nil || d.Decode(new(any)) != io.EOF || !h.valid(network, address, now) {
		return nil, historyErr
	}
	return &h, nil
}

// Запись и fsync идут вне блокировки контроллера. Под блокировкой
// повторно проверяется активный профиль и выполняется только rename.
func stageParticipants(home string, h *participantHistory) (string, error) {
	if platform.PrivateDir(home) != nil {
		return "", historyErr
	}
	f, err := os.CreateTemp(home, ".participants-*")
	if err != nil {
		return "", historyErr
	}
	err = json.NewEncoder(f).Encode(h)
	if err == nil {
		if info, e := f.Stat(); e != nil || info.Size() > maxHistoryFile {
			err = historyErr
		}
	}
	if err == nil {
		err = f.Sync()
	}
	if cl := f.Close(); err == nil {
		err = cl
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", historyErr
	}
	return f.Name(), nil
}
