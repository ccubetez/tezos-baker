// Package payouts ведёт журнал расчётов одного адреса в одной сети.
// Контроллер сериализует записи. Читатели получают неизменяемые снимки.
// Сам журнал никогда не запрашивает подпись и не отправляет операции.
package payouts

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"time"

	"baker/internal/account"
	"baker/internal/rewards"
)

const (
	maxSafe     = 1<<53 - 1
	batchSize   = 40
	ReviewDelay = 10 * time.Minute
)

var (
	ErrInvalid  = errors.New("invalid or stale payout request")
	ErrStorage  = errors.New("payout history missing, changed or invalid")
	ErrTooEarly = errors.New("payout review period has not ended")
)

type Book struct {
	Cycles                 []rewards.Split
	Batches                []Batch
	home, network, address string
	revision               [32]byte
	records                []record
	due                    []Debt
}

type Batch struct {
	ID, Status, Hash, Total                string
	Cycle, FeeBPS, Minimum, Created, Level int64
	Lines                                  []rewards.Transfer
}

type Debt struct {
	Address string
	Amount  int64
	Manual  bool
}

// Сначала идут самые старые начисления, при равном возрасте — по адресу.
// Неподтверждённые операции остаются в остатке, но блокируют новый пакет.
func (b *Book) Due() []Debt { return slices.Clone(b.due) }

func (b *Book) Pending() *Batch {
	if len(b.Batches) == 0 {
		return nil
	}
	a := b.Batches[len(b.Batches)-1]
	switch a.Status {
	case "review", "submitted", "unknown":
		a.Lines = slices.Clone(a.Lines)
		return &a
	}
	return nil
}

// ID меняется даже при повторении тех же сумм после явного отклонения.
// Время, статус и высота появляются только при резервировании пакета.
func (b *Book) batchID(a Batch, index int) string {
	data, _ := json.Marshal([]any{"payout-v1", b.network, b.address, index, a.Cycle, a.FeeBPS, a.Minimum, a.Total, a.Lines})
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (b *Book) Next(minimum int64) *Batch {
	if minimum < 0 || minimum > maxSafe || len(b.Cycles) == 0 || b.Pending() != nil {
		return nil
	}
	last := b.Cycles[len(b.Cycles)-1]
	a := Batch{Status: "draft", Cycle: last.Cycle, FeeBPS: last.FeeBPS, Minimum: minimum}
	var total int64
	for _, d := range b.due {
		if d.Manual || d.Amount < minimum {
			continue
		}
		if d.Amount > maxSafe-total {
			break
		}
		total += d.Amount
		a.Lines = append(a.Lines, rewards.Transfer{Address: d.Address, Amount: strconv.FormatInt(d.Amount, 10)})
		if len(a.Lines) == batchSize {
			break
		}
	}
	if total == 0 {
		return nil
	}
	a.Total = strconv.FormatInt(total, 10)
	a.ID = b.batchID(a, len(b.Batches))
	return &a
}

func (b *Book) Append(s rewards.Split) (*Book, error) {
	if len(b.Cycles) > 0 && s.Cycle != b.Cycles[len(b.Cycles)-1].Cycle+1 {
		return nil, ErrInvalid
	}
	if !validSplit(s, b.address, nil) {
		return nil, ErrInvalid
	}
	next := b.clone()
	s.Rows = slices.Clone(s.Rows)
	next.Cycles = append(next.Cycles, s)
	return b.store(next)
}

// Prepare записывает весь список на диск до первого запроса в кошелёк.
func (b *Book) Prepare(id string, minimum, level int64) (*Book, error) {
	a := b.Next(minimum)
	if a == nil || a.ID != id || level <= 0 || level > math.MaxInt32 {
		return nil, ErrInvalid
	}
	a.Status, a.Created, a.Level = "review", time.Now().Unix(), level
	next := b.clone()
	next.Batches = append(next.Batches, *a)
	return b.store(next)
}

// Хеш кошелька означает отправку. В paid переводит только контроллер
// после отдельной проверки применения всех переводов в блокчейне.
func (b *Book) Result(id, status, hash string) (*Book, error) {
	a := b.Pending()
	if a == nil || a.ID != id || a.Hash != "" && a.Hash != hash {
		return nil, ErrInvalid
	}
	switch status {
	case "submitted":
		if (a.Status != "review" && a.Status != "unknown") || !account.ValidOperationHash(hash) {
			return nil, ErrInvalid
		}
	case "unknown":
		if a.Status != "review" || hash != "" && !account.ValidOperationHash(hash) {
			return nil, ErrInvalid
		}
	case "rejected":
		if a.Status != "review" || hash != "" {
			return nil, ErrInvalid
		}
	case "paid", "failed":
		if !account.ValidOperationHash(hash) {
			return nil, ErrInvalid
		}
	default:
		return nil, ErrInvalid
	}
	next := b.clone()
	i := len(next.Batches) - 1
	next.Batches[i].Status, next.Batches[i].Hash = status, hash
	return b.store(next)
}

// Resolve вызывается только по явному подтверждению пользователя.
// По истечении времени пакет сам по себе не разблокируется.
func (b *Book) Resolve(id string) (*Book, error) {
	a := b.Pending()
	if a == nil || a.ID != id || a.Hash != "" || (a.Status != "review" && a.Status != "unknown") {
		return nil, ErrInvalid
	}
	if time.Now().Unix()-a.Created < int64(ReviewDelay/time.Second) {
		return nil, ErrTooEarly
	}
	next := b.clone()
	next.Batches[len(next.Batches)-1].Status = "dismissed"
	return b.store(next)
}

func (b *Book) clone() *Book {
	next := *b
	next.Cycles = slices.Clone(b.Cycles)
	for i := range next.Cycles {
		next.Cycles[i].Rows = slices.Clone(b.Cycles[i].Rows)
	}
	next.Batches = slices.Clone(b.Batches)
	for i := range next.Batches {
		next.Batches[i].Lines = slices.Clone(b.Batches[i].Lines)
	}
	return &next
}

// В расчётах XTZ не переводим в числа с плавающей точкой.
// Собственная часть включает остатки округления.
func validSplit(s rewards.Split, self string, verified map[string]bool) bool {
	if s.Cycle < 0 || s.Cycle > math.MaxInt32 || s.FeeBPS < 0 || s.FeeBPS > 10000 ||
		s.Pool < 0 || s.Pool > maxSafe || s.Own < 0 || s.Own > s.Pool ||
		s.Gross != s.Pool-s.Own || s.Fee < 0 || s.Fee > s.Gross || s.Net != s.Gross-s.Fee {
		return false
	}
	seen := make(map[string]bool, len(s.Rows))
	gross, fee := s.Gross, s.Fee
	var delegated int64
	for _, row := range s.Rows {
		if row.Address == self || seen[row.Address] || row.Delegated <= 0 || row.Delegated > maxSafe-delegated ||
			row.Gross < 0 || row.Gross > gross || row.Fee < 0 || row.Fee > fee || row.Net != row.Gross-row.Fee ||
			row.Fee != row.Gross/10000*s.FeeBPS+(row.Gross%10000)*s.FeeBPS/10000 {
			return false
		}
		if manual, ok := verified[row.Address]; ok {
			if row.Manual != manual {
				return false
			}
		} else {
			if row.Manual && !account.ValidContract(row.Address) || !row.Manual && !account.Valid(row.Address) {
				return false
			}
			if verified != nil {
				verified[row.Address] = row.Manual
			}
		}
		seen[row.Address] = true
		delegated += row.Delegated
		gross -= row.Gross
		fee -= row.Fee
	}
	return gross == 0 && fee == 0
}

type openDebt struct {
	Debt
	first int64
}

// Платёж списывает долг только на момент подготовки. Например, если
// следующий цикл уже рассчитан, его начисления останутся в новом пакете.
func (b *Book) replay() bool {
	open := make(map[string]openDebt)
	hashes := make(map[string]bool)
	i := 0
	var total int64
	for j, s := range b.Cycles {
		if j > 0 && s.Cycle != b.Cycles[j-1].Cycle+1 || s.Net > maxSafe-total {
			return false
		}
		total += s.Net
		for _, row := range s.Rows {
			if row.Net == 0 {
				continue
			}
			d, ok := open[row.Address]
			if !ok {
				d = openDebt{Debt{row.Address, 0, row.Manual}, s.Cycle}
			}
			d.Amount += row.Net
			open[row.Address] = d
		}
		for i < len(b.Batches) && b.Batches[i].Cycle == s.Cycle {
			a := b.Batches[i]
			if a.FeeBPS != s.FeeBPS || a.Minimum < 0 || a.Minimum > maxSafe ||
				a.Level < 1 || a.Level > math.MaxInt32 || a.Created <= 0 ||
				len(a.Lines) == 0 || len(a.Lines) > batchSize || a.ID != b.batchID(a, i) {
				return false
			}
			if a.Hash != "" {
				if hashes[a.Hash] || !account.ValidOperationHash(a.Hash) {
					return false
				}
				hashes[a.Hash] = true
			}
			switch a.Status {
			case "paid", "failed", "submitted":
				if a.Hash == "" {
					return false
				}
			case "rejected", "review", "dismissed":
				if a.Hash != "" {
					return false
				}
			case "unknown":
			default:
				return false
			}
			if (a.Status == "review" || a.Status == "unknown" || a.Status == "submitted") && i != len(b.Batches)-1 {
				return false
			}
			seen := make(map[string]bool)
			var paid int64
			for _, t := range a.Lines {
				d, ok := open[t.Address]
				if !ok || seen[t.Address] || d.Manual || d.Amount < a.Minimum || t.Amount != strconv.FormatInt(d.Amount, 10) {
					return false
				}
				seen[t.Address] = true
				paid += d.Amount
				if a.Status == "paid" {
					delete(open, t.Address)
				}
			}
			if a.Total != strconv.FormatInt(paid, 10) {
				return false
			}
			if a.Status == "paid" {
				total -= paid
			}
			i++
		}
	}
	if i != len(b.Batches) {
		return false
	}
	b.due = make([]Debt, 0, len(open))
	for _, d := range open {
		b.due = append(b.due, d.Debt)
	}
	slices.SortFunc(b.due, func(a, c Debt) int {
		if n := cmp.Compare(open[a.Address].first, open[c.Address].first); n != 0 {
			return n
		}
		return cmp.Compare(a.Address, c.Address)
	})
	return true
}
