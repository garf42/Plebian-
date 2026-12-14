package feeds_test

import (
	"context"
	"fmt"
	"math"
	"testing"

	"modernc.org/sqlite"

	"plebian/server/feeds"
	"plebian/server/store"
)

// A day's messages and a year's, as tests/store sizes a store: 122 messages a day (Radicati Group, Email Statistics Report 2015-2019), 365 days.
const perDay, year = 122, 365 * 122

// pagesRead is how many pages SQLite has fetched on the store's one connection (its
// pager's cache hits plus misses, sqlite3_db_status), as tests/store counts them.
func pagesRead(t *testing.T, s *store.Store) float64 {
	t.Helper()
	n, err := pages(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func pages(s *store.Store) (float64, error) {
	c, err := s.DB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	var n int
	err = c.Raw(func(dc any) error {
		for _, op := range []sqlite.DBStatusOp{sqlite.DBStatusCacheHit, sqlite.DBStatusCacheMiss} {
			v, _, err := dc.(sqlite.DBStatus).Status(op, false)
			if err != nil {
				return err
			}
			n += v
		}
		return nil
	})
	return float64(n), err
}

// heldRows writes n rows of each source straight into heard, ticks 1..n, as landings
// leave them, each original the blob sha names.
func heldRows(t *testing.T, s *store.Store, n int, sha string, sources ...string) {
	t.Helper()
	for _, source := range sources {
		if _, err := s.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO heard(source, at, end_at, spelling, sha, blob, ext, tick, landed_at)
SELECT ?, printf('2025-12-01T00:00:00.%09dZ', x), printf('2025-12-01T00:00:00.%09dZ', x),
  CAST(printf('%cGravel Wednesday %d', 0, x) AS BLOB), CAST(printf('%032x', x) AS BLOB),
  ?, printf('%s/%d', ?, x), x, printf('2025-12-01T00:00:00.%09dZ', x) FROM i`, n, source, sha, source); err != nil {
			t.Fatal(err)
		}
	}
}

// walk is the fewest pages a read of every heard row takes: COUNT(*) reads every page of
// the narrowest B-tree holding them all.
func walk(t *testing.T, s *store.Store) float64 {
	before := pagesRead(t, s)
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM heard`).Scan(&n)
	return pagesRead(t, s) - before
}

// flat fails when the pages a read took on the large store pass what descents allow (at
// most ln(large)/ln(small) times the small store's), or when a walk of the large store's
// rows on top of its read would still stay within that bound, so the test could not see
// one (tests/store flat).
func flat(t *testing.T, what string, onSmall, onLarge, walked float64) {
	t.Helper()
	bound := onSmall * math.Log(year) / math.Log(perDay)
	t.Logf("%s: %.0f pages at %d, %.0f at %d (bound %.1f; a walk of the large store's rows reads %.0f)", what, onSmall, perDay, onLarge, year, bound, walked)
	if onLarge > bound {
		t.Errorf("%s took %.0f pages at %d rows a source, past %.1f (%.0f at %d, times ln %d / ln %d)", what, onLarge, year, bound, onSmall, perDay, year, perDay)
	}
	if onLarge+walked <= bound {
		t.Errorf("%s: a walk of the large store's rows (%.0f pages) on top of its %.0f stays within %.1f: the test cannot see one", what, walked, onLarge, bound)
	}
}

// pairedLink is a texts link that is paired and idle.
type pairedLink struct{ feeds.Link }

func (pairedLink) Paired(context.Context) (bool, error) { return true, nil }
func (pairedLink) State() (string, string)              { return "", "" }

// D22: the texts card's status (its last landing) takes the same few pages however much
// has landed: the newest tick off heard(source, tick), never a walk or a sort of the
// source's rows. Each store holds a day's rows or a year's of mail, calendar entries (landed
// before those feeds stopped) and texts, written as landings leave them.
func TestFeedReadsFlat(t *testing.T) {
	per := map[int]float64{}
	var walked float64
	for _, held := range []int{perDay, year} {
		e := newEnv(t)
		heldRows(t, e.s, held, "", "mail", "calendar", "text")
		if held == year {
			walked = walk(t, e.s)
		}
		setup := &feeds.Setup{Texts: &feeds.Texts{L: e.l, Link: pairedLink{}}}
		want := fmt.Sprintf("last landing 2025-12-01T00:00:00.%09dZ", held)
		before := pagesRead(t, e.s)
		cards := setup.Cards(ctx)
		per[held] = pagesRead(t, e.s) - before
		for _, c := range cards {
			if c["status"] != want {
				t.Fatalf("%d rows a source: card %s reads %q; want %q", held, c["id"], c["status"], want)
			}
		}
	}
	flat(t, "the texts card", per[perDay], per[year], walked)
}
