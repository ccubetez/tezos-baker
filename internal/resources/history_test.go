package resources

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestLoad(t *testing.T) {
	before := ticks{busy: 100, idle: 400}
	for _, c := range []struct {
		after ticks
		want  float64
	}{
		{ticks{101, 402}, 33.3},
		{ticks{100, 410}, 0},
		{ticks{123, 400}, 100},
		{before, -1},
		{ticks{99, 500}, -1},
		{ticks{101, 0}, -1},
		{ticks{}, -1},
	} {
		if got := load(before, c.after); got != c.want {
			t.Errorf("%+v => %v, want %v", c.after, got, c.want)
		}
	}
	if load(ticks{}, before) != -1 {
		t.Error("нужны два замера")
	}
}

func TestHistoryRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var h History
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var n uint64
		go h.run(ctx, func() (ticks, int64, int64) { n++; return ticks{n, n * 3}, 500, 1000 })
		synctest.Wait()
		now := time.Now().Unix()
		first := h.Read()
		if len(first) != 1 || first[0] != (Sample{now, -1, 500, 1000}) {
			t.Fatal(first)
		}
		first[0].Used = 0
		time.Sleep(7 * time.Second)
		synctest.Wait()
		cancel()
		synctest.Wait()
		time.Sleep(time.Minute)
		got := h.Read()
		if len(got) != 3 || got[0].Used != 500 || got[1].Time != now+1 || got[2] != (Sample{now + 6, 25, 500, 1000}) {
			t.Fatal(got)
		}
	})
}

func TestHistoryRetention(t *testing.T) {
	var h History
	const end = 48*3600 + 2
	for ts := int64(2); ts <= end; ts += 5 {
		h.record(Sample{Time: ts, CPU: float64(ts % 100)})
	}
	points := h.Read()
	if len(points) < 285 || len(points) > 320 || points[0].Time < end-24*3600 || points[len(points)-1].Time != end {
		t.Fatal("неверная длина истории", len(points))
	}
	for i := 1; i < len(points); i++ {
		prev, curr := points[i-1], points[i]
		if prev.Time >= curr.Time || curr.Time-prev.Time > max(5, resolution(end-prev.Time)) || curr.CPU != float64(curr.Time%100) {
			t.Fatalf("пропуск или перестановка %v → %v", prev, curr)
		}
	}
	// Смена времени и сон не должны создавать точки, которых не было.
	h.record(Sample{Time: end - 10})
	p := h.Read()
	if p[len(p)-1].Time != end-10 || p[len(p)-2].Time >= end-10 {
		t.Fatal("перевод часов")
	}
	h.record(Sample{Time: end + 86401})
	if len(h.Read()) != 1 {
		t.Fatal("не удалены старые точки")
	}
}

func TestSampleHost(t *testing.T) {
	cpu, used, total := readSystem()
	if cpu == (ticks{}) || used <= 0 || total < used {
		t.Fatalf("ошибка чтения ресурсов системы: %+v %d %d", cpu, used, total)
	}
}
