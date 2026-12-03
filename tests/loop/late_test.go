package loop_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// pool is a held-loop pool as the settings row keeps it: how many loops closed and the
// longest any stayed open.
func pool(k *kit.Kit, key string) (int, time.Duration) {
	var n int
	var longest time.Duration
	fmt.Sscan(k.S.Setting(ctx, "loop_held "+key), &n, &longest)
	return n, longest
}

// TP-07, n.loop D53, D54, D55: the held-loop release reads the owner's reply first. The
// question pool holds the cold start's twenty samples, the longest ten minutes, so the
// line is ten minutes. An approval an hour after the draft was shown runs the drafted
// bytes (the draft settles as drafted; nothing is drafted anew); a reply an hour after a
// question retracing it closes it as answered; a reply an hour after a draft retracing
// it, which the agent neither runs nor changes, turns it down; a reply that leads the
// agent to change a draft four hours old settles it changed. Each closing adds the time
// the loop stayed open to the question pool, a draft's as a question's, so the line moves
// out to the longest of them.
func TestLateReplyRead(t *testing.T) {
	s := &sends{}
	invoice := `{"to":"bob@example.test","body":"the culvert invoice"}`
	receipt := `{"to":"dale@quarry.example","body":"the gravel receipt"}`
	quote, requote := `{"to":"carl@example.test","body":"quote A"}`, `{"to":"carl@example.test","body":"quote B"}`
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `post bob the invoice`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(invoice)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted."}},
		{Match: `yes go ahead`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(invoice)}}}},
		{Match: `sent`, Reply: &model.Reply{Text: "Sent."}},
		ask(`which host runs the web server`, "Which host runs the web server now?"),
		{Match: `asked`, Reply: &model.Reply{Text: "Asked."}},
		{Match: `host two runs the web server`, Reply: &model.Reply{Text: "Noted: host two."}},
		{Match: `post dale the receipt`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(receipt)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted."}},
		{Match: `do not send dale`, Reply: &model.Reply{Text: "Left it."}},
		{Match: `post carl the quote`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(quote)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted."}},
		{Match: `make it quote B`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(requote)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted again."}},
	}, Default: &model.Reply{Text: "Nothing new."}}, s)
	const line = 10 * time.Minute
	k.S.SetSetting(ctx, "loop_held question", fmt.Sprintf("20 %d", int64(line)))

	k.Say("post bob the invoice for the culvert")
	k.Clock.Advance(time.Hour)
	k.Say("yes go ahead")
	n, longest := pool(k, "question")
	if got, states := tallyOf(k, "mail_send bob@example.test"), draftStates(k); fmt.Sprint(states) != "[ran]" || got != (tally{drafts: 1, asDrafted: 1}) || len(s.sent()) != 1 {
		t.Fatalf("an approval an hour after the draft was shown, past the ten-minute line: drafts %v, tally %+v, sent %d", states, got, len(s.sent()))
	}
	if n != 21 || longest < time.Hour {
		t.Fatalf("the draft run as drafted after an hour: the question pool holds %d samples, the longest %v; want 21, an hour or more", n, longest)
	}

	k.Say("ask me which host runs the web server")
	k.Clock.Advance(2 * time.Hour)
	k.Say("host two runs the web server now")
	n, longest = pool(k, "question")
	if fmt.Sprint(openLoops(k, "question")) != "[false]" || n != 22 || longest < 2*time.Hour {
		t.Fatalf("a reply two hours after the question, retracing it: questions open %v, the question pool %d samples, the longest %v; want it answered, 22, two hours or more", openLoops(k, "question"), n, longest)
	}

	k.Say("post dale the receipt for the gravel")
	k.Clock.Advance(3 * time.Hour)
	k.Say("do not send dale@quarry.example the gravel receipt")
	n, longest = pool(k, "question")
	var fails int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM outcomes WHERE kind='draft' AND success=0`).Scan(&fails)
	if got, states := tallyOf(k, "mail_send dale@quarry.example"), draftStates(k); fmt.Sprint(states) != "[ran declined]" || got != (tally{drafts: 1, turnedDown: 1}) || fails != 1 || n != 23 || longest < 3*time.Hour {
		t.Fatalf("a reply three hours after the draft, retracing it: drafts %v, tally %+v, %d draft failures, the question pool %d samples, the longest %v", states, got, fails, n, longest)
	}

	k.Say("post carl the quote for the fence")
	k.Clock.Advance(4 * time.Hour)
	k.Say("make it quote B")
	n, longest = pool(k, "question")
	if got, states := tallyOf(k, "mail_send carl@example.test"), draftStates(k); fmt.Sprint(states) != "[ran declined failed waiting]" || got != (tally{drafts: 2, changed: 1}) || n != 24 || longest < 4*time.Hour {
		t.Fatalf("a reply four hours after the draft leading the agent to change it: drafts %v, tally %+v, the question pool %d samples, the longest %v; want it changed, 24, four hours or more", states, got, n, longest)
	}
}

// ask is a step on which the agent asks the owner a question.
func ask(match, q string) *model.Step {
	return &model.Step{Match: match, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "ask", Input: json.RawMessage(`{"question":"` + q + `"}`)}}}}
}

// TP-07, n.loop D56: a draft the release closed, past its line, is closed unsettled; the
// owner's later message leading the agent to redo its step settles nothing of it: no
// redo outcome on its call, and its step's tally counts no change, so the tally and the
// outcomes agree. The release runs in a turn a question code raises opened, a day and an
// hour after the draft was shown (the cold start's line is a day).
func TestReleasedDraftRedone(t *testing.T) {
	s := &sends{}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `post bob the invoice`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(`{"to":"bob@example.test","body":"invoice A"}`)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted."}},
		{Match: `make it invoice B`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(`{"to":"bob@example.test","body":"invoice B"}`)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted again."}},
	}, Default: &model.Reply{Text: "Nothing new."}}, s)
	const st = "mail_send bob@example.test"
	k.Say("post bob the invoice for the culvert")
	k.Clock.Advance(25 * time.Hour)
	if err := k.L.Enqueue(ctx, "question", "the mail feed has been quiet longer than it has ever been"); err != nil {
		t.Fatal(err)
	}
	k.Run()
	if states := draftStates(k); fmt.Sprint(states) != "[released]" {
		t.Fatalf("a day and an hour on, a question's turn: drafts %v, want the draft released", states)
	}
	k.Say("make it invoice B")
	var redos int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM outcomes WHERE kind='redo' AND call_id=(SELECT call_id FROM drafts WHERE id=1)`).Scan(&redos)
	if got, states := tallyOf(k, st), draftStates(k); fmt.Sprint(states) != "[released waiting]" || got != (tally{drafts: 2}) || redos != 0 {
		t.Fatalf("the owner led the agent to redo the released draft's step: drafts %v, tally %+v, %d redo outcomes on its call", states, got, redos)
	}
}

// TP-07, n.loop D57: a reply too short to retrace anything answers the newest loop open as
// it arrived, read once the release has run. A short approval of the newest draft, which
// the agent's next move runs as drafted, is that draft's answer: an older question the
// owner has not answered stays open and adds no sample to the question pool; the draft's
// open time is the only sample.
func TestShortApprovalAnswersItsDraft(t *testing.T) {
	s := &sends{}
	invoice := `{"to":"bob@example.test","body":"the culvert invoice"}`
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		ask(`which host runs the web server`, "Which host runs the web server now?"),
		{Match: `asked`, Reply: &model.Reply{Text: "Asked."}},
		{Match: `post bob the invoice`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(invoice)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted."}},
		{Match: `yes go ahead`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(invoice)}}}},
		{Match: `sent`, Reply: &model.Reply{Text: "Sent."}},
	}, Default: &model.Reply{Text: "Nothing new."}}, s)
	k.Say("ask me which host runs the web server")
	k.Say("post bob the invoice for the culvert work please")
	k.Say("yes go ahead")
	n, _ := pool(k, "question")
	if states, open := draftStates(k), openLoops(k, "question"); fmt.Sprint(states) != "[ran]" || len(s.sent()) != 1 || fmt.Sprint(open) != "[true]" || n != 1 {
		t.Fatalf("a short approval of the newest draft, an older question open: drafts %v, sent %d, questions open %v, the question pool %d samples; want [ran], 1, [true], 1", states, len(s.sent()), open, n)
	}
}

// TP-07, n.loop D54: a redline is released on its step's line whoever opens the exchange;
// no reply of the owner's closes a redline, so its release waits for none. A restart that
// failed a day and an hour ago (the cold start's line is a day) is released as the
// owner's message opens a turn, before the agent's next move succeeds on the step: the
// success finds it closed and adds no sample to the step's pool.
func TestRedlineReleasedAsOwnerWrites(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("run", `{"command":"systemctl restart fail"}`), say("It failed."),
		call("run", `{"command":"systemctl restart ok"}`), say("Restarted."),
	}, Default: &model.Reply{Text: "Nothing new."}}, failsOn{name: "run", phrase: "fail"})
	k.L.OwnClock = map[string]bool{"run": true} // the restarts open no clock turns here
	k.Say("restart the web server")
	k.Clock.Advance(25 * time.Hour)
	k.Say("restart the web server once more please")
	n, longest := pool(k, "redline run systemctl")
	if open := openLoops(k, "redline"); fmt.Sprint(open) != "[false]" || n != 0 {
		t.Fatalf("a redline a day and an hour old as the owner wrote, then the step succeeded: redlines open %v, its step's pool %d samples, the longest %v; want it released, no sample", open, n, longest)
	}
}
