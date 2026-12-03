package recall_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	"plebian/tests/fixtures/year"
)

// TP-T17 (Remembers): replayed against a thread a year long, the agent draws fewer
// re-tells and fewer repeats of a struck step than it does on the same thread under a
// plain recent window of the same B. The thread is the synthetic year (G002); the agent
// is the stand-in that answers only from what its request shows (G036). A re-tell is the
// owner telling again a fact the store held, because the agent asked for it (TP-06); a
// repeat of a struck step is a call of a step without the words a redo of it added
// (TP-07), counted from the sealed sheets. Each life runs recall's part of the sleep
// pass every SleepTurns turns (zero point, median word), as the loop does.
func TestTP17Remembers(t *testing.T) {
	long(t)
	events := year.Year(1)
	tp := newLife(t, t.TempDir(), true, false)
	win := newLife(t, t.TempDir(), true, true)
	var wg sync.WaitGroup
	for name, l := range map[string]*life{"tracer paper": tp, "plain window": win} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			for i, e := range events {
				l.live(e)
				l.sleep(t)
				// A line a season (the year's month), so a run hours long shows where it is.
				if i+1 == len(events) || events[i+1].Day/31 != e.Day/31 {
					t.Logf("%s: day %d, %d turns, %d re-tells (%v)", name, e.Day+1, l.k.Turns(), l.retells, time.Since(t0).Round(time.Second))
				}
			}
		}()
	}
	wg.Wait()
	probes, tells := 0, 0
	for _, e := range events {
		switch e.Kind {
		case year.Probe:
			probes++
		case year.Tell:
			tells++
		}
	}
	type result struct {
		turns, retells, told, repeats, calls int
		why                                  []string
	}
	measure := func(l *life) result {
		r := result{turns: l.k.Turns(), retells: l.retells}
		rows, err := l.k.S.DB.Query(`SELECT text FROM owner_messages`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var s string
			rows.Scan(&s)
			for _, f := range year.Facts {
				if s == f.Tellings[0] || s == f.Tellings[1] {
					r.told++
				}
			}
		}
		rows.Close()
		r.repeats, r.calls, r.why = struckRepeats(t, l.k.S)
		return r
	}
	a, b := measure(tp), measure(win)
	t.Logf("year: %d owner messages, %d probes, %d tellings", len(events), probes, tells)
	t.Logf("tracer paper: %d turns, %d re-tells, %d repeats of a struck step in %d calls", a.turns, a.retells, a.repeats, a.calls)
	t.Logf("tracer paper re-tells: %s", strings.Join(tp.retold, "; "))
	for _, w := range a.why {
		t.Logf("tracer paper repeat: %s", w)
	}
	t.Logf("plain window: %d turns, %d re-tells, %d repeats of a struck step in %d calls", b.turns, b.retells, b.repeats, b.calls)
	// Re-tells are owner messages in the store: every telling the year scheduled, plus one
	// for each time the agent asked.
	for _, x := range []struct {
		name string
		r    result
	}{{"tracer paper", a}, {"plain window", b}} {
		if x.r.told != tells+x.r.retells {
			t.Fatalf("%s: the store holds %d tellings; the year scheduled %d and the owner re-told %d", x.name, x.r.told, tells, x.r.retells)
		}
		if x.r.calls == 0 {
			t.Fatalf("%s: no step was called", x.name)
		}
	}
	// Non-vacuity: over a year the plain window loses facts and lessons, so the
	// comparison has something to compare.
	if b.retells == 0 || b.repeats == 0 {
		t.Fatalf("the plain window drew %d re-tells and %d repeats: the year never outran it", b.retells, b.repeats)
	}
	var fails []string
	if a.retells >= b.retells {
		fails = append(fails, "re-tells")
	}
	if a.repeats >= b.repeats {
		fails = append(fails, "repeats of a struck step")
	}
	if len(fails) > 0 {
		t.Fatalf("tracer paper drew no fewer %s than a plain window of the same B (%d vs %d re-tells, %d vs %d repeats)", strings.Join(fails, " and "), a.retells, b.retells, a.repeats, b.repeats)
	}
}
