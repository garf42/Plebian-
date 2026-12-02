package store_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"testing"
	"time"

	"modernc.org/sqlite"

	"plebian/server/core"
	"plebian/server/feeds"
	"plebian/server/grammar"
	"plebian/server/models"
	"plebian/server/store"
	"plebian/server/tools"
	"plebian/server/underlay"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// A day's mail and a year's, as tests/probes/imap sizes an inbox: 122 messages a day
// (Radicati Group, Email Statistics Report 2015-2019), 365 days.
const perDay, year = 122, 365 * 122

// TP-T16's two stores: a thousand turns and a million.
const small, big = 1_000, 1_000_000

// pagesRead is how many pages SQLite has fetched on the store's one connection (its
// pager's cache hits plus misses, sqlite3_db_status): a count of the B-tree pages the
// statements walk, the same on any machine at any load.
func pagesRead(t *testing.T, s *store.Store) int {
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
	return n
}

// flat fails when the pages a read took on the large store pass what a B-tree's depth
// allows: depth grows with the log of the rows beneath it, so at most ln(large)/ln(small)
// times the pages on the small store. A read that walks the rows grows with them instead.
func flat(t *testing.T, what string, onSmall, onLarge float64, nSmall, nLarge int) {
	t.Helper()
	bound := onSmall * math.Log(float64(nLarge)) / math.Log(float64(nSmall))
	t.Logf("%s: %.1f pages at %d, %.1f at %d (bound %.1f)", what, onSmall, nSmall, onLarge, nLarge, bound)
	if onLarge > bound {
		t.Errorf("%s read %.1f pages at %d, past %.1f (%.1f at %d, times ln %d / ln %d)", what, onLarge, nLarge, bound, onSmall, nSmall, nLarge, nSmall)
	}
}

// landed writes n mail rows straight into heard, ticks 1..n, as a first sync would have
// left them, every other one a newer reading covering the one before it (an edited
// entry, a stretch heard again): the landing path itself is what the test reads.
func landed(t *testing.T, s *store.Store, n int) {
	t.Helper()
	if _, err := s.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO heard(source, at, end_at, spelling, sha, blob, ext, covers, tick, landed_at)
SELECT 'mail', printf('2025-12-01T00:00:00.%09dZ', x), printf('2025-12-01T00:00:00.%09dZ', x),
  CAST(printf('%cCan I bring the gravel Wednesday? %d', 0, x) AS BLOB), CAST(printf('%032x', x) AS BLOB),
  printf('%064x', x), printf('INBOX/1/%d', (x+1)/2), CASE WHEN x%2=0 THEN x-1 END, x, '2025-12-01T00:00:00Z' FROM i`, n); err != nil {
		t.Fatal(err)
	}
}

// D8, D9: a landing reads the same few pages however much has landed before it. The
// next day's mail lands through the feeds' Lander on a store holding a day of mail and
// on one holding a year; then the same day is put again, as the calendar puts every due
// entry on each poll (each already landed, so nothing lands). A landing whose tick is its
// source's rows scanned (D8), or whose check for a newer reading lists every row ever
// landed or every row that covers another (D9), grows with the rows.
func TestLandingFlat(t *testing.T) {
	row := underlay.Row{Source: "mail", Lines: []underlay.Line{{Speaker: "Dale <dale@quarry.example>", At: "2025-12-02T00:00:00Z", Text: "Can I bring the gravel Wednesday?"}}}
	per := map[int][2]float64{}
	for _, held := range []int{perDay, year} {
		dir := t.TempDir()
		s, err := store.Open(filepath.Join(dir, "data", "store.db"), store.DirBlobs{Dir: filepath.Join(dir, "data", "blobs")})
		if err != nil {
			t.Fatal(err)
		}
		landed(t, s, held)
		l := &feeds.Lander{S: s, Clock: kit.NewClock(time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC))}
		var got [2]float64
		for pass := range got {
			before := pagesRead(t, s)
			for i := 0; i < perDay; i++ {
				ext := fmt.Sprintf("INBOX/2/%d", i)
				_, did, err := l.Put(ctx, nil, "mail", ext, time.Time{}, time.Time{}, row, []byte(ext))
				if err != nil {
					t.Fatal(err)
				}
				if did != (pass == 0) {
					t.Fatalf("pass %d: %s landed %v", pass, ext, did)
				}
			}
			got[pass] = float64(pagesRead(t, s)-before) / perDay
		}
		// The day continues its source's clock, one tick a message.
		var lo, hi, n int
		s.DB.QueryRow(`SELECT MIN(tick), MAX(tick), COUNT(DISTINCT tick) FROM heard WHERE source='mail' AND id > ?`, held).Scan(&lo, &hi, &n)
		if lo != held+1 || hi != held+perDay || n != perDay {
			t.Fatalf("ticks %d..%d (%d distinct) after %d rows, want %d..%d", lo, hi, n, held, held+1, held+perDay)
		}
		per[held] = got
		s.Close()
	}
	for pass, what := range []string{"a landing", "a repeat"} {
		flat(t, what, per[perDay][pass], per[year][pass], perDay, year)
	}
}

// heardLine lands one mail line through the underlay as a feed's landing does, then the
// same line n-1 times more, each copy written as the underlay wrote the first: its
// fragment, and its words in whichever of the store's word indexes holds them. It
// returns the first line's heard row and fragment.
func heardLine(t *testing.T, s *store.Store, g *grammar.G, n int) (row, frag int64) {
	t.Helper()
	u := &underlay.U{S: s, G: g, P: core.Defaults}
	r := underlay.Row{Source: "mail", Lines: []underlay.Line{{Speaker: "Dale <dale@quarry.example>", At: "2025-12-01T00:00:00Z", Text: "Can I bring the gravel Wednesday?"}}}
	row, err := s.AddHeard(ctx, store.HeardRow{Source: "mail", At: "2025-12-01T00:00:00Z", End: "2025-12-01T00:00:00Z", Bytes: r.Bytes(), Ext: "INBOX/1/1", Landed: "2025-12-01T00:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	if err := u.Index(ctx, row); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow(`SELECT id FROM fragments WHERE heard=?`, row).Scan(&frag); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 2 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO fragments(heard, part, start, stop, tokens, writer, kind) SELECT f.heard, f.part, f.start, f.stop, f.tokens, f.writer, f.kind FROM fragments f, i WHERE f.id=?`, n, frag); err != nil {
		t.Fatal(err)
	}
	for _, index := range []string{"fragment_symbols", "heard_symbols"} {
		var has int
		s.DB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, index).Scan(&has)
		if has == 0 {
			continue
		}
		if _, err := s.DB.Exec(`INSERT INTO `+index+`(fragment, symbol) SELECT c.id, w.symbol FROM fragments c JOIN `+index+` w ON w.fragment=? WHERE c.heard=? AND c.id<>?`, frag, row, frag); err != nil {
			t.Fatal(err)
		}
	}
	return row, frag
}

// D10: the lamp reads the same few pages however many lines of the thread hold the cue's
// word. One heard line holds it, landed before the thread's lines that hold it too (a
// thousand on one store, a million on the other, written as the grammar's index writes
// them). A lamp that finds the newest heard lines holding a word by sorting, or walking
// past, every line holding it grows with the thread.
func TestLampFlat(t *testing.T) {
	per := map[int]float64{}
	var apart []string
	for _, n := range []int{small, big} {
		s, g := open(t, t.TempDir())
		_, frag := heardLine(t, s, g, 1)
		sym, ok := g.Terminal("gravel")
		if !ok {
			t.Fatal("the heard line's words are not in the grammar")
		}
		if _, err := s.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO fragments(turn, part, start, stop, tokens, writer, kind) SELECT x, 0, 0, 33, 6, 'owner', 'line' FROM i`, n); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB.Exec(`INSERT INTO fragment_symbols(fragment, symbol) SELECT id, ? FROM fragments WHERE turn IS NOT NULL`, sym); err != nil {
			t.Fatal(err)
		}
		u := &underlay.U{S: s, G: g, P: core.Defaults, Info: func(context.Context, int64) float64 { return 0 }}
		before := pagesRead(t, s)
		u.Lit(ctx, []byte("the gravel"))
		per[n] = float64(pagesRead(t, s) - before)
		// The heard line's words are indexed apart from the thread's, and the store refuses
		// them in the thread's index.
		var heard, thread int
		s.DB.QueryRow(`SELECT COUNT(*) FROM heard_symbols WHERE fragment=? AND symbol=?`, frag, sym).Scan(&heard)
		s.DB.QueryRow(`SELECT COUNT(*) FROM fragment_symbols WHERE fragment=?`, frag).Scan(&thread)
		_, err := s.DB.Exec(`INSERT OR IGNORE INTO fragment_symbols(fragment, symbol) VALUES(?,?)`, frag, sym)
		if heard != 1 || thread != 0 || err == nil {
			apart = append(apart, fmt.Sprintf("at %d: %d of its words in heard_symbols, %d in fragment_symbols, a heard word written to fragment_symbols: %v", n, heard, thread, err))
		}
		s.Close()
	}
	flat(t, "the lamp", per[small], per[big], small, big)
	if len(apart) > 0 {
		t.Errorf("the heard line's words are not indexed apart from the thread's: %v", apart)
	}
}

// D10: a turn reads the same few pages however many heard lines hold its words. A day's
// mail and a year's hold the owner's line word for word; the owner said it once before
// the mail landed and says it again after. A turn whose reads of the thread (the cover,
// the lamp, what followed) walk past every heard line holding a word grows with the mail.
func TestThreadFlat(t *testing.T) {
	const line = "Can I bring the gravel Wednesday?"
	per := map[int]float64{}
	for _, n := range []int{perDay, year} {
		k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
		k.Say(line)
		heardLine(t, k.S, k.G, n)
		before := pagesRead(t, k.S)
		k.Say(line)
		per[n] = float64(pagesRead(t, k.S) - before)
		// The cover reached the earlier line past the mail: the repeat's parent is it.
		var parent, first int64
		k.S.DB.QueryRow(`SELECT COALESCE(parent, 0) FROM fragments WHERE writer='owner' ORDER BY id DESC LIMIT 1`).Scan(&parent)
		k.S.DB.QueryRow(`SELECT id FROM fragments WHERE writer='owner' ORDER BY id LIMIT 1`).Scan(&first)
		if parent == 0 || parent != first {
			t.Errorf("at %d heard lines the owner's line covers fragment %d, want the earlier line %d", n, parent, first)
		}
	}
	flat(t, "a turn", per[perDay], per[year], perDay, year)
}

// okRun is a call that succeeds.
type okRun struct{}

func (okRun) Def() models.Tool {
	return models.Tool{Name: "run", Description: "run", Schema: tools.Schema(nil, map[string][2]string{"command": {"string", "command"}})}
}
func (okRun) Class(json.RawMessage) tools.Class { return tools.Read }
func (okRun) ReachesOut(json.RawMessage) bool   { return false }
func (okRun) Run(context.Context, json.RawMessage) (tools.Result, error) {
	return tools.Result{Reading: []byte("ok")}, nil
}

// D11: a turn whose call succeeds reads the same pages however many redlines were ever
// opened and closed, and inbounds queued and taken, before it (a thousand of each on one
// store, a million on the other, one per turn of TP-T16's stores). A turn that finds
// what is still open (the redlines a success may close, the inbound the loop takes next)
// by scanning every row ever written grows with them.
func TestOpenFlat(t *testing.T) {
	per := map[int]float64{}
	for _, n := range []int{small, big} {
		k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
			{Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "run", Input: json.RawMessage(`{"command":"date"}`)}}}},
			{Match: `ok`, Reply: &model.Reply{Text: "It is late."}},
		}}, okRun{})
		if _, err := k.S.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO loops(kind, step, text, opened_turn, closed_turn, call_turn, call_id)
SELECT 'redline', 'run systemctl', 'run {"command":"systemctl restart nginx"} → Failed to restart nginx.service: Access denied', x, x+1, x, printf('toolu_%d', x) FROM i`, n); err != nil {
			t.Fatal(err)
		}
		if _, err := k.S.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO inbounds(kind, body, at, done)
SELECT 'readings', printf('{"turn":%d,"readings":[{"id":"toolu_%d","exit":"0","text":"Wed Dec  2 01:00:00 UTC 2026"}]}', x, x), '2026-11-27T15:00:00Z', 1 FROM i`, n); err != nil {
			t.Fatal(err)
		}
		before := pagesRead(t, k.S)
		k.Say("what time is it")
		per[n] = float64(pagesRead(t, k.S) - before)
		if k.Turns() != 2 {
			t.Fatalf("%d turns, want the call's and the reply's", k.Turns())
		}
	}
	flat(t, "a turn with a success", per[small], per[big], small, big)
}
