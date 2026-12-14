// Package kit runs the server's loop in-process against the fixture model over HTTP, on
// a clock the test moves. It is for node tests (n.loop, n.assemble); acceptance drives
// the release build instead.
package kit

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"plebian/server/assemble"
	"plebian/server/budget"
	"plebian/server/config"
	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/loop"
	"plebian/server/models"
	"plebian/server/recall"
	"plebian/server/store"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
)

// Clock is a manual clock: timers fire when Advance reaches them.
type Clock struct {
	mu      sync.Mutex
	now     time.Time
	waiters []waiter
}

type waiter struct {
	at time.Time
	ch chan time.Time
}

// NewClock is a manual clock reading t.
func NewClock(t time.Time) *Clock { return &Clock{now: t} }

func (c *Clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *Clock) After(t time.Time) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	if !c.now.Before(t) {
		ch <- c.now
		return ch
	}
	c.waiters = append(c.waiters, waiter{t, ch})
	return ch
}
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	keep := c.waiters[:0]
	for _, w := range c.waiters {
		if !c.now.Before(w.at) {
			w.ch <- c.now
		} else {
			keep = append(keep, w)
		}
	}
	c.waiters = keep
}

type Kit struct {
	T     testing.TB
	S     *store.Store
	G     *grammar.G
	R     *recall.R
	L     *loop.Loop
	Clock *Clock
	Model *model.Provider
	// Sub is the sub-agents' model (Setup's "sub" role): by default a reader that hands
	// back what it was given, so the main script sees a tool's words through a sub-agent's
	// notes (TP-02 step 11). A test scripts it to drive a sub-agent itself.
	Sub      *model.Provider
	SubRoute models.Route
	server   *httptest.Server
	Route    models.Route
	mu       sync.Mutex
	n        int
	// ctx is what the kit runs the loop with; ended, then the live loop's jobs waited for,
	// before the test's directory is removed (a job still writing there fails the cleanup).
	// A loop Restart abandons is a killed process's and is not waited for.
	ctx    context.Context
	cancel context.CancelFunc
}

// New builds a store and a loop whose one route is the fixture model in the given format.
func New(t testing.TB, format string, script model.Script, extra ...tools.Tool) *Kit {
	return NewIn(t, t.TempDir(), format, script, nil, extra...)
}

// NewIn is New on the store in dir (opened as it stands, or created), with the fixture
// model's handler wrapped when wrap is set (a stand-in that scripts each reply from the
// request it reads).
func NewIn(t testing.TB, dir, format string, script model.Script, wrap func(http.Handler) http.Handler, extra ...tools.Tool) *Kit {
	s, err := store.Open(filepath.Join(dir, "store.db"), store.DirBlobs{Dir: filepath.Join(dir, "blobs")})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	g, err := grammar.Open(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	s.SetSpeller(g)
	k := &Kit{T: t, S: s, G: g, Clock: &Clock{now: time.Date(2026, 11, 27, 15, 0, 0, 0, time.UTC)}}
	k.Model = model.New("kit-key")
	if err := k.Model.SetScript(script); err != nil {
		t.Fatal(err)
	}
	h := k.Model.Handler()
	if wrap != nil {
		h = wrap(h)
	}
	k.server = httptest.NewServer(h)
	t.Cleanup(k.server.Close)
	p, ms, err := models.Detect(ctx, k.server.URL+"/"+format, "kit-key", nil)
	if err != nil {
		t.Fatal(err)
	}
	k.Route = models.Route{Provider: p, Model: ms[0]}
	rs, _ := json.Marshal([]models.Route{k.Route})
	s.SetSetting(ctx, "routes", string(rs))
	sec := &config.Secrets{Path: filepath.Join(dir, "secrets.json")}
	sec.Set("provider:"+p.ID, "kit-key")
	k.Sub = model.New("kit-sub-key")
	k.Sub.SetScript(model.Script{Default: &model.Reply{Echo: true}})
	subServer := httptest.NewServer(k.Sub.Handler())
	t.Cleanup(subServer.Close)
	sp, sms, err := models.Detect(ctx, subServer.URL+"/"+format, "kit-sub-key", nil)
	if err != nil {
		t.Fatal(err)
	}
	k.SubRoute = models.Route{Provider: sp, Model: sms[0]}
	sb, _ := json.Marshal(k.SubRoute)
	s.SetSetting(ctx, "route:sub", string(sb))
	sec.Set("provider:"+sp.ID, "kit-sub-key")
	k.R = &recall.R{S: s, G: g, P: core.Defaults}
	counter := models.NewCounter()
	reg := tools.NewRegistry(append(loop.CoreTools(s, nil), extra...)...)
	k.L = &loop.Loop{S: s, Clock: k.Clock, P: core.Defaults, Tools: reg, Counter: counter, Secrets: sec, G: g,
		Index: k.R.Lay,
		A:     &assemble.Assembler{S: s, G: g, R: k.R, P: core.Defaults, Counter: counter}, R: k.R,
		Budget: &budget.Controller{S: s, P: core.Defaults}}
	if err := k.L.Init(ctx); err != nil {
		t.Fatal(err)
	}
	// Registered after t.TempDir's own cleanup and the model servers', so it runs first.
	k.ctx, k.cancel = context.WithCancel(context.Background())
	t.Cleanup(func() {
		k.cancel()
		k.L.Wait()
	})
	return k
}

// Restart is the server coming back on the same store: a new loop with the same parts,
// initialized from what the store holds.
func (k *Kit) Restart() {
	old := k.L
	k.L = &loop.Loop{S: old.S, Clock: old.Clock, P: old.P, Tools: old.Tools, Sweep: old.Sweep, Counter: old.Counter, Secrets: old.Secrets, Index: old.Index, A: old.A, R: old.R, G: old.G, Budget: old.Budget}
	if err := k.L.Init(context.Background()); err != nil {
		k.T.Fatal(err)
	}
}

// Say sends an owner message and runs the loop until it is idle.
func (k *Kit) Say(text string) {
	k.Post(text)
	k.Clock.Advance(2 * time.Minute)
	k.Run()
}

// Post receives an owner message as the API does (the loop is woken), without running it.
func (k *Kit) Post(text string) {
	k.mu.Lock()
	k.n++
	n := k.n
	k.mu.Unlock()
	ctx := context.Background()
	now := k.Clock.Now().UTC().Format(time.RFC3339Nano)
	ev, _ := k.S.Emit(ctx, now, "message", map[string]any{"from": "owner", "text": text}, 0)
	if _, err := k.S.DB.ExecContext(ctx, `INSERT INTO owner_messages(device, client_msg_id, text, sent_at, received_at, event) VALUES('kit', ?, ?, ?, ?, ?)`, fmt.Sprint(n), text, now, now, ev); err != nil {
		k.T.Fatal(err)
	}
	k.L.Wake()
}

// OpenDoor opens a door as the API's signed act does (n.door) and returns its id.
func (k *Kit) OpenDoor() string {
	tok := sha256.Sum256([]byte(store.NewID()))
	id, err := k.S.OpenDoor(context.Background(), tok[:], "kit", k.Clock.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		k.T.Fatal(err)
	}
	return id
}

// DoorPost receives text through door as a call of the door's tool does (the loop's
// DoorMessage: a retry of the same text attaches to its exchange while it is open), wakes
// the loop and returns the row, without running it.
func (k *Kit) DoorPost(door, text string) int64 {
	row, err := k.L.DoorMessage(context.Background(), door, text)
	if err != nil {
		k.T.Fatal(err)
	}
	k.L.Wake()
	return row
}

// DoorSay sends text through door and runs the loop until it is idle: a door message waits
// no pause.
func (k *Kit) DoorSay(door, text string) int64 {
	row := k.DoorPost(door, text)
	k.Run()
	return row
}

// SubRequests are the sub-agents' model's logged message calls.
func (k *Kit) SubRequests() [][]byte {
	var out [][]byte
	for _, r := range k.Sub.Requests() {
		if r.Method == "POST" && (r.URL == "/anthropic/v1/messages" || r.URL == "/openai/v1/chat/completions") {
			out = append(out, r.Body)
		}
	}
	return out
}

// Run steps the loop until nothing is ready.
func (k *Kit) Run() {
	for i := 0; i < 50; i++ {
		before := k.Turns()
		if err := k.L.Step(k.ctx); err != nil {
			k.T.Fatalf("loop: %v", err)
		}
		if k.Turns() == before {
			return
		}
	}
}

func (k *Kit) Turns() int {
	var n int
	k.S.DB.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM turns`).Scan(&n) // ids run 1..n; nothing is deleted
	return n
}

// Requests are the fixture's logged message calls.
func (k *Kit) Requests() [][]byte {
	var out [][]byte
	for _, r := range k.Model.Requests() {
		if r.Method == "POST" && (r.URL == "/anthropic/v1/messages" || r.URL == "/openai/v1/chat/completions") {
			out = append(out, r.Body)
		}
	}
	return out
}

// Waiting is how many timers wait for the clock to reach them: a goroutine that has
// called After for a time not yet reached is waiting on the clock.
func (c *Clock) Waiting() int { c.mu.Lock(); defer c.mu.Unlock(); return len(c.waiters) }

// ZoneChanges is each date of year y at whose noon loc's offset from UTC is not its offset
// at the noon before: the mornings the zone's clocks were moved, a change at midnight
// included. Each is given at its noon.
func ZoneChanges(loc *time.Location, y int) []time.Time {
	var out []time.Time
	for d := time.Date(y, 1, 1, 12, 0, 0, 0, loc); d.Year() == y; d = d.AddDate(0, 0, 1) {
		_, before := d.AddDate(0, 0, -1).Zone()
		if _, at := d.Zone(); at != before {
			out = append(out, d)
		}
	}
	return out
}

// Until waits for ok, polling every 50 ms, and fails the test naming what it waited for
// once d has passed.
func Until(t testing.TB, d time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("waited %s: %s", d, what)
}
