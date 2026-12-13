package loop_test

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// G298: the web reads are in the sweep's band only. An owner exchange that calls search
// runs nothing; the sweep's exchange runs it; live assembly and the replayed opening offer
// each exchange the band its inbound picks.
func TestWebReadsOnlyInTheSweep(t *testing.T) {
	var ran atomic.Int32
	search := tools.Func{D: models.Tool{Name: "search", Description: "stub"}, C: tools.Read, Out: true,
		RunFunc: func(context.Context, json.RawMessage) (tools.Result, error) {
			ran.Add(1)
			return tools.Result{Reading: []byte("gravel is 30 a yard")}, nil
		}}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: "price of gravel", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "search", Input: []byte(`{"query":"gravel price"}`)}}}},
		{Match: "This week's sweep", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "search", Input: []byte(`{"query":"gravel price"}`)}}}},
	}, Default: &model.Reply{Text: "Noted."}})
	k.L.Sweep = k.L.Tools.With(search)

	k.Say("what's the price of gravel these days?")
	if n := ran.Load(); n != 0 {
		t.Fatalf("an owner exchange ran search %d times", n)
	}
	owner := k.Turns()
	if err := k.L.Enqueue(ctx, "sweep", "This week's sweep."); err != nil {
		t.Fatal(err)
	}
	k.Run()
	if n := ran.Load(); n != 1 {
		t.Fatalf("the sweep's exchange ran search %d times", n)
	}
	offered := func(turn int) bool {
		t.Helper()
		req, err := k.L.Opening(ctx, int64(turn), k.Route.Model.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range req.Tools {
			if d.Name == "search" {
				return true
			}
		}
		return false
	}
	if offered(1) || !offered(owner+1) {
		t.Fatalf("the replayed openings offer search: owner turn %v, sweep turn %v", offered(1), offered(owner+1))
	}
	var live []bool
	for _, q := range k.Requests() {
		var b struct{ Tools []struct{ Name string } }
		json.Unmarshal(q, &b)
		has := false
		for _, d := range b.Tools {
			has = has || d.Name == "search"
		}
		live = append(live, has)
	}
	if len(live) < 2 || live[0] || !live[len(live)-1] {
		t.Fatalf("search offered live per request: %v", live)
	}
}
