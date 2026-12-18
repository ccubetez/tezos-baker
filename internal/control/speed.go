package control

import (
	"math"
	"time"
)

// Metrics содержит оценки для интерфейса. -1 означает отсутствие данных.
type Metrics struct {
	NetworkLevel, NodeBytes, Remaining, ETA int64
	Progress, Speed                         float64
	Source                                  string
}

const (
	sampleWindow = 48 * time.Second
	localTTL     = 18 * time.Second
	networkTTL   = 45 * time.Second
)

type levelPoint struct {
	at    time.Time
	level int64
}

type levelHistory []levelPoint

type measurements struct {
	local, network levelHistory
}

func (m *measurements) observeLocal(at time.Time, level int64) {
	if level >= 0 {
		m.local = m.local.observe(at, level, localTTL)
	}
}

func (m *measurements) observeNetwork(at time.Time, level int64) {
	if level > 0 {
		m.network = m.network.observe(at, level, networkTTL)
	}
}

func (m *measurements) resetLocal() { m.local = nil }

func (h levelHistory) observe(at time.Time, level int64, ttl time.Duration) levelHistory {
	// Настенные часы учитывают время сна компьютера.
	at = at.Round(0)
	if len(h) > 0 {
		prev := h[len(h)-1]
		gap := at.Sub(prev.at)
		switch {
		case gap < 0 || gap > ttl || level < prev.level:
			// После отката или долгой паузы считаем скорость заново.
			h = h[:0]
		case gap == 0:
			h = h[:len(h)-1]
		}
	}
	for len(h) > 0 && (at.Sub(h[0].at) > sampleWindow || len(h) >= 64) {
		h = h[1:]
	}
	return append(h, levelPoint{at, level})
}

func (h levelHistory) read(now time.Time, ttl time.Duration) (level int64, speed float64) {
	if len(h) == 0 {
		return -1, -1
	}
	last := h[len(h)-1]
	if age := now.Round(0).Sub(last.at); age < 0 || age > ttl {
		return -1, -1
	}
	span := last.at.Sub(h[0].at)
	if span < time.Second {
		return last.level, -1
	}
	return last.level, float64(last.level-h[0].level) / span.Seconds()
}

func (m *measurements) metrics(now time.Time, synced bool) Metrics {
	local, speed := m.local.read(now, localTTL)
	network, pace := m.network.read(now, networkTTL)
	out := Metrics{NetworkLevel: network, NodeBytes: -1, Remaining: -1, ETA: -1, Progress: -1, Speed: speed}
	if network <= 0 || local < 0 {
		return out
	}
	out.Remaining = max(network-local, 0)
	// Округление доли или запаздывающий публичный RPC не подтверждают синхронизацию.
	out.Progress = min(99.999, math.Round(float64(local)*100000/float64(network))/1000)
	if out.Remaining == 0 {
		if synced {
			out.Progress = 100
			out.ETA = 0
		}
		return out
	}
	// Оба ряда должны показать движение. Важна скорость сокращения отставания.
	if pace > 0 && speed > pace {
		seconds := math.Ceil(float64(out.Remaining) / (speed - pace))
		if seconds < float64(math.MaxInt64) {
			out.ETA = int64(seconds)
		}
	}
	return out
}
