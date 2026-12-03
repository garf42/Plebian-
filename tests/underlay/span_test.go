package underlay_test

import (
	"fmt"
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

// D25: a bounded lookup, with a source or without, reads the same pages however many rows
// were heard before and after its bounds (a thousand on one store, a million on the other):
// it takes its rows off heard's at index as a range closed at both ends. One that compares
// every row's time, leaves the range open above, or takes them off the source's index
// walks them all.
func TestBoundedLookupFlat(t *testing.T) {
	const small, large = 1000, 1000000
	at := time.Date(2026, 12, 2, 9, 0, 2, 5e8, time.UTC)
	per := map[string]map[int]float64{"": {}, "talk": {}}
	var walked float64
	for _, held := range []int{small, large} {
		e := open(t)
		if _, err := e.s.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO heard(source, at, end_at, spelling, sha, landed_at) SELECT 'talk', printf('%s.%09dZ', CASE x%2 WHEN 0 THEN '2025-12-01T00:00:00' ELSE '2027-12-01T00:00:00' END, x), '', x'', x'', '' FROM i`, held); err != nil {
			t.Fatal(err)
		}
		id := e.keep(t, at.Format(time.RFC3339Nano))
		if held == large {
			walked = kit.Walk(t, e.s, "heard")
		}
		for source := range per {
			before := kit.Pages(t, e.s)
			ids, err := underlay.Find(ctx, e.s, "gravel", "", source, at.Truncate(time.Second), at.Truncate(time.Second).Add(time.Second))
			per[source][held] = float64(kit.Pages(t, e.s) - before)
			if err != nil || len(ids) != 1 || ids[0] != id {
				t.Fatalf("at %d rows a lookup of source %q over the second of the row at %s found %v (%v), want [%d]", held, source, at.Format(time.RFC3339Nano), ids, err, id)
			}
		}
	}
	for source, p := range per {
		kit.Flat(t, fmt.Sprintf("a bounded lookup of source %q", source), p[small], p[large], small, large, walked)
	}
}
