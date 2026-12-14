package loop_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// AG-08: the exchanges since a time replay on a candidate model: each opening request,
// rebuilt from the store with the turns before it, goes to the candidate, and the step it
// takes is set beside the step the owner lived. The replay seals nothing and runs nothing.
func TestReplayModelShowsWhereItDiffers(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: "gravel", Reply: &model.Reply{Text: "Wednesday, by the culvert."}},
		{Match: "propane", Reply: &model.Reply{Text: "Month to month, you said."}},
	}})
	since := k.Clock.Now()
	k.Say("when is the gravel coming?")
	k.Say("what did I decide about propane?")
	turns := k.Turns()
	if turns != 2 {
		t.Fatalf("lived %d turns", turns)
	}
	// The candidate: the same endpoint, a script that makes a different call where the owner was answered.
	if err := k.Model.SetScript(model.Script{Steps: []*model.Step{
		{Match: "propane", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "lookup", Input: []byte(`{"words":"propane locked rate"}`)}}}},
		{Match: "gravel", Reply: &model.Reply{Text: "On Wednesday."}},
	}}); err != nil {
		t.Fatal(err)
	}
	before := len(k.Requests())
	same, differ, err := k.L.ReplayModel(ctx, since, k.Route)
	if err != nil {
		t.Fatal(err)
	}
	if same != 1 || len(differ) != 1 || differ[0].Turn != 2 || differ[0].Lived != "reply" || differ[0].Candidate != "lookup propane" {
		t.Fatalf("replayed: %d the same, differ %+v", same, differ)
	}
	reqs := k.Requests()[before:]
	if len(reqs) != 2 || !bytes.Contains(reqs[0], []byte("when is the gravel coming?")) ||
		!bytes.Contains(reqs[1], []byte("what did I decide about propane?")) || !bytes.Contains(reqs[1], []byte("Wednesday, by the culvert.")) {
		t.Fatalf("the replayed requests (%d) do not carry each opening with the turns before it", len(reqs))
	}
	if k.Turns() != turns {
		t.Fatalf("the replay sealed %d turns", k.Turns()-turns)
	}
	if s := differ[0].String(); !strings.Contains(s, "turn 2: lived reply, the candidate lookup propane") {
		t.Fatalf("shown as %q", s)
	}
	// Exchanges before `since` are not replayed.
	k.Clock.Advance(time.Hour)
	if same, differ, _ := k.L.ReplayModel(ctx, k.Clock.Now(), k.Route); same != 0 || len(differ) != 0 {
		t.Fatalf("replayed exchanges before the time given: %d, %v", same, differ)
	}
}
