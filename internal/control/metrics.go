package control

import (
	"context"
	"time"

	"baker/internal/platform"
)

// Под блокировкой контроллера читаем только готовые замеры.
func (c *Controller) currentMetrics(now time.Time) Metrics {
	result := c.samples.metrics(now, c.s.Node.Synced)
	if age := now.Sub(c.headTime); age > time.Minute || age < -15*time.Second {
		// Отбрасываем устаревший заголовок, сохраняя скорость локального узла.
		result.NetworkLevel, result.Remaining, result.Progress, result.ETA = -1, -1, -1, -1
	} else if result.NetworkLevel > 0 {
		result.Source = c.s.Metrics.Source
	}
	if c.s.Node.Peers == 0 {
		result.ETA = -1
	}
	result.NodeBytes = c.s.Metrics.NodeBytes
	return result
}

// Публичный RPC используется только для оценки прогресса.
func (c *Controller) monitorHead() {
	tick := time.NewTicker(12 * time.Second)
	defer tick.Stop()
	for c.ctx.Err() == nil {
		if head, err := platform.FetchNetworkHead(c.ctx); err == nil {
			c.mu.Lock()
			c.samples.observeNetwork(time.Now(), head.Level)
			c.headTime = head.Timestamp
			c.s.Metrics.Source = head.Source
			c.mu.Unlock()
		}
		select {
		case <-c.ctx.Done():
			return
		case <-tick.C:
		case <-c.refreshHead:
		}
	}
}
func (c *Controller) monitorStorage() {
	tick := time.NewTicker(45 * time.Second)
	defer tick.Stop()
	for c.ctx.Err() == nil {
		c.mu.Lock()
		dir := nodeDir(c.s.Config)
		c.mu.Unlock()
		ctx, cancel := context.WithTimeout(c.ctx, 20*time.Second)
		used, err := platform.NodeUsage(ctx, dir)
		cancel()
		c.mu.Lock()
		if dir == nodeDir(c.s.Config) {
			if err != nil {
				used = -1
			}
			c.s.Metrics.NodeBytes = used
		}
		c.mu.Unlock()
		select {
		case <-c.ctx.Done():
			return
		case <-tick.C:
		case <-c.refreshStorage:
		}
	}
}
