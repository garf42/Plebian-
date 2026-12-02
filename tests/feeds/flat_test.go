package feeds_test

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"modernc.org/sqlite"

	"plebian/server/feeds"
	"plebian/server/store"
)

// A day's mail and a year's, as tests/probes/imap sizes an inbox (tests/store's sizes):
// 122 messages a day (Radicati Group, Email Statistics Report 2015-2019), 365 days.
const perDay, year = 122, 365 * 122

// pagesRead is how many pages SQLite has fetched on the store's one connection (its
// pager's cache hits plus misses, sqlite3_db_status), as tests/store counts them.
func pagesRead(t *testing.T, s *store.Store) float64 {
	t.Helper()
	c, err := s.DB.Conn(ctx)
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
	return float64(n)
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

// past is a calendar whose one entry came and went: the restart read finds it and
// nothing comes due.
const past = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Plebian//Fixture//EN\r\n" +
	"BEGIN:VEVENT\r\nUID:gravel-0@fixture\r\nDTSTAMP:20251120T090000Z\r\nDTSTART:20251201T133000Z\r\nDTEND:20251201T143000Z\r\nSUMMARY:Gravel delivery\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

// D22: the Feeds cards' statuses (each source's last landing) and the calendar's restart
// read (the newest calendar original) take the same few pages however much each source
// has landed: the newest tick off heard(source, tick), never a walk or a sort of the
// source's rows. Each store holds a day's rows or a year's of mail, calendar entries and
// texts, written as landings leave them.
func TestFeedReadsFlat(t *testing.T) {
	notModified := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotModified) }))
	defer notModified.Close()
	per := map[int][2]float64{}
	var walked float64
	for _, held := range []int{perDay, year} {
		e := newEnv(t)
		sha, err := e.s.Blobs.Put(ctx, []byte(past))
		if err != nil {
			t.Fatal(err)
		}
		for _, source := range []string{"mail", "calendar", "text"} {
			if _, err := e.s.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO heard(source, at, end_at, spelling, sha, blob, ext, tick, landed_at)
SELECT ?, printf('2025-12-01T00:00:00.%09dZ', x), printf('2025-12-01T00:00:00.%09dZ', x),
  CAST(printf('%cGravel Wednesday %d', 0, x) AS BLOB), CAST(printf('%032x', x) AS BLOB),
  ?, printf('%s/%d', ?, x), x, printf('2025-12-01T00:00:00.%09dZ', x) FROM i`, held, source, sha, source); err != nil {
				t.Fatal(err)
			}
		}
		if held == year {
			before := pagesRead(t, e.s)
			var n int
			e.s.DB.QueryRow(`SELECT COUNT(*) FROM heard`).Scan(&n)
			walked = pagesRead(t, e.s) - before
		}
		e.sec.Set("mail", `{"imap":"127.0.0.1:1","smtp":"127.0.0.1:1","user":"owner@example.com"}`)
		e.sec.Set("calendar", notModified.URL)
		cal := &feeds.Calendar{L: e.l, Secrets: e.sec, HTTP: notModified.Client(), Usual: hour,
			Loc: func(context.Context) *time.Location { return time.UTC }}
		setup := &feeds.Setup{Mail: &feeds.Mail{L: e.l, Secrets: e.sec}, Cal: cal, Texts: &feeds.Texts{L: e.l, Link: pairedLink{}}}
		want := fmt.Sprintf("last landing 2025-12-01T00:00:00.%09dZ", held)
		before := pagesRead(t, e.s)
		cards := setup.Cards(ctx)
		cardPages := pagesRead(t, e.s) - before
		for _, c := range cards {
			if c["status"] != want {
				t.Fatalf("%d rows a source: card %s reads %q; want %q", held, c["id"], c["status"], want)
			}
		}
		before = pagesRead(t, e.s)
		if err := cal.Tick(ctx, notModified.URL); err != nil {
			t.Fatal(err)
		}
		per[held] = [2]float64{cardPages, pagesRead(t, e.s) - before}
		var n int
		e.s.DB.QueryRow(`SELECT COUNT(*) FROM heard WHERE source='calendar'`).Scan(&n)
		if n != held {
			t.Fatalf("the restart read landed %d calendar rows over %d", n-held, held)
		}
	}
	for i, what := range []string{"the Feeds cards", "the calendar's restart read"} {
		flat(t, what, per[perDay][i], per[year][i], walked)
	}
}
