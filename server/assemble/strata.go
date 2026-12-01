package assemble

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/models"
	"plebian/server/recall"
	"plebian/server/store"
)

// Assembler keeps the strata (TP-04, TP-05): the tail folds into recent strata only as
// an exchange opens and only when the request would pass B; every fourth merge is a
// promotion that also rewrites the deep strata. Bands are frozen between rebuilds, so
// consecutive requests diverge only at band boundaries.
type Assembler struct {
	S       *store.Store
	G       *grammar.G
	R       *recall.R
	P       core.Params
	Counter *models.Counter
}

// state is what the assembler keeps between turns (settings key "strata").
type state struct {
	Merges int     `json:"merges"`
	Recent []int64 `json:"recent"` // the recent pool: turns folded since the last promotion, at most PromotionEvery merges of them
	Deep   []int64 `json:"deep"`   // fragment shortlist for the deep strata
	Bands  struct {
		Deep, Recent string
	} `json:"bands"`
	// Shown is what each band shows as of its last build, one record for both readers: a
	// re-tell is read against its lines (TP-06); a line it shows unstruck that a later
	// failure strikes rides in the spotlight until the band's next build (TP-07).
	Shown struct {
		Deep, Recent showing
	} `json:"shown"`
	// Margin is what one step up would have shown besides (TP-06): more lines in each band,
	// and the folded sheets themselves when the fold would not have been needed there.
	Margin struct {
		Deep, Recent, Tail []int64
	} `json:"margin"`
}

// showing is a band's lines (kept orders aside), each marked when it renders struck, and
// the newest loop id when the band was built.
type showing struct {
	Lines []line `json:"lines"`
	Loop  int64  `json:"loop"`
}

type line struct {
	ID     int64 `json:"id"`
	Struck bool  `json:"struck,omitempty"`
}

// ids are every line the band renders.
func (s showing) ids() []int64 {
	var out []int64
	for _, l := range s.Lines {
		out = append(out, l.ID)
	}
	return out
}

// unstruck are the lines the band renders unstruck: the ones a later strike can reach.
func (s showing) unstruck() []int64 {
	var out []int64
	for _, l := range s.Lines {
		if !l.Struck {
			out = append(out, l.ID)
		}
	}
	return out
}

func (a *Assembler) shows(ctx context.Context, rs []ranked) showing {
	s := showing{Loop: a.newestLoop(ctx)}
	for _, r := range rs {
		if !r.order {
			s.Lines = append(s.Lines, line{ID: r.id, Struck: r.struck})
		}
	}
	return s
}

func (a *Assembler) load(ctx context.Context) state {
	var st state
	json.Unmarshal([]byte(a.S.Setting(ctx, "strata")), &st)
	return st
}

func (a *Assembler) save(ctx context.Context, st state) {
	b, _ := json.Marshal(st)
	a.S.SetSetting(ctx, "strata", string(b))
}

// Bands returns the current frozen strata bands.
func (a *Assembler) Bands(ctx context.Context) (deep, recent []byte) {
	st := a.load(ctx)
	return []byte(st.Bands.Deep), []byte(st.Bands.Recent)
}

type ranked struct {
	id     int64
	turn   int64
	text   []byte
	writer string
	v      float64
	tokens int
	order  bool
	struck bool // τ under the strike line when the band was built
}

// rank scores fragments of the given turns by v = S × L × τ, readings excluded, lines
// lighter than the median line scaled down by their share of it.
func (a *Assembler) rank(ctx context.Context, model string, turns []int64, fragments []int64, now float64) []ranked {
	var out []ranked
	type frag struct {
		id, tn       int64
		start, stop  int
		writer, kind string
		light        float64
	}
	var fs []frag
	// Each fragment once, however many of the given turns and fragments hold it: a store an
	// earlier build left has its recent pool's turns in the deep shortlist too.
	seen := map[int64]bool{}
	// Rows are read whole before anything else queries: the store has one connection.
	collect := func(rows *sql.Rows) {
		defer rows.Close()
		for rows.Next() {
			var f frag
			if rows.Scan(&f.id, &f.tn, &f.start, &f.stop, &f.writer, &f.kind, &f.light) == nil && !seen[f.id] {
				seen[f.id] = true
				fs = append(fs, f)
			}
		}
	}
	for _, t := range turns {
		if rows, err := a.S.DB.QueryContext(ctx, `SELECT id, turn, start, stop, writer, kind, light FROM fragments WHERE turn=?`, t); err == nil {
			collect(rows)
		}
	}
	for _, f := range fragments {
		if rows, err := a.S.DB.QueryContext(ctx, `SELECT id, turn, start, stop, writer, kind, light FROM fragments WHERE id=?`, f); err == nil {
			collect(rows)
		}
	}
	for _, f := range fs {
		if f.kind == core.PartReading || core.Writer(f.writer).Heard() || f.writer == string(core.Harness) {
			continue
		}
		b, err := a.S.TurnBytes(ctx, f.tn)
		if err != nil || f.stop > len(b) {
			continue
		}
		text := b[f.start:f.stop]
		s := a.R.Ink(ctx, text, grammar.Thread, now)
		tau := a.R.Trust(ctx, text)
		if f.writer == string(core.Owner) {
			tau = 1 // the owner's own words are the record of what was said
		}
		struck := tau < a.P.StrikeLine
		v := s * f.light * tau
		if words := len(strings.Fields(string(text))); words < a.P.MedianLineWords {
			v *= float64(words) / float64(a.P.MedianLineWords)
		}
		out = append(out, ranked{id: f.id, turn: f.tn, text: text, writer: f.writer, v: v, tokens: a.Counter.CountText(model, text), struck: struck})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].v != out[j].v {
			return out[i].v > out[j].v
		}
		return out[i].id < out[j].id
	})
	return out
}

// render quotes fragments in turn order: each line a byte-exact span of a sealed turn,
// its marker the harness's own; a line under the strike line renders struck, never
// hidden (TP-07).
func render(rs []ranked) []byte {
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].id < rs[j].id })
	var b bytes.Buffer
	for _, r := range rs {
		struck := ""
		if r.struck {
			struck = ` struck="1"`
		}
		fmt.Fprintf(&b, "<line turn=\"%d\" who=\"%s\"%s>%s</line>\n", r.turn, r.writer, struck, r.text)
	}
	return b.Bytes()
}

// newestLoop is the newest loop id.
func (a *Assembler) newestLoop(ctx context.Context) int64 {
	var id int64
	a.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM loops`).Scan(&id)
	return id
}

// fill takes ranked fragments until the band's tokens are spent.
func fill(rs []ranked, budget int) []ranked {
	var out []ranked
	used := 0
	for _, r := range rs {
		if used+r.tokens > budget {
			continue
		}
		out = append(out, r)
		used += r.tokens
	}
	return out
}

// held orders ranked fragments for a band's fill with the deadband (Parameter schedule):
// a fragment the band showed keeps its place against one it did not show unless that
// one's v beats its own by more than the deadband, so fragments at the line do not
// flicker in and out and break the cache.
func (a *Assembler) held(rs []ranked, was []int64) []ranked {
	in := map[int64]bool{}
	for _, id := range was {
		in[id] = true
	}
	key := func(r ranked) float64 {
		if in[r.id] {
			return r.v * (1 + a.P.Deadband)
		}
		return r.v
	}
	out := append([]ranked(nil), rs...)
	sort.SliceStable(out, func(i, j int) bool {
		if ki, kj := key(out[i]), key(out[j]); ki != kj {
			return ki > kj
		}
		return out[i].id < out[j].id
	})
	return out
}

// keptOrders are the kept orders' own words, first in the deep strata.
func (a *Assembler) keptOrders(ctx context.Context, model string) []ranked {
	rows, err := a.S.DB.QueryContext(ctx, `SELECT id, text, opened_turn FROM loops WHERE kind='order' AND closed_turn IS NULL ORDER BY id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []ranked
	for rows.Next() {
		var id, tn int64
		var text string
		rows.Scan(&id, &text, &tn)
		out = append(out, ranked{id: -id, turn: tn, text: []byte(text), writer: "owner", tokens: a.Counter.CountText(model, []byte(text)), order: true})
	}
	return out
}

// Merge folds the given tail sheets into the recent strata and rebuilds the bands. B is
// the target model's budget; fixed is what tools, system and the spotlight cap take. up is
// B one step up (TP-06; 0 when B is at its ceiling) and stayed says the fold would not
// have been needed there: they give the margin a re-tell is read against. Every fourth
// merge is a promotion (TP-05; an LSM compaction at size ratio 4): the recent pool's
// sheets join the deep pool, the deep shortlist is drawn from both, and the fold starts
// the recent pool afresh, so no sheet is in both pools, no line renders in both bands and
// the recent pool holds at most four merges of sheets (TP-08). Returns how many sheets
// folded.
func (a *Assembler) Merge(ctx context.Context, model string, B, up, fixed int, stayed bool, fold []int64, now float64) int {
	if len(fold) == 0 {
		return 0
	}
	st := a.load(ctx)
	st.Merges++
	promote := st.Merges%a.P.PromotionEvery == 0
	if promote {
		room, _, roomUp, _ := a.rooms(B, up, fixed)
		st.Deep = ids(fill(a.held(a.rank(ctx, model, st.Recent, st.Deep, now), st.Deep), max(room, roomUp)))
		st.Recent = nil
	}
	st.Recent = append(st.Recent, fold...)
	a.build(ctx, &st, model, B, up, fixed, promote, now)
	st.Margin.Tail = nil
	if stayed {
		if rows, err := a.S.DB.QueryContext(ctx, `SELECT id FROM fragments WHERE turn BETWEEN ? AND ? ORDER BY id`, fold[0], fold[len(fold)-1]); err == nil {
			var all []int64
			for rows.Next() {
				var id int64
				if rows.Scan(&id) == nil {
					all = append(all, id)
				}
			}
			rows.Close()
			st.Margin.Tail = minus(all, append(st.Shown.Deep.ids(), st.Shown.Recent.ids()...))
		}
	}
	a.save(ctx, st)
	a.record(ctx, st, now)
	return len(fold)
}

// Rebuild is a cold rebuild (TP-04, TP-05): both strata re-ranked from the pools they
// hold, no sheet folded or promoted, for when no cache is left to protect. The margin's
// folded sheets stay as of the last fold.
func (a *Assembler) Rebuild(ctx context.Context, model string, B, up, fixed int, now float64) {
	st := a.load(ctx)
	if st.Merges == 0 {
		return // nothing folded yet: no strata to rebuild
	}
	a.build(ctx, &st, model, B, up, fixed, true, now)
	a.save(ctx, st)
	a.record(ctx, st, now)
}

// build rebuilds the recent band from the recent pool and, when deep is set, the deep
// band from the deep shortlist, kept orders first, each filled at B by v with the
// deadband; up > B also records what one step up would have shown besides.
func (a *Assembler) build(ctx context.Context, st *state, model string, B, up, fixed int, deep bool, now float64) {
	deepBudget, recentBudget, deepUp, recentUp := a.rooms(B, up, fixed)
	if deep {
		orders := a.keptOrders(ctx, model)
		used := 0
		for _, o := range orders {
			used += o.tokens
		}
		pool := a.held(a.rank(ctx, model, nil, st.Deep, now), st.Shown.Deep.ids())
		lines := fill(pool, max(0, deepBudget-used))
		st.Margin.Deep = nil
		if up > B {
			st.Margin.Deep = minus(ids(fill(pool, max(0, deepUp-used))), ids(lines))
		}
		st.Bands.Deep = string(renderOrdersFirst(append(orders, lines...)))
		st.Shown.Deep = a.shows(ctx, lines)
	}
	pool := a.held(a.rank(ctx, model, st.Recent, nil, now), st.Shown.Recent.ids())
	lines := fill(pool, recentBudget)
	st.Margin.Recent = nil
	if up > B {
		st.Margin.Recent = minus(ids(fill(pool, recentUp)), ids(lines))
	}
	st.Bands.Recent = string(render(lines))
	st.Shown.Recent = a.shows(ctx, lines)
}

// record keeps each band's bytes as built, for replay.
func (a *Assembler) record(ctx context.Context, st state, now float64) {
	for _, layer := range []string{"deep", "recent"} {
		b := []byte(st.Bands.Deep)
		if layer == "recent" {
			b = []byte(st.Bands.Recent)
		}
		h := core.Hash(b)
		a.S.DB.ExecContext(ctx, `INSERT INTO bands(layer, bytes, sha, turn) VALUES(?,?,?,?)`, layer, b, h[:], int64(now))
	}
}

// rooms are each band's tokens at B and, when up > B, one step up, where the spotlight
// cap grows with B too.
func (a *Assembler) rooms(B, up, fixed int) (deep, recent, deepUp, recentUp int) {
	deep, recent = a.split(B, fixed)
	if up > B {
		deepUp, recentUp = a.split(up, fixed+int(float64(up-B)*a.P.SpotlightShare))
	}
	return
}

// split is the strata fill after a merge: half of what B leaves after fixed, 40% deep and
// 60% recent.
func (a *Assembler) split(B, fixed int) (deep, recent int) {
	strata := max(0, int(float64(B-fixed)*a.P.StrataShare))
	deep = int(float64(strata) * a.P.DeepShare)
	return deep, strata - deep
}

// View is what a re-tell is read against (TP-06): the fragments the bands render, and
// the ones one step up would have shown besides.
func (a *Assembler) View(ctx context.Context) (lines, margin []int64) {
	st := a.load(ctx)
	lines = append(st.Shown.Deep.ids(), st.Shown.Recent.ids()...)
	margin = append(append(append(margin, st.Margin.Deep...), st.Margin.Recent...), st.Margin.Tail...)
	return lines, margin
}

func ids(rs []ranked) []int64 {
	var out []int64
	for _, r := range rs {
		if r.id > 0 { // kept orders carry their loop's id, negated
			out = append(out, r.id)
		}
	}
	return out
}

// minus is a without b.
func minus(a, b []int64) []int64 {
	drop := map[int64]bool{}
	for _, x := range b {
		drop[x] = true
	}
	var out []int64
	for _, x := range a {
		if !drop[x] {
			out = append(out, x)
		}
	}
	return out
}

func renderOrdersFirst(rs []ranked) []byte {
	var orders, rest []ranked
	for _, r := range rs {
		if r.order {
			orders = append(orders, r)
		} else {
			rest = append(rest, r)
		}
	}
	var b bytes.Buffer
	for _, o := range orders {
		fmt.Fprintf(&b, "<order turn=\"%d\">%s</order>\n", o.turn, o.text)
	}
	b.Write(render(rest))
	return b.Bytes()
}
