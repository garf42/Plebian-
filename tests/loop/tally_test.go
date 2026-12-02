package loop_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"plebian/server/models"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// composing is an outside change drafted as the exact bytes it would send, as mail_send
// is (feeds.SendTool): its payload no longer names the step the call was drafted under.
type composing struct{ sends }

func (c *composing) Def() models.Tool {
	d := c.sends.Def()
	d.Name = "post"
	return d
}

func (c *composing) Compose(_ context.Context, in json.RawMessage) (json.RawMessage, string, error) {
	var x struct{ To, Body string }
	if err := json.Unmarshal(in, &x); err != nil {
		return nil, "", err
	}
	raw := "To: " + x.To + "\r\n\r\n" + x.Body + "\r\n"
	out, _ := json.Marshal(map[string]string{"raw": raw})
	return out, raw, nil
}

// tally is a step's row of the standing table: drafts shown, and how the owner settled
// them.
type tally struct{ drafts, asDrafted, changed, turnedDown int }

func tallyOf(k *kit.Kit, st string) tally {
	var t tally
	k.S.DB.QueryRow(`SELECT drafts, as_drafted, changed, turned_down FROM standing WHERE step=?`, st).Scan(&t.drafts, &t.asDrafted, &t.changed, &t.turnedDown)
	return t
}

func draftStates(k *kit.Kit) []string {
	rows, err := k.S.DB.Query(`SELECT state FROM drafts ORDER BY id`)
	if err != nil {
		k.T.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

// TP-07, n.loop D37, D38, D39: the tally shown with each draft counts every draft of its
// step, the first included, and how the owner settled each: run as drafted, changed (the
// agent's next move redid the step: the draft failed) and turned down (the owner's reply
// closed the draft and the agent neither ran nor changed it: the draft failed). A composed
// draft counts under the step it was drafted under, whatever its payload names.
func TestDraftTally(t *testing.T) {
	c := &composing{}
	invoiceB := `{"to":"bob@example.test","body":"invoice B"}`
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `post bob the invoice`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "post", Input: json.RawMessage(`{"to":"bob@example.test","body":"invoice A"}`)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted."}},
		{Match: `make it invoice B`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "post", Input: json.RawMessage(invoiceB)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted again."}},
		{Match: `send it`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "post", Input: json.RawMessage(invoiceB)}}}},
		{Match: `sent`, Reply: &model.Reply{Text: "Sent."}},
		{Match: `post bob the receipt`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "post", Input: json.RawMessage(`{"to":"bob@example.test","body":"the receipt"}`)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted."}},
		{Match: `no, leave it`, Reply: &model.Reply{Text: "Left it."}},
	}, Default: &model.Reply{Text: "ok"}}, c)
	const st = "post bob@example.test"
	k.Say("post bob the invoice for the culvert")
	if got := tallyOf(k, st); got != (tally{drafts: 1}) {
		t.Fatalf("the step's first draft: tally %+v, want 1 draft", got)
	}
	k.Say("make it invoice B")
	k.Say("send it")
	if got := tallyOf(k, st); got != (tally{drafts: 2, asDrafted: 1, changed: 1}) {
		t.Fatalf("a draft changed, then one run as drafted: tally %+v (drafts %v)", got, draftStates(k))
	}
	k.Say("post bob the receipt for the culvert too")
	k.Say("no, leave it")
	got, states := tallyOf(k, st), draftStates(k)
	if got != (tally{drafts: 3, asDrafted: 1, changed: 1, turnedDown: 1}) || len(states) != 3 || states[2] != "declined" {
		t.Fatalf("the owner turned the third draft down: tally %+v, drafts %v", got, states)
	}
	var fails int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM outcomes WHERE kind='draft' AND success=0 AND call_id=(SELECT call_id FROM drafts WHERE id=3)`).Scan(&fails)
	if fails != 1 {
		t.Fatalf("the turned-down draft settled %d failures on its call, want 1", fails)
	}
	if s := c.sent(); len(s) != 1 || string(s[0]) != `{"raw":"To: bob@example.test\r\n\r\ninvoice B\r\n"}` {
		t.Fatalf("sent %q, want the second draft's bytes once", s)
	}
	// The browser's held requests are a draft of step browser_send, counted like any. The
	// thread holds the call that would send them, as a browse task's reading does.
	var next int64
	k.S.DB.QueryRow(`SELECT MAX(id)+1 FROM drafts`).Scan(&next)
	wording := []byte(fmt.Sprintf(`browser_send {"held":%d}`, next))
	k.Say(fmt.Sprintf("what would %s send for the culvert order", wording))
	held, err := k.L.HeldDraft(ctx, "POST https://shop.example/cart")
	if err != nil || held != next {
		t.Fatalf("held draft %d (%v), want %d", held, err, next)
	}
	if got := tallyOf(k, "browser_send"); got != (tally{drafts: 1}) {
		t.Fatalf("the browser's held requests: tally %+v, want 1 draft", got)
	}
	// n.loop D49: turned down, they fail as any draft does, but their call is the harness's
	// ({"held":N}), never words the agent wrote, so no wording takes the blame.
	before := k.L.R.Trust(ctx, wording)
	k.Say("not those")
	var heldFails int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM outcomes WHERE kind='draft' AND success=0 AND call_id=''`).Scan(&heldFails)
	if got, after := tallyOf(k, "browser_send"), k.L.R.Trust(ctx, wording); got != (tally{drafts: 1, turnedDown: 1}) || heldFails != 1 || after != before {
		t.Fatalf("the owner turned the held requests down: tally %+v, %d failures, the held call's words' record %.3f, then %.3f", got, heldFails, before, after)
	}
}
