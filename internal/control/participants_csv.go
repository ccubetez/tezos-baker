package control

import (
	"context"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"baker/internal/desktop"
)

func (c *Controller) ExportParticipants(ctx context.Context, value string) error {
	return c.exportParticipants(ctx, value, desktop.ChooseParticipantsFolder)
}

func (c *Controller) exportParticipants(ctx context.Context, value string, choose func(context.Context) (string, error)) error {
	parts := strings.Split(value, ":")
	if len(parts) != 4 {
		return notReady
	}
	days, ok := parseMutez(parts[3])
	if !ok || days != 7 && days != 30 && days != 60 {
		return notReady
	}
	view := c.Directory()
	if view == nil || view.Network != parts[0] || view.Baker != parts[1] || view.Revision != parts[2] || len(view.Rows) == 0 {
		return notReady
	}
	current := func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		status := c.participantStatusLocked(time.Now())
		return ctx.Err() == nil && status.Revision == view.Revision && status.Status == "ready" && !status.Busy
	}
	if !current() {
		return notReady
	}
	dir, err := choose(ctx)
	if err != nil || ctx.Err() != nil {
		return exportError
	}
	if dir == "" {
		return exportCancelled
	}
	if !filepath.IsAbs(dir) || !current() {
		return exportError
	}
	f, err := os.CreateTemp(dir, "Tezos-Baker-"+view.Network+"-delegators-"+parts[3]+"d-*.csv")
	if err != nil {
		return exportError
	}
	err = writeParticipantsCSV(f, view, days)
	if err == nil {
		err = f.Sync()
	}
	if cl := f.Close(); err == nil {
		err = cl
	}
	if err != nil || !current() {
		_ = os.Remove(f.Name())
		return exportError
	}
	return nil
}

// Экспортируются все адреса, в том числе ушедшие. Пустое значение означает,
// что нет сопоставимого снимка или локального журнала начислений.
func writeParticipantsCSV(out io.Writer, d *Directory, days int64) error {
	w := csv.NewWriter(out)
	w.UseCRLF = true
	if err := w.Write([]string{"network", "baker", "snapshot_utc", "level", "address", "role", "status", "delegated_mutez", "staked_mutez", "total_mutez", "change_days", "change_mutez", "delegated_since_utc", "outstanding_mutez"}); err != nil {
		return err
	}
	n := func(x int64) string { return strconv.FormatInt(x, 10) }
	stamp := func(v int64) string {
		if v == 0 {
			return ""
		}
		return time.Unix(v, 0).UTC().Format(time.RFC3339)
	}
	before := -1
	for i, s := range d.Samples {
		if s.Time/utcDay == d.end()/utcDay-days {
			before = i
		}
	}
	dues := map[string]int64{}
	if d.Payouts != nil {
		for _, row := range d.Payouts.Due {
			dues[row.Address] = row.Amount
		}
	}
	for _, r := range d.Rows {
		total := r.Delegated + r.Staked
		status := "active"
		if total == 0 {
			status = "left"
		} else if r.Joined > 0 && r.Joined > d.end()-30*utcDay {
			status = "new"
		}
		change, due := "", ""
		if before >= 0 {
			change = n(total - r.Balances[before])
		}
		if d.Payouts != nil {
			due = n(dues[r.Address])
		}
		if err := w.Write([]string{d.Network, d.Baker, stamp(d.end()), n(d.Level), r.Address, r.Role, status, n(r.Delegated), n(r.Staked), n(total), n(days), change, stamp(r.Joined), due}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
