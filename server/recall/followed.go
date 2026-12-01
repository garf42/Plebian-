package recall

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"plebian/server/core"
	"plebian/server/grammar"
)

// Reach is how many of a word's newest holders the lamp and what followed take (G092).
const Reach = 64

// Retraces is the share of old's information that later retraces in labels it holds, as
// covering measures it (TP-01 L): a lone shared word is not a retrace.
func (r *R) Retraces(ctx context.Context, old, later []byte) float64 {
	ids, err := r.G.Segment(ctx, later)
	if err != nil {
		return 0
	}
	labels := map[int64]float64{}
	for _, id := range ids {
		r.G.Tree(id, func(s int64, _ bool) { labels[s] = 1 })
	}
	return r.retraced(ctx, old, labels)
}

// Follow is a step that came next in past exchanges where the owner said what the cue
// says (TP-04 what followed): in how many it followed and in how many it worked, out of
// the matched exchanges of the context it is counted in, with its newest wording.
type Follow struct {
	Tool, Step string
	Turn       int64  // the turn whose call Wording is, a byte-exact span of it
	Wording    []byte // the step's newest call among the matches
	N, Worked  int
	Of         int  // matched exchanges in its context
	Season     bool // counted in the same season (±Season of now's date, any year)
	P          float64
}

// Followed reads the outcome ledger forward (TP-04): past exchanges where the owner said
// what owner says, sharing at least FollowedShare of the information of both, bring back
// the steps that came next, tallied by how often each followed and how often it worked.
// The same season comes first and escapes to every match by its own novelty, as
// prediction by partial matching escapes to a shorter context: a step the season saw
// has c/(n+q) of the season's n tallies over q steps; any other has the escape q/(n+q)
// (1 when the season matched nothing) times its share of the tallies the season's steps
// leave (PPM method C with exclusion). An owner message shorter than the median line is
// read through the question it answers: the agent's last words match the agent's past
// words, and the steps are those of the exchange the owner's next message opened.
// Steps in done (already run in this exchange) are left out. Matches come from before
// turn from, reached through the cue's words, each word's newest Reach holders.
func (r *R) Followed(ctx context.Context, owner, lastWords []byte, from int64, at time.Time, done map[string]bool) []Follow {
	cue, writer, next := owner, core.Owner, false
	if n := len(strings.Fields(string(owner))); n == 0 {
		return nil
	} else if n < r.P.MedianLineWords {
		if len(strings.Fields(string(lastWords))) == 0 {
			return nil
		}
		cue, writer, next = lastWords, core.Agent, true
	}
	info := map[string]float64{}
	cueWords := r.wordSet(ctx, cue, info)
	if len(cueWords) == 0 {
		return nil
	}
	turns := map[int64]bool{}
	for w := range cueWords {
		id, ok := r.G.Terminal(w)
		if !ok {
			continue
		}
		rows, err := r.S.DB.QueryContext(ctx, `SELECT fr.turn, fr.writer FROM fragment_symbols fs JOIN fragments fr ON fr.id=fs.fragment
			WHERE fs.symbol=? AND fr.turn IS NOT NULL AND fr.turn < ? ORDER BY fs.fragment DESC LIMIT ?`, id, from, Reach)
		if err != nil {
			continue
		}
		for rows.Next() {
			var t int64
			var wr string
			if rows.Scan(&t, &wr) == nil && wr == string(writer) {
				turns[t] = true
			}
		}
		rows.Close()
	}
	type match struct {
		season bool
		steps  map[string]stepRun
	}
	var ms []match
	for t := range turns {
		sh, err := r.S.Turn(ctx, t)
		if err != nil {
			continue
		}
		var said []byte
		for _, p := range sh.Parts {
			if (writer == core.Owner && p.Kind == core.PartOwner) || (writer == core.Agent && p.Kind == core.PartAgent) {
				said = append(append(said, p.Text...), ' ')
			}
		}
		if share(cueWords, r.wordSet(ctx, said, info), info) < r.P.FollowedShare {
			continue
		}
		start := t
		if next {
			// The exchange the owner's next message opened answers the question.
			if r.S.DB.QueryRowContext(ctx, `SELECT id FROM turns WHERE id > ? AND id < ? AND opener='owner' ORDER BY id LIMIT 1`, t, from).Scan(&start) != nil {
				continue
			}
		}
		steps := r.exchangeSteps(ctx, start, from)
		if len(steps) == 0 {
			continue
		}
		var when string
		r.S.DB.QueryRowContext(ctx, `SELECT at FROM turns WHERE id=?`, t).Scan(&when)
		ms = append(ms, match{season: r.inSeason(when, at), steps: steps})
	}
	type tally struct {
		n, worked int
		turn      int64
		tool      string
		wording   []byte
	}
	count := func(season bool) (map[string]*tally, int) {
		ts := map[string]*tally{}
		of := 0
		for _, m := range ms {
			if season && !m.season {
				continue
			}
			of++
			for st, run := range m.steps {
				if done[st] {
					continue
				}
				t := ts[st]
				if t == nil {
					t = &tally{}
					ts[st] = t
				}
				t.n++
				if run.worked {
					t.worked++
				}
				if run.turn >= t.turn {
					t.turn, t.tool, t.wording = run.turn, run.tool, run.wording
				}
			}
		}
		return ts, of
	}
	inSeason, ofSeason := count(true)
	all, ofAll := count(false)
	var n, q float64
	for _, t := range inSeason {
		n += float64(t.n)
		q++
	}
	esc := 1.0
	if n > 0 {
		esc = q / (n + q)
	}
	var left float64
	for st, t := range all {
		if inSeason[st] == nil {
			left += float64(t.n)
		}
	}
	var out []Follow
	for st, t := range all {
		f := Follow{Tool: t.tool, Step: st}
		if s := inSeason[st]; s != nil {
			f.N, f.Worked, f.Of, f.Season, f.P = s.n, s.worked, ofSeason, true, float64(s.n)/(n+q)
			f.Turn, f.Wording = s.turn, s.wording
		} else {
			f.N, f.Worked, f.Of, f.P = t.n, t.worked, ofAll, esc*float64(t.n)/left
			f.Turn, f.Wording = t.turn, t.wording
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].P != out[j].P {
			return out[i].P > out[j].P
		}
		return out[i].Step < out[j].Step
	})
	return out
}

// stepRun is a step's newest call in one exchange and whether it worked.
type stepRun struct {
	turn    int64
	tool    string
	wording []byte
	worked  bool
}

// exchangeSteps are the steps called in the exchange opened at turn start: that turn and
// the tool-opened turns after it, before turn until. The calls table names the turns that
// hold calls, so only those are rebuilt.
func (r *R) exchangeSteps(ctx context.Context, start, until int64) map[string]stepRun {
	end := until
	var e int64
	if r.S.DB.QueryRowContext(ctx, `SELECT id FROM turns WHERE id > ? AND opener != 'tool' ORDER BY id LIMIT 1`, start).Scan(&e) == nil && e < end {
		end = e
	}
	type ran struct {
		turn   int64
		id     string
		worked bool
	}
	var rs []ran
	rows, err := r.S.DB.QueryContext(ctx, `SELECT c.turn, c.call_id, c.state, COALESCE(j.exit_code, -1) FROM calls c LEFT JOIN jobs j ON j.turn=c.turn AND j.call_id=c.call_id
		WHERE c.turn >= ? AND c.turn < ? ORDER BY c.turn`, start, end)
	if err != nil {
		return nil
	}
	for rows.Next() {
		var c ran
		var state string
		var jobExit int
		if rows.Scan(&c.turn, &c.id, &state, &jobExit) == nil {
			c.worked = state == "done" || jobExit == 0
			rs = append(rs, c)
		}
	}
	rows.Close()
	out := map[string]stepRun{}
	sheets := map[int64]core.Sheet{}
	for _, c := range rs {
		sh, ok := sheets[c.turn]
		if !ok {
			if sh, err = r.S.Turn(ctx, c.turn); err != nil {
				continue
			}
			sheets[c.turn] = sh
		}
		for _, p := range sh.Parts {
			if p.Kind == core.PartCall && strings.HasPrefix(p.Meta, c.id+" ") {
				_, name, _ := strings.Cut(p.Meta, " ")
				out[core.Step(name, p.Text)] = stepRun{turn: c.turn, tool: name, wording: p.Text, worked: c.worked}
			}
		}
	}
	return out
}

// wordSet is a text's distinct words, lowercased, each with its information in the
// thread (a word the thread never used, its ordinary-English information).
func (r *R) wordSet(ctx context.Context, text []byte, info map[string]float64) map[string]bool {
	out := map[string]bool{}
	for _, t := range grammar.Tokenize(text) {
		if !grammar.IsWord(t) {
			continue
		}
		w := strings.ToLower(string(t))
		out[w] = true
		if _, ok := info[w]; ok {
			continue
		}
		if id, ok := r.G.Terminal(w); ok {
			info[w] = r.Info(ctx, id, grammar.Thread)
		} else {
			info[w] = r.G.EnglishBits(w)
		}
	}
	return out
}

// share is the information two word sets hold in common over all the information either
// holds.
func share(a, b map[string]bool, info map[string]float64) float64 {
	var both, all float64
	for w := range a {
		all += info[w]
		if b[w] {
			both += info[w]
		}
	}
	for w := range b {
		if !a[w] {
			all += info[w]
		}
	}
	if all == 0 {
		return 0
	}
	return both / all
}

// inSeason reports a wall time within Season of now's date in any year.
func (r *R) inSeason(when string, now time.Time) bool {
	t, err := time.Parse(time.RFC3339Nano, when)
	if err != nil || now.IsZero() {
		return false
	}
	t = t.In(now.Location())
	for _, y := range []int{now.Year() - 1, now.Year(), now.Year() + 1} {
		same := time.Date(y, t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, now.Location())
		if math.Abs(float64(now.Sub(same))) <= float64(r.P.Season) {
			return true
		}
	}
	return false
}
