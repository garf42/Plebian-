package kit

import (
	"math"
	"testing"

	"modernc.org/sqlite"

	"plebian/server/store"
)

// Pages is how many pages SQLite has fetched on the store's one connection (its pager's
// cache hits plus misses, sqlite3_db_status): a count of the B-tree pages the statements
// walk, the same on any machine at any load (tests/store/flat_test.go counts the same).
func Pages(t testing.TB, s *store.Store) int {
	t.Helper()
	c, err := s.DB.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var n int
	if err := c.Raw(func(dc any) error {
		for _, op := range []sqlite.DBStatusOp{sqlite.DBStatusCacheHit, sqlite.DBStatusCacheMiss} {
			v, _, err := dc.(sqlite.DBStatus).Status(op, false)
			if err != nil {
				return err
			}
			n += v
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

// Walk is the fewest pages a read of every row of the given tables takes on s: COUNT(*)
// reads every page of the narrowest B-tree holding all of a table's rows.
func Walk(t testing.TB, s *store.Store, tables ...string) float64 {
	t.Helper()
	least := math.Inf(1)
	for _, table := range tables {
		before := Pages(t, s)
		var n int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		least = math.Min(least, float64(Pages(t, s)-before))
	}
	return least
}

// Flat fails when the pages a read took on the large store pass what descents allow: a
// descent reads a page per level, and levels grow with the log of the rows beneath, so
// at most ln(large)/ln(small) times the pages on the small store. A read that walks the
// rows grows with them instead. walked is the fewest pages a walk of the large store's
// growing rows reads: when that walk on top of the large store's read would still stay
// within the bound, the test cannot see one, and that fails too.
func Flat(t testing.TB, what string, onSmall, onLarge float64, nSmall, nLarge int, walked float64) {
	t.Helper()
	bound := onSmall * math.Log(float64(nLarge)) / math.Log(float64(nSmall))
	t.Logf("%s: %.1f pages at %d, %.1f at %d (bound %.1f; a walk of the large store's rows reads %.0f)", what, onSmall, nSmall, onLarge, nLarge, bound, walked)
	if onLarge > bound {
		t.Errorf("%s read %.1f pages at %d, past %.1f (%.1f at %d, times ln %d / ln %d)", what, onLarge, nLarge, bound, onSmall, nSmall, nLarge, nSmall)
	}
	if onLarge+walked <= bound {
		t.Errorf("%s: a walk of the large store's rows (%.0f pages) on top of its %.1f stays within %.1f: the test cannot see one", what, walked, onLarge, bound)
	}
}
