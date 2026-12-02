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
