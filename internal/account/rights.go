package account

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"baker/internal/octez"
)

type delegateRef struct {
	Delegate string `json:"delegate"`
}

func hasAddress(a []delegateRef, s string) bool {
	for _, v := range a {
		if v.Delegate == s {
			return true
		}
	}
	return false
}

type attestationRight struct {
	Level     int64         `json:"level"`
	Delegates []delegateRef `json:"delegates"`
	Time      string        `json:"estimated_time"`
}

// Duty описывает право, а не факт исполнения. Level=0 означает отсутствие
// данных в окне, Time=0 — узел не предоставил прогноз времени в Unix-секундах.
type Duty struct {
	Level, Round, Time int64
}

// Не запрашиваем весь цикл при каждом обновлении панели.
func (r *Report) loadUpcoming(ctx context.Context, block localRPC) {
	address, head := r.Address, r.Level
	q := url.Values{"delegate": {address}}
	for n := int64(1); n <= horizon; n++ {
		q.Add("level", strconv.FormatInt(head+n, 10))
	}
	var att []attestationRight
	var bake []struct {
		Level    int64  `json:"level"`
		Round    *int64 `json:"round"`
		Delegate string `json:"delegate"`
		Time     string `json:"estimated_time"`
	}
	aerr := block.get(ctx, "/helpers/attestation_rights?"+q.Encode(), &att)
	berr := block.get(ctx, "/helpers/baking_rights?max_round=2&"+q.Encode(), &bake)
	complete := aerr == nil && berr == nil && att != nil && bake != nil
	consider := func(d *Duty, n, round int64, kind, label, ts string) {
		if d.Level != 0 && (d.Level < n || d.Level == n && d.Round <= round) {
			return
		}
		*d = Duty{Level: n, Round: round}
		if t, err := time.Parse(time.RFC3339, ts); err == nil && t.After(r.HeadTime) {
			d.Time = t.Unix()
		}
		if r.NextLevel > 0 && n > r.NextLevel {
			return
		}
		// Prefer a definite duty to a reserve round at the same level.
		if n == r.NextLevel && (r.NextKind != "reserve" || round >= r.NextRound) {
			return
		}
		r.NextKind, r.NextLevel, r.NextRound, r.NextTime = kind, n, round, d.Time
		r.Next = fmt.Sprintf("%s · блок %d", label, n)
		if d.Time > 0 {
			r.Next += " · около " + time.Unix(d.Time, 0).Local().Format("15:04:05 MST")
		}
	}
	for _, b := range bake {
		if berr != nil || b.Delegate == "" || b.Round == nil || *b.Round < 0 || *b.Round > 2 || b.Level <= head || b.Level > head+horizon {
			complete = false
			continue
		}
		if b.Delegate != address {
			continue
		}
		if *b.Round == 0 {
			consider(&r.Baking, b.Level, 0, "baking", "Создание блока", b.Time)
		} else {
			consider(&r.Reserve, b.Level, *b.Round, "reserve", fmt.Sprintf("Резерв, раунд %d", *b.Round), b.Time)
		}
	}
	for _, a := range att {
		if aerr != nil || len(a.Delegates) == 0 || a.Level <= head || a.Level > head+horizon {
			complete = false
			continue
		}
		if hasAddress(a.Delegates, address) {
			consider(&r.Attestation, a.Level, 0, "attestation", "Аттестация", a.Time)
		}
	}
	if r.Next == "" && complete {
		r.NextKind = "none"
		r.Next = fmt.Sprintf("В ближайших %d блоках заданий не найдено (бейкинг до раунда 2).", horizon)
	}
}

type operation struct {
	ChainID  string `json:"chain_id"`
	Contents []struct {
		Kind      string `json:"kind"`
		Level     int64  `json:"level"`
		Consensus struct {
			Level int64 `json:"level"`
		} `json:"consensus_content"`
		Metadata struct {
			Delegate  string        `json:"delegate"`
			Committee []delegateRef `json:"committee"`
		} `json:"metadata"`
	} `json:"contents"`
}

// Проверяем только финализированные включения, включая агрегированные
// подписи. Отсутствие записи в окне не означает пропуска задания.
func evidence(ctx context.Context, block localRPC, address string, head int64) (string, int64) {
	for delta := int64(2); delta <= 4 && head-delta > 1; delta++ {
		var ops []operation
		err := block.get(ctx, fmt.Sprintf("~%d/operations/0", delta), &ops)
		if err != nil {
			break
		}
		included := head - delta
		for _, op := range ops {
			if op.ChainID != octez.ChainID {
				continue
			}
			for _, c := range op.Contents {
				match := false
				switch c.Kind {
				case "attestation", "attestation_with_dal":
					match = c.Level == included-1 && c.Metadata.Delegate == address
				case "attestations_aggregate":
					match = c.Consensus.Level == included-1 && hasAddress(c.Metadata.Committee, address)
				}
				if match {
					return fmt.Sprintf("Аттестация уровня %d включена в блок %d", included-1, included), included - 1
				}
			}
		}
	}
	return "", 0
}
