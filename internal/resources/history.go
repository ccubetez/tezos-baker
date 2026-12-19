// Package resources собирает показатели компьютера в памяти текущего сеанса.
package resources

import (
	"context"
	"math"
	"sync"
	"time"
)

// Time — секунды Unix. CPU в процентах, Used и Total в байтах.
// -1 означает, что измерение недоступно.
type Sample struct {
	Time        int64
	CPU         float64
	Used, Total int64
}

type History struct {
	mu     sync.Mutex
	points []Sample
}

type ticks struct{ busy, idle uint64 }

func load(prev, now ticks) float64 {
	if prev == (ticks{}) || now.busy < prev.busy || now.idle < prev.idle {
		return -1
	}
	busy, idle := float64(now.busy-prev.busy), float64(now.idle-prev.idle)
	if busy+idle == 0 {
		return -1
	}
	return math.Round(1000*busy/(busy+idle)) / 10
}

func (h *History) Run(ctx context.Context) {
	h.run(ctx, readSystem)
}

func (h *History) run(ctx context.Context, read func() (ticks, int64, int64)) {
	var prev ticks
	var previousTime int64
	t := time.NewTimer(0)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if ctx.Err() != nil {
			return
		}
		cpu, used, total := read()
		now := time.Now().Unix()
		// После сна или перевода часов начинаем новый интервал CPU.
		if now <= previousTime || now-previousTime > 20 {
			prev = ticks{}
		}
		h.record(Sample{Time: now, CPU: load(prev, cpu), Used: used, Total: total})
		if previousTime == 0 {
			t.Reset(time.Second)
		} else {
			t.Reset(5 * time.Second)
		}
		prev, previousTime = cpu, now
	}
}

func (h *History) Read() []Sample {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Sample{}, h.points...)
}

// Для старых измерений оставляем последнюю точку каждого интервала.
// На весь период хранения приходится около 300 точек.
func resolution(age int64) int64 {
	switch {
	case age < 90:
		return 1
	case age < 3600:
		return 30
	case age < 6*3600:
		return 180
	default:
		return 900
	}
}

func (h *History) record(now Sample) {
	h.mu.Lock()
	defer h.mu.Unlock()
	dst := h.points[:0]
	for _, p := range h.points {
		age := now.Time - p.Time
		if age <= 0 || age > 24*3600 {
			continue
		}
		if n := len(dst); n > 0 {
			last := dst[n-1]
			step := resolution(age)
			if resolution(now.Time-last.Time) == step && last.Time/step == p.Time/step {
				dst[n-1] = p
				continue
			}
		}
		dst = append(dst, p)
	}
	h.points = append(dst, now)
}
