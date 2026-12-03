package api_test

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"plebian/server/api"
	"plebian/server/grammar"
	"plebian/server/store"
	"plebian/server/underlay"
	"plebian/tests/kit"
)

// D14-D17 (n.api): a day page shows what was heard in it, each row by its newest
// reading alone, in time order: a row a newer reading covers is not on the page and the
// newer reading is, a mail that landed first but was sent later follows them, and rows of
// one second kept at every width (kit.Widths) come in time order, ties in id order (a talk row
// and the mail after it at one time, the talk row ending and landing later). And the
// whole page's read grows no faster than the log of the rows heard before and after it
// (kit.Flat: half of them a year away, half in the second before its cut and in its end's
// own second, a thousand on one store, a million on the other), every second row a newer
// reading of the one before (as naming a voice and a feed's edits make them): it takes its
// rows off heard's at index as a range and probes the newer readings once per row it
// takes. One that reads every newer reading to leave out the rows they cover (NOT IN an
// uncorrelated list of covers) walks them all.
func TestPageHeardFlat(t *testing.T) {
	const small, large = 1000, 1000000
	ctx := context.Background()
	sec := time.Date(2026, 12, 2, 9, 0, 2, 0, time.UTC)
	at, later := sec.Add(500*time.Millisecond), sec.Add(1500*time.Millisecond)
	per := map[int]float64{}
	var walked float64
	for _, held := range []int{small, large} {
		dir := t.TempDir()
		s, err := store.Open(filepath.Join(dir, "store.db"), store.DirBlobs{Dir: filepath.Join(dir, "blobs")})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		g, err := grammar.Open(ctx, s)
		if err != nil {
			t.Fatal(err)
		}
		s.SetSpeller(g)
		if _, err := s.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO heard(id, source, at, end_at, spelling, sha, landed_at, covers) SELECT x, 'talk', printf('%s.%09dZ', CASE x%4 WHEN 0 THEN '2025-12-01T00:00:00' WHEN 1 THEN '2027-12-01T00:00:00' WHEN 2 THEN '2026-12-02T03:59:59' ELSE '2026-12-03T04:00:00' END, x), '', x'', x'', '', CASE x%2 WHEN 0 THEN x-1 END FROM i`, held); err != nil {
			t.Fatal(err)
		}
		add := func(source string, when time.Time, covers int64, after time.Duration) string {
			at, end := when.Format(time.RFC3339Nano), when.Add(after).Format(time.RFC3339Nano)
			r := underlay.Row{Source: source, Lines: []underlay.Line{{Speaker: "voice 1", At: at, Text: "the gravel comes Wednesday"}}}
			id, err := s.AddHeard(ctx, store.HeardRow{Source: source, At: at, End: end, Bytes: r.Bytes(), Covers: covers, Landed: end})
			if err != nil {
				t.Fatal(err)
			}
			return strconv.FormatInt(id, 10)
		}
		type shown struct {
			at time.Time
			id string
		}
		tie := add("talk", later, 0, time.Second)
		mail := add("mail", later, 0, 0)
		older := add("talk", at, 0, 0)
		o, _ := strconv.ParseInt(older, 10, 64)
		newer := add("talk", at, o, 0)
		want := []shown{{later, tie}, {later, mail}, {at, newer}}
		for _, w := range kit.Widths(sec) {
			want = append(want, shown{w, add("talk", w, 0, 0)})
		}
		slices.SortStableFunc(want, func(x, y shown) int { return x.at.Compare(y.at) })
		if held == large {
			walked = kit.Walk(t, s, "heard")
		}
		a := &api.Server{S: s, Clock: kit.NewClock(time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC))}
		before := kit.Pages(t, s)
		p, err := a.Page(ctx, "2026-12-02")
		per[held] = float64(kit.Pages(t, s) - before)
		if err != nil {
			t.Fatal(err)
		}
		var ids, wantIDs []string
		for _, h := range p["heard"].([]api.HeardOut) {
			ids = append(ids, h.ID)
		}
		for _, w := range want {
			wantIDs = append(wantIDs, w.id)
		}
		if !slices.Equal(ids, wantIDs) {
			t.Fatalf("at %d rows the page of 2026-12-02 shows heard rows %v, want %v (in time order, ties in id order, the talk row %s before the mail %s; the talk row %s is covered by its newer reading %s, the mail landed first)", held, ids, wantIDs, tie, mail, older, newer)
		}
	}
	kit.Flat(t, "the day page", per[small], per[large], small, large, walked)
}
