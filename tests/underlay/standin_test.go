package underlay_test

import (
	"bytes"
	"testing"

	"plebian/server/core"
)

// TP-07 heard wake, TP-03A: heard lines light an open loop through its words or their
// stand-ins at half weight. The same landing, holding a loop word and a stand-in of
// another, wakes the agent only once the stand-in row is written.
func TestStandInsReachTheWake(t *testing.T) {
	for _, written := range []bool{false, true} {
		e := open(t)
		n := e.thread(t, core.Owner, "ask whether the hydraulic culvert shipped")
		e.s.DB.Exec(`INSERT INTO loops(kind, text, opened_turn) VALUES('order', 'ask whether the hydraulic culvert shipped', ?)`, n)
		if written {
			e.g.RequestStandIns(ctx, []string{"culvert"})
			e.g.WriteStandIns(ctx, "culvert", []string{"zorbulite"}, "x")
		}
		background(t, e)
		e.hear(t, "hydraulic zorbulite here", "the hydraulic zorbulite came", "zorbulite and hydraulic parts")
		want := 0
		if written {
			want = 1
		}
		if len(e.opened) != want {
			t.Fatalf("stand-in row written %v: the landing opened %d turns, want %d", written, len(e.opened), want)
		}
	}
}

// TP-03 lamp, TP-07: stand-ins reach the heard wake only; the lamp crosses to the
// underlay with the cue's own words. A heard line holding a stand-in of a cue word is not
// quoted for it; a line holding the cue's own words is.
func TestStandInsStayOffTheHeardLamp(t *testing.T) {
	e := open(t)
	e.thread(t, core.Owner, "ask whether the hydraulic culvert shipped")
	e.g.RequestStandIns(ctx, []string{"culvert"})
	e.g.WriteStandIns(ctx, "culvert", []string{"zorbulite"}, "x")
	background(t, e)
	// Without its stand-in, "hydraulic" alone carries too few bits to light these lines;
	// with "zorbulite" at half weight they would pass the lamp's line.
	e.hear(t, "hydraulic zorbulite here", "zorbulite and hydraulic parts")
	background(t, e)
	e.hear(t, "the hydraulic culvert came Tuesday", "okay good")
	out := e.u.Lit(ctx, []byte("did the hydraulic culvert ship"))
	if !bytes.Contains(out, []byte("hydraulic culvert came")) {
		t.Fatalf("the cue's own words lit nothing: %q", out)
	}
	if bytes.Contains(out, []byte("zorbulite")) {
		t.Fatalf("a stand-in reached the heard lamp: %q", out)
	}
}
