// Package budget is TP-06's budget controller, for n.assemble: one B per model, kept in
// the store's budget table (B and the controller's state beside it) and read for every
// request. B moves only as an exchange opens, so it holds for the whole exchange.
//   - A model with no row reads the start: a new model starts at 32K, and each model keeps
//     its own row (its own controller state).
//   - A re-tell of a line one step up would have shown grows B by 8K, at most once per 20
//     outcomes.
//   - Failures, redos and re-tells of lines that were in view feed a CUSUM (Page's test)
//     against their rate while the model's B was at the start; when it crosses, B shrinks
//     by a quarter.
//   - Floor 16K, start 32K and ceiling 200K are each capped at the model's context limit.
//
// It reads the outcome ledger and the thread's own lines; nothing here reads what was
// overheard, and a re-tell of a line written in a turn overheard words opened moves
// nothing (TP-T7).
package budget

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"sync"

	"plebian/server/core"
	"plebian/server/store"
)

// Controller moves each model's B.
type Controller struct {
	S  *store.Store
	P  core.Params
	mu sync.Mutex
}

// Limit is a model's context limit, 0 when it is not known yet.
type Limit func(model string) int

// state is the controller's record beside a model's B.
type state struct {
	N0     int     `json:"n0"`     // outcomes the model had while its B was at the start
	K0     int     `json:"k0"`     // of them, failures, redos and in-view re-tells
	CUSUM  float64 `json:"cusum"`  // Page's statistic, in units of X − γ
	Since  int     `json:"since"`  // outcomes since B last grew
	Grown  bool    `json:"grown"`  // B has grown at least once
	Missed int     `json:"missed"` // in-view re-tells found since the last opening
	Up     int     `json:"up"`     // one-step-up re-tells found since the last opening
}

type row struct {
	b     int
	st    state
	dirty bool
}

// caps are the floor, start and ceiling, each capped at the model's context limit.
func (c *Controller) caps(limit int) (floor, start, ceiling int) {
	floor, start, ceiling = c.P.BudgetFloor, c.P.BudgetStart, c.P.BudgetCeiling
	if limit > 0 {
		floor, start, ceiling = min(floor, limit), min(start, limit), min(ceiling, limit)
	}
	return
}

func (c *Controller) load(ctx context.Context) (map[string]*row, error) {
	rows, err := c.S.DB.QueryContext(ctx, `SELECT model, b, state FROM budget`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rs := map[string]*row{}
	for rows.Next() {
		var m, s string
		r := &row{}
		if err := rows.Scan(&m, &r.b, &s); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(s), &r.st)
		rs[m] = r
	}
	return rs, rows.Err()
}

func (c *Controller) get(rs map[string]*row, model string) *row {
	r, ok := rs[model]
	if !ok {
		r = &row{b: c.P.BudgetStart}
		rs[model] = r
	}
	return r
}

// save writes the moved rows and, when cursor is set, how far the outcomes have been
// read, in one transaction: an outcome is never counted twice or lost across a crash.
func (c *Controller) save(ctx context.Context, rs map[string]*row, cursor *int64) error {
	tx, err := c.S.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for m, r := range rs {
		if !r.dirty {
			continue
		}
		s, _ := json.Marshal(r.st)
		if _, err := tx.ExecContext(ctx, `INSERT INTO budget(model, b, state) VALUES(?,?,?) ON CONFLICT(model) DO UPDATE SET b=excluded.b, state=excluded.state`, m, r.b, string(s)); err != nil {
			return err
		}
	}
	if cursor != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES('budget_outcomes', ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, fmt.Sprint(*cursor)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Open runs as an exchange opens: the outcomes settled since the last opening, in the
// order they were settled, each charged to the model that wrote the call it settles;
// then the re-tells found since, each charged to the model whose request the owner
// answered.
func (c *Controller) Open(ctx context.Context, limit Limit) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	rs, err := c.load(ctx)
	if err != nil {
		return err
	}
	var cursor int64
	fmt.Sscan(c.S.Setting(ctx, "budget_outcomes"), &cursor)
	q, err := c.S.DB.QueryContext(ctx, `SELECT o.id, o.success, COALESCE(t.model, '') FROM outcomes o
		LEFT JOIN turns t ON t.id = COALESCE(o.call_turn, o.turn) WHERE o.id > ? ORDER BY o.id`, cursor)
	if err != nil {
		return err
	}
	type outcome struct {
		model string
		bad   bool
	}
	var outs []outcome
	for q.Next() {
		var ok int
		var o outcome
		if err := q.Scan(&cursor, &ok, &o.model); err != nil {
			q.Close()
			return err
		}
		o.bad = ok == 0
		outs = append(outs, o)
	}
	q.Close()
	lims := map[string]int{}
	lim := func(m string) int {
		v, ok := lims[m]
		if !ok && limit != nil {
			v = limit(m)
			lims[m] = v
		}
		return v
	}
	for _, o := range outs {
		if o.model != "" { // a turn no model wrote has no B
			c.observe(c.get(rs, o.model), o.bad, lim(o.model))
		}
	}
	for m, r := range rs {
		for ; r.st.Missed > 0; r.st.Missed-- {
			c.observe(r, true, lim(m))
		}
		if r.st.Up > 0 {
			r.st.Up = 0
			c.grow(r, lim(m))
			r.dirty = true
		}
	}
	return c.save(ctx, rs, &cursor)
}

// Retold records re-tells the owner's message made, for the model whose request it
// answered; they move B at the next opening.
func (c *Controller) Retold(ctx context.Context, model string, missed, up int) error {
	if model == "" || missed+up == 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	rs, err := c.load(ctx)
	if err != nil {
		return err
	}
	r := c.get(rs, model)
	r.st.Missed += missed
	r.st.Up += up
	r.dirty = true
	return c.save(ctx, map[string]*row{model: r}, nil)
}

// observe is one outcome: a step of the CUSUM once the start rate has the cold start's
// samples, and a sample of that rate while B is at the start.
func (c *Controller) observe(r *row, bad bool, limit int) {
	floor, start, _ := c.caps(limit)
	b := c.capped(r, limit)
	atStart := b == start
	if r.st.N0 >= c.P.ColdStart {
		p0 := float64(r.st.K0+1) / float64(r.st.N0+2) // the rule of succession
		if m, h, ok := Chart(p0, c.P.BudgetRise, c.P.BudgetARL); ok {
			x := 0.0
			if bad {
				x = 1
			}
			r.st.CUSUM = math.Max(0, r.st.CUSUM+x-1/float64(m))
			if r.st.CUSUM*float64(m) >= float64(h)-1e-9 {
				r.b = min(b, max(floor, int(float64(b)*c.P.BudgetShrink))) // never below the floor, never up
				r.st.CUSUM = 0
			}
		}
	}
	if atStart {
		r.st.N0++
		if bad {
			r.st.K0++
		}
	}
	r.st.Since++
	r.dirty = true
}

// capped holds a model's B within its context limit, once the limit is known.
func (c *Controller) capped(r *row, limit int) int {
	if limit > 0 && r.b > limit {
		r.b = limit
		r.dirty = true
	}
	return r.b
}

// grow is a re-tell one step up would have shown: B grows a step, at most once per
// BudgetGrowEvery outcomes, never past the ceiling.
func (c *Controller) grow(r *row, limit int) {
	_, _, ceiling := c.caps(limit)
	b := c.capped(r, limit)
	if r.st.Grown && r.st.Since < c.P.BudgetGrowEvery {
		return
	}
	if b >= ceiling {
		return
	}
	r.b = min(ceiling, b+c.P.BudgetStep)
	r.st.Grown = true
	r.st.Since = 0
}

// Up is B one step up for a model whose B is b: what a re-tell is read against (0 when
// b is already at the ceiling).
func (c *Controller) Up(b, limit int) int {
	_, _, ceiling := c.caps(limit)
	if b >= ceiling {
		return 0
	}
	return min(ceiling, b+c.P.BudgetStep)
}

// Chart is the CUSUM for a rate p0 of failures per outcome, tuned to detect a rise to
// p0 + rise (Reynolds & Stoumbos 1999, the Bernoulli CUSUM): its reference value γ is the
// rate at which the log-likelihood ratio of p0 + rise against p0 is zero, rounded so 1/γ
// is a whole number m, at least 2 so a failure moves the statistic. In units of 1/m the
// statistic climbs m − 1 on a failure and falls 1 otherwise, never below 0, and signals at
// h: the least whole h whose average run length at p0 is at least falseAlarm outcomes
// (about one false alarm per falseAlarm outcomes). ok is false when p0 + rise reaches 1.
func Chart(p0, rise float64, falseAlarm int) (m, h int, ok bool) {
	p1 := p0 + rise
	if p0 <= 0 || p1 >= 1 {
		return 0, 0, false
	}
	a := math.Log(p1 / p0)
	c := math.Log((1 - p0) / (1 - p1))
	m = max(2, int(math.Round((a+c)/c)))
	for h = 1; ; h++ {
		if ARL(p0, m, h) >= float64(falseAlarm) {
			return m, h, true
		}
	}
}

// ARL is the average run length of the whole-number chart from 0: the expected number of
// outcomes, each a failure with probability p, until the statistic reaches h (Markov
// chain on 0…h−1, solved exactly: (I − Q)L = 1).
func ARL(p float64, m, h int) float64 {
	q := 1 - p
	// Row i holds columns i−1 … i+m−1 at offsets 0 … m.
	w := m + 1
	a := make([]float64, h*w)
	at := func(i, j int) *float64 { return &a[i*w+j-i+1] }
	rhs := make([]float64, h)
	for i := 0; i < h; i++ {
		*at(i, i) += 1
		if up := i + m - 1; up < h {
			*at(i, up) -= p
		}
		*at(i, max(0, i-1)) -= q
		rhs[i] = 1
	}
	// Elimination: one entry below the diagonal per row, and no fill past the band.
	for i := 1; i < h; i++ {
		f := *at(i, i-1) / *at(i-1, i-1)
		if f == 0 {
			continue
		}
		for j := i - 1; j <= min(h-1, i+m-2); j++ {
			*at(i, j) -= f * *at(i-1, j)
		}
		rhs[i] -= f * rhs[i-1]
	}
	x := make([]float64, h)
	for i := h - 1; i >= 0; i-- {
		s := rhs[i]
		for j := i + 1; j <= min(h-1, i+m-1); j++ {
			s -= *at(i, j) * x[j]
		}
		x[i] = s / *at(i, i)
	}
	return x[0]
}

// View is what a re-tell is read against: the lines the request the owner answered
// showed (strata lines, the tail, its spotlight), and the lines one step up would have
// shown besides.
type View struct {
	InView map[int64]bool
	Up     map[int64]bool
}

// Retells reads the owner's lines in a sealed turn: each line's parent (the earlier line
// it retraces most, or repeats whole, TP-02 step 5) is a line the owner told the agent
// again when the owner wrote it or a tool read it (the agent's own line is what the
// owner answers, not what the owner re-tells). A re-tell of a line that was in view is
// a miss; of a line one step up would have shown, the window was too small; any other is
// the lamp's miss and counts for nothing. A line written in a turn overheard words
// opened is skipped: correcting it is the recognizer's miss, not the window's.
func Retells(ctx context.Context, db *sql.DB, turn int64, v View) (missed, up int, err error) {
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT p.id FROM fragments f JOIN fragments p ON p.id = f.parent
		WHERE f.turn = ? AND f.writer = ? AND p.turn IS NOT NULL AND p.turn < f.turn
		AND p.writer IN (?, ?) AND p.heard_opened = 0`, turn, string(core.Owner), string(core.Owner), string(core.Tool))
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return 0, 0, err
		}
		switch {
		case v.InView[id]:
			missed++
		case v.Up[id]:
			up++
		}
	}
	return missed, up, rows.Err()
}
