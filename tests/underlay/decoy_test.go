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

// D8, D9, D10, D12 to D15, D20, D22 (n.underlay), TP-07 heard wake: the line is where closed loops,
// which nothing heard can answer any more, light about once in WakeDecoyEvery
// (target–decoy). Each landing records, at the time it landed (D13), the best score of as
// many of the newest closed loops (D14) as the open loops it scored (D15), each scored as
// an open loop is (D10: a closed loop worded as the open one scores as it does). Once the
// record holds ColdStart landings (D12) over two WakeDecoyEvery, its second best score is
// the line: a landing scoring under it wakes nothing (D8, a line that never rises), and one
// scoring past it wakes the loop though a single decoy scored far higher (D9, a line that
// shuts the wake). Held over less than one WakeDecoyEvery, the record sets no line however
// many landings it holds: the lamp's line stands in (D22). Each case is a store of its own, so the landing scores the same in each.
func TestDecoyLineFromClosedLoops(t *testing.T) {
	const ask = "ask Marisol whether the hydraulic coupler shipped"
	const other = "invoice the gravel yard for the Wednesday load"
	lamp := core.Defaults.LampBits * float64(core.Defaults.WakeLines)
	type at struct {
		open, closed []string // loops, oldest first
		scores       []float64
		records      int           // decoy records before the landing (scores, then 0)
		span         time.Duration // the records' span: eight days (two WakeDecoyEvery) when 0
		heard        []string      // the landing's lines (the three that light ask and one that does not when nil)
	}
	type landing struct {
		opened, recorded int
		last             float64 // the score the landing recorded
		at, landed       string  // when it recorded it, when its row landed
	}
	// land lights the order ask after a decoy record (none when records is 0): the turns it
	// opened and what it recorded.
	land := func(c at) landing {
		e := open(t)
		n := e.thread(t, core.Owner, ask)
		if c.open == nil {
			c.open = []string{ask}
		}
		if c.closed == nil {
			c.closed = []string{ask} // the decoy: the open loop's words, closed
		}
		for _, l := range c.open {
			e.s.DB.Exec(`INSERT INTO loops(kind, text, opened_turn) VALUES('order', ?, ?)`, l, n)
		}
		background(t, e)
		var none int
		e.s.DB.QueryRow(`SELECT COUNT(*) FROM decoys`).Scan(&none)
		if none != 0 {
			t.Fatalf("%d decoy records before any loop closed", none)
		}
		for _, l := range c.closed {
			e.s.DB.Exec(`INSERT INTO loops(kind, text, opened_turn, closed_turn) VALUES('question', ?, ?, ?)`, l, n, n)
		}
		t0 := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < c.records; i++ {
			s := 0.0
			if i < len(c.scores) {
				s = c.scores[i]
			}
			if c.span == 0 {
				c.span = 2 * core.Defaults.WakeDecoyEvery
			}
			at := t0.Add(time.Duration(i) * c.span / time.Duration(c.records-1))
			e.s.DB.Exec(`INSERT INTO decoys(at, score) VALUES(?,?)`, at.Format(time.RFC3339), s)
		}
		var before, after int
		e.s.DB.QueryRow(`SELECT COUNT(*) FROM decoys`).Scan(&before)
		if c.heard == nil {
			c.heard = []string{"Marisol said the hydraulic coupler shipped Tuesday", "the coupler shipped with tracking", "hydraulic parts from Marisol arrive Friday", "okay great"}
		}
		id := e.hear(t, c.heard...)
		var l landing
		e.s.DB.QueryRow(`SELECT COUNT(*) FROM decoys`).Scan(&after)
		e.s.DB.QueryRow(`SELECT score, at FROM decoys ORDER BY id DESC LIMIT 1`).Scan(&l.last, &l.at)
		e.s.DB.QueryRow(`SELECT landed_at FROM heard WHERE id=?`, id).Scan(&l.landed)
		l.opened, l.recorded = len(e.opened), after-before
		return l
	}
	cold := core.Defaults.ColdStart
	l := land(at{})
	if l.opened != 1 {
		t.Fatalf("with no decoy record, the lamp's line stands in: the landing opened %d turns, want 1", l.opened)
	}
	score := l.last
	if l.recorded != 1 || score < lamp {
		t.Fatalf("the landing recorded %d decoy scores, the last %.1f: a closed loop worded as the lit open loop scores as it does (past %.0f)", l.recorded, score, lamp)
	}
	if l.at != l.landed {
		t.Fatalf("the landing recorded its decoy score at %s; its row landed at %s", l.at, l.landed)
	}
	// Two decoys of eight days past the landing: the line is the second best.
	if l := land(at{scores: []float64{2 * score, 2 * score}, records: cold}); l.opened != 0 || l.last != score {
		t.Fatalf("the decoy line never rose: a landing scoring %.1f, under the second best decoy of eight days (%.1f), opened %d turns", l.last, 2*score, l.opened)
	}
	// One decoy far past every landing, the second at the lamp's line: the line is the
	// lamp's, and the landing wakes the loop.
	if l := land(at{scores: []float64{10 * score, lamp}, records: cold}); l.opened != 1 {
		t.Fatalf("the decoy line shut the wake: with the second best decoy of eight days at %.0f, a landing scoring %.1f on three lines opened %d turns, want 1", lamp, l.last, l.opened)
	}
	// Every decoy of eight days scored 0, as most landings' decoys do (they light nothing),
	// so the line is 0: a loop lights only on WakeLines lit lines all the same, so a landing
	// with none of its words, or with two lit lines, wakes nothing (D20).
	zeros := at{records: cold}
	for _, h := range [][]string{{"the game was good", "okay great", "coffee later", "yeah"}, {"Marisol said the hydraulic coupler shipped Tuesday", "the coupler shipped with tracking", "okay great"}} {
		zeros.heard = h
		if l := land(zeros); l.opened != 0 {
			t.Fatalf("with every decoy of eight days at 0, a landing %q opened %d turns, want 0: fewer than %d lit lines wake nothing whatever the line", h, l.opened, core.Defaults.WakeLines)
		}
	}
	// One landing short of the cold start, every decoy past the landing: the lamp's line
	// still stands in.
	if l := land(at{scores: []float64{2 * score, 2 * score, 2 * score}, records: cold - 1}); l.opened != 1 {
		t.Fatalf("a record of %d landings over eight days, short of the cold start's %d, set the line: the landing opened %d turns, want 1", cold-1, cold, l.opened)
	}
	// The cold start's landings, every decoy past the landing, held over a second short of one
	// WakeDecoyEvery: k is 0, so the lamp's line still stands in.
	short := core.Defaults.WakeDecoyEvery - time.Second
	if l := land(at{scores: []float64{2 * score, 2 * score, 2 * score}, records: cold, span: short}); l.opened != 1 {
		t.Fatalf("a record of the cold start's %d landings over %v, short of %v, set the line: the landing opened %d turns, want 1", cold, short, core.Defaults.WakeDecoyEvery, l.opened)
	}
	// The newest closed loop is one the landing does not light; an older one is worded as
	// the lit loop. With one loop open, the newest alone is the decoy.
	if l := land(at{closed: []string{ask, other}}); l.last != 0 {
		t.Fatalf("with one loop open, the landing scored a closed loop older than the newest: it recorded %.1f, want 0 (the newest, %q, lights nothing)", l.last, other)
	}
	// With two loops open, the two newest closed loops are the decoys.
	if l := land(at{open: []string{ask, other}, closed: []string{ask, other}}); l.last != score {
		t.Fatalf("with two loops open, the landing recorded %.1f, want %.1f: as many of the newest closed loops as open loops, the older worded as the lit loop", l.last, score)
	}
}
