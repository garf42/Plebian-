package assemble_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"plebian/server/core"
	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// D36, D43 (n.assemble), TP-08, TP-T4, G106: an opening whose owner's words alone pass B goes
// out with them whole, past B and within the ceiling, and its readings filled to the line:
// TP-08 cuts only readings, never the owner's or the agent's words, so this is the one
// opening B does not hold. A reading in the tail beside them goes as the fill leaves it,
// fragments of the reading and a gap marker, never whole.
func TestOwnerWordsPastBGoWhole(t *testing.T) {
	var big bytes.Buffer
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&big, "log line %d: the pump at station %d reported pressure nominal\n", i, i%37)
	}
	dump := tools.Func{
		D: models.Tool{Name: "dump", Description: "Dump the log.", Schema: tools.Schema(nil, map[string][2]string{})},
		C: tools.Read, R: true,
		RunFunc: func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Reading: big.Bytes()}, nil
		},
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: "dump the log", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "dump", Input: json.RawMessage(`{}`)}}}},
		{Reply: &model.Reply{Text: "The pumps are nominal."}},
	}, Default: &model.Reply{Text: "Read it all."}}, dump)
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 8000)`, k.Route.Model.ID)
	k.Say("dump the log")
	var words strings.Builder
	for i := 0; words.Len() < 40000; i++ {
		fmt.Fprintf(&words, "line %d of the gate log the owner pasted: north gate stalled at forty percent\n", i)
	}
	k.Say(words.String())
	reqs := k.Requests()
	last := reqs[len(reqs)-1]
	B, n := bFor(k.S, k.Route.Model.ID), count(t, k, last)
	if !strings.Contains(texts(last), words.String()) {
		t.Fatalf("the owner's %d bytes were cut to hold the opening to B %d (it counted %d tokens)", words.Len(), B, n)
	}
	if n <= B {
		t.Fatalf("the opening counted %d tokens within B %d: the owner's %d bytes did not pass it", n, B, words.Len())
	}
	if n > core.Defaults.BudgetCeiling {
		t.Fatalf("the opening counted %d tokens past the ceiling %d", n, core.Defaults.BudgetCeiling)
	}
	// The tail's reading, as the opening carried it.
	var m struct {
		Messages []struct {
			Content []struct {
				Type    string          `json:"type"`
				Content json.RawMessage `json:"content"`
			} `json:"content"`
		} `json:"messages"`
	}
	json.Unmarshal(last, &m)
	var result string
	for _, msg := range m.Messages {
		for _, c := range msg.Content {
			if c.Type == "tool_result" {
				var s string
				if json.Unmarshal(c.Content, &s) != nil {
					var ps []struct{ Text string }
					json.Unmarshal(c.Content, &ps)
					for _, p := range ps {
						s += p.Text
					}
				}
				result = s
			}
		}
	}
	if result == "" {
		t.Fatal("the tail's reading left the opening: the newest sheet folded")
	}
	if strings.Contains(result, big.String()) || !strings.Contains(result, `<harness kind="gap"`) {
		t.Fatalf("beside the owner's words past B, the tail's %d-byte reading went whole (%d bytes), not filled to the line", big.Len(), len(result))
	}
	for _, piece := range strings.Split(result, "\n") {
		if piece != "" && !strings.HasPrefix(piece, `<harness kind="gap"`) && !strings.Contains(big.String(), piece) {
			t.Fatalf("%q in the filled reading is not a span of it", piece)
		}
	}
	// D43: the owner's words count against the readings' room, and past B they leave none:
	// the reading is its gap marker alone.
	for _, piece := range strings.Split(result, "\n") {
		if piece != "" && !strings.HasPrefix(piece, `<harness kind="gap"`) {
			t.Fatalf("beside the owner's words past B, which leave the readings no room, the tail's reading took %q", piece)
		}
	}
}
