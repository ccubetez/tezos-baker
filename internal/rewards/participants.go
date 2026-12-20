package rewards

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
)

// Roster — наблюдение TzKT. Время и уровень относятся к началу чтения.
// Данные не заменяют снимок распределения прав для расчёта выплат.
type Roster struct {
	Time, Level int64
	Rows        []Participant
}

type Participant struct {
	Address           string
	Delegated, Staked int64 // мьютезы, без незавершённых выводов из стейкинга
	Joined            int64 // Unix, последняя делегация этому бейкеру, 0 если неизвестна
}

const participantFields = "id,type,address,delegate,balance,stakedBalance,unstakedBalance,delegationTime"
const participantPage = 1000

var ErrRosterLimit = errors.New("participant limit exceeded")

// TzKT OpenAPI /v1/accounts (User и Contract). В отличие от /delegators,
// здесь доступны и общий баланс, и его доля, находящаяся в стейкинге.
type memberAccount struct {
	ID                                      int64
	Type, Address                           string
	Delegate                                struct{ Address string }
	Balance, StakedBalance, UnstakedBalance *int64
	DelegationTime                          *time.Time
}

// Participants вызывается только после согласия на запрос к TzKT.
func Participants(ctx context.Context, network, address string) (Roster, error) {
	return participants(ctx, client, network, address, time.Now())
}

func participants(ctx context.Context, cl *http.Client, network, address string, now time.Time) (Roster, error) {
	n, err := chain.Lookup(network)
	if err != nil {
		return Roster{}, ErrNetwork
	}
	if !account.Valid(address) {
		return Roster{}, ErrInvalid
	}
	base := "https://api.tzkt.io/v1/"
	if n.Name == "shadownet" {
		base = "https://api.shadownet.tzkt.io/v1/"
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	// Не раскрываем адрес до проверки сети и свежести индекса.
	var h indexedHead
	if err := read(ctx, cl, base+"head", &h); err != nil {
		return Roster{}, err
	}
	if h.ChainID != n.ID {
		return Roster{}, ErrNetwork
	}
	if h.Level <= 0 || h.Level > math.MaxInt32 || h.KnownLevel <= 0 || h.KnownLevel > math.MaxInt32 || h.Timestamp.IsZero() {
		return Roster{}, ErrInvalid
	}
	if lag := now.Sub(h.Timestamp); lag > 5*time.Minute || lag < -time.Minute || h.KnownLevel-h.Level > 8 {
		return Roster{}, ErrStale
	}

	// Сверяем размер выборки, включая нулевые счета. Усечённый список
	// нельзя интерпретировать как уход делегаторов.
	var ref struct {
		Type, Address string
		NumDelegators *int
	}
	if err := read(ctx, cl, base+"delegates/"+address, &ref); err != nil {
		return Roster{}, err
	}
	if ref.Type != "delegate" || ref.Address != address || ref.NumDelegators == nil || *ref.NumDelegators < 0 {
		return Roster{}, ErrInvalid
	}

	if *ref.NumDelegators > maxDelegators {
		return Roster{}, ErrRosterLimit
	}
	result := Roster{Time: h.Timestamp.Unix(), Level: h.Level, Rows: make([]Participant, 0, *ref.NumDelegators)}
	seen := make(map[string]bool, *ref.NumDelegators)
	var cursor, total int64
	for {
		// Курсор по уникальному id не сдвигается при изменении баланса.
		url := fmt.Sprintf("%saccounts?delegate=%s&id.gt=%d&sort.asc=id&limit=%d&select.fields=%s", base, address, cursor, participantPage, participantFields)
		var page []memberAccount
		if err := read(ctx, cl, url, &page); err != nil {
			return Roster{}, err
		}
		if page == nil || len(page) > participantPage || len(seen)+len(page) > *ref.NumDelegators {
			return Roster{}, ErrInvalid
		}
		for _, a := range page {
			if a.ID <= cursor || a.ID > math.MaxInt32 || seen[a.Address] || a.Address == address || a.Delegate.Address != address {
				return Roster{}, ErrInvalid
			}
			cursor = a.ID
			seen[a.Address] = true
			row, ok := a.participant(h.Timestamp)
			if !ok || row.Delegated+row.Staked > maxSafe-total {
				return Roster{}, ErrInvalid
			}
			if row.Delegated+row.Staked > 0 {
				total += row.Delegated + row.Staked
				result.Rows = append(result.Rows, row)
			}
		}
		if len(page) < participantPage {
			break
		}
	}
	if ctx.Err() != nil {
		return Roster{}, ErrUnavailable
	}
	if len(seen) != *ref.NumDelegators {
		return Roster{}, ErrInvalid
	}
	return result, nil
}

func (a memberAccount) participant(stamp time.Time) (Participant, bool) {
	if a.Balance == nil || *a.Balance < 0 || *a.Balance > maxSafe {
		return Participant{}, false
	}
	row := Participant{Address: a.Address, Delegated: *a.Balance}
	switch a.Type {
	case "user":
		// balance включает и стейк, и замороженный unstake. Не считаем
		// стейк дважды и не приписываем новому бейкеру чужой unstake.
		if !account.Valid(a.Address) || a.StakedBalance == nil || a.UnstakedBalance == nil ||
			*a.StakedBalance < 0 || *a.StakedBalance > row.Delegated ||
			*a.UnstakedBalance < 0 || *a.UnstakedBalance > row.Delegated-*a.StakedBalance {
			return Participant{}, false
		}
		row.Staked = *a.StakedBalance
		row.Delegated -= row.Staked + *a.UnstakedBalance
	case "contract":
		if !account.ValidContract(a.Address) || a.StakedBalance != nil && *a.StakedBalance != 0 || a.UnstakedBalance != nil && *a.UnstakedBalance != 0 {
			return Participant{}, false
		}
	default:
		return Participant{}, false
	}
	if a.DelegationTime != nil {
		if a.DelegationTime.Unix() <= 0 || a.DelegationTime.After(stamp) {
			return Participant{}, false
		}
		row.Joined = a.DelegationTime.Unix()
	}
	return row, true
}
