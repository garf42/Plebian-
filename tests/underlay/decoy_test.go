package underlay_test

import (
	"testing"
	"time"

	"plebian/server/core"
	"plebian/tests/kit"
)

// D13 (n.store), D11 (n.underlay), TP-T16: the decoy line's reads stay flat as the record
// grows: a landing on a store whose decoy record holds a million landings reads no more
// pages than descents allow over one holding a thousand, the record spanning a year in
// both. A line read by counting the record (D11), or ranked without the score index (D13),
// walks every record.
func TestDecoyLineFlat(t *testing.T) {
	const ask = "ask Marisol whether the hydraulic coupler shipped"
	const small, large = 1000, 1000000
	per := map[int]float64{}
	var walked float64
	for _, held := range []int{small, large} {
		e := open(t)
		n := e.thread(t, core.Owner, ask)
		e.s.DB.Exec(`INSERT INTO loops(kind, text, opened_turn) VALUES('order', ?, ?)`, ask, n)
		e.s.DB.Exec(`INSERT INTO loops(kind, text, opened_turn, closed_turn) VALUES('question', ?, ?, ?)`, ask, n, n)
		// A year of landings, each with its best decoy score.
		if _, err := e.s.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 0 UNION ALL SELECT x+1 FROM i WHERE x+1 < ?)
INSERT INTO decoys(at, score) SELECT strftime('%Y-%m-%dT%H:%M:%SZ', '2025-11-27', printf('+%d seconds', x * 31536000 / ?)), (x * 7919) % 100 FROM i`, held, held); err != nil {
			t.Fatal(err)
		}
		if held == large {
			walked = kit.Walk(t, e.s, "decoys")
		}
		e.hear(t, "the gravel comes Wednesday", "okay")
		before := kit.Pages(t, e.s)
		e.hear(t, "the gravel comes Thursday", "okay")
		per[held] = float64(kit.Pages(t, e.s) - before)
	}
	kit.Flat(t, "a landing's decoy line", per[small], per[large], small, large, walked)
}

// D8, D9, D10 (n.underlay), TP-07 heard wake: the line is where closed loops, which nothing
// heard can answer any more, light about once in WakeDecoyEvery (target–decoy). Each
// landing records the best score of as many of the newest closed loops as the open loops
// it scored (D10: a closed loop worded as the open one scores as it does). Once the record
// holds ColdStart landings over two WakeDecoyEvery, its second best score is the line: a
// landing scoring under it wakes nothing (D8, a line that never rises), and one scoring past
// it wakes the loop though a single decoy scored far higher (D9, a line that shuts the wake).
// Each case is a store of its own, so the landing scores the same in each.
func TestDecoyLineFromClosedLoops(t *testing.T) {
	const ask = "ask Marisol whether the hydraulic coupler shipped"
	lamp := core.Defaults.LampBits * float64(core.Defaults.WakeLines)
	// land lights the open loop after a decoy record of ColdStart landings over eight days
	// holding the given best scores (none: no record): the turns it opened, the decoy score
	// it recorded last and how many it recorded.
	land := func(scores ...float64) (int, float64, int) {
		e := open(t)
		n := e.thread(t, core.Owner, ask)
		e.s.DB.Exec(`INSERT INTO loops(kind, text, opened_turn) VALUES('order', ?, ?)`, ask, n)
		background(t, e)
		var none int
		e.s.DB.QueryRow(`SELECT COUNT(*) FROM decoys`).Scan(&none)
		if none != 0 {
			t.Fatalf("%d decoy records before any loop closed", none)
		}
		// The decoy: the open loop's words, closed.
		e.s.DB.Exec(`INSERT INTO loops(kind, text, opened_turn, closed_turn) VALUES('question', ?, ?, ?)`, ask, n, n)
		t0 := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; scores != nil && i < core.Defaults.ColdStart; i++ {
			s := 0.0
			if i < len(scores) {
				s = scores[i]
			}
			at := t0.Add(time.Duration(i) * 2 * core.Defaults.WakeDecoyEvery / time.Duration(core.Defaults.ColdStart-1))
			e.s.DB.Exec(`INSERT INTO decoys(at, score) VALUES(?,?)`, at.Format(time.RFC3339), s)
		}
		var before, after int
		e.s.DB.QueryRow(`SELECT COUNT(*) FROM decoys`).Scan(&before)
		e.hear(t, "Marisol said the hydraulic coupler shipped Tuesday", "the coupler shipped with tracking", "hydraulic parts from Marisol arrive Friday", "okay great")
		var last float64
		e.s.DB.QueryRow(`SELECT COUNT(*) FROM decoys`).Scan(&after)
		e.s.DB.QueryRow(`SELECT score FROM decoys ORDER BY id DESC LIMIT 1`).Scan(&last)
		return len(e.opened), last, after - before
	}
	opened, score, records := land()
	if opened != 1 {
		t.Fatalf("with no decoy record, the lamp's line stands in: the landing opened %d turns, want 1", opened)
	}
	if records != 1 || score < lamp {
		t.Fatalf("the landing recorded %d decoy scores, the last %.1f: a closed loop worded as the lit open loop scores as it does (past %.0f)", records, score, lamp)
	}
	// Two decoys of eight days past the landing: the line is the second best.
	if opened, s, _ := land(2*score, 2*score); opened != 0 || s != score {
		t.Fatalf("the decoy line never rose: a landing scoring %.1f, under the second best decoy of eight days (%.1f), opened %d turns", s, 2*score, opened)
	}
	// One decoy far past every landing, the second at the lamp's line: the line is the
	// lamp's, and the landing wakes the loop.
	if opened, s, _ := land(10*score, lamp); opened != 1 {
		t.Fatalf("the decoy line shut the wake: with the second best decoy of eight days at %.0f, a landing scoring %.1f on three lines opened %d turns, want 1", lamp, s, opened)
	}
}
