package rewards

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"net/http"
	"slices"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
)

// Суммы в микротезах. Pool = Own + Gross, Gross = Fee + Net.
// Own включает остатки от округления. Net включает и ручные выплаты.
type Split struct {
	Cycle, FeeBPS, Pool, Own, Gross, Fee, Net int64
	Rows                                      []Share
}

type Share struct {
	Address                    string
	Delegated, Gross, Fee, Net int64
	Manual                     bool // KT1 может выполнять код. Не включаем в пакет Temple.
}

var ErrNotFinal = errors.New("payout cycle is not final")

const (
	payoutPage    = 1000
	maxDelegators = 30000
	payoutFields  = "cycle,delegatorsCount,ownDelegatedBalance,externalDelegatedBalance,blockRewardsDelegated,attestationRewardsDelegated,dalAttestationRewardsDelegated,nonceRevelationRewardsDelegated,vdfRevelationRewardsDelegated"
)

// Одинаковая сводка есть у /rewards/bakers и каждой страницы /rewards/split.
// Указатели позволяют отличить отсутствующую сумму от нулевой.
type payoutHead struct {
	Cycle, DelegatorsCount, OwnDelegatedBalance, ExternalDelegatedBalance              *int64
	BlockRewardsDelegated, AttestationRewardsDelegated, DalAttestationRewardsDelegated *int64
	NonceRevelationRewardsDelegated, VdfRevelationRewardsDelegated                     *int64
}

type payoutRow struct {
	Address          string
	DelegatedBalance *int64
}

type payoutSummary struct {
	own, external, count int64
	rewards              [5]int64
	pool                 int64
}

func (h payoutHead) summary(index int64) (payoutSummary, error) {
	var s payoutSummary
	if h.Cycle == nil || *h.Cycle != index || h.DelegatorsCount == nil || *h.DelegatorsCount < 0 || *h.DelegatorsCount > maxDelegators ||
		h.OwnDelegatedBalance == nil || *h.OwnDelegatedBalance < 0 || *h.OwnDelegatedBalance > maxSafe ||
		h.ExternalDelegatedBalance == nil || *h.ExternalDelegatedBalance < 0 || *h.ExternalDelegatedBalance > maxSafe-*h.OwnDelegatedBalance {
		return s, ErrInvalid
	}
	s.own, s.external, s.count = *h.OwnDelegatedBalance, *h.ExternalDelegatedBalance, *h.DelegatorsCount
	for i, p := range [...]*int64{h.BlockRewardsDelegated, h.AttestationRewardsDelegated, h.DalAttestationRewardsDelegated, h.NonceRevelationRewardsDelegated, h.VdfRevelationRewardsDelegated} {
		if p == nil || *p < 0 || *p > maxSafe-s.pool {
			return payoutSummary{}, ErrInvalid
		}
		s.rewards[i] = *p
		s.pool += *p
	}
	if s.pool > 0 && s.own+s.external == 0 {
		return payoutSummary{}, ErrInvalid
	}
	return s, nil
}

// Calculate работает после отдельного согласия на запрос в TzKT.
// Ставку фиксирует вызывающий код для конкретного цикла.
func Calculate(ctx context.Context, network, address string, cycle, feeBPS int64) (Split, error) {
	return calculate(ctx, client, network, address, cycle, feeBPS, time.Now())
}

func calculate(ctx context.Context, cl *http.Client, network, address string, index, feeBPS int64, now time.Time) (Split, error) {
	n, err := chain.Lookup(network)
	if err != nil {
		return Split{}, ErrNetwork
	}
	if !account.Valid(address) || index < 0 || index > math.MaxInt32 || feeBPS < 0 || feeBPS > 10000 {
		return Split{}, ErrInvalid
	}
	base := "https://api.tzkt.io/v1/"
	if n.Name == "shadownet" {
		base = "https://api.shadownet.tzkt.io/v1/"
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	// До отправки адреса проверяем сеть, свежесть и два блока поверх цикла.
	var h indexedHead
	if err := read(ctx, cl, base+"head", &h); err != nil {
		return Split{}, err
	}
	if h.ChainID != n.ID {
		return Split{}, ErrNetwork
	}
	if h.Cycle == nil || *h.Cycle < 0 || *h.Cycle > math.MaxInt32 || h.Level < 1 || h.KnownLevel < 1 || h.Timestamp.IsZero() {
		return Split{}, ErrInvalid
	}
	if lag := now.Sub(h.Timestamp); lag > 5*time.Minute || lag < -time.Minute || h.KnownLevel-h.Level > 8 {
		return Split{}, ErrStale
	}
	if index >= *h.Cycle {
		return Split{}, ErrNotFinal
	}
	var c cycle
	if err := read(ctx, cl, fmt.Sprintf("%scycles/%d", base, index), &c); err != nil {
		return Split{}, err
	}
	if c.Index == nil || *c.Index != index || c.LastLevel < 1 || c.EndTime.IsZero() || !c.EndTime.Before(h.Timestamp) {
		return Split{}, ErrInvalid
	}
	if h.Level-c.LastLevel < 2 {
		return Split{}, ErrNotFinal
	}

	var refs []payoutHead
	url := fmt.Sprintf("%srewards/bakers/%s?cycle=%d&limit=2&select.fields=%s", base, address, index, payoutFields)
	if err := read(ctx, cl, url, &refs); err != nil {
		return Split{}, err
	}
	if refs == nil || len(refs) > 1 {
		return Split{}, ErrInvalid
	}
	splitURL := fmt.Sprintf("%srewards/split/%s/%d", base, address, index)
	if len(refs) == 0 {
		if err := noRights(ctx, cl, base, address, splitURL); err != nil {
			return Split{}, err
		}
		return Split{Cycle: index, FeeBPS: feeBPS, Rows: []Share{}}, nil
	}
	summary, err := refs[0].summary(index)
	if err != nil {
		return Split{}, err
	}
	result := Split{Cycle: index, FeeBPS: feeBPS, Pool: summary.pool, Rows: []Share{}}
	seen := make(map[string]bool)
	var delegated int64
	for offset := 0; ; offset += payoutPage {
		var page struct {
			payoutHead
			Delegators []payoutRow
		}
		url := fmt.Sprintf("%s?limit=%d&offset=%d", splitURL, payoutPage, offset)
		if err := read(ctx, cl, url, &page); err != nil {
			return Split{}, err
		}
		totals, err := page.summary(index)
		if err != nil || totals != summary || page.Delegators == nil || len(page.Delegators) > payoutPage || offset+len(page.Delegators) > maxDelegators {
			return Split{}, ErrInvalid
		}
		for _, r := range page.Delegators {
			manual := account.ValidContract(r.Address)
			if (!manual && !account.Valid(r.Address)) || r.Address == address || seen[r.Address] || r.DelegatedBalance == nil || *r.DelegatedBalance < 0 || *r.DelegatedBalance > summary.external-delegated {
				return Split{}, ErrInvalid
			}
			seen[r.Address] = true
			amount := *r.DelegatedBalance
			if amount == 0 {
				continue
			}
			delegated += amount
			gross := floorShare(summary.pool, amount, summary.own+summary.external)
			fee := floorShare(gross, feeBPS, 10000)
			result.Rows = append(result.Rows, Share{Address: r.Address, Delegated: amount, Gross: gross, Fee: fee, Net: gross - fee, Manual: manual})
			result.Gross += gross
			result.Fee += fee
		}
		if len(page.Delegators) < payoutPage {
			break
		}
	}
	// По схеме TzKT в delegators входят также бывшие делегаторы с ещё
	// заблокированным unstake. Их нет в счётчике, но их средства входят в сумму.
	if delegated != summary.external || int64(len(seen)) < summary.count || result.Gross > result.Pool {
		return Split{}, ErrInvalid
	}
	if ctx.Err() != nil {
		return Split{}, ErrUnavailable
	}
	result.Own = result.Pool - result.Gross
	result.Net = result.Gross - result.Fee
	slices.SortFunc(result.Rows, func(a, b Share) int { return cmp.Compare(a.Address, b.Address) })
	return result, nil
}

// Сначала округляем долю участника вниз, затем так же комиссию.
// 0 <= part <= total, total > 0. Промежуточное произведение занимает до 106 бит.
func floorShare(amount, part, total int64) int64 {
	hi, lo := bits.Mul64(uint64(amount), uint64(part))
	q, _ := bits.Div64(hi, lo, uint64(total))
	return int64(q)
}

// Пустой ответ /rewards/bakers сам по себе не означает нулевой доход.
// У зарегистрированного бейкера без записи за цикл TzKT возвращает
// одновременно пустой список и HTTP 204 на запрос разбивки.
func noRights(ctx context.Context, cl *http.Client, base, address, splitURL string) error {
	var delegate struct{ Type, Address string }
	if err := read(ctx, cl, base+"delegates/"+address, &delegate); err != nil {
		return err
	}
	if delegate.Type != "delegate" || delegate.Address != address {
		return ErrInvalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, splitURL+"?limit=1&offset=0", nil)
	if err != nil {
		return ErrInvalid
	}
	req.Header.Set("Accept", "application/json")
	r, err := cl.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer r.Body.Close()
	if r.StatusCode == http.StatusOK {
		return ErrInvalid
	}
	if r.StatusCode != http.StatusNoContent || ctx.Err() != nil {
		return ErrUnavailable
	}
	return nil
}
