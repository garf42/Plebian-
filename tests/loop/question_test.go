package loop_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// TP-07, n.loop D40, D41, D42: a question closes when the owner's reply retraces it, or,
// when the reply is too short to retrace anything, if it is the newest one open. A reply
// that does neither closes nothing, and a short one closes only the newest. Each question
// a reply closes adds the time it stayed open to the question pool, the held-loop
// release's line.
func TestQuestionClosedByReply(t *testing.T) {
	ask := func(match, q string) *model.Step {
		return &model.Step{Match: match, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "ask", Input: json.RawMessage(`{"question":"` + q + `"}`)}}}}
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		ask(`which host runs the web server`, "Which host runs the web server now?"),
		{Match: `asked`, Reply: &model.Reply{Text: "Asked."}},
		ask(`when the gravel truck comes`, "When does the gravel truck come?"),
		{Match: `asked`, Reply: &model.Reply{Text: "Asked."}},
	}, Default: &model.Reply{Text: "Noted."}})
	k.Say("ask me which host runs the web server")
	k.Say("and ask me when the gravel truck comes")
	if s := fmt.Sprint(openLoops(k, "question")); s != "[true true]" {
		t.Fatalf("a reply that only asked for another question closed one: %s", s)
	}
	k.Say("the fence posts by the north gate lean a little")
	if s := fmt.Sprint(openLoops(k, "question")); s != "[true true]" {
		t.Fatalf("a reply that retraces neither question, long enough to, closed one: %s", s)
	}
	k.Say("Tuesday morning")
	if s := fmt.Sprint(openLoops(k, "question")); s != "[true false]" {
		t.Fatalf("a reply too short to retrace anything: questions open %s, want the newest closed", s)
	}
	k.Say("host two runs the web server now")
	if s := fmt.Sprint(openLoops(k, "question")); s != "[false false]" {
		t.Fatalf("a reply retracing the older question: questions open %s", s)
	}
	var pool string
	k.S.DB.QueryRow(`SELECT value FROM settings WHERE key='loop_held question'`).Scan(&pool)
	var n int
	fmt.Sscan(pool, &n)
	var closed int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE type='question' AND json_extract(body, '$.state')='closed'`).Scan(&closed)
	if n != 2 || closed != 2 {
		t.Fatalf("the question pool holds %d samples and %d question items closed, want 2 each", n, closed)
	}
	// G188: a reply under the median line that retraces a question closes what it
	// retraces, here the older question, not the newest one open.
	k = kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		ask(`culvert pipe size`, "Which culvert pipe size?"),
		{Match: `asked`, Reply: &model.Reply{Text: "Asked."}},
		ask(`when the gravel truck comes`, "When does the gravel truck come?"),
		{Match: `asked`, Reply: &model.Reply{Text: "Asked."}},
	}, Default: &model.Reply{Text: "Noted."}})
	k.Say("ask me the culvert pipe size")
	k.Say("and ask me when the gravel truck comes")
	k.Say("twelve, culvert pipe size")
	if s := fmt.Sprint(openLoops(k, "question")); s != "[false true]" {
		t.Fatalf("a reply of four words retracing the older question: questions open %s, want the older closed", s)
	}
}
