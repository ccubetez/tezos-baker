package control

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path/filepath"
	"syscall"
	"time"

	"baker/internal/chain"
	"baker/internal/install"
	"baker/internal/octez"
	"baker/internal/platform"
	"baker/internal/power"
)

// В интерфейс передаём только сводку. Загрузки используют исходные планы,
// включая выбранную сеть, ETag и контрольную сумму снимка.
type SetupItem struct {
	Kind, Title, Hash string
	Size              int64
}
type setupStep struct {
	kind string
	plan install.Plan
}
type setupProfile struct {
	network, dir          string
	node, services, fresh bool
}
type setupPlan struct {
	profile        setupProfile
	mode, approval string
	steps          []setupStep
}
type setupInstaller func(context.Context, install.Plan, string, func(int64)) error

func (c *Controller) setupProfileLocked() setupProfile {
	return setupProfile{c.s.Config.Network, nodeDir(c.s.Config),
		c.exe == filepath.Join(c.home, "bin", "octez-node"), c.installedServices(), c.fresh()}
}

func (c *Controller) setupReadyLocked() error {
	cfg, n := c.s.Config, chain.Current()
	if cfg.Wizard != "new" || cfg.WatchOnly || c.stop != nil || c.s.Phase != "idle" || c.s.Task != "" ||
		c.s.Wallet.Busy || c.s.LocalKey.State == "creating" || c.stopAux != nil || c.stopSigning != nil ||
		c.managed.cancel != nil || c.s.DAL != "off" || c.s.Baker != "off" || c.launch != nil {
		return busy
	}
	if cfg.Network != n.Name || c.s.NetworkName != n.Name || c.s.NetworkID != n.ID ||
		(c.s.Node.ChainID != "" && c.s.Node.ChainID != n.ID) {
		return octez.ErrWrongChain
	}
	if !filepath.IsAbs(cfg.Root) || filepath.Clean(cfg.Root) != cfg.Root || filepath.Base(cfg.Root) != n.Name || nodeDir(cfg) == "" {
		return errSnapshotPath
	}
	if power.Critical(c.s.Battery) {
		return errors.New("Подключите питание")
	}
	return nil
}

// Сначала только метаданные. Без явного выбора genesis не переходим на
// синхронизацию с первого блока при сбое проверки снимка.
func (c *Controller) startSetupPlan(mode string) error {
	if err := c.setupReadyLocked(); err != nil {
		return err
	}
	if c.setup != nil || c.s.Offer != nil {
		return busy
	}
	profile := c.setupProfileLocked()
	if mode != "" && (mode != "genesis" || !profile.fresh) {
		return errors.New("Состояние узла изменилось. Проверьте текущий уровень блока.")
	}
	p := &setupPlan{profile: profile, mode: mode, approval: rand.Text()}
	c.setup = p
	ctx, cancel := context.WithTimeout(c.ctx, 80*time.Second)
	c.stop = cancel
	c.s.Phase, c.s.Task, c.s.Problem, c.s.Step = "planning", "planSetup", "", ""
	c.s.Bytes, c.s.Total = 0, 0
	c.spawn(func() {
		defer cancel()
		o, err := c.describeSetup(ctx, p)
		c.mu.Lock()
		defer c.mu.Unlock()
		c.stop = nil
		c.s.Phase, c.s.Task = "idle", ""
		if ctx.Err() == context.Canceled {
			c.setup = nil
			return
		}
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			c.setup = nil
			c.s.Problem = err.Error()
			c.event(c.s.Problem)
			return
		}
		c.s.Machine.Disk = platform.Free(c.s.Config.Root)
		c.s.Offer = o
	})
	return nil
}

func (c *Controller) describeSetup(ctx context.Context, p *setupPlan) (*Offer, error) {
	o := &Offer{Kind: "planSetup", Items: []SetupItem{}, Approval: p.approval, SkipSnapshot: p.mode == "genesis"}
	if info := c.requirements(true); len(info.Missing) != 0 {
		o.Libraries = &info
		return o, nil
	}
	for _, step := range []struct {
		needed bool
		kind   string
		plan   func(context.Context) (install.Plan, error)
	}{
		{!p.profile.node, "planNode", install.PlanNode},
		{!p.profile.services, "planServices", install.PlanServices},
		{p.profile.fresh && !o.SkipSnapshot, "planSnapshot", c.planSnapshot},
	} {
		if !step.needed {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		plan, err := step.plan(ctx)
		if err == nil && (plan.Size < 1 || plan.Size > 128<<30) {
			err = errors.New("Размер загрузки не подтверждён")
		}
		if err != nil {
			if step.kind == "planSnapshot" {
				return nil, fmt.Errorf("Не удалось проверить снимок. %w", err)
			}
			return nil, err
		}
		p.steps = append(p.steps, setupStep{step.kind, plan})
		o.Items = append(o.Items, SetupItem{step.kind, plan.Title, plan.Hash, plan.Size})
		o.Size += plan.Size
	}
	return o, nil
}

func (c *Controller) checkSetupOffer(approval string) error {
	if err := c.setupReadyLocked(); err != nil {
		return err
	}
	p, o := c.setup, c.s.Offer
	if p == nil || o == nil || o.Kind != "planSetup" || approval == "" || approval != p.approval {
		return errors.New("Сначала проверьте объём загрузки")
	}
	if c.setupProfileLocked() != p.profile {
		return errors.New("Состояние узла изменилось. Проверьте текущий уровень блока.")
	}
	return nil
}

func (c *Controller) confirmSetup(approval string) error {
	if err := c.checkSetupOffer(approval); err != nil {
		return err
	}
	if c.s.Offer.Libraries != nil {
		return errors.New("Повторите проверку библиотек перед установкой")
	}
	if !c.s.Config.Consent {
		return errors.New("Сначала выберите режим питания")
	}
	if err := c.setupSpace(c.s.Config.Root, c.setup.steps); err != nil {
		return err
	}
	return c.beginTaskLocked("planSetup")
}

func (c *Controller) setupSpace(root string, steps []setupStep) error {
	var snapshot, binaries int64
	for _, step := range steps {
		if step.kind == "planSnapshot" {
			snapshot += step.plan.Size
		} else {
			binaries += step.plan.Size
		}
	}
	if binaries > 0 {
		if err := checkSpace(platform.Free(c.home), reserve+3*binaries); err != nil {
			return err
		}
		// Учитываем оба объёма на одном диске или если не удалось сравнить диски.
		var homeStat, rootStat syscall.Stat_t
		if syscall.Stat(c.home, &homeStat) != nil || syscall.Stat(root, &rootStat) != nil || homeStat.Dev == rootStat.Dev {
			snapshot += binaries
		}
	}
	return checkSpace(platform.Free(root), reserve+3*snapshot)
}

func (c *Controller) runSetup(ctx context.Context, root string) error {
	c.mu.Lock()
	p := c.setup
	c.mu.Unlock()
	expected := p.profile
	steps := p.steps
	for {
		c.mu.Lock()
		current, battery := c.setupProfileLocked(), c.s.Battery
		c.mu.Unlock()
		if ctx.Err() != nil {
			return nil
		}
		if power.Critical(battery) {
			return errors.New("Подключите питание")
		}
		if current != expected {
			return errors.New("Проверьте установку узла и служб в профиле")
		}
		if err := c.setupSpace(root, steps); err != nil {
			return err
		}
		if len(steps) == 0 {
			return nil
		}
		step := steps[0]
		if err := c.fetch(ctx, step.kind, root, step.plan); err != nil {
			return err
		}
		steps = steps[1:]
		switch step.kind {
		case "planNode":
			expected.node = true
		case "planServices":
			expected.services = true
		case "planSnapshot":
			// importSnapshot уже проверил новый каталог и атомарно выбрал его.
			return nil
		}
	}
}
