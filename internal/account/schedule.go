package account

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"
)

// Schedule содержит только наблюдаемые данные. Пустая Phase и нулевой
// BlocksPerCycle независимо указывают на неполный ответ по периоду или циклу.
type Schedule struct {
	Address, Protocol, Phase, Proposal      string
	HeadTime                                time.Time
	Level, BlockDelay, Cycle, CyclePosition int64
	BlocksPerCycle, Period, Remaining       int64
	ActivationLevel                         int64
	Baked                                   []int64
	BakedChecked                            bool
}

// InspectSchedule работает только с локальным узлом. Даже без делегата
// календарь показывает циклы и голосования. Все запросы привязаны к одному хешу.
func InspectSchedule(ctx context.Context, port int, manager string) (Schedule, error) {
	if port <= 0 || port > 65535 || manager != "" && !Valid(manager) {
		return Schedule{}, invalidNetwork
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	head, block, err := endpoint(port).protocolHead(ctx)
	if err != nil {
		return Schedule{}, err
	}
	if age := time.Since(head.Timestamp); age < -15*time.Second || age >= time.Minute {
		return Schedule{}, invalidNetwork
	}
	s := Schedule{Address: manager, Protocol: head.Protocol, Level: head.Level, HeadTime: head.Timestamp}
	var c struct {
		Blocks int64  `json:"blocks_per_cycle"`
		Delay  string `json:"minimal_block_delay"`
	}
	if block.get(ctx, "/context/constants", &c) == nil {
		if seconds, err := strconv.ParseInt(c.Delay, 10, 32); err == nil && walletAmount(c.Delay, true) {
			s.BlockDelay = seconds
		}
		r := Report{Level: head.Level, HeadTime: head.Timestamp}
		if c.Blocks > 0 && c.Blocks <= math.MaxInt32 && r.loadCycle(ctx, block, c.Blocks) == nil &&
			c.Blocks-r.CyclePosition <= math.MaxInt32-r.Level {
			s.Cycle, s.CyclePosition, s.BlocksPerCycle = r.Cycle, r.CyclePosition, r.BlocksPerCycle
		}
	}
	g := Governance{Level: head.Level}
	if g.loadPeriodPosition(ctx, block) == nil {
		s.Phase, s.Period, s.Remaining = g.Phase, g.Period, g.Remaining
		var candidate string
		if g.Phase != "proposal" && block.get(ctx, "/votes/current_proposal", &candidate) == nil && ValidProtocolHash(candidate) {
			s.Proposal = candidate
			// Активация происходит на последнем блоке периода внедрения.
			// Следующий блок обрабатывается уже по правилам нового протокола.
			if g.Phase == "adoption" && (s.BlocksPerCycle == 0 || (s.CyclePosition+g.Remaining+1)%s.BlocksPerCycle == 0) {
				s.ActivationLevel = head.Level + g.Remaining
			}
		}
	}
	if manager != "" {
		s.loadBaked(ctx, block)
	}
	if err := ctx.Err(); err != nil {
		return Schedule{}, err
	}
	if time.Since(head.Timestamp) >= time.Minute {
		return Schedule{}, invalidNetwork
	}
	return s, nil
}

// Блок финализирован после двух подтверждений. Пропущенные метаданные
// не означают, что блок создал кто-то другой. Проверяем максимум семь блоков.
func (s *Schedule) loadBaked(ctx context.Context, block localRPC) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	s.BakedChecked = s.Level > 2
	for delta := int64(2); delta <= 8 && delta < s.Level; delta++ {
		level := s.Level - delta
		var metadata struct {
			Protocol  string                `json:"protocol"`
			LevelInfo struct{ Level int64 } `json:"level_info"`
			Baker     json.RawMessage       `json:"baker"`
		}
		if block.get(ctx, fmt.Sprintf("~%d/metadata", delta), &metadata) != nil ||
			metadata.Protocol != s.Protocol || metadata.LevelInfo.Level != level {
			s.BakedChecked = false
			if ctx.Err() != nil {
				break
			}
			continue
		}
		// Только baker (делегат, подписавший блок). При повторном предложении
		// proposer может отличаться, консенсусный ключ тоже не равен делегату.
		var baker string
		if json.Unmarshal(metadata.Baker, &baker) != nil {
			var ref delegateRef
			if json.Unmarshal(metadata.Baker, &ref) == nil {
				baker = ref.Delegate
			}
		}
		if !Valid(baker) {
			s.BakedChecked = false
		} else if baker == s.Address {
			s.Baked = append(s.Baked, level)
		}
	}
	slices.Reverse(s.Baked)
}
