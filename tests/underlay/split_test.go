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

// row writes a heard row at its wall time without landing it.
func (e *env) row(t *testing.T, at time.Time, lines ...string) int64 {
	s := at.Format(time.RFC3339)
	r := underlay.Row{Source: "talk"}
	for i, l := range lines {
		r.Lines = append(r.Lines, underlay.Line{Speaker: fmt.Sprintf("voice %d", 1+i%2), At: s, Text: l})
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

// MR-2 (n.underlay D16 to D18, D21), TP-07 heard wake: a landing split into two parts, landed
// in turn, leaves the same heard rows, pages and uses; the first part, scored on the body
// the whole was scored on, lights the loops whose lit lines it holds (A, scored to the bit
// as the whole scored it) and nothing the whole did not; the second lights the loop whose
// lines it holds together (B); the loop whose lit lines the split parted (C, two and one)
// lights in neither; one turn at most for each part.
func TestSplitLanding(t *testing.T) {
	at := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	one := []string{linesA[0], linesC[0], linesA[1], linesC[1], linesA[2]}
	two := []string{linesB[0], linesC[2], linesB[1], linesB[2]}

	whole := loops(t)
	w1, w2 := whole.row(t, at, one...), whole.row(t, at.Add(time.Minute), two...)
	if err := whole.u.Land(ctx, w1, w2); err != nil {
		t.Fatal(err)
	}
	if len(whole.opened) != 1 || !strings.HasSuffix(whole.opened[0], "lit: order 1, order 2, order 3") {
		t.Fatalf("the whole landing opened %q, want one turn lighting A, B and C", whole.opened)
	}
	wholeA := whole.lastDecoy()

	split := loops(t)
	s1, s2 := split.row(t, at, one...), split.row(t, at.Add(time.Minute), two...)
	if err := split.u.Land(ctx, s1); err != nil {
		t.Fatal(err)
	}
	firstA := split.lastDecoy()
	if err := split.u.Land(ctx, s2); err != nil {
		t.Fatal(err)
	}
	if len(split.opened) != 2 || !strings.HasSuffix(split.opened[0], "lit: order 1") || !strings.HasSuffix(split.opened[1], "lit: order 2") {
		t.Fatalf("the split landing's parts opened %q, want one turn each: A, then B; C, its lit lines parted two and one, in neither", split.opened)
	}
	if firstA != wholeA {
		t.Fatalf("the first part scored A's lines %v, the whole %v: the first part is scored on the body the whole was", firstA, wholeA)
	}
	if a, b := whole.heard(t, []int64{w1, w2}), split.heard(t, []int64{s1, s2}); a != b {
		t.Fatalf("the split left other heard rows, pages or uses:\nwhole:\n%s\nsplit:\n%s", a, b)
	}
}

// MR-1 (n.underlay D16, D17, D19, D21), TP-07: a day's landings landed in another arrival order
// leave the same heard rows (bytes, wall times), pages and uses of each word once the day has
// landed. Each landing is scored on the body the landings before it left, so what it lights is
// the same only where its lines clear the line by more than that body moves them, as these do:
// the first lights A and B in one turn, and C, whose lit lines the second and the fourth part
// two and one, lights in neither order. Each landing here is one row, so a split's rows (D18)
// are TestSplitLanding's.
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
