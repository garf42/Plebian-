package loop_test

import (
	"fmt"
	"testing"
	"time"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// open is whether each loop of a kind is still open, in the order opened.
func openLoops(k *kit.Kit, kind string) []bool {
	rows, err := k.S.DB.Query(`SELECT closed_turn IS NULL FROM loops WHERE kind=? ORDER BY id`, kind)
	if err != nil {
		k.T.Fatal(err)
	}
	defer rows.Close()
	var out []bool
	for rows.Next() {
		var o bool
		rows.Scan(&o)
		out = append(out, o)
	}
	return out
}

func stillOpen(k *kit.Kit) string {
	return fmt.Sprintf("redlines %v, questions %v, orders %v", openLoops(k, "redline"), openLoops(k, "question"), openLoops(k, "order"))
}

// TP-07, cold start, n.loop D32, D33, D35: a loop left open longer than any loop of its
// step, or any question, has stayed open is released; until the store has its own
// samples, a loop is held a day. A kept order is only the owner's to close. Nothing is
// released while no turn is taken (TP-T15). The owner's messages here neither retrace the
// question nor run shorter than the median line, so no reply closes it (TP-07).
func TestHeldLoopReleased(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("run", `{"command":"systemctl restart nginx"}`),
		{Match: `Access denied`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "ask", Input: []byte(`{"question":"Which host runs the web server now?"}`)}}}},
		{Match: `asked`, Reply: &model.Reply{Text: "It failed; I asked which host."}},
		{Match: `backups`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "keep", Input: []byte(`{"words":"keep the backups going every night"}`)}}}},
		{Match: `kept`, Reply: &model.Reply{Text: "Kept."}},
	}, Default: &model.Reply{Text: "Nothing new."}}, failsOn{name: "run", phrase: "restart nginx"})
	k.Say("restart the web server")
	k.Say("keep the backups going every night")
	if s := stillOpen(k); s != "redlines [true], questions [true], orders [true]" {
		t.Fatalf("before any wait: %s", s)
	}
	k.Clock.Advance(23 * time.Hour)
	k.Say("how are the fence posts holding up this week")
	if s := stillOpen(k); s != "redlines [true], questions [true], orders [true]" {
		t.Fatalf("held under a day, at the cold start: %s", s)
	}
	k.Clock.Advance(48 * time.Hour)
	if err := k.L.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if s := stillOpen(k); s != "redlines [true], questions [true], orders [true]" {
		t.Fatalf("released with no turn taken: %s", s)
	}
	k.Say("anything else on the list for the yard today")
	if s := stillOpen(k); s != "redlines [false], questions [false], orders [true]" {
		t.Fatalf("held past a day: %s, want the redline and the question released and the order kept", s)
	}
	var closed int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE type='question' AND json_extract(body, '$.state')='closed'`).Scan(&closed)
	if closed != 1 {
		t.Fatalf("the released question's item was not closed (%d events)", closed)
	}
}

// TP-07, n.loop D48: a draft is a question, so one left waiting longer than any question
// has stayed open (a day at the cold start) is released as the next turn is taken: closed
// unsettled, no outcome and no tally, so a later short reply turns down nothing it did not
// see, and the agent repeating the call drafts it anew rather than running the old bytes.
func TestHeldDraftReleased(t *testing.T) {
	s := &sends{}
	invoice := `{"to":"bob@example.test","body":"the culvert invoice"}`
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `post bob the invoice`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(invoice)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted."}},
		{Match: `send bob that invoice`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(invoice)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted again."}},
	}, Default: &model.Reply{Text: "Nothing new."}}, s)
	const st = "mail_send bob@example.test"
	k.Say("post bob the invoice for the culvert")
	k.Clock.Advance(23 * time.Hour)
	k.Say("how are the fence posts holding up this week")
	if got := draftStates(k); len(got) != 1 || got[0] != "waiting" {
		t.Fatalf("held under a day, at the cold start: drafts %v", got)
	}
	k.Clock.Advance(49 * time.Hour)
	k.Say("good night")
	var fails, released int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM outcomes WHERE kind='draft'`).Scan(&fails)
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE type='draft' AND json_extract(body, '$.state')='released'`).Scan(&released)
	if got, states := tallyOf(k, st), draftStates(k); len(states) != 1 || states[0] != "released" || got != (tally{drafts: 1}) || fails != 0 || released != 1 {
		t.Fatalf("held three days, then a short reply: drafts %v, tally %+v, %d draft failures, %d released events", states, got, fails, released)
	}
	k.Say("send bob that invoice now please")
	if states := draftStates(k); len(states) != 2 || states[1] != "waiting" || len(s.sent()) != 0 {
		t.Fatalf("the agent repeated the released draft's call: drafts %v, sent %d", states, len(s.sent()))
	}
}

// TP-07, n.loop D48 (second form): a draft is released on the question pool's line, the
// store's own fit once the pool has the cold start's samples, not the cold start's day: a
// draft waiting past the longest any question has stayed open, though under a day, is
// released as an unrelated owner message's exchange ends.
func TestHeldDraftReleasedOnLearnedLine(t *testing.T) {
	s := &sends{}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `post bob the invoice`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(`{"to":"bob@example.test","body":"the culvert invoice"}`)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted."}},
	}, Default: &model.Reply{Text: "Nothing new."}}, s)
	line := 10 * time.Minute
	if _, err := k.S.DB.Exec(`INSERT INTO settings(key, value) VALUES('loop_held question', ?)`, fmt.Sprintf("%d %d", k.L.P.ColdStart, int64(line))); err != nil {
		t.Fatal(err)
	}
	k.Say("post bob the invoice for the culvert")
	k.Clock.Advance(time.Hour)
	k.Say("how are the fence posts holding up after all that rain this week")
	if states := draftStates(k); len(states) != 1 || states[0] != "released" || len(s.sent()) != 0 {
		t.Fatalf("a draft held an hour past the question pool's line of %v: drafts %v, sent %d", line, states, len(s.sent()))
	}
}

// TP-07, n.loop D34: once a step has the cold start's samples of how long its loops
// stayed open, a redline of that step is released past the longest of them; a step with
// no such history still holds its redline a day.
func TestHeldLineFitsItsStep(t *testing.T) {
	var steps []*model.Step
	for i := 0; i < 20; i++ {
		steps = append(steps, call("run", `{"command":"systemctl restart fail"}`), say("It failed."),
			call("run", `{"command":"systemctl restart ok"}`), say("Restarted."))
	}
	steps = append(steps, &model.Step{Reply: &model.Reply{ToolCalls: []model.ToolCall{
		{Name: "run", Input: []byte(`{"command":"systemctl restart fail"}`)},
		{Name: "run", Input: []byte(`{"command":"make deploy fail"}`)},
	}}}, say("Both failed."))
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "Nothing new."}}, failsOn{name: "run", phrase: "fail"})
	k.L.OwnClock = map[string]bool{"run": true} // the hourly restarts open no clock turns here
	for i := 0; i < 20; i++ {
		k.Say(fmt.Sprintf("restart the web server, try %d", i))
		k.Clock.Advance(time.Hour)
		k.Say(fmt.Sprintf("again, try %d", i))
	}
	if o := openLoops(k, "redline"); len(o) != 20 || o[19] {
		t.Fatalf("each restart's failure closed on its success: %v", o)
	}
	k.Say("restart the web server and deploy")
	k.Clock.Advance(2 * time.Hour)
	k.Say("status?")
	if o := openLoops(k, "redline"); len(o) != 22 || o[20] || !o[21] {
		t.Fatalf("redlines open %v: want the restart released past its step's longest (about an hour) and the deploy held a day", o[20:])
	}
}

// TP-07 circuit breaker and tool results, n.loop D89: a held repeat ran nothing, so the
// owner's word leading the agent to run its step with other arguments redoes the call it
// held. make fails, the agent repeats it word for word (held), and on the owner's next
// word runs make with other arguments: the redo settles the failed call, and its exit 2
// came before its step being redone (n=1, k=1).
func TestHeldRepeatRedoesTheCallItHeld(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("run", cmd("make build")), call("run", cmd("make build")), say("It failed."),
		call("run", cmd("make -B build")), say("Built."),
	}, Default: &model.Reply{Text: "Nothing new."}},
		shell{"make build": {Reading: []byte("make: *** [build] Error 2"), Exit: 2}, "make -B build": {Reading: []byte("built")}})
	k.L.OwnClock = map[string]bool{"run": true}
	k.Say("build it")
	var failed, held string
	k.S.DB.QueryRow(`SELECT call_id FROM calls WHERE state='failed'`).Scan(&failed)
	k.S.DB.QueryRow(`SELECT call_id FROM calls WHERE state='held'`).Scan(&held)
	if failed == "" || held == "" {
		t.Fatalf("make's failure %q and its repeat held %q: want both", failed, held)
	}
	k.Say("try again")
	n, r := counts(k, "run make", "exit 2")
	if c, ids := redos(k); c != 1 || ids[0] != failed || n != 1 || r != 1 {
		t.Fatalf("redos settled %v; exit 2 counts n=%d k=%d: want the failed call %s redone (not the held %s), n=1, k=1", ids, n, r, failed, held)
	}
}

// n.loop D101: a held repeat an older version wrote keeps no record of the call it was
// held against; it ran nothing, so the owner's word leading the agent to redo its step
// settles nothing as redone and credits nothing.
func TestHeldRepeatWithNoRecordRedoesNothing(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("run", cmd("make build")), call("run", cmd("make build")), say("It failed."),
		call("run", cmd("make -B build")), say("Built."),
	}, Default: &model.Reply{Text: "Nothing new."}},
		shell{"make build": {Reading: []byte("make: *** [build] Error 2"), Exit: 2}, "make -B build": {Reading: []byte("built")}})
	k.L.OwnClock = map[string]bool{"run": true}
	k.Say("build it")
	if res, err := k.S.DB.Exec(`UPDATE calls SET held_turn=NULL, held_id=NULL WHERE state='held'`); err != nil {
		t.Fatal(err)
	} else if c, _ := res.RowsAffected(); c != 1 {
		t.Fatalf("%d repeats held, want 1", c)
	}
	k.Say("try again")
	n, r := counts(k, "run make", "exit 2")
	if c, ids := redos(k); c != 0 || n != 1 || r != 0 {
		t.Fatalf("redos settled %v; exit 2 counts n=%d k=%d: want nothing redone by a held repeat with no record, n=1, k=0", ids, n, r)
	}
}
