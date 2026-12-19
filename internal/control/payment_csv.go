package control

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"baker/internal/desktop"
	"baker/internal/payouts"
)

var (
	exportCancelled = errors.New("Сохранение отчёта отменено")
	exportError     = errors.New("Не удалось сохранить CSV. Проверьте права на запись в выбранную папку")
)

func (c *Controller) ExportPayouts(ctx context.Context, value string) error {
	parts := strings.Split(value, ":")
	if len(parts) != 4 {
		return payoutChanged
	}
	cycle, ok := parseMutez(parts[3])
	kind := parts[2]
	if !ok || (kind != "split" && (cycle != 0 || kind != "due" && kind != "history")) {
		return payoutChanged
	}
	c.mu.Lock()
	p := c.paymentCacheLocked()
	b := p.book
	c.mu.Unlock()
	if b == nil || p.network != parts[0] || p.address != parts[1] {
		return payoutChanged
	}
	path, err := desktop.ChoosePayoutFolder(ctx)
	if err != nil || ctx.Err() != nil {
		return exportError
	}
	if path == "" {
		return exportCancelled
	}
	c.mu.Lock()
	current := c.payments.cache == p && p.book == b && !c.switching
	c.mu.Unlock()
	if !current {
		return payoutChanged
	}
	prefix := "Tezos-Baker-" + p.network + "-" + kind + "-" + parts[3] + "-*.csv"
	f, err := os.CreateTemp(path, prefix)
	if err != nil {
		return exportError
	}
	err = writePayoutCSV(f, b, p.network, p.address, kind, cycle)
	if err == nil {
		err = f.Sync()
	}
	if cl := f.Close(); err == nil {
		err = cl
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return exportError
	}
	return nil
}

// В CSV только проверенные адреса, хеши, целые значения и фиксированные
// статусы. Не вставляем произвольный текст из сети или формулы.
func writePayoutCSV(out io.Writer, b *payouts.Book, network, address, kind string, cycle int64) error {
	w := csv.NewWriter(out)
	w.UseCRLF = true
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	row := func(cells ...string) { _ = w.Write(append([]string{network, address}, cells...)) }
	switch kind {
	case "split":
		found := false
		_ = w.Write([]string{"network", "baker", "cycle", "fee_bps", "recipient", "delegated_mutez", "gross_mutez", "fee_mutez", "net_mutez", "manual"})
		for _, s := range b.Cycles {
			if s.Cycle != cycle {
				continue
			}
			found = true
			for _, r := range s.Rows {
				row(n(cycle), n(s.FeeBPS), r.Address, n(r.Delegated), n(r.Gross), n(r.Fee), n(r.Net), strconv.FormatBool(r.Manual))
			}
		}
		if !found {
			return payoutChanged
		}
	case "due":
		_ = w.Write([]string{"network", "baker", "recipient", "outstanding_mutez", "manual", "reserved_mutez"})
		reserved := map[string]string{}
		if pending := b.Pending(); pending != nil {
			for _, line := range pending.Lines {
				reserved[line.Address] = line.Amount
			}
		}
		for _, d := range b.Due() {
			v := reserved[d.Address]
			if v == "" {
				v = "0"
			}
			row(d.Address, n(d.Amount), strconv.FormatBool(d.Manual), v)
		}
	case "history":
		_ = w.Write([]string{"network", "baker", "through_cycle", "created_utc", "batch_id", "status", "operation_hash", "recipient", "amount_mutez"})
		for _, a := range b.Batches {
			for _, line := range a.Lines {
				row(n(a.Cycle), time.Unix(a.Created, 0).UTC().Format(time.RFC3339), a.ID, a.Status, a.Hash, line.Address, line.Amount)
			}
		}
	default:
		return payoutChanged
	}
	w.Flush()
	return w.Error()
}
