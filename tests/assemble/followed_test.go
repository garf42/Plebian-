package assemble_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// works is a read that always succeeds.
type works struct{ name string }

func (w works) Def() models.Tool {
	return models.Tool{Name: w.name, Description: w.name, Schema: tools.Schema(nil, map[string][2]string{"x": {"string", "x"}})}
}
func (works) Class(json.RawMessage) tools.Class { return tools.Read }
func (works) ReachesOut(json.RawMessage) bool   { return false }
func (works) Run(context.Context, json.RawMessage) (tools.Result, error) {
	return tools.Result{Reading: []byte("reads 41 psi")}, nil
}

// TP-04 what followed, n.recall → n.assemble: past exchanges where the owner said what the
// inbound says (sharing a third of their information) bring back the steps that came next,
// tallied by how often each followed and worked, the same season first: the gauge, read
// twice last autumn, comes before the meter, read once in spring, and a message sharing
// one word (the gravel order) brings nothing. A tool's result reads the exchange's
// opening words again, minus the steps it has run.
func TestWhatFollowed(t *testing.T) {
	call := func(name string) *model.Step {
		return &model.Step{Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: name, Input: json.RawMessage(`{"x":"culvert pump"}`)}}}}
	}
	done := func() *model.Step { return &model.Step{Reply: &model.Reply{Text: "done"}} }
	steps := []*model.Step{call("gauge"), done(), {Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "order", Input: json.RawMessage(`{"x":"gravel"}`)}}}}, done(),
		call("gauge"), done(), call("meter"), done(), call("gauge"), done()}
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "ok"}}, works{"gauge"}, works{"meter"}, works{"order"})
	start := k.Clock.Now()
	at := func(d time.Duration) { k.Clock.Advance(start.Add(d).Sub(k.Clock.Now())) }
	k.Say("check the culvert pump pressure gauge")
	at(3 * time.Hour)
	k.Say("order more gravel for the north drive")
	at(3 * 24 * time.Hour)
	k.Say("check the culvert pump pressure gauge please")
	at(180 * 24 * time.Hour)
	k.Say("check the culvert pump pressure gauge now")
	at(365 * 24 * time.Hour)
	k.Say("check the culvert pump pressure gauge today")
	reqs := k.Requests()
	if len(reqs) != 10 {
		t.Fatalf("%d requests for five exchanges of two rounds", len(reqs))
	}
	first, second := lastSpotlight(reqs[8]), lastSpotlight(reqs[9])
	gauge := `<followed tool="gauge" n="2" worked="2" of="2" season="1" turn="5">{"x":"culvert pump"}</followed>`
	meter := `<followed tool="meter" n="1" worked="1" of="3" season="0" turn="7">{"x":"culvert pump"}</followed>`
	g, m := strings.Index(first, gauge), strings.Index(first, meter)
	if g < 0 || m < 0 || g > m || strings.Contains(first, `tool="order"`) {
		t.Fatalf("what followed the owner's words: %s", first)
	}
	meterAlone := `<followed tool="meter" n="1" worked="1" of="3" season="0" turn="7">{"x":"culvert pump"}</followed>`
	if strings.Contains(second, `tool="gauge"`) || !strings.Contains(second, meterAlone) {
		t.Fatalf("what followed, once the gauge was read in this exchange: %s", second)
	}
}
