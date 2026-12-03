package underlay_test

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/store"
	"plebian/server/underlay"
)

// Three open loops and the lines that light each of them, past the lamp's line. The thread
// holds A's words alone, fewer than ColdStart, so each word's thread information is its
// English rarity (B's and C's words reach the grammar with the lines that hold them).
var (
	loopA  = "ask Marisol whether the hydraulic coupler shipped"
	loopB  = "find out whether Dmitri fixed the excavator gearbox"
	loopC  = "check whether the zinc flashing reached Tolliver"
	linesA = []string{"Marisol said the hydraulic coupler shipped Tuesday", "the hydraulic coupler from Marisol shipped", "hydraulic parts from Marisol arrive Friday"}
	linesB = []string{"Dmitri fixed the excavator gearbox", "the excavator gearbox is fixed says Dmitri", "Dmitri said the excavator runs now"}
	linesC = []string{"the zinc flashing reached Tolliver", "Tolliver got the zinc flashing", "zinc flashing at Tolliver yesterday"}
)

// row writes a heard row at its wall time without landing it, its lines said by two voices
// in turn.
func (e *env) row(t *testing.T, at time.Time, lines ...string) int64 {
	return e.rowFrom(t, at, 0, lines...)
}

// rowFrom writes a row whose first line is the stretch's line from (voices alternate by it).
func (e *env) rowFrom(t *testing.T, at time.Time, from int, lines ...string) int64 {
	s := at.Format(time.RFC3339)
	r := underlay.Row{Source: "talk"}
	for i, l := range lines {
		r.Lines = append(r.Lines, underlay.Line{Speaker: fmt.Sprintf("voice %d", 1+(from+i)%2), At: s, Text: l})
	}
	id, err := e.s.AddHeard(ctx, store.HeardRow{Source: "talk", At: s, End: s, Bytes: r.Bytes(), Landed: s})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// loops opens A, B and C after a working week of background talk, then closes three loops
// (A's wording the newest), so each landing records A's score as its best decoy.
func loops(t *testing.T) *env {
	e := open(t)
	n := e.thread(t, core.Owner, loopA)
	background(t, e)
	for _, l := range []string{loopA, loopB, loopC} {
		e.s.DB.Exec(`INSERT INTO loops(kind, text, opened_turn) VALUES('order', ?, ?)`, l, n)
	}
	for _, l := range []string{"invoice the gravel yard for the Wednesday load", "call the crew about the weather", loopA} {
		e.s.DB.Exec(`INSERT INTO loops(kind, text, opened_turn, closed_turn) VALUES('question', ?, ?, ?)`, l, n, n)
	}
	return e
}

// heard is what the landed rows left: each row's bytes and wall time, its pages (line
// fragments) and, over every word the rows hold, its uses in the heard body; keyed by wall
// time, so ids and ticks, which follow arrival, do not count, nor do the rules the grammar
// induces from the lines (n.grammar), which follow arrival too.
func (e *env) heard(t *testing.T, rows []int64) string {
	var b strings.Builder
	words := map[string]bool{}
	for _, id := range rows {
		var at string
		e.s.DB.QueryRow(`SELECT at FROM heard WHERE id=?`, id).Scan(&at)
		raw, err := e.s.HeardBytes(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "row %s %q\n", at, raw)
		r, _ := e.s.DB.Query(`SELECT part, start, stop, tokens, writer, kind FROM fragments WHERE heard=? ORDER BY part`, id)
		for r.Next() {
			var part, start, stop, tokens int
			var writer, kind string
			r.Scan(&part, &start, &stop, &tokens, &writer, &kind)
			fmt.Fprintf(&b, "page %s %d %d %d %d %s %s\n", at, part, start, stop, tokens, writer, kind)
		}
		r.Close()
		row, _ := underlay.Parse(raw)
		for _, l := range row.Lines {
			for _, w := range grammar.Tokenize([]byte(l.Text)) {
				if grammar.IsWord(w) {
					words[strings.ToLower(string(w))] = true
				}
			}
		}
	}
	for w := range words {
		if id, ok := e.g.Terminal(w); ok {
			fmt.Fprintf(&b, "uses %s %d\n", w, e.g.Uses(ctx, id, grammar.Heard))
		}
	}
	ls := strings.Split(strings.TrimSpace(b.String()), "\n")
	sort.Strings(ls)
	return strings.Join(ls, "\n")
}

func (e *env) lastDecoy() float64 {
	var s float64
	e.s.DB.QueryRow(`SELECT score FROM decoys ORDER BY id DESC LIMIT 1`).Scan(&s)
	return s
}

// lines is what landed rows left, whatever rows they were cut into: each line's text, words
// and writer, and, over every word the lines hold, its uses in the heard body.
func (e *env) lines(t *testing.T, rows []int64) string {
	var out []string
	words := map[string]bool{}
	for _, id := range rows {
		raw, err := e.s.HeardBytes(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		r, _ := e.s.DB.Query(`SELECT start, stop, tokens, writer, kind FROM fragments WHERE heard=? ORDER BY part`, id)
		for r.Next() {
			var start, stop, tokens int
			var writer, kind string
			r.Scan(&start, &stop, &tokens, &writer, &kind)
			out = append(out, fmt.Sprintf("line %q %d %s %s", raw[start:stop], tokens, writer, kind))
			for _, w := range grammar.Tokenize(raw[start:stop]) {
				if grammar.IsWord(w) {
					words[strings.ToLower(string(w))] = true
				}
			}
		}
		r.Close()
	}
	for w := range words {
		if id, ok := e.g.Terminal(w); ok {
			out = append(out, fmt.Sprintf("uses %s %d", w, e.g.Uses(ctx, id, grammar.Heard)))
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

// MR-2 (n.underlay D16, D17, D21), TP-07 heard wake: a stretch that arrives as two rows, cut
// at a line boundary and landed one after the other, leaves the same lines (text, words,
// writer) and uses of each word as the stretch landed as one row; the first row, scored on
// the body the one row was scored on, lights the loops of which it holds three of the one
// row's lit lines (A, scored to the bit as the one row scored it), and nothing the one row
// did not; the second lights the loop whose lines it holds together (B); the loop whose lit
// lines the cut parted (C, two and one) lights in neither; one turn at most for each row. Cut
// inside a line instead, the line's halves are lines of their own, each scored on its own
// words: A's third line, parted, lights A in neither half, so only B lights.
func TestSplitLanding(t *testing.T) {
	at := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	stretch := []string{linesA[0], linesC[0], linesA[1], linesC[1], linesA[2], linesB[0], linesC[2], linesB[1], linesB[2]}

	whole := loops(t)
	w := whole.row(t, at, stretch...)
	if err := whole.u.Land(ctx, w); err != nil {
		t.Fatal(err)
	}
	if len(whole.opened) != 1 || !strings.HasSuffix(whole.opened[0], "lit: order 1, order 2, order 3") {
		t.Fatalf("the stretch as one row opened %q, want one turn lighting A, B and C", whole.opened)
	}
	wholeA := whole.lastDecoy()

	cut := loops(t)
	c1, c2 := cut.row(t, at, stretch[:5]...), cut.rowFrom(t, at.Add(time.Minute), 5, stretch[5:]...)
	if err := cut.u.Land(ctx, c1); err != nil {
		t.Fatal(err)
	}
	firstA := cut.lastDecoy()
	if err := cut.u.Land(ctx, c2); err != nil {
		t.Fatal(err)
	}
	if len(cut.opened) != 2 || !strings.HasSuffix(cut.opened[0], "lit: order 1") || !strings.HasSuffix(cut.opened[1], "lit: order 2") {
		t.Fatalf("the stretch cut between lines into two rows opened %q, want one turn each: A, then B; C, its lit lines parted two and one, in neither", cut.opened)
	}
	if firstA != wholeA {
		t.Fatalf("the first row scored A's lines %v, the one row %v: the first row is scored on the body the one row was", firstA, wholeA)
	}
	if a, b := whole.lines(t, []int64{w}), cut.lines(t, []int64{c1, c2}); a != b {
		t.Fatalf("the stretch cut between lines left other lines or uses:\none row:\n%s\ncut:\n%s", a, b)
	}

	mid := loops(t)
	p1 := append(append([]string{}, stretch[:4]...), "hydraulic parts from")
	p2 := append([]string{"Marisol arrive Friday"}, stretch[5:]...)
	for _, id := range []int64{mid.row(t, at, p1...), mid.rowFrom(t, at.Add(time.Minute), 4, p2...)} {
		if err := mid.u.Land(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if len(mid.opened) != 1 || !strings.HasSuffix(mid.opened[0], "lit: order 2") {
		t.Fatalf("the stretch cut inside A's third line opened %q, want one turn lighting B: the halves are lines of their own, and neither lights A", mid.opened)
	}
}

// MR-1 (n.underlay D16, D17, D19, D21), TP-07: a day's landings landed in another arrival order
// leave the same heard rows (bytes, wall times), pages and uses of each word once the day has
// landed. Each landing is scored on the body the landings before it left, so what it lights is
// the same only where its lines clear the line by more than that body moves them, as these do:
// the first lights A and B in one turn, and C, whose lit lines the second and the fourth part
// two and one, lights in neither order.
func TestPermuteDay(t *testing.T) {
	day := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	stretches := [][]string{
		{linesA[0], linesB[0], "okay great", linesA[1], linesB[1], linesA[2], linesB[2]},
		{linesC[0], "Marisol called about the excavator", linesC[1]},
		{"the coupler and the gearbox both", "yeah"},
		{linesC[2], "the game was good"},
	}
	// land lands the day in order and returns what it left and, per stretch, the turns its
	// landing opened (each turn's lit loops).
	land := func(order []int) (string, [][]string) {
		e := loops(t)
		ids := make([]int64, len(stretches))
		lit := make([][]string, len(stretches))
		for _, i := range order {
			ids[i] = e.row(t, day.Add(time.Duration(i)*time.Hour), stretches[i]...)
			e.opened = nil
			if err := e.u.Land(ctx, ids[i]); err != nil {
				t.Fatal(err)
			}
			for _, o := range e.opened {
				lit[i] = append(lit[i], o[strings.Index(o, "lit:"):])
			}
		}
		return e.heard(t, ids), lit
	}
	h1, l1 := land([]int{0, 1, 2, 3})
	h2, l2 := land([]int{3, 2, 1, 0})
	if h1 != h2 {
		t.Fatalf("the day landed in another order left other heard rows, pages or uses:\nin order:\n%s\nreversed:\n%s", h1, h2)
	}
	want := fmt.Sprintf("%q", [][]string{{"lit: order 1, order 2"}, nil, nil, nil})
	if a, b := fmt.Sprintf("%q", l1), fmt.Sprintf("%q", l2); a != want || b != want {
		t.Fatalf("the day's landings opened %s in order, %s reversed; want %s in both: one turn for A and B by the first, none by the others (C's lit lines parted two and one, the second and the fourth)", a, b, want)
	}
}

// n.underlay D23: a row lands once. Landed again (a caller retrying, a restart replaying), it
// pages nothing new, records no use or decoy and opens no turn.
func TestRowLandsOnce(t *testing.T) {
	e := loops(t)
	x := e.row(t, time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC), linesA[0], linesA[1], linesA[2], "okay great")
	state := func() string {
		var frags, decoys int
		e.s.DB.QueryRow(`SELECT COUNT(*) FROM fragments WHERE heard IS NOT NULL`).Scan(&frags)
		e.s.DB.QueryRow(`SELECT COUNT(*) FROM decoys`).Scan(&decoys)
		total, _ := e.g.Totals(grammar.Heard)
		return fmt.Sprintf("heard lines %d, decoy records %d, heard uses %d, turns %q", frags, decoys, total, e.opened)
	}
	if err := e.u.Land(ctx, x); err != nil {
		t.Fatal(err)
	}
	once := state()
	if len(e.opened) != 1 {
		t.Fatalf("the row opened %q, want one turn lighting A", e.opened)
	}
	if err := e.u.Land(ctx, x); err != nil {
		t.Fatal(err)
	}
	if twice := state(); twice != once {
		t.Fatalf("the row landed twice left more than once: once %s; twice %s", once, twice)
	}
}
