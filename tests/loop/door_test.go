package loop_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"plebian/server/core"
	"plebian/server/loop"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// ownerWords are the owner parts sealed in turn n, in order.
func ownerWords(t *testing.T, k *kit.Kit, n int) []string {
	t.Helper()
	sh, err := k.S.Turn(ctx, int64(n))
	if err != nil {
		t.Fatalf("turn %d: %v", n, err)
	}
	var out []string
	for _, p := range sh.Parts {
		if p.Kind == core.PartOwner {
			out = append(out, string(p.Text))
		}
	}
	return out
}

// G308, n.loop D113, AG-01: a door message opens its exchange at once and alone: no
// usual-gap wait after the phone's newest message, never gathered with a phone message
// or another door message; door messages queue in arrival order, and the phone's message
// still waits its pause and opens an exchange of its own.
func TestDoorMessageOpensAlone(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
	door := k.OpenDoor()
	k.Post("is the culvert holding")
	k.DoorPost(door, "what did Dale say about the culvert pipe")
	k.DoorPost(door, "and when is the gravel coming")
	if err := k.L.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(ownerWords(t, k, 1)); k.Turns() != 1 || got != "[what did Dale say about the culvert pipe]" {
		t.Fatalf("with a phone message inside its pause and two door messages queued, one step sealed %d turns, the first holding %s; want 1 turn holding the first door message alone", k.Turns(), got)
	}
	if err := k.L.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(ownerWords(t, k, 2)); k.Turns() != 2 || got != "[and when is the gravel coming]" {
		t.Fatalf("the second door message: %d turns, the second holding %s", k.Turns(), got)
	}
	if err := k.L.Step(ctx); err != nil || k.Turns() != 2 {
		t.Fatalf("the phone's message opened a turn inside its pause (%d turns, %v)", k.Turns(), err)
	}
	k.Clock.Advance(core.Defaults.UsualGap)
	k.Run()
	if got := fmt.Sprint(ownerWords(t, k, 3)); k.Turns() != 3 || got != "[is the culvert holding]" {
		t.Fatalf("past its pause the phone's message: %d turns, the third holding %s", k.Turns(), got)
	}
}

// G300, n.loop D114, D115, MR-4: what is fitted to how and when the owner writes reads
// the phone's messages only. A burst of door messages leaves the usual gap's fit as the
// phone's messages made it; a question a door message answers is closed but adds no sample
// to the question pool (the owner's time to answer); a door message telling again what the
// request showed is no re-tell for B. The phone's answer and re-tell still count.
func TestFitsReadThePhoneOnly(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
	door := k.OpenDoor()
	at := k.Clock.Now().Add(-48 * time.Hour)
	insert := func(device string, turn int, gap time.Duration, n int, tag string) {
		for i := 0; i < n; i++ {
			ts := at.UTC().Format(time.RFC3339Nano)
			if _, err := k.S.DB.Exec(`INSERT INTO owner_messages(device, client_msg_id, text, sent_at, received_at, turn) VALUES(?, ?, 'how is the culvert', ?, ?, ?)`,
				device, fmt.Sprintf("%s-%d", tag, i), ts, ts, turn); err != nil {
				t.Fatal(err)
			}
			at = at.Add(gap)
		}
	}
	insert("kit", 1, 40*time.Second, core.Defaults.ColdStart+2, "phone")
	if err := k.L.SleepPass(ctx); err != nil {
		t.Fatal(err)
	}
	phone := k.S.Setting(ctx, "usual_gap")
	if phone != fmt.Sprintf("%d %d", core.Defaults.ColdStart+2, int64(40*time.Second)) {
		t.Fatalf("the phone's messages 40 s apart fit as %q", phone)
	}
	insert(door, 2, time.Second, 3*core.Defaults.ColdStart, "door")
	if err := k.L.SleepPass(ctx); err != nil {
		t.Fatal(err)
	}
	if fit := k.S.Setting(ctx, "usual_gap"); fit != phone {
		t.Fatalf("a burst of door messages a second apart moved the usual gap's fit from %q to %q", phone, fit)
	}

	ask := func(match, q string) *model.Step {
		return &model.Step{Match: match, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "ask", Input: json.RawMessage(`{"question":"` + q + `"}`)}}}}
	}
	k = kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		ask(`which host runs the web server`, "Which host runs the web server now?"),
		{Match: `asked`, Reply: &model.Reply{Text: "Asked."}},
		ask(`when the gravel truck comes`, "When does the gravel truck come?"),
		{Match: `asked`, Reply: &model.Reply{Text: "Asked."}},
	}, Default: &model.Reply{Text: "Noted."}})
	door = k.OpenDoor()
	pool := func() int {
		var n int
		fmt.Sscan(k.S.Setting(ctx, "loop_held question"), &n)
		return n
	}
	k.Say("ask me which host runs the web server")
	k.DoorSay(door, "host two runs the web server now")
	if s := fmt.Sprint(openLoops(k, "question")); s != "[false]" || pool() != 0 {
		t.Fatalf("a door message retracing the question: questions open %s, question pool %d samples; want it closed and no sample", s, pool())
	}
	k.Say("ask me when the gravel truck comes")
	k.Say("Tuesday morning")
	if s := fmt.Sprint(openLoops(k, "question")); s != "[false false]" || pool() != 1 {
		t.Fatalf("the phone's answer: questions open %s, question pool %d samples; want both closed and one sample", s, pool())
	}

	missed := func(k *kit.Kit) int {
		var st string
		k.S.DB.QueryRow(`SELECT state FROM budget WHERE model=?`, k.Route.Model.ID).Scan(&st)
		var v struct{ Missed int }
		json.Unmarshal([]byte(st), &v)
		return v.Missed
	}
	k = kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}})
	door = k.OpenDoor()
	k.Say("the code for the north gate is 4417")
	k.DoorSay(door, "the code for the north gate is 4417")
	if m := missed(k); m != 0 {
		t.Fatalf("a door message telling again a line in view was read as %d re-tells", m)
	}
	k.Say("the code for the north gate is 4417")
	if m := missed(k); m != 1 {
		t.Fatalf("the phone telling the line again was read as %d re-tells, want 1", m)
	}
}

// AG-10, n.loop D116: a door message is the owner's message wherever meaning is read: its
// turn's opener is the owner's, it closes the question it answers (TestFitsReadThePhoneOnly),
// and it leads to a redo that charges the first call as failed.
func TestDoorMessageIsTheOwners(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("status", `{"command":"pump one"}`), say("Pump one is fine."),
		call("status", `{"command":"pump two"}`), say("Pump two is fine."),
	}, Default: &model.Reply{Text: "Glad to."}}, failsOn{name: "status", phrase: "never"})
	door := k.OpenDoor()
	k.DoorSay(door, "check the pump")
	k.DoorSay(door, "no, check pump two instead")
	var opener string
	k.S.DB.QueryRow(`SELECT opener FROM turns WHERE id=1`).Scan(&opener)
	if opener != string(core.ByOwner) {
		t.Fatalf("a door message's turn opened by %q", opener)
	}
	if n, calls := redos(k); n != 1 || calls[0] != callID(k, 0) {
		t.Fatalf("a door message led the agent to run the step again with other arguments: %d redo outcomes %v, want 1 on %s", n, calls, callID(k, 0))
	}
}

// AG-10, n.loop D116: a keep points at a door message's words as at any of the owner's:
// an order given through the door is kept in those words and released by them, and a
// voice is named by them through the same check (ownersWords).
func TestDoorWordsAreTheOwners(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `gutters`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "keep", Input: []byte(`{"words":"clean the gutters every Sunday"}`)}}}},
		{Match: `^kept$`, Reply: &model.Reply{Text: "Kept."}},
		{Match: `no more`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "keep", Input: []byte(`{"words":"clean the gutters every Sunday","release":true}`)}}}},
	}, Default: &model.Reply{Text: "Noted."}})
	door := k.OpenDoor()
	k.DoorSay(door, "clean the gutters every Sunday")
	if got := orders(t, k); len(got) != 1 || got[0] != "clean the gutters every Sunday open=true" {
		t.Fatalf("an order given through the door left the orders %v, want it kept in the door message's words", got)
	}
	k.DoorSay(door, "no more of that Sunday job")
	if got := orders(t, k); len(got) != 1 || got[0] != "clean the gutters every Sunday open=false" {
		t.Fatalf("a release through the door left the orders %v, want the one order released", got)
	}
}

// AG-10, n.loop D117, n.door MR-4: the same text through the door and from the phone, each
// on its own store, seal the same sheet but for the owner part's sent time and
// client_msg_id, and send the model the same request: nothing about the device enters
// either.
func TestDoorSheetCarriesNoDevice(t *testing.T) {
	script := model.Script{Default: &model.Reply{Text: "The culvert pipe is twelve inches."}}
	phone := kit.New(t, "anthropic", script)
	phone.Say("what size is the culvert pipe")
	viaDoor := kit.New(t, "anthropic", script)
	door := viaDoor.OpenDoor()
	viaDoor.Clock.Advance(2 * time.Minute) // the phone's message was taken past its pause
	viaDoor.DoorSay(door, "what size is the culvert pipe")
	blank := func(k *kit.Kit) []byte {
		sh, err := k.S.Turn(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		for i := range sh.Parts {
			if sh.Parts[i].Kind == core.PartOwner {
				// Meta is the message's client id, as a phone's is, and nothing of its device.
				var client string
				k.S.DB.QueryRow(`SELECT client_msg_id FROM owner_messages WHERE turn=1`).Scan(&client)
				if sh.Parts[i].Meta != client {
					t.Fatalf("the owner part's Meta %q, its message's client id %q", sh.Parts[i].Meta, client)
				}
				sh.Parts[i].At, sh.Parts[i].Meta = "-", "-"
			}
		}
		return sh.Bytes()
	}
	if a, b := blank(phone), blank(viaDoor); phone.Turns() != 1 || viaDoor.Turns() != 1 || !bytes.Equal(a, b) {
		t.Fatalf("the same text sealed differently through the door:\n%s\n---\n%s", a, b)
	}
	pr, dr := phone.Requests(), viaDoor.Requests()
	if len(pr) != 1 || len(dr) != 1 {
		t.Fatalf("%d and %d requests", len(pr), len(dr))
	}
	strip := func(b []byte, k *kit.Kit) []byte {
		sh, _ := k.S.Turn(ctx, 1)
		for _, p := range sh.Parts {
			if p.Kind == core.PartOwner {
				b = bytes.ReplaceAll(b, []byte(`at=\"`+p.At), []byte(`at=\"-`)) // the sent time; the client_msg_id is not rendered
			}
		}
		return b
	}
	if a, b := strip(pr[0], phone), strip(dr[0], viaDoor); !bytes.Equal(a, b) {
		t.Fatalf("the model was sent another request for the same text through the door:\n%s\n---\n%s", a, b)
	}
}

// n.loop D118, n.door: the exchange hook reports, for the row a door message wrote, the
// whole exchange it opened, the agent's messages of every round in order, once it has
// ended; never at the first sheet's seal and never another message's exchange. A caller
// that has gone ends only its own wait: the exchange completes, and a later wait reads it
// from the store; a failure is reported with the failed step the app shows.
func TestExchangeHookReportsTheWholeExchange(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `pump`, Reply: &model.Reply{Text: "Looking at the pump.", ToolCalls: []model.ToolCall{{Name: "status", Input: json.RawMessage(`{"command":"pump one"}`)}}}},
		say("Pump one is fine."),
	}, Default: &model.Reply{Text: "Noted."}}, failsOn{name: "status", phrase: "never"})
	door := k.OpenDoor()
	k.Post("and the north gate") // a phone batch inside its pause: not this exchange
	k.Post("and the east gate")
	row := k.DoorPost(door, "how is the pump")
	// A retry of the same text while its exchange is queued is the same message (G295, G308).
	if again := k.DoorPost(door, "how is the pump"); again != row {
		t.Fatalf("a retry while queued wrote row %d beside row %d", again, row)
	}
	type result struct {
		ex  loop.Exchange
		err error
	}
	got := make(chan result, 1)
	go func() {
		ex, err := k.L.Await(ctx, row)
		got <- result{ex, err}
	}()
	gone, cancel := context.WithCancel(ctx)
	left := make(chan error, 1)
	go func() { _, err := k.L.Await(gone, row); left <- err }()
	cancel()
	if err := <-left; err == nil {
		t.Fatal("a caller that went got an answer")
	}
	select {
	case r := <-got:
		t.Fatalf("the hook reported before the exchange ran: %+v %v", r.ex, r.err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := k.L.Step(ctx); err != nil {
		t.Fatal(err)
	}
	r := <-got
	if r.err != nil || r.ex.Failed != nil || r.ex.From != 1 || r.ex.To != 2 || fmt.Sprint(r.ex.Messages) != "[Looking at the pump. Pump one is fine.]" {
		t.Fatalf("the hook reported %+v (%v); want turns 1 to 2 with both rounds' messages in order", r.ex, r.err)
	}
	if again, err := k.L.Await(ctx, row); err != nil || fmt.Sprint(again) != fmt.Sprint(r.ex) {
		t.Fatalf("a later wait on the ended exchange read %+v (%v)", again, err)
	}
	// The phone batch's exchange ends every message it took, not its first alone.
	k.Clock.Advance(2 * time.Minute)
	k.Run()
	var taken, ended int
	k.S.DB.QueryRow(`SELECT COUNT(turn), COUNT(ended) FROM owner_messages WHERE device='kit'`).Scan(&taken, &ended)
	if taken != 2 || ended != 2 {
		t.Fatalf("a phone batch of 2: %d taken, %d ended", taken, ended)
	}
	// A retry of the same text once its exchange has ended is a new message.
	if again := k.DoorPost(door, "how is the pump"); again == row {
		t.Fatal("the same text after its exchange ended attached to it")
	}

	// Every attempt fails (a refusal no route retries); the row stays queued, as a phone's
	// does, and each attempt tells whoever waits on it.
	var faults []*model.Step
	for i := 0; i < 5; i++ {
		faults = append(faults, &model.Step{Error: &model.Fault{Status: 401}})
	}
	k = kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}, Steps: faults})
	door = k.OpenDoor()
	row = k.DoorPost(door, "how is the pump")
	go func() {
		ex, err := k.L.Await(ctx, row)
		got <- result{ex, err}
	}()
	for i := 0; ; i++ {
		k.L.Step(ctx)
		select {
		case r = <-got:
		case <-time.After(200 * time.Millisecond):
			if i < 4 {
				continue
			}
			t.Fatal("a failed exchange left its waiter waiting")
		}
		break
	}
	if r.err != nil || r.ex.Failed == nil || r.ex.Failed.State != "failed" || r.ex.Failed.Tool != "model" {
		t.Fatalf("a model that failed: the hook reported %+v (%v)", r.ex, r.err)
	}
	var summary string
	k.S.DB.QueryRow(`SELECT json_extract(body, '$.summary') FROM events WHERE type='step' AND json_extract(body, '$.state')='failed' ORDER BY id DESC LIMIT 1`).Scan(&summary)
	if summary == "" || r.ex.Failed.Summary != summary {
		t.Fatalf("the hook's failure says %q, the step the app shows says %q", r.ex.Failed.Summary, summary)
	}
}

// TP-09, TP-07, n.loop D125: a held entry line is settled when an owner message quotes it
// or retraces it in words as a reply retraces a question, so a door message, which carries
// no quote, settles one by retracing it; a message that retraces nothing leaves it held.
func TestHeldLineSettledByRetrace(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `entry`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "entry", Input: json.RawMessage(`{"lines":[{"text":"Dale quoted twelve inch culvert pipe for the north ditch"},{"text":"Marisol wants the hydraulic coupler shipped Friday"}]}`)}}}},
		say("Written."),
	}, Default: &model.Reply{Text: "Noted."}})
	door := k.OpenDoor()
	k.Say("write the day's entry")
	held := func() string {
		rows, _ := k.S.DB.Query(`SELECT settled_turn IS NULL FROM entry_lines ORDER BY id`)
		defer rows.Close()
		var out []bool
		for rows.Next() {
			var h bool
			rows.Scan(&h)
			out = append(out, h)
		}
		return fmt.Sprint(out)
	}
	if h := held(); h != "[true true]" {
		t.Fatalf("the entry's lines held: %s", h)
	}
	k.DoorSay(door, "the fence posts by the barn lean a little")
	if h := held(); h != "[true true]" {
		t.Fatalf("a door message retracing no line settled one: %s", h)
	}
	k.DoorSay(door, "Dale quoted twelve inch culvert pipe for the north ditch, go with it")
	if h := held(); h != "[false true]" {
		t.Fatalf("a door message retracing the first line: held %s, want it settled", h)
	}
}

// G308, TP-07, n.loop D113: what a message settles is what the agent sent since the owner's
// last exchange, the newest turn an owner message was taken at, whatever order messages
// were taken in. A door message opens ahead of a phone message still in its pause; once the
// phone's message has been answered (the owner went on: grounding), a later phone message
// redoing another step charges nothing the door's exchange sent.
func TestRedoSinceTheOwnersLastExchange(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `restart the web server`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "run", Input: []byte(`{"command":"systemctl restart nginx"}`)}}}},
		{Match: `ok`, Reply: &model.Reply{Text: "Restarted."}},
		{Match: `culvert`, Reply: &model.Reply{Text: "Holding."}},
		{Match: `rotate the logs`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "run", Input: []byte(`{"command":"systemctl restart logrotate"}`)}}}},
		{Match: `ok`, Reply: &model.Reply{Text: "Rotated."}},
	}, Default: &model.Reply{Text: "Glad to."}}, failsOn{name: "run", phrase: "never"})
	door := k.OpenDoor()
	k.Post("is the culvert holding")          // inside its pause
	k.DoorSay(door, "restart the web server") // opens at once, ahead of it
	k.Clock.Advance(core.Defaults.UsualGap)
	k.Run() // the phone's message is answered: the door's call is settled
	k.Say("now rotate the logs")
	if n, calls := redos(k); n != 0 {
		t.Fatalf("a later phone message charged the door exchange's call, which the owner's message in between had settled: %d redos %v", n, calls)
	}
}

// G308, AG-10, n.loop D113: with a phone message in its pause and two door messages queued
// on one wake, the running loop opens the second door message as soon as the first's
// exchange ends, not when the phone's pause ends.
func TestQueuedDoorMessageWaitsNoPause(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
	door := k.OpenDoor()
	now := k.Clock.Now().UTC().Format(time.RFC3339Nano)
	if _, err := k.S.DB.Exec(`INSERT INTO owner_messages(device, client_msg_id, text, sent_at, received_at) VALUES('kit', 'P1', 'is the culvert holding', ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"what did Dale say about the culvert pipe", "and when is the gravel coming"} {
		if _, err := k.L.DoorMessage(ctx, door, text); err != nil {
			t.Fatal(err)
		}
	}
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { k.L.Run(rctx); close(done) }()
	defer func() { cancel(); <-done; k.L.Wait() }()
	deadline := time.Now().Add(20 * time.Second) // a test's bound on real time; the loop's clock stands still
	for k.Turns() < 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := fmt.Sprint(ownerWords(t, k, 1)); k.Turns() < 2 || got != "[what did Dale say about the culvert pipe]" {
		t.Fatalf("with the phone's pause not passed, the running loop sealed %d turns (the first holding %s); want both door messages answered", k.Turns(), got)
	}
	if got := fmt.Sprint(ownerWords(t, k, 2)); got != "[and when is the gravel coming]" {
		t.Fatalf("the second turn holds %s", got)
	}
}

// G308, AG-10: messages open in the order they arrived among those ready: a phone batch
// whose pause has passed opens with the phone messages that arrived before the door message
// waiting, then the door message, then the phone message that came after it.
func TestMessagesOpenInArrivalOrder(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
	door := k.OpenDoor()
	now := k.Clock.Now().UTC().Format(time.RFC3339Nano)
	phone := func(id, text string) {
		if _, err := k.S.DB.Exec(`INSERT INTO owner_messages(device, client_msg_id, text, sent_at, received_at) VALUES('kit', ?, ?, ?, ?)`, id, text, now, now); err != nil {
			t.Fatal(err)
		}
	}
	phone("P1", "is the culvert holding")
	if _, err := k.L.DoorMessage(ctx, door, "what did Dale say about the culvert pipe"); err != nil {
		t.Fatal(err)
	}
	phone("P2", "and the north ditch")
	k.Clock.Advance(core.Defaults.UsualGap)
	k.Run()
	want := []string{"[is the culvert holding]", "[what did Dale say about the culvert pipe]", "[and the north ditch]"}
	for i, w := range want {
		if k.Turns() != len(want) {
			t.Fatalf("%d turns, want %d", k.Turns(), len(want))
		}
		if got := fmt.Sprint(ownerWords(t, k, i+1)); got != w {
			t.Fatalf("turn %d holds %s, want %s", i+1, got, w)
		}
	}
}
