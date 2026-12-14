package loop_test

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"plebian/server/models"
	"plebian/server/ops"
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

// D126 (n.loop), G298: a sweep's read that outlasts an inbound becomes a job, and the turn
// its result opens is the sweep's still: live and replayed it is offered the web reads,
// and the owner's turn taken meanwhile is not.
func TestSweepJobKeepsTheSweepsBand(t *testing.T) {
	f := newSlow("fetch", tools.Read, true, "gravel is 30 a yard")
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: "This week's sweep", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "fetch", Input: []byte(`{"x":"gravel"}`)}}}},
		{Match: `job 1: still running`, Reply: &model.Reply{Text: "Reading as job 1."}},
		{Match: `the weather`, Reply: &model.Reply{Text: "Sunny."}},
		{Match: `job="1"`, Reply: &model.Reply{Text: "Gravel is 30 a yard."}},
	}})
	defer close(f.release)
	k.L.Sweep = k.L.Tools.With(f)

	if err := k.L.Enqueue(ctx, "sweep", "This week's sweep."); err != nil {
		t.Fatal(err)
	}
	if !within(10*time.Second, func() {
		go func() { <-f.started; k.Post("and what about the weather") }()
		k.Run()
	}) {
		t.Fatal("the sweep's read held the loop when an owner message arrived")
	}
	if !said(k, "Reading as job 1.") || jobState(k, "1") != "running" {
		t.Fatalf("the sweep's read did not become job 1 (state %q)", jobState(k, "1"))
	}
	k.Clock.Advance(2 * time.Minute)
	k.Run()
	if !said(k, "Sunny.") {
		t.Fatal("the loop did not take the owner's message while the job ran")
	}
	weather := k.Turns()
	f.release <- struct{}{}
	waitFor(t, func() bool { return jobState(k, "1") == "done" })
	k.Run()
	if !said(k, "Gravel is 30 a yard.") || k.Turns() != weather+1 {
		t.Fatalf("the job's result opened no turn of its own (turns %d after %d)", k.Turns(), weather)
	}
	replayed := func(turn int) bool {
		t.Helper()
		req, err := k.L.Opening(ctx, int64(turn), k.Route.Model.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range req.Tools {
			if d.Name == "fetch" {
				return true
			}
		}
		return false
	}
	if replayed(weather) || !replayed(weather+1) {
		t.Fatalf("the replayed openings offer fetch: the owner's turn %v, the sweep's job's turn %v", replayed(weather), replayed(weather+1))
	}
	var live []bool
	for _, q := range k.Requests() {
		var b struct{ Tools []struct{ Name string } }
		json.Unmarshal(q, &b)
		has := false
		for _, d := range b.Tools {
			has = has || d.Name == "fetch"
		}
		live = append(live, has)
	}
	if n := len(live); n < 4 || live[n-2] || !live[n-1] {
		t.Fatalf("fetch offered live per request (the owner's turn, then the job's, come last): %v", live)
	}
}

// bandRun is the G298 check for turns no sweep opened: the model calls search in each, and
// search is neither run nor offered, live or in the replayed opening of each turn. steps
// scripts the model on the kit's store (a searchStep per turn the caller opens).
func bandRun(t *testing.T, steps func(k *kit.Kit) []*model.Step, open func(k *kit.Kit)) {
	t.Helper()
	var ran atomic.Int32
	search := tools.Func{D: models.Tool{Name: "search", Description: "stub"}, C: tools.Read, Out: true,
		RunFunc: func(context.Context, json.RawMessage) (tools.Result, error) {
			ran.Add(1)
			return tools.Result{Reading: []byte("gravel is 30 a yard")}, nil
		}}
	noted := &model.Reply{Text: "Noted."}
	k := kit.New(t, "anthropic", model.Script{Default: noted})
	if err := k.Model.SetScript(model.Script{Steps: steps(k), Default: noted}); err != nil {
		t.Fatal(err)
	}
	k.L.Sweep = k.L.Tools.With(search)
	want := len(steps(k))

	open(k)
	if n := ran.Load(); n != 0 {
		t.Fatalf("a turn no sweep opened ran search %d times", n)
	}
	if k.Turns() == 0 {
		t.Fatal("no turn opened")
	}
	for turn := 1; turn <= k.Turns(); turn++ {
		req, err := k.L.Opening(ctx, int64(turn), k.Route.Model.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range req.Tools {
			if d.Name == "search" {
				t.Fatalf("the replayed opening of turn %d offers search", turn)
			}
		}
	}
	calls := map[string]bool{}
	for i, q := range k.Requests() {
		var b struct {
			Tools    []struct{ Name string }
			Messages []struct {
				Content json.RawMessage
			}
		}
		json.Unmarshal(q, &b)
		for _, d := range b.Tools {
			if d.Name == "search" {
				t.Fatalf("request %d offers search live", i)
			}
		}
		for _, m := range b.Messages {
			var cs []struct{ Type, ID, Name string }
			json.Unmarshal(m.Content, &cs)
			for _, c := range cs {
				if c.Type == "tool_use" && c.Name == "search" {
					calls[c.ID] = true
				}
			}
		}
	}
	if len(calls) != want {
		t.Fatalf("the model called search %d times, want once per scripted turn (%d)", len(calls), want)
	}
}

// searchStep answers a request whose last user content matches match with said and a call
// of search.
func searchStep(match, said string) *model.Step {
	return &model.Step{Match: match, Reply: &model.Reply{Text: said,
		ToolCalls: []model.ToolCall{{Name: "search", Input: []byte(`{"query":"gravel price"}`)}}}}
}

// D119 (n.loop), G298: a clock turn that is not the sweep's (the night's read, a Laplace
// clock's turn) carries the owner band: the opener `clock` does not pick the sweep band.
func TestClockTurnKeepsTheOwnersBand(t *testing.T) {
	bandRun(t, func(*kit.Kit) []*model.Step { return []*model.Step{searchStep("the night's read", "")} }, func(k *kit.Kit) {
		if err := k.L.Enqueue(ctx, "clock", "the night's read"); err != nil {
			t.Fatal(err)
		}
		k.Run()
	})
}

// D120 (n.loop), G298, MR-5: a landed text and an owner message holding the sweep's whole
// task (ops.Brief.SweepTask), and a turn whose model writes the task's words, carry the
// owner band: no text, the inbound's or the model's, picks the sweep band.
func TestSweepWordsKeepTheOwnersBand(t *testing.T) {
	var task string
	bandRun(t, func(k *kit.Kit) []*model.Step {
		task = (&ops.Brief{S: k.S}).SweepTask(ctx)
		first, _, _ := strings.Cut(task, "\n")
		q := regexp.QuoteMeta(first)
		return []*model.Step{searchStep(q, ""), searchStep(q, ""), searchStep("what did the week bring", first)}
	}, func(k *kit.Kit) {
		if err := k.L.Enqueue(ctx, "landing", task); err != nil {
			t.Fatal(err)
		}
		k.Run()
		k.Say(task)
		k.Say("what did the week bring?")
	})
}
