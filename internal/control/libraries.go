package control

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"

	"baker/internal/install"
	"baker/internal/power"
)

// Предложение действует для одного списка и одной попытки.
func (c *Controller) offerLibraries(kind string) bool {
	if kind != "planNode" && kind != "planServices" {
		return false
	}
	info := c.requirements(kind == "planServices")
	if len(info.Missing) == 0 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.plan = install.Plan{}
	c.s.Phase = "idle"
	c.s.Offer = &Offer{Kind: kind, Libraries: &info, Approval: rand.Text()}
	return true
}

// В интерфейс передаётся список для просмотра. Имена для запуска берём из памяти.
func (c *Controller) startLibraries(approval string) error {
	if c.stop != nil || c.s.Phase != "idle" {
		return busy
	}
	o := c.s.Offer
	if o == nil || o.Libraries == nil || !o.Libraries.Brew || len(o.Libraries.Missing) == 0 || approval == "" || approval != o.Approval || (o.Kind != "planNode" && o.Kind != "planServices" && o.Kind != "planSetup") {
		return errors.New("Повторите проверку библиотек перед установкой")
	}
	var mode string
	if o.Kind == "planSetup" {
		if err := c.checkSetupOffer(approval); err != nil {
			return err
		}
		mode = c.setup.mode
	}
	if power.Critical(c.s.Battery) {
		return errors.New("Подключите питание")
	}
	ctx, stop := context.WithTimeout(c.ctx, 20*time.Minute)
	c.stop = stop
	c.s.Offer = nil
	c.s.Problem = ""
	c.s.Task = "libraries"
	c.s.Phase = "libraries"
	c.s.Step = strings.Join(o.Libraries.Missing, ", ")
	c.event("Установка библиотек через Homebrew • " + c.s.Step)
	approved := append([]string(nil), o.Libraries.Missing...)
	kind := o.Kind
	c.spawn(func() {
		defer stop()
		err := c.installLibraries(ctx, kind == "planServices" || kind == "planSetup", approved)
		c.mu.Lock()
		c.stop = nil
		c.setup = nil
		c.s.Task = ""
		c.s.Phase = "idle"
		c.s.Step = ""
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			c.event("Установка библиотек прервана")
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			c.s.Problem = "Время установки истекло. Проверьте состояние Homebrew."
			c.event(c.s.Problem)
		case err != nil:
			c.s.Problem = err.Error()
			c.event(c.s.Problem)
		default:
			c.event("Homebrew завершил работу. Проверяем библиотеки.")
			c.detect()
			if kind == "planSetup" {
				if err := c.startSetupPlan(mode); err != nil {
					c.s.Problem = err.Error()
					c.event(c.s.Problem)
				}
			} else {
				c.s.Phase = "planning"
			}
		}
		again := c.s.Phase == "planning" && kind != "planSetup"
		c.mu.Unlock()
		signal(c.clientCheck)
		// После установки библиотек вновь показываем объём Octez и ждём согласия.
		if again {
			c.offer(kind)
		}
	})
	signal(c.clientCheck)
	return nil
}
