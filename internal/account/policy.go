package account

import (
	"bytes"
	"cmp"
	"encoding/json"
	"math"
	"slices"
)

// StakingPolicy — один снимок параметров делегата из Octez 026.
// Limit и MaxLimit в миллионных долях, Edge в миллиардных, суммы в микротезах.
// Неизвестная сумма — "", неизвестное число адресов — -1.
type StakingPolicy struct {
	Limit, Edge, MaxLimit, Delay int64
	Pending                      []PolicyChange
	Own, External, Delegated     string
	Stakers, Delegators          int64
}

type PolicyChange struct {
	Limit, Edge, Cycle int64
}

// Дополнительные поля читаем отдельно. Отсутствие статистики или изменение
// формата параметров не должны останавливать работающего подписанта.
type policyConstants struct {
	GlobalLimit json.RawMessage `json:"global_limit_of_staking_over_baking"`
	PolicyDelay json.RawMessage `json:"delegate_parameters_activation_delay"`
}

type policySnapshot struct {
	ActivePolicy      json.RawMessage `json:"active_staking_parameters"`
	PendingPolicies   json.RawMessage `json:"pending_staking_parameters"`
	ExternalStake     json.RawMessage `json:"external_staked"`
	ExternalDelegated json.RawMessage `json:"external_delegated"`
	Stakers           json.RawMessage `json:"stakers"`
	Delegators        json.RawMessage `json:"delegators"`
}

type policyValues struct {
	Limit *int64 `json:"limit_of_staking_over_baking_millionth"`
	Edge  *int64 `json:"edge_of_baking_over_staking_billionth"`
}

func (v policyValues) valid() bool {
	// Протокол хранит int32 даже для ставки выше глобального лимита.
	return v.Limit != nil && *v.Limit >= 0 && *v.Limit <= math.MaxInt32 &&
		v.Edge != nil && *v.Edge >= 0 && *v.Edge <= 1_000_000_000
}

func decodePolicy(raw json.RawMessage, out any) bool {
	if len(raw) == 0 || len(raw) > 64<<10 {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(out) == nil
}

// Используем ответ уже проверенного блока. Другие RPC не требуются.
// Поле Delay — число полных циклов ожидания. В 026 изменение из цикла
// N вступает в силу в N+Delay+1 (delegate_staking_parameters.ml).
func (d delegate) policy(c policyConstants, address string, cycle int64) *StakingPolicy {
	var limit, delay *uint8
	var active policyValues
	var pending []struct {
		Cycle  *int64       `json:"cycle"`
		Values policyValues `json:"parameters"`
	}
	if !decodePolicy(c.GlobalLimit, &limit) || limit == nil || *limit == 0 ||
		!decodePolicy(c.PolicyDelay, &delay) || delay == nil ||
		!decodePolicy(d.ActivePolicy, &active) || !active.valid() ||
		!decodePolicy(d.PendingPolicies, &pending) || pending == nil || len(pending) > int(*delay)+1 ||
		cycle < 0 || cycle > math.MaxInt32-int64(*delay)-1 {
		return nil
	}
	p := &StakingPolicy{
		Limit: *active.Limit, Edge: *active.Edge, MaxLimit: int64(*limit) * 1_000_000, Delay: int64(*delay),
		Pending: make([]PolicyChange, 0, len(pending)),
	}
	seen := make(map[int64]bool, len(pending))
	for _, item := range pending {
		if item.Cycle == nil || *item.Cycle <= cycle || *item.Cycle > cycle+p.Delay+1 || seen[*item.Cycle] || !item.Values.valid() {
			return nil
		}
		seen[*item.Cycle] = true
		p.Pending = append(p.Pending, PolicyChange{Cycle: *item.Cycle, Limit: *item.Values.Limit, Edge: *item.Values.Edge})
	}
	slices.SortFunc(p.Pending, func(a, b PolicyChange) int { return cmp.Compare(a.Cycle, b.Cycle) })
	if walletAmount(d.Staked, false) {
		p.Own = d.Staked
	}
	p.External = policyAmount(d.ExternalStake)
	p.Delegated = policyAmount(d.ExternalDelegated)
	p.Stakers = externalCount(d.Stakers, address, true)
	p.Delegators = externalCount(d.Delegators, address, false)
	return p
}

func policyAmount(raw json.RawMessage) string {
	var value string
	if len(raw) > 21 || json.Unmarshal(raw, &value) != nil || !walletAmount(value, false) {
		return ""
	}
	return value
}

// Списки Octez включают самого бейкера. Стейкеры входят и в число
// делегаторов. Не передаём списки в интерфейс и не считаем неполную выборку.
func externalCount(raw json.RawMessage, self string, stakers bool) int64 {
	if len(raw) == 0 || len(raw) > 2<<20 || raw[0] != '[' {
		return -1
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil {
		return -1
	}
	seen := make(map[string]bool)
	for dec.More() {
		if len(seen) >= 16384 {
			return -1
		}
		var address string
		if stakers {
			var staker struct {
				Address string `json:"staker"`
				Frozen  string `json:"frozen_deposits"`
			}
			if dec.Decode(&staker) != nil || !walletAmount(staker.Frozen, true) {
				return -1
			}
			address = staker.Address
		} else if dec.Decode(&address) != nil {
			return -1
		}
		// Контракты KT1 могут делегировать, но не могут стейкать.
		contract := !stakers && len(address) == 36 && address[:3] == "KT1" &&
			bytes.HasPrefix(checked58(address, 23), []byte{2, 90, 121})
		if seen[address] || !(contract || Valid(address)) {
			return -1
		}
		seen[address] = true
	}
	delete(seen, self)
	return int64(len(seen))
}
