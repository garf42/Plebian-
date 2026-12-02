package loop_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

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

// requestText is a request's user turns' text, quotes unescaped.
func requestText(body []byte) string {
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

// between is the text after the last open and before the next close.
func between(s, open, close string) string {
	i := strings.LastIndex(s, open)
	if i < 0 {
		return ""
	}
	s = s[i:]
	if j := strings.Index(s, close); j >= 0 {
		s = s[:j]
	}
	return s
}

// TP-04 cache lifetimes, TP-05, n.loop D43, D44: the bands stay frozen between rebuilds
// while their cache can still be read; after an idle gap past the strata's cache lifetime
// (the first three breakpoints' hour) both strata are re-ranked as the next exchange
// opens, so a strike the frozen deep band could not show is rendered there and leaves the
// spotlight. A gap past the tail's five minutes but within the hour keeps them frozen.
func TestIdleReRank(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `the pump`, Reply: &model.Reply{Text: "pumpctl restart port 8080"}},
		{Match: "\ntry it\n", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "pumpctl", Input: json.RawMessage(`{"x":"pumpctl restart port 8080"}`)}}}},
	}, Default: &model.Reply{Text: "ok"}}, pumpctl{})
	var folded int64
	merge := func() { // folds the turns since the last merge, as a merge at a large B would
		var fold []int64
		for n := int64(k.Turns()); folded < n; {
			folded++
			fold = append(fold, folded)
		}
		k.L.A.Merge(ctx, k.Route.Model.ID, 200000, 0, 0, false, fold, float64(folded+1))
	}
	k.Say("the pump in the culvert needs a restart")
	merge()
	for _, s := range []string{"noted for the morning", "and the gauge", "and the hoses"} {
		k.Say(s)
		merge() // the fourth merge is a promotion: the deep band holds the agent's line
	}
	unstruck, struck := `who="agent">pumpctl restart port 8080</line>`, `who="agent" struck="1">pumpctl restart port 8080</line>`
	strike := `<struck turn="1" who="agent">pumpctl restart port 8080</struck>`
	last := func() (deep, spot string) {
		reqs := k.Requests()
		s := requestText(reqs[len(reqs)-1])
		return between(s, `<strata layer="deep">`, `</strata>`), between(s, "<spotlight>", "</spotlight>")
	}
	k.Say("try it") // the failure puts the line's wording under the strike line
	if deep, spot := last(); !strings.Contains(deep, unstruck) || !strings.Contains(spot, strike) {
		t.Fatalf("before any gap: the frozen deep band shows the line unstruck %v, the strike rides %v", strings.Contains(deep, unstruck), strings.Contains(spot, strike))
	}
	k.Clock.Advance(30 * time.Minute)
	k.Say("and the valve")
	if deep, spot := last(); !strings.Contains(deep, unstruck) || !strings.Contains(spot, strike) {
		t.Fatalf("after a gap within the strata's hour the bands were rebuilt: the deep band shows the line unstruck %v, the strike rides %v", strings.Contains(deep, unstruck), strings.Contains(spot, strike))
	}
	tail := k.S.Setting(ctx, "tail_from")
	k.Clock.Advance(61 * time.Minute)
	k.Say("and the drain")
	if deep, spot := last(); !strings.Contains(deep, struck) || strings.Contains(spot, strike) {
		t.Fatalf("after an idle gap past the hour: the re-ranked deep band renders the line struck %v, the strike still rides %v", strings.Contains(deep, struck), strings.Contains(spot, strike))
	}
	if after := k.S.Setting(ctx, "tail_from"); after != tail {
		t.Fatalf("the idle re-rank folded the tail: tail from %q, then %q", tail, after)
	}
}

// AG-08, n.loop D47: the opening after an idle re-rank, replayed for a model switch, is
// the request the owner lived: a re-rank folds nothing, so its bands rows are no fold,
// and the replay reads the bands and the tail each request carried (turns.bands). A turn
// sealed before that record was kept is read as before it, from the rows a fold wrote.
func TestReplayAfterIdleReRank(t *testing.T) {
	r := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}})
	r.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 16000)`, r.Route.Model.ID)
	for i := 0; i < 10; i++ { // long enough that the tenth opening folds at the floor's B
		var b strings.Builder
		for j := 0; j < 900; j++ {
			fmt.Fprintf(&b, "w%dx%d ", i, j)
		}
		r.Say(b.String())
	}
	r.Say("the short one before the gap")
	r.Say("another short one before the gap")
	r.Clock.Advance(61 * time.Minute)
	r.Say("and the drain")
	n := int64(r.Turns())
	var reranked int
	r.S.DB.QueryRow(`SELECT COUNT(*) FROM bands WHERE turn=?`, n).Scan(&reranked)
	if r.S.Setting(ctx, "tail_from") == "" || reranked == 0 {
		t.Fatalf("no fold before the gap (tail from %q) or no re-rank after it (%d bands rows at turn %d)", r.S.Setting(ctx, "tail_from"), reranked, n)
	}
	same := func(turn int64, inbound string) {
		t.Helper()
		var lived []byte
		for _, q := range r.Requests() { // the first to carry it: a later spotlight may quote it
			if m := messages(q); len(m) > 0 && strings.Contains(string(m[len(m)-1]), inbound) {
				lived = q
				break
			}
		}
		req, err := r.L.Opening(ctx, turn, r.Route.Model.ID)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := r.Route.Provider.Body(req)
		lm, rm := messages(lived), messages(body)
		if len(lm) == 0 || len(lm) != len(rm) {
			t.Fatalf("the replayed opening of turn %d carries %d messages, the lived one %d (tail from %s)", turn, len(rm), len(lm), r.S.Setting(ctx, "tail_from"))
		}
		for i := 0; i < len(lm)-1; i++ { // the last is the inbound, the spotlight beside it
			if string(lm[i]) != string(rm[i]) {
				t.Fatalf("the replayed opening of turn %d differs from the lived one at message %d of %d", turn, i, len(lm))
			}
		}
	}
	same(n, "and the drain")
	// A turn sealed before the record was kept: read from the bands rows the fold wrote.
	r.S.DB.Exec(`UPDATE turns SET bands='' WHERE id=?`, n-2)
	same(n-2, "the short one before the gap")
}

// messages are a request body's messages as sent.
func messages(body []byte) []json.RawMessage {
	var m struct {
		Messages []json.RawMessage `json:"messages"`
	}
	json.Unmarshal(body, &m)
	return m.Messages
}
