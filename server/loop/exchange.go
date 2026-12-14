package loop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"plebian/server/assemble"
	"plebian/server/budget"
	"plebian/server/core"
	"plebian/server/models"
	"plebian/server/store"
	"plebian/server/sub"
	"plebian/server/tools"
	"plebian/server/underlay"
)

// view is what someone else's words put in view for the draft rule (AG-05).
type view struct {
	heard   bool // a heard row: a landing, a lookup's rows, a lit heard line
	outside bool // an outside reading: a page, a message body, a file from the outside folder
}

func (v view) someone() bool { return v.heard || v.outside }

// exchange runs one exchange: rounds of request → model → seal → calls, until the model
// answers without a call.
func (l *Loop) exchange(ctx context.Context, opener core.Opener, parts []core.Part, ownerIDs []int64) (err error) {
	// The exchange hook (n.door): as the exchange returns, the owner messages that opened it
	// end, and whoever waits on them is told, with the failed step the app shows if it did
	// not end done. A door message's exchange is otherwise this same exchange.
	rows := slices.Clone(ownerIDs)
	var failed *Failure
	defer func() { l.ended(ctx, rows, err, failed) }()
	l.exDoor = l.doorOpened(ctx, rows)
	routes, err := l.Routes(ctx)
	if err != nil {
		return err
	}
	if len(routes) == 0 {
		return errors.New("no model configured")
	}
	// The band is the sweep's for a turn of the sweep's (swept), else the owner's (G298). Lines read from
	// the machine (the library) are reread as an exchange opens, so the band never changes
	// inside one.
	l.ex = l.bandOf(ctx, parts)
	l.ex.Refresh(ctx)
	l.emit(ctx, "presence", map[string]any{"working": true}, 0)
	defer func() {
		l.lastActive = l.Clock.Now()
		l.emit(ctx, "presence", map[string]any{"working": false}, 0)
		l.standInsForLoops(ctx) // the wake reads open loops' stand-ins (TP-07)
	}()
	// The owner's words the thread has never used get their stand-ins before the lamp
	// reads the cue (TP-02 step 3, TP-03A).
	if opener == core.ByOwner {
		l.standInsForOwner(ctx, parts)
	}
	// What followed reads every round of an owner's exchange through the owner's words
	// that opened it (TP-04). The next turn's number is the same before and after a fold.
	l.exFrom, l.exOwner = l.tailFrom+int64(len(l.tail)), nil
	for _, p := range parts {
		if opener == core.ByOwner && p.Kind == core.PartOwner {
			l.exOwner = append(append(l.exOwner, p.Text...), ' ')
		}
	}

	// B moves only as an exchange opens (TP-06): the outcomes settled since the last
	// opening and the re-tells found since.
	if l.Budget != nil {
		if err := l.Budget.Open(ctx, l.limit(ctx)); err != nil {
			l.Log.Printf("budget: %v", err)
		}
	}
	// An owner's message is read for re-tells against what the request it answers showed.
	var retell *budget.View
	var answered string
	// Re-tells are fitted to how the owner writes: a door's words are none (G300).
	if l.Budget != nil && opener == core.ByOwner && !l.exDoor {
		retell, answered = l.retellView(ctx)
	}
	// After an idle gap past the strata's cache lifetime no cache is left to protect: both
	// strata are re-ranked as the exchange opens, after the owner's re-tells are read
	// against what the request they answer showed; nothing folds (TP-04, TP-05).
	if l.A != nil && l.idle(ctx) {
		l.rerank(ctx, routes[0])
	}
	// The budget folds the tail only as the exchange opens, counted with the spotlight the
	// opening request will carry (TP-T4); the newest sheet never folds, and the readings
	// left in it and in the inbound fill to the line (TP-08).
	l.cuts = nil
	l.reports = map[string]models.Report{}
	open, openShown := l.spotlight(ctx, routes[0], parts)
	folded, n := l.foldOnOpen(ctx, routes[0], parts, open)
	if folded {
		open, openShown = l.spotlight(ctx, routes[0], parts)
		if n, err = l.Counter.Count(ctx, &routes[0].Provider, l.build(ctx, routes[0], len(l.tail), [][]byte{open}, nil, parts)); err != nil {
			n = 0
		}
	}
	if n > l.budget(ctx, routes[0]) {
		l.fit(ctx, routes[0], len(l.tail), [][]byte{open}, nil, parts)
	}
	start := len(l.tail)
	thinking := map[int][]models.Block{}
	var spots [][]byte
	sheetOpener := opener
	// A call this exchange starts becomes a job if another inbound arrives while it runs;
	// its job keeps this opener.
	l.openedBy = opener
	var lastFailed *core.Part
	var lastFailedTurn int64 // the turn that sealed it
	var lastFailedHeld bool
	// A job that failed opens this turn: repeating its call word for word is held once.
	for _, p := range parts {
		if f := strings.Fields(p.Meta); p.Kind == core.PartJob && len(f) > 1 && f[1] != "0" {
			if t, c, ok := l.jobCall(ctx, f[0]); ok {
				lastFailed, lastFailedTurn = &c, t
			}
		}
	}
	// What the agent sent since the owner's last message is what this one settles, once
	// the agent's next move shows a step being redone (redos).
	ownerOpened, since := len(ownerIDs) > 0, int64(0)
	if ownerOpened {
		since = l.ownerBefore(ctx)
	}
	// The latest owner message of this exchange, by the event that received it.
	var ownerEvent int64
	for _, id := range ownerIDs {
		var ev int64
		l.S.DB.QueryRowContext(ctx, `SELECT COALESCE(event,0) FROM owner_messages WHERE id=?`, id).Scan(&ev)
		if ev > ownerEvent {
			ownerEvent = ev
		}
	}
	var nextSpot []byte
	// The drafts the owner's reply closed, and the turn it opened: whichever the agent
	// neither runs nor changes by the exchange's end is turned down.
	var answeredDrafts []int64
	var answeredAt int64
	var short []asked // a reply too short to retrace anything: the loops open as it arrived
	// The held-loop release runs as the ledger settles each round (TP-07). In an exchange the
	// owner opened, the questions and drafts it reads wait until the owner's reply has
	// settled what it settles: the ones it retraces (their open times join the pool first),
	// the drafts the agent's next move runs as drafted or changes, and that move's readings,
	// which the next round's ledger settles. Redlines, which no reply closes, are released
	// at round 0 whoever opened the exchange. A short reply's newest open loop is read after
	// the release, so a loop past its line is no longer open to be answered (D48).
	releasing := func() {
		l.release(ctx, true, answeredDrafts)
		if short != nil {
			answeredDrafts = append(answeredDrafts, l.newestOpen(ctx, answeredAt, short)...)
			short = nil
		}
	}
	for round := 0; ; round++ {
		v := l.inView(start, opener, parts)
		read := l.settle(ctx, parts)
		if lastFailed != nil {
			// A call whose reading the ledger passed is no failure to hold a repeat of.
			id, _, _ := strings.Cut(lastFailed.Meta, " ")
			for _, r := range read {
				if r.id == id && bytes.Equal(r.input, lastFailed.Text) && !r.failed {
					lastFailed = nil
					break
				}
			}
		}
		if round == 0 && ownerOpened {
			l.release(ctx, false, nil)
		} else {
			releasing()
		}
		spot, shown := open, openShown
		if round > 0 {
			spot, shown = l.spotlight(ctx, routes[0], parts)
		}
		spots = append(spots, append(nextSpot, spot...))
		nextSpot = nil
		resp, rt, err := l.call(ctx, routes, start, spots, thinking, parts)
		if errors.Is(err, errCeiling) && round > 0 {
			// TP-T4: none exceeds the ceiling: an exchange that reaches it folds what came
			// before it (the newest sheet, the exchange's own, never folds).
			start, thinking = l.ceiling(ctx, routes[0], start, spots, thinking, parts)
			resp, rt, err = l.call(ctx, routes, start, spots, thinking, parts)
		}
		if err != nil {
			failed = modelFailed(err)
			l.emit(ctx, "step", failed, 0)
			if errors.Is(err, errCeiling) && len(ownerIDs) > 0 && l.alone(ctx, routes, parts) {
				// Words that alone pass every route's ceiling are neither cut (TP-08) nor sent
				// (TP-T4), and no later pass makes them fit: the owner's messages of this opening
				// are taken at turn 0 (no turn is numbered 0), kept as received, so the turn
				// fails once and the next message is answered. Past round 0 ownerIDs is empty.
				// Any other failure leaves them untaken, asked again at the next pass.
				for _, id := range ownerIDs {
					if _, err := l.S.DB.ExecContext(ctx, `UPDATE owner_messages SET turn=0 WHERE id=?`, id); err != nil {
						l.Log.Printf("owner message %d past the ceiling, left untaken: %v", id, err)
					}
				}
			}
			return err
		}
		out := outputParts(resp, l.now())
		sh := core.Sheet{Opener: sheetOpener, Parts: append(append([]core.Part{}, parts...), out...)}
		if shown == nil {
			shown = []int64{}
		}
		shownJSON, _ := json.Marshal(shown)
		bands := l.carrying(ctx).record()
		if round == 0 {
			bands = l.carryingOpening(ctx, rt, start, spots[0], parts)
		}
		meta := store.TurnMeta{At: l.now(), Shown: string(shownJSON), HeardOpened: opener == core.ByLanding, OutsideInView: v.outside, Model: rt.Model.ID, RequestID: resp.RequestID, Bands: bands}
		n, err := l.S.Seal(ctx, sh, meta)
		if err != nil {
			return err
		}
		if l.tailFrom == 0 {
			l.tailFrom = n
		}
		// The messages are taken at the sheet that holds them before it is indexed, so the
		// index reads which way they came (store.DoorTurn) from the store, never the sheet.
		for _, id := range ownerIDs {
			l.S.DB.ExecContext(ctx, `UPDATE owner_messages SET turn=? WHERE id=?`, n, id)
		}
		if l.Index != nil {
			if err := l.Index(ctx, n, sh, meta.HeardOpened); err != nil {
				l.Log.Printf("index turn %d: %v", n, err)
			}
		}
		if round == 0 {
			l.exchangeFrom = n
			if retell != nil {
				if missed, up, err := budget.Retells(ctx, l.S.DB, n, *retell); err != nil {
					l.Log.Printf("re-tells in turn %d: %v", n, err)
				} else if err := l.Budget.Retold(ctx, answered, missed, up); err != nil {
					l.Log.Printf("budget: %v", err)
				}
			}
		}
		ownerIDs = nil
		if round == 0 && ownerOpened {
			// The owner's reply closes the questions and drafts it answers (TP-07), and
			// settles the held entry lines it quotes or retraces.
			answeredAt = n
			answeredDrafts, short = l.answered(ctx, n, l.exOwner)
			l.settleLines(ctx, n, rows, l.exOwner)
		}
		l.spend(ctx, rt.Model.ID, resp.Usage)
		l.tail = append(l.tail, sh)
		var th []models.Block
		for _, b := range resp.Content {
			if b.Type == "thinking" || b.Type == "redacted_thinking" {
				th = append(th, b) // passed back within this exchange only; never stored
			}
		}
		thinking[len(l.tail)-1] = th
		for _, p := range out {
			if p.Kind == core.PartAgent && len(bytes.TrimSpace(p.Text)) > 0 {
				m := map[string]any{"from": "agent", "text": string(p.Text), "notify": opener != core.ByOwner}
				if l.exDoor {
					m["via"] = "door" // the reply in a door's exchange, as its message is
				}
				l.emit(ctx, "message", m, n)
			}
		}
		var calls []core.Part
		for _, p := range out {
			if p.Kind == core.PartCall {
				calls = append(calls, p)
			}
		}
		if !v.heard {
			// What the agent's move makes of the readings it read teaches their step's
			// signals; a move made with heard rows in view teaches nothing (TP-T7).
			l.learn(ctx, read)
		}
		if len(calls) == 0 {
			if round == 0 && ownerOpened {
				releasing()
			}
			l.turnedDown(ctx, answeredAt, answeredDrafts)
			return nil
		}
		if round == 0 && ownerOpened {
			l.redos(ctx, n, since, calls)
		}
		var readings []core.Part
		for _, c := range calls {
			id, name, _ := strings.Cut(c.Meta, " ")
			l.S.DB.ExecContext(ctx, `INSERT INTO calls(turn, call_id, tool, class, state) VALUES(?,?,?,?, 'sealed')`, n, id, name, string(l.inBand().ClassOf(name, c.Text)))
			// Held once: a call repeating word for word the one whose failure it answers, while
			// its wording is struck (TP-07 circuit breaker).
			var hold *against
			if lastFailed != nil && !lastFailedHeld && sameCall(*lastFailed, c) && (l.R == nil || l.R.Struck(ctx, c.Text)) {
				fid, _, _ := strings.Cut(lastFailed.Meta, " ")
				hold = &against{lastFailedTurn, fid}
			}
			held := hold != nil
			rd := l.runOrDraft(ctx, n, opener, ownerEvent, v, c, hold)
			if held {
				lastFailedHeld = true
			} else {
				lastFailedHeld = false
			}
			readings = append(readings, rd)
			if f := strings.Fields(rd.Meta); len(f) > 1 && f[1] != "0" && f[1] != "-" {
				cc := c
				lastFailed, lastFailedTurn = &cc, n
			} else if !held {
				lastFailed = nil
			}
		}
		// A lookup's rows are quoted beside its result for this exchange only; the sheet keeps
		// the ids. Rows longer than half of what B leaves after this request go to a
		// sub-agent, whose notes are the reading instead (TP-02 step 11).
		for i, rd := range readings {
			if _, name, _ := strings.Cut(calls[i].Meta, " "); name == "lookup" {
				ids := underlay.IDs(rd.Text)
				q := underlay.Quote(ctx, l.S, ids)
				if room := (l.budget(ctx, rt) - l.lastN) / 2; len(ids) > 0 && l.Counter.CountText(rt.Model.ID, q) > room {
					readings[i] = l.readHeard(ctx, rd, ids)
					continue
				}
				nextSpot = append(nextSpot, q...)
			}
		}
		parts = readings
		sheetOpener = core.ByTool
	}
}

// bandOf is the band a turn with these inbound parts carries: the sweep's for a turn of
// the sweep's (swept), the owner's for every other.
func (l *Loop) bandOf(ctx context.Context, parts []core.Part) *tools.Registry {
	if l.Sweep != nil && l.swept(ctx, parts) {
		return l.Sweep
	}
	return l.Tools
}

// swept reports a turn of the sweep's: the one its clock part opened (core.Swept), or one
// a job's result opens when the job's call was sealed in a sweep's exchange. The store
// says which: the job's call turn, back to the turn that opened its exchange, read the
// same way, so the live exchange and a replayed opening pick the same band.
func (l *Loop) swept(ctx context.Context, parts []core.Part) bool {
	if core.Swept(parts) {
		return true
	}
	for _, p := range parts {
		if p.Kind != core.PartJob {
			continue
		}
		job, _, _ := strings.Cut(p.Meta, " ")
		var opened int64
		if l.S.DB.QueryRowContext(ctx, `SELECT t.id FROM jobs j JOIN turns t ON t.id <= j.turn AND t.opener != 'tool'
			WHERE j.id=? ORDER BY t.id DESC LIMIT 1`, job).Scan(&opened) != nil {
			continue
		}
		if sh, err := l.S.Turn(ctx, opened); err == nil && l.swept(ctx, sh.Parts) {
			return true
		}
	}
	return false
}

// inBand is the current exchange's band; before any exchange, the owner's.
func (l *Loop) inBand() *tools.Registry {
	if l.ex != nil {
		return l.ex
	}
	return l.Tools
}

func sameCall(a, b core.Part) bool {
	_, na, _ := strings.Cut(a.Meta, " ")
	_, nb, _ := strings.Cut(b.Meta, " ")
	return na == nb && bytes.Equal(a.Text, b.Text)
}

// inView reads the draft rule's inputs from the request about to be sent: outside
// readings anywhere in the tail or this inbound; heard rows when a landing opened the
// exchange or a lookup's rows are in this exchange. A question code raises carries the
// harness's words, not anyone else's.
func (l *Loop) inView(start int, opener core.Opener, parts []core.Part) view {
	v := view{heard: opener == core.ByLanding}
	check := func(ps []core.Part, inExchange bool) {
		for _, p := range ps {
			if p.Kind != core.PartReading && p.Kind != core.PartJob && p.Kind != core.PartWheel {
				continue
			}
			f := strings.Fields(p.Meta)
			if len(f) > 3 && f[3] == "1" {
				v.outside = true
			}
			if inExchange && len(f) > 4 && f[4] == "heard" {
				v.heard = true
			}
		}
	}
	for i, sh := range l.tail {
		check(sh.Parts, i >= start)
	}
	check(parts, true)
	return v
}

// call assembles the request for each route in order and sends it within the retry
// window; past it, the next route takes the turn, re-assembled within its own budget.
func (l *Loop) call(ctx context.Context, routes []models.Route, start int, spots [][]byte, thinking map[int][]models.Block, parts []core.Part) (models.Response, models.Route, error) {
	errs := make([]error, len(routes)) // each route's last failure,
	past := make([]bool, len(routes))  // and whether it was past the route's own ceiling
	retried := -1                      // the route asked again once
	counted := 0                       // the model's own count of the request it refused
	for i := 0; i < len(routes); i++ {
		rt := routes[i]
		req := l.build(ctx, rt, start, spots, thinking, parts)
		n, err := l.Counter.Count(ctx, &rt.Provider, req)
		if err != nil {
			errs[i], past[i] = err, false
			continue
		}
		if retried == i {
			n = max(n, counted) // the same request again: never below the model's own count of it
		}
		// B caps what is sent, never the reply (G124): the reply's room is all the context
		// limit leaves after the request, within the model's output cap, and the ceiling a
		// request may reach leaves at least the room the model's replies take.
		if ceiling := l.Counter.Ceiling(rt.Model, l.P.BudgetCeiling); n > ceiling {
			errs[i], past[i] = fmt.Errorf("request of %d tokens passes the ceiling %d", n, ceiling), true
			continue
		}
		req.MaxTokens = l.Counter.MaxTokens(rt.Model, n, l.P.BudgetCeiling)
		body, _ := rt.Provider.Body(req)
		l.lastN = n
		resp, err := models.SendWithin(ctx, &rt.Provider, req, l.window(ctx), l.Clock, nil)
		if err != nil {
			errs[i], past[i] = err, false
			// A refusal that names the model's limit, its own count or its output cap is
			// learned, and the same route is asked again under what it taught.
			var me *models.Error
			if errors.As(err, &me) && l.Counter.Refused(rt.Model, n, len(body), me) {
				l.S.SetSetting(ctx, "counter", string(l.Counter.MarshalState()))
				if retried != i {
					retried, i, counted = i, i-1, me.Counted
				}
			}
			continue
		}
		if l.reports == nil {
			l.reports = map[string]models.Report{}
		}
		l.reports[rt.Model.ID] = l.Counter.Observe(rt.Model, len(body), l.reports[rt.Model.ID], resp.Usage)
		l.S.SetSetting(ctx, "counter", string(l.Counter.MarshalState()))
		return resp, rt, nil
	}
	// A route that failed otherwise names the failure (an outage is no ceiling); past the
	// first route's own ceiling it is errCeiling.
	var err error
	for i, e := range errs {
		if e != nil && (err == nil || !past[i]) {
			err = e
		}
	}
	if past[0] {
		err = fmt.Errorf("%w: %v", errCeiling, err)
	}
	return models.Response{}, models.Route{}, err
}

// errCeiling is a request the first route refused past its own ceiling, which a fold for
// that route (ceiling) may bring within it; a route that failed otherwise names its failure.
var errCeiling = errors.New("past the ceiling")

// alone reports whether the inbound on its own passes every route's ceiling: the tool list,
// the system rules and the inbound as filled to the line, with no strata, tail or spotlight.
// Only then can no fold, fill or later pass bring the request within one (TP-08: the
// owner's words are never cut); past it only by what came before, it waits for a route.
func (l *Loop) alone(ctx context.Context, routes []models.Route, parts []core.Part) bool {
	if c, ok := l.cuts[l.tailFrom+int64(len(l.tail))]; ok {
		parts = c
	}
	for _, rt := range routes {
		n, err := l.Counter.Count(ctx, &rt.Provider, assemble.Build(assemble.Input{Model: rt.Model.ID, Tools: l.inBand().Band(), Inbound: parts}, l.P))
		if err != nil || n <= l.Counter.Ceiling(rt.Model, l.P.BudgetCeiling) {
			return false
		}
	}
	return true
}

// foldOnOpen folds the tail into recent strata as an exchange opens, when the request
// would pass B; the newest sheet never folds (TP-05). Within an exchange nothing folds
// until the request reaches the ceiling (ceiling). Unfolded, it returns the request's
// count (0 when it could not count).
func (l *Loop) foldOnOpen(ctx context.Context, rt models.Route, parts []core.Part, spot []byte) (bool, int) {
	B := l.budget(ctx, rt)
	req := l.build(ctx, rt, len(l.tail), [][]byte{spot}, nil, parts)
	n, err := l.Counter.Count(ctx, &rt.Provider, req)
	if err != nil {
		return false, 0
	}
	if n <= B || len(l.tail) < 2 {
		return false, n
	}
	if l.A == nil {
		for len(l.tail) > 1 && n > B {
			l.tail = l.tail[1:]
			l.tailFrom++
			req = l.build(ctx, rt, len(l.tail), [][]byte{spot}, nil, parts)
			n, _ = l.Counter.Count(ctx, &rt.Provider, req)
		}
		l.S.SetSetting(ctx, "tail_from", fmt.Sprint(l.tailFrom))
		return true, n
	}
	// One step up is what a re-tell is read against (TP-06): the lines the bands would
	// add there, and the folded sheets when this fold would not have been needed there.
	up := 0
	if l.Budget != nil {
		up = l.Budget.Up(B, l.Counter.Usable(rt.Model))
	}
	return l.fold(ctx, rt, len(l.tail)-1, up, up > 0 && n <= up) > 0, n
}

// idle reports a gap since the newest sheet (the newest request's reply) longer than the
// strata's cache lifetime, the first three breakpoints' (Cache lifetimes row): the cache
// the bands were frozen for has lapsed.
func (l *Loop) idle(ctx context.Context) bool {
	life, err := time.ParseDuration(l.P.CacheLong)
	if err != nil {
		return false
	}
	var at string
	if l.S.DB.QueryRowContext(ctx, `SELECT at FROM turns ORDER BY id DESC LIMIT 1`).Scan(&at) != nil {
		return false
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	return err == nil && l.Clock.Now().Sub(t) > life
}

// rerank re-ranks both strata from the pools they hold at the turn clock, at B (TP-05's
// idle re-rank): no sheet folds or promotes, so the tail keeps growing; what the ranking
// reads is the turn clock, never the gap, so idle time decides only when (TP-T15).
func (l *Loop) rerank(ctx context.Context, rt models.Route) {
	B := l.budget(ctx, rt)
	up := 0
	if l.Budget != nil {
		up = l.Budget.Up(B, l.Counter.Usable(rt.Model))
	}
	l.A.Rebuild(ctx, rt.Model.ID, B, up, l.fixed(rt, B), float64(l.tailFrom+int64(len(l.tail))))
}

// fold folds the oldest k tail sheets into recent strata and rebuilds the bands at B.
func (l *Loop) fold(ctx context.Context, rt models.Route, k, up int, stayed bool) int {
	var turns []int64
	for i := 0; i < k; i++ {
		turns = append(turns, l.tailFrom+int64(i))
	}
	if l.A != nil {
		B := l.budget(ctx, rt)
		k = l.A.Merge(ctx, rt.Model.ID, B, up, l.fixed(rt, B), stayed, turns, float64(l.tailFrom+int64(len(l.tail))))
	}
	l.tail = l.tail[k:]
	l.tailFrom += int64(k)
	l.S.SetSetting(ctx, "tail_from", fmt.Sprint(l.tailFrom))
	return k
}

// fixed is what the tool list, the system prompt and the spotlight cap take of B.
func (l *Loop) fixed(rt models.Route, B int) int {
	fixed := l.Counter.CountText(rt.Model.ID, []byte(assemble.System)) + int(float64(B)*l.P.SpotlightShare)
	for _, t := range l.inBand().Band() {
		fixed += l.Counter.CountText(rt.Model.ID, append([]byte(t.Name+t.Description), t.Schema...))
	}
	return fixed
}

// ceiling holds a request within an exchange under the ceiling (TP-T4): an exchange that
// reaches it folds what came before it; if the exchange alone still passes it, its
// readings fill to the line as at an opening (TP-08). Returns where the exchange now
// starts in the tail, and its thinking re-keyed to match.
func (l *Loop) ceiling(ctx context.Context, rt models.Route, start int, spots [][]byte, thinking map[int][]models.Block, parts []core.Part) (int, map[int][]models.Block) {
	ceiling := l.Counter.Ceiling(rt.Model, l.P.BudgetCeiling)
	if n, err := l.Counter.Count(ctx, &rt.Provider, l.build(ctx, rt, start, spots, thinking, parts)); err != nil || n <= ceiling {
		return start, thinking // another route's ceiling, not this one's
	}
	if start > 0 {
		k := l.fold(ctx, rt, start, 0, false)
		th := map[int][]models.Block{}
		for i, b := range thinking {
			if i >= k {
				th[i-k] = b
			}
		}
		start, thinking = start-k, th
	}
	if n, err := l.Counter.Count(ctx, &rt.Provider, l.build(ctx, rt, start, spots, thinking, parts)); err == nil && n > ceiling {
		l.fit(ctx, rt, start, spots, thinking, parts)
	}
	return start, thinking
}

// fit fills the request's readings to the line (TP-08): the tool output in the tail and
// in the inbound, cut into fragments as it was written, fills the tail's share of B (the
// half of what B leaves after the tool list, system prompt and spotlight cap that the
// strata leave it, TP-05) less what the tail's and the inbound's other parts take, and
// never more than keeps the request within B. It holds for the rest of the exchange.
// Nothing else is cut: the owner's and the agent's words stay whole.
func (l *Loop) fit(ctx context.Context, rt models.Route, start int, spots [][]byte, thinking map[int][]models.Block, parts []core.Part) {
	if l.A == nil {
		return
	}
	B := l.budget(ctx, rt)
	type at struct {
		turn int64
		part int
	}
	var where []at
	var texts [][]byte
	sheets := append(append([]core.Sheet{}, l.tail...), core.Sheet{Parts: parts})
	room := max(0, int(float64(B-l.fixed(rt, B))*(1-l.P.StrataShare))) // the tail grows into the other half
	for i, sh := range sheets {
		for pi, p := range sh.Parts {
			if p.Kind == core.PartReading || p.Kind == core.PartJob || p.Kind == core.PartWheel {
				where = append(where, at{l.tailFrom + int64(i), pi})
				texts = append(texts, p.Text)
			} else {
				room -= l.Counter.CountText(rt.Model.ID, p.Text)
			}
		}
	}
	if len(texts) == 0 {
		return
	}
	now := float64(l.tailFrom + int64(len(l.tail)))
	for {
		cut := l.A.FillReadings(ctx, rt.Model.ID, texts, max(0, room), now)
		if l.cuts == nil {
			l.cuts = map[int64][]core.Part{}
		}
		for i, w := range where {
			ps, ok := l.cuts[w.turn]
			if !ok {
				ps = append([]core.Part{}, sheets[w.turn-l.tailFrom].Parts...)
				l.cuts[w.turn] = ps
			}
			ps[w.part].Text = cut[i]
		}
		n, err := l.Counter.Count(ctx, &rt.Provider, l.build(ctx, rt, start, spots, thinking, parts))
		if err != nil || n <= B || room <= 0 {
			return
		}
		room -= n - B
	}
}

// build assembles a request from the tail and the inbound, with this exchange's readings
// as they were filled to the line.
func (l *Loop) build(ctx context.Context, rt models.Route, start int, spots [][]byte, thinking map[int][]models.Block, parts []core.Part) models.Request {
	tail := l.tail
	if len(l.cuts) > 0 {
		tail = append([]core.Sheet{}, l.tail...)
		for i := range tail {
			if c, ok := l.cuts[l.tailFrom+int64(i)]; ok {
				tail[i].Parts = c
			}
		}
		if c, ok := l.cuts[l.tailFrom+int64(len(l.tail))]; ok {
			parts = c
		}
	}
	in := assemble.Input{Model: rt.Model.ID, Tools: l.inBand().Band(), Tail: tail, Exchange: start, Spots: spots, Thinking: thinking, Inbound: parts}
	if l.A != nil {
		in.Deep, in.Recent = l.A.Bands(ctx)
	}
	return assemble.Build(in, l.P)
}

// retellView is what the request an owner's message answers showed — its strata lines,
// its tail and its exchange's spotlights — and what one step up would have shown besides
// (TP-06), with the model that read it.
func (l *Loop) retellView(ctx context.Context) (*budget.View, string) {
	var last int64
	var model string
	if l.S.DB.QueryRowContext(ctx, `SELECT id, model FROM turns ORDER BY id DESC LIMIT 1`).Scan(&last, &model) != nil || model == "" {
		return nil, ""
	}
	v := budget.View{InView: map[int64]bool{}, Up: map[int64]bool{}}
	if l.A != nil {
		lines, margin := l.A.View(ctx)
		for _, id := range lines {
			v.InView[id] = true
		}
		for _, id := range margin {
			v.Up[id] = true
		}
	}
	from := l.exchangeFrom
	if from == 0 || from > last {
		from = last // after a restart the newest turn's spotlight stands for its exchange's
	}
	var shown []string
	if rows, err := l.S.DB.QueryContext(ctx, `SELECT shown FROM turns WHERE id >= ?`, from); err == nil {
		for rows.Next() {
			var s string
			if rows.Scan(&s) == nil {
				shown = append(shown, s)
			}
		}
		rows.Close()
	}
	for _, s := range shown {
		var ids []int64
		json.Unmarshal([]byte(s), &ids)
		for _, id := range ids {
			v.InView[id] = true
		}
	}
	if rows, err := l.S.DB.QueryContext(ctx, `SELECT id FROM fragments WHERE turn >= ?`, l.tailFrom); err == nil {
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				v.InView[id] = true
			}
		}
		rows.Close()
	}
	return &v, model
}

// limit is the most a request to each model may count: its context limit (its listing's,
// else one learned) less the room its replies take.
func (l *Loop) limit(ctx context.Context) budget.Limit {
	rs, _ := l.subRoutes(ctx)
	return func(model string) int {
		for _, rt := range rs {
			if rt.Model.ID == model {
				return l.Counter.Usable(rt.Model)
			}
		}
		return l.Counter.Usable(models.ModelInfo{ID: model})
	}
}

// spotlight builds the quoted record beside this round's inbound.
func (l *Loop) spotlight(ctx context.Context, rt models.Route, parts []core.Part) ([]byte, []int64) {
	if l.A == nil {
		return nil, nil
	}
	var cue, last, landed []byte
	for _, p := range parts {
		if p.Kind == core.PartLanding {
			// A landing's row is quoted for its own turn, with who said each line and when
			// (a landing a build before one-row landings queued may name several).
			first, _, _ := strings.Cut(string(p.Text), "\n")
			var ids []int64
			for _, f := range strings.Fields(strings.TrimPrefix(first, "rows:")) {
				var id int64
				if _, err := fmt.Sscan(f, &id); err == nil {
					ids = append(ids, id)
				}
			}
			landed = append(landed, underlay.Quote(ctx, l.S, ids)...)
		}
		if p.Kind == core.PartOwner || p.Kind == core.PartReading || p.Kind == core.PartQuestion || p.Kind == core.PartClock {
			cue = append(append(cue, p.Text...), ' ')
		}
	}
	for i := len(l.tail) - 1; i >= 0 && last == nil; i-- {
		for _, p := range l.tail[i].Parts {
			if p.Kind == core.PartAgent {
				last = append(last, p.Text...)
			}
		}
	}
	inView := map[int64]bool{}
	rows, err := l.S.DB.QueryContext(ctx, `SELECT id FROM fragments WHERE turn >= ?`, l.tailFrom)
	if err == nil {
		for rows.Next() {
			var id int64
			rows.Scan(&id)
			inView[id] = true
		}
		rows.Close()
	}
	// The steps this exchange has run are done: what followed leaves them out.
	done := map[string]bool{}
	for i, sh := range l.tail {
		if l.tailFrom+int64(i) < l.exFrom {
			continue
		}
		for _, p := range sh.Parts {
			if p.Kind == core.PartCall {
				_, name, _ := strings.Cut(p.Meta, " ")
				done[step(name, p.Text)] = true
			}
		}
	}
	c := assemble.Cue{Inbound: cue, LastWords: last, Owner: l.exOwner, From: l.exFrom, Done: done, At: l.Clock.Now().In(l.loc(ctx))}
	// A clock turn is read through its window's past runs (TP-04); a later round finds the
	// clock's inbound in the exchange's first sheet.
	if len(l.exOwner) == 0 {
		first := parts
		if sh, err := l.S.Turn(ctx, l.exFrom); err == nil {
			first = sh.Parts
		}
		c.Runs = l.clockRuns(ctx, first)
	}
	spot, shown := l.A.Spotlight(ctx, rt.Model.ID, l.budget(ctx, rt), c, inView, l.Heard, float64(l.tailFrom+int64(len(l.tail))))
	return append(landed, spot...), shown
}

// settle is the outcome ledger, first in each turn: each reading settles its call by the
// signals its step has learned mean failure (fails); the call's state becomes that verdict;
// a failure is a redline (an open loop) that a success of the same step closes, or another
// success that retraces at least FollowedShare of the failed call (TP-07). It returns what
// it settled, for learn once the agent's next move is known.
func (l *Loop) settle(ctx context.Context, parts []core.Part) (read []settled) {
	if l.R == nil {
		return nil
	}
	n := l.tailFrom + int64(len(l.tail)) - 1
	for _, p := range parts {
		f := strings.Fields(p.Meta)
		if len(f) < 2 {
			continue
		}
		id, exit := f[0], f[1]
		var call core.Part
		var callTurn int64
		switch p.Kind {
		case core.PartReading:
			for i := len(l.tail) - 1; i >= 0 && call.Meta == ""; i-- {
				for _, c := range l.tail[i].Parts {
					if c.Kind == core.PartCall && strings.HasPrefix(c.Meta, id+" ") {
						call, callTurn = c, l.tailFrom+int64(i)
					}
				}
			}
			if call.Meta != "" && l.jobOf(ctx, callTurn, id) != "" {
				continue // the call became a job: its result settles it
			}
		case core.PartJob:
			// A job's result settles the call that started it, however long ago.
			var ok bool
			if callTurn, call, ok = l.jobCall(ctx, id); !ok {
				continue
			}
			id, _, _ = strings.Cut(call.Meta, " ")
		default:
			continue
		}
		if call.Meta == "" || strings.HasPrefix(string(p.Text), "drafted") || strings.HasPrefix(string(p.Text), "held") {
			continue
		}
		_, name, _ := strings.Cut(call.Meta, " ")
		st := step(name, call.Text)
		sigs := l.signals(ctx, callTurn, id, exit, p.Text)
		failed := l.fails(ctx, st, sigs)
		read = append(read, settled{turn: callTurn, id: id, step: st, input: call.Text, sigs: sigs, failed: failed})
		ok := !failed
		state := "failed"
		if ok {
			state = "done"
		}
		l.S.DB.ExecContext(ctx, `UPDATE calls SET state=? WHERE turn=? AND call_id=? AND state IN ('done', 'failed')`, state, callTurn, id)
		l.R.Charge(ctx, n, id, call.Text, ok, "exit")
		if ok {
			l.resolve(ctx, n, l.openRedlines(ctx, st))
			l.closeRetraced(ctx, n, call.Text)
		} else {
			text := string(p.Text)
			if len(text) > 400 {
				text = text[:400]
			}
			l.S.DB.ExecContext(ctx, `UPDATE loops SET closed_turn=? WHERE kind='redline' AND step=? AND closed_turn IS NULL`, n, st) // a newer reading of the same failure takes its place
			l.S.DB.ExecContext(ctx, `INSERT INTO loops(kind, step, text, opened_turn, call_turn, call_id) VALUES('redline', ?, ?, ?, ?, ?)`, st, name+" "+string(call.Text)+" → "+text, n, callTurn, id)
		}
	}
	return read
}

// closeRetraced closes each open redline whose failed call a success's wording retraces
// in at least FollowedShare of its information (TP-07). Retracing reads labels only, never
// slot classes (TP-T10).
func (l *Loop) closeRetraced(ctx context.Context, n int64, success []byte) {
	type red struct {
		id, turn int64
		call     string
	}
	var reds []red
	rows, err := l.S.DB.QueryContext(ctx, `SELECT id, call_turn, call_id FROM loops WHERE closed_turn IS NULL AND kind='redline' AND call_turn IS NOT NULL`)
	if err != nil {
		return
	}
	for rows.Next() {
		var r red
		if rows.Scan(&r.id, &r.turn, &r.call) == nil {
			reds = append(reds, r)
		}
	}
	rows.Close()
	for _, r := range reds {
		sh, err := l.S.Turn(ctx, r.turn)
		if err != nil {
			continue
		}
		for _, p := range sh.Parts {
			if p.Kind == core.PartCall && strings.HasPrefix(p.Meta, r.call+" ") && l.R.Retraces(ctx, p.Text, success) >= l.P.FollowedShare {
				l.resolve(ctx, n, []int64{r.id})
			}
		}
	}
}

func outputParts(r models.Response, at string) []core.Part {
	var out []core.Part
	for _, b := range r.Content {
		switch b.Type {
		case "text":
			out = append(out, core.Part{Kind: core.PartAgent, Writer: core.Agent, At: at, Text: []byte(b.Text)})
		case "tool_use":
			in := b.Input
			if len(in) == 0 {
				in = json.RawMessage("{}")
			}
			out = append(out, core.Part{Kind: core.PartCall, Writer: core.Agent, At: at, Meta: b.ID + " " + b.Name, Text: in})
		}
	}
	return out
}

func (l *Loop) spend(ctx context.Context, model string, u models.Usage) {
	day := l.Clock.Now().UTC().Format("2006-01-02")
	l.S.DB.ExecContext(ctx, `INSERT INTO spend(model, day, tokens_in, tokens_out, tokens_cached) VALUES(?,?,?,?,?)
		ON CONFLICT(model, day) DO UPDATE SET tokens_in=tokens_in+excluded.tokens_in, tokens_out=tokens_out+excluded.tokens_out, tokens_cached=tokens_cached+excluded.tokens_cached`,
		model, day, u.In+u.CacheWrite, u.Out, u.CacheRead)
}

// reading builds a reading part: Meta is "<call id> <exit> <class> <outside 0|1> <heard|->".
func reading(at, id string, exit int, class tools.Class, outside, heard bool, text []byte) core.Part {
	o, h := "0", "-"
	if outside {
		o = "1"
	}
	if heard {
		h = "heard"
	}
	return core.Part{Kind: core.PartReading, Writer: core.Tool, At: at, Meta: fmt.Sprintf("%s %d %s %s %s", id, exit, strings.ReplaceAll(string(class), " ", "_"), o, h), Text: text}
}

// against is the call a repeat is held against: the turn that sealed it and its id.
type against struct {
	turn int64
	id   string
}

// runOrDraft applies the draft rule to one sealed call and returns its reading. A held
// repeat's call keeps the call it was held against, which its redo is of (redos).
func (l *Loop) runOrDraft(ctx context.Context, turn int64, opener core.Opener, ownerEvent int64, v view, c core.Part, held *against) core.Part {
	id, name, _ := strings.Cut(c.Meta, " ")
	class := l.inBand().ClassOf(name, c.Text)
	at := l.now()
	if held != nil {
		l.S.DB.ExecContext(ctx, `UPDATE calls SET state='held', held_turn=?, held_id=? WHERE turn=? AND call_id=?`, held.turn, held.id, turn, id)
		l.emit(ctx, "step", map[string]any{"tool": name, "summary": "held: the same call just failed", "state": "held"}, turn)
		return reading(at, id, 1, class, false, false, []byte("held: this is the call that just failed, word for word; it did not run. Issued once more, it runs."))
	}
	// A repeat of a draft, word for word, in an exchange an owner message opened after it was shown, runs the stored bytes.
	if d, ok := l.matchingDraft(ctx, name, c.Text); ok {
		if opener == core.ByOwner && ownerEvent > d.event {
			rd, job := l.runDraft(ctx, turn, id, name, class, d)
			if job == "" {
				l.ranStep(ctx, turn, opener, name, c.Text, rd)
			}
			return rd
		}
	}
	reaches := l.inBand().ReachesOut(name, c.Text)
	draft := false
	switch class {
	case tools.Read:
		draft = reaches && !opener.WordToGoOut()
	case tools.Local:
		draft = v.someone()
	default:
		// An outside change runs on standing only with nothing someone else wrote in view.
		if l.hasStandingFor(ctx, name, c.Text) && !v.someone() {
			return l.standingRun(ctx, turn, id, name, class, c.Text)
		}
		draft = true
	}
	if draft {
		return l.makeDraft(ctx, turn, id, name, class, c.Text)
	}
	rd, job := l.run(ctx, turn, id, name, class, c.Text)
	if job == "" {
		l.ranStep(ctx, turn, opener, name, c.Text, rd) // a job's step is recorded when it ends
	}
	return rd
}

func runTool(ctx context.Context, t tools.Tool, input []byte) tools.Result {
	res, err := t.Run(ctx, input)
	if err != nil {
		res = tools.Result{Reading: []byte(err.Error()), Exit: 1}
	}
	return res
}

// run runs a sealed call. While it runs the loop watches for another inbound; if one
// arrives after the call started and before it ends, the call becomes a job, its reading
// says so, and the job id is returned (jobs.go). An inbound already waiting when the call
// starts is no arrival: it is taken next.
func (l *Loop) run(ctx context.Context, turn int64, id, name string, class tools.Class, input []byte) (core.Part, string) {
	t, ok := l.inBand().Get(name)
	if !ok {
		return reading(l.now(), id, 127, class, false, false, []byte("no such tool: "+name)), ""
	}
	// Write-ahead: the sheet is sealed; mark the call running durably before it runs.
	l.S.Durable(ctx, `UPDATE calls SET state='running' WHERE turn=? AND call_id=?`, turn, id)
	l.emit(ctx, "step", map[string]any{"tool": name, "summary": summarize(input), "state": "running"}, turn)
	since := l.markNow(ctx)
	var inView [][]byte
	for _, sh := range l.tail {
		for _, p := range sh.Parts {
			if p.Kind == core.PartOwner && p.Writer == core.Owner {
				inView = append(inView, p.Text)
			}
		}
	}
	tctx := withOwnerInView(ctx, inView)
	done := make(chan tools.Result, 1)
	go func() { done <- runTool(tctx, t, input) }()
	if res, ok := l.await(ctx, done, since); ok {
		return l.finish(ctx, turn, id, name, class, input, res), ""
	}
	j := l.newJob(ctx, turn, id, "running", time.Time{}, 0)
	l.emit(ctx, "step", map[string]any{"tool": name, "summary": "job " + j + ": " + summarize(input), "state": "job"}, turn)
	l.goJob(func() { l.runJob(ctx, j, turn, id, name, class, input, done) })
	return reading(l.now(), id, 0, class, false, false, jobStarted(j)), j
}

func jobStarted(j string) []byte {
	return []byte(fmt.Sprintf("job %s: still running; its result opens a later turn", j))
}

// finish records a run's result and returns its reading. TP-02 step 11: when the tool's
// readings have run longer than the median line, or it has none yet, a sub-agent reads
// what it returned and its notes are the reading; the output itself is kept as a reading
// of the call. The reading keeps the run's exit code and marks, so the draft rule holds
// on the notes as on the output.
func (l *Loop) finish(ctx context.Context, turn int64, id, name string, class tools.Class, input []byte, res tools.Result) core.Part {
	text := res.Reading
	if why := l.subReads(ctx, name); why != "" {
		if notes := l.readOutput(ctx, name, input, res); notes != "" {
			text = []byte("read by a sub-agent (" + why + "); its notes:\n" + notes)
			l.keepRaw(ctx, turn, id, []sub.Raw{{Tool: name, Input: input, Failed: res.Exit != 0, Output: string(res.Reading)}})
		}
	}
	state := "done"
	if res.Exit != 0 {
		state = "failed"
	}
	l.S.DB.ExecContext(ctx, `UPDATE calls SET state=?, exit_code=?, words=? WHERE turn=? AND call_id=?`, state, res.Exit, len(strings.Fields(string(res.Reading))), turn, id)
	l.emit(ctx, "step", map[string]any{"tool": name, "summary": summarize(input), "state": state}, turn)
	return reading(l.now(), id, res.Exit, class, res.Outside, name == "lookup" && res.Exit == 0, text)
}

func summarize(input []byte) string {
	s := string(input)
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

type draftRow struct {
	id      int64
	event   int64
	payload []byte
}

// settlement is how the owner settled a draft: the column of its step's tally that counts
// it (TP-07: run as drafted, changed, turned down).
type settlement string

const (
	asDrafted  settlement = "as_drafted"
	changedTo  settlement = "changed"
	turnedDown settlement = "turned_down"
)

// countDraft counts a draft shown to the owner in its step's tally, the step's first draft
// included.
func (l *Loop) countDraft(ctx context.Context, st string) {
	l.S.DB.ExecContext(ctx, `INSERT INTO standing(step, drafts) VALUES(?, 1) ON CONFLICT(step) DO UPDATE SET drafts=drafts+1`, st)
}

// settleDraft settles a waiting draft once: its state, the turn that settled it, and the
// tally of the step it was drafted under (the drafts row's own step, which a composed
// payload no longer names), by how the owner settled it, in one transaction. A draft no
// longer waiting is left as it is, so no draft counts twice. A draft is a question and
// closes the way a question does (TP-07): the wall time from its showing to the turn that
// settled it is a sample of the question pool, the held-loop release's line.
func (l *Loop) settleDraft(ctx context.Context, id int64, state string, how settlement, turn int64) bool {
	tx, err := l.S.DB.BeginTx(ctx, nil)
	if err != nil {
		return false
	}
	defer tx.Rollback()
	if !closedOne(tx.ExecContext(ctx, `UPDATE drafts SET state=?, settled_turn=? WHERE id=? AND state='waiting'`, state, turn, id)) {
		return false
	}
	if _, err := tx.ExecContext(ctx, `UPDATE standing SET `+string(how)+`=`+string(how)+`+1 WHERE step=(SELECT step FROM drafts WHERE id=?)`, id); err != nil {
		return false
	}
	var shown, settled string
	tx.QueryRowContext(ctx, `SELECT d.shown_at, t.at FROM drafts d, turns t WHERE d.id=? AND t.id=?`, id, turn).Scan(&shown, &settled)
	start, e1 := time.Parse(time.RFC3339Nano, shown)
	end, e2 := time.Parse(time.RFC3339Nano, settled)
	// The owner's time to answer is fitted from the phone alone: a draft a door message
	// settled is settled, but no sample (G300).
	if e1 == nil && e2 == nil && !end.Before(start) && !l.exDoor {
		if heldSample(ctx, tx, poolKey("question", ""), end.Sub(start)) != nil {
			return false
		}
	}
	if tx.Commit() != nil {
		return false
	}
	l.emit(ctx, "draft", map[string]any{"draft_id": id, "state": state}, turn)
	return true
}

// canonical is a call's input with its JSON re-encoded (keys sorted, no spacing), so a
// repeat matches however the model spaced it; the stored call stays as written.
func canonical(b []byte) []byte {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return b
	}
	c, _ := json.Marshal(v)
	return c
}

// waitingDrafts are the waiting drafts of the same call, newest first: the tool's waiting drafts
// whose call is canonically the input.
func (l *Loop) waitingDrafts(ctx context.Context, name string, input []byte) []draftRow {
	rows, err := l.S.DB.QueryContext(ctx, `SELECT id, COALESCE(event,0), payload, call FROM drafts WHERE tool=? AND state='waiting' ORDER BY id DESC`, name)
	if err != nil {
		return nil
	}
	defer rows.Close()
	want := canonical(input)
	var out []draftRow
	for rows.Next() {
		var d draftRow
		var call []byte
		if rows.Scan(&d.id, &d.event, &d.payload, &call) == nil && bytes.Equal(canonical(call), want) {
			out = append(out, d)
		}
	}
	return out
}

func (l *Loop) matchingDraft(ctx context.Context, name string, input []byte) (draftRow, bool) {
	if ds := l.waitingDrafts(ctx, name, input); len(ds) > 0 {
		return ds[0], true
	}
	return draftRow{}, false
}

func (l *Loop) makeDraft(ctx context.Context, turn int64, id, name string, class tools.Class, input []byte) core.Part {
	payload, shown := []byte(input), string(input)
	at := l.now()
	// The repeat that is drafted again supersedes the earlier waiting draft of the same call:
	// closed unsettled, and its new state sent, as the release sends released (G202).
	// The same call is read as matchingDraft reads it: canonically, however the model spaced it.
	for _, d := range l.waitingDrafts(ctx, name, input) {
		if closedOne(l.S.DB.ExecContext(ctx, `UPDATE drafts SET state='superseded' WHERE id=? AND state='waiting'`, d.id)) {
			l.emit(ctx, "draft", map[string]any{"draft_id": d.id, "state": "superseded"}, turn)
		}
	}
	res, err := l.S.DB.ExecContext(ctx, `INSERT INTO drafts(turn, call_id, step, tool, call, payload, shown, state, shown_at) VALUES(?,?,?,?,?,?,?, 'waiting', ?)`,
		turn, id, step(name, input), name, input, payload, shown, at)
	if err != nil {
		return reading(at, id, 1, class, false, false, []byte("draft not recorded: "+err.Error()))
	}
	did, _ := res.LastInsertId()
	l.S.DB.ExecContext(ctx, `UPDATE calls SET state='drafted' WHERE turn=? AND call_id=?`, turn, id)
	l.countDraft(ctx, step(name, input))
	ev, _ := l.S.Emit(ctx, l.now(), "draft", map[string]any{"draft_id": did, "step": step(name, input), "shown": shown, "state": "waiting", "record": l.record(ctx, step(name, input))}, turn)
	l.S.DB.ExecContext(ctx, `UPDATE drafts SET event=? WHERE id=?`, ev, did)
	return reading(at, id, 0, class, false, false, []byte(fmt.Sprintf("drafted (draft %d): shown to the owner exactly as it would run; it waits for the owner's word", did)))
}

func (l *Loop) runDraft(ctx context.Context, turn int64, id, name string, class tools.Class, d draftRow) (core.Part, string) {
	rd, job := l.run(ctx, turn, id, name, class, d.payload)
	state := "ran"
	if f := strings.Fields(rd.Meta); len(f) > 1 && f[1] != "0" {
		state = "failed"
	}
	l.settleDraft(ctx, d.id, state, asDrafted, turn)
	return rd, job
}

// step names a call's step: the tool and its first argument (TP-07).
func step(name string, input []byte) string { return core.Step(name, input) }

func (l *Loop) record(ctx context.Context, st string) map[string]int {
	var a, c, t int
	l.S.DB.QueryRowContext(ctx, `SELECT as_drafted, changed, turned_down FROM standing WHERE step=?`, st).Scan(&a, &c, &t)
	return map[string]int{"as_drafted": a, "changed": c, "turned_down": t}
}
