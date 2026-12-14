package feeds_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mau.fi/mautrix-gmessages/pkg/libgm"

	"plebian/server/config"
	"plebian/server/feeds"
	"plebian/server/watch"
	"plebian/tests/fixtures/texts"
)

// gm is the texts feed on libgm against the fake Google Messages.
type gm struct {
	e    *env
	fake *texts.GM
	url  string
	link *feeds.Messages
	feed *feeds.Texts

	mu    sync.Mutex
	asked []string // the questions the feed raised
}

// newFeed is the texts feed on link, its silence watch raising questions into g.asked.
func (g *gm) newFeed() *feeds.Texts {
	f := &feeds.Texts{L: g.e.l, Link: g.link, Usual: hour, Watch: &watch.Watch{S: g.e.s, Clock: g.e.clock, Feed: "texts",
		Ask: func(_ context.Context, q string) error {
			g.mu.Lock()
			g.asked = append(g.asked, q)
			g.mu.Unlock()
			return nil
		}}}
	g.link.Changed = f.Kick
	return f
}

// questions is what the feed has asked so far.
func (g *gm) questions() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.asked)
}

func newGM(t *testing.T) *gm {
	e := newEnv(t)
	g := &gm{e: e, fake: texts.New("owner@example.com")}
	srv := httptest.NewServer(g.fake.Handler())
	t.Cleanup(srv.Close)
	life, cancel := context.WithCancel(ctx) // ends a pairing still waiting, before the server closes
	t.Cleanup(cancel)
	g.url = srv.URL
	g.link = &feeds.Messages{Secrets: e.sec, Source: srv.URL, Life: life}
	g.feed = g.newFeed()
	return g
}

func (g *gm) control(t *testing.T, path string, in, out any) {
	t.Helper()
	b, _ := json.Marshal(in)
	resp, err := http.Post(g.url+path, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(resp.Body).Decode(out)
	}
}

func (g *gm) state(t *testing.T) (s struct {
	Paired    bool
	Pairing   bool
	Emoji     string
	Refreshes int
	Holding   int
	Reads     int
	Lists     int
	Failed    int
	ListsHeld int `json:"lists_held"`
	Listeners int
}) {
	resp, err := http.Get(g.url + "/control/state")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	json.NewDecoder(resp.Body).Decode(&s)
	return s
}

func until(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("waited %s: %s", d, what)
}

// pair signs in elsewhere (the cookies), starts the pairing and taps on the phone the
// emoji the phone derived; it returns the emoji the link showed.
func (g *gm) pair(t *testing.T) string {
	t.Helper()
	var cookies map[string]string
	g.control(t, "/control/cookies", nil, &cookies)
	emoji, err := g.feed.Connect(ctx, cookies)
	if err != nil {
		t.Fatal(err)
	}
	until(t, 20*time.Second, "the phone to derive its emoji", func() bool { return g.state(t).Emoji != "" })
	var tap struct{ Paired bool }
	g.control(t, "/control/phone_tap", map[string]string{"emoji": g.state(t).Emoji}, &tap)
	if !tap.Paired {
		t.Fatal("the phone refused its own emoji")
	}
	until(t, 10*time.Second, "the link to save its pairing", func() bool { p, _ := g.link.Paired(ctx); return p })
	return emoji
}

// run runs the feed; stop ends it and returns once its Run has.
func (g *gm) run(t *testing.T) (stop func()) {
	c, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	f := g.feed
	go func() { f.Run(c); close(done) }()
	stop = func() { cancel(); <-done }
	t.Cleanup(stop)
	return stop
}

// restart is the server starting again: a new link and feed on the same secrets and
// store, running.
func (g *gm) restart(t *testing.T) {
	g.link = &feeds.Messages{Secrets: &config.Secrets{Path: g.e.sec.Path}, Source: g.url, Life: ctx}
	g.feed = g.newFeed()
	g.run(t)
}

// mark is the texts cursor: the phone's stamp the link's last read-back covered ("" before
// the first).
func mark(t *testing.T, g *gm) (c string) {
	g.e.s.DB.QueryRow(`SELECT cursor FROM feeds WHERE feed='texts'`).Scan(&c)
	return c
}

// stamp is a phone's stamp as the texts cursor holds it.
func stamp(m texts.Message) string { return time.UnixMilli(m.TsMs).UTC().Format(time.RFC3339Nano) }

// landings counts every text row, those an edit covers included: a text that landed
// twice counts twice.
func landings(t *testing.T, g *gm) (n int) {
	if err := g.e.s.DB.QueryRow(`SELECT COUNT(*) FROM heard WHERE source='text'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// D4: the link pairs only on the phone's confirmation of the emoji the handshake
// derived, and the emoji the card shows is that one.
func TestTextsPairOnShownEmoji(t *testing.T) {
	g := newGM(t)
	// Every status the card moves through is one of its words (api-door.md): no fixed
	// word stands for a pairing still reaching the phone.
	var mu sync.Mutex
	var seen []string
	g.link.Changed = func() {
		mu.Lock()
		seen = append(seen, g.feed.Status(ctx))
		mu.Unlock()
	}
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		if slices.Contains(seen, "pairing") {
			t.Errorf("the card moved through %q", seen)
		}
	})
	var cookies map[string]string
	g.control(t, "/control/cookies", nil, &cookies)
	if st := g.feed.Status(ctx); st != "not connected" {
		t.Fatalf("status before pairing %q", st)
	}
	emoji, err := g.feed.Connect(ctx, cookies)
	if err != nil {
		t.Fatal(err)
	}
	until(t, 20*time.Second, "the phone to derive its emoji", func() bool { return g.state(t).Emoji != "" })
	if phone := g.state(t).Emoji; emoji != phone {
		t.Fatalf("the link shows %q; the phone offers %q", emoji, phone)
	}
	if c := g.feed.Card(ctx); c["status"] != "emoji" || c["emoji"] != emoji {
		t.Fatalf("card while waiting for the tap %v", c)
	}
	if p, _ := g.link.Paired(ctx); p {
		t.Fatal("paired before the owner tapped")
	}
	var tap struct{ Paired bool }
	g.control(t, "/control/phone_tap", map[string]string{"emoji": emoji}, &tap)
	until(t, 10*time.Second, "the pairing to be saved", func() bool { p, _ := g.link.Paired(ctx); return p })
	if !tap.Paired || g.feed.Status(ctx) != "connected" {
		t.Fatalf("tapped %v; status %q", tap.Paired, g.feed.Status(ctx))
	}

	// A wrong tap pairs nothing and says so.
	h := newGM(t)
	h.control(t, "/control/cookies", nil, &cookies)
	if emoji, err = h.feed.Connect(ctx, cookies); err != nil {
		t.Fatal(err)
	}
	until(t, 20*time.Second, "the phone to derive its emoji", func() bool { return h.state(t).Emoji != "" })
	wrong := "🦄"
	if wrong == emoji {
		wrong = "🐼"
	}
	h.control(t, "/control/phone_tap", map[string]string{"emoji": wrong}, &tap)
	until(t, 10*time.Second, "the refusal", func() bool { return h.feed.Status(ctx) == "user chose incorrect emoji on phone" })
	if p, _ := h.link.Paired(ctx); p || tap.Paired {
		t.Fatal("a wrong emoji paired the link")
	}
}

// Texts land as received, at the phone's stamp, under the sender's contact name; a
// text the phone holds while offline lands when it comes back; the owner's own text, sent
// from the phone, does not land (the phone pushes it before the next one, which does).
func TestTextsLand(t *testing.T) {
	g := newGM(t)
	g.pair(t)
	g.run(t)
	at := time.Date(2026, 12, 3, 12, 55, 0, 0, time.UTC)
	g.fake.Inject(texts.Message{ConversationID: "c-dale", MessageID: "m1", Sender: "+15550104", Name: "Dale", Text: "running late, there by 10", TsMs: at.UnixMilli()})
	until(t, 30*time.Second, "the text to land", func() bool { return len(rows(t, g.e.s, "text")) == 1 })
	r := rows(t, g.e.s, "text")[0]
	if r.ext != "c-dale/m1" || r.at != "2026-12-03T12:55:00Z" || !bytes.Contains(r.b, []byte("running late, there by 10")) || !bytes.Contains(r.b, []byte("Dale")) {
		t.Fatalf("row %s at %s: %q", r.ext, r.at, r.b)
	}
	g.control(t, "/control/phone", map[string]bool{"online": false}, nil)
	g.fake.Inject(texts.Message{ConversationID: "c-ana", MessageID: "m2", Sender: "+15550199", Text: "jars by Sunday", TsMs: at.Add(time.Minute).UnixMilli()})
	time.Sleep(2 * time.Second)
	if n := len(rows(t, g.e.s, "text")); n != 1 {
		t.Fatalf("%d texts landed while the phone was offline", n)
	}
	g.control(t, "/control/phone", map[string]bool{"online": true}, nil)
	until(t, 30*time.Second, "the held text to land", func() bool { return len(rows(t, g.e.s, "text")) == 2 })
	if r := rows(t, g.e.s, "text")[1]; !bytes.Contains(r.b, []byte("+15550199")) {
		t.Fatalf("a sender with no contact name lands under the number: %q", r.b)
	}
	g.fake.Inject(texts.Message{ConversationID: "c-dale", MessageID: "o1", Sender: "+15550104", Text: "no rush", TsMs: at.Add(2 * time.Minute).UnixMilli(), Own: true})
	g.fake.Inject(texts.Message{ConversationID: "c-ana", MessageID: "m3", Sender: "+15550199", Text: "and the lids", TsMs: at.Add(3 * time.Minute).UnixMilli()})
	until(t, 30*time.Second, "the text after the owner's own", func() bool { return len(rows(t, g.e.s, "text")) >= 3 })
	if n := len(rows(t, g.e.s, "text")); n != 3 {
		t.Fatalf("the owner's own text landed as heard (%d rows)", n)
	}
}

// D5: a refreshed session token is kept, so the link connects again after a restart.
// D18: the stopped link refreshes nothing on its way down, so the token it saved last is
// the one Google holds (libgm's long poll ends by Disconnect, not by the stream's
// context; CI server run 46741707998).
func TestTextsRefreshKept(t *testing.T) {
	g := newGM(t)
	g.control(t, "/control/token_ttl", map[string]int64{"seconds": 1800}, nil) // inside libgm's one-hour refresh margin
	g.pair(t)
	stop := g.run(t)
	until(t, 30*time.Second, "a token refresh", func() bool { return g.state(t).Refreshes > 0 })
	g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "a", Sender: "+15550100", Text: "first"})
	until(t, 30*time.Second, "the first text", func() bool { return len(rows(t, g.e.s, "text")) == 1 })
	// The text after the restart is read back from the cursor, which the link's first
	// read-back sets some milliseconds after the first text lands; a link stopped between
	// the two reads back nothing (G170).
	until(t, 30*time.Second, "the link's first read-back", func() bool { return mark(t, g) != "" })
	refreshes := g.state(t).Refreshes
	stop()
	if n := g.state(t).Refreshes - refreshes; n != 0 {
		t.Fatalf("the stopped link refreshed its token %d times on its way down", n)
	}
	g.restart(t)
	g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "b", Sender: "+15550100", Text: "second"})
	until(t, 30*time.Second, "the text after the restart", func() bool { return len(rows(t, g.e.s, "text")) == 2 })
	if st := g.feed.Status(ctx); !strings.HasPrefix(st, "last landing") {
		t.Fatalf("status after the restart %q", st)
	}
}

// D18: a refresh libgm has in flight when the link stops is saved all the same, so the
// restarted link presents the token Google holds.
func TestTextsRefreshInFlight(t *testing.T) {
	g := newGM(t)
	g.control(t, "/control/token_ttl", map[string]int64{"seconds": 1800}, nil) // inside libgm's one-hour margin: it refreshes each time its long poll ends
	g.pair(t)
	stop := g.run(t)
	g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "a", Sender: "+15550100", Text: "first"})
	until(t, 30*time.Second, "the first text", func() bool { return len(rows(t, g.e.s, "text")) == 1 })
	until(t, 30*time.Second, "the link's first read-back", func() bool { return mark(t, g) != "" }) // as in TestTextsRefreshKept
	g.control(t, "/control/refresh", map[string]bool{"hold": true}, nil)
	t.Cleanup(func() { g.control(t, "/control/refresh", map[string]bool{"hold": false}, nil) })
	g.control(t, "/control/poll", map[string]int{"status": 503}, nil) // Google ends the long poll; libgm refreshes before it opens the next
	until(t, 30*time.Second, "libgm's refresh to reach Google", func() bool { return g.state(t).Holding == 1 })
	g.control(t, "/control/poll", map[string]int{"status": 0}, nil)
	stop()
	saved := g.e.sec.Get("texts")
	g.control(t, "/control/refresh", map[string]bool{"hold": false}, nil)
	until(t, 30*time.Second, "the token refreshed after the stop to be saved", func() bool { return g.e.sec.Get("texts") != saved })
	g.restart(t)
	g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "b", Sender: "+15550100", Text: "second"})
	until(t, 30*time.Second, "the text after the restart", func() bool { return len(rows(t, g.e.s, "text")) == 2 })
}

// D19, D20: texts that reach the phone while the link is down (the server restarting)
// land once each when it is back: read back from the phone when Google does not push
// them again, and once still when Google does and the link also reads them back. A later
// BROWSER_ACTIVE reads back only what is newer than the last read-back covered.
func TestTextsRestartCatchUp(t *testing.T) {
	for _, redeliver := range []bool{false, true} {
		g := newGM(t)
		g.control(t, "/control/redeliver", map[string]bool{"on": redeliver}, nil)
		g.pair(t)
		stop := g.run(t)
		g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "a", Sender: "+15550100", Name: "Dale", Text: "first"})
		until(t, 30*time.Second, "the first text", func() bool { return len(rows(t, g.e.s, "text")) == 1 })
		until(t, 30*time.Second, "the link's first read-back", func() bool { return mark(t, g) != "" })
		stop()
		until(t, 30*time.Second, "Google to see the link's stream closed", func() bool { return g.state(t).Listeners == 0 })
		reads := g.state(t).Reads
		g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "b", Sender: "+15550100", Text: "on the way"})
		g.fake.Inject(texts.Message{ConversationID: "c2", MessageID: "c", Sender: "+15550101", Text: "jars by Sunday"})
		g.restart(t)
		until(t, 30*time.Second, fmt.Sprintf("redeliver %v: the texts sent while the link was down", redeliver), func() bool { return len(rows(t, g.e.s, "text")) == 3 })
		// Both conversations read back, then a text the open stream carries: it lands after
		// the read-back has handed over everything it read.
		until(t, 30*time.Second, fmt.Sprintf("redeliver %v: the link to read both conversations back", redeliver), func() bool { return g.state(t).Reads >= reads+2 })
		d := g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "d", Sender: "+15550100", Text: "here"})
		until(t, 30*time.Second, fmt.Sprintf("redeliver %v: the text after the read-back", redeliver), func() bool { return len(rows(t, g.e.s, "text")) == 4 })
		// The phone makes the session the active one again (libgm asked for its updates
		// after a gap): the read-back covers d, pushed since the last one.
		g.control(t, "/control/browser_active", nil, nil)
		until(t, 30*time.Second, fmt.Sprintf("redeliver %v: the read-back to cover the pushed text", redeliver), func() bool { return mark(t, g) == stamp(d) })
		// Two texts the open stream carries: e stamped before that mark, f after it, each in
		// a conversation of its own. The next read-back reads back f's conversation alone,
		// never e's nor any other the last one covered; it has run once the mark is f's.
		reads = g.state(t).Reads
		g.fake.Inject(texts.Message{ConversationID: "c3", MessageID: "e", Sender: "+15550102", Text: "the jars", TsMs: d.TsMs - 1})
		f := g.fake.Inject(texts.Message{ConversationID: "c4", MessageID: "f", Sender: "+15550103", Text: "lids too"})
		until(t, 30*time.Second, fmt.Sprintf("redeliver %v: the texts after the read-back", redeliver), func() bool { return len(rows(t, g.e.s, "text")) == 6 })
		g.control(t, "/control/browser_active", nil, nil)
		until(t, 30*time.Second, fmt.Sprintf("redeliver %v: the read-back to cover f", redeliver), func() bool { return mark(t, g) == stamp(f) })
		if n := g.state(t).Reads - reads; n != 1 {
			t.Fatalf("redeliver %v: a BROWSER_ACTIVE with one conversation newer than its mark read %d conversations back", redeliver, n)
		}
		if n := landings(t, g); n != 6 {
			t.Fatalf("redeliver %v: 6 texts landed %d times", redeliver, n)
		}
		for _, r := range rows(t, g.e.s, "text") {
			if r.ext == "c1/b" && !bytes.Contains(r.b, []byte("Dale")) {
				t.Fatalf("redeliver %v: a text read back lands under %q", redeliver, r.b)
			}
		}
	}
}

// D19: before any text lands, a read-back starts where the link's first read-back left
// the phone's own stamps, never at the server's clock: a text the phone stamps behind
// the server's clock (a box whose clock runs ahead, or a phone's behind) that arrives
// while the link is down still lands.
func TestTextsRestartBeforeAnyText(t *testing.T) {
	g := newGM(t)
	g.control(t, "/control/redeliver", map[string]bool{"on": false}, nil)
	g.pair(t)
	stop := g.run(t)
	// The phone answered the first read-back, so the link's session was the active one: a
	// text after the stop is pushed to that closed session and never handed on.
	until(t, 30*time.Second, "the link's first read-back", func() bool { return g.state(t).Lists > 0 && mark(t, g) != "" })
	stop()
	until(t, 30*time.Second, "Google to see the link's stream closed", func() bool { return g.state(t).Listeners == 0 })
	g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "a", Sender: "+15550100", Text: "first", TsMs: g.e.clock.Now().Add(-time.Hour).UnixMilli()})
	g.restart(t)
	until(t, 30*time.Second, "a text sent while the link was down, before any text landed", func() bool { return len(rows(t, g.e.s, "text")) == 1 })
}

// D23: a read-back that fails leaves the stream up and the cursor where it was, as the
// bridge's (handlegmessages.go: go syncMissedEvents): a text pushed meanwhile lands at once,
// never after the feed's retry (the owner's usual time to answer; the fake clock
// stands still), whether the phone answers the read-back with what the link cannot read or
// never answers it (libgm gives up after 60 s); the next BROWSER_ACTIVE reads back from
// the same cursor and lands the text the failed one missed.
func TestTextsReadBackFails(t *testing.T) {
	for _, silent := range []bool{false, true} {
		t.Run(fmt.Sprintf("silent=%v", silent), func(t *testing.T) { readBackFails(t, silent) })
	}
}

func readBackFails(t *testing.T, silent bool) {
	g := newGM(t)
	g.control(t, "/control/redeliver", map[string]bool{"on": false}, nil)
	g.pair(t)
	stop := g.run(t)
	g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "a", Sender: "+15550100", Text: "first"})
	until(t, 30*time.Second, "the first text", func() bool { return len(rows(t, g.e.s, "text")) == 1 })
	until(t, 30*time.Second, "the link's first read-back", func() bool { return mark(t, g) != "" })
	stop()
	until(t, 30*time.Second, "Google to see the link's stream closed", func() bool { return g.state(t).Listeners == 0 })
	g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "b", Sender: "+15550100", Text: "missed"})
	g.control(t, "/control/fail_lists", map[string]any{"count": 1, "silent": silent}, nil)
	before := mark(t, g)
	g.restart(t)
	until(t, 30*time.Second, fmt.Sprintf("silent %v: the phone to fail the read-back", silent), func() bool { return g.state(t).Failed == 1 })
	c := g.fake.Inject(texts.Message{ConversationID: "c2", MessageID: "c", Sender: "+15550101", Text: "pushed"})
	until(t, 30*time.Second, fmt.Sprintf("silent %v: a text pushed while the read-back failed", silent), landed(t, g, "c2/c"))
	if m := mark(t, g); m != before || landed(t, g, "c1/b")() {
		t.Fatalf("silent %v: the failed read-back moved the cursor from %s to %s or landed what it missed", silent, before, m)
	}
	g.control(t, "/control/browser_active", nil, nil)
	until(t, 30*time.Second, fmt.Sprintf("silent %v: the next BROWSER_ACTIVE to land what the failed read-back missed", silent), landed(t, g, "c1/b"))
	until(t, 30*time.Second, fmt.Sprintf("silent %v: the cursor to move past the pushed text", silent), func() bool { return mark(t, g) == stamp(c) })
}

// landed is whether the text keyed ext (conversation/message) has landed.
func landed(t *testing.T, g *gm, ext string) func() bool {
	return func() bool {
		for _, r := range rows(t, g.e.s, "text") {
			if r.ext == ext {
				return true
			}
		}
		return false
	}
}

// D27: read-backs may overlap, and the cursor only moves on. The phone answers one
// read-back late, listing the conversations as they stood when it was asked (c2 newest,
// at x); a later read-back meanwhile covers y. The late one then reads back a text Google
// never pushed (z, in c2) and leaves the cursor at y, where the later one put it.
func TestTextsReadBackOverlap(t *testing.T) {
	g := newGM(t)
	g.pair(t)
	g.run(t)
	g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "a", Sender: "+15550100", Text: "first"})
	until(t, 30*time.Second, "the first text", landed(t, g, "c1/a"))
	until(t, 30*time.Second, "the link's first read-back", func() bool { return mark(t, g) != "" })
	x := g.fake.Inject(texts.Message{ConversationID: "c2", MessageID: "x", Sender: "+15550101", Text: "on the way"})
	until(t, 30*time.Second, "x", landed(t, g, "c2/x"))
	g.control(t, "/control/hold_lists", map[string]int{"count": 1}, nil)
	g.control(t, "/control/browser_active", nil, nil)
	until(t, 30*time.Second, "the phone to hold its answer to a read-back", func() bool { return g.state(t).ListsHeld == 1 })
	y := g.fake.Inject(texts.Message{ConversationID: "c3", MessageID: "y", Sender: "+15550102", Text: "jars by Sunday"})
	until(t, 30*time.Second, "y", landed(t, g, "c3/y"))
	g.control(t, "/control/browser_active", nil, nil)
	until(t, 30*time.Second, "a later read-back to cover y", func() bool { return mark(t, g) == stamp(y) })
	g.fake.Inject(texts.Message{ConversationID: "c2", MessageID: "z", Sender: "+15550101", Text: "lids too", TsMs: y.TsMs - 1, Quiet: true})
	g.control(t, "/control/hold_lists", map[string]int{"count": 0}, nil)
	until(t, 30*time.Second, "the late read-back to land the text Google never pushed", landed(t, g, "c2/z"))
	// A text pushed now lands in a later turn of the stream's loop than the late read-back's.
	g.fake.Inject(texts.Message{ConversationID: "c4", MessageID: "w", Sender: "+15550103", Text: "here"})
	until(t, 30*time.Second, "w", landed(t, g, "c4/w"))
	if m := mark(t, g); m != stamp(y) {
		t.Fatalf("the late read-back, which covered %s, moved the cursor from %s to %s", stamp(x), stamp(y), m)
	}
}

// D6: texts that reach the long poll together all land (libgm parses one payload per
// read; the link re-frames the stream so a burst never merges into one).
func TestTextsBurst(t *testing.T) {
	g := newGM(t)
	g.pair(t)
	g.run(t)
	g.fake.Inject(texts.Message{ConversationID: "c0", MessageID: "warm", Sender: "+15550100", Text: "first"})
	until(t, 30*time.Second, "the first text", func() bool { return len(rows(t, g.e.s, "text")) == 1 })
	const n = 300
	for i := 0; i < n; i++ {
		g.fake.Inject(texts.Message{ConversationID: fmt.Sprintf("c%d", i%7), MessageID: fmt.Sprintf("m%d", i), Sender: fmt.Sprintf("+1555010%d", i%10), Text: fmt.Sprintf("line %d", i)})
	}
	until(t, 90*time.Second, fmt.Sprintf("%d texts to land", n+1), func() bool { return len(rows(t, g.e.s, "text")) == n+1 })
}

// saved is the link's saved session as the secrets file holds it.
func (g *gm) saved(t *testing.T) (s struct {
	Cookies     map[string]string `json:"cookies"`
	DestPhoneID uint64            `json:"dest_phone_id"`
	PairingID   string            `json:"pairing_id"`
}) {
	t.Helper()
	json.Unmarshal([]byte(g.e.sec.Get("texts")), &s)
	return s
}

// landOne lands a text through the running feed.
func (g *gm) landOne(t *testing.T, id string) {
	t.Helper()
	g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: id, Sender: "+15550100", Text: "text " + id})
	until(t, 30*time.Second, "text "+id+" to land", landed(t, g, "c1/"+id))
}

// quiet is the feed left to itself: the feed's retry (the owner's usual time to answer,
// an hour here) passed twice on its clock, and time for whatever it does then.
func (g *gm) quiet() {
	for range 2 {
		g.e.clock.Advance(3 * time.Hour)
		time.Sleep(time.Second)
	}
}

// repairEmoji waits for the re-pair's emoji: on the card, and derived by the phone.
func (g *gm) repairEmoji(t *testing.T) string {
	t.Helper()
	var emoji string
	until(t, 30*time.Second, "the re-pair's emoji on the card and the phone", func() bool {
		c := g.feed.Card(ctx)
		emoji, _ = c["emoji"].(string)
		return c["status"] == "emoji" && emoji != "" && g.state(t).Emoji == emoji
	})
	return emoji
}

// D34, D35: Google ending the pairing (the account signs Messages out on the phone) while
// the cookies still hold: the link pairs again from the saved cookies and the same phone,
// with no paste, raising the emoji once as a question; the owner taps it and texts land
// again.
func TestTextsRepairFromSavedCookies(t *testing.T) {
	g := newGM(t)
	g.pair(t)
	g.run(t)
	g.landOne(t, "a")
	before := g.saved(t)
	g.control(t, "/control/sign_out", nil, nil)
	emoji := g.repairEmoji(t)
	if q := g.questions(); len(q) != 1 || !strings.Contains(q[0], emoji) {
		t.Fatalf("the re-pair raised %q; want one question carrying %s", q, emoji)
	}
	var tap struct{ Paired bool }
	g.control(t, "/control/phone_tap", map[string]string{"emoji": emoji}, &tap)
	until(t, 30*time.Second, "the re-pair to be saved", func() bool { p, _ := g.link.Paired(ctx); return p })
	g.landOne(t, "b")
	after := g.saved(t)
	if !tap.Paired || after.DestPhoneID == 0 || after.DestPhoneID != before.DestPhoneID || after.PairingID == before.PairingID || len(after.Cookies) == 0 {
		t.Fatalf("tapped %v; phone %d then %d, pairing %s then %s, %d cookies", tap.Paired, before.DestPhoneID, after.DestPhoneID, before.PairingID, after.PairingID, len(after.Cookies))
	}
	if q := g.questions(); len(q) != 1 {
		t.Fatalf("questions after the re-pair %q", q)
	}
}

// D35: the re-pair targets the phone the link was paired with (libgm's CopyForRepair keeps
// its id): once that phone is gone from the account (replaced by another), the re-pair is
// refused with the library's reason, never paired with another phone.
func TestTextsRepairKeepsPhone(t *testing.T) {
	g := newGM(t)
	g.pair(t)
	g.run(t)
	g.landOne(t, "a")
	g.control(t, "/control/phone_replaced", nil, nil)
	paired := g.state(t).Emoji // the phone's emoji of the pairing it holds
	g.control(t, "/control/sign_out", nil, nil)
	until(t, 30*time.Second, "the re-pair's refusal", func() bool {
		return g.feed.Status(ctx) == "previously paired phone not found for gaia pairing"
	})
	if s := g.state(t); s.Emoji != paired || g.feed.Status(ctx) != "previously paired phone not found for gaia pairing" {
		t.Fatalf("the re-pair started a pairing with another phone: %+v; card %v", s, g.feed.Card(ctx))
	}
	if q := g.questions(); len(q) != 1 || !strings.Contains(q[0], "previously paired phone not found") {
		t.Fatalf("questions %q; want one naming the refusal", q)
	}
}

// D36: the re-pair's emoji is raised once; a re-pair the phone refuses (a wrong tap) is
// told once and nothing tries again by itself, however long the feed is left.
func TestTextsRepairAsksOnce(t *testing.T) {
	g := newGM(t)
	g.pair(t)
	g.run(t)
	g.landOne(t, "a")
	g.control(t, "/control/sign_out", nil, nil)
	wrong := "🦄"
	if wrong == g.repairEmoji(t) {
		wrong = "🐼"
	}
	g.control(t, "/control/phone_tap", map[string]string{"emoji": wrong}, nil)
	until(t, 30*time.Second, "the refusal on the card", func() bool { return g.feed.Status(ctx) == "user chose incorrect emoji on phone" })
	until(t, 30*time.Second, "the refusal told", func() bool { return len(g.questions()) == 2 })
	g.quiet()
	if q := g.questions(); len(q) != 2 || g.feed.Status(ctx) != "user chose incorrect emoji on phone" {
		t.Fatalf("left alone after a refused re-pair: card %v, questions %q", g.feed.Card(ctx), q)
	}
	if p, _ := g.link.Paired(ctx); p {
		t.Fatal("a refused re-pair left the link paired")
	}
}

// D37: cookies Google refuses (the session they came from ended) put "cookies ended" on
// the card, through a restart, and tell the owner once; nothing tries them again. Whether
// the long poll finds them refused, the stream's start does, or a re-pair does (the account
// signed out everywhere), it is the same. New cookies pasted pair again.
func TestTextsDeadCookiesToldOnce(t *testing.T) {
	for _, how := range []struct {
		path string
		in   any
	}{{"/control/cookies_end", nil}, {"/control/sign_out", map[string]bool{"web": true}}} {
		g := newGM(t)
		g.pair(t)
		stop := g.run(t)
		g.landOne(t, "a")
		g.control(t, how.path, how.in, nil)
		until(t, 30*time.Second, how.path+": the card to read cookies ended", func() bool { return g.feed.Status(ctx) == "cookies ended" })
		until(t, 30*time.Second, how.path+": the owner told", func() bool { return len(g.questions()) == 1 })
		g.quiet()
		stop()
		g.restart(t)
		g.quiet()
		if st := g.feed.Status(ctx); st != "cookies ended" || len(g.questions()) != 1 || len(g.saved(t).Cookies) != 0 {
			t.Fatalf("%s: after a restart the card reads %q; asked %q; %d cookies kept", how.path, st, g.questions(), len(g.saved(t).Cookies))
		}
		g.pair(t)
		g.landOne(t, "b")
	}
}

// D8: Google answering the long poll 401 while its config still names the account (the
// cookies' session signed out where the bridge reads it as GMLoggedOut401) leaves the link
// unpaired: the cookies are dropped, the card reads cookies ended and the owner is told once.
func TestTextsSignedOut(t *testing.T) {
	g := newGM(t)
	g.pair(t)
	g.run(t)
	g.landOne(t, "a")
	g.control(t, "/control/poll", map[string]int{"status": 401}, nil)
	until(t, 30*time.Second, "/control/poll: the card to read cookies ended", func() bool { return g.feed.Status(ctx) == "cookies ended" })
	until(t, 30*time.Second, "/control/poll: the owner told", func() bool { return len(g.questions()) == 1 })
	if p, _ := g.link.Paired(ctx); p || len(g.saved(t).Cookies) != 0 {
		t.Fatalf("a polling 401 left the link paired (%v) or its cookies (%d)", p, len(g.saved(t).Cookies))
	}
}

// D38: a failed link names its cause on the card in the library's own words: cookies the
// sign-in refuses, an account with no phone to pair, another Messages for web session
// taking the link's place, the long poll refused.
func TestTextsFailureReasonOnCard(t *testing.T) {
	g := newGM(t)
	var cookies map[string]string
	g.control(t, "/control/cookies", nil, &cookies)
	stale := maps.Clone(cookies)
	stale["SID"] += "x"
	if _, err := g.feed.Connect(ctx, stale); err == nil {
		t.Fatal("cookies the sign-in refuses paired")
	}
	if st := g.feed.Status(ctx); st != "request had invalid authentication credentials" {
		t.Fatalf("refused cookies: status %q", st)
	}
	g.control(t, "/control/phone", map[string]bool{"pairable": false}, nil)
	if _, err := g.feed.Connect(ctx, cookies); err == nil {
		t.Fatal("an account with no phone to pair paired")
	}
	if st := g.feed.Status(ctx); st != "no devices found for gaia pairing" {
		t.Fatalf("no phone: status %q", st)
	}
	g.control(t, "/control/phone", map[string]bool{"pairable": true}, nil)
	g.pair(t)
	g.run(t)
	g.landOne(t, "a")
	g.control(t, "/control/alert", map[string]string{"type": "BROWSER_INACTIVE"}, nil)
	until(t, 30*time.Second, "the card to name the other session", func() bool { return g.feed.Status(ctx) == "browser inactive" })
	g.control(t, "/control/browser_active", nil, nil)
	until(t, 30*time.Second, "the card to read the last landing again", func() bool { return strings.HasPrefix(g.feed.Status(ctx), "last landing") })
	g.control(t, "/control/poll", map[string]int{"status": 403}, nil)
	until(t, 30*time.Second, "the card to name the refused long poll", func() bool { return g.feed.Status(ctx) == "http 403 while polling" })
}

// postSetup posts body to the Texts row (POST /v1/setup/texts) and returns the answer.
func (g *gm) postSetup(t *testing.T, body string) (int, string) {
	t.Helper()
	r := httptest.NewRequest("POST", "/v1/setup/texts", strings.NewReader(body))
	r.SetPathValue("card", "texts")
	w := httptest.NewRecorder()
	(&feeds.Setup{Texts: g.feed}).Handle(w, r)
	return w.Code, strings.TrimSpace(w.Body.String())
}

// tapShown taps on the phone the emoji the card shows, once the phone has derived it.
func (g *gm) tapShown(t *testing.T, emoji string) {
	t.Helper()
	until(t, 30*time.Second, "the phone to derive "+emoji, func() bool { return g.state(t).Emoji == emoji })
	var tap struct{ Paired bool }
	g.control(t, "/control/phone_tap", map[string]string{"emoji": emoji}, &tap)
	if !tap.Paired {
		t.Fatalf("the phone refused %s", emoji)
	}
}

// refusedOnce lets the re-pair's emoji wait out the phone's tap (the owner asleep) and
// waits for the refusal, told as the n-th question.
func (g *gm) refusedOnce(t *testing.T, n int) {
	t.Helper()
	g.control(t, "/control/tap_ttl", map[string]int64{"seconds": 1}, nil)
	defer g.control(t, "/control/tap_ttl", map[string]int64{"seconds": 0}, nil)
	g.repairEmoji(t)
	until(t, 30*time.Second, "the timed-out re-pair told", func() bool { return len(g.questions()) == n })
	q := g.questions()[n-1]
	if st := g.feed.Status(ctx); st == "emoji" || st == "cookies ended" || !strings.Contains(q, st) || !strings.Contains(q, "cookies are kept") {
		t.Fatalf("a timed-out re-pair: card %q, told %q", st, q)
	}
	if s := g.saved(t); len(s.Cookies) != len(feeds.Required) || s.DestPhoneID == 0 {
		t.Fatalf("a timed-out re-pair left %d cookies and phone %d", len(s.Cookies), s.DestPhoneID)
	}
}

// D34: a re-pair that fails while the saved cookies hold (the owner never tapped) leaves
// them usable with no browser: the owner's request (the Texts row sent with no cookies)
// pairs again from them, and so does the server's next start.
func TestTextsRepairAgain(t *testing.T) {
	g := newGM(t)
	g.pair(t)
	stop := g.run(t)
	g.landOne(t, "a")
	g.control(t, "/control/sign_out", nil, nil)
	g.refusedOnce(t, 2)
	code, body := g.postSetup(t, `{"cookies":""}`) // the app's Texts row sent with its field empty
	var r struct{ Emoji string }
	if json.Unmarshal([]byte(body), &r); code != 200 || r.Emoji == "" {
		t.Fatalf("the owner's re-pair: %d %q", code, body)
	}
	g.tapShown(t, r.Emoji)
	g.landOne(t, "b")

	g.control(t, "/control/sign_out", nil, nil)
	g.refusedOnce(t, 4)
	stop()
	g.restart(t)
	emoji := g.repairEmoji(t)
	if q := g.questions(); len(q) != 5 || !strings.Contains(q[4], emoji) {
		t.Fatalf("the re-pair at the start raised %q; want a fifth question carrying %s", q, emoji)
	}
	g.tapShown(t, emoji)
	g.landOne(t, "c")
}

// The feed's own re-pair gives way to a pairing the owner started: the owner's emoji is
// the one that pairs, and the re-pair raises nothing.
func TestTextsRepairYieldsToOwner(t *testing.T) {
	g := newGM(t)
	g.pair(t)
	stop := g.run(t)
	g.landOne(t, "a")
	g.control(t, "/control/sign_out", nil, nil)
	g.repairEmoji(t)
	stop() // the re-pair ends with the feed
	asked := len(g.questions())
	emoji, err := g.feed.Connect(ctx, nil) // the owner asks for a re-pair
	if err != nil {
		t.Fatal(err)
	}
	g.run(t) // starts unpaired with cookies: its own re-pair gives way
	time.Sleep(2 * time.Second)
	g.tapShown(t, emoji)
	g.landOne(t, "b")
	if q := g.questions(); len(q) != asked {
		t.Fatalf("questions after the owner's pairing %q", q[asked:])
	}
}

// A pairing the owner makes while the link streams takes the link over, as bridgev2's
// NewLogin disconnects the existing client first: the stream of the pairing it replaces
// stops before the new one is saved and writes nothing over it after, whether Google then
// ends that old stream's long poll or the server stops.
func TestTextsPairWhileStreaming(t *testing.T) {
	g := newGM(t)
	g.pair(t)
	stop := g.run(t)
	g.landOne(t, "a")
	first := g.saved(t).PairingID
	g.pair(t)
	until(t, 30*time.Second, "the new pairing saved", func() bool { return g.saved(t).PairingID != first })
	second := g.saved(t).PairingID
	g.control(t, "/control/poll", map[string]int{"status": 503}, nil) // Google ends every open long poll
	g.control(t, "/control/poll", map[string]int{"status": 0}, nil)
	g.landOne(t, "b")
	s := g.saved(t)
	if st := g.feed.Status(ctx); s.PairingID != second || len(s.Cookies) != len(feeds.Required) || !strings.HasPrefix(st, "last landing") {
		t.Fatalf("after the old stream's end: pairing %s (first %s, second %s), %d cookies, card %q", s.PairingID, first, second, len(s.Cookies), st)
	}
	stop()
	if s := g.saved(t); s.PairingID != second || len(s.Cookies) != len(feeds.Required) {
		t.Fatalf("after the stop: pairing %s (second %s), %d cookies", s.PairingID, second, len(s.Cookies))
	}
}

// D34: Google ending the pairing at connect (a 404 answering the token's refresh) or by
// the phone's revoke pair event unpairs the link and re-pairs it from the saved cookies.
func TestTextsUnpairedByGoogle(t *testing.T) {
	for _, how := range []string{"/control/revoke", "/control/gone"} {
		t.Run(strings.TrimPrefix(how, "/control/"), func(t *testing.T) {
			g := newGM(t)
			g.control(t, "/control/token_ttl", map[string]int64{"seconds": 1800}, nil) // inside libgm's refresh margin: each connect refreshes
			g.pair(t)
			stop := g.run(t)
			g.landOne(t, "a")
			if how == "/control/gone" {
				stop()
				g.control(t, how, nil, nil)
				g.restart(t)
			} else {
				g.control(t, how, nil, nil)
			}
			emoji := g.repairEmoji(t)
			g.tapShown(t, emoji)
			g.landOne(t, "b")
			if q := g.questions(); len(q) != 1 || !strings.Contains(q[0], emoji) {
				t.Fatalf("questions %q; want one carrying %s", q, emoji)
			}
		})
	}
}

// A ping that fails once is not shown, as the bridge does: the one libgm raises when the
// session cannot be made the active one at connect (client.go postConnect) is never cleared
// by libgm, and the card would hold it while texts land.
func TestTextsOneFailedPingNotShown(t *testing.T) {
	g := newGM(t)
	g.pair(t)
	g.control(t, "/control/fail_active", map[string]int{"count": 1}, nil)
	g.run(t)
	until(t, 30*time.Second, "Google to fail the session's GET_UPDATES", func() bool {
		var s struct {
			FailedActive int `json:"failed_active"`
		}
		resp, err := http.Get(g.url + "/control/state")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		json.NewDecoder(resp.Body).Decode(&s)
		return s.FailedActive == 1
	})
	time.Sleep(2 * time.Second)
	if st := g.feed.Status(ctx); st != "connected" {
		t.Fatalf("after one failed ping the card reads %q", st)
	}
}

// D33: the texts link holds no send path: no package but the link's imports libgm, and
// the link calls none of libgm's client methods but the ones that pair, connect and read
// (a client method that sends, marks or changes anything on the phone is not called,
// whatever its name).
func TestTextsReadOnly(t *testing.T) {
	reads := []string{"SetEventHandler", "FetchConfig", "StartGaiaPairing", "FinishGaiaPairing", "Connect", "Disconnect",
		"ListConversations", "FetchMessages", "GetConversation"}
	var others []string
	ct := reflect.TypeOf(&libgm.Client{})
	for i := range ct.NumMethod() {
		if n := ct.Method(i).Name; !slices.Contains(reads, n) {
			others = append(others, n)
		}
	}
	if !slices.Contains(others, "SendMessage") {
		t.Fatalf("libgm's client methods %v hold no SendMessage: the check reads the wrong type", others)
	}
	root := "../../server"
	fset := token.NewFileSet()
	var scanned []string // the files that import libgm
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		uses := false
		for _, im := range f.Imports {
			uses = uses || strings.HasPrefix(strings.Trim(im.Path.Value, `"`), "go.mau.fi/mautrix-gmessages")
		}
		if !uses {
			return nil
		}
		scanned = append(scanned, path)
		if filepath.Dir(path) != filepath.Join(root, "feeds") {
			t.Errorf("%s imports the texts library: only the link may", path)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains(others, sel.Sel.Name) {
				t.Errorf("%s: the link uses libgm's %s", fset.Position(sel.Pos()), sel.Sel.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(scanned, filepath.Join(root, "feeds", "messages.go")) {
		t.Fatalf("the check read %q: not the link", scanned)
	}
}

// Pasted cookies missing one the link requires are refused at the boundary, naming it; so
// is a request for a re-pair with no cookies saved, and a body that does not parse. Cookies
// Google refuses are answered in the card's words.
func TestTextsSetupNamesMissingCookies(t *testing.T) {
	g := newGM(t)
	var cookies map[string]string
	g.control(t, "/control/cookies", nil, &cookies)
	osid := cookies["OSID"]
	delete(cookies, "OSID")
	b, _ := json.Marshal(map[string]any{"cookies": cookies})
	if code, body := g.postSetup(t, string(b)); code != http.StatusBadRequest || !strings.Contains(body, "OSID") || g.state(t).Pairing {
		t.Fatalf("cookies without OSID: %d %q; pairing %v", code, body, g.state(t).Pairing)
	}
	if code, body := g.postSetup(t, `{}`); code != http.StatusBadRequest || body != "missing cookies: SID, HSID, OSID, SSID, APISID, SAPISID" {
		t.Fatalf("a re-pair with nothing saved: %d %q", code, body)
	}
	if code, _ := g.postSetup(t, `{"cookies": `); code != http.StatusBadRequest || g.state(t).Pairing {
		t.Fatalf("a body that does not parse: %d", code)
	}
	cookies["OSID"] = osid
	cookies["SID"] += "x"
	b, _ = json.Marshal(map[string]any{"cookies": cookies})
	if code, body := g.postSetup(t, string(b)); code != http.StatusBadRequest || body != g.feed.Status(ctx) {
		t.Fatalf("refused cookies: %d %q; the card reads %q", code, body, g.feed.Status(ctx))
	}
	// So is a re-pair the owner asks for over saved cookies Google has since ended.
	g.pair(t)
	g.control(t, "/control/cookies_end", nil, nil)
	if code, body := g.postSetup(t, `{}`); code != http.StatusBadRequest || body != "cookies ended" || body != g.feed.Status(ctx) {
		t.Fatalf("a re-pair over ended cookies: %d %q; the card reads %q", code, body, g.feed.Status(ctx))
	}
}

// D7: a stream Google ends while the link stays paired is tried again at the feed's own
// pace (half the owner's usual time to answer), never at once and without end: the
// link's own reconnect does not wake the feed.
func TestTextsStreamBackoff(t *testing.T) {
	g := newGM(t)
	g.pair(t) // the pairing's end wakes the feed once
	g.run(t)
	g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "a", Sender: "+15550100", Text: "first"})
	until(t, 30*time.Second, "the first text", func() bool { return len(rows(t, g.e.s, "text")) == 1 })
	connects := func() (n int) { // each connect fetches Messages' config first
		var reqs []struct{ Method, URL string }
		resp, err := http.Get(g.url + "/control/requests")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		json.NewDecoder(resp.Body).Decode(&reqs)
		for _, r := range reqs {
			if r.Method == "GET" && strings.HasPrefix(r.URL, "/web/config") {
				n++
			}
		}
		return n
	}
	before := connects()
	g.control(t, "/control/poll", map[string]int{"status": 403}, nil) // not a sign-out: the link stays paired
	time.Sleep(3 * time.Second)
	// One reconnect at most, on the wake the pairing's end left; the next waits for an
	// hour (Usual is an hour here).
	if n := connects() - before; n > 1 {
		t.Fatalf("the feed connected %d times in 3s after Google ended the stream", n)
	}
	if p, _ := g.link.Paired(ctx); !p {
		t.Fatal("a 403 on the long poll unpaired the link")
	}
}

// Pasted cookies (G015) are read from a JSON object, a Cookie header or a cURL command,
// keeping only the ones the link signs in with.
func TestCookieMap(t *testing.T) {
	for _, in := range []string{
		`{"SID":"a","HSID":"b","NID":"x"}`,
		`"{\"SID\":\"a\",\"HSID\":\"b\"}"`,
		`"SID=a; HSID=b; NID=x"`,
		`"curl 'https://messages.google.com/web/config?x=1' -H 'cookie: SID=a; HSID=b; NID=x'"`,
		`"SID=a; HSID=%62; NID=x"`, // URL-encoded, as some browsers' storage panes show it
		`[{"name":"SID","value":"a","domain":".google.com"},{"name":"HSID","value":"b"},{"name":"NID","value":"x"}]`, // a cookie extension's export
		`"[{\"name\":\"SID\",\"value\":\"a\"},{\"name\":\"HSID\",\"value\":\"b\"}]"`,
	} {
		got := feeds.CookieMap(json.RawMessage(in))
		if len(got) != 2 || got["SID"] != "a" || got["HSID"] != "b" {
			t.Fatalf("%s → %v", in, got)
		}
	}
}
