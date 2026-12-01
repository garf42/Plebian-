package recall

import (
	"bytes"
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/underlay"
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
// the matched exchanges of the context it is counted in, with its newest wording. A step
// whose newest call waited for the owner's reply (a question, a draft) carries the
// owner's last two replies to it; a drafted one its step's tally; a struck one what it
// was redone as.
type Follow struct {
	Tool, Step string
	Turn       int64  // the turn whose call Wording is, a byte-exact span of it
	Wording    []byte // the step's newest call among the matches
	N, Worked  int
	Of         int  // matched exchanges in its context
	Season     bool // counted in the same season (±Season of now's date, any year)
	P          float64
	Replies    []Said // the owner's last two replies to it, oldest first, when it waited
	Tally      *Tally // its step's drafts, when its newest call was drafted
	Redone     *Said  // what it was redone as, when its wording is struck
}

// Said is a byte-exact span of a sealed turn: an owner's reply or a call.
type Said struct {
	Turn int64
	Text []byte
}

// Tally is a step's tally of drafts the owner ran as written, changed or turned down
// (TP-07), as the standing table keeps it.
type Tally struct{ AsDrafted, Changed, TurnedDown int }

// Followed reads the outcome ledger forward (TP-04): past exchanges where the owner said
// what owner says, sharing at least FollowedShare of the information of both, bring back
// the steps that came next, tallied by how often each followed and how often it worked.
// The same season comes first and escapes to every match by its own novelty, as
// prediction by partial matching escapes to a shorter context: a step the season saw
// has c/(n+q) of the season's n tallies over q steps; any other has the escape q/(n+q)
// (1 when the season matched nothing) times its share of the tallies the season's steps
// leave (PPM method C with exclusion). An owner message shorter than the median line is
// read through the question it answers: the agent's last words match the agent's past
// words, and the steps are those of the exchange the owner's next message opened; one
// that matches nothing that way is read through what was last heard, matched as the
// owner's words are. A clock turn (runs: the turns of its window's past runs) is read
// through those runs: the exchanges that held them. Steps in done (already run in this
// exchange) are left out. Matches come from before turn from, reached through the cue's
// words, each word's newest Reach holders.
func (r *R) Followed(ctx context.Context, owner, lastWords []byte, runs []int64, from int64, at time.Time, done map[string]bool) []Follow {
	var ms []match
	if len(runs) > 0 {
		ms = r.runMatches(ctx, runs, from, at)
	} else if n := len(strings.Fields(string(owner))); n == 0 {
		return nil
	} else if n >= r.P.MedianLineWords {
		ms = r.matches(ctx, owner, core.Owner, false, from, at)
	} else {
		if len(strings.Fields(string(lastWords))) > 0 {
			ms = r.matches(ctx, lastWords, core.Agent, true, from, at)
		}
		if len(ms) == 0 {
			if heard := r.lastHeard(ctx, at); len(heard) > 0 {
				ms = r.matches(ctx, heard, core.Owner, false, from, at)
			}
		}
	}
	type tally struct {
		n, worked int
		run       stepRun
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
				if run.turn >= t.run.turn {
					t.run = run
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
		f := Follow{Tool: t.run.tool, Step: st}
		run := t.run
		if s := inSeason[st]; s != nil {
			f.N, f.Worked, f.Of, f.Season, f.P = s.n, s.worked, ofSeason, true, float64(s.n)/(n+q)
			run = s.run
		} else {
			f.N, f.Worked, f.Of, f.P = t.n, t.worked, ofAll, esc*float64(t.n)/left
		}
		f.Turn, f.Wording = run.turn, run.wording
		r.annotate(ctx, &f, run, ms, from)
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

// match is a past exchange what followed reads: its steps and whether it fell in season.
type match struct {
	season bool
	steps  map[string]stepRun
}

// matches are the past exchanges whose writer's words share at least FollowedShare of
// the information they and the cue hold (each word once). With next, the steps are those
// of the exchange the owner's next message opened after the matched turn.
func (r *R) matches(ctx context.Context, cue []byte, writer core.Writer, next bool, from int64, at time.Time) []match {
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
			if start = r.nextOwner(ctx, t, from); start == 0 {
				continue
			}
		}
		if steps := r.exchangeSteps(ctx, start, from); len(steps) > 0 {
			ms = append(ms, match{season: r.inSeason(r.turnAt(ctx, t), at), steps: steps})
		}
	}
	return ms
}

// runMatches are the exchanges that held a clock window's past runs (TP-04: a clock turn
// is read through that window's past runs), each in season by its run's time.
func (r *R) runMatches(ctx context.Context, runs []int64, from int64, at time.Time) []match {
	var ms []match
	seen := map[int64]bool{}
	for _, t := range runs {
		var start int64
		if t >= from || r.S.DB.QueryRowContext(ctx, `SELECT id FROM turns WHERE id <= ? AND opener != 'tool' ORDER BY id DESC LIMIT 1`, t).Scan(&start) != nil || seen[start] {
			continue
		}
		seen[start] = true
		if steps := r.exchangeSteps(ctx, start, from); len(steps) > 0 {
			ms = append(ms, match{season: r.inSeason(r.turnAt(ctx, t), at), steps: steps})
		}
	}
	return ms
}

// lastHeard is what was last heard at or before at: the words of the newest heard row by
// wall time (offline audio lands late and out of order, at its true time), a newer
// reading of a stretch before the one it covers. It is a cue only: nothing heard is
// rendered, settled or charged here.
func (r *R) lastHeard(ctx context.Context, at time.Time) []byte {
	var id int64
	if at.IsZero() || r.S.DB.QueryRowContext(ctx, `SELECT id FROM heard WHERE at <= ? ORDER BY at DESC, id DESC LIMIT 1`, at.UTC().Format(time.RFC3339Nano)).Scan(&id) != nil {
		return nil
	}
	b, err := r.S.HeardBytes(ctx, id)
	if err != nil {
		return nil
	}
	row, err := underlay.Parse(b)
	if err != nil {
		return nil
	}
	var words []byte
	for _, l := range row.Lines {
		words = append(append(words, l.Text...), '\n')
	}
	return words
}

// nextOwner is the first turn after t, before until, that an owner's message opened; 0
// when there is none.
func (r *R) nextOwner(ctx context.Context, t, until int64) int64 {
	var n int64
	if r.S.DB.QueryRowContext(ctx, `SELECT id FROM turns WHERE id > ? AND id < ? AND opener='owner' ORDER BY id LIMIT 1`, t, until).Scan(&n) != nil {
		return 0
	}
	return n
}

// exchangeEnd is the first turn after t that opens an exchange (any opener but a tool's
// result), or until when that comes first.
func (r *R) exchangeEnd(ctx context.Context, t, until int64) int64 {
	var e int64
	if r.S.DB.QueryRowContext(ctx, `SELECT id FROM turns WHERE id > ? AND opener != 'tool' ORDER BY id LIMIT 1`, t).Scan(&e) == nil && e < until {
		return e
	}
	return until
}

func (r *R) turnAt(ctx context.Context, t int64) string {
	var when string
	r.S.DB.QueryRowContext(ctx, `SELECT at FROM turns WHERE id=?`, t).Scan(&when)
	return when
}

// annotate adds what TP-04 shows beside a step brought back: a call that waited for the
// owner's reply (an ask, a draft) shows the owner's last two replies to the step across
// the matches; a draft its step's tally; a struck call what it was redone as.
func (r *R) annotate(ctx context.Context, f *Follow, run stepRun, ms []match, from int64) {
	if run.waited {
		var rs []Said
		seen := map[int64]bool{}
		for _, m := range ms {
			x, ok := m.steps[f.Step]
			if !ok || !x.waited {
				continue
			}
			t := r.nextOwner(ctx, x.turn, from)
			if t == 0 || seen[t] {
				continue
			}
			seen[t] = true
			if sh, err := r.S.Turn(ctx, t); err == nil {
				for _, p := range sh.Parts {
					if p.Kind == core.PartOwner {
						rs = append(rs, Said{Turn: t, Text: p.Text})
					}
				}
			}
		}
		sort.SliceStable(rs, func(i, j int) bool { return rs[i].Turn < rs[j].Turn })
		if len(rs) > 2 {
			rs = rs[len(rs)-2:]
		}
		f.Replies = rs
	}
	if run.drafted {
		var t Tally
		if r.S.DB.QueryRowContext(ctx, `SELECT as_drafted, changed, turned_down FROM standing WHERE step=?`, f.Step).Scan(&t.AsDrafted, &t.Changed, &t.TurnedDown) == nil {
			f.Tally = &t
		}
	}
	if r.Struck(ctx, f.Wording) {
		f.Redone = r.redoneAs(ctx, f.Step, run.turn, f.Wording, from)
	}
}

// redoneAs is what a call was redone as (TP-07: the same step run again with other
// arguments): the first later call of its step with other words, in the call's own
// exchange or the one the owner's next message opened, before turn until.
func (r *R) redoneAs(ctx context.Context, st string, turn int64, was []byte, until int64) *Said {
	end := r.exchangeEnd(ctx, turn, until)
	if o := r.nextOwner(ctx, turn, until); o != 0 {
		end = r.exchangeEnd(ctx, o, until)
	}
	rows, err := r.S.DB.QueryContext(ctx, `SELECT DISTINCT turn FROM calls WHERE turn > ? AND turn < ? ORDER BY turn`, turn, end)
	if err != nil {
		return nil
	}
	var ts []int64
	for rows.Next() {
		var t int64
		if rows.Scan(&t) == nil {
			ts = append(ts, t)
		}
	}
	rows.Close()
	for _, t := range ts {
		sh, err := r.S.Turn(ctx, t)
		if err != nil {
			continue
		}
		for _, p := range sh.Parts {
			if p.Kind != core.PartCall {
				continue
			}
			if _, name, _ := strings.Cut(p.Meta, " "); core.Step(name, p.Text) == st && !bytes.Equal(p.Text, was) {
				return &Said{Turn: t, Text: p.Text}
			}
		}
	}
	return nil
}

// stepRun is a step's newest call in one exchange: whether it worked, whether it waited
// for the owner's reply (an ask, a draft) and whether it was drafted.
type stepRun struct {
	turn            int64
	tool            string
	wording         []byte
	worked          bool
	waited, drafted bool
}

// exchangeSteps are the steps called in the exchange opened at turn start: that turn and
// the tool-opened turns after it, before turn until. The calls table names the turns that
// hold calls, so only those are rebuilt.
func (r *R) exchangeSteps(ctx context.Context, start, until int64) map[string]stepRun {
	end := r.exchangeEnd(ctx, start, until)
	type ran struct {
		turn          int64
		id, tool      string
		worked, draft bool
	}
	var rs []ran
	rows, err := r.S.DB.QueryContext(ctx, `SELECT c.turn, c.call_id, c.tool, c.state, COALESCE(j.exit_code, -1), COALESCE(d.state, '') FROM calls c
		LEFT JOIN jobs j ON j.turn=c.turn AND j.call_id=c.call_id LEFT JOIN drafts d ON d.turn=c.turn AND d.call_id=c.call_id
		WHERE c.turn >= ? AND c.turn < ? ORDER BY c.turn`, start, end)
	if err != nil {
		return nil
	}
	for rows.Next() {
		var c ran
		var state, draft string
		var jobExit int
		if rows.Scan(&c.turn, &c.id, &c.tool, &state, &jobExit, &draft) == nil {
			// A draft run as drafted is a success for its wording and step (TP-07).
			c.worked = state == "done" || jobExit == 0 || draft == "ran"
			c.draft = state == "drafted"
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
				// A question's reading is the owner's reply; a draft waits for the owner's word.
				out[core.Step(name, p.Text)] = stepRun{turn: c.turn, tool: name, wording: p.Text, worked: c.worked, waited: c.draft || name == AskTool, drafted: c.draft}
			}
		}
	}
	return out
}

// AskTool is the harness's question tool: a call whose reading is the owner's reply (TP-07).
const AskTool = "ask"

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
