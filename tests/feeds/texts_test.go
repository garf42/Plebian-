package feeds_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"plebian/server/config"
	"plebian/server/feeds"
	"plebian/tests/fixtures/model"
	"plebian/tests/fixtures/texts"
	"plebian/tests/kit"
)

// gm is the texts feed on libgm against the fake Google Messages.
type gm struct {
	e    *env
	fake *texts.GM
	url  string
	link *feeds.Messages
	feed *feeds.Texts
}

func newGM(t *testing.T) *gm {
	e := newEnv(t)
	g := &gm{e: e, fake: texts.New("owner@example.com", "pw-google")}
	srv := httptest.NewServer(g.fake.Handler())
	t.Cleanup(srv.Close)
	life, cancel := context.WithCancel(ctx) // ends a pairing still waiting, before the server closes
	t.Cleanup(cancel)
	g.url = srv.URL
	g.link = &feeds.Messages{Secrets: e.sec, Source: srv.URL, Life: life}
	g.feed = &feeds.Texts{L: e.l, Link: g.link, Usual: hour}
	g.link.Changed = g.feed.Kick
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
	g.feed = &feeds.Texts{L: g.e.l, Link: g.link, Usual: hour}
	g.link.Changed = g.feed.Kick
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
	if st := g.feed.Status(ctx); st != "emoji "+emoji {
		t.Fatalf("status while waiting for the tap %q", st)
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
	until(t, 10*time.Second, "the refusal", func() bool { return h.feed.Status(ctx) == "wrong emoji" })
	if p, _ := h.link.Paired(ctx); p || tap.Paired {
		t.Fatal("a wrong emoji paired the link")
	}
}

// Texts land as received, at the phone's stamp, under the sender's contact name; a
// text the phone holds while offline lands when it comes back; the owner's own sends
// do not land.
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
	res, err := feeds.TextTool{T: g.feed}.Run(ctx, json.RawMessage(`{"conversation_id":"c-dale","text":"no rush"}`))
	if err != nil || res.Exit != 0 {
		t.Fatalf("text_send: %v %s", err, res.Reading)
	}
	time.Sleep(2 * time.Second)
	if n := len(rows(t, g.e.s, "text")); n != 2 {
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

// A link Google signs out stops, unpairs and says so. D8: Google answering the long
// poll 401 is a sign-out too, as the bridge reads it (GMLoggedOut401).
func TestTextsSignedOut(t *testing.T) {
	for _, out := range []struct {
		path string
		in   any
	}{{"/control/sign_out", nil}, {"/control/poll", map[string]int{"status": 401}}} {
		g := newGM(t)
		g.pair(t)
		g.run(t)
		g.fake.Inject(texts.Message{ConversationID: "c1", MessageID: "a", Sender: "+15550100", Text: "first"})
		until(t, 30*time.Second, "the first text", func() bool { return len(rows(t, g.e.s, "text")) == 1 })
		g.control(t, out.path, out.in, nil)
		until(t, 30*time.Second, out.path+": the link to unpair", func() bool { p, _ := g.link.Paired(ctx); return !p })
		if st := g.feed.Status(ctx); st != "signed out" {
			t.Fatalf("%s: status %q", out.path, st)
		}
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

// D2 for texts: a text goes out only on an approved draft, once.
func TestTextOnlyOnApprovedDraft(t *testing.T) {
	g := newGM(t)
	g.pair(t)
	g.run(t)
	g.fake.Inject(texts.Message{ConversationID: "c-dale", MessageID: "m1", Sender: "+15550104", Name: "Dale", Text: "you around?"})
	until(t, 30*time.Second, "the text", func() bool { return len(rows(t, g.e.s, "text")) == 1 })
	call := func() *model.Step { // a step is used once
		return &model.Step{Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "text_send", Input: json.RawMessage(`{"conversation_id":"c-dale","text":"on my way"}`)}}}}
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{call(), say("Drafted.")}}, feeds.TextTool{T: g.feed})
	k.Say("tell Dale I'm on my way")
	sent := func() (s []texts.Sent) {
		resp, err := http.Get(g.url + "/control/sent")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		json.NewDecoder(resp.Body).Decode(&s)
		return s
	}
	if n := len(sent()); n != 0 {
		t.Fatalf("the phone sent %d texts before any approval", n)
	}
	k.Model.SetScript(model.Script{Steps: []*model.Step{call(), say("Sent.")}})
	k.Say("yes, send it")
	if s := sent(); len(s) != 1 || s[0].Text != "on my way" || s[0].ConversationID != "c-dale" {
		t.Fatalf("after approval the phone sent %+v", s)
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
	} {
		got := feeds.CookieMap(json.RawMessage(in))
		if len(got) != 2 || got["SID"] != "a" || got["HSID"] != "b" {
			t.Fatalf("%s → %v", in, got)
		}
	}
}

func say(s string) *model.Step { return &model.Step{Reply: &model.Reply{Text: s}} }
