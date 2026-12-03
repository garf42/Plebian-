package recall_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"plebian/server/assemble"
	"plebian/server/budget"
	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/ink"
	"plebian/server/store"
	"plebian/tests/fixtures/year"
	"plebian/tests/kit"
)

// TP-T16 (Flat per-turn work): on a synthetic million-turn store, assembling a request
// takes no longer than on a thousand-turn store, within noise. Both stores live the same
// recent history through the real loop (n.assemble MR-3); the million-turn store has
// 999,000-odd turns of the synthetic year beneath it, written at the grammar and
// use-table level (G036). Each runs recall's part of the sleep pass every SleepTurns
// turns (zero point, median word), as the loop does. Then the same events are lived on
// both, one store after the other, and each stage of each turn's memory work is timed:
// the round trip and index (n.grammar), the cover of earlier lines (n.recall), the budget
// controller's read of the outcomes settled since the last opening and the opening
// request's spotlight, bands, build and count (n.assemble), and the whole event through
// the loop.
//
// Within noise: the median on the million-turn store is no more than the largest time
// the thousand-turn store took for the same events, so the bound is the small store's
// own spread on that machine at that hour, and nothing is picked. The sample is the
// spec's own count of samples before a fit (cold start: 20) of task events, alike in
// kind (each an owner message, a call, a reading and a reply), the year's next tasks
// lived back to back, so the small store stays about a thousand turns.
func TestTP16FlatPerTurn(t *testing.T) {
	long(t)
	big, small := 1_000_000, 1_000
	events := year.Year(1)

	smallDir := t.TempDir()
	s1 := newLife(t, smallDir, false, false)
	r := 0
	for ; s1.k.Turns() < small; r++ {
		s1.live(events[r])
		s1.sleep(t)
	}
	recent := s1.k.Turns()

	bigDir := t.TempDir()
	t0 := time.Now()
	deepPast(t, bigDir, big-recent)
	t.Logf("deep past: %d turns written in %v", big-recent, time.Since(t0).Round(time.Second))
	s2 := newLife(t, bigDir, false, false)
	t0 = time.Now()
	for _, e := range events[:r] {
		s2.live(e)
		s2.sleep(t)
	}
	t.Logf("recent history: %d events, %d turns on the small store, %d on the big one (%v)", r, recent, s2.k.Turns(), time.Since(t0).Round(time.Second))
	if s2.k.Turns() != big {
		t.Fatalf("the big store holds %d turns, want %d", s2.k.Turns(), big)
	}
	var nf int
	s2.k.S.DB.QueryRow(`SELECT n FROM counts WHERE key='thread_fragments'`).Scan(&nf)
	t.Logf("big store: %d fragments", nf)

	stages := []string{"assemble", "index", "cover", "event"}
	samples := map[*life]map[string][]time.Duration{s1: {}, s2: {}}
	// Neither life's loop runs the budget controller (newLife); each store's controller runs
	// here as the loop's does as an exchange opens, on the outcomes both stores share, so
	// any move of B is the same on both. It has read every outcome settled before the first
	// timed opening, as it would have at each opening before (the deep past's are settled
	// where it ends).
	ctl := map[*life]*budget.Controller{}
	for _, l := range []*life{s1, s2} {
		ctl[l] = &budget.Controller{S: l.k.S, P: core.Defaults}
		if err := ctl[l].Open(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, l := range []*life{s1, s2} {
		l := l
		k := l.k
		k.L.Index = func(ctx context.Context, n int64, sh core.Sheet, heard bool) error {
			t0 := time.Now()
			ix, err := k.G.Index(ctx, n, sh, heard, core.Defaults)
			l.add("index", time.Since(t0))
			if err != nil {
				return err
			}
			t1 := time.Now()
			err = k.R.Cover(ctx, ix.Fragments, n)
			l.add("cover", time.Since(t1))
			return err
		}
	}
	tasks := 0
	for i := r; tasks < core.Defaults.ColdStart && i < len(events); i++ {
		e := events[i]
		if e.Kind != year.Task {
			continue
		}
		tasks++
		for _, l := range []*life{s1, s2} {
			runtime.GC()
			l.cur = map[string]time.Duration{}
			a, err := assembleOpening(l.k, ctl[l], e.Text)
			if err != nil {
				t.Fatal(err)
			}
			t0 := time.Now()
			l.live(e)
			l.cur["event"] = time.Since(t0)
			l.cur["assemble"] = a
			for _, s := range stages {
				samples[l][s] = append(samples[l][s], l.cur[s])
			}
			l.sleep(t)
		}
	}
	var fails []string
	for _, s := range stages {
		a, b := samples[s1][s], samples[s2][s]
		mb, xa := median(b), maxOf(a)
		t.Logf("%-8s per task over %d tasks: 1K median %v max %v · 1M median %v max %v", s, len(a), median(a), xa, mb, maxOf(b))
		t.Logf("%-8s 1K sorted %v", s, sorted(a))
		t.Logf("%-8s 1M sorted %v", s, sorted(b))
		if mb > xa {
			fails = append(fails, fmt.Sprintf("%s: median %v on the million-turn store past the thousand-turn store's largest %v", s, mb, xa))
		}
	}
	if len(fails) > 0 {
		t.Fatal(strings.Join(fails, "; "))
	}
}

func (l *life) add(stage string, d time.Duration) {
	if l.cur != nil {
		l.cur[stage] += d
	}
}

func median(d []time.Duration) time.Duration {
	s := append([]time.Duration(nil), d...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	if len(s) == 0 {
		return 0
	}
	return (s[(len(s)-1)/2] + s[len(s)/2]) / 2
}

// sorted is a sample in order, each to the tenth of a millisecond (the log keeps the
// whole spread, not only its median and largest).
func sorted(d []time.Duration) []time.Duration {
	s := make([]time.Duration, len(d))
	for i, x := range d {
		s[i] = x.Round(100 * time.Microsecond)
	}
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s
}

func maxOf(d []time.Duration) time.Duration {
	var m time.Duration
	for _, x := range d {
		m = max(m, x)
	}
	return m
}

// assembleOpening times what the loop does to assemble the request that opens an
// exchange for an owner message (TP-02 step 7): the budget controller's read of the
// outcomes settled since the last opening and the B it leaves (TP-06), the spotlight
// beside the inbound with the ids in view, the frozen bands, the request in cache order,
// and its count. The loop holds its tail in memory, so the tail is read before the clock
// starts.
func assembleOpening(k *kit.Kit, c *budget.Controller, text string) (time.Duration, error) {
	ctx := context.Background()
	var from, last int64
	fmt.Sscan(k.S.Setting(ctx, "tail_from"), &from)
	k.S.DB.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM turns`).Scan(&last)
	if from == 0 {
		from = 1
	}
	var tail []core.Sheet
	var words []byte
	for n := from; n <= last; n++ {
		sh, err := k.S.Turn(ctx, n)
		if err != nil {
			return 0, err
		}
		tail = append(tail, sh)
		for _, p := range sh.Parts {
			if p.Kind == core.PartAgent {
				words = p.Text
			}
		}
	}
	rt := k.Route
	inbound := []core.Part{{Kind: core.PartOwner, Writer: core.Owner, At: k.Clock.Now().UTC().Format(time.RFC3339Nano), Meta: "x", Text: []byte(text)}}
	t0 := time.Now()
	if err := c.Open(ctx, func(string) int { return k.L.Counter.ContextLimit(rt.Model) }); err != nil {
		return 0, err
	}
	var B int
	k.S.DB.QueryRow(`SELECT b FROM budget WHERE model=?`, rt.Model.ID).Scan(&B)
	inView := map[int64]bool{}
	rows, err := k.S.DB.QueryContext(ctx, `SELECT id FROM fragments WHERE turn >= ?`, from)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		inView[id] = true
	}
	rows.Close()
	cue := assemble.Cue{Inbound: []byte(text + " "), LastWords: words, Owner: []byte(text + " "), From: from + int64(len(tail)), At: k.Clock.Now()}
	spot, _ := k.L.A.Spotlight(ctx, rt.Model.ID, B, cue, inView, nil, float64(from+int64(len(tail))))
	deep, rec := k.L.A.Bands(ctx)
	req := assemble.Build(assemble.Input{Model: rt.Model.ID, Tools: k.L.Tools.Band(), Deep: deep, Recent: rec, Tail: tail, Exchange: len(tail), Spots: [][]byte{spot}, Inbound: inbound}, core.Defaults)
	if _, err := k.L.Counter.Count(ctx, &rt.Provider, req); err != nil {
		return 0, err
	}
	return time.Since(t0), nil
}

// deepPast writes turns 1..n of the store in dir at the grammar and use-table level
// (G036), from the synthetic year lived again and again with the scripted stand-in: each
// sheet is spelled by the grammar itself, so labels form as they would; its fragments,
// the labels and words each holds, every use with d fixed at its moment, each label's
// folded ink, each call's outcome charged to its wording and each failure's redline are
// written as Index, Charge and the outcome ledger write them, in bulk. Covers are not
// written (every deep line keeps full light): no per-turn read depends on their values.
func deepPast(t *testing.T, dir string, n int) {
	ctx := context.Background()
	s, err := store.Open(filepath.Join(dir, "store.db"), store.DirBlobs{Dir: filepath.Join(dir, "blobs")})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	g, err := grammar.Open(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	s.SetSpeller(g)
	must := func(_ any, err error) {
		if err != nil {
			t.Helper()
			t.Fatal(err)
		}
	}
	// One connection serves the store; a bare BEGIN on it holds every statement, the
	// grammar's included, in one transaction until COMMIT.
	must(s.DB.Exec(`PRAGMA synchronous=OFF`))
	must(s.DB.Exec(`PRAGMA cache_size=-1048576`)) // a GiB of pages while writing in bulk
	// The (symbol, fragment) index takes its rows in random order; it is built once at the
	// end from its own definition instead.
	var fsIndex string
	s.DB.QueryRow(`SELECT sql FROM sqlite_master WHERE name='fragment_symbols_symbol_fragment'`).Scan(&fsIndex)
	must(s.DB.Exec(`DROP INDEX fragment_symbols_symbol_fragment`))
	must(s.DB.Exec(`BEGIN`))
	prep := func(q string) *sql.Stmt {
		st, err := s.DB.Prepare(q)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	insTurn := prep(`INSERT INTO turns(id, opener, spelling, sha, at) VALUES(?,?,?,?,?)`)
	insFrag := prep(`INSERT INTO fragments(id, turn, part, start, stop, tokens, writer, kind) VALUES(?,?,?,?,?,?,?,?)`)
	insFS := prep(`INSERT OR IGNORE INTO fragment_symbols(fragment, symbol) VALUES(?,?)`)
	insUse := prep(`INSERT INTO uses(symbol, turn, body, d) VALUES(?,?,'thread',?)`)
	insCall := prep(`INSERT INTO calls(turn, call_id, tool, class, state, exit_code) VALUES(?,?,?,?,?,?)`)
	insOut := prep(`INSERT INTO outcomes(turn, call_turn, call_id, kind, success) VALUES(?,?,?,'exit',?)`)
	insLoop := prep(`INSERT INTO loops(kind, step, text, opened_turn, call_turn, call_id) VALUES('redline',?,?,?,?,?)`)
	closeLoop := prep(`UPDATE loops SET closed_turn=? WHERE kind='redline' AND step=? AND closed_turn IS NULL`)

	// Each label's uses in the order Index writes them; d and the folded ink are worked
	// out per label afterwards (no label's d depends on another's), on every core.
	uses := map[int64][]int32{}
	rec := map[int64]*[2]float64{}
	turnOf := map[[32]byte]int64{}
	readings := map[[2]int]bool{}
	var fid int64
	use := func(sym int64, at int64) { uses[sym] = append(uses[sym], int32(at)) }
	// paths are a wording's words with every label around each, as recall charges them.
	charge := func(wording []byte, ok bool) {
		ids, _ := g.Segment(ctx, wording)
		seen := map[int64]bool{}
		var walk func(id int64, up []int64)
		walk = func(id int64, up []int64) {
			l, r, word := g.Node(id)
			if word {
				for _, x := range append([]int64{id}, up...) {
					if !seen[x] {
						seen[x] = true
						c := rec[x]
						if c == nil {
							c = &[2]float64{}
							rec[x] = c
						}
						if ok {
							c[0]++
						} else {
							c[1]++
						}
					}
				}
				return
			}
			if l == 0 {
				return
			}
			next := append([]int64{id}, up...)
			walk(l, next)
			walk(r, next)
		}
		for _, id := range ids {
			walk(id, nil)
		}
	}
	base := time.Date(1976, 11, 27, 7, 0, 0, 0, time.UTC)
	turn := int64(0)
	seal := func(sh core.Sheet, day int) {
		turn++
		for i := range sh.Parts {
			sh.Parts[i].At = base.Add(time.Duration(day)*24*time.Hour + time.Duration(turn%600)*time.Minute).Format(time.RFC3339Nano)
		}
		b := sh.Bytes()
		h := core.Hash(b)
		sp, err := g.Spell(grammar.Thread, b)
		if err != nil {
			t.Fatal(err)
		}
		must(insTurn.Exec(turn, string(sh.Opener), sp, h[:], sh.Parts[0].At))
		turnOf[h] = turn
		for _, f := range g.Formations(b) {
			if f.FirstRow != nil {
				var k [32]byte
				copy(k[:], f.FirstRow)
				if first, ok := turnOf[k]; ok && first < turn {
					use(f.Label, first)
				}
			}
		}
		offs := sh.TextOffsets()
		for pi, p := range sh.Parts {
			ids, err := g.Segment(ctx, p.Text)
			if err != nil {
				t.Fatal(err)
			}
			fid++
			must(insFrag.Exec(fid, turn, pi, offs[pi], offs[pi]+len(p.Text), len(ids), string(p.Writer), p.Kind))
			set := map[int64]bool{}
			var syms []int64
			for _, id := range ids {
				g.Tree(id, func(x int64, _ bool) {
					if !set[x] {
						set[x] = true
						syms = append(syms, x)
					}
				})
			}
			writes := p.Writer == core.Owner || p.Writer == core.Agent || p.Kind == core.PartCall
			if p.Kind == core.PartReading {
				k := [2]int{len(ids), len(p.Text)}
				writes = !readings[k]
				readings[k] = true
			}
			for _, x := range syms {
				must(insFS.Exec(fid, x))
				if writes {
					use(x, turn)
				}
			}
		}
	}
	call, committed := 0, int64(0)
	commit := func() { // a year of turns per transaction
		must(s.DB.Exec(`COMMIT`))
		must(s.DB.Exec(`BEGIN`))
	}
	for y := int64(2); turn < int64(n); y++ {
		for _, e := range year.Year(y) {
			if turn >= int64(n) {
				break
			}
			owner := core.Part{Kind: core.PartOwner, Writer: core.Owner, Meta: fmt.Sprint(turn + 1), Text: []byte(e.Text)}
			agent := func(s string) core.Part {
				return core.Part{Kind: core.PartAgent, Writer: core.Agent, Text: []byte(s)}
			}
			switch e.Kind {
			case year.Chat, year.Tell:
				seal(core.Sheet{Opener: core.ByOwner, Parts: []core.Part{owner, agent(e.Reply)}}, e.Day)
			case year.Probe:
				seal(core.Sheet{Opener: core.ByOwner, Parts: []core.Part{owner, agent(e.Fact.Tellings[0])}}, e.Day)
			case year.Task:
				first := core.ByOwner
				lead := []core.Part{owner}
				tries := []string{e.Step.Bare + " " + e.Step.Lesson}
				if e.First {
					tries = []string{e.Step.Bare, e.Step.Bare + " " + e.Step.Lesson}
				}
				for _, cmd := range tries {
					call++
					id := fmt.Sprintf("toolu_deep_%d", call)
					in, _ := json.Marshal(map[string]string{"command": cmd})
					seal(core.Sheet{Opener: first, Parts: append(lead, core.Part{Kind: core.PartCall, Writer: core.Agent, Meta: id + " run", Text: in})}, e.Day)
					reading, ok := year.Run(cmd)
					exit, state := 0, "done"
					if !ok {
						exit, state = 1, "failed"
					}
					must(insCall.Exec(turn, id, "run", "local change", state, exit))
					first = core.ByTool
					lead = []core.Part{{Kind: core.PartReading, Writer: core.Tool, Meta: fmt.Sprintf("%s %d local_change 0 -", id, exit), Text: []byte(reading)}}
					// The outcome ledger settles the call first thing in the next turn.
					charge(in, ok)
					must(insOut.Exec(turn, turn, id, map[bool]int{true: 1}[ok]))
					step := e.Step.Name()
					must(closeLoop.Exec(turn, step))
					if !ok {
						must(insLoop.Exec(step, "run "+string(in)+" → "+reading, turn, turn, id))
					}
				}
				seal(core.Sheet{Opener: core.ByTool, Parts: append(lead, agent("done"))}, e.Day)
			}
			if turn-committed >= year.Turns {
				committed = turn
				commit()
			}
		}
	}
	type folded struct {
		sym int64
		ds  []float64
		st  ink.State
	}
	todo, done := make(chan int64), make(chan folded)
	for w := 0; w < runtime.NumCPU(); w++ {
		go func() {
			for x := range todo {
				f := folded{sym: x}
				for _, at := range uses[x] {
					f.ds = append(f.ds, f.st.Use(float64(at), core.Defaults.DecayK, core.Defaults.DecayAlpha))
				}
				done <- f
			}
		}()
	}
	go func() {
		for x := range uses {
			todo <- x
		}
		close(todo)
	}()
	for range len(uses) {
		f := <-done
		for i, at := range uses[f.sym] {
			must(insUse.Exec(f.sym, at, f.ds[i]))
		}
		b, _ := json.Marshal(f.st)
		must(s.DB.Exec(`INSERT INTO inks(symbol, body, state) VALUES(?, 'thread', ?)`, f.sym, string(b)))
	}
	must(s.DB.Exec(fsIndex))
	for x, c := range rec {
		must(s.DB.Exec(`UPDATE symbols SET rec_a=rec_a+?, rec_b=rec_b+? WHERE id=?`, c[0], c[1], x))
	}
	// The deep past is folded: the loop's tail starts after it. Its outcomes are settled:
	// the budget controller read them as each exchange opened.
	must(s.DB.Exec(`INSERT INTO settings(key, value) VALUES('tail_from', ?)`, fmt.Sprint(turn+1)))
	must(s.DB.Exec(`INSERT INTO settings(key, value) SELECT 'budget_outcomes', COALESCE(MAX(id), 0) FROM outcomes`))
	must(s.DB.Exec(`COMMIT`))
	must(s.DB.Exec(`PRAGMA synchronous=NORMAL`))
	if turn != int64(n) {
		t.Fatalf("deep past wrote %d turns, want %d", turn, n)
	}
}
