package recall_test

import (
	"strings"
	"testing"

	"plebian/server/core"
)

// TP-03A: a cue word the thread has never used reaches the thread through the words its
// stand-in row proposed that the thread has used, at half the cue's weight; a proposal
// the thread never used reaches nothing.
func TestStandInsReachTheLamp(t *testing.T) {
	s, g, r := open(t)
	seal(t, s, g, r, core.Owner, core.PartOwner, "the gravel for the driveway comes Wednesday")
	n := seal(t, s, g, r, core.Agent, core.PartAgent, "noted, Wednesday")
	lights := func() (float64, bool) {
		for _, l := range r.Lamp(ctx, []byte("aggregate"), float64(n+1), nil) {
			if strings.Contains(l.Text, "gravel for the driveway") {
				return l.Lambda, true
			}
		}
		return 0, false
	}
	if _, ok := lights(); ok {
		t.Fatal("a word the thread never used lit a line before it had stand-ins")
	}
	g.RequestStandIns(ctx, []string{"aggregate"})
	g.WriteStandIns(ctx, "aggregate", []string{"gravel", "ballast"}, "x")
	half, ok := lights()
	if !ok {
		t.Fatal("the stand-ins the thread has used did not reach the lamp")
	}
	var full float64
	for _, l := range r.Lamp(ctx, []byte("gravel"), float64(n+1), nil) {
		if strings.Contains(l.Text, "gravel for the driveway") {
			full = l.Lambda
		}
	}
	if !(half > 1 && half < full) {
		t.Fatalf("λ through a stand-in %.2f, through the word itself %.2f: not at a part of the cue's weight", half, full)
	}
}
