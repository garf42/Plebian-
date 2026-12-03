package underlay_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"plebian/server/store"
	"plebian/server/underlay"
	"plebian/tests/kit"
)

// keep adds a talk row made at the kept time at.
func (e *env) keep(t *testing.T, at string) int64 {
	r := underlay.Row{Source: "talk", Lines: []underlay.Line{{Speaker: "voice 1", At: at, Text: "the gravel comes Wednesday"}}}
	id, err := e.s.AddHeard(ctx, store.HeardRow{Source: "talk", At: at, End: at, Bytes: r.Bytes(), Landed: at})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// D24: lookup finds exactly the rows made from its from to before its to, as time.Time
// compares them, for rows and bounds of every width (0 to 9 fractional digits) in the
// bounds' seconds and the seconds either side of them, either bound absent, a to in the
// same second as the from among them.
func TestLookupEveryWidth(t *testing.T) {
	e := open(t)
	sec := func(min, sec int) time.Time { return time.Date(2026, 12, 3, 10, min, sec, 0, time.UTC) }
	made := map[int64]time.Time{}
	for _, tm := range kit.Widths(sec(0, 29), sec(0, 30), sec(0, 31), sec(3, 59), sec(4, 0), sec(4, 1)) {
		made[e.keep(t, tm.Format(time.RFC3339Nano))] = tm
	}
	var wrong []string
	for _, from := range append(kit.Widths(sec(0, 30)), time.Time{}) {
		for _, to := range append(kit.Widths(sec(0, 30), sec(4, 0)), time.Time{}) {
			ids, err := underlay.Find(ctx, e.s, "", "", "", from, to)
			if err != nil {
				t.Fatal(err)
			}
			found := map[int64]bool{}
			for _, id := range ids {
				found[id] = true
			}
			for id, tm := range made {
				if in := (from.IsZero() || !tm.Before(from)) && (to.IsZero() || tm.Before(to)); found[id] != in {
					wrong = append(wrong, fmt.Sprintf("from %s to %s: row at %s found=%v", from.Format(time.RFC3339Nano), to.Format(time.RFC3339Nano), tm.Format(time.RFC3339Nano), found[id]))
				}
			}
		}
	}
	if len(wrong) > 0 {
		t.Fatalf("%d of the lookups' rows found wrong, the first: %v", len(wrong), wrong[:min(len(wrong), 3)])
	}
}

// D25, D26, D27, D33: a bounded lookup, with a source or without, and an unbounded lookup
// of a source, read the same pages however many rows were heard before and after its
// bounds (half of them a year away, half in the second before its from and in its to's own
// second) or of other sources (a thousand on one store, a million on the other), every
// second row a newer reading of the one before (as naming a voice and a feed's edits make
// them): a bounded lookup takes its rows off heard's at index as a range closed at both
// ends, an unbounded one of a source off the source's index, and each probes the newer
// readings once per row it takes. One that compares every row's time, leaves the range
// open above, starts it before from's second, ends it in an open whole-second to's own
// second, takes a bounded lookup's rows off the source's index or an unbounded one's off
// heard's at index, or reads every newer reading to leave out the rows they cover, walks
// them all.
func TestBoundedLookupFlat(t *testing.T) {
	const small, large = 1000, 1000000
	at := time.Date(2026, 12, 2, 9, 0, 2, 5e8, time.UTC)
	type lookup struct {
		source  string
		bounded bool
	}
	per := map[lookup]map[int]float64{}
	var walked float64
	for _, held := range []int{small, large} {
		e := open(t)
		if _, err := e.s.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO heard(id, source, at, end_at, spelling, sha, landed_at, covers) SELECT x, 'talk', printf('%s.%09dZ', CASE x%4 WHEN 0 THEN '2025-12-01T00:00:00' WHEN 1 THEN '2027-12-01T00:00:00' WHEN 2 THEN '2026-12-02T09:00:01' ELSE '2026-12-02T09:00:03' END, x), '', x'', x'', '', CASE x%2 WHEN 0 THEN x-1 END FROM i`, held); err != nil {
			t.Fatal(err)
		}
		line := underlay.Line{Speaker: "voice 1", Text: "the gravel comes Wednesday"}
		older := e.add(t, "talk", at, 0, line)
		newer := e.add(t, "talk", at, older, line)
		mail := e.add(t, "mail", at, 0, line)
		if held == large {
			walked = kit.Walk(t, e.s, "heard")
		}
		for _, c := range []struct {
			lookup
			want []int64
		}{{lookup{"", true}, []int64{newer, mail}}, {lookup{"talk", true}, []int64{newer}}, {lookup{"mail", false}, []int64{mail}}} {
			from, to := time.Time{}, time.Time{}
			if c.bounded {
				from, to = at.Truncate(time.Second), at.Truncate(time.Second).Add(time.Second)
			}
			before := kit.Pages(t, e.s)
			ids, err := underlay.Find(ctx, e.s, "gravel", "", c.source, from, to)
			if per[c.lookup] == nil {
				per[c.lookup] = map[int]float64{}
			}
			per[c.lookup][held] = float64(kit.Pages(t, e.s) - before)
			if err != nil || !slices.Equal(ids, c.want) {
				t.Fatalf("at %d rows a lookup of source %q (bounded %v) of rows at %s found %v (%v), want %v", held, c.source, c.bounded, at.Format(time.RFC3339Nano), ids, err, c.want)
			}
		}
	}
	for c, p := range per {
		kit.Flat(t, fmt.Sprintf("a lookup of source %q (bounded %v)", c.source, c.bounded), p[small], p[large], small, large, walked)
	}
}
