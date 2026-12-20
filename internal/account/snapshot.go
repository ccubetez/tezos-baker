package account

import (
	"context"
	"errors"
	"math"
	"strconv"
	"time"

	"baker/internal/octez"
)

type blockHeader struct {
	ChainID   string    `json:"chain_id"`
	Hash      string    `json:"hash"`
	Level     int64     `json:"level"`
	Protocol  string    `json:"protocol"`
	Timestamp time.Time `json:"timestamp"`
}

var unsupportedProtocol = errors.New("Для работы с ключами нужен поддерживаемый протокол Ushuaia (026)")

// Все операции с ключами по-прежнему требуют протокол 026.
func (rpc localRPC) verifiedHead(ctx context.Context) (blockHeader, localRPC, error) {
	h, block, err := rpc.protocolHead(ctx)
	if err != nil {
		return h, "", err
	}
	if h.Protocol != BindProtocol {
		return h, "", unsupportedProtocol
	}
	return h, block, nil
}

// Для чтения допускаем и более новый протокол, но не блок его смены.
// Все последующие запросы одного снимка идут по проверенному хешу.
func (rpc localRPC) protocolHead(ctx context.Context) (blockHeader, localRPC, error) {
	var h blockHeader
	if err := rpc.verify(ctx); err != nil {
		return h, "", err
	}
	if err := rpc.get(ctx, "/chains/main/blocks/head/header", &h); err != nil {
		return h, "", err
	}
	if h.ChainID != octez.ChainID || !bindBranchValid(h.Hash) || h.Level < 1 || h.Level > math.MaxInt32 {
		return h, "", invalidNetwork
	}
	block := rpc + localRPC("/chains/main/blocks/"+h.Hash)
	var protocols struct {
		Protocol string `json:"protocol"`
		Next     string `json:"next_protocol"`
	}
	if err := block.get(ctx, "/protocols", &protocols); err != nil {
		return h, "", err
	}
	if !ValidProtocolHash(h.Protocol) || protocols.Protocol != h.Protocol || protocols.Next != h.Protocol {
		return h, "", unsupportedProtocol
	}
	return h, block, nil
}

type parameters struct {
	policyConstants
	Stake   string `json:"minimal_frozen_stake"`
	Power   string `json:"minimal_stake"`
	Blocks  int64  `json:"blocks_per_cycle"`
	Delay   *int64 `json:"consensus_key_activation_delay"`
	Seconds string `json:"minimal_block_delay"`
}

func (r *Report) loadCycle(ctx context.Context, block localRPC, blocks int64) error {
	var level struct {
		Level    int64  `json:"level"`
		Cycle    *int64 `json:"cycle"`
		Position *int64 `json:"cycle_position"`
	}
	if err := block.get(ctx, "/helpers/current_level", &level); err != nil {
		return err
	}
	if r.HeadTime.IsZero() || level.Level != r.Level || level.Cycle == nil || *level.Cycle < 0 || *level.Cycle > r.Level ||
		blocks < 1 || blocks > math.MaxInt32 || level.Position == nil || *level.Position < 0 ||
		*level.Position >= blocks || *level.Position >= r.Level {
		return walletDataError
	}
	r.Cycle, r.CyclePosition, r.BlocksPerCycle = *level.Cycle, *level.Position, blocks
	return nil
}

func (r *Report) loadClock(ctx context.Context, block localRPC, params parameters) error {
	clock := Report{Level: r.Level, HeadTime: r.HeadTime}
	if err := clock.loadCycle(ctx, block, params.Blocks); err != nil {
		return err
	}
	if params.Delay == nil || *params.Delay < 0 || *params.Delay > math.MaxInt32-clock.Cycle-1 || !walletAmount(params.Seconds, true) {
		return walletDataError
	}
	seconds, err := strconv.ParseInt(params.Seconds, 10, 32)
	if err != nil {
		return walletDataError
	}
	r.BlockDelay, r.ActivationDelay = seconds, *params.Delay
	r.Cycle, r.CyclePosition, r.BlocksPerCycle = clock.Cycle, clock.CyclePosition, clock.BlocksPerCycle
	return nil
}

// Раньше в цикле могло быть другое число блоков. Отсчёт идёт от первого
// блока текущего цикла. Конец таймера не подтверждает смену активного ключа.
func (r *Report) activation(keys key) error {
	pending, cycle, count, err := keys.nextPending(r.Cycle)
	if err != nil || cycle > r.Cycle+r.ActivationDelay+1 {
		return walletDataError
	}
	if count == 0 {
		return nil
	}
	level := r.Level - r.CyclePosition + (cycle-r.Cycle)*r.BlocksPerCycle
	if level <= r.Level || level > math.MaxInt32 {
		return walletDataError
	}
	r.Pending, r.PendingCycle, r.PendingCount, r.ActivationLevel = pending, cycle, count, level
	return nil
}
