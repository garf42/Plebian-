package loop

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"plebian/server/core"
)

// The clock (TP-07, TP-11): a step the owner asked for ran in this window in k of the n
// periods since it began; when (k+1)/(n+2) > ½ with k ≥ 2 (Laplace's rule of
// succession) and it hasn't run in the window yet, the clock opens a turn for it. A run
// a clock turn made counts only when the owner answered that turn. A window is the same
// weekday within ClockWindow, the same time of day standing in until the step has two
// weekly periods of its own, or the same date within ClockDateWindow where that has
// guessed better.

var clockWidth = core.Defaults.ClockWindow

// ranStep records a step that ran on the owner's word or on a clock turn.
func (l *Loop) ranStep(ctx context.Context, turn int64, opener core.Opener, name string, input []byte, rd core.Part) {
	if opener != core.ByOwner && opener != core.ByClock {
		return
	}
	var exit int
	if f := strings.Fields(rd.Meta); len(f) > 1 {
		fmt.Sscan(f[1], &exit)
	}
	if exit != 0 {
		return
	}
	l.S.DB.ExecContext(ctx, `INSERT INTO step_runs(step, tool, at, opener, turn) VALUES(?,?,?,?,?)`, step(name, input), name, l.now(), string(opener), turn)
}

func (l *Loop) loc(ctx context.Context) *time.Location {
	if z, err := time.LoadLocation(l.S.Setting(ctx, "tz")); err == nil {
		return z
	}
	return time.UTC
}

// pageDay is the page a time falls on (cut at 4 am) and its offset into that page.
func pageDay(t time.Time, loc *time.Location) (string, time.Duration) {
	lt := t.In(loc)
	cut := time.Date(lt.Year(), lt.Month(), lt.Day(), 4, 0, 0, 0, loc)
	if lt.Before(cut) {
		cut = cut.AddDate(0, 0, -1)
	}
	return cut.Format("2006-01-02"), lt.Sub(cut)
}

func dayStart(day string, loc *time.Location) time.Time {
	d, _ := time.ParseInLocation("2006-01-02", day, loc)
	return d.Add(4 * time.Hour)
}

type clockDue struct {
	step, tool string
	at         time.Time
	k, n       int
	per        string // what a period is: days, a weekday's days, or months
}

// ClockWidth is the clock's window width around a time of day (TP-11 Default widths).
var ClockWidth = clockWidth

// AnsweredRuns is the SQL condition on step_runs (aliased sr) for the runs the clock
// counts: on the owner's word, or opened by the clock and answered by the owner within a
// day.
const AnsweredRuns = `(sr.opener='owner'
		OR EXISTS (SELECT 1 FROM owner_messages m WHERE m.received_at > sr.at AND m.received_at < strftime('%Y-%m-%dT%H:%M:%fZ', sr.at, '+1 day')))`

// clockNext finds the earliest window the clock will open (or has to open now) for any
// step the owner asked for twice. Runs of the tools in OwnClock are another clock's.
func (l *Loop) clockNext(ctx context.Context, now time.Time, loc *time.Location) (clockDue, bool) {
	today, _ := pageDay(now, loc)
	runs := map[string][]time.Time{}
	tools := map[string]string{}
	rows, err := l.S.DB.QueryContext(ctx, `SELECT sr.step, sr.tool, sr.at FROM step_runs sr WHERE `+AnsweredRuns+` ORDER BY sr.at`)
	if err != nil {
		return clockDue{}, false
	}
	for rows.Next() {
		var st, tool, at string
		rows.Scan(&st, &tool, &at)
		t, err := time.Parse(time.RFC3339Nano, at)
		if err != nil || l.OwnClock[tool] {
			continue
		}
		runs[st] = append(runs[st], t)
		tools[st] = tool
	}
	rows.Close()
	var best clockDue
	found := false
	steps := make([]string, 0, len(runs))
	for st := range runs {
		steps = append(steps, st)
	}
	sort.Strings(steps)
	for _, st := range steps {
		var opened int
		l.S.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM clock_opened WHERE step=? AND day=?`, st, today).Scan(&opened)
		if opened > 0 {
			continue
		}
		if w := windowOf(runs[st], now, loc, l.P); w.ok && (!found || w.at.Before(best.at)) {
			best, found = clockDue{step: st, tool: tools[st], at: w.at, k: w.k, n: w.n, per: w.per}, true
		}
	}
	return best, found
}

// Window is the clock's rule over one step's runs, oldest first: the earliest window of
// the page day now falls on in which the step ran in k of the n periods since its first
// run, k ≥ 2 and (k+1)/(n+2) > ½, that it has not run in this period and that has not
// passed. A window is the same weekday within ClockWindow once the step's runs span two
// weeks, the same time of day within ClockWindow until then; or the same date within
// ClockDateWindow where that has guessed better: where the date's best window gives a
// run a higher chance by the rule of succession than the weekday's (or the time of
// day's) best window does.
func Window(runs []time.Time, now time.Time, loc *time.Location) (at time.Time, k, n int, ok bool) {
	w := windowOf(runs, now, loc, core.Defaults)
	return w.at, w.k, w.n, w.ok
}

func windowOf(runs []time.Time, now time.Time, loc *time.Location, p core.Params) clockWindow {
	return windowOfRuns(runs, nil, now, loc, p)
}

// windowOfRuns is windowOf over runs with the turn each ran in (turns may be nil): the
// window found carries the turns of its past runs.
func windowOfRuns(runs []time.Time, turns []int64, now time.Time, loc *time.Location, p core.Params) clockWindow {
	if len(runs) == 0 {
		return clockWindow{}
	}
	today, _ := pageDay(now, loc)
	rs := make([]clockRun, len(runs))
	for i, t := range runs {
		rs[i].day, rs[i].off = pageDay(t, loc)
		rs[i].t = t
		if i < len(turns) {
			rs[i].turn = turns[i]
		}
	}
	kind := byTimeOfDay
	if dayStart(today, loc).Sub(dayStart(rs[0].day, loc)) >= 14*24*time.Hour {
		kind = byWeekday // two weekly periods of its own
	}
	w := windows(rs, now, loc, kind, p)
	if d := windows(rs, now, loc, byDate, p); d.best > w.best {
		w = d
	}
	return w
}

type clockRun struct {
	day  string
	off  time.Duration
	t    time.Time
	turn int64
}

type windowKind int

const (
	byTimeOfDay windowKind = iota
	byWeekday
	byDate
)

type clockWindow struct {
	at    time.Time
	k, n  int
	ok    bool
	best  float64 // the highest (k+1)/(n+2) among the kind's windows the rule holds for
	per   string
	turns []int64 // the turns of the window's past runs (what followed reads them, TP-04)
}

// windows applies the rule of succession to each past run's window of one kind.
func windows(rs []clockRun, now time.Time, loc *time.Location, kind windowKind, p core.Params) clockWindow {
	today, _ := pageDay(now, loc)
	todayStart := dayStart(today, loc)
	first := dayStart(rs[0].day, loc)
	var out clockWindow
	for _, c := range rs {
		if c.day == today {
			continue
		}
		cStart := dayStart(c.day, loc)
		var periods map[string]bool
		var n int
		var w time.Time // this period's window, at the candidate's time
		var width time.Duration
		var in []int64 // the turns of the past runs in this window
		ranNow := false
		switch kind {
		case byTimeOfDay, byWeekday:
			width = p.ClockWindow
			periods = map[string]bool{}
			for d := first; d.Before(todayStart); d = d.AddDate(0, 0, 1) {
				if kind == byTimeOfDay || d.Weekday() == cStart.Weekday() {
					n++
				}
			}
			for _, r := range rs {
				if kind == byWeekday && dayStart(r.day, loc).Weekday() != cStart.Weekday() {
					continue
				}
				if diff := r.off - c.off; diff <= width && diff >= -width {
					if r.day == today {
						ranNow = true
					} else {
						periods[r.day] = true
						in = append(in, r.turn)
					}
				}
			}
			w = todayStart.Add(c.off)
			if kind == byWeekday && todayStart.Weekday() != cStart.Weekday() {
				w = time.Time{} // no window of this one today
			}
		case byDate:
			width = p.ClockDateWindow
			// The window's centre in a month: the candidate's date and time of day there.
			// shortcut: a date past a month's end falls early in the next month, as
			// time.Date normalizes it; a 29th–31st habit in a short month opens a day or
			// three late until the clock knows a month's end.
			centre := func(y int, m time.Month) time.Time {
				return time.Date(y, m, cStart.Day(), 4, 0, 0, 0, loc).Add(c.off)
			}
			periods = map[string]bool{}
			for m := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, loc); ; m = m.AddDate(0, 1, 0) {
				ce := centre(m.Year(), m.Month())
				if !ce.Before(todayStart) {
					break
				}
				if !ce.Before(first) {
					n++
				}
			}
			cur := centre(todayStart.Year(), todayStart.Month())
			for _, r := range rs {
				for _, dm := range []int{-1, 0, 1} {
					m := time.Date(r.t.In(loc).Year(), r.t.In(loc).Month()+time.Month(dm), 1, 0, 0, 0, 0, loc)
					ce := centre(m.Year(), m.Month())
					if diff := r.t.Sub(ce); diff <= width && diff >= -width {
						if ce.Equal(cur) {
							ranNow = true
						} else if ce.Before(todayStart) && !ce.Before(first) {
							periods[ce.Format("2006-01")] = true
							in = append(in, r.turn)
						}
					}
				}
			}
			if d, _ := pageDay(cur, loc); d == today {
				w = cur
			}
		}
		kk := len(periods)
		if kk < 2 || 2*(kk+1) <= n+2 {
			continue
		}
		if p := float64(kk+1) / float64(n+2); p > out.best {
			out.best = p
		}
		if ranNow || w.IsZero() || now.After(w.Add(width)) {
			continue // no window today, it ran in this one, or this one has passed
		}
		if !out.ok || w.Before(out.at) {
			out.at, out.k, out.n, out.ok, out.turns = w, kk, n, true, in
			out.per = map[windowKind]string{byTimeOfDay: "days", byWeekday: cStart.Weekday().String() + "s", byDate: "months"}[kind]
		}
	}
	return out
}

// orderTick opens a turn for each kept order with a time, early by the owner's usual time
// to answer the agent (Plebian bindings: kept orders with a time); each opens once.
// It returns when the next one comes due.
func (l *Loop) orderTick(ctx context.Context) time.Time {
	lead := l.window(ctx)
	now := l.Clock.Now()
	type order struct {
		id        int64
		text, due string
	}
	rows, err := l.S.DB.QueryContext(ctx, `SELECT id, text, due_at FROM loops WHERE kind='order' AND closed_turn IS NULL AND due_at IS NOT NULL ORDER BY due_at, id`)
	if err != nil {
		return time.Time{}
	}
	var os []order
	for rows.Next() {
		var o order
		rows.Scan(&o.id, &o.text, &o.due)
		os = append(os, o)
	}
	rows.Close()
	var next time.Time
	for _, o := range os {
		due, err := time.Parse(time.RFC3339Nano, o.due)
		if err != nil {
			continue
		}
		if opens := due.Add(-lead); now.Before(opens) {
			if next.IsZero() || opens.Before(next) {
				next = opens
			}
			continue
		}
		// clock_opened keeps which windows have opened; an order's window is its due time.
		res, err := l.S.DB.ExecContext(ctx, `INSERT OR IGNORE INTO clock_opened(step, day, at) VALUES(?,?,?)`, fmt.Sprintf("order %d", o.id), o.due, l.now())
		if err != nil {
			continue
		}
		if n, _ := res.RowsAffected(); n == 1 {
			l.Enqueue(ctx, "order", fmt.Sprintf("the owner's kept order %q comes due at %s", o.text, due.In(l.loc(ctx)).Format(time.RFC3339)))
		}
	}
	return next
}

// clockAsked begins a clock turn's inbound, naming its step; clockRuns reads the step back
// from it, so the two cannot drift apart.
const clockAsked = "the owner asked for %q"

// clockRuns are the turns of the past runs in the window a clock turn opened for, which
// what followed reads it through (TP-04): the step its inbound names, its runs the clock
// counts before that inbound arrived, in the window the clock found then. Nil for any
// other turn.
func (l *Loop) clockRuns(ctx context.Context, parts []core.Part) []int64 {
	for _, p := range parts {
		var st string
		if p.Kind != core.PartClock || !strings.HasPrefix(string(p.Text), strings.TrimSuffix(clockAsked, "%q")) {
			continue
		}
		if _, err := fmt.Sscanf(string(p.Text), clockAsked, &st); err != nil {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, p.At)
		if err != nil {
			continue
		}
		rows, err := l.S.DB.QueryContext(ctx, `SELECT sr.at, sr.turn FROM step_runs sr WHERE sr.step=? AND `+AnsweredRuns+` ORDER BY sr.at`, st)
		if err != nil {
			return nil
		}
		var runs []time.Time
		var turns []int64
		for rows.Next() {
			var s string
			var turn int64
			if rows.Scan(&s, &turn) != nil {
				continue
			}
			if t, err := time.Parse(time.RFC3339Nano, s); err == nil && t.Before(at) {
				runs, turns = append(runs, t), append(turns, turn)
			}
		}
		rows.Close()
		return windowOfRuns(runs, turns, at, l.loc(ctx), l.P).turns
	}
	return nil
}

// clockTick opens the clock's turn when its window has come, and kept orders' turns as
// they come due; it returns when to look again.
func (l *Loop) clockTick(ctx context.Context) time.Time {
	next := l.stepTick(ctx)
	if o := l.orderTick(ctx); !o.IsZero() && (next.IsZero() || o.Before(next)) {
		next = o
	}
	return next
}

// stepTick opens the clock's turn for a step when its window has come. One reading of the
// clock serves the whole tick: what is due, the page day it is due on and when to look
// again are all told from it, so a cut that passes mid-tick cannot be answered for one day
// and scheduled from the next (a clock already past the time returned fires at once).
func (l *Loop) stepTick(ctx context.Context) time.Time {
	now, loc := l.Clock.Now(), l.loc(ctx)
	today, _ := pageDay(now, loc)
	d, ok := l.clockNext(ctx, now, loc)
	if !ok {
		// Nothing is due on this page day; the next page day can make a window due (a step
		// that ran today is due tomorrow), so the loop looks again at the next cut.
		var runs bool
		l.S.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM step_runs)`).Scan(&runs)
		if !runs {
			return time.Time{}
		}
		return dayStart(today, loc).AddDate(0, 0, 1)
	}
	if now.Before(d.at) {
		return d.at
	}
	res, err := l.S.DB.ExecContext(ctx, `INSERT OR IGNORE INTO clock_opened(step, day, at) VALUES(?,?,?)`, d.step, today, l.now())
	if err != nil {
		return time.Time{}
	}
	if n, _ := res.RowsAffected(); n == 1 {
		l.Enqueue(ctx, "clock", fmt.Sprintf(clockAsked+" in this window (around %s) on %d of the %d %s since it began; it has not run today",
			d.step, d.at.In(loc).Format("15:04"), d.k, d.n, d.per))
	}
	return time.Time{}
}
