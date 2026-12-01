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
// a clock turn made counts only when the owner answered that turn.
//
// shortcut: daily windows only (the same time of day within 90 minutes, a page day
// being a period); the weekday window and the date window join when a step has two
// weekly periods of its own.

const clockWidth = 90 * time.Minute // Default widths (TP-11)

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
}

// ClockWidth is the clock's window width (TP-11 Default widths).
const ClockWidth = clockWidth

// AnsweredRuns is the SQL condition on step_runs (aliased sr) for the runs the clock
// counts: on the owner's word, or opened by the clock and answered by the owner within a
// day.
const AnsweredRuns = `(sr.opener='owner'
		OR EXISTS (SELECT 1 FROM owner_messages m WHERE m.received_at > sr.at AND m.received_at < strftime('%Y-%m-%dT%H:%M:%fZ', sr.at, '+1 day')))`

// clockNext finds the earliest window the clock will open (or has to open now) for any
// step the owner asked for twice. Runs of the tools in OwnClock are another clock's.
func (l *Loop) clockNext(ctx context.Context) (clockDue, bool) {
	loc := l.loc(ctx)
	now := l.Clock.Now()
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
		if at, k, n, ok := Window(runs[st], now, loc); ok && (!found || at.Before(best.at)) {
			best, found = clockDue{step: st, tool: tools[st], at: at, k: k, n: n}, true
		}
	}
	return best, found
}

// Window is the clock's rule over one step's runs, oldest first: the earliest window of
// the page day now falls on in which the step ran in k of the n page days since its first
// run, k ≥ 2 and (k+1)/(n+2) > ½, that it has not run in today and that has not passed.
func Window(runs []time.Time, now time.Time, loc *time.Location) (at time.Time, k, n int, ok bool) {
	if len(runs) == 0 {
		return time.Time{}, 0, 0, false
	}
	type run struct {
		day string
		off time.Duration
	}
	today, _ := pageDay(now, loc)
	rs := make([]run, len(runs))
	for i, t := range runs {
		rs[i].day, rs[i].off = pageDay(t, loc)
	}
	for d := rs[0].day; d < today; d = dayStart(d, loc).AddDate(0, 0, 1).Format("2006-01-02") {
		n++
	}
	for _, cand := range rs {
		if cand.day == today {
			continue
		}
		days := map[string]bool{}
		ranToday := false
		for _, r := range rs {
			if diff := r.off - cand.off; diff <= clockWidth && diff >= -clockWidth {
				if r.day == today {
					ranToday = true
				} else {
					days[r.day] = true
				}
			}
		}
		kk := len(days)
		if ranToday || kk < 2 || 2*(kk+1) <= n+2 {
			continue
		}
		w := dayStart(today, loc).Add(cand.off)
		if now.After(w.Add(clockWidth)) {
			continue // this window has passed today
		}
		if !ok || w.Before(at) {
			at, k, ok = w, kk, true
		}
	}
	return at, k, n, ok
}

// orderTick opens a turn for each kept order with a time, early by the owner's usual time
// to answer the agent (Plebian bindings: the lead a calendar entry gets); each opens once.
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

// clockTick opens the clock's turn when its window has come, and kept orders' turns as
// they come due; it returns when to look again.
func (l *Loop) clockTick(ctx context.Context) time.Time {
	next := l.stepTick(ctx)
	if o := l.orderTick(ctx); !o.IsZero() && (next.IsZero() || o.Before(next)) {
		next = o
	}
	return next
}

// stepTick opens the clock's turn for a step when its window has come.
func (l *Loop) stepTick(ctx context.Context) time.Time {
	d, ok := l.clockNext(ctx)
	if !ok {
		// Nothing is due on this page day; the next page day can make a window due (a step
		// that ran today is due tomorrow), so the loop looks again at the next cut.
		var runs int
		l.S.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM step_runs`).Scan(&runs)
		if runs == 0 {
			return time.Time{}
		}
		loc := l.loc(ctx)
		today, _ := pageDay(l.Clock.Now(), loc)
		return dayStart(today, loc).AddDate(0, 0, 1)
	}
	if l.Clock.Now().Before(d.at) {
		return d.at
	}
	today, _ := pageDay(l.Clock.Now(), l.loc(ctx))
	res, err := l.S.DB.ExecContext(ctx, `INSERT OR IGNORE INTO clock_opened(step, day, at) VALUES(?,?,?)`, d.step, today, l.now())
	if err != nil {
		return time.Time{}
	}
	if n, _ := res.RowsAffected(); n == 1 {
		l.Enqueue(ctx, "clock", fmt.Sprintf("the owner asked for %q in this window (around %s) on %d of the %d days since it began; it has not run today",
			d.step, d.at.In(l.loc(ctx)).Format("15:04"), d.k, d.n))
	}
	return time.Time{}
}
