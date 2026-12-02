// Package recall is n.recall: visibility v = S × L × τ, ranked by v × λ (TP-01). S is ink
// on the wording, L the light later sheets leave, τ the record outcomes write, λ the lamp
// a cue lights. Nothing here reads the wall clock: the clock is turns (TP-T15).
package recall

import (
	"context"
	"errors"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"

	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/store"
)

type R struct {
	S *store.Store
	G *grammar.G
	P core.Params
}

// Info is a word's information in a body: −log2 of its frequency there, from the body's
// own uses once it has ColdStart of them, else from ordinary English (TP schedule).
func (r *R) Info(ctx context.Context, sym int64, body string) float64 {
	total, vocab := r.G.Totals(body)
	if total < r.P.ColdStart {
		return r.G.EnglishBits(string(r.G.Expansion(sym)))
	}
	n := r.G.Uses(ctx, sym, body)
	return -math.Log2(float64(n+1) / float64(total+vocab+1))
}

// word is one word of a fragment with the smallest label around it.
type word struct {
	sym, around int64
	info        float64
}

// words segments a fragment and pairs each word with the smallest label around it.
func (r *R) words(ctx context.Context, text []byte, body string) []word {
	ids, err := r.G.Segment(ctx, text)
	if err != nil {
		return nil
	}
	var out []word
	var walk func(id, around int64)
	walk = func(id, around int64) {
		l, rr, isWord := r.G.Node(id)
		if isWord {
			a := around
			if a == 0 {
				a = id
			}
			out = append(out, word{sym: id, around: a, info: r.Info(ctx, id, body)})
			return
		}
		if l == 0 {
			return // white space or punctuation carries no information
		}
		walk(l, id)
		walk(rr, id)
	}
	for _, id := range ids {
		walk(id, 0)
	}
	return out
}

// Ink is S for a fragment's text: the information-weighted average over its words of
// the ink of the smallest label around each. Reading it adds no ink (TP-T5).
func (r *R) Ink(ctx context.Context, text []byte, body string, now float64) float64 {
	return r.inkOf(ctx, r.words(ctx, text, body), body, now, nil)
}

// inkOf is S over segmented words. Within one lookup the clock stands still and nothing
// writes a use, so each label's ink is computed once and shared by every fragment that
// holds it (memo, when given): the reach costs its distinct labels, not their repeats.
func (r *R) inkOf(ctx context.Context, ws []word, body string, now float64, memo map[int64]float64) float64 {
	var num, den float64
	for _, w := range ws {
		s, ok := memo[w.around]
		if !ok {
			s = r.G.Ink(ctx, w.around, body, now)
			if memo != nil {
				memo[w.around] = s
			}
		}
		num += w.info * s
		den += w.info
	}
	if den == 0 {
		return 0
	}
	return num / den
}

// Trust is τ for a call's wording: each word's Beta record (1+a)/(2+a+b), read from the
// innermost symbol around it that has a record (labels formed later carry none), and
// weighted by the word's ordinary-English information. The store's own frequencies move
// with every repeat, so weighting by them would let repetition move trust; these don't
// (TP-T6). Untested wording sits at ½. Only outcomes write records.
func (r *R) Trust(ctx context.Context, wording []byte) float64 {
	var num, den float64
	for _, path := range r.paths(ctx, wording) {
		a, b := 0.0, 0.0
		for _, id := range path.syms { // innermost first
			var x, y float64
			r.S.DB.QueryRowContext(ctx, `SELECT rec_a, rec_b FROM symbols WHERE id=?`, id).Scan(&x, &y)
			if x+y > 0 {
				a, b = x, y
				break
			}
		}
		w := r.G.EnglishBits(string(r.G.Expansion(path.syms[0])))
		num += w * (1 + a) / (2 + a + b)
		den += w
	}
	if den == 0 {
		return 0.5
	}
	return num / den
}

// path is a word with every symbol around it, innermost first.
type path struct {
	syms []int64
	info float64
}

func (r *R) paths(ctx context.Context, text []byte) []path {
	ids, err := r.G.Segment(ctx, text)
	if err != nil {
		return nil
	}
	var out []path
	var walk func(id int64, up []int64)
	walk = func(id int64, up []int64) {
		l, rr, isWord := r.G.Node(id)
		if isWord {
			syms := append([]int64{id}, up...)
			out = append(out, path{syms: syms, info: r.Info(ctx, id, grammar.Thread)})
			return
		}
		if l == 0 {
			return
		}
		next := append([]int64{id}, up...)
		walk(l, next)
		walk(rr, next)
	}
	for _, id := range ids {
		walk(id, nil)
	}
	return out
}

// Struck reports wording under the strike line.
func (r *R) Struck(ctx context.Context, wording []byte) bool {
	return r.Trust(ctx, wording) < r.P.StrikeLine
}

// Charge settles a call: its outcome is charged to every label and word of its wording.
func (r *R) Charge(ctx context.Context, turn int64, callID string, wording []byte, success bool, kind string) error {
	col := "rec_b"
	if success {
		col = "rec_a"
	}
	seen := map[int64]bool{}
	for _, p := range r.paths(ctx, wording) {
		for _, id := range p.syms {
			if seen[id] {
				continue
			}
			seen[id] = true
			if _, err := r.S.DB.ExecContext(ctx, `UPDATE symbols SET `+col+`=`+col+`+1 WHERE id=?`, id); err != nil {
				return err
			}
		}
	}
	s := 0
	if success {
		s = 1
	}
	_, err := r.S.DB.ExecContext(ctx, `INSERT INTO outcomes(turn, call_turn, call_id, kind, success) VALUES(?,?,?,?,?)`, turn, turn, callID, kind, s)
	return err
}

// Lay indexes sealed turn n (n.grammar) and lays its fragments over earlier ones. An
// earlier turn that fails to rebuild for its first sightings still leaves this turn
// indexed and covered, with its parent; the error comes back for the log.
func (r *R) Lay(ctx context.Context, n int64, sh core.Sheet, heard bool) error {
	ix, err := r.G.Index(ctx, n, sh, heard, r.P)
	return errors.Join(err, r.Cover(ctx, ix.Fragments, n))
}

// Cover lays a new sheet's fragments over earlier ones: each earlier fragment sharing
// labels loses light by the share of its information retraced while the rest changed,
// zeroed at the store's median share. A whole repeat is a use, not a cover; a tool
// repeating a reading covers it. Nothing heard covers a line of the thread.
//
// A line takes covers from every later sheet within a sleep pass's span of turns, and
// after it only from a sheet lying directly over it (TP-01): each label a new fragment
// holds reaches the earlier thread fragments holding it laid fewer than SleepTurns turns
// before, the longest a line waits for a sleep pass when the agent never idles (counted
// in turns, never in passes run, so idle time decides nothing), and the newest one
// however old, the line a restatement lies directly over. A word or mark reaches only its
// newest earlier holder: a lone shared word is not a retrace, so beyond a whole repeat it
// covers nothing. A label exists only once seen twice and its first sighting holds it
// (n.grammar), so every label has an earlier holder: a fragment's reach is what its
// labels hold in the last SleepTurns turns plus one per symbol, which any store that old
// already fills, a thousand turns old or a million (L0162, TP-T16).
func (r *R) Cover(ctx context.Context, frs []grammar.Fragment, turn int64) error {
	median := r.medianShare(ctx)
	since := turn - int64(r.P.SleepTurns) // a holder laid at or before it is consolidated
	// A reached fragment's text and words, read once for the sheet: its fragments reach
	// many of the same lines, and nothing in a cover changes a line's words.
	read := map[int64]struct {
		text  []byte
		words []word
	}{}
	for _, f := range frs {
		if f.Writer.Heard() {
			continue
		}
		info := map[int64]float64{}
		for _, s := range f.Symbols {
			info[s] = 1
		}
		// The earlier fragments each symbol reaches, newest first off the (symbol, fragment)
		// index, with the columns the cover reads: a reached fragment costs no statement of
		// its own.
		cands := map[int64]reached{}
		for _, s := range f.Symbols {
			l, _, word := r.G.Node(s)
			label := l != 0 && !word
			rows, err := r.S.DB.QueryContext(ctx, `SELECT fs.fragment, fr.turn, fr.start, fr.stop, fr.kind FROM fragment_symbols fs JOIN fragments fr ON fr.id=fs.fragment
				WHERE fs.symbol=? AND fr.turn IS NOT NULL AND fr.turn < ? AND fr.open=0 ORDER BY fs.fragment DESC`, s, turn)
			if err != nil {
				return err
			}
			for n := 0; rows.Next(); n++ {
				var c reached
				if err := rows.Scan(&c.id, &c.turn, &c.start, &c.stop, &c.kind); err != nil {
					rows.Close()
					return err
				}
				if n > 0 && (!label || c.turn <= since) {
					break
				}
				cands[c.id] = c
			}
			rows.Close()
		}
		// The earlier fragment it retraces most (a whole repeat retraces all of it) becomes
		// its parent (TP-02 step 5); ties go to the newest.
		var parent int64
		best := 0.0
		for id, c := range cands {
			o, ok := read[id]
			if !ok {
				b, err := r.S.TurnBytes(ctx, c.turn)
				if err != nil || c.stop > len(b) {
					continue
				}
				o.text = b[c.start:c.stop]
				o.words = r.words(ctx, o.text, grammar.Thread)
				read[id] = o
			}
			old := o.text
			share := 1.0
			if string(old) == string(f.Text) {
				if f.Writer == core.Tool && c.kind == core.PartReading {
					r.S.DB.ExecContext(ctx, `UPDATE fragments SET light=0 WHERE id=?`, id) // the newer reading covers the older
				} else {
					// A whole repeat: only later sheets count. shortcut: a copy laid before the
					// span takes no later covers once repeated (they reach the newer copy), so it
					// stays at full light beside it; count the span from the latest whole repeat
					// when such copies crowd the strata.
					r.S.DB.ExecContext(ctx, `UPDATE fragments SET light=1 WHERE id=?`, id)
				}
			} else {
				share = retracedWords(o.words, info)
				if share <= median {
					continue
				}
				c := (share - median) / (1 - median)
				r.S.DB.ExecContext(ctx, `UPDATE fragments SET light=light*? WHERE id=?`, 1-c, id)
			}
			if share > best || (share == best && id > parent) {
				parent, best = id, share
			}
		}
		if parent != 0 {
			r.S.DB.ExecContext(ctx, `UPDATE fragments SET parent=? WHERE id=?`, parent, f.ID)
		}
	}
	return nil
}

// retraced is the share of a fragment's information whose words sit in labels the new
// fragment also holds. A lone shared word is not a retrace (its label is itself).
func (r *R) retraced(ctx context.Context, text []byte, labels map[int64]float64) float64 {
	return retracedWords(r.words(ctx, text, grammar.Thread), labels)
}

func retracedWords(ws []word, labels map[int64]float64) float64 {
	var hit, all float64
	for _, w := range ws {
		all += w.info
		if w.around != w.sym && labels[w.around] > 0 {
			hit += w.info
		}
	}
	if all == 0 {
		return 0
	}
	return hit / all
}

// medianShare is the covering zero point: the median retraced share between random pairs
// of fragments, resampled in the sleep pass (kept in settings); 0 until the first pass.
func (r *R) medianShare(ctx context.Context) float64 {
	var v float64
	r.S.DB.QueryRowContext(ctx, `SELECT CAST(value AS REAL) FROM settings WHERE key='cover_zero'`).Scan(&v)
	if v < 0 || v >= 1 {
		return 0
	}
	return v
}

// ResampleCover is the recall part of the sleep pass (TP-08): the covering zero point is
// set to the median share a later thread fragment retraces of an earlier one, over random
// pairs of fragments from different turns, as many as the cold start's count of samples a
// fit needs. The draw is seeded by the store's own fragment count, so the same store
// resamples the same in any process (MR-4). It reads and writes no use, cover or outcome.
func (r *R) ResampleCover(ctx context.Context) error {
	var n, lo, hi int64
	r.S.DB.QueryRowContext(ctx, `SELECT n FROM counts WHERE key='thread_fragments'`).Scan(&n)
	r.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MIN(id), 0), COALESCE(MAX(id), 0) FROM fragments WHERE turn IS NOT NULL`).Scan(&lo, &hi)
	if n < 2 || hi <= lo {
		return nil
	}
	rng := rand.New(rand.NewSource(n))
	// shortcut: a draw takes the first thread fragment at or after a random id, so one
	// that follows a run of heard rows is drawn more often; draw by rank when heard rows
	// come to outnumber the thread's.
	draw := func() (reached, error) {
		var c reached
		err := r.S.DB.QueryRowContext(ctx, `SELECT id, turn, start, stop FROM fragments WHERE id >= ? AND turn IS NOT NULL ORDER BY id LIMIT 1`, lo+rng.Int63n(hi-lo+1)).Scan(&c.id, &c.turn, &c.start, &c.stop)
		return c, err
	}
	var shares []float64
	// Every draw yields a pair unless both land in one turn; a store whose fragments all
	// share one turn has no pair to give, so the draws stop after the cold start's count
	// for each fragment.
	for tries := int64(0); len(shares) < r.P.ColdStart && tries < n*int64(r.P.ColdStart); tries++ {
		a, err := draw()
		if err != nil {
			return err
		}
		b, err := draw()
		if err != nil {
			return err
		}
		if a.turn == b.turn {
			continue
		}
		if b.turn < a.turn {
			a, b = b, a
		}
		text, err := r.S.TurnBytes(ctx, a.turn)
		if err != nil || a.stop > len(text) {
			continue
		}
		labels := map[int64]float64{}
		rows, err := r.S.DB.QueryContext(ctx, `SELECT symbol FROM fragment_symbols WHERE fragment=?`, b.id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var s int64
			if rows.Scan(&s) == nil {
				labels[s] = 1
			}
		}
		rows.Close()
		shares = append(shares, r.retraced(ctx, text[a.start:a.stop], labels))
	}
	if len(shares) == 0 {
		return nil
	}
	sort.Float64s(shares)
	m := (shares[(len(shares)-1)/2] + shares[len(shares)/2]) / 2
	return r.S.SetSetting(ctx, "cover_zero", strconv.FormatFloat(m, 'g', -1, 64))
}

// reached is a fragment a symbol reaches, with the columns the lamp, the cover, what
// followed and the signature check read.
type reached struct {
	id, turn    int64
	start, stop int
	part        int
	kind        string
	light       float64
}

// takes is the earlier fragments a stage reads through reach: every line (the lamp), the
// owner's or the agent's own lines (what followed matches a writer's words against that
// writer's past words), or a call in a turn that holds a redline (the signature check
// brings back a call that failed).
type takes struct {
	kind   string // a part kind; empty for every line
	failed bool   // only a call whose turn holds a redline
	// shielded: also the holder consolidated when the newest consolidated one was laid,
	// for a stage that ranks by light (the lamp)
	shielded bool
}

var (
	anyLine    = takes{shielded: true}
	failedCall = takes{kind: core.PartCall, failed: true}
)

// linesOf is what followed's take of a writer's past words: the parts it reads them from.
func linesOf(w core.Writer) takes {
	if w == core.Agent {
		return takes{kind: core.PartAgent}
	}
	return takes{kind: core.PartOwner}
}

// reach is the earlier thread fragments a cue word reaches for the lamp, what followed
// and the signature check (TP-01 λ, TP-04, TP-02 step 9), newest first off the (symbol,
// fragment) index, among those laid before turn n, of the kind the stage takes, and out
// of view. A word that holds more information than the store's median word (as the sleep
// pass keeps it; 0 until the first pass) reaches every one laid fewer than SleepTurns
// turns before n, a sleep pass's span, the most a line waits for one when the agent never
// idles, and the newest one laid before it however old: the newest the sleep pass has
// consolidated, which later lines no longer cover, so a fact small talk has darkened since
// its latest telling still reads through its consolidated copy (a cue that pins a line
// outweighs any age gap). A word as common as the median word or more pins nothing and
// reaches only its newest. The span is counted in turns, never in passes run (TP-T15),
// and any store older than it already fills the reach, a thousand turns old or a
// million, so the reach does not grow with history (L0162, TP-T16). The lamp, which ranks
// by light, also reaches every one in the turn of the newest laid a span before that one:
// the newest turn the sleep pass had consolidated when the newest consolidated one was
// laid, which lies over it, so no line laid since has darkened it, while the newest
// consolidated one took its own span's covers first (a fact told again and talked over
// before sleep reads through the telling before it, and a telling through its turn,
// whose agent's echo is the word's newest holder). The walk between them passes at most a
// span's holders. Only fragments the
// stage takes are counted, so a line laid since that it does not read (the agent
// restating the owner's words, a call or a reading holding them) never stands in for the
// owner's line or the failed call behind it; holders in view (exclude) are stepped past,
// at most what the request already shows. The median word is read here, so no stage can
// bound the reach by another.
// shortcut: past the span the walk passes every holder of another kind laid since the
// newest one taken (a word the owner never wrote but readings hold walks all its
// holders); index holders by (symbol, kind, fragment) once a store's walk shows in TP-T16.
func (r *R) reach(ctx context.Context, sym, n int64, take takes, exclude map[int64]bool) []reached {
	distinctive := r.Info(ctx, sym, grammar.Thread) > r.medianWord(ctx)
	since := n - int64(r.P.SleepTurns) // a holder laid at or before it is consolidated
	rows, err := r.S.DB.QueryContext(ctx, `SELECT fs.fragment, fr.turn, fr.start, fr.stop, fr.part, fr.light FROM fragment_symbols fs JOIN fragments fr ON fr.id=fs.fragment
		WHERE fs.symbol=?1 AND fr.turn IS NOT NULL AND fr.turn < ?2 AND (?3 = '' OR fr.kind = ?3)
		AND (NOT ?4 OR EXISTS (SELECT 1 FROM loops l WHERE l.call_turn=fr.turn AND l.kind='redline'))
		ORDER BY fs.fragment DESC`, sym, n, take.kind, take.failed)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []reached
	// Once the newest consolidated one is taken: the turn the turn it shields lies at or
	// before, then that turn.
	shielded, shield := false, int64(0)
	for rows.Next() {
		var c reached
		if rows.Scan(&c.id, &c.turn, &c.start, &c.stop, &c.part, &c.light) != nil || exclude[c.id] || (shielded && c.turn > shield) {
			continue
		}
		if shielded && len(out) > 0 && out[len(out)-1].turn <= shield && c.turn < out[len(out)-1].turn {
			break // past the shielded turn
		}
		out = append(out, c)
		if !distinctive || (c.turn <= since && !take.shielded) {
			break
		}
		if c.turn <= since && !shielded {
			shielded, shield = true, c.turn-int64(r.P.SleepTurns)
		}
	}
	return out
}

// Lit is a fragment the lamp lights: its turn and the part of the turn it lies in.
type Lit struct {
	Fragment int64
	Turn     int64
	Part     int
	Text     string
	Lambda   float64
	V        float64
}

// Lamp lights fragments by a cue: λ = N^r, r the share of the fragment's information
// found in the cue, counted against at least the store's median line, so two common
// words can't pin a two-word line. Reached only through the cue's own symbols.
func (r *R) Lamp(ctx context.Context, cue []byte, now float64, exclude map[int64]bool) []Lit {
	cueWords := r.words(ctx, cue, grammar.Thread)
	keys := map[int64]bool{}
	for _, w := range cueWords {
		keys[w.sym] = true
	}
	// A cue word the thread has never used reaches it through the words its stand-in row
	// proposed that the thread has used, at StandInWeight of a word's weight (TP-03A).
	half := map[int64]bool{}
	for _, w := range cueWords {
		if r.G.Uses(ctx, w.sym, grammar.Thread) > 0 {
			continue
		}
		for _, p := range r.G.StandInsOf(ctx, string(r.G.Expansion(w.sym))) {
			if id, ok := r.G.Terminal(p); ok && !keys[id] && r.G.Uses(ctx, id, grammar.Thread) > 0 {
				half[id] = true
			}
		}
	}
	var N int
	r.S.DB.QueryRowContext(ctx, `SELECT n FROM counts WHERE key='thread_fragments'`).Scan(&N) // kept by the store on every insert (TP-T16)
	if N < 2 || len(keys) == 0 {
		return nil
	}
	medLine := float64(r.P.MedianLineWords) * r.meanInfo(ctx, cueWords)
	memo := map[int64]float64{}
	reach := map[int64]bool{}
	for k := range keys {
		reach[k] = true
	}
	for k := range half {
		reach[k] = true
	}
	// Each reached fragment comes with the columns the lamp reads, in the query that finds it.
	cands := map[int64]reached{}
	for k := range reach {
		for _, c := range r.reach(ctx, k, int64(now), anyLine, exclude) {
			cands[c.id] = c
		}
	}
	var out []Lit
	for id, c := range cands {
		tn, light := c.turn, c.light
		b, err := r.S.TurnBytes(ctx, tn)
		if err != nil || c.stop > len(b) {
			continue
		}
		text := b[c.start:c.stop]
		ws := r.words(ctx, text, grammar.Thread)
		var found, all float64
		for _, w := range ws {
			all += w.info
			if keys[w.sym] {
				found += w.info
			} else if half[w.sym] {
				found += w.info * r.P.StandInWeight
			}
		}
		den := math.Max(all, medLine)
		if den == 0 || found == 0 {
			continue
		}
		lr := found / den
		lam := math.Pow(float64(N), lr)
		v := r.inkOf(ctx, ws, grammar.Thread, now, memo) * light
		out = append(out, Lit{Fragment: id, Turn: tn, Part: c.part, Text: string(text), Lambda: lam, V: v})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].V*out[i].Lambda, out[j].V*out[j].Lambda
		if a != b {
			return a > b
		}
		return out[i].Fragment < out[j].Fragment
	})
	return out
}

func (r *R) meanInfo(ctx context.Context, ws []word) float64 {
	if len(ws) == 0 {
		return 0
	}
	var s float64
	for _, w := range ws {
		s += w.info
	}
	return s / float64(len(ws))
}

// Counts is how often a word was ever used in each body, with first and last turns
// ("never said here, heard once").
type Counts struct {
	Word                string
	Thread, Heard       int
	FirstTurn, LastTurn int64
}

func (r *R) Counts(ctx context.Context, w string) Counts {
	c := Counts{Word: w}
	id, ok := r.G.Terminal(w)
	if !ok {
		id, ok = r.G.Terminal(strings.ToLower(w))
	}
	if !ok {
		return c
	}
	c.Thread = r.G.Uses(ctx, id, grammar.Thread)
	c.Heard = r.G.Uses(ctx, id, grammar.Heard)
	// Each end read off the (symbol, turn) index: a thread use always carries its turn, so
	// neither end walks the word's other uses (TP-T16).
	r.S.DB.QueryRowContext(ctx, `SELECT
		COALESCE((SELECT turn FROM uses WHERE symbol=?1 AND turn IS NOT NULL AND body='thread' ORDER BY turn LIMIT 1), 0),
		COALESCE((SELECT turn FROM uses WHERE symbol=?1 AND turn IS NOT NULL AND body='thread' ORDER BY turn DESC LIMIT 1), 0)`, id).Scan(&c.FirstTurn, &c.LastTurn)
	return c
}
