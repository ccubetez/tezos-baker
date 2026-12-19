package payouts

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"baker/internal/rewards"
)

const (
	manager  = "tz1burnburnburnburnburnburnburjAYjjX"
	alice    = "tz1bqaaHdXY8sx6SLQUsQMuheL1SiGGvhwmF"
	bob      = "tz1TnEtqDV9mZyts2pfMy6Jw1BTPs4LMjL8M"
	contract = "KT1RJ6PbjHpwc3M5rw5s2Nbmefwbuwbdxton"
	hashA    = "oneDGhZacw99EEFaYDTtWfz5QEhUW3PPVFsHa7GShnLPuDn7gSd"
	hashB    = "opY2xJNGtbjYFoWmpxp1cZmTaP67axK2AqupyM9cSS1URqhyj5A"
)

func profile(t *testing.T) *Book {
	t.Helper()
	return must(Load(filepath.Join(t.TempDir(), "private"), "shadownet", manager))
}

func must(b *Book, err error) *Book {
	if err != nil {
		panic(err)
	}
	return b
}

func (b *Book) reload() *Book { return must(Load(b.home, b.network, b.address)) }

func (b *Book) prepare(min int64) *Book {
	return must(b.Prepare(b.Next(min).ID, min, 117))
}

func cycle(n, rate int64, amounts map[string]int64) rewards.Split {
	s := rewards.Split{Cycle: n, FeeBPS: rate}
	for address, gross := range amounts {
		fee := gross/10000*rate + gross%10000*rate/10000
		s.Rows = append(s.Rows, rewards.Share{Address: address, Delegated: 1000, Gross: gross, Fee: fee, Net: gross - fee, Manual: address == contract})
		s.Pool += gross
		s.Gross += gross
		s.Fee += fee
		s.Net += gross - fee
	}
	return s
}

func TestCarryover(t *testing.T) {
	b := profile(t)
	first := cycle(10, 500, map[string]int64{alice: 100, bob: 40, contract: 500})
	b = must(b.Append(first))
	first.Rows[0].Net = 0
	if b.Next(100) != nil || b.Next(0).Total != "133" || b.Next(95).Total != "95" {
		t.Fatal(b.Due())
	}
	if got := b.reload().Next(95); !reflect.DeepEqual(got, b.Next(95)) {
		t.Fatal("нестабильный пакет")
	}
	id := b.Next(95).ID
	r := must(b.Prepare(id, 95, 125)).reload()
	if r.Next(0) != nil || r.Pending().Status != "review" || r.Pending().Level != 125 || b.Pending() != nil {
		t.Fatal("не сохранили резерв")
	}
	if _, err := b.Prepare(id, 95, 125); !errors.Is(err, ErrStorage) {
		t.Fatal("устаревший снимок перезаписал журнал")
	}
	// При смене ставки не пересчитываем прошлые циклы.
	r = must(r.Append(cycle(11, 1000, map[string]int64{alice: 100, bob: 70}))).reload()
	r = must(r.Result(id, "submitted", hashA)).reload()
	if r.Next(0) != nil || r.Pending().Total != "95" || r.Pending().Hash != hashA {
		t.Fatal(r.Pending())
	}
	if _, err := r.Result(id, "paid", hashB); err == nil {
		t.Fatal("подмена хеша")
	}
	r = must(r.Result(id, "paid", hashA)).reload()
	expected := []Debt{{Address: contract, Amount: 475, Manual: true}, {Address: bob, Amount: 101}, {Address: alice, Amount: 90}}
	if !slices.Equal(r.Due(), expected) {
		t.Fatalf("остаток %v", r.Due())
	}
	if _, err := r.Result(id, "paid", hashA); err == nil {
		t.Fatal("повтор подтверждения")
	}
	r = r.prepare(100)
	id = r.Pending().ID
	if _, err := r.Result(id, "submitted", hashA); err == nil {
		t.Fatal("повтор хеша")
	}
	r = must(r.Result(id, "paid", hashB)).reload()
	if r.Next(100) != nil || r.Next(90).Total != "90" {
		t.Fatal(r.Due())
	}
}

func TestReservation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := must(profile(t).Append(cycle(4, 0, map[string]int64{alice: 2})))
		draft := b.Next(1)
		for _, invalid := range []struct {
			id         string
			min, level int64
		}{{"x", 1, 1}, {draft.ID, 0, 1}, {draft.ID, 1, 0}} {
			if _, err := b.Prepare(invalid.id, invalid.min, invalid.level); err == nil {
				t.Fatal(invalid)
			}
		}
		b = b.prepare(1)
		if _, err := b.Prepare(draft.ID, 1, 100); err == nil {
			t.Fatal("дубликат")
		}
		for _, cmd := range [][3]string{{"other", "paid", hashA}, {draft.ID, "submitted", ""}, {draft.ID, "rejected", hashB}, {draft.ID, "paid", ""}, {draft.ID, "dismissed", ""}, {draft.ID, "failed", "bad"}} {
			if _, err := b.Result(cmd[0], cmd[1], cmd[2]); err == nil {
				t.Fatal(cmd)
			}
		}
		b = must(b.Result(draft.ID, "rejected", ""))
		if draft.ID == b.Next(1).ID {
			t.Fatal("повторное использование id")
		}
		b = b.prepare(1)
		id := b.Pending().ID
		b = must(b.Result(id, "unknown", "")).reload()
		if _, err := b.Result(id, "rejected", ""); err == nil {
			t.Fatal("отмена без проверки")
		}
		time.Sleep(ReviewDelay - time.Second)
		if _, err := b.Resolve(id); !errors.Is(err, ErrTooEarly) {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if b.Next(1) != nil {
			t.Fatal("автоматическая разблокировка")
		}
		b = must(b.Resolve(id)).reload()
		if b.Batches[1].Status != "dismissed" || b.Next(1).ID == id {
			t.Fatal("история утеряна")
		}
		b = b.prepare(1)
		id = b.Pending().ID
		b = must(b.Result(id, "submitted", hashB))
		time.Sleep(ReviewDelay)
		if _, err := b.Resolve(id); err == nil {
			t.Fatal("сброс отправленного пакета")
		}
		b = must(b.Result(id, "failed", hashB)).reload()
		if b.Next(1).Total != "2" || b.Pending() != nil || b.Batches[2].Hash != hashB {
			t.Fatal(b.Due())
		}
	})
}

func TestCorruptOrMissingHistory(t *testing.T) {
	for _, name := range []string{"mode", "truncated", "body", "marker", "directory", "cycle", "tamperedCycle", "missing", "symlink", "extra", "hardlink"} {
		t.Run(name, func(t *testing.T) {
			b := must(profile(t).Append(cycle(1, 0, map[string]int64{alice: 240})))
			p := filepath.Join(b.directory(), journalName)
			raw, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			switch name {
			case "mode":
				err = os.Chmod(p, 0644)
			case "truncated":
				err = os.Truncate(p, 6)
			case "body":

				next := b.clone()
				next.records = slices.Clone(b.records)
				next.records[0].Checksum = digest([]byte("other"))
				changed, _ := next.encode()
				// Контрольная сумма старой версии, остальное — корректные данные.
				copy(changed[len(changed)-66:], raw[len(raw)-66:])
				err = os.WriteFile(p, changed, 0600)
			case "marker":
				err = os.Remove(b.directory() + ".started")
			case "directory":
				err = os.RemoveAll(b.directory())
			case "cycle":
				err = os.Remove(filepath.Join(b.directory(), b.records[0].name()))
			case "tamperedCycle":
				err = os.WriteFile(filepath.Join(b.directory(), b.records[0].name()), []byte("{}"), 0600)
			case "missing":
				err = os.Remove(p)
			case "symlink":
				if err = os.Rename(p, p+".real"); err == nil {
					err = os.Symlink(p+".real", p)
				}
			case "extra":
				err = os.WriteFile(p, append(raw, ' '), 0600)
			case "hardlink":
				err = os.Link(p, p+".copy")
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Load(b.home, b.network, b.address); !errors.Is(err, ErrStorage) {
				t.Fatal("принята подмена", err)
			}
			if _, err := b.Prepare(b.Next(0).ID, 0, 1); !errors.Is(err, ErrStorage) {
				t.Fatal("перезапись", err)
			}
		})
	}
}

func TestGuardrails(t *testing.T) {
	b := profile(t)
	for _, change := range []func(*rewards.Split){
		func(s *rewards.Split) { s.FeeBPS = 10001 },
		func(s *rewards.Split) { s.FeeBPS = 1000 },
		func(s *rewards.Split) { s.Gross++ },
		func(s *rewards.Split) { s.Rows[0].Net-- },
		func(s *rewards.Split) { s.Rows[0].Address = manager },
		func(s *rewards.Split) { s.Rows[0].Address = contract },
		func(s *rewards.Split) { s.Rows[0].Manual = true },
		func(s *rewards.Split) { s.Rows[0].Address = "bad" },
		func(s *rewards.Split) { s.Rows[0].Delegated = -10 },
		func(s *rewards.Split) { s.Rows = append(s.Rows, s.Rows[0]); s.Gross *= 2; s.Pool *= 2; s.Net *= 2 },
	} {
		s := cycle(7, 0, map[string]int64{alice: 500})
		change(&s)
		if _, err := b.Append(s); err == nil {
			t.Fatal("невалидный расчёт принят", s)
		}
	}
	s := cycle(7, 0, map[string]int64{alice: maxSafe})
	b = must(b.Append(s))
	for _, n := range []int64{6, 7, 8, 9} {
		if _, err := b.Append(cycle(n, 0, map[string]int64{alice: 1})); err == nil {
			t.Fatal("повтор, пропуск или переполнение", n)
		}
	}
	if b.Next(-1) != nil || b.Next(maxSafe+1) != nil || b.Next(maxSafe).Total != "9007199254740991" {
		t.Fatal("неверный порог")
	}
	for _, p := range [][2]string{{"shadownet", bob}, {"mainnet", manager}} {
		x := must(Load(b.home, p[0], p[1]))
		if x.Next(0) != nil || len(x.Cycles) != 0 {
			t.Fatal("нет изоляции профилей")
		}
		x = must(x.Append(s))
		if x.Next(0).ID == b.Next(0).ID {
			t.Fatal("общий ID")
		}
	}
	b = must(b.Append(rewards.Split{Cycle: 8, FeeBPS: 100}))
	if len(b.reload().Cycles) != 2 {
		t.Fatal("цикл без начислений пропущен")
	}
}

// Заведомо тестовые публичные адреса без ключевого материала.
func recipient(n byte) string {
	const chars = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	data := make([]byte, 23)
	data[0], data[1], data[2], data[22] = 6, 161, 159, n
	a := sha256.Sum256(data)
	z := sha256.Sum256(a[:])
	i := new(big.Int).SetBytes(append(data, z[:4]...))
	base, digit := big.NewInt(58), new(big.Int)
	text := ""
	for i.Sign() > 0 {
		i.QuoRem(i, base, digit)
		text = string(chars[digit.Int64()]) + text
	}
	return text
}

func TestFairBatches(t *testing.T) {
	amounts := map[string]int64{}
	for i := range 43 {
		amounts[recipient(byte(i))] = 1
	}
	b := must(profile(t).Append(cycle(12, 0, amounts)))
	old := b.Due()
	if len(b.Next(0).Lines) != 40 || b.Next(0).Total != "40" {
		t.Fatal("нет ограничения")
	}
	b = b.prepare(0)
	view := b.Pending()
	view.Lines[0].Amount = "1000"
	view.Hash = hashB
	if b.Pending().Lines[0].Amount != "1" || b.Pending().Hash != "" {
		t.Fatal("снимок изменил пакет")
	}
	b = must(b.Result(view.ID, "paid", hashA))
	b = must(b.Append(cycle(13, 0, amounts))).reload()
	next := b.Next(0)
	if len(next.Lines) != 40 || next.Total != "43" {
		t.Fatal("неверная сумма", next)
	}
	for i, remaining := range old[40:] {
		if next.Lines[i].Address != remaining.Address || next.Lines[i].Amount != "2" {
			t.Fatal("старые остатки не получили приоритет", i)
		}
	}
}

func TestInterruptedCommit(t *testing.T) {
	b := must(profile(t).Append(cycle(1, 0, map[string]int64{alice: 240})))
	dir := b.directory()
	if err := os.Rename(dir+".started", filepath.Join(dir, ".started")); err != nil {
		t.Fatal(err)
	}
	b = b.reload()
	if _, err := os.Stat(dir + ".started"); err != nil {
		t.Fatal(err)
	}
	s := cycle(2, 0, map[string]int64{bob: 100})
	// Снимок уже попал на диск, а индекс ещё не заменён.
	data, _ := json.Marshal(s)
	name := filepath.Join(dir, "cycle-2.json")
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	if r := b.reload(); len(r.Cycles) != 1 || r.Next(0).Total != "240" {
		t.Fatal("неподтверждённое начисление")
	}
	if _, err := b.Append(cycle(2, 0, map[string]int64{bob: 101})); err == nil {
		t.Fatal("конфликт снимков")
	}
	b = must(b.Append(s)).reload()
	if b.Next(0).Total != "340" {
		t.Fatal("ошибка восстановления")
	}
	data[len(data)-1] = '!'
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(name, time.Unix(1, 0), time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Prepare(b.Next(0).ID, 0, 9); !errors.Is(err, ErrStorage) {
		t.Fatal("пропущено повреждение файла")
	}
	if _, err := Load(b.home, b.network, b.address); !errors.Is(err, ErrStorage) {
		t.Fatal("нарушена целостность при чтении")
	}
}
