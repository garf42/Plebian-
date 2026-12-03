package assemble_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"plebian/server/assemble"
	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// gatectl fails with a reading longer than any cut a composed line would make.
type gatectl struct{ reading []byte }

func (gatectl) Def() models.Tool {
	return models.Tool{Name: "gatectl", Description: "gatectl", Schema: tools.Schema(nil, map[string][2]string{"x": {"string", "x"}})}
}
func (gatectl) Class(json.RawMessage) tools.Class { return tools.Read }
func (gatectl) ReachesOut(json.RawMessage) bool   { return false }
func (g gatectl) Run(context.Context, json.RawMessage) (tools.Result, error) {
	return tools.Result{Reading: g.reading, Exit: 1}, nil
}

// D37 (n.assemble), TP-T3, TP-07: an open redline rides the spotlight as spans: the call
// that failed, byte for byte from its turn, and the reading it failed with, byte for byte
// from the turn that holds it (whole, or its first fragment and a gap marker), never a
// line the harness composed from them. While the reading is the inbound beside the
// spotlight, the call rides alone.
func TestOpenRedlineIsSpans(t *testing.T) {
	var reading bytes.Buffer
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&reading, "gate %d: motor stalled at 40%%, limit switch open\n", i)
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `open the north gate`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "gatectl", Input: json.RawMessage(`{"x":"open north gate 4"}`)}}}},
		{Match: `motor stalled`, Reply: &model.Reply{Text: "The gate motor stalled."}},
	}, Default: &model.Reply{Text: "noted"}}, gatectl{reading.Bytes()})
	k.Say("open the north gate")
	var callTurn int64
	k.S.DB.QueryRow(`SELECT turn FROM calls WHERE tool='gatectl'`).Scan(&callTurn)
	sh, err := k.S.Turn(ctx, callTurn)
	if err != nil {
		t.Fatal(err)
	}
	var call []byte
	for _, p := range sh.Parts {
		if p.Kind == core.PartCall {
			call = p.Text
		}
	}
	open := fmt.Sprintf(`<open kind="redline" turn="%d" tool="gatectl">%s</open>`, callTurn, call)
	reqs := k.Requests()
	if s := lastSpotlight(reqs[len(reqs)-1]); !strings.Contains(s, open) || strings.Contains(s, "<redline ") {
		t.Fatalf("with the failed reading the inbound, the spotlight does not carry the failed call alone, byte for byte from turn %d: %s", callTurn, s)
	}
	k.Say("what happened at the gate")
	reqs = k.Requests()
	s := lastSpotlight(reqs[len(reqs)-1])
	if !strings.Contains(s, open) {
		t.Fatalf("the open redline does not carry the failed call byte for byte from turn %d: %s", callTurn, s)
	}
	head := fmt.Sprintf(`<redline turn="%d">`, callTurn+1)
	i := strings.Index(s, head)
	if i < 0 {
		t.Fatalf("the open redline does not carry the reading it failed with from turn %d: %s", callTurn+1, s)
	}
	red := s[i+len(head):]
	red = red[:strings.Index(red, "</redline>")]
	// The reading as its turn holds it (here a sub-agent's notes on the tool's output).
	rt, err := k.S.Turn(ctx, callTurn+1)
	if err != nil {
		t.Fatal(err)
	}
	var sealed []byte
	for _, p := range rt.Parts {
		if p.Kind == core.PartReading {
			sealed = p.Text
		}
	}
	if len(sealed) <= 400 || !bytes.Contains(sealed, []byte("motor stalled")) {
		t.Fatalf("turn %d holds no reading of the failed call longer than a composed line's cut: %q", callTurn+1, sealed)
	}
	if red != string(sealed) {
		t.Fatalf("the open redline's reading, room to spare, is not turn %d's whole: %q", callTurn+1, red)
	}
}

// D37 (n.assemble), TP-T3, TP-08: an open redline whose reading does not fit the
// spotlight's room rides as the reading's first fragment, byte for byte as the grammar
// cut it, and a gap marker counting every fragment left out: never another cut, another
// fragment or a count of anything else.
func TestOpenRedlineCutIsFirstFragment(t *testing.T) {
	var reading bytes.Buffer
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&reading, "gate %d: motor stalled at %d%%, limit switch open on the north rail\n", i, 40+i%50)
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `open the north gate`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "gatectl", Input: json.RawMessage(`{"x":"open north gate 4"}`)}}}},
		{Match: `motor stalled`, Reply: &model.Reply{Text: "The gate motor stalled."}},
	}, Default: &model.Reply{Text: "noted"}}, gatectl{reading.Bytes()})
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 8000)`, k.Route.Model.ID)
	k.Say("open the north gate")
	var callTurn int64
	k.S.DB.QueryRow(`SELECT turn FROM calls WHERE tool='gatectl'`).Scan(&callTurn)
	k.Say("what happened at the gate")
	reqs := k.Requests()
	s := lastSpotlight(reqs[len(reqs)-1])
	head := fmt.Sprintf(`<redline turn="%d">`, callTurn+1)
	i := strings.Index(s, head)
	if i < 0 {
		t.Fatalf("the open redline does not carry the reading it failed with from turn %d: %s", callTurn+1, s)
	}
	red := s[i+len(head):]
	red = red[:strings.Index(red, "</redline>")]
	rt, err := k.S.Turn(ctx, callTurn+1)
	if err != nil {
		t.Fatal(err)
	}
	var sealed []byte
	for _, p := range rt.Parts {
		if p.Kind == core.PartReading {
			sealed = p.Text
		}
	}
	frs := grammar.Fragments(sealed)
	if len(frs) < 2 || strings.Contains(s, string(sealed)) {
		t.Fatalf("turn %d's reading (%d bytes, %d fragments) fits the spotlight whole: the test reaches no cut", callTurn+1, len(sealed), len(frs))
	}
	if want := string(sealed[frs[0][0]:frs[0][1]]) + "\n" + assemble.Gap(len(frs)-1); red != want {
		t.Fatalf("the open redline's cut reading is not turn %d's first fragment and a gap of the %d left out:\n%q\nwant\n%q", callTurn+1, len(frs)-1, red, want)
	}
}
