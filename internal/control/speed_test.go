package control

import (
	"math"
	"testing"
	"time"
)

func TestMetricsInitializationAndReset(t *testing.T) {
	var m measurements
	at := time.Unix(1_000_000, 0)
	empty := Metrics{NetworkLevel: -1, NodeBytes: -1, Remaining: -1, ETA: -1, Progress: -1, Speed: -1}
	if got := m.metrics(at, true); got != empty {
		t.Fatal(got)
	}
	m.observeNetwork(at, 0)
	m.observeLocal(at, -1)
	if got := m.metrics(at, false); got != empty {
		t.Fatal(got)
	}
	m.observeLocal(at, 0)
	m.observeNetwork(at, 300)
	if got := m.metrics(at, false); got.NetworkLevel != 300 || got.Remaining != 300 || got.Progress != 0 || got.Speed != -1 || got.ETA != -1 {
		t.Fatal(got)
	}
	m.observeLocal(at.Add(2*time.Second), 100)
	if got := m.metrics(at.Add(2*time.Second), false); got.Progress != 33.333 || got.Speed != 50 || got.ETA != -1 {
		t.Fatal(got)
	}
	m.resetLocal()
	empty.NetworkLevel = 300
	if got := m.metrics(at.Add(2*time.Second), true); got != empty {
		t.Fatal(got)
	}
}

func TestMetricsCatchUpSpeed(t *testing.T) {
	var m measurements
	at := time.Unix(1_000_000, 0)
	// За 48 секунд узел обработал 240 блоков, сеть успела добавить 8.
	for second := int64(0); second <= 48; second += 2 {
		ts := at.Add(time.Duration(second) * time.Second)
		m.observeLocal(ts, 60+second*5)
		if second%12 == 0 {
			m.observeNetwork(ts, 392+second/6)
		}
	}
	got := m.metrics(at.Add(48*time.Second), false)
	if got.Remaining != 100 || got.Progress != 75 || got.Speed != 5 || got.ETA != 21 {
		t.Fatalf("ожидали округление вверх 100 / (5 − 8/48), получили %+v", got)
	}
}

func TestMetricsProgressCeiling(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	for _, tc := range []struct {
		local     int64
		synced    bool
		remaining int64
		progress  float64
		eta       int64
	}{
		{999999, false, 1, 99.999, -1},
		{1000000, false, 0, 99.999, -1},
		{1000002, false, 0, 99.999, -1},
		{1000000, true, 0, 100, 0},
		{1000002, true, 0, 100, 0},
	} {
		var m measurements
		m.observeNetwork(now, 1000000)
		m.observeLocal(now, tc.local)
		got := m.metrics(now, tc.synced)
		if got.Remaining != tc.remaining || got.Progress != tc.progress || got.ETA != tc.eta {
			t.Errorf("%+v => %+v", tc, got)
		}
	}
}

func TestMetricsNoETAWhenStalled(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	for _, tc := range []struct{ local, network int64 }{
		{100, 201}, // узел остановился
		{101, 202}, // сеть быстрее
		{102, 202}, // одинаковая скорость
		{140, 200}, // нет подтверждения движения сети
	} {
		var m measurements
		m.observeNetwork(now.Add(-12*time.Second), 200)
		m.observeNetwork(now, tc.network)
		m.observeLocal(now.Add(-12*time.Second), 100)
		m.observeLocal(now, tc.local)
		got := m.metrics(now, false)
		if got.Speed != float64(tc.local-100)/12 || got.ETA != -1 {
			t.Fatal(tc, got)
		}
	}
}

func TestMetricsSlidingWindow(t *testing.T) {
	var m measurements
	base := time.Unix(1_000_000, 0)
	m.observeLocal(base, 0)
	for i := 1; i <= 40; i++ {
		at := base.Add(time.Duration(2*i) * time.Second)
		m.observeLocal(at, 150)
	}
	now := base.Add(80 * time.Second)
	if got := m.metrics(now, false); got.Speed != 0 || got.ETA != -1 {
		t.Fatal(got)
	}
	m.observeLocal(now.Add(2*time.Second), 198)
	if got := m.metrics(now.Add(2*time.Second), false); got.Speed != 1 || got.Progress != -1 {
		t.Fatal(got)
	}
}

func TestMetricsStaleSamples(t *testing.T) {
	var m measurements
	now := time.Unix(1_000_000, 0)
	m.observeLocal(now.Add(-12*time.Second), 20)
	m.observeNetwork(now.Add(-12*time.Second), 98)
	m.observeLocal(now, 80)
	m.observeNetwork(now, 100)
	if got := m.metrics(now.Add(19*time.Second), true); got.NetworkLevel != 100 || got.Speed != -1 || got.Progress != -1 || got.Remaining != -1 || got.ETA != -1 {
		t.Fatal(got)
	}
	now = now.Add(46 * time.Second)
	m.observeLocal(now.Add(-2*time.Second), 81)
	m.observeLocal(now, 82)
	if got := m.metrics(now, false); got.NetworkLevel != -1 || got.Speed != 0.5 || got.Remaining != -1 || got.Progress != -1 || got.ETA != -1 {
		t.Fatal(got)
	}
	m.observeNetwork(now, 105)
	if got := m.metrics(now, false); got.ETA != -1 || got.Remaining != 23 {
		t.Fatal(got)
	}
}

func TestMetricsRollback(t *testing.T) {
	var m measurements
	now := time.Unix(1_000_000, 0)
	m.observeNetwork(now, 100)
	m.observeLocal(now, 12)
	now = now.Add(12 * time.Second)
	m.observeLocal(now, 42)
	m.observeNetwork(now, 102)
	m.observeLocal(now, 42)
	if got := m.metrics(now, false); got.Speed != 2.5 || got.ETA < 0 {
		t.Fatal(got)
	}
	m.observeNetwork(now.Add(time.Second), 99)
	if got := m.metrics(now.Add(time.Second), false); got.ETA != -1 || got.Remaining != 57 {
		t.Fatal(got)
	}
	m.observeLocal(now.Add(time.Second), 10)
	if got := m.metrics(now.Add(time.Second), false); got.Speed != -1 || got.ETA != -1 {
		t.Fatal(got)
	}
	m.observeLocal(now.Add(30*time.Second), 800)
	if got := m.metrics(now.Add(30*time.Second), false); got.Speed != -1 {
		t.Fatal(got)
	}
	m.observeLocal(now, 820)
	if got := m.metrics(now, false); got.Speed != -1 || got.NetworkLevel != -1 || math.IsNaN(got.Progress) {
		t.Fatal(got)
	}
}
