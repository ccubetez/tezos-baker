package control

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"baker/internal/chain"
	"baker/internal/desktop"
)

// Отчёт составляем из кодов локальной диагностики, не сериализуем State.
// Не включаем команды восстановления, одноразовые разрешения и журналы.
type diagnosticReport struct {
	Schema       int           `json:"schema"`
	Application  string        `json:"application"`
	Octez        string        `json:"octez,omitempty"`
	OS           string        `json:"os"`
	Architecture string        `json:"architecture"`
	Network      string        `json:"network"`
	Checked      time.Time     `json:"checked"`
	Checks       []reportCheck `json:"checks"`
}

type reportCheck struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Value    int64  `json:"value"`
}

var diagnosticExportError = errors.New("Не удалось сохранить диагностический отчёт")

func (c *Controller) ExportDiagnostics(ctx context.Context, network string) error {
	return c.exportDiagnostics(ctx, network, desktop.ChooseDiagnosticFolder)
}

func (c *Controller) exportDiagnostics(ctx context.Context, network string, choose func(context.Context) (string, error)) error {
	c.mu.Lock()
	if c.switching || c.ctx.Err() != nil || network != chain.Current().Name || network != c.s.Config.Network || network != c.s.NetworkName ||
		c.s.NetworkID != chain.Current().ID || c.health.busy || c.health.checked.IsZero() || ctx.Err() != nil {
		c.mu.Unlock()
		return notReady
	}
	v := c.diagnosticViewLocked(time.Now())
	if v.Nonce == "" {
		c.mu.Unlock()
		return notReady
	}
	generation := c.health.generation
	report := diagnosticReport{Schema: 1, OS: runtime.GOOS, Architecture: runtime.GOARCH, Network: network, Checked: time.Unix(v.Checked, 0).UTC()}
	if appVersionPattern.MatchString(c.updates.view.Current) {
		report.Application = c.updates.view.Current
	}
	if octezStatus(c.s.Version, "26.0") != "invalid" && len(c.s.Version) <= 20 {
		report.Octez = c.s.Version
	}
	for _, check := range v.Items {
		report.Checks = append(report.Checks, reportCheck{check.ID, check.Severity, check.Code, check.Value})
	}
	c.mu.Unlock()

	dir, err := choose(ctx)
	if err != nil || ctx.Err() != nil {
		return diagnosticExportError
	}
	if dir == "" {
		return exportCancelled
	}
	if !filepath.IsAbs(dir) {
		return diagnosticExportError
	}
	c.mu.Lock()
	valid := !c.switching && c.ctx.Err() == nil && network == c.s.Config.Network && generation == c.health.generation
	c.mu.Unlock()
	if !valid {
		return notReady
	}
	f, err := os.CreateTemp(dir, "Tezos-Baker-"+network+"-diagnostics-*.json")
	if err != nil {
		return diagnosticExportError
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(report)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return diagnosticExportError
	}
	return nil
}
