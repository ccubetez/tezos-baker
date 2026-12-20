package account

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"time"
)

// Governance — открытые данные одного блока. Веса хранятся строками в
// микротезах. Порог в сотых долях процента, -1 означает отсутствие данных.
type Governance struct {
	Branch, Protocol, Address, Phase, Model, Proposal, Ballot string
	Level, Period, Position, Remaining, BlockDelay, MaxTTL    int64
	Quorum, MinProposalQuorum, ProposalsLeft                  int64
	HeadTime                                                  time.Time
	Power, Total, Yea, Nay, Pass                              string
	Proposals                                                 []ProtocolProposal
	Supported                                                 []string
}

type ProtocolProposal struct{ Hash, Power string }

var invalidGovernance = errors.New("Локальный узел не подтвердил данные голосования. Обновите их после следующего блока")

func ValidProtocolHash(hash string) bool {
	return len(hash) == 51 && hash[0] == 'P' && bytes.HasPrefix(checked58(hash, 34), []byte{2, 170})
}

// InspectGovernance не обращается к внешним источникам. Без адреса делегата
// возвращаются только данные сети. Подписание требует отдельной проверки.
func InspectGovernance(ctx context.Context, port int, manager string) (Governance, error) {
	var empty Governance
	if port < 1 || port > 65535 || manager != "" && !Valid(manager) {
		return empty, invalidGovernance
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	h, block, err := endpoint(port).protocolHead(ctx)
	if err != nil {
		return empty, err
	}
	g := Governance{
		Branch: h.Hash, Protocol: h.Protocol, Level: h.Level, HeadTime: h.Timestamp, Address: manager,
		Quorum: -1, MinProposalQuorum: -1, ProposalsLeft: -1,
		Power: "0", Proposals: []ProtocolProposal{}, Supported: []string{},
	}
	if err := g.loadPeriod(ctx, block); err != nil {
		return empty, err
	}
	if err := g.loadVotes(ctx, block); err != nil {
		return empty, err
	}
	if manager != "" {
		if err := g.loadVotingInfo(ctx, block); err != nil {
			return empty, err
		}
	}
	if ctx.Err() != nil {
		return empty, ctx.Err()
	}
	if age := time.Since(h.Timestamp); age < -15*time.Second || age >= time.Minute {
		return empty, invalidGovernance
	}
	return g, nil
}

type votingConstants struct {
	Delay        string `json:"minimal_block_delay"`
	TTL          *int64 `json:"max_operations_time_to_live"`
	MinQuorum    *int64 `json:"min_proposal_quorum"`
	Model        string `json:"governance_model"`
	MaxProposals *int64 `json:"max_proposals_per_delegate"`
}

func (g *Governance) loadPeriodPosition(ctx context.Context, block localRPC) error {
	var period struct {
		Period struct {
			Index *int64 `json:"index"`
			Kind  string `json:"kind"`
		} `json:"voting_period"`
		Position, Remaining *int64
	}
	if err := block.get(ctx, "/votes/current_period", &period); err != nil {
		return err
	}
	// В последнем блоке счётчики в контексте уже сброшены для следующего
	// периода, а current_period ещё описывает завершающийся период.
	if period.Period.Index == nil || *period.Period.Index < 0 || *period.Period.Index > math.MaxInt32 ||
		period.Position == nil || *period.Position < 0 || *period.Position >= g.Level ||
		period.Remaining == nil || *period.Remaining <= 0 || *period.Remaining > math.MaxInt32-g.Level {
		return invalidGovernance
	}
	g.Period, g.Phase, g.Position, g.Remaining = *period.Period.Index, period.Period.Kind, *period.Position, *period.Remaining
	switch g.Phase {
	case "proposal", "exploration", "cooldown", "promotion", "adoption":
	default:
		return invalidGovernance
	}
	return nil
}

func (g *Governance) loadPeriod(ctx context.Context, block localRPC) error {
	if err := g.loadPeriodPosition(ctx, block); err != nil {
		return err
	}
	var c votingConstants
	if err := block.get(ctx, "/context/constants", &c); err != nil {
		return err
	}
	delay, err := strconv.ParseInt(c.Delay, 10, 32)
	if err != nil || !walletAmount(c.Delay, true) {
		return invalidGovernance
	}
	g.BlockDelay = delay
	if c.TTL != nil {
		if *c.TTL < 1 || *c.TTL > math.MaxInt16 {
			return invalidGovernance
		}
		g.MaxTTL = *c.TTL
	}
	if c.MinQuorum != nil {
		if *c.MinQuorum < 0 || *c.MinQuorum > 10000 {
			return invalidGovernance
		}
		g.MinProposalQuorum = *c.MinQuorum
	}
	g.Model = c.Model
	if g.Protocol == BindProtocol {
		if g.Model != "" && g.Model != "full" || c.MaxProposals != nil && *c.MaxProposals != 20 {
			return invalidGovernance
		}
		g.Model = "full"
	}
	if g.Model != "" && g.Model != "full" && g.Model != "compact" || g.Model == "compact" && (g.Phase == "exploration" || g.Phase == "cooldown") {
		return invalidGovernance
	}
	var quorum *int64
	if err := block.get(ctx, "/votes/current_quorum", &quorum); err != nil {
		return err
	}
	if quorum == nil || *quorum < 0 || *quorum > 10000 {
		return invalidGovernance
	}
	g.Quorum = *quorum
	if err := block.get(ctx, "/votes/total_voting_power", &g.Total); err != nil {
		return err
	}
	if !walletAmount(g.Total, true) {
		return invalidGovernance
	}
	return nil
}

// Сравнение неотрицательных канонических десятичных строк без округления.
func exceedsPower(value, limit string) bool {
	return len(value) > len(limit) || len(value) == len(limit) && value > limit
}

func (g *Governance) loadVotes(ctx context.Context, block localRPC) error {
	var candidate *string
	if err := block.get(ctx, "/votes/current_proposal", &candidate); err != nil {
		return err
	}
	if g.Phase == "proposal" {
		if candidate != nil {
			return invalidGovernance
		}
		var proposals [][]string
		if err := block.get(ctx, "/votes/proposals", &proposals); err != nil {
			return err
		}
		if proposals == nil {
			return invalidGovernance
		}
		seen := make(map[string]bool, len(proposals))
		for _, row := range proposals {
			if len(row) != 2 || !ValidProtocolHash(row[0]) || seen[row[0]] || !walletAmount(row[1], true) || exceedsPower(row[1], g.Total) {
				return invalidGovernance
			}
			seen[row[0]] = true
			g.Proposals = append(g.Proposals, ProtocolProposal{Hash: row[0], Power: row[1]})
		}
		return nil
	}
	if candidate == nil || !ValidProtocolHash(*candidate) {
		return invalidGovernance
	}
	g.Proposal = *candidate
	if g.Phase != "exploration" && g.Phase != "promotion" {
		return nil
	}
	var ballots struct{ Yay, Nay, Pass string }
	if err := block.get(ctx, "/votes/ballots", &ballots); err != nil {
		return err
	}
	budget, _ := strconv.ParseInt(g.Total, 10, 64)
	for _, power := range []string{ballots.Yay, ballots.Nay, ballots.Pass} {
		n, err := strconv.ParseInt(power, 10, 64)
		if err != nil || !walletAmount(power, false) || n > budget {
			return invalidGovernance
		}
		budget -= n
	}
	g.Yea, g.Nay, g.Pass = ballots.Yay, ballots.Nay, ballots.Pass
	return nil
}

func (g *Governance) loadVotingInfo(ctx context.Context, block localRPC) error {
	// Для делегата вне списка Octez возвращает пустой объект. Неизвестные
	// поля или null не должны выглядеть как ещё не использованное право.
	var fields map[string]json.RawMessage
	if err := block.get(ctx, "/context/delegates/"+g.Address+"/voting_info", &fields); err != nil {
		// Для обычного адреса Octez возвращает HTTP 500 delegate.not_registered.
		// Оставляем только обзор, если на том же блоке подтверждено, что
		// контракт не делегирует себе. Ошибку зарегистрированного не скрываем.
		var contract struct {
			Balance  string
			Delegate json.RawMessage
		}
		var delegate string
		if block.get(ctx, "/context/contracts/"+g.Address, &contract) == nil && walletAmount(contract.Balance, false) &&
			(contract.Delegate == nil || json.Unmarshal(contract.Delegate, &delegate) == nil && Valid(delegate) && delegate != g.Address) {
			return nil
		}
		return err
	}
	if fields == nil {
		return invalidGovernance
	}
	var info struct {
		Power, Ballot string
		Proposals     []string
		Left          *int64
	}
	wire := map[string]any{
		"voting_power":        &info.Power,
		"current_ballot":      &info.Ballot,
		"current_proposals":   &info.Proposals,
		"remaining_proposals": &info.Left,
	}
	for k, v := range fields {
		target := wire[k]
		if target == nil || string(v) == "null" || json.Unmarshal(v, target) != nil {
			return invalidGovernance
		}
	}
	if _, ok := fields["current_ballot"]; ok && info.Ballot == "" {
		return invalidGovernance
	}
	if _, ok := fields["voting_power"]; ok && info.Power == "" {
		return invalidGovernance
	}
	if info.Power == "" {
		if info.Ballot != "" || len(info.Proposals) > 0 || info.Left != nil && *info.Left != 0 {
			return invalidGovernance
		}
		return nil
	}
	if !walletAmount(info.Power, true) || exceedsPower(info.Power, g.Total) {
		return invalidGovernance
	}
	g.Power = info.Power
	if g.Phase == "proposal" {
		if info.Ballot != "" || len(info.Proposals) > len(g.Proposals) || (g.Protocol == BindProtocol && len(info.Proposals) > 20) {
			return invalidGovernance
		}
		for _, hash := range info.Proposals {
			index := slices.IndexFunc(g.Proposals, func(p ProtocolProposal) bool { return p.Hash == hash })
			if index < 0 || slices.Contains(g.Supported, hash) || exceedsPower(g.Power, g.Proposals[index].Power) {
				return invalidGovernance
			}
			g.Supported = append(g.Supported, hash)
		}
		if info.Left != nil {
			if *info.Left < 0 || *info.Left > math.MaxInt32 {
				return invalidGovernance
			}
			g.ProposalsLeft = *info.Left
		}
		if g.Protocol == BindProtocol {
			// В 026 remaining_proposals по умолчанию равно нулю. Оно считает
			// различные предложения, а квоту расходуют и повторные операции.
			unique := int64(len(info.Proposals))
			if info.Left != nil && *info.Left != 20-unique {
				return invalidGovernance
			}
			if unique > 0 {
				var used *int64
				if err := block.get(ctx, "/votes/proposal_count/"+g.Address, &used); err != nil {
					return err
				}
				if used == nil || *used < unique || *used > 20 {
					return invalidGovernance
				}
				g.ProposalsLeft = 20 - *used
			}
		}
		return nil
	}
	if len(info.Proposals) != 0 || info.Left != nil && *info.Left != 0 {
		return invalidGovernance
	}
	if info.Ballot != "" {
		votes := map[string]string{"yay": g.Yea, "nay": g.Nay, "pass": g.Pass}
		amount, ok := votes[info.Ballot]
		if !ok || exceedsPower(g.Power, amount) {
			return invalidGovernance
		}
		g.Ballot = info.Ballot
	}
	return nil
}
