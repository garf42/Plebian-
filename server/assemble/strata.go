package assemble

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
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
	Recent []int64 `json:"recent"` // turns folded in the last merges, at most PromotionEvery merges of them
	Deep   []int64 `json:"deep"`   // fragment shortlist for the deep strata
	Bands  struct {
		Deep, Recent string
	} `json:"bands"`
	// Lines are the fragments the bands render; Margin the ones one step up would have
	// shown besides (TP-06): more lines in each band, and the folded sheets themselves when
	// the fold would not have been needed there. A re-tell is read against both.
	Lines struct {
		Deep, Recent []int64
	} `json:"lines"`
	Margin struct {
		Deep, Recent, Tail []int64
	} `json:"margin"`
	// Lines each band shows unstruck, and the newest loop id when it was built: a strike
	// the frozen band can't show rides in the spotlight until its next rebuild (TP-07).
	DeepLines   []int64 `json:"deep_lines"`
	RecentLines []int64 `json:"recent_lines"`
	DeepLoop    int64   `json:"deep_loop"`
	RecentLoop  int64   `json:"recent_loop"`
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
	// Rows are read whole before anything else queries: the store has one connection.
	collect := func(rows *sql.Rows) {
		defer rows.Close()
		for rows.Next() {
			var f frag
			if rows.Scan(&f.id, &f.tn, &f.start, &f.stop, &f.writer, &f.kind, &f.light) == nil {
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

// unstruck are the ids of the band's lines it shows unstruck.
func unstruck(rs []ranked) []int64 {
	var out []int64
	for _, r := range rs {
		if !r.order && !r.struck {
			out = append(out, r.id)
		}
	}
	return out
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
// have been needed there: they give the margin a re-tell is read against. Returns how
// many sheets folded.
func (a *Assembler) Merge(ctx context.Context, model string, B, up, fixed int, stayed bool, fold []int64, now float64) int {
	if len(fold) == 0 {
		return 0
	}
	st := a.load(ctx)
	st.Merges++
	st.Recent = append(st.Recent, fold...)
	deepBudget, recentBudget := a.split(B, fixed)
	deepUp, recentUp := 0, 0
	if up > B {
		// One step up the spotlight cap grows with B too.
		deepUp, recentUp = a.split(up, fixed+int(float64(up-B)*a.P.SpotlightShare))
	}
	if st.Merges%a.P.PromotionEvery == 0 || st.Bands.Deep == "" {
		// Promotion: the recent pool's best fragments join the deep shortlist.
		pool := a.rank(ctx, model, st.Recent, st.Deep, now)
		var keep []int64
		for _, r := range fill(pool, deepBudget) {
			keep = append(keep, r.id)
		}
		st.Deep = keep
		orders := a.keptOrders(ctx, model)
		used := 0
		for _, o := range orders {
			used += o.tokens
		}
		lines := fill(a.rank(ctx, model, nil, st.Deep, now), int(math.Max(0, float64(deepBudget-used))))
		st.Lines.Deep = ids(lines)
		st.Margin.Deep = nil
		if up > B {
			st.Margin.Deep = minus(ids(fill(pool, int(math.Max(0, float64(deepUp-used))))), st.Lines.Deep)
		}
		deep := append(orders, lines...)
		st.Bands.Deep = string(renderOrdersFirst(deep))
		st.DeepLines, st.DeepLoop = unstruck(deep), a.newestLoop(ctx)
		st.Recent = nil
		st.Recent = append(st.Recent, fold...)
	}
	recent := a.rank(ctx, model, st.Recent, nil, now)
	lines := fill(recent, recentBudget)
	st.Lines.Recent = ids(lines)
	st.Margin.Recent, st.Margin.Tail = nil, nil
	if up > B {
		st.Margin.Recent = minus(ids(fill(recent, recentUp)), st.Lines.Recent)
	}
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
			st.Margin.Tail = minus(all, append(append([]int64{}, st.Lines.Deep...), st.Lines.Recent...))
		}
	}
	st.Bands.Recent = string(render(lines))
	st.RecentLines, st.RecentLoop = unstruck(lines), a.newestLoop(ctx)
	a.save(ctx, st)
	for _, layer := range []string{"deep", "recent"} {
		b := []byte(st.Bands.Deep)
		if layer == "recent" {
			b = []byte(st.Bands.Recent)
		}
		h := core.Hash(b)
		a.S.DB.ExecContext(ctx, `INSERT INTO bands(layer, bytes, sha, turn) VALUES(?,?,?,?)`, layer, b, h[:], int64(now))
	}
	return len(fold)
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
	lines = append(append(lines, st.Lines.Deep...), st.Lines.Recent...)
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
