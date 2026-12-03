package loop_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// TP-07, n.loop D66: a question the release closed past its line is closed once. A short
// unrelated reply then reads it as the newest loop open as the reply arrived, and closing
// it again would emit a second closed item and add a sample to the question pool, the
// line the release reads, that no answer gave.
func TestReleasedQuestionClosedOnce(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `when the gravel truck comes`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "ask", Input: json.RawMessage(`{"question":"When does the gravel truck come?"}`)}}}},
		{Match: `asked`, Reply: &model.Reply{Text: "Asked."}},
	}, Default: &model.Reply{Text: "Noted."}})
	line := 10 * time.Minute
	pool := fmt.Sprintf("%d %d", k.L.P.ColdStart, int64(line))
	if _, err := k.S.DB.Exec(`INSERT INTO settings(key, value) VALUES('loop_held question', ?)`, pool); err != nil {
		t.Fatal(err)
	}
	k.Say("ask me when the gravel truck comes")
	k.Clock.Advance(time.Hour)
	k.Say("Tuesday morning")
	var closed int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE type='question' AND json_extract(body, '$.state')='closed'`).Scan(&closed)
	if s := fmt.Sprint(openLoops(k, "question")); s != "[false]" || closed != 1 || k.S.Setting(ctx, "loop_held question") != pool {
		t.Fatalf("a question an hour past its line of %v, then a short reply: open %s, %d closed items, the question pool %q (was %q)", line, s, closed, k.S.Setting(ctx, "loop_held question"), pool)
	}
}
