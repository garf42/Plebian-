package assemble_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// pumpctl is a read that always fails.
type pumpctl struct{}

func (pumpctl) Def() models.Tool {
	return models.Tool{Name: "pumpctl", Description: "pumpctl", Schema: tools.Schema(nil, map[string][2]string{"x": {"string", "x"}})}
}
func (pumpctl) Class(json.RawMessage) tools.Class { return tools.Read }
func (pumpctl) ReachesOut(json.RawMessage) bool   { return false }
func (pumpctl) Run(context.Context, json.RawMessage) (tools.Result, error) {
	return tools.Result{Reading: []byte("no such pump"), Exit: 1}, nil
}

// texts are the text blocks of a request's user turns, quotes unescaped.
func texts(body []byte) string {
	var m struct {
		Messages []struct {
			Content []struct{ Text string } `json:"content"`
		} `json:"messages"`
	}
	json.Unmarshal(body, &m)
	var b strings.Builder
	for _, msg := range m.Messages {
		for _, c := range msg.Content {
			b.WriteString(c.Text)
		}
	}
	return b.String()
}

// lastSpotlight is the spotlight beside a request's inbound: its last.
func lastSpotlight(body []byte) string {
	t := texts(body)
	i := strings.LastIndex(t, "<spotlight>")
	if i < 0 {
		return ""
	}
	t = t[i:]
	if j := strings.Index(t, "</spotlight>"); j >= 0 {
		t = t[:j]
	}
	return t
}

// TP-07 strikes, TP-04, n.assemble: a contradicted line is struck through, never hidden. A
// line a frozen band shows unstruck, whose wording a later failure puts under the strike
// line, rides in the spotlight struck until that band is rebuilt; a rebuilt band renders
// it struck. The deep band is rebuilt only at a promotion, so the strike rides past the
// recent band's rebuild until the fourth merge.
func TestStrikeRidesUntilRebuild(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `the pump`, Reply: &model.Reply{Text: "pumpctl restart port 8080"}},
		{Match: `try it`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "pumpctl", Input: json.RawMessage(`{"x":"pumpctl restart port 8080"}`)}}}},
	}, Default: &model.Reply{Text: "ok"}}, pumpctl{})
	model := k.Route.Model.ID
	merge := func(turns ...int64) {
		k.L.A.Merge(ctx, model, 200000, 0, 0, false, turns, float64(turns[len(turns)-1]+1))
	}
	k.Say("the pump in the culvert needs a restart")
	k.Say("noted for the morning")
	merge(1, 2) // the first merge builds both bands, the agent's line unstruck in each
	deep, recent := k.L.A.Bands(ctx)
	line := `who="agent">pumpctl restart port 8080</line>`
	if !bytes.Contains(deep, []byte(line)) || !bytes.Contains(recent, []byte(line)) {
		t.Fatalf("the agent's line is not in both bands unstruck:\ndeep %s\nrecent %s", deep, recent)
	}
	k.Say("try it")
	strike := `<struck turn="1" who="agent">pumpctl restart port 8080</struck>`
	reqs := k.Requests()
	if s := lastSpotlight(reqs[len(reqs)-1]); strings.Count(s, strike) != 1 {
		t.Fatalf("after the failure the spotlight carries the strike %d times: %s", strings.Count(s, strike), s)
	}
	merge(3, 4) // the recent band is rebuilt; the deep band stays frozen
	_, recent = k.L.A.Bands(ctx)
	if !bytes.Contains(recent, []byte(`who="agent" struck="1">pumpctl restart port 8080</line>`)) {
		t.Fatalf("the rebuilt recent band does not render the line struck: %s", recent)
	}
	k.Say("and the gauge")
	reqs = k.Requests()
	if s := lastSpotlight(reqs[len(reqs)-1]); strings.Count(s, strike) != 1 {
		t.Fatalf("with the deep band still frozen the spotlight carries the strike %d times: %s", strings.Count(s, strike), s)
	}
	k.Say("and the valve")
	merge(4, 5)
	merge(5, 6) // the fourth merge is a promotion: the deep band is rebuilt
	deep, _ = k.L.A.Bands(ctx)
	if !bytes.Contains(deep, []byte(`who="agent" struck="1">pumpctl restart port 8080</line>`)) {
		t.Fatalf("the rebuilt deep band does not render the line struck: %s", deep)
	}
	k.Say("anything else")
	reqs = k.Requests()
	if s := lastSpotlight(reqs[len(reqs)-1]); strings.Contains(s, "<struck ") {
		t.Fatalf("after both bands' rebuilds the spotlight still carries a strike: %s", s)
	}
}
