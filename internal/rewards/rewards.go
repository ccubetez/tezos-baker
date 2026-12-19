// Package rewards читает награды завершённых циклов. Это справочные
// данные TzKT, они не участвуют в проверке ключа и запуске подписанта.
package rewards

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
)

// Sample относится ко времени последнего блока цикла, а не ко времени
// каждого начисления. Все суммы в мьютезах, до выплат делегаторам.
type Sample struct {
	Time      int64 // Unix, секунды
	Amount    int64 // Own + Edge + Delegated
	Cycle     int64
	Own       int64 // Награды за собственный стейк.
	Edge      int64 // Доля бейкера от наград внешних стейкеров.
	Delegated int64 // Включает вклад свободного баланса самого бейкера.

	// Те же начисления по источнику. Их сумма также равна Amount.
	Blocks, Attestations, DAL, Revelations int64

	// nil означает отсутствие данных. Пропущенные награды относятся
	// ко всему пулу, включая внешних стейкеров, и не входят в Amount.
	OwnStake           *int64 // Снимок собственного стейка для прав цикла.
	Missed             *int64 // Блоки, аттестации и DAL, без комиссий.
	Attested           *int64 // Успешно подтверждённые слоты.
	MissedAttestations *int64 // Пропущенные слоты.
}

var (
	ErrUnavailable = errors.New("reward service unavailable")
	ErrNetwork     = errors.New("unexpected reward network")
	ErrStale       = errors.New("stale reward data")
	ErrInvalid     = errors.New("invalid reward data")
)

const (
	history = 60 * 24 * time.Hour
	limit   = 128
	maxSafe = 1<<53 - 1 // Точная сумма в JavaScript.
)

var client = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		Proxy:                  http.ProxyFromEnvironment,
		MaxIdleConnsPerHost:    2,
		MaxResponseHeaderBytes: 32 << 10,
		IdleConnTimeout:        45 * time.Second,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// TzKT OpenAPI https://api.tzkt.io/v1/swagger.json, схема BakerRewards.
// Выплаты на ликвидный баланс, собственный стейк и доля бейкера от
// внешнего стейка. Исключены доли стейкеров (StakedShared), комиссии за операции,
// доносы, штрафы, прогнозы и устаревшие дубли endorsementRewards.
var fields = func() []string {
	var result []string
	for _, kind := range []string{"block", "attestation", "dalAttestation", "nonceRevelation", "vdfRevelation"} {
		for _, share := range []string{"Delegated", "StakedOwn", "StakedEdge"} {
			result = append(result, kind+"Rewards"+share)
		}
	}
	return result
}()

const analyticsFields = "ownStakedBalance,attestations,missedAttestations,missedBlockRewards,missedAttestationRewards,missedDalAttestationRewards"

type indexedHead struct {
	ChainID           string
	Timestamp         time.Time
	Level, KnownLevel int64
	Cycle             *int64
}

type cycle struct {
	Index     *int64
	LastLevel int64
	EndTime   time.Time
}

// Fetch вызывается только после явного согласия на передачу публичного
// адреса выбранной сети. Сам пакет не запускает фоновых запросов.
func Fetch(ctx context.Context, network, address string) ([]Sample, error) {
	return fetch(ctx, client, network, address, time.Now())
}

func fetch(ctx context.Context, cl *http.Client, network, address string, now time.Time) ([]Sample, error) {
	n, err := chain.Lookup(network)
	if err != nil {
		return nil, ErrNetwork
	}
	if !account.Valid(address) {
		return nil, ErrInvalid
	}
	base := "https://api.tzkt.io/v1/"
	if network == "shadownet" {
		base = "https://api.shadownet.tzkt.io/v1/"
	}
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()

	var h indexedHead
	if err := read(ctx, cl, base+"head", &h); err != nil {
		return nil, err
	}
	if h.ChainID != n.ID {
		return nil, ErrNetwork
	}
	if h.Cycle == nil || *h.Cycle < 0 || *h.Cycle > maxSafe || h.Level < 1 || h.Timestamp.IsZero() {
		return nil, ErrInvalid
	}
	// synced может быть false, пока индексатор обрабатывает один новый блок.
	if lag := now.Sub(h.Timestamp); lag > 5*time.Minute || lag < -time.Minute || h.KnownLevel-h.Level > 8 {
		return nil, ErrStale
	}
	if *h.Cycle == 0 {
		return []Sample{}, nil
	}

	var cycles []cycle
	path := fmt.Sprintf("cycles?sort.desc=index&limit=%d&select.fields=index,lastLevel,endTime", limit)
	if err := read(ctx, cl, base+path, &cycles); err != nil {
		return nil, err
	}
	closed, first, last, err := completed(cycles, h, now.Add(-history))
	if err != nil {
		return nil, err
	}
	if len(closed) == 0 {
		return []Sample{}, nil
	}

	// Публичный адрес передаём только после сверки сети и границ циклов.
	path = fmt.Sprintf("rewards/bakers/%s?sort.desc=cycle&cycle.ge=%d&cycle.le=%d&limit=%d&select.fields=cycle,%s,%s", address, first, last, limit, strings.Join(fields, ","), analyticsFields)
	var rows []map[string]*int64
	if err := read(ctx, cl, base+path, &rows); err != nil {
		return nil, err
	}
	return samples(rows, closed)
}

// TzKT также публикует ещё не завершённые и будущие циклы с расчётным
// временем окончания. Требуем непрерывную историю по обеим границам.
func completed(cycles []cycle, h indexedHead, cutoff time.Time) (map[int64]int64, int64, int64, error) {
	closed := make(map[int64]int64)
	first, last := int64(-1), int64(-1)
	expected, prevTime, prevLevel := *h.Cycle-1, h.Timestamp, h.Level
	for _, row := range cycles {
		if row.Index == nil || *row.Index < 0 {
			return nil, 0, 0, ErrInvalid
		}
		index := *row.Index
		if index >= *h.Cycle {
			continue
		}
		if index != expected || row.LastLevel <= 0 || row.LastLevel >= prevLevel || row.EndTime.IsZero() || !row.EndTime.Before(prevTime) {
			return nil, 0, 0, ErrInvalid
		}
		if row.EndTime.Before(cutoff) {
			return closed, first, last, nil
		}
		// Два блока поверх последнего блока цикла.
		if h.Level-row.LastLevel >= 2 {
			if last < 0 {
				last = index
			}
			first = index
			closed[index] = row.EndTime.Unix()
		}
		expected, prevTime, prevLevel = index-1, row.EndTime, row.LastLevel
	}
	if expected >= 0 {
		return nil, 0, 0, ErrStale
	}
	return closed, first, last, nil
}

func samples(rows []map[string]*int64, closed map[int64]int64) ([]Sample, error) {
	if rows == nil || len(rows) > len(closed) {
		return nil, ErrInvalid
	}
	out := make([]Sample, 0, len(rows))
	var total, missed, slots int64
	seen := make(map[int64]bool)
	for _, row := range rows {
		idx := row["cycle"]
		if idx == nil || seen[*idx] {
			return nil, ErrInvalid
		}
		stamp, ok := closed[*idx]
		if !ok {
			return nil, ErrInvalid
		}
		seen[*idx] = true
		sample := Sample{Time: stamp, Cycle: *idx}
		if err := sample.load(row); err != nil {
			return nil, err
		}
		total += sample.Amount
		if sample.Missed != nil {
			missed += *sample.Missed
		}
		if sample.Attested != nil {
			slots += *sample.Attested
		}
		if sample.MissedAttestations != nil {
			slots += *sample.MissedAttestations
		}
		if total > maxSafe || missed > maxSafe || slots > maxSafe {
			return nil, ErrInvalid
		}
		out = append(out, sample)
	}
	slices.SortFunc(out, func(a, b Sample) int { return cmp.Compare(a.Time, b.Time) })
	return out, nil
}

// load разбирает одну строку TzKT. Обе разбивки используют одни и те же
// начисления, поэтому в Amount каждое из них входит только один раз.
func (sample *Sample) load(row map[string]*int64) error {
	for _, field := range fields {
		p := row[field]
		if p == nil || *p < 0 || *p > maxSafe-sample.Amount {
			return ErrInvalid
		}
		// Берём начисления соответствующего цикла. Текущая ставка
		// комиссии могла измениться между циклами.
		source, share, _ := strings.Cut(field, "Rewards")
		switch share {
		case "StakedOwn":
			sample.Own += *p
		case "StakedEdge":
			sample.Edge += *p
		case "Delegated":
			sample.Delegated += *p
		default:
			return ErrInvalid
		}
		switch source {
		case "block":
			sample.Blocks += *p
		case "attestation":
			sample.Attestations += *p
		case "dalAttestation":
			sample.DAL += *p
		case "nonceRevelation", "vdfRevelation":
			sample.Revelations += *p
		default:
			return ErrInvalid
		}
		sample.Amount += *p
	}

	for key := range strings.SplitSeq(analyticsFields, ",") {
		if p := row[key]; p != nil && (*p < 0 || *p > maxSafe) {
			return ErrInvalid
		}
	}
	sample.OwnStake = row["ownStakedBalance"]
	sample.Attested, sample.MissedAttestations = row["attestations"], row["missedAttestations"]
	// В TzKT пропуски не разбиты на доли. Неполную сумму не показываем.
	blocks, attestations, dal := row["missedBlockRewards"], row["missedAttestationRewards"], row["missedDalAttestationRewards"]
	if blocks != nil && attestations != nil && dal != nil {
		sample.Missed = new(*blocks + *attestations + *dal)
	}
	return nil
}

func read(ctx context.Context, cl *http.Client, url string, out any) error {
	if ctx.Err() != nil {
		return ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ErrInvalid
	}
	req.Header.Set("Accept", "application/json")
	r, err := cl.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return ErrUnavailable
	}
	const maxBody = 1 << 20
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		return ErrUnavailable
	}
	if len(body) > maxBody || json.Unmarshal(body, out) != nil {
		return ErrInvalid
	}
	return nil
}
