package door_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// pumpScript is an exchange of two rounds: a message and a lookup, then the answer.
func pumpScript() model.Script {
	return model.Script{Steps: []*model.Step{
		{Match: `pump`, Reply: &model.Reply{Text: "Looking at the pump.", ToolCalls: []model.ToolCall{{Name: "lookup", Input: json.RawMessage(`{"words":"pump"}`)}}}},
		{Reply: &model.Reply{Text: "Nothing heard about the pump."}},
	}, Default: &model.Reply{Text: "Noted."}}
}

// holding wraps the fixture model so its message calls wait until release is closed, telling
// asked as the first arrives.
func holding(asked chan<- struct{}, release <-chan struct{}) func(http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "POST" && r.URL.Path == "/anthropic/v1/messages" {
				select {
				case asked <- struct{}{}:
				default:
				}
				<-release
			}
			h.ServeHTTP(w, r)
		})
	}
}

// row is an owner message as the store holds it.
type row struct {
	id           int64
	device, cmid string
	turn, ended  int64
}

func (b *box) rows() []row {
	rs, err := b.k.S.DB.Query(`SELECT id, device, client_msg_id, COALESCE(turn,-1), COALESCE(ended,-1) FROM owner_messages ORDER BY id`)
	if err != nil {
		b.t.Fatal(err)
	}
	defer rs.Close()
	var out []row
	for rs.Next() {
		var r row
		rs.Scan(&r.id, &r.device, &r.cmid, &r.turn, &r.ended)
		out = append(out, r)
	}
	return out
}

// agentEvents are the agent's message events of turns from..to.
func (b *box) agentEvents(from, to int64) []map[string]any {
	rs, err := b.k.S.DB.Query(`SELECT body FROM events WHERE type='message' AND turn BETWEEN ? AND ? ORDER BY id`, from, to)
	if err != nil {
		b.t.Fatal(err)
	}
	defer rs.Close()
	var out []map[string]any
	for rs.Next() {
		var s string
		var m map[string]any
		rs.Scan(&s)
		if json.Unmarshal([]byte(s), &m) == nil && m["from"] == "agent" {
			out = append(out, m)
		}
	}
	return out
}

// n.door D8, D9, D20: the call answers with the agent's messages of the whole exchange it
// opened, a reply after a tool round included, each its own text item, in order; they stand
// in the thread as the door's, and raise no notification.
func TestReplyInTheCall(t *testing.T) {
	b := newBox(t, pumpScript(), nil)
	u, tok := b.open()
	res := say(t, claude(t, u, tok, nil), "how is the pump")
	want := []string{"Looking at the pump.", "Nothing heard about the pump."}
	if res.IsError || !slices.Equal(texts(res), want) {
		t.Fatalf("the call answered %v (error %v), want %q", texts(res), res.IsError, want)
	}
	rs := b.rows()
	if len(rs) != 1 || rs[0].turn < 1 || rs[0].ended <= rs[0].turn {
		t.Fatalf("owner messages %+v, want one row whose exchange took more than one turn", rs)
	}
	evs := b.agentEvents(rs[0].turn, rs[0].ended)
	if len(evs) != 2 {
		t.Fatalf("the exchange's agent messages in the thread: %v", evs)
	}
	for i, e := range evs {
		if e["text"] != want[i] || e["via"] != "door" || e["notify"] != false {
			t.Fatalf("agent message %d in the thread: %v, want %q via door, notify false", i, e, want[i])
		}
	}
}

// n.door D10: a caller that goes ends only its own wait: the exchange completes and seals,
// and its reply stands in the thread.
func TestCallerGoneExchangeSeals(t *testing.T) {
	asked, release := make(chan struct{}, 1), make(chan struct{})
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Pump one is fine."}}, holding(asked, release))
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	u, tok := b.open()
	cs := claude(t, u, tok, nil)
	ctx, cancel := context.WithCancel(context.Background())
	gone := make(chan error, 1)
	go func() {
		_, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "message", Arguments: map[string]any{"text": "how is the pump"}})
		gone <- err
	}()
	select {
	case <-asked:
	case <-time.After(within):
		t.Fatal("the exchange never asked the model")
	}
	cancel()
	if err := <-gone; err == nil {
		t.Fatal("a caller that went got an answer")
	}
	close(release)
	kit.Until(t, within, "the exchange of a caller that went to seal", func() bool {
		rs := b.rows()
		return len(rs) == 1 && rs[0].ended >= rs[0].turn && rs[0].turn > 0
	})
	rs := b.rows()
	if evs := b.agentEvents(rs[0].turn, rs[0].ended); len(evs) != 1 || evs[0]["text"] != "Pump one is fine." {
		t.Fatalf("the reply in the thread: %v", evs)
	}
}

// n.door D11, D12, MR-3: the same text while its exchange runs is that exchange's row, and
// both calls answer with its messages; once it has ended, the same text is a new message
// with an exchange of its own.
func TestRetryAttaches(t *testing.T) {
	asked, release := make(chan struct{}, 1), make(chan struct{})
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Pump one is fine."}}, holding(asked, release))
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	u, tok := b.open()
	cs := claude(t, u, tok, nil)
	type answer struct {
		res *mcp.CallToolResult
		err error
	}
	call := func(out chan<- answer) {
		ctx, cancel := context.WithTimeout(context.Background(), within)
		defer cancel()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "message", Arguments: map[string]any{"text": "how is the pump"}})
		out <- answer{res, err}
	}
	first, retry := make(chan answer, 1), make(chan answer, 1)
	go call(first)
	r1 := <-b.received
	<-asked // its exchange is running
	go call(retry)
	if r2 := <-b.received; r2 != r1 {
		t.Fatalf("a retry while the exchange runs wrote row %d beside row %d", r2, r1)
	}
	close(release)
	a, c := <-first, <-retry
	if a.err != nil || c.err != nil || !slices.Equal(texts(a.res), []string{"Pump one is fine."}) || !slices.Equal(texts(c.res), texts(a.res)) {
		t.Fatalf("the call answered %v (%v), its retry %v (%v)", a.res, a.err, c.res, c.err)
	}
	if rs := b.rows(); len(rs) != 1 {
		t.Fatalf("owner messages %+v, want one", rs)
	}
	before := b.k.Turns()
	again := say(t, cs, "how is the pump")
	rs := b.rows()
	if len(rs) != 2 || rs[1].id == rs[0].id || rs[1].turn <= rs[0].ended || b.k.Turns() <= before {
		t.Fatalf("the same text after its exchange ended: rows %+v, turns %d then %d", rs, before, b.k.Turns())
	}
	if !slices.Equal(texts(again), []string{"Pump one is fine."}) {
		t.Fatalf("the new message answered %v", texts(again))
	}
}

// n.door D13: a door message's row keeps the door it came through as its device: the door's
// own id, told from a phone's by the doors table; a second door's messages keep the second's.
func TestDoorRowKeepsItsDevice(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	// The row's device is read as the call is received, before the call waits: a row filed
	// under any device but a door's is queued as a phone's, behind the phone's pause, which
	// the kit's clock never ends.
	filed := func(cs *mcp.ClientSession, text string) {
		t.Helper()
		done := make(chan error, 1)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), within)
			defer cancel()
			_, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "message", Arguments: map[string]any{"text": text}})
			done <- err
		}()
		var device string
		select {
		case row := <-b.received:
			b.k.S.DB.QueryRow(`SELECT device FROM owner_messages WHERE id=?`, row).Scan(&device)
		case <-time.After(within):
		}
		if !b.k.S.IsDoor(context.Background(), device) {
			t.Fatalf("%q was filed under device %q, not a door's", text, device)
		}
		if err := <-done; err != nil {
			t.Fatalf("call: %v", err)
		}
	}
	u, tok := b.open()
	filed(claude(t, u, tok, nil), "is the gate shut")
	_, tok2 := b.open()
	filed(claude(t, b.doorURL(), tok2, nil), "is the gate open")
	var phone string
	b.k.S.DB.QueryRow(`SELECT id FROM devices`).Scan(&phone)
	var doors []string
	rs, _ := b.k.S.DB.Query(`SELECT id FROM doors ORDER BY made_at, rowid`)
	for rs.Next() {
		var id string
		rs.Scan(&id)
		doors = append(doors, id)
	}
	rs.Close()
	got := b.rows()
	if len(got) != 2 || len(doors) != 2 {
		t.Fatalf("rows %+v, doors %v", got, doors)
	}
	for i, r := range got {
		if r.device != doors[i] || r.device == phone || !b.k.S.IsDoor(context.Background(), r.device) {
			t.Fatalf("row %d's device %q, want door %q (doors %v, phone %q)", i, r.device, doors[i], doors, phone)
		}
		if r.cmid == "" {
			t.Fatalf("row %d has no client_msg_id", i)
		}
	}
	if got[0].cmid == got[1].cmid {
		t.Fatal("two calls share a client_msg_id")
	}
}

// n.door D18: a failed exchange answers at once as a tool error carrying the failed step as
// the app shows it: its tool, its status and its summary.
func TestFailureIsError(t *testing.T) {
	down := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "POST" && r.URL.Path == "/anthropic/v1/messages" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, `{"type":"error","error":{"type":"api_error","message":"down"}}`)
				return
			}
			h.ServeHTTP(w, r)
		})
	}
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, down)
	u, tok := b.open()
	cs := claude(t, u, tok, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "message", Arguments: map[string]any{"text": "how is the pump"}})
	if err != nil {
		t.Fatalf("a failed exchange's call: %v", err)
	}
	var body string
	b.k.S.DB.QueryRow(`SELECT body FROM events WHERE type='step' AND json_extract(body,'$.state')='failed' ORDER BY id DESC LIMIT 1`).Scan(&body)
	var step struct{ Tool, State, Summary string }
	json.Unmarshal([]byte(body), &step)
	want := step.Tool + " " + step.State + ": " + step.Summary
	if step.Tool != "model" || !res.IsError || !slices.Equal(texts(res), []string{want}) {
		t.Fatalf("a failed exchange answered %v (error %v), want the failed step %q as an error", texts(res), res.IsError, want)
	}
}

// n.door D19: progress goes only to a caller that sent a progress token, one notification per
// step event of its exchange, in order.
func TestProgressOnlyOnToken(t *testing.T) {
	b := newBox(t, model.Script{Steps: []*model.Step{
		{Match: `culvert`, Reply: &model.Reply{Text: "Looking.", ToolCalls: []model.ToolCall{{Name: "lookup", Input: json.RawMessage(`{"words":"culvert"}`)}}}},
		{Reply: &model.Reply{Text: "Nothing heard."}},
		{Match: `pump`, Reply: &model.Reply{Text: "Looking.", ToolCalls: []model.ToolCall{{Name: "lookup", Input: json.RawMessage(`{"words":"pump"}`)}}}},
		{Reply: &model.Reply{Text: "And the gate.", ToolCalls: []model.ToolCall{{Name: "lookup", Input: json.RawMessage(`{"words":"gate"}`)}}}},
		{Reply: &model.Reply{Text: "Nothing heard."}},
	}, Default: &model.Reply{Text: "Noted."}}, nil)
	u, tok := b.open()
	var mu sync.Mutex
	var got []*mcp.ProgressNotificationParams
	cs := claude(t, u, tok, &mcp.ClientOptions{ProgressNotificationHandler: func(_ context.Context, r *mcp.ProgressNotificationClientRequest) {
		mu.Lock()
		got = append(got, r.Params)
		mu.Unlock()
	}})
	steps := func(r row) int {
		var n int
		b.k.S.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE type='step' AND turn BETWEEN ? AND ?`, r.turn, r.ended).Scan(&n)
		return n
	}
	count := func() int { mu.Lock(); defer mu.Unlock(); return len(got) }

	say(t, cs, "is the culvert holding") // no progress token
	if n := steps(b.rows()[0]); n == 0 {
		t.Fatal("the exchange ran no step")
	}
	if n := count(); n != 0 {
		t.Fatalf("%d progress notifications to a caller that sent no progress token", n)
	}
	p := &mcp.CallToolParams{Name: "message", Arguments: map[string]any{"text": "how is the pump"}}
	p.SetProgressToken("p1")
	ctx, cancel := context.WithTimeout(context.Background(), within)
	defer cancel()
	if _, err := cs.CallTool(ctx, p); err != nil {
		t.Fatal(err)
	}
	want := steps(b.rows()[1])
	kit.Until(t, 10*time.Second, fmt.Sprintf("%d progress notifications", want), func() bool { return count() >= want })
	time.Sleep(200 * time.Millisecond) // a notification past the steps would come with them
	mu.Lock()
	defer mu.Unlock()
	if len(got) != want || want < 4 {
		t.Fatalf("%d progress notifications for %d step events", len(got), want)
	}
	for i, g := range got {
		if g.ProgressToken != "p1" || g.Progress != float64(i+1) || g.Message == "" {
			t.Fatalf("progress notification %d: %+v", i, g)
		}
	}
}

// n.door D18, AG-10: a failure that no step of the exchange emitted (here, no model
// configured) answers isError with the words of the step the app shows for it, never words
// the app has no step for.
func TestFailureIsTheStepShown(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	u, tok := b.open()
	if err := b.k.S.SetSetting(context.Background(), "routes", ""); err != nil {
		t.Fatal(err)
	}
	res := say(t, claude(t, u, tok, nil), "how is the pump")
	var body string
	b.k.S.DB.QueryRow(`SELECT body FROM events WHERE type='step' AND json_extract(body,'$.state')='failed' ORDER BY id DESC LIMIT 1`).Scan(&body)
	var step struct{ Tool, State, Summary string }
	json.Unmarshal([]byte(body), &step)
	if body == "" || !res.IsError || !slices.Equal(texts(res), []string{step.Tool + " " + step.State + ": " + step.Summary}) {
		t.Fatalf("with no model configured the call answered %v (error %v); the step the app shows: %q", texts(res), res.IsError, body)
	}
}
