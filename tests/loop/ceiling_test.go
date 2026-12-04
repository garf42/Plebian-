package loop_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// maxBody is the most the API reads of a message's body (server/api/api.go maxBody).
const maxBody = 1 << 20

// gateLog is the owner's pasted log, lines until the next would make it longer than n bytes.
func gateLog(n int) string {
	var b strings.Builder
	for i := 0; ; i++ {
		line := fmt.Sprintf("line %d of the gate log the owner pasted: north gate stalled at forty percent\n", i)
		if b.Len()+len(line) > n {
			return b.String()
		}
		b.WriteString(line)
	}
}

// pastCeiling is an owner message the API accepts whose words alone pass the ceiling: the
// log as long as a message body within maxBody holds it (1 MiB at the fixture's 4 bytes a
// token is past 200K).
func pastCeiling() string {
	body, _ := json.Marshal(map[string]string{"client_msg_id": "1", "text": ""})
	return gateLog(maxBody - len(body))
}

// refusals counts the failed "model" steps past the ceiling the thread shows.
func refusals(k *kit.Kit) int {
	var n int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE type='step' AND json_extract(body,'$.tool')='model' AND json_extract(body,'$.state')='failed' AND json_extract(body,'$.summary') LIKE '%past the ceiling%'`).Scan(&n)
	return n
}

// refuse posts an owner message and runs one pass, which must fail past the ceiling.
func refuse(t *testing.T, k *kit.Kit, words string) {
	t.Helper()
	k.Post(words)
	k.Clock.Advance(2 * time.Minute)
	if err := k.L.Step(ctx); err == nil || !strings.Contains(err.Error(), "past the ceiling") {
		t.Fatalf("the owner's %d bytes past the ceiling: the turn ended %v, want past the ceiling", len(words), err)
	}
}

// D103 (n.loop), n.assemble D44, TP-T4, TP-08: an owner message whose words alone pass the
// ceiling is neither cut nor sent; its turn fails once with the "model" step past the
// ceiling, the message is taken (kept in the store, never answered again), and the owner's
// later messages are answered.
func TestOwnerWordsPastCeilingFailOnce(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}})
	huge := pastCeiling()
	refuse(t, k, huge)
	if n, sent := refusals(k), len(k.Requests()); n != 1 || sent != 0 {
		t.Fatalf("the owner's words past the ceiling: %d failed model steps, %d requests sent; want 1 and 0", n, sent)
	}
	for i := 0; i < 3; i++ {
		k.L.Wake()
		if err := k.L.Step(ctx); err != nil {
			t.Fatalf("pass %d after the refusal: %v: the message past the ceiling was asked again", i+1, err)
		}
	}
	if n := refusals(k); n != 1 {
		t.Fatalf("the message past the ceiling failed %d times, want once", n)
	}
	k.Say("is the north gate open")
	var answered string
	k.S.DB.QueryRow(`SELECT text FROM owner_messages WHERE turn > 0 ORDER BY id DESC LIMIT 1`).Scan(&answered)
	if k.Turns() != 1 || answered != "is the north gate open" || len(k.Requests()) != 1 {
		t.Fatalf("after the refusal: %d turns sealed, %d requests, the newest answered message %.40q: the later message was not answered alone", k.Turns(), len(k.Requests()), answered)
	}
	var kept string
	var turn *int64
	k.S.DB.QueryRow(`SELECT text, turn FROM owner_messages WHERE client_msg_id='1'`).Scan(&kept, &turn)
	if kept != huge || turn == nil {
		t.Fatalf("the message past the ceiling: %d of %d bytes kept, taken %v", len(kept), len(huge), turn != nil)
	}
}

// D104, D105 (n.loop), TP-07, TP-08: a message refused past the ceiling was answered by no
// turn: what the agent sent before it is settled by the owner's next answered message as
// if it had not come (redos read from the last turn an owner's message opened, never from
// turn 0), and a message at turn 0 is no sample of the usual gap: two refusals in a row
// are no gap between messages gathered into one turn.
func TestRefusedMessageAnsweredByNoTurn(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("status", `{"x":"pump one"}`), say("Pump one is fine."),
		say("Glad to."),
		call("status", `{"x":"pump two"}`), say("Pump two is fine."),
	}, Default: &model.Reply{Text: "noted"}}, echo{name: "status", out: "fine", class: tools.Read})
	// A model whose context is 15K (TestExchangeAtCeilingFolds): its ceiling, which a request
	// holding words of four times as many bytes passes at the fixture's 4 bytes a token.
	rt := k.Route
	rt.Model.Context = 15000
	rs, _ := json.Marshal([]models.Route{rt})
	k.S.SetSetting(ctx, "routes", string(rs))
	k.Say("check pump one")
	k.Say("thanks")
	refuse(t, k, gateLog(4*15000))
	refuse(t, k, gateLog(4*15000))
	k.Say("and pump two")
	if n, calls := redos(k); n != 0 {
		t.Fatalf("after two refusals the owner's next message redid what the agent sent before the last answered one: %d redo outcomes %v", n, calls)
	}
	if err := k.L.SleepPass(ctx); err != nil {
		t.Fatal(err)
	}
	// refitGap writes "<samples> <median ns>": a fit never written fails here too. The three
	// answered messages are a sample each, 0 (each answered before the next came); the two
	// at turn 0 are none.
	if fit := k.S.Setting(ctx, "usual_gap"); fit != "3 0" {
		t.Fatalf("the usual gap's fit reads %q, want \"3 0\": the sleep pass ran over three answered messages, none followed before its answer, and two at turn 0", fit)
	}
}

// smallRoute is the kit's route with a context of 15K (TestExchangeAtCeilingFolds): a request
// holding words of four times as many bytes passes its ceiling at the fixture's 4 bytes a token.
func smallRoute(k *kit.Kit) models.Route {
	rt := k.Route
	rt.Model.Context = 15000
	return rt
}

func setRoutes(k *kit.Kit, rs ...models.Route) {
	b, _ := json.Marshal(rs)
	k.S.SetSetting(ctx, "routes", string(b))
}

// takenAt reads the turn an owner message was taken at (nil: untaken).
func takenAt(k *kit.Kit, text string) *int64 {
	var turn *int64
	k.S.DB.QueryRow(`SELECT turn FROM owner_messages WHERE text=?`, text).Scan(&turn)
	return turn
}

// D106 (n.loop), AG-02 fallback: a message the first route could take, refused past a
// smaller fallback's ceiling while the first route is down, is no message past the ceiling:
// the step names the outage, the message stays untaken, and it is answered once the first
// route is back.
func TestOutageWithSmallFallbackKeepsMessage(t *testing.T) {
	var down atomic.Bool
	wrap := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if down.Load() && r.Method == "POST" && r.URL.Path == "/anthropic/v1/messages" {
				http.Error(w, `{"type":"error","error":{"type":"api_error","message":"down"}}`, http.StatusServiceUnavailable)
				return
			}
			h.ServeHTTP(w, r)
		})
	}
	k := kit.NewIn(t, t.TempDir(), "anthropic", model.Script{Default: &model.Reply{Text: "noted"}}, wrap)
	setRoutes(k, k.Route, smallRoute(k))
	words := gateLog(4 * 15000) // within the first route's ceiling, past the fallback's
	down.Store(true)
	k.Post(words)
	k.Clock.Advance(2 * time.Minute)
	err := k.L.Step(ctx)
	if err == nil || strings.Contains(err.Error(), "past the ceiling") || !strings.Contains(err.Error(), "503") {
		t.Errorf("the first route down, the fallback past its ceiling: the turn ended %v, want the outage", err)
	}
	if turn := takenAt(k, words); turn != nil {
		t.Fatalf("during the first route's outage the owner's message was taken at turn %d", *turn)
	}
	down.Store(false)
	k.L.Wake()
	k.Clock.Advance(time.Minute)
	if err := k.L.Step(ctx); err != nil {
		t.Fatalf("the first route back: %v", err)
	}
	if turn := takenAt(k, words); turn == nil || *turn == 0 || k.Turns() != 1 {
		t.Fatalf("the first route back: the owner's message taken at %v, %d turns sealed; want answered by turn 1", turn, k.Turns())
	}
}

// D107 (n.loop), TP-05, G106: an opening past the ceiling because of the newest sheet,
// which never folds, while the owner's new words alone fit it, takes nothing at turn 0: the
// messages stay untaken and kept, and a route that can take the opening answers them.
func TestNewestSheetPastCeilingKeepsMessages(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}})
	k.Say(gateLog(4 * 15000)) // answered within the kit's ceiling: the newest sheet
	if k.Turns() != 1 {
		t.Fatalf("the first message: %d turns sealed, want 1", k.Turns())
	}
	setRoutes(k, smallRoute(k)) // the newest sheet alone passes this route's ceiling
	for _, m := range []string{"is the north gate open", "hello?"} {
		refuse(t, k, m)
		if turn := takenAt(k, m); turn != nil {
			t.Fatalf("%q, whose words alone fit the ceiling, was taken at turn %d behind a newest sheet past it", m, *turn)
		}
	}
	setRoutes(k, k.Route)
	k.L.Wake()
	k.Clock.Advance(time.Minute)
	if err := k.L.Step(ctx); err != nil {
		t.Fatalf("a route that can take the opening: %v", err)
	}
	for _, m := range []string{"is the north gate open", "hello?"} {
		if turn := takenAt(k, m); turn == nil || *turn != 2 {
			t.Fatalf("a route that can take the opening: %q taken at %v, want turn 2", m, turn)
		}
	}
}
