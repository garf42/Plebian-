package underlay_test

import (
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
