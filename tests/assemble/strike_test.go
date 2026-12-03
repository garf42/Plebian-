package assemble_test

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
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

// lines are a band's rendered lines, each by its turn, its writer and its bytes.
func lines(band []byte) []string {
	var out []string
	for _, m := range lineRe.FindAllSubmatch(band, -1) {
		out = append(out, string(m[1])+" "+string(m[2])+" "+string(m[3]))
	}
	return out
}

var lineRe = regexp.MustCompile(`<line turn="(\d+)" who="(\w+)"(?: struck="1")?>([\s\S]*?)</line>`)

// TP-07 strikes, TP-04, TP-05, n.assemble: a contradicted line is struck through, never
// hidden. A promotion moves the recent pool's sheets into the deep pool and the fold starts
// the recent pool afresh, so no line renders in both bands. A line the frozen deep band
// shows unstruck, whose wording a later failure puts under the strike line, rides in the
// spotlight struck, once, past the recent band's rebuilds until the deep band is rebuilt
// at the next promotion, which renders it struck; a later failure reaching a line a band
// already renders struck brings no strike.
func TestStrikeRidesUntilRebuild(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `the pump`, Reply: &model.Reply{Text: "pumpctl restart port 8080"}},
		{Match: "\ntry it\n", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "pumpctl", Input: json.RawMessage(`{"x":"pumpctl restart port 8080"}`)}}}},
		{Match: "\ntry it again\n", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "pumpctl", Input: json.RawMessage(`{"x":"pumpctl restart port 8080 now"}`)}}}},
	}, Default: &model.Reply{Text: "ok"}}, pumpctl{})
	model := k.Route.Model.ID
	var folded int64
	merge := func() { // folds the turns since the last merge
		var fold []int64
		for n := int64(k.Turns()); folded < n; {
			folded++
			fold = append(fold, folded)
		}
		k.L.A.Merge(ctx, model, 200000, 0, 0, false, fold, float64(folded+1))
	}
	strike := `<struck turn="1" who="agent">pumpctl restart port 8080</struck>`
	strikes := func() int {
		reqs := k.Requests()
		return strings.Count(lastSpotlight(reqs[len(reqs)-1]), strike)
	}
	k.Say("the pump in the culvert needs a restart")
	merge()
	for _, s := range []string{"noted for the morning", "and the gauge", "and the hoses"} {
		k.Say(s)
		merge() // the fourth merge is a promotion: the deep band is built from the first three
	}
	deep, recent := k.L.A.Bands(ctx)
	line := `who="agent">pumpctl restart port 8080</line>`
	if !bytes.Contains(deep, []byte(line)) {
		t.Fatalf("the promotion left the agent's line out of the deep band unstruck:\ndeep %s\nrecent %s", deep, recent)
	}
	for _, l := range lines(recent) {
		for _, d := range lines(deep) {
			if l == d {
				t.Fatalf("a line renders in both bands after the promotion: %q\ndeep %s\nrecent %s", l, deep, recent)
			}
		}
	}
	k.Say("try it")
	if n := strikes(); n != 1 {
		t.Fatalf("after the failure the spotlight carries the strike %d times", n)
	}
	merge() // the recent band is rebuilt; the deep band stays frozen
	k.Say("and the valve")
	if n := strikes(); n != 1 {
		t.Fatalf("with the deep band still frozen the spotlight carries the strike %d times", n)
	}
	for _, s := range []string{"and the drain", "anything else"} {
		merge()
		k.Say(s)
	}
	merge() // the eighth merge is a promotion: the deep band is rebuilt
	deep, _ = k.L.A.Bands(ctx)
	if !bytes.Contains(deep, []byte(`who="agent" struck="1">pumpctl restart port 8080</line>`)) {
		t.Fatalf("the rebuilt deep band does not render the line struck: %s", deep)
	}
	k.Say("one more")
	if n := strikes(); n != 0 {
		t.Fatalf("after the deep band's rebuild the spotlight still carries the strike %d times", n)
	}
	k.Say("try it again")
	if n := strikes(); n != 0 {
		t.Fatalf("a later failure brought the strike of a line the deep band renders struck %d times", n)
	}
}
