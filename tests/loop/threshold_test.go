package loop_test

import (
	"strings"
	"testing"

	"plebian/server/core"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// D14 (n.loop), TP-02 step 11, AG-01: a sub-agent reads a tool's output when that tool's
// readings have run longer than the median line, or it has none yet; its notes are the
// call's reading (exit code and marks kept) and the output is kept as a reading of the
// call. A tool whose readings run within the median line goes in as it is; the harness's
// own record calls are never read by a sub-agent.
func TestSubAgentThreshold(t *testing.T) {
	long := strings.Repeat("worker 7 restarted after error E42 in the queue\n", 40)
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("logs", `{"x":"today"}`), call("status", `{"x":"web"}`), call("status", `{"x":"db"}`),
		call("logs", `{"x":"yesterday"}`), call("ask", `{"question":"restart the queue?"}`), say("done"),
	}}, echo{name: "logs", out: long, outside: true, class: tools.Read}, echo{name: "status", out: "up", class: tools.Read})
	k.Sub.SetScript(model.Script{Default: &model.Reply{Text: "Notes: worker 7 keeps restarting after error E42."}})
	k.Say("check the logs and the status")
	var readings []core.Part
	for n := 1; n <= k.Turns(); n++ {
		sh, _ := k.S.Turn(ctx, int64(n))
		for _, p := range sh.Parts {
			if p.Kind == core.PartReading {
				readings = append(readings, p)
			}
		}
	}
	if len(readings) != 5 {
		t.Fatalf("%d readings", len(readings))
	}
	byNotes := func(p core.Part) bool {
		return strings.HasPrefix(string(p.Text), "read by a sub-agent") && strings.Contains(string(p.Text), "error E42.")
	}
	logs1, status1, status2, logs2, ask := readings[0], readings[1], readings[2], readings[3], readings[4]
	if !byNotes(logs1) || !byNotes(status1) || !byNotes(logs2) {
		t.Fatalf("not read by a sub-agent: first logs %v, first status (none yet) %v, logs again (long) %v", byNotes(logs1), byNotes(status1), byNotes(logs2))
	}
	if string(status2.Text) != "up" || strings.Contains(string(ask.Text), "sub-agent") {
		t.Fatalf("read by a sub-agent though short or a record: status %q, ask %q", status2.Text, ask.Text)
	}
	if f := strings.Fields(logs2.Meta); len(f) < 4 || f[3] != "1" {
		t.Fatalf("the notes lost the output's outside mark: %q", logs2.Meta)
	}
	for _, r := range k.Requests() {
		if strings.Contains(string(r), "worker 7 restarted") {
			t.Fatal("a long tool output reached the main request whole")
		}
	}
	var kept int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM sub_readings WHERE tool IN ('logs','status')`).Scan(&kept)
	if kept != 3 || len(k.SubRequests()) != 3 {
		t.Fatalf("outputs kept as readings %d, sub-agent requests %d", kept, len(k.SubRequests()))
	}
}
