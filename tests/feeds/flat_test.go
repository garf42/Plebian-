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
	fmail "plebian/tests/fixtures/mail"
)

// A day's mail and a year's, as tests/probes/imap sizes an inbox (tests/store's sizes):
// 122 messages a day (Radicati Group, Email Statistics Report 2015-2019), 365 days.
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
		heldRows(t, e.s, held, sha, "mail", "calendar", "text")
		if held == year {
			walked = walk(t, e.s)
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

// D26: a mail landing reads the same few pages however much mail has landed: whether its
// account already landed the message comes off heard(source, ext) by its key and off
// heard(sha) by its row, never a walk of the mail rows. Counted from the session's start
// to the landing, on a store holding a day's mail and one holding a year's; the row is
// written loose (store.Loose), so the grammar's spelling, flat on its own (tests/store),
// does not hide a walk of the mail rows in its own pages.
func TestMailLandingFlat(t *testing.T) {
	per := map[int]float64{}
	var walked float64
	for _, held := range []int{perDay, year} {
		e := newEnv(t)
		e.s.SetSpeller(store.Loose{})
		heldRows(t, e.s, held, "", "mail")
		if held == year {
			walked = walk(t, e.s)
		}
		m := fmail.New("owner@example.com", "pw")
		srv, err := m.Start("127.0.0.1:0", "127.0.0.1:0", "127.0.0.1:0", false)
		if err != nil {
			t.Fatal(err)
		}
		defer srv.Close()
		if _, err := m.Append("INBOX", []byte(message("Dale <dale@quarry.example>", "Gravel Wednesday", "Fifteen yards.")), time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
		landed := make(chan float64, 1)
		e.l.Land = func(context.Context, int64) { n, _ := pages(e.s); landed <- n }
		mf := &feeds.Mail{L: e.l, Secrets: e.sec, Usual: hour}
		runMail(t, mf)
		before := pagesRead(t, e.s)
		if err := mf.Connect(ctx, feeds.Account{IMAP: srv.Info["imap"].(string), SMTP: srv.Info["smtp"].(string), User: "owner@example.com", Password: "pw"}); err != nil {
			t.Fatal(err)
		}
		select {
		case n := <-landed:
			per[held] = n - before
		case <-time.After(10 * time.Second):
			t.Fatal("the message never landed")
		}
	}
	flat(t, "a mail landing", per[perDay], per[year], walked)
}
