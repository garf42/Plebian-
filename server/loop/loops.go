package loop

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"plebian/server/core"
)

// Open loops and the owner's word on what the agent sent (TP-07, TP-02 step 2).

// resolve closes open loops a success or an answer closed, and adds the time each stayed
// open to its pool: wall time between the turn that opened it and the turn n that closed
// it. Redlines pool by their step; questions pool together. A loop the release closed,
// or a newer reading of the same failure replaced, adds nothing: it would measure the line
// it was held to, not a loop that resolved. It returns how many it closed.
func (l *Loop) resolve(ctx context.Context, n int64, ids []int64) (closed int) {
	var closedAt string
	l.S.DB.QueryRowContext(ctx, `SELECT at FROM turns WHERE id=?`, n).Scan(&closedAt)
	end, err := time.Parse(time.RFC3339Nano, closedAt)
	if err != nil {
		return 0
	}
	for _, id := range ids {
		var kind, st, openedAt string
		if l.S.DB.QueryRowContext(ctx, `SELECT l.kind, l.step, t.at FROM loops l JOIN turns t ON t.id = l.opened_turn WHERE l.id=? AND l.closed_turn IS NULL`, id).Scan(&kind, &st, &openedAt) != nil {
			continue
		}
		start, err := time.Parse(time.RFC3339Nano, openedAt)
		if err != nil {
			continue
		}
		key := poolKey(kind, st)
		tx, err := l.S.DB.BeginTx(ctx, nil)
		if err != nil {
			continue
		}
		if !closedOne(tx.ExecContext(ctx, `UPDATE loops SET closed_turn=? WHERE id=? AND closed_turn IS NULL`, n, id)) {
			tx.Rollback()
			continue
		}
		// A question's open time is the owner's time to answer, fitted from the phone alone:
		// one a door message answered is closed, but no sample (G300).
		if kind != "question" || !l.exDoor {
			if err := heldSample(ctx, tx, key, end.Sub(start)); err != nil {
				tx.Rollback()
				continue
			}
		}
		if err := tx.Commit(); err != nil {
			l.Log.Printf("loop %d: %v", id, err)
			continue
		}
		closed++
	}
	return closed
}

// heldSample adds one loop's open time to its pool, in the transaction that closed it.
func heldSample(ctx context.Context, tx *sql.Tx, key string, d time.Duration) error {
	var count int
	var longest time.Duration
	var v string
	tx.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	fmt.Sscan(v, &count, &longest)
	count, longest = count+1, max(longest, d)
	_, err := tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, fmt.Sprintf("%d %d", count, int64(longest)))
	return err
}

// closedOne reports an update that closed a loop still open.
func closedOne(res sql.Result, err error) bool {
	if err != nil {
		return false
	}
	c, _ := res.RowsAffected()
	return c == 1
}

// poolKey names a pool of loops that stayed open: a redline's step, or every question.
func poolKey(kind, st string) string {
	if kind == "redline" {
		return "loop_held redline " + st
	}
	return "loop_held " + kind
}

// heldLine is how long a loop may stay open before it is released: the longest any loop
// of its pool has stayed open, once the pool has the cold start's samples; until then the
// prior, a loop held a day (Parameter schedule, cold start).
func (l *Loop) heldLine(ctx context.Context, kind, st string) time.Duration {
	var count int
	var longest time.Duration
	fmt.Sscan(l.S.Setting(ctx, poolKey(kind, st)), &count, &longest)
	if count < l.P.ColdStart {
		return l.P.LoopHeld
	}
	return longest
}

// openRedlines are the open redlines of a step.
func (l *Loop) openRedlines(ctx context.Context, st string) []int64 {
	rows, err := l.S.DB.QueryContext(ctx, `SELECT id FROM loops WHERE closed_turn IS NULL AND kind='redline' AND step=?`, st)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// release is TP-07's held-loop release, read as the outcome ledger settles each turn: a
// redline left open longer than any redline of its step has stayed open, or a question
// longer than any question has, is released (closed at the newest sheet). A draft is a
// question: one waiting since it was shown longer than any question has stayed open is
// released too, closed unsettled (state released): no outcome, no tally, and its bytes
// never run, since only a waiting draft runs. A kept order is a loop only the owner
// closes. It runs only as a turn is taken, never while idle or in the sleep pass, so with
// no turns nothing is released (TP-T15). asked is whether questions and drafts are read:
// in an exchange the owner opened they wait until the owner's reply has settled what it
// settles (exchange), while redlines, which no reply closes, are released at once. The
// drafts kept are those the owner's reply closed in this exchange, waiting only for the
// exchange's end to settle them.
func (l *Loop) release(ctx context.Context, asked bool, kept []int64) {
	n := l.tailFrom + int64(len(l.tail)) - 1
	if n < 1 {
		return
	}
	type open struct {
		id           int64
		kind, st, at string
	}
	var os []open
	rows, err := l.S.DB.QueryContext(ctx, `SELECT l.id, l.kind, l.step, t.at FROM loops l JOIN turns t ON t.id = l.opened_turn
		WHERE l.closed_turn IS NULL AND l.kind IN ('redline', 'question')
		UNION ALL SELECT id, 'draft', '', shown_at FROM drafts WHERE state='waiting'`)
	if err != nil {
		return
	}
	for rows.Next() {
		var o open
		if rows.Scan(&o.id, &o.kind, &o.st, &o.at) == nil && (asked || o.kind == "redline") {
			os = append(os, o)
		}
	}
	rows.Close()
	now := l.Clock.Now()
	for _, o := range os {
		pool := o.kind
		if pool == "draft" {
			pool = "question"
		}
		at, err := time.Parse(time.RFC3339Nano, o.at)
		if err != nil || now.Sub(at) <= l.heldLine(ctx, pool, o.st) || o.kind == "draft" && slices.Contains(kept, o.id) {
			continue
		}
		switch o.kind {
		case "draft":
			if closedOne(l.S.DB.ExecContext(ctx, `UPDATE drafts SET state='released' WHERE id=? AND state='waiting'`, o.id)) {
				l.emit(ctx, "draft", map[string]any{"draft_id": o.id, "state": "released"}, n)
			}
		case "question":
			if closedOne(l.S.DB.ExecContext(ctx, `UPDATE loops SET closed_turn=? WHERE id=? AND closed_turn IS NULL`, n, o.id)) {
				l.emit(ctx, "question", map[string]any{"question_id": o.id, "state": "closed"}, n)
			}
		default:
			l.S.DB.ExecContext(ctx, `UPDATE loops SET closed_turn=? WHERE id=? AND closed_turn IS NULL`, n, o.id)
		}
	}
}

// ownerBefore is the first turn of the exchange the owner's last message opened (0 when
// the owner has written nothing yet): what the agent sent since then is what the owner's
// next message settles.
func (l *Loop) ownerBefore(ctx context.Context) int64 {
	var t int64
	// The newest turn any owner message was taken at, off owner_messages(turn): a door
	// message opens ahead of a phone batch still in its pause (G308), so the order messages
	// are taken in is not the order they arrived in, and the newest row need not be the
	// newest taken.
	l.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(turn), 0) FROM owner_messages`).Scan(&t)
	return t
}

// redos settles what the agent sent since the owner's last message, once the agent's next
// move (the first sheet of the exchange the owner's message opened, turn n) shows a step
// being redone (TP-02 step 2, TP-07): when it calls a step with other arguments than the
// newest call of that step sent since turn since (a held repeat ran nothing, so when the
// newest is one, it is the call it was held against, word for word the same, whenever that
// call was sent: the hold's own record), that earlier call counts as failed: an
// outcome of kind redo, charged to its wording, which the budget controller's CUSUM reads
// with the other failures (TP-06). A drafted call so changed is a draft that failed,
// counted changed in its step's tally; a run so redone loses its step's standing. A
// word-for-word repeat (a draft's approval, a retry) is no redo. A call written in a turn
// overheard words opened gets no outcome and keeps its standing: correcting it is the
// recognizer's miss, never the window's (TP-06, TP-T7); a draft of it so changed is
// still settled and counted, since the owner's message settles a draft (TP-07).
func (l *Loop) redos(ctx context.Context, n, since int64, calls []core.Part) {
	if l.R == nil || len(calls) == 0 {
		return
	}
	type sent struct {
		turn      int64
		id, tool  string
		input     []byte
		overheard bool
	}
	rows, err := l.S.DB.QueryContext(ctx, `SELECT DISTINCT c.turn, t.heard_opened FROM calls c JOIN turns t ON t.id = c.turn
		WHERE c.turn >= ? AND c.turn < ? ORDER BY c.turn DESC`, since, l.exchangeFrom)
	if err != nil {
		return
	}
	type turnRow struct {
		turn  int64
		heard bool
	}
	var turns []turnRow
	for rows.Next() {
		var r turnRow
		if rows.Scan(&r.turn, &r.heard) == nil {
			turns = append(turns, r)
		}
	}
	rows.Close()
	newest := map[string]*sent{} // the newest call of each step since the owner's last message
	for _, tr := range turns {
		sh, err := l.S.Turn(ctx, tr.turn)
		if err != nil {
			continue
		}
		for i := len(sh.Parts) - 1; i >= 0; i-- {
			p := sh.Parts[i]
			if p.Kind != core.PartCall {
				continue
			}
			id, name, _ := strings.Cut(p.Meta, " ")
			if st := step(name, p.Text); newest[st] == nil {
				newest[st] = &sent{turn: tr.turn, id: id, tool: name, input: p.Text, overheard: tr.heard}
			}
		}
	}
	redone := map[*sent]bool{}
	for _, c := range calls {
		_, name, _ := strings.Cut(c.Meta, " ")
		st := step(name, c.Text)
		p := newest[st]
		if p == nil || redone[p] || !otherArgs(p.input, c.Text) {
			continue
		}
		redone[p] = true
		var state string
		var heldTurn sql.NullInt64
		var heldID sql.NullString
		l.S.DB.QueryRowContext(ctx, `SELECT state, held_turn, held_id FROM calls WHERE turn=? AND call_id=?`, p.turn, p.id).Scan(&state, &heldTurn, &heldID)
		if state == "held" {
			// A held repeat ran nothing: the redo is of the call it was held against.
			if !heldTurn.Valid {
				continue
			}
			p = &sent{turn: heldTurn.Int64, id: heldID.String, tool: p.tool, input: p.input}
			l.S.DB.QueryRowContext(ctx, `SELECT c.state, t.heard_opened FROM calls c JOIN turns t ON t.id = c.turn WHERE c.turn=? AND c.call_id=?`, p.turn, p.id).Scan(&state, &p.overheard)
		}
		if state == "drafted" {
			// Changed: the draft failed (TP-07), and its step's tally counts it. A draft no
			// longer waiting (the release closed it past its line, unsettled) is settled by
			// nothing after: the redo charges no outcome its tally does not count.
			var did int64
			if l.S.DB.QueryRowContext(ctx, `SELECT id FROM drafts WHERE turn=? AND call_id=? AND state='waiting'`, p.turn, p.id).Scan(&did) != nil ||
				!l.settleDraft(ctx, did, "failed", changedTo, n) {
				continue
			}
		}
		if p.overheard {
			continue
		}
		// A call is charged its redo once (calls.redone): one redone while its job ran is
		// reached again, from the repeat held against it, once the job has failed.
		if closedOne(l.S.DB.ExecContext(ctx, `UPDATE calls SET redone=1 WHERE turn=? AND call_id=? AND redone=0`, p.turn, p.id)) {
			l.R.Charge(ctx, n, p.id, p.input, false, "redo")
		}
		// Whatever the call's state (done, failed, interrupted), what decides k is whether
		// learn counted its reading (calls.taught).
		l.redoneLater(ctx, p.turn, p.id, st)
		if state != "drafted" && state != "held" {
			l.lowerStanding(ctx, st) // a run the owner has redone (TP-03 standing)
		}
	}
}

// asked is an open question, or a waiting draft (a draft is a question), as the owner's
// reply finds it: its id, the turn that opened it, and its words (a draft's call as the
// agent wrote it).
type asked struct {
	id, turn int64
	draft    bool
	text     []byte
}

// answered closes what the owner's reply answers by retracing it (TP-07; turn n is the
// first sheet of the exchange the reply opened). An open question closes when the reply
// retraces at least FollowedShare of its information, the share at which a success closes
// a failure, read in labels as covering reads it (a lone shared word is no retrace; never
// a slot class); a draft is a question too, read against its call as the agent wrote it.
// Only an owner message reaches here; a landing's turn closes nothing (TP-07 heard wake).
// Each question closes at turn n, adding the time it stayed open to the question pool
// (the held-loop release's line), before the release reads that line; the drafts closed
// are returned, kept from the release and settled by the exchange's moves, or as turned
// down at its end. A reply that retraces none of them and runs shorter than the median
// line, too short to retrace anything (the reading what followed takes of it, TP-04),
// returns the loops open as it arrived instead, for newestOpen once the release has run.
func (l *Loop) answered(ctx context.Context, n int64, reply []byte) (drafts []int64, short []asked) {
	if l.R == nil || len(bytes.TrimSpace(reply)) == 0 {
		return nil, nil
	}
	var open []asked
	if rows, err := l.S.DB.QueryContext(ctx, `SELECT id, opened_turn, text FROM loops WHERE closed_turn IS NULL AND kind='question'`); err == nil {
		for rows.Next() {
			var a asked
			if rows.Scan(&a.id, &a.turn, &a.text) == nil {
				open = append(open, a)
			}
		}
		rows.Close()
	}
	if rows, err := l.S.DB.QueryContext(ctx, `SELECT id, turn, call FROM drafts WHERE state='waiting'`); err == nil {
		for rows.Next() {
			a := asked{draft: true}
			if rows.Scan(&a.id, &a.turn, &a.text) == nil {
				open = append(open, a)
			}
		}
		rows.Close()
	}
	var closed []asked
	retraces := l.R.Retracer(ctx, reply)
	for _, a := range open {
		if retraces(a.text) >= l.P.FollowedShare {
			closed = append(closed, a)
		}
	}
	if len(closed) == 0 && len(strings.Fields(string(reply))) < l.P.MedianLineWords {
		return nil, open
	}
	return l.closeAsked(ctx, n, closed), nil
}

// settleLines settles the night's entry lines still held that the owner's words at turn n
// answer (TP-09, Plebian bindings): a line a message of this exchange quotes, whatever its
// age, and a line the words retrace as a reply retraces a question (TP-07: at least
// FollowedShare of its information, read in labels). A door message carries no quote, so
// it settles a line by retracing it; a phone's does either. Words retrace only what their
// sheet can cover (TP-01): the held lines of the entries laid fewer than SleepTurns turns
// before n and of the entries laid at the newest entry's turn however old, one range of
// the (turn) index whose lower end is the older of the span's start and the newest
// entry's turn (when the newest is older than the span, no line lies between them). A line held past both waits for a
// quote, and the read does not grow with the lines so held.
func (l *Loop) settleLines(ctx context.Context, n int64, rows []int64, reply []byte) {
	for _, id := range rows {
		l.S.DB.ExecContext(ctx, `UPDATE entry_lines SET settled_turn=? WHERE settled_turn IS NULL AND id=(SELECT json_extract(quote, '$.id') FROM owner_messages
			WHERE id=? AND quote != '' AND json_extract(quote, '$.kind')='line')`, n, id)
	}
	if l.R == nil || len(bytes.TrimSpace(reply)) == 0 {
		return
	}
	type line struct{ id, text string }
	var held []line
	if rs, err := l.S.DB.QueryContext(ctx, `SELECT id, text FROM entry_lines
		WHERE turn >= MIN(?, (SELECT MAX(turn) FROM entry_lines WHERE turn < ?)) AND turn < ? AND settled_turn IS NULL`, n-int64(l.P.SleepTurns)+1, n, n); err == nil {
		for rs.Next() {
			var h line
			if rs.Scan(&h.id, &h.text) == nil {
				held = append(held, h)
			}
		}
		rs.Close()
	}
	retraces := l.R.Retracer(ctx, reply)
	for _, h := range held {
		if retraces([]byte(h.text)) >= l.P.FollowedShare {
			l.S.DB.ExecContext(ctx, `UPDATE entry_lines SET settled_turn=? WHERE id=? AND settled_turn IS NULL`, n, h.id)
		}
	}
}

// newestOpen closes what a reply too short to retrace anything answers: the newest of the
// loops open as it arrived (answered's short), every question and draft the newest sheet
// holding any of them showed. The exchange's release has run first, so an unrelated short
// reply turns down no draft, and answers no question, the owner was no longer holding
// (D48): questions and drafts are released on one line, the question pool's, and the
// newest is the youngest, so when the newest was released every older one was too, and
// closing it again closes nothing (closeAsked; a draft no longer waiting settles nothing).
// A draft the agent's next move already ran as drafted or changed is still the newest one
// the reply answered, so an approval answers no older question. The questions still open
// close at turn n, the reply's; the drafts are returned, as answered returns them, and
// only a draft still waiting at the exchange's end is turned down.
func (l *Loop) newestOpen(ctx context.Context, n int64, short []asked) []int64 {
	var newest int64
	for _, a := range short {
		newest = max(newest, a.turn)
	}
	var closed []asked
	for _, a := range short {
		if a.turn == newest {
			closed = append(closed, a)
		}
	}
	return l.closeAsked(ctx, n, closed)
}

// closeAsked closes the questions the reply at turn n answered, and returns the drafts. A
// question the release has already closed is not closed again: resolve finds it closed,
// adds no sample to the question pool, and no second closed item is emitted (D66).
func (l *Loop) closeAsked(ctx context.Context, n int64, closed []asked) []int64 {
	var drafts []int64
	for _, a := range closed {
		if a.draft {
			drafts = append(drafts, a.id)
			continue
		}
		if l.resolve(ctx, n, []int64{a.id}) > 0 {
			l.emit(ctx, "question", map[string]any{"question_id": a.id, "state": "closed"}, n)
		}
	}
	return drafts
}

// turnedDown settles, as the exchange ends, each draft the owner's reply closed that the
// agent's moves neither ran as drafted nor changed: turned down, a failure (TP-07),
// counted in its step's tally and charged to the call's wording; a draft written in a
// turn overheard words opened gets no outcome (TP-06, TP-T7), as its redo gets none.
func (l *Loop) turnedDown(ctx context.Context, n int64, drafts []int64) {
	for _, id := range drafts {
		if !l.settleDraft(ctx, id, "declined", turnedDown, n) || l.R == nil {
			continue
		}
		var callID string
		var call []byte
		var heard bool
		if l.S.DB.QueryRowContext(ctx, `SELECT d.call_id, d.call, COALESCE(t.heard_opened, 0) FROM drafts d LEFT JOIN turns t ON t.id = d.turn WHERE d.id=?`, id).Scan(&callID, &call, &heard) != nil || heard {
			continue
		}
		l.R.Charge(ctx, n, callID, call, false, "draft")
	}
}
