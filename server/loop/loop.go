// Package loop is n.loop: the turn (TP-02). The harness owns every control: it gathers
// the inbound, assembles the request, calls the model, seals the sheet before any call
// runs, and runs or drafts each call by the draft rule.
package loop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"plebian/server/assemble"
	"plebian/server/budget"
	"plebian/server/clock"
	"plebian/server/config"
	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/models"
	"plebian/server/recall"
	"plebian/server/store"
	"plebian/server/tools"
)

type Loop struct {
	S     *store.Store
	Clock clock.Clock
	P     core.Params
	// Tools is the owner band: every exchange carries it but the sweep's (G298).
	Tools *tools.Registry
	// Sweep is the weekly sweep's band: the owner band and the web reads (fetch, search).
	// Only an exchange a sweep inbound opened carries it (core.Swept); nil, that one
	// carries Tools too.
	Sweep   *tools.Registry
	Counter *models.Counter
	Secrets *config.Secrets
	Log     *log.Logger
	// Index indexes a sealed sheet (n.grammar): writer tags per part, and whether heard or
	// outside words opened its turn.
	Index func(ctx context.Context, n int64, sh core.Sheet, heardOpened bool) error
	// A keeps the strata and builds the spotlight (n.assemble); R settles outcomes (n.recall).
	A     *assemble.Assembler
	R     *recall.R
	Heard assemble.Heard
	// G holds the stand-in rows the loop writes as the grammar's outside writer (TP-03A).
	G *grammar.G
	// Sleep is the other nodes' part of the sleep pass (structure only, no uses); the pass
	// (SleepPass) runs between exchanges after SleepIdle without one, or every SleepTurns
	// turns if the loop never idles (TP-08).
	Sleep func(ctx context.Context) error
	// OwnClock names tools whose runs another part keeps the clock of, with an inbound of
	// its own (the sweep's `propose`, n.ops): this clock opens no turn for them.
	OwnClock map[string]bool
	// Budget moves each model's B as exchanges open (TP-06); without it B stays where the
	// budget table holds it.
	Budget *budget.Controller

	lastActive   time.Time
	sleptAt      int64
	lastN        int                      // the newest request's count, in its model's tokens
	exchangeFrom int64                    // the first turn of the newest exchange
	cuts         map[int64][]core.Part    // this exchange's readings filled to the line, by turn (TP-08)
	reports      map[string]models.Report // this exchange's newest usage report, by model (AG-02)

	wake     chan struct{}
	mu       sync.Mutex
	jobs     sync.WaitGroup // the job goroutines this loop started (Wait)
	tail     []core.Sheet   // sheets since the last merge, oldest first
	tailFrom int64
	busy     bool

	standInMu sync.Mutex // one stand-in writer at a time (standin.go)

	arrMu    sync.Mutex
	arr      chan struct{}   // closed at the next Wake (jobs.go)
	openedBy core.Opener     // the current exchange's opener, which its jobs keep
	ex       *tools.Registry // the current exchange's band (inBand)
	exFrom   int64           // the current exchange's first turn
	exOwner  []byte          // the owner's words that opened it, if an owner message did
	// exDoor is whether a door message opened the current exchange: what is fitted to how
	// and when the owner writes takes no sample from it (G300); everything that reads
	// meaning reads it as any owner message.
	exDoor bool

	endMu   sync.Mutex                // the exchange hook's waiters (door.go)
	waiters map[int64][]chan *Failure // by owner message row
}

func (l *Loop) Init(ctx context.Context) error {
	l.wake = make(chan struct{}, 1)
	if l.Log == nil {
		l.Log = log.Default()
	}
	if err := l.loadTail(ctx); err != nil {
		return err
	}
	if err := l.recoverInterrupted(ctx); err != nil {
		return err
	}
	if err := l.endInterrupted(ctx); err != nil {
		return err
	}
	return l.recoverJobs(ctx)
}

// Wake asks the loop to look for inbounds now; a call it is waiting on learns that
// something may have arrived (jobs.go).
func (l *Loop) Wake() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
	l.arrMu.Lock()
	if l.arr != nil {
		close(l.arr)
		l.arr = nil
	}
	l.arrMu.Unlock()
}

func (l *Loop) loadTail(ctx context.Context) error {
	from := l.S.Setting(ctx, "tail_from")
	fmt.Sscan(from, &l.tailFrom)
	rows, err := l.S.DB.QueryContext(ctx, `SELECT id FROM turns WHERE id >= ? ORDER BY id`, l.tailFrom)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	l.tail = nil
	for _, id := range ids {
		sh, err := l.S.Turn(ctx, id)
		if err != nil {
			return err
		}
		l.tail = append(l.tail, sh)
	}
	if len(ids) > 0 && l.tailFrom == 0 {
		l.tailFrom = ids[0]
	}
	return nil
}

// Run is the loop's main cycle.
func (l *Loop) Run(ctx context.Context) {
	for {
		next, err := l.step(ctx)
		if err != nil {
			l.Log.Printf("loop: %v", err)
		}
		if c := l.clockTick(ctx); !c.IsZero() && (next.IsZero() || c.Before(next)) {
			next = c
		}
		l.maybeSleep(ctx)
		var timer <-chan time.Time
		if !next.IsZero() {
			timer = l.Clock.After(next)
		} else if l.turnCount(ctx) > l.sleptAt {
			timer = l.Clock.After(l.lastActive.Add(l.P.SleepIdle))
		}
		select {
		case <-ctx.Done():
			return
		case <-l.wake:
		case <-timer:
		}
	}
}

func (l *Loop) turnCount(ctx context.Context) int64 {
	var n int64
	l.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(id),0) FROM turns`).Scan(&n)
	return n
}

// maybeSleep runs the sleep pass between exchanges once the loop has been idle
// SleepIdle, or after SleepTurns turns without one.
func (l *Loop) maybeSleep(ctx context.Context) {
	n := l.turnCount(ctx)
	if n == l.sleptAt {
		return
	}
	if l.lastActive.IsZero() {
		l.lastActive = l.Clock.Now()
	}
	idle := !l.Clock.Now().Before(l.lastActive.Add(l.P.SleepIdle))
	if idle || n-l.sleptAt >= int64(l.P.SleepTurns) {
		if err := l.SleepPass(ctx); err != nil {
			l.Log.Printf("sleep pass: %v", err)
		}
		l.sleptAt = n
	}
}

// SleepPass is the sleep pass (TP-08), structure only: the loop refits the owner's usual
// gap between messages, then the other nodes' parts (Sleep) run.
func (l *Loop) SleepPass(ctx context.Context) error {
	if err := l.refitGap(ctx); err != nil {
		return err
	}
	if l.Sleep == nil {
		return nil
	}
	return l.Sleep(ctx)
}

// Step runs one step now (tests drive the loop this way).
func (l *Loop) Step(ctx context.Context) error {
	l.clockTick(ctx)
	_, err := l.step(ctx)
	return err
}

// step opens one exchange if an inbound is ready; it returns when to look again (zero: at
// the next wake).
func (l *Loop) step(ctx context.Context) (time.Time, error) {
	// Waiting readings go first, the oldest first: the provider needs each call's result
	// in the very next request. After a restart a job's result that was already waiting
	// opens its turn ahead of an interrupted sheet's readings.
	if in, err := l.pendingInbound(ctx, "kind='readings'"); err != nil || in != nil {
		if err != nil {
			return time.Time{}, err
		}
		return l.again(ctx, nil, l.exchange(ctx, in.opener, in.parts, nil))
	}
	msgs, err := l.pendingOwner(ctx)
	if err != nil {
		return time.Time{}, err
	}
	// The phone's messages are gathered until a pause longer than the owner's usual gap
	// after the newest of them; a door message opens its exchange at once and alone, never
	// gathered with the phone's or another door's (G308). Messages open in the order they
	// arrived among those ready: a door message is ready at once, so it opens ahead of a
	// phone batch still in its pause (nothing the loop is doing yet), and a phone batch whose
	// pause has passed opens with only the messages that arrived before the oldest door
	// message waiting; those after it open after it. Whatever still waits once an exchange
	// is opened is looked at again at once (again), so a door message queued behind another
	// waits no pause of the phone's.
	var phone []ownerMsg
	var door *ownerMsg
	var last time.Time
	for i, m := range msgs {
		if m.door {
			if door == nil {
				door = &msgs[i]
			}
			continue
		}
		phone = append(phone, m)
		if m.recv.After(last) {
			last = m.recv
		}
	}
	var ready time.Time
	if len(phone) > 0 {
		ready = last.Add(l.usualGap(ctx))
	}
	gathered := len(phone) > 0 && !l.Clock.Now().Before(ready)
	if door != nil && (!gathered || door.id < phone[0].id) {
		ids := []int64{door.id}
		return l.again(ctx, ids, l.exchange(ctx, core.ByOwner, []core.Part{door.part()}, ids))
	}
	if gathered {
		var parts []core.Part
		var ids []int64
		for _, m := range phone {
			if door != nil && m.id > door.id {
				break
			}
			parts = append(parts, m.part())
			ids = append(ids, m.id)
		}
		return l.again(ctx, ids, l.exchange(ctx, core.ByOwner, parts, ids))
	}
	if len(phone) > 0 {
		return ready, nil
	}
	in, err := l.pendingInbound(ctx, "1=1")
	if err != nil || in == nil {
		return time.Time{}, err
	}
	return l.again(ctx, nil, l.exchange(ctx, in.opener, in.parts, nil))
}

// again is when the loop looks again after an exchange it opened, which ended with err: at
// once. A step opens one exchange and the wake holds one arrival, so whatever else queued
// while the loop was busy (a second inbound, a message behind a door's) has no wake of its
// own left and would wait for the next arrival. The one exception is an exchange that left
// its owner messages queued (a failure before its first sheet): those are asked again at
// the next wake, never in a circle with the model that just failed them.
func (l *Loop) again(ctx context.Context, ownerIDs []int64, err error) (time.Time, error) {
	if l.queued(ctx, ownerIDs) {
		return time.Time{}, err
	}
	return l.Clock.Now(), err
}

// queued reports whether any of these owner message rows is still untaken.
func (l *Loop) queued(ctx context.Context, rows []int64) bool {
	for _, id := range rows {
		var q bool
		l.S.DB.QueryRowContext(context.WithoutCancel(ctx), `SELECT turn IS NULL FROM owner_messages WHERE id=?`, id).Scan(&q)
		if q {
			return true
		}
	}
	return false
}

type ownerMsg struct {
	id           int64
	client, text string
	at           string
	recv         time.Time
	door         bool // its device is a door's (the doors table says so)
}

// part is the message as its exchange's inbound: the same part whichever way it came, so
// nothing about its device enters the sealed sheet.
func (m ownerMsg) part() core.Part {
	return core.Part{Kind: core.PartOwner, Writer: core.Owner, At: m.at, Meta: m.client, Text: []byte(m.text)}
}

func (l *Loop) pendingOwner(ctx context.Context) ([]ownerMsg, error) {
	rows, err := l.S.DB.QueryContext(ctx, `SELECT o.id, o.client_msg_id, o.text, o.sent_at, o.received_at, d.id IS NOT NULL
		FROM owner_messages o LEFT JOIN doors d ON d.id = o.device WHERE o.turn IS NULL ORDER BY o.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ownerMsg
	for rows.Next() {
		var m ownerMsg
		var recv string
		if err := rows.Scan(&m.id, &m.client, &m.text, &m.at, &recv, &m.door); err != nil {
			return nil, err
		}
		m.recv, _ = time.Parse(time.RFC3339Nano, recv)
		out = append(out, m)
	}
	return out, rows.Err()
}

type inbound struct {
	opener core.Opener
	parts  []core.Part
}

// pendingInbound takes the oldest queued inbound that isn't an owner message: landings,
// questions code raises, clock and order turns, job results.
func (l *Loop) pendingInbound(ctx context.Context, filter string) (*inbound, error) {
	var id int64
	var kind, body, at string
	err := l.S.DB.QueryRowContext(ctx, `SELECT id, kind, body, at FROM inbounds WHERE done=0 AND `+filter+` ORDER BY id LIMIT 1`).Scan(&id, &kind, &body, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err := l.S.DB.ExecContext(ctx, `UPDATE inbounds SET done=1 WHERE id=?`, id); err != nil {
		return nil, err
	}
	var in inbound
	switch kind {
	case "landing":
		in.opener = core.ByLanding
		in.parts = []core.Part{{Kind: core.PartLanding, Writer: core.Harness, At: at, Text: []byte(body)}}
	case "question":
		in.opener = core.ByQuestion
		in.parts = []core.Part{{Kind: core.PartQuestion, Writer: core.Harness, At: at, Text: []byte(body)}}
	case "clock":
		in.opener = core.ByClock
		in.parts = []core.Part{{Kind: core.PartClock, Writer: core.Harness, At: at, Text: []byte(body)}}
	case "sweep":
		// The weekly sweep's turn: a clock turn whose part says so, which picks the sweep's
		// band for it (inBand), live and in replay alike.
		in.opener = core.ByClock
		in.parts = []core.Part{{Kind: core.PartClock, Writer: core.Harness, At: at, Meta: core.SweepMeta, Text: []byte(body)}}
	case "readings":
		// Readings keep the opener of the exchange whose calls they answer, so the draft
		// rule sees what that exchange saw.
		in.opener = core.ByJob
		var r struct {
			Opener core.Opener `json:"opener"`
			Parts  []core.Part `json:"parts"`
		}
		if strings.HasPrefix(strings.TrimSpace(body), "[") {
			if err := json.Unmarshal([]byte(body), &in.parts); err != nil {
				return nil, err
			}
		} else {
			if err := json.Unmarshal([]byte(body), &r); err != nil {
				return nil, err
			}
			in.parts = r.Parts
			if r.Opener != "" {
				in.opener = r.Opener
			}
		}
	case "order":
		in.opener = core.ByOrder
		in.parts = []core.Part{{Kind: core.PartClock, Writer: core.Harness, At: at, Text: []byte(body)}}
	default:
		return nil, fmt.Errorf("unknown inbound kind %q", kind)
	}
	return &in, nil
}

// Enqueue adds an inbound for the loop (landings, questions code raises, clock turns, the
// sweep).
func (l *Loop) Enqueue(ctx context.Context, kind, body string) error {
	_, err := l.S.DB.ExecContext(ctx, `INSERT INTO inbounds(kind, body, at) VALUES(?,?,?)`, kind, body, l.now())
	l.Wake()
	return err
}

func (l *Loop) now() string { return l.Clock.Now().UTC().Format(time.RFC3339Nano) }

// usualGap is the owner's usual gap between messages as the sleep pass last refit it
// (refitGap), once that fit holds ColdStart samples; until then the cold start's prior. A
// fit of 0 (nothing follows the owner's messages) opens the turn at the next step. One
// settings row, so a pass reads the same page however much the owner has written (TP-08).
func (l *Loop) usualGap(ctx context.Context) time.Duration {
	var n int
	var d time.Duration
	fmt.Sscan(l.S.Setting(ctx, usualGapKey), &n, &d)
	if n < l.P.ColdStart {
		return l.P.UsualGap
	}
	return d
}

// usualGapKey is the settings row holding the sleep pass's fit of the usual gap: how many
// samples it read and their median, in nanoseconds.
const usualGapKey = "usual_gap"

// refitGap is the loop's part of the sleep pass (TP-08): the owner's usual gap between
// messages, the upper median of one sample per message taken at a turn: the gap to the
// owner's next message when that one came before the answer existed (gathered into the
// same turn, or received before that turn was sealed: the turn's at, the first sheet's,
// the earliest moment the owner could see any of the answer), else 0, since the owner had
// stopped. It reads every message, as the sleep pass may (it grows with the store and runs
// between exchanges, never on the reply path). It is fitted to how the owner writes, so it
// reads the phone's messages only: a door's message (its device a row of doors) is no
// sample and no follower (G300).
func (l *Loop) refitGap(ctx context.Context) error {
	rows, err := l.S.DB.QueryContext(ctx, `SELECT o.turn, o.received_at, t.at FROM owner_messages o LEFT JOIN turns t ON t.id = o.turn
		WHERE o.device NOT IN (SELECT id FROM doors) ORDER BY o.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type msg struct {
		turn           sql.NullInt64
		recv, answered time.Time
	}
	var gaps []time.Duration
	var prev *msg // the message before, when it is a sample
	for rows.Next() {
		var m msg
		var recv string
		var at sql.NullString
		if err := rows.Scan(&m.turn, &recv, &at); err != nil {
			return err
		}
		m.recv, _ = time.Parse(time.RFC3339Nano, recv)
		m.answered, _ = time.Parse(time.RFC3339Nano, at.String)
		if prev != nil {
			var gap time.Duration
			if !prev.recv.IsZero() && m.recv.After(prev.recv) && (m.turn == prev.turn || m.recv.Before(prev.answered)) {
				gap = m.recv.Sub(prev.recv)
			}
			gaps = append(gaps, gap)
		}
		prev = nil
		if m.turn.Valid && m.turn.Int64 > 0 { // turn 0: refused past the ceiling, answered by no turn
			prev = &m
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if prev != nil {
		gaps = append(gaps, 0) // the newest answered message: nothing followed it before its answer
	}
	var d time.Duration
	if len(gaps) > 0 {
		slices.Sort(gaps)
		d = gaps[len(gaps)/2]
	}
	return l.S.SetSetting(ctx, usualGapKey, fmt.Sprintf("%d %d", len(gaps), int64(d)))
}

// Routes reads the owner's ordered provider list from settings and secrets.
func (l *Loop) Routes(ctx context.Context) ([]models.Route, error) {
	var rs []models.Route
	if v := l.S.Setting(ctx, "routes"); v != "" {
		if err := json.Unmarshal([]byte(v), &rs); err != nil {
			return nil, err
		}
	}
	for i := range rs {
		rs[i].Provider.Key = l.Secrets.Get("provider:" + rs[i].Provider.ID)
	}
	return rs, nil
}

// budget is B for a model (TP-06), capped at its context limit.
func (l *Loop) budget(ctx context.Context, rt models.Route) int {
	b := l.P.BudgetStart
	var v int
	if err := l.S.DB.QueryRowContext(ctx, `SELECT b FROM budget WHERE model=?`, rt.Model.ID).Scan(&v); err == nil && v > 0 {
		b = v
	}
	// B never passes the context limit (AG-02), less the room the model's replies take, so
	// a request filled to B still leaves its reply that room.
	if lim := l.Counter.Usable(rt.Model); lim > 0 && b > lim {
		b = lim
	}
	return b
}

// window is the owner's usual time to answer the agent: the cold start's prior, the usual
// gap's one minute standing in for it (Parameter schedule, cold start), until TP-08's fit
// of the time to answer is built. It never reads the usual gap's fit, which learns 0 for an
// owner who never follows a message up: the stop window, the leads, the models' retry
// window and the feeds' pacing would vanish with it.
// shortcut: the prior for every owner; upgrade with the sleep pass's fit of the gap from an
// agent reply's turn to the owner's next message, past ColdStart samples.
func (l *Loop) window(context.Context) time.Duration { return l.P.UsualGap }

// Usual is the owner's usual time to answer, for feeds that pace themselves by it.
func (l *Loop) Usual(ctx context.Context) time.Duration { return l.window(ctx) }

func (l *Loop) emit(ctx context.Context, typ string, body any, turn int64) {
	if _, err := l.S.Emit(ctx, l.now(), typ, body, turn); err != nil {
		l.Log.Printf("emit %s: %v", typ, err)
	}
}

// recoverInterrupted runs once at start. If the newest sheet holds calls and no later
// sheet answers them, the server stopped between seal and reading: each such call is
// reported to the agent as interrupted (a reading) and never re-run on its own (AG-06).
func (l *Loop) recoverInterrupted(ctx context.Context) error {
	if len(l.tail) == 0 {
		return nil
	}
	last := l.tail[len(l.tail)-1]
	ids := callIDs(last.Parts)
	if len(ids) == 0 {
		return nil
	}
	var n int64
	l.S.DB.QueryRowContext(ctx, `SELECT MAX(id) FROM turns`).Scan(&n)
	var parts []core.Part
	for _, p := range last.Parts {
		if p.Kind != core.PartCall {
			continue
		}
		id, tool, _ := strings.Cut(p.Meta, " ")
		var state string
		l.S.DB.QueryRowContext(ctx, `SELECT state FROM calls WHERE turn=? AND call_id=?`, n, id).Scan(&state)
		if state == "done" || state == "failed" || state == "drafted" || state == "held" {
			continue // its reading was written; the reading turn below carries it
		}
		if j := l.jobOf(ctx, n, id); j != "" {
			// It became a job: the call is answered as it was, and the job itself is
			// reported by its id (recoverJobs).
			parts = append(parts, reading(l.now(), id, 0, l.Tools.ClassOf(tool, p.Text), false, false, jobStarted(j)))
			continue
		}
		l.S.DB.ExecContext(ctx, `INSERT INTO calls(turn, call_id, tool, class, state) VALUES(?,?,?,?, 'interrupted')
			ON CONFLICT(turn, call_id) DO UPDATE SET state='interrupted'`, n, id, tool, string(l.Tools.ClassOf(tool, p.Text)))
		l.emit(ctx, "step", map[string]any{"tool": tool, "summary": "interrupted", "state": "interrupted"}, n)
		parts = append(parts, core.Part{Kind: core.PartReading, Writer: core.Harness, At: l.now(), Meta: id + " -1 " + strings.ReplaceAll(string(l.Tools.ClassOf(tool, p.Text)), " ", "_") + " 0",
			Text: []byte("interrupted: the server stopped while this call was running; it was not re-run")})
	}
	if len(parts) == 0 {
		return nil
	}
	b, _ := json.Marshal(map[string]any{"opener": last.Opener, "parts": parts})
	_, err := l.S.DB.ExecContext(ctx, `INSERT INTO inbounds(kind, body, at) VALUES('readings', ?, ?)`, string(b), l.now())
	return err
}

func callIDs(parts []core.Part) []string {
	var out []string
	for _, p := range parts {
		if p.Kind == core.PartCall {
			id, _, _ := strings.Cut(p.Meta, " ")
			out = append(out, id)
		}
	}
	return out
}
