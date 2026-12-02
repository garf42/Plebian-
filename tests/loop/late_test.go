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
// it, which the agent neither runs nor changes, turns it down. Each closing adds the time
// the loop stayed open to the question pool, a draft's as a question's, so the line moves
// out to the longest of them.
func TestLateReplyRead(t *testing.T) {
	s := &sends{}
	invoice := `{"to":"bob@example.test","body":"the culvert invoice"}`
	receipt := `{"to":"dale@quarry.example","body":"the gravel receipt"}`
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
