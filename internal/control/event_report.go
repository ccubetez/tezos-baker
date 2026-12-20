package control

import (
	"time"

	"baker/internal/account"
	"baker/internal/rewards"
)

// Даты относятся к часовому поясу компьютера. Для счётчиков -1 означает,
// что источника данных пока не было. Награды храним в целых мьютезах.
type DayReport struct {
	Date                                                 string
	Observed, Running                                    int64
	Baked, Attested, Missed, Rewards, Delegators, Joined int64
}

func emptyDayReport(date string) DayReport {
	return DayReport{Date: date, Baked: -1, Attested: -1, Missed: -1, Rewards: -1, Delegators: -1, Joined: -1}
}

type eventReportTracker struct {
	Today, Yesterday DayReport

	// Не записываем в JSON. После перезапуска отсчёт идёт от первого
	// нового наблюдения, даже если приложение закрылось на пару секунд.
	lastObserved time.Time
	wasRunning   bool
	prev         account.Totals
	lastAdvance  time.Time
}

const maxDaySeconds = 26 * 60 * 60 // Включая переход на зимнее время.

func (r DayReport) valid() bool {
	if r.Date == "" {
		return r == (DayReport{})
	}
	day, err := time.Parse(time.DateOnly, r.Date)
	return err == nil && day.Year() >= 1970 &&
		r.Observed >= 0 && r.Observed <= maxDaySeconds && r.Running >= 0 && r.Running <= r.Observed &&
		r.Baked >= -1 && r.Baked <= maxDaySeconds &&
		r.Attested >= -1 && r.Missed >= -1 && (r.Attested < 0) == (r.Missed < 0) &&
		r.Attested <= maxDaySeconds && r.Missed <= maxDaySeconds-r.Attested &&
		r.Rewards >= -1 && r.Rewards <= maxPayout &&
		r.Delegators >= -1 && r.Delegators <= maxHistoryRows && r.Joined >= -1 && r.Joined <= maxHistoryRows
}

func (d eventReportTracker) valid() bool {
	if !d.Today.valid() || !d.Yesterday.valid() {
		return false
	}
	if d.Yesterday.Date == "" {
		return true
	}
	day, err := time.Parse(time.DateOnly, d.Today.Date)
	return err == nil && day.AddDate(0, 0, -1).Format(time.DateOnly) == d.Yesterday.Date
}

func (r *DayReport) addSeconds(seconds int64, running bool) {
	if seconds <= 0 || seconds > maxDaySeconds-r.Observed {
		return
	}
	r.Observed += seconds
	if running {
		r.Running += seconds
	}
}

func (d *eventReportTracker) observe(now time.Time, running bool, bakedChecked bool, newBaked int64, totals *account.Totals, delegators, joined int64, samples []rewards.Sample) bool {
	date := now.Format(time.DateOnly)
	last := d.lastObserved
	wall := now.Round(0).Sub(last.Round(0))
	if date < d.Today.Date || wall < 0 {
		d.lastAdvance = time.Time{}
		return false
	}
	// Сверяем системное время с монотонным. Сон и паузы не считаем.
	elapsed := now.Sub(last)
	continuous := !last.IsZero() && wall <= 30*time.Second && elapsed >= 0 && elapsed <= 30*time.Second && (wall-elapsed).Abs() < time.Second

	notify := false
	start := last.Unix()
	if date != d.Today.Date {
		y, m, day := now.Date()
		midnight := time.Date(y, m, day, 0, 0, 0, 0, now.Location())
		// После смены часового пояса граница дня может оказаться
		// вне интервала наблюдения. Не приписываем эти часы бейкеру.
		continuous = continuous && midnight.Unix() >= start && midnight.Unix() <= now.Unix()
		d.Yesterday = DayReport{}
		if d.Today.Date == midnight.AddDate(0, 0, -1).Format(time.DateOnly) {
			if continuous {
				d.Today.addSeconds(midnight.Unix()-start, d.wasRunning)
				start = midnight.Unix()
			}
			r := d.Today
			notify = r.Observed > 0 || r.Baked > 0 || r.Attested > 0 || r.Missed > 0 || r.Rewards > 0 || r.Delegators >= 0 || r.Joined > 0
			if notify {
				d.Yesterday = r
			}
		}
		d.Today = emptyDayReport(date)
	}
	if continuous {
		d.Today.addSeconds(now.Unix()-start, d.wasRunning)
	} else {
		d.lastAdvance = time.Time{}
	}
	d.lastObserved, d.wasRunning = now, running
	r := &d.Today
	if bakedChecked && newBaked >= 0 && newBaked <= maxDaySeconds-max(r.Baked, 0) {
		r.Baked = max(r.Baked, 0) + newBaked
	}
	if delegators >= 0 && delegators <= maxHistoryRows {
		r.Delegators = delegators
	}
	if joined >= 0 && joined <= maxHistoryRows-max(r.Joined, 0) {
		r.Joined = max(r.Joined, 0) + joined
	}
	d.observeAttestations(now, totals)
	if samples != nil {
		d.observeRewards(now, samples)
	}
	return notify
}

// Учитываем изменения между соседними достоверными срезами одного цикла.
// Повторённый уровень не продлевает срок свежести счётчиков.
func (d *eventReportTracker) observeAttestations(now time.Time, t *account.Totals) {
	p := d.prev
	if t == nil || t.Level < 1 || t.Level > 1<<31-1 || t.Cycle < 0 || t.Cycle > 1<<31-1 ||
		t.Assigned < 0 || t.Assigned > t.Level || t.Successful < 0 || t.Successful > t.Assigned || t.Missed != t.Assigned-t.Successful ||
		t.Cycle < p.Cycle || t.Level < p.Level || t.Level == p.Level && *t != p ||
		t.Cycle == p.Cycle && (t.Successful < p.Successful || t.Missed < p.Missed) {
		d.lastAdvance = time.Time{}
		return
	}
	r := &d.Today
	r.Attested, r.Missed = max(r.Attested, 0), max(r.Missed, 0)
	if *t == p && !d.lastAdvance.IsZero() {
		return
	}
	ok, miss := t.Successful-p.Successful, t.Missed-p.Missed
	levels := t.Level - p.Level
	if p.Cycle == t.Cycle && !d.lastAdvance.IsZero() && now.Sub(d.lastAdvance) <= 30*time.Second &&
		levels > 0 && levels <= 32 && ok+miss <= levels &&
		ok+miss <= maxDaySeconds-r.Attested-r.Missed {
		r.Attested += ok
		r.Missed += miss
	}
	d.prev, d.lastAdvance = *t, now
}

// Каждый снимок содержит историю закрытых циклов. Пересчёт по дате
// окончания цикла учитывает запоздавшие данные без двойных начислений.
func (d *eventReportTracker) observeRewards(now time.Time, samples []rewards.Sample) {
	yesterday := now.AddDate(0, 0, -1).Format(time.DateOnly)
	var today, prev int64
	seen := make(map[int64]bool)
	for _, s := range samples {
		if s.Cycle < 0 || seen[s.Cycle] || s.Amount < 0 || s.Amount > maxPayout-today-prev || s.Time < 1 || s.Time > now.Unix() {
			return
		}
		seen[s.Cycle] = true
		switch time.Unix(s.Time, 0).In(now.Location()).Format(time.DateOnly) {
		case d.Today.Date:
			today += s.Amount
		case yesterday:
			prev += s.Amount
		}
	}
	d.Today.Rewards = today
	if d.Yesterday.Date == "" && prev > 0 {
		d.Yesterday = emptyDayReport(yesterday)
	}
	if d.Yesterday.Date == yesterday {
		d.Yesterday.Rewards = prev
	}
}
