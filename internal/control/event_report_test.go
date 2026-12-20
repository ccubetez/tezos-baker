package control

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/rewards"
)

func reportTotals(cycle, level, successful, missed int64) *account.Totals {
	return &account.Totals{Cycle: cycle, Level: level, Assigned: successful + missed, Successful: successful, Missed: missed}
}

func TestEventReportLocalMidnight(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 59, 55, 0, time.FixedZone("MSK", 3*3600))
	d := eventReportTracker{}
	if d.observe(now, true, true, 0, reportTotals(10, 500, 40, 4), 12, 0, nil) || !d.valid() ||
		d.Today.Rewards != -1 || d.Today.Attested != 0 || d.Today.Missed != 0 || d.Today.Baked != 0 || d.Today.Joined != 0 {
		t.Fatal(d)
	}
	now = now.Add(8 * time.Second)
	data := []rewards.Sample{{Cycle: 7, Time: now.Unix() - 86420, Amount: 150}, {Cycle: 8, Time: now.Unix() - 4, Amount: 60}, {Cycle: 9, Time: now.Unix() - 1, Amount: 30}, {Cycle: 10, Time: now.Unix(), Amount: 100}}
	if !d.observe(now, false, true, 1, reportTotals(10, 502, 41, 5), 14, 2, data) {
		t.Fatal("нет сводки за вчера")
	}
	want := DayReport{Date: "2026-12-31", Observed: 5, Running: 5, Delegators: 12, Rewards: 60}
	if d.Yesterday != want {
		t.Fatal(d.Yesterday)
	}
	want = DayReport{Date: "2027-01-01", Observed: 3, Running: 3, Attested: 1, Missed: 1, Joined: 2, Delegators: 14, Baked: 1, Rewards: 130}
	if !d.valid() || d.Today != want {
		t.Fatal(d.Today)
	}
	if d.observe(now, false, true, 0, reportTotals(10, 502, 41, 5), 14, 0, data) || d.Today != want {
		t.Fatal("повторный учёт")
	}
	d.observe(now.Add(5*time.Second), true, false, 0, nil, -1, -1, nil)
	want.Observed += 5
	if d.Today != want {
		t.Fatal("пропали ранее собранные показатели", d.Today)
	}
	data[2].Amount = 35
	data[1].Amount = 61
	d.observe(now.Add(6*time.Second), true, true, 1, nil, 15, 1, data)
	if d.Today.Rewards != 135 || d.Yesterday.Rewards != 61 || d.Today.Joined != 3 || d.Today.Delegators != 15 || d.Today.Baked != 2 {
		t.Fatal(d)
	}
}

func TestEventReportBoundariesAndGaps(t *testing.T) {
	start := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	d := eventReportTracker{}
	tick := func(now time.Time) bool {
		return d.observe(now, true, false, 0, nil, -1, -1, nil)
	}
	if tick(start) || d.Today != emptyDayReport("2026-09-10") {
		t.Fatal(d)
	}
	for i := 1; i <= 5; i++ {
		tick(start.Add(time.Duration(i) * 400 * time.Millisecond))
	}
	tick(start.Add(32 * time.Second))
	tick(start.Add(63 * time.Second))
	tick(start.Add(3 * time.Second))
	tick(start.Add(65 * time.Second))
	if d.Today.Observed != 34 || d.Today.Running != 34 {
		t.Fatal(d)
	}
	if !tick(start.AddDate(0, 0, 1)) || d.Yesterday.Observed != 34 || d.Today.Running != 0 {
		t.Fatal("пауза в работе приложения", d)
	}
	if tick(start) || tick(start.AddDate(0, 0, 1)) {
		t.Fatal("повторная сводка при переводе часов назад")
	}
	if tick(start.AddDate(0, 0, 2)) || d.Yesterday.Date != "" {
		t.Fatal("нет данных за вчера", d)
	}
	tick(start.AddDate(0, 0, 2).Add(time.Second))
	if tick(start.AddDate(0, 0, 4)) || d.Yesterday.Date != "" {
		t.Fatal("устаревшая сводка", d)
	}
}

func TestEventReportResetCursorsOnRestart(t *testing.T) {
	start := time.Unix(1750000000, 0)
	var first, second eventReportTracker
	first.observe(start, true, true, 1, reportTotals(10, 500, 40, 4), 1, 0, nil)
	first.observe(start.Add(3*time.Second), true, true, 0, reportTotals(10, 501, 41, 4), 1, 0, nil)
	data, err := json.Marshal(first)
	if err != nil || json.Unmarshal(data, &second) != nil || !second.valid() {
		t.Fatal("повреждённая сводка")
	}
	second.observe(start.Add(7*time.Second), true, true, 0, reportTotals(10, 502, 42, 4), 1, 0, nil)
	if second.Today != first.Today {
		t.Fatal("учтено время или права во время перезапуска", second)
	}
	second.observe(start.Add(12*time.Second), true, true, 0, reportTotals(10, 503, 43, 4), 1, 0, nil)
	if second.Today.Attested != 2 || second.Today.Running != 8 {
		t.Fatal(second)
	}
}

func TestEventReportFinalizedDeltas(t *testing.T) {
	start := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	d := eventReportTracker{}
	check := func(seconds int, snapshot *account.Totals, attested, missed int64) {
		t.Helper()
		d.observe(start.Add(time.Duration(seconds)*time.Second), true, false, 0, snapshot, -1, -1, nil)
		if d.Today.Attested != attested || d.Today.Missed != missed || !d.valid() {
			t.Fatal(seconds, d)
		}
	}
	check(0, nil, -1, -1)
	check(1, reportTotals(10, 500, 100, 23), 0, 0)
	check(5, reportTotals(10, 502, 101, 24), 1, 1)
	check(10, reportTotals(10, 502, 101, 24), 1, 1)
	check(15, reportTotals(10, 500, 100, 23), 1, 1)
	check(20, reportTotals(10, 502, 101, 24), 1, 1)
	check(25, reportTotals(10, 503, 100, 24), 1, 1)
	check(30, reportTotals(10, 504, 101, 24), 1, 1)
	check(35, nil, 1, 1)
	check(40, reportTotals(10, 508, 104, 25), 1, 1)
	check(45, reportTotals(10, 510, 106, 25), 3, 1)
	check(50, reportTotals(11, 520, 4, 0), 3, 1)
	check(55, reportTotals(11, 521, 4, 1), 3, 2)
	check(60, reportTotals(11, 522, 7, 2), 3, 2)
	check(65, reportTotals(11, 523, 8, 2), 4, 2)
	for seconds := 70; seconds < 100; seconds += 5 {
		check(seconds, reportTotals(11, 523, 8, 2), 4, 2)
	}
	check(100, reportTotals(11, 529, 10, 3), 4, 2)
	check(131, reportTotals(11, 535, 13, 4), 4, 2)
	check(136, reportTotals(11, 536, 14, 4), 5, 2)
	check(141, &account.Totals{Cycle: 11, Level: 537, Successful: 15, Missed: math.MaxInt64}, 5, 2)
	check(146, reportTotals(11, 600, 40, 4), 5, 2)
	check(151, reportTotals(11, 700, 41, 5), 5, 2)
}

func TestEventReportInvalidOrUnobservedData(t *testing.T) {
	now := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	d := eventReportTracker{}
	for _, bad := range [][]rewards.Sample{
		{{Cycle: 9, Time: now.Unix(), Amount: math.MaxInt64}},
		{{Cycle: 9, Time: now.Unix(), Amount: maxPayout}, {Cycle: 10, Time: now.Unix(), Amount: 1}},
		{{Cycle: 9, Time: now.Unix(), Amount: 1}, {Cycle: 9, Time: now.Unix(), Amount: 1}},
		{{Cycle: 9, Time: now.Unix() + 1, Amount: 1}},
	} {
		d.observe(now, true, true, math.MaxInt64, nil, math.MaxInt64, math.MaxInt64, bad)
		if d.Today != emptyDayReport("2026-09-10") {
			t.Fatal(d)
		}
	}
	d.observe(now, true, true, 0, nil, 0, 0, []rewards.Sample{})
	if d.Today.Rewards != 0 || d.Today.Delegators != 0 || d.Today.Joined != 0 || d.Today.Baked != 0 {
		t.Fatal(d)
	}
	if d.observe(now, true, false, 0, nil, -1, -1, []rewards.Sample{{Time: now.AddDate(0, 0, -1).Unix(), Cycle: 9, Amount: 15}}) || d.Yesterday.Rewards != 15 || !d.valid() {
		t.Fatal(d)
	}
}

func TestEventReportDiskValidation(t *testing.T) {
	if !(eventReportTracker{}).valid() {
		t.Fatal("новый профиль")
	}
	d := eventReportTracker{Today: emptyDayReport("2026-01-01"), Yesterday: emptyDayReport("2025-12-31")}
	if !d.valid() {
		t.Fatal(d)
	}
	for i, bad := range []DayReport{
		{Date: "2026-02-29"}, {Date: "2026-1-1"}, {Date: "2026-01-02"}, {Date: "", Observed: 5},
		{Date: "2026-01-01", Running: 2, Observed: 1}, {Date: "2026-01-01", Observed: maxDaySeconds + 1},
		{Date: "2026-01-01", Attested: 10, Missed: -1}, {Date: "2026-01-01", Missed: 1, Attested: maxDaySeconds},
		{Date: "2026-01-01", Baked: -2}, {Date: "2026-01-01", Delegators: -2},
		{Date: "2026-01-01", Joined: math.MaxInt64}, {Date: "2026-01-01", Rewards: maxPayout + 1},
	} {
		d.Today = bad
		if d.valid() {
			t.Fatal(i, bad)
		}
	}
}

func TestEventReportClockZoneChange(t *testing.T) {
	d := eventReportTracker{}
	start := time.Date(2026, 1, 1, 22, 0, 0, 0, time.UTC)
	d.observe(start, true, false, 0, nil, -1, -1, nil)
	d.observe(start.Add(5*time.Second), true, false, 0, nil, -1, -1, nil)
	now := start.Add(10 * time.Second).In(time.FixedZone("MSK", 3*3600))
	if !d.observe(now, true, false, 0, nil, -1, -1, nil) || d.Today.Observed != 0 || d.Yesterday.Observed != 5 {
		t.Fatal(d)
	}
}

func TestEventReportWinterClock(t *testing.T) {
	location, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Skip("нет часовой базы")
	}
	d := eventReportTracker{}
	start := time.Date(2026, 10, 25, 0, 0, 0, 0, location)
	end := start.AddDate(0, 0, 1)
	if end.Sub(start) != 25*time.Hour {
		t.Skip("правила часового пояса изменены")
	}
	for now := start; now.Before(end); now = now.Add(30 * time.Second) {
		if d.observe(now, true, false, 0, nil, -1, -1, nil) {
			t.Fatal(now)
		}
	}
	if !d.observe(end, true, false, 0, nil, -1, -1, nil) || d.Yesterday.Running != 25*3600 || d.Today.Observed != 0 || !d.valid() {
		t.Fatal(d)
	}
}
