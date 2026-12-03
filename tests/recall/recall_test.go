package recall_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/ink"
	"plebian/server/recall"
	"plebian/server/store"
	"plebian/tests/fixtures/year"
)

var ctx = context.Background()

func open(t *testing.T) (*store.Store, *grammar.G, *recall.R) {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "store.db"), store.DirBlobs{Dir: filepath.Join(dir, "blobs")})
	if err != nil {
		t.Fatal(err)
	}
	g, err := grammar.Open(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	s.SetSpeller(g)
	return s, g, &recall.R{S: s, G: g, P: core.Defaults}
}

func seal(t *testing.T, s *store.Store, g *grammar.G, r *recall.R, w core.Writer, kind, text string) int64 {
	t.Helper()
	sh := core.Sheet{Opener: core.ByOwner, Parts: []core.Part{{Kind: kind, Writer: w, At: "x", Meta: "c1 run", Text: []byte(text)}}}
	n, err := s.Seal(ctx, sh, store.TurnMeta{At: "x", Shown: "[]"})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Lay(ctx, n, sh, false); err != nil {
		t.Fatal(err)
	}
	return n
}

// TP-03 worked example: port 8080 has been in one call, which failed: its record is 0.33,
// under the strike line.
func TestWorkedExamplePort8080(t *testing.T) {
	s, g, r := open(t)
	seal(t, s, g, r, core.Agent, core.PartAgent, "the dev server is on port 8080")
	seal(t, s, g, r, core.Agent, core.PartCall, `{"command":"curl localhost port 8080"}`)
	n := seal(t, s, g, r, core.Agent, core.PartAgent, "port 8080 is the one")
	if err := r.Charge(ctx, n, "c1", []byte("port 8080"), false, "exit"); err != nil {
		t.Fatal(err)
	}
	tau := r.Trust(ctx, []byte("port 8080"))
	if math.Abs(tau-1.0/3) > 0.02 {
		t.Fatalf("port 8080's record is %.3f, want 0.33", tau)
	}
	if !r.Struck(ctx, []byte("port 8080")) {
		t.Fatal("port 8080 is not struck")
	}
	if got := r.Trust(ctx, []byte("brand new wording")); got != 0.5 {
		t.Fatalf("untested wording at %.3f, want ½", got)
	}
}

// TP-T5: rendering a fragment adds no ink; MR-2: render any number of times ⇒ identical S.
func TestShownIsNotUsed(t *testing.T) {
	s, g, r := open(t)
	seal(t, s, g, r, core.Owner, core.PartOwner, "the gravel goes by the culvert")
	n := seal(t, s, g, r, core.Agent, core.PartAgent, "the gravel goes by the culvert, noted")
	before := r.Ink(ctx, []byte("the gravel goes by the culvert"), grammar.Thread, float64(n+1))
	for i := 0; i < 50; i++ {
		r.Lamp(ctx, []byte("gravel culvert"), float64(n+1), nil)
		r.Ink(ctx, []byte("the gravel goes by the culvert"), grammar.Thread, float64(n+1))
	}
	after := r.Ink(ctx, []byte("the gravel goes by the culvert"), grammar.Thread, float64(n+1))
	if before != after || before == 0 {
		t.Fatalf("ink moved from %v to %v by being shown", before, after)
	}
}

// TP-T6: repetition never moves trust; only outcomes write trust.
func TestRepetitionNeverMovesTrust(t *testing.T) {
	s, g, r := open(t)
	n := seal(t, s, g, r, core.Agent, core.PartAgent, "the backup runs at midnight")
	r.Charge(ctx, n, "c1", []byte("backup runs"), true, "exit")
	before := r.Trust(ctx, []byte("the backup runs at midnight"))
	for i := 0; i < 20; i++ {
		seal(t, s, g, r, core.Agent, core.PartAgent, "the backup runs at midnight")
		seal(t, s, g, r, core.Owner, core.PartOwner, "the backup runs at midnight")
	}
	if after := r.Trust(ctx, []byte("the backup runs at midnight")); after != before {
		t.Fatalf("trust moved %.4f → %.4f by repetition", before, after)
	}
}

// TP-T15 and MR-1: wall-clock gaps between turns change no value; only turns count.
func TestIdleIsFree(t *testing.T) {
	values := func(at string) float64 {
		s, g, r := open(t)
		for i := 0; i < 5; i++ {
			sh := core.Sheet{Opener: core.ByOwner, Parts: []core.Part{{Kind: core.PartOwner, Writer: core.Owner, At: at, Text: []byte("order more fence posts")}}}
			n, _ := s.Seal(ctx, sh, store.TurnMeta{At: at, Shown: "[]"})
			g.Index(ctx, n, sh, false, core.Defaults)
		}
		return r.Ink(ctx, []byte("order more fence posts"), grammar.Thread, 2000)
	}
	a, b := values("2026-11-27T10:00:00Z"), values("2036-01-01T00:00:00Z")
	if a != b {
		t.Fatalf("ink depends on wall time: %v vs %v", a, b)
	}
}

// TP-01, λ = N^r: a cue that pins a fragment outweighs any age gap. On a store past its
// first sleep pass, a fact told once, a season of the synthetic year ago, is lit above
// every fresher line that shares only the cue's common words, however much ink those
// lines hold. The sleep pass's part in recall runs as the loop runs it when the agent
// never idles (every SleepTurns turns), so a later line darkens the fact only by what it
// retraces past the store's own median.
func TestCuePinsOld(t *testing.T) {
	s, g, r := open(t)
	var n int64
	line := func(i int) {
		n = seal(t, s, g, r, core.Owner, core.PartOwner, fmt.Sprintf("the code for shed %d is fine", i))
		if n%int64(core.Defaults.SleepTurns) == 0 {
			if err := r.ResampleCover(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	for n < int64(core.Defaults.SleepTurns) {
		line(int(n))
	}
	told := seal(t, s, g, r, core.Owner, core.PartOwner, "the ferry reservation code is QX7M2")
	for n-told < int64(year.Turns*31/year.Days) {
		line(int(n))
	}
	lit := r.Lamp(ctx, []byte("what is the ferry reservation code"), float64(n+1), nil)
	if len(lit) == 0 || !strings.Contains(lit[0].Text, "QX7M2") {
		var top []string
		for _, l := range lit {
			if len(top) < 3 || strings.Contains(l.Text, "QX7M2") {
				top = append(top, fmt.Sprintf("%q (λ %.1f, v %.4f)", l.Text, l.Lambda, l.V))
			}
		}
		t.Fatalf("the cue that pins the fact %d turns back lit %v", n-told, top)
	}
}

// TP-01 (L): a later line covers by the share it retraces past the store's own median, so
// small talk sharing a few common words with a fact leaves its light whole. The median is
// the sleep pass's, resampled every SleepTurns turns as the loop runs it when the agent
// never idles; the fact is the newest line holding the labels it shares with the next
// line, so that line reaches it.
func TestCoverZeroedAtMedian(t *testing.T) {
	s, g, r := open(t)
	var n int64
	for n < int64(core.Defaults.SleepTurns) {
		n = seal(t, s, g, r, core.Owner, core.PartOwner, fmt.Sprintf("the code for shed %d is fine", n))
	}
	if err := r.ResampleCover(ctx); err != nil {
		t.Fatal(err)
	}
	told := seal(t, s, g, r, core.Owner, core.PartOwner, "the ferry reservation code is QX7M2")
	seal(t, s, g, r, core.Owner, core.PartOwner, fmt.Sprintf("the code for shed %d is fine", n+1))
	var light float64
	s.DB.QueryRow(`SELECT light FROM fragments WHERE turn=?`, told).Scan(&light)
	if light != 1 {
		t.Fatalf("a shed line sharing the fact's common words darkened it to %.4f (zero point %s)", light, s.Setting(ctx, "cover_zero"))
	}
}

// TP-01 (L) and TP-T16: a line takes covers until a sleep pass would have consolidated
// it, and after that only from a sheet lying directly over it. A new line's labels reach
// every earlier line holding them laid fewer than SleepTurns turns before, and the newest
// one however old; its words reach their newest holder. So a version told exactly
// SleepTurns turns back, beneath newer ones, keeps its light, one told a turn later takes
// the cover, and a line's cover reads what its labels hold in a sleep pass's span of turns
// however long the history (L0162); a restatement or a whole repeat of a line older than
// the span still lies over it, through a label alone or a lone word. The line it retraces
// most, the newest on a tie, is its parent.
func TestCoverUntilConsolidated(t *testing.T) {
	s, g, r := open(t)
	span := int64(core.Defaults.SleepTurns)
	var last int64
	say := func(text string) int64 {
		last = seal(t, s, g, r, core.Owner, core.PartOwner, text)
		return last
	}
	version := func(day string) int64 { return say("the gravel goes by the culvert on " + day) }
	fill := func(to int64) {
		for last < to {
			last = seal(t, s, g, r, core.Agent, core.PartAgent, fmt.Sprintf("x%d", last)) // one new word: no label
		}
	}
	light := func(turn int64) (l float64) {
		s.DB.QueryRow(`SELECT light FROM fragments WHERE turn=?`, turn).Scan(&l)
		return l
	}
	parent := func(turn int64) (p int64) {
		s.DB.QueryRow(`SELECT COALESCE(p.turn, 0) FROM fragments f LEFT JOIN fragments p ON p.id=f.parent WHERE f.turn=?`, turn).Scan(&p)
		return p
	}
	friday := version("Friday")
	hedgerow := say("hedgerow")
	gate := say("the north gate code is 4417")
	for _, w := range strings.Fields("the north gate code is 4417") {
		say(w) // each word's newest holder is now a line of its own: only the gate line's labels lead back to it
	}
	fill(friday + span)

	// Past the span, a sheet lying directly over a line still covers it.
	was := light(friday)
	monday := version("Monday")
	if l := light(friday); l >= was {
		t.Fatalf("the version told %d turns back, past a sleep pass's span, kept its light %.4f under the next version, which lies directly over it", monday-friday, l)
	}
	if p := parent(monday); p != friday {
		t.Fatalf("the version told %d turns later has parent turn %d, not the version it lies over (turn %d)", monday-friday, p, friday)
	}
	sunday := version("Sunday")
	if n := say("hedgerow"); parent(n) != hedgerow {
		t.Fatalf("a one-word line told again %d turns later has parent turn %d, not its first telling (turn %d): its word reached nothing past the span", n-hedgerow, parent(n), hedgerow)
	}
	was = light(gate)
	if n := say("the north gate code is 5521"); light(gate) >= was || parent(n) != gate {
		t.Fatalf("restated %d turns later, linked only by its labels, the gate line kept its light %.4f (was %.4f) and the restatement's parent is turn %d, not it (turn %d)", n-gate, light(gate), was, parent(n), gate)
	}

	// Within the span every later sheet covers; from the span on, only one lying directly over.
	fill(sunday + span - 3)
	saturday := version("Saturday")
	before := map[int64]float64{}
	for _, m := range []int64{friday, monday, sunday, saturday} {
		before[m] = light(m)
	}
	n := version("Thursday")
	for _, m := range []int64{friday, monday} {
		if l := light(m); l != before[m] {
			t.Fatalf("the version told %d turns back, beneath newer ones, lost light under the newest (%.4f → %.4f): the cover reached a line a sleep pass's span (%d turns) or more back", n-m, before[m], l, span)
		}
	}
	for _, m := range []int64{sunday, saturday} {
		if l := light(m); l >= before[m] {
			t.Fatalf("the version told %d turns back kept its light %.4f under a line retracing it: the cover fell short of a sleep pass's span (%d turns)", n-m, l, span)
		}
	}
	if p := parent(n); p != saturday {
		t.Fatalf("the newest version's parent is turn %d, not the version it lies over (turn %d)", p, saturday)
	}
}

// TP-02 step 5: a first sighting holds the label its second sighting forms, so the label's
// newest earlier holder is the first sighting even when every word the two share was
// written since: told again, a line's parent is the line it repeats.
func TestFirstSightingHoldsItsLabel(t *testing.T) {
	s, g, r := open(t)
	told := seal(t, s, g, r, core.Owner, core.PartOwner, "the north gate code is 4417")
	for _, w := range strings.Fields("the north gate code is 4417") {
		seal(t, s, g, r, core.Owner, core.PartOwner, w)
	}
	n := seal(t, s, g, r, core.Owner, core.PartOwner, "the north gate code is 4417")
	var first, parent int64
	s.DB.QueryRow(`SELECT id FROM fragments WHERE turn=?`, told).Scan(&first)
	s.DB.QueryRow(`SELECT COALESCE(parent, 0) FROM fragments WHERE turn=?`, n).Scan(&parent)
	if parent != first {
		t.Fatalf("told again after each of its words, the line's parent is %d, not its first telling %d", parent, first)
	}
}

// A turn whose first sightings lie in an earlier turn that no longer rebuilds is still
// indexed and laid: the other first sightings hold their labels, the line they lead back
// to takes its cover and is the new line's parent, and the error names the turn for the
// loop's log.
func TestLayPastAFailedRebuild(t *testing.T) {
	s, g, r := open(t)
	say := func(text string) int64 { return seal(t, s, g, r, core.Owner, core.PartOwner, text) }
	gate := say("north gate code is 4417")
	gravel := say("gravel goes by culvert on Friday") // no word or pair of the gate line's
	for _, w := range strings.Fields("north gate code is 4417 gravel goes by culvert on Friday") {
		say(w) // only the labels each line's first sighting forms lead back to it
	}
	if _, err := s.DB.Exec(`UPDATE turns SET spelling=(SELECT spelling FROM turns WHERE id=?) WHERE id=?`, gravel, gate); err != nil {
		t.Fatal(err)
	}
	s.Cache()
	var was float64
	s.DB.QueryRow(`SELECT light FROM fragments WHERE turn=?`, gravel).Scan(&was)
	sh := core.Sheet{Opener: core.ByOwner, Parts: []core.Part{{Kind: core.PartOwner, Writer: core.Owner, At: "x", Meta: "c1 run",
		Text: []byte("north gate code is 5521 and gravel goes by culvert on Monday")}}}
	n, err := s.Seal(ctx, sh, store.TurnMeta{At: "x", Shown: "[]"})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Lay(ctx, n, sh, false); !errors.Is(err, store.ErrHash) {
		t.Fatalf("laid over a turn that no longer rebuilds, the error is %v, not the rebuild's", err)
	}
	var light float64
	var parent int64
	s.DB.QueryRow(`SELECT light FROM fragments WHERE turn=?`, gravel).Scan(&light)
	s.DB.QueryRow(`SELECT COALESCE(p.turn, 0) FROM fragments f LEFT JOIN fragments p ON p.id=f.parent WHERE f.turn=?`, n).Scan(&parent)
	if light >= was || parent != gravel {
		t.Fatalf("past turn %d failing to rebuild, the gravel line kept its light %.4f (was %.4f) and the new line's parent is turn %d, not it (turn %d)", gate, light, was, parent, gravel)
	}
}

// TP-01 λ and TP-T16: a cue word rarer than the store's median word reaches every line
// holding it laid fewer than SleepTurns turns before the turn being assembled, and the
// newest one out of view laid before that, however old, the newest a sleep pass has
// consolidated; a word as common as the median word or more reaches only its newest
// holder. So beneath newer ones, a holder laid SleepTurns−1 turns back is lit, one laid
// exactly SleepTurns back is lit as the newest consolidated, and one laid a turn before
// it is not; past the span only the newest holder is lit, and the next one once the
// newest is in view; a word one use rarer than the median word reaches the span, the
// median word's equals and anything commoner do not (L0229: a bound held from both sides).
func TestLampUntilConsolidated(t *testing.T) {
	s, g, r := open(t)
	span := int64(core.Defaults.SleepTurns)
	var n int64 // the newest sealed turn
	say := func(text string) int64 {
		n = seal(t, s, g, r, core.Agent, core.PartAgent, text)
		return n
	}
	shed := func() int64 { return say(fmt.Sprintf("the code for shed %d is fine", n+1)) }
	old := say("the reservation was made in march")
	newest := say("the reservation was moved to april")
	cancelled := say("the ferry was cancelled once")
	say(fmt.Sprintf("the code for shed %d is", n+1)) // fine is one use rarer than the shed words
	now := 2*span + 2                                // the turn being assembled
	for n < now-span-2 {
		shed()
	}
	past := say("the ferry was full on monday")
	at := say("the ferry leaves at nine")
	inside := say("the ferry was late again")
	for n < now-10 {
		shed()
	}
	filler := n // a shed line in the span, no word's newest holder
	for n < now-3 {
		shed()
	}
	say("the ferry runs on sunday")
	shed()
	if n != now-1 || now-past != span+1 || now-at != span || now-inside != span-1 {
		t.Fatalf("laid to turn %d, the edge at %d, %d and %d: the case is off its marks", n, past, at, inside)
	}
	if err := r.KeepMedianWord(ctx); err != nil { // the sleep pass
		t.Fatal(err)
	}
	median, _ := strconv.ParseFloat(s.Setting(ctx, recall.MedianWordKey), 64)
	info := func(w string) float64 {
		id, _ := g.Terminal(w)
		return r.Info(ctx, id, grammar.Thread)
	}
	if !(info("fine") > median && info("shed") == median && info("code") == median && info("the") < median) {
		t.Fatalf("the median word's information is %.4f; fine %.4f, shed %.4f, code %.4f, the %.4f: the case is off its marks", median, info("fine"), info("shed"), info("code"), info("the"))
	}
	lit := func(cue string, exclude map[int64]bool) map[int64]bool {
		out := map[int64]bool{}
		for _, l := range r.Lamp(ctx, []byte(cue), float64(now), exclude) {
			out[l.Turn] = true
		}
		return out
	}
	if l := lit("ferry", nil); !l[inside] || !l[at] || l[past] || l[cancelled] {
		t.Errorf("beneath newer lines, ferry lit the line laid %d turns back: %v, the one laid %d back, the newest consolidated: %v, the one laid %d back: %v, and the one laid %d back: %v: the lamp's reach is not a sleep pass's span (%d turns) and its newest consolidated line", now-inside, l[inside], now-at, l[at], now-past, l[past], now-cancelled, l[cancelled], span)
	}
	if l := lit("reservation", nil); !l[newest] || l[old] {
		t.Errorf("past the span reservation lit its newest holder (turn %d): %v, and the one before it (turn %d): %v", newest, l[newest], old, l[old])
	}
	var held int64
	s.DB.QueryRow(`SELECT id FROM fragments WHERE turn=?`, newest).Scan(&held)
	if l := lit("reservation", map[int64]bool{held: true}); !l[old] {
		t.Errorf("with its newest holder in view, reservation lit %v, not the holder before it (turn %d)", l, old)
	}
	if l := lit("fine", nil); !l[filler] {
		t.Errorf("fine, one use rarer than the median word, did not light the line laid %d turns back", now-filler)
	}
	for _, cue := range []string{"shed code", "the"} {
		if l := lit(cue, nil); l[filler] {
			t.Errorf("%q, no rarer than the median word, lit the line laid %d turns back, not the newest holder of any of its words", cue, now-filler)
		}
	}
	// The median word's equals reach their newest holder, and the one before it once the
	// newest is in view: the bound from the other side.
	var last int64
	s.DB.QueryRow(`SELECT id FROM fragments WHERE turn=?`, now-1).Scan(&last)
	if l := lit("shed code", nil); len(l) != 1 || !l[now-1] {
		t.Errorf("shed code lit %v, not its words' newest holder alone (turn %d)", l, now-1)
	}
	if l := lit("shed code", map[int64]bool{last: true}); len(l) != 1 || !l[now-3] {
		t.Errorf("with its words' newest holder in view, shed code lit %v, not the holder before it alone (turn %d)", l, now-3)
	}
}

// TP-01 λ: the lamp ranks by light, and the newest line the sleep pass has consolidated
// took its own span's covers before it was consolidated: told again and talked over, or
// the agent's echo of a telling, it can lie dark over a telling no line laid since has
// touched. So a word rarer than the store's median word also lights every line holding it
// in the turn of its newest holder laid a sleep pass's span before the newest consolidated
// one: here the telling and its echo, told exactly a span before the echo laid alone.
// Lines between them, and the turn before the telling, stay dark: the reach stays a span's
// holders and one turn. What followed and the signature check, which rank by no light,
// reach no further than the newest consolidated (TestFollowedUntilConsolidated).
func TestLampShieldedTurn(t *testing.T) {
	s, _, r := open(t)
	span := int64(core.Defaults.SleepTurns)
	var n int64
	turn := func(parts ...core.Part) int64 {
		sh := core.Sheet{Opener: core.ByOwner, Parts: parts}
		var err error
		if n, err = s.Seal(ctx, sh, store.TurnMeta{At: "x", Shown: "[]"}); err != nil {
			t.Fatal(err)
		}
		if err := r.Lay(ctx, n, sh, false); err != nil {
			t.Fatal(err)
		}
		return n
	}
	owner := func(text string) core.Part {
		return core.Part{Kind: core.PartOwner, Writer: core.Owner, At: "x", Meta: "m", Text: []byte(text)}
	}
	agent := func(text string) core.Part {
		return core.Part{Kind: core.PartAgent, Writer: core.Agent, At: "x", Text: []byte(text)}
	}
	shed := func() { turn(agent(fmt.Sprintf("the code for shed %d is fine", n+1))) }
	before := turn(agent("the dentist was booked in march"))
	told := turn(owner("the kids' dentist is Dr Lindqvist"), agent("noted, the kids' dentist"))
	between := turn(owner("the dentist moved to may"))
	for n < told+span-1 {
		shed()
	}
	echo := turn(agent("noted, the kids' dentist"))
	now := echo + span // the turn being assembled: the echo is the newest consolidated holder
	for n < now-1 {
		shed()
	}
	if echo-told != span || between != told+1 || n != now-1 {
		t.Fatalf("the telling at %d, the line between at %d, the echo at %d, laid to %d: the case is off its marks", told, between, echo, n)
	}
	if err := r.KeepMedianWord(ctx); err != nil { // the sleep pass
		t.Fatal(err)
	}
	lit := func(exclude map[int64]bool) []string {
		var out []string
		for _, l := range r.Lamp(ctx, []byte("dentist"), float64(now), exclude) {
			out = append(out, fmt.Sprintf("%d %s", l.Turn, l.Text))
		}
		sort.Strings(out)
		return out
	}
	want := []string{fmt.Sprintf("%d noted, the kids' dentist", told), fmt.Sprintf("%d the kids' dentist is Dr Lindqvist", told), fmt.Sprintf("%d noted, the kids' dentist", echo)}
	sort.Strings(want)
	if got := lit(nil); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("dentist lit %q: not its newest consolidated holder (turn %d) and the turn it shields, a span before (turn %d), alone: neither the line between them (turn %d) nor the turn before (turn %d)", got, echo, told, between, before)
	}
	// With the echo in view the line between is the newest consolidated holder, and no
	// turn lies a span before it.
	var held int64
	s.DB.QueryRow(`SELECT id FROM fragments WHERE turn=?`, echo).Scan(&held)
	if got := lit(map[int64]bool{held: true}); strings.Join(got, "|") != fmt.Sprintf("%d the dentist moved to may", between) {
		t.Fatalf("with the echo in view, dentist lit %q, not the newest consolidated holder before it alone (turn %d), whose shielded turn lies before the store", got, between)
	}
}

// TP-04 and TP-T16: what followed reaches past exchanges as the lamp reaches lines,
// through the owner's own lines only: for a word rarer than the store's median word every
// exchange in a sleep pass's span before this one and the newest one before the span; for
// a word as common as the median word or more, the newest. Asked again, a step done two
// turns back, SleepTurns−1 turns back and exactly SleepTurns back counts three times, not
// with the one done a turn before that; a step done only past the span counts once,
// through its newest asking, though the agent has restated the owner's words since or the
// call held them; owner words all as common as the median word reach only their newest
// past exchange in the span, not the one being assembled, and with a word one use rarer
// every exchange in the span holding it.
func TestFollowedUntilConsolidated(t *testing.T) {
	s, g, r := open(t)
	span := int64(core.Defaults.SleepTurns)
	var n int64
	filler := func() {
		n = seal(t, s, g, r, core.Agent, core.PartAgent, fmt.Sprintf("the code for shed %d is fine", n+1))
	}
	ask := func(owner, command string) int64 {
		in := fmt.Sprintf(`{"command":%q}`, command)
		sh := core.Sheet{Opener: core.ByOwner, Parts: []core.Part{
			{Kind: core.PartOwner, Writer: core.Owner, At: "x", Meta: "m", Text: []byte(owner)},
			{Kind: core.PartCall, Writer: core.Agent, At: "x", Meta: "c1 run", Text: []byte(in)}}}
		var err error
		if n, err = s.Seal(ctx, sh, store.TurnMeta{At: "x", Shown: "[]"}); err != nil {
			t.Fatal(err)
		}
		if err := r.Lay(ctx, n, sh, false); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB.Exec(`INSERT INTO calls(turn, call_id, tool, class, state, exit_code) VALUES(?, 'c1', 'run', 'local change', 'done', 0)`, n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	photos := func() int64 { return ask("back up the photos to the vault", "backup photos --dest /mnt/vault") }
	logs := func() int64 { return ask("rotate the camera logs now", "logs rotate --keep 30") }
	logs()
	filler()
	logs()
	n = seal(t, s, g, r, core.Agent, core.PartAgent, "rotate the camera logs now: done") // the agent restates them
	ask("prune the hedge by the gate", "prune the hedge by the gate")                    // a call holding the owner's words
	// The photos asked exactly a span before the newest consolidated asking: the turn the
	// lamp's reach would shield, which what followed, ranking by no light, does not reach.
	shielded := photos()
	from := shielded + 2*span // the exchange being assembled opens here
	for n < from-span-2 {
		filler()
	}
	past := photos()
	at := photos()
	inside := photos()
	// The median word's equals and a word one use rarer: code, for, shed and is are said in
	// every shed line, the three exchanges below and the one being assembled; fine in every
	// shed line, two of them and the one being assembled.
	for n < from-21 {
		filler()
	}
	ask("the code for shed is fine", "east check")
	for n < from-16 {
		filler()
	}
	ask("the code for shed is", "north check")
	for n < from-11 {
		filler()
	}
	ask("the code for shed is fine", "west check")
	for n < from-3 {
		filler()
	}
	photos()
	filler()
	if n != from-1 || from-past != span+1 || from-at != span || from-inside != span-1 {
		t.Fatalf("laid to turn %d, the edge at %d, %d and %d: the case is off its marks", n, past, at, inside)
	}
	// The exchange being assembled opens with the owner's words: not a past exchange, so
	// not the newest holder of a common word.
	ask("the code for shed is fine", "south check")
	if err := r.KeepMedianWord(ctx); err != nil { // the sleep pass
		t.Fatal(err)
	}
	median, _ := strconv.ParseFloat(s.Setting(ctx, recall.MedianWordKey), 64)
	info := func(w string) float64 {
		id, _ := g.Terminal(w)
		return r.Info(ctx, id, grammar.Thread)
	}
	uses := func(w string) int {
		id, _ := g.Terminal(w)
		return g.Uses(ctx, id, grammar.Thread)
	}
	if !(info("fine") > median && uses("fine") == uses("shed")-1 && info("code") == median && info("for") == median && info("shed") == median && info("is") == median) {
		t.Fatalf("the median word's information is %.4f; fine %.4f (%d uses), code %.4f, for %.4f, shed %.4f (%d uses), is %.4f: the case is off its marks", median, info("fine"), uses("fine"), info("code"), info("for"), info("shed"), uses("shed"), info("is"))
	}
	followed := func(cue string) map[string]int {
		out := map[string]int{}
		for _, f := range r.Followed(ctx, []byte(cue), nil, nil, from, time.Time{}, nil) {
			out[f.Step] = f.N
		}
		return out
	}
	count := func(cue string) (n int) { // the cues share only "the": each brings back its own step
		for _, c := range followed(cue) {
			n += c
		}
		return n
	}
	if c := count("back up the photos to the vault"); c != 3 {
		t.Errorf("asked again, the photos step counts in %d exchanges, not 3: those laid 2 and %d turns back, in a sleep pass's span (%d turns), and the one laid %d back, the newest before it; not the one laid %d back or older, nor the one a span before the newest before the span (%d back)", c, from-inside, span, from-at, from-past, from-shielded)
	}
	if c := count("rotate the camera logs now"); c != 1 {
		t.Errorf("asked again, the logs step, done only past the span and restated by the agent since, counts in %d exchanges, not 1 (its newest asking)", c)
	}
	if c := count("prune the hedge by the gate"); c != 1 {
		t.Errorf("asked again, the hedge step, done only past the span by a call holding the owner's words, counts in %d exchanges, not 1", c)
	}
	if f := followed("the code for shed is"); len(f) != 1 || f["run west"] != 1 {
		t.Errorf("owner words all as common as the median word brought back %v, not the newest past exchange holding them alone (run west, before the one being assembled)", f)
	}
	if f := followed("the code for shed is fine"); len(f) != 2 || f["run east"] != 1 || f["run west"] != 1 {
		t.Errorf("with fine, one use rarer than the median word, the owner's words brought back %v, not both exchanges in the span holding fine (run east, run west)", f)
	}
}

// TP-02 step 9 and TP-T16: the signature check takes, of a struck word's holders, only
// calls in turns holding a redline, so a failed call laid past a sleep pass's span comes
// back though the agent has restated its words since and a later call that worked holds
// them; with the failed call in view nothing older stands in for it.
func TestSignatureUntilConsolidated(t *testing.T) {
	s, g, r := open(t)
	span := int64(core.Defaults.SleepTurns)
	sealParts := func(parts ...core.Part) int64 {
		sh := core.Sheet{Opener: core.ByOwner, Parts: parts}
		n, err := s.Seal(ctx, sh, store.TurnMeta{At: "x", Shown: "[]"})
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Lay(ctx, n, sh, false); err != nil {
			t.Fatal(err)
		}
		return n
	}
	call := func(id, x string) core.Part {
		return core.Part{Kind: core.PartCall, Writer: core.Agent, At: "x", Meta: id + " portctl", Text: []byte(`{"x":"` + x + `"}`)}
	}
	failed := sealParts(call("c1", "restart port 8080 pump"))
	sealParts(core.Part{Kind: core.PartReading, Writer: core.Tool, At: "x", Meta: "c1 1 read 0 -", Text: []byte("connection refused")})
	sealParts(core.Part{Kind: core.PartAgent, Writer: core.Agent, At: "x", Text: []byte("port 8080 failed")})
	redo := sealParts(call("c2", "restart port 8443"))
	if _, err := s.DB.Exec(`INSERT INTO calls(turn, call_id, tool, class, state, exit_code) VALUES(?, 'c1', 'portctl', 'read', 'failed', 1), (?, 'c2', 'portctl', 'read', 'done', 0)`, failed, redo); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`INSERT INTO loops(kind, step, text, opened_turn, closed_turn, call_turn, call_id) VALUES('redline', 'portctl restart', 'connection refused', ?, ?, ?, 'c1')`, failed, redo, failed); err != nil {
		t.Fatal(err)
	}
	if err := r.Charge(ctx, failed, "c1", []byte("port 8080"), false, "exit"); err != nil {
		t.Fatal(err)
	}
	n := redo
	for n < failed+span+20 {
		n = seal(t, s, g, r, core.Agent, core.PartAgent, fmt.Sprintf("the code for shed %d is fine", n+1))
	}
	if err := r.KeepMedianWord(ctx); err != nil { // the sleep pass
		t.Fatal(err)
	}
	var frag int64
	s.DB.QueryRow(`SELECT id FROM fragments WHERE turn=? AND kind='call'`, failed).Scan(&frag)
	for _, writing := range []string{"port 8080", "port"} {
		got := r.Signatures(ctx, []byte(writing), n+1, nil)
		if len(got) != 1 || got[0].Turn != failed || string(got[0].Reading) != "connection refused" {
			t.Errorf("writing %q again, %d turns on, brought back %d failed calls (%+v), not the call that failed at turn %d beside its redline: the agent's line restating it or the call that worked since stood in for it", writing, n+1-failed, len(got), got, failed)
		}
		if got := r.Signatures(ctx, []byte(writing), n+1, map[int64]bool{frag: true}); len(got) != 0 {
			t.Errorf("with the failed call in view, writing %q brought back %+v", writing, got)
		}
	}
}

// Ledger L0001: folded ink ranks labels as the exact sum over every use does, except
// where two values lie within the deadband.
func TestInkRankMatchesReference(t *testing.T) {
	rnd := rand.New(rand.NewSource(7))
	const labels = 40
	type rec struct {
		st    ink.State
		times []float64
		ds    []float64
	}
	recs := make([]rec, labels)
	for turn := 1.0; turn <= 2000; turn++ {
		for i := range recs {
			// Each label is used with its own spacing, so histories differ in shape.
			if rnd.Float64() < 0.002*float64(i+1) {
				d := recs[i].st.Use(turn, core.Defaults.DecayK, core.Defaults.DecayAlpha)
				recs[i].times = append(recs[i].times, turn)
				recs[i].ds = append(recs[i].ds, d)
			}
		}
	}
	now := 2001.0
	type pair struct {
		i           int
		fold, exact float64
	}
	var ps []pair
	for i, r := range recs {
		if r.st.N == 0 {
			continue
		}
		ps = append(ps, pair{i, r.st.Ink(now), ink.Exact(now, r.times, r.ds)})
	}
	byFold := append([]pair(nil), ps...)
	sort.Slice(byFold, func(a, b int) bool { return byFold[a].fold > byFold[b].fold })
	for a := 0; a < len(byFold); a++ {
		for b := a + 1; b < len(byFold); b++ {
			x, y := byFold[a], byFold[b]
			if x.exact < y.exact {
				gap := math.Abs(x.exact-y.exact) / math.Max(x.exact, y.exact)
				if gap > core.Defaults.Deadband {
					t.Fatalf("labels %d and %d ranked against the reference by %.1f%% (fold %.4f %.4f, exact %.4f %.4f)", x.i, y.i, gap*100, x.fold, y.fold, x.exact, y.exact)
				}
			}
		}
	}
}

// Recall's per-lookup work does not grow with a label's uses (a sum over every use would
// be twenty times slower at 200K than at 10K), however regular or irregular the uses.
func TestFlatPerTurn(t *testing.T) {
	for _, p := range []float64{1, 0.7, 0.3, 0.05} {
		rnd := rand.New(rand.NewSource(7))
		build := func(uses int) (ink.State, float64) {
			var st ink.State
			turn := 0.0
			for n := 0; n < uses; {
				turn++
				if rnd.Float64() < p {
					st.Use(turn, core.Defaults.DecayK, core.Defaults.DecayAlpha)
					n++
				}
			}
			return st, turn + 1
		}
		small, ns := build(10000)
		big, nb := build(200000)
		r1 := testing.Benchmark(func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				small.Ink(ns)
			}
		})
		r2 := testing.Benchmark(func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				big.Ink(nb)
			}
		})
		t.Logf("ink, a use in %.0f%% of turns: %d ns at 10K uses, %d ns at 200K", 100*p, r1.NsPerOp(), r2.NsPerOp())
		if r2.NsPerOp() > 2*r1.NsPerOp() {
			t.Fatalf("ink with a use in %.0f%% of turns: %d ns at 200K uses vs %d ns at 10K", 100*p, r2.NsPerOp(), r1.NsPerOp())
		}
	}
}

// Ledger L0001: the kernel each use leaves is age^−d to within half the deadband, at every
// age the clock can count and every d that still matters after its turn, so two labels
// whose exact inks differ by more than the deadband keep their order; and each coarser
// grid (twice the step, one e-fold less tail, one less on top) breaks that.
func TestInkKernel(t *testing.T) {
	worst := func(step, tail, top float64) (float64, float64, float64) {
		var w, wd, wa float64
		for d := core.Defaults.DecayAlpha; d <= ink.DCap(core.Defaults.DecayAlpha); d *= 1.05 {
			for la := 0.0; la <= math.Log(ink.Horizon); la += 0.1 {
				a := math.Exp(la)
				if e := math.Abs(ink.Approx(d, a, step, tail, top)/math.Pow(a, -d) - 1); e > w {
					w, wd, wa = e, d, a
				}
			}
		}
		return w, wd, wa
	}
	if w, d, a := worst(ink.Step, ink.Tail, ink.Top); w > ink.Deadband/2 {
		t.Fatalf("the kernel is off by %.2f%% at d=%.2f, age %.3g", 100*w, d, a)
	}
	for _, g := range [][3]float64{{2 * ink.Step, ink.Tail, ink.Top}, {ink.Step, ink.Tail - 1, ink.Top}, {ink.Step, ink.Tail, ink.Top - 1}} {
		if w, _, _ := worst(g[0], g[1], g[2]); w <= ink.Deadband/2 {
			t.Fatalf("a coarser grid %v holds the kernel too (%.2f%%): the package's is not the coarsest", g, 100*w)
		}
	}
	// The state itself: a burst, a gap, a burst; every lookup within half the deadband.
	var st ink.State
	var times, ds []float64
	for _, turn := range []float64{1, 1, 1, 2, 3, 50, 50, 51, 4000, 4001, 4001, 4001} {
		d := st.Use(turn, core.Defaults.DecayK, core.Defaults.DecayAlpha)
		times, ds = append(times, turn), append(ds, d)
		for _, now := range []float64{turn, turn + 1, turn + 7, turn + 1e6} {
			if e := math.Abs(st.Ink(now)/ink.Exact(now, times, ds) - 1); e > ink.Deadband/2 {
				t.Fatalf("after the use at %.0f, ink at %.0f is off by %.2f%%", turn, now, 100*e)
			}
		}
	}
}
