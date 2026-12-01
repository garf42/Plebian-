package loop

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"plebian/server/core"
)

// Open loops and the owner's word on what the agent sent (TP-07, TP-02 step 2).

// resolve closes open loops a success or an answer closed, and adds the time each stayed
// open to its pool: wall time between the turn that opened it and the turn n that closed
// it. Redlines pool by their step; questions pool together. A loop the release closed,
// or a newer reading of the same failure replaced, adds nothing: it would measure the line
// it was held to, not a loop that resolved.
func (l *Loop) resolve(ctx context.Context, n int64, ids []int64) {
	var closedAt string
	l.S.DB.QueryRowContext(ctx, `SELECT at FROM turns WHERE id=?`, n).Scan(&closedAt)
	end, err := time.Parse(time.RFC3339Nano, closedAt)
	if err != nil {
		return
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
		var count int
		var longest time.Duration
		var v string
		tx.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, key).Scan(&v)
		fmt.Sscan(v, &count, &longest)
		count, longest = count+1, max(longest, end.Sub(start))
		tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, fmt.Sprintf("%d %d", count, int64(longest)))
		if err := tx.Commit(); err != nil {
			l.Log.Printf("loop %d: %v", id, err)
		}
	}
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
// longer than any question has, is released (closed at the newest sheet). A kept order is
// a loop only the owner closes. It runs only as a turn is taken, never while idle or in
// the sleep pass, so with no turns nothing is released (TP-T15).
func (l *Loop) release(ctx context.Context) {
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
		WHERE l.closed_turn IS NULL AND l.kind IN ('redline', 'question') ORDER BY l.id`)
	if err != nil {
		return
	}
	for rows.Next() {
		var o open
		if rows.Scan(&o.id, &o.kind, &o.st, &o.at) == nil {
			os = append(os, o)
		}
	}
	rows.Close()
	now := l.Clock.Now()
	for _, o := range os {
		at, err := time.Parse(time.RFC3339Nano, o.at)
		if err != nil || now.Sub(at) <= l.heldLine(ctx, o.kind, o.st) {
			continue
		}
		if !closedOne(l.S.DB.ExecContext(ctx, `UPDATE loops SET closed_turn=? WHERE id=? AND closed_turn IS NULL`, n, o.id)) {
			continue
		}
		if o.kind == "question" {
			l.emit(ctx, "question", map[string]any{"question_id": o.id, "state": "closed"}, n)
		}
	}
}

// ownerBefore is the first turn of the exchange the owner's last message opened (0 when
// the owner has written nothing yet): what the agent sent since then is what the owner's
// next message settles.
func (l *Loop) ownerBefore(ctx context.Context) int64 {
	var t int64
	// Messages are taken in the order received, so the newest taken one comes off the
	// primary key, past the few still waiting.
	l.S.DB.QueryRowContext(ctx, `SELECT turn FROM owner_messages WHERE turn IS NOT NULL ORDER BY id DESC LIMIT 1`).Scan(&t)
	return t
}

// redos settles what the agent sent since the owner's last message, once the agent's next
// move (the first sheet of the exchange the owner's message opened, turn n) shows a step
// being redone (TP-02 step 2, TP-07): when it calls a step with other arguments than the
// newest call of that step sent since turn since, that earlier call counts as failed: an
// outcome of kind redo, charged to its wording, which the budget controller's CUSUM reads
// with the other failures (TP-06). A drafted call so changed is a draft that failed; a run
// so redone loses its step's standing. A word-for-word repeat (a draft's approval, a
// retry) is no redo. A call written in a turn overheard words opened is left alone:
// correcting it is the recognizer's miss, never the window's (TP-06, TP-T7).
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
		if p == nil || redone[p] || p.overheard || bytes.Equal(canonical(p.input), canonical(c.Text)) {
			continue
		}
		redone[p] = true
		l.R.Charge(ctx, n, p.id, p.input, false, "redo")
		var state string
		l.S.DB.QueryRowContext(ctx, `SELECT state FROM calls WHERE turn=? AND call_id=?`, p.turn, p.id).Scan(&state)
		switch state {
		case "drafted":
			// Changed: the draft failed (TP-07), and its step's tally counts it.
			var did int64
			if l.S.DB.QueryRowContext(ctx, `SELECT id FROM drafts WHERE turn=? AND call_id=? AND state='waiting'`, p.turn, p.id).Scan(&did) == nil {
				l.S.DB.ExecContext(ctx, `UPDATE drafts SET state='failed', settled_turn=? WHERE id=?`, n, did)
				l.S.DB.ExecContext(ctx, `UPDATE standing SET changed=changed+1 WHERE step=?`, st)
				l.emit(ctx, "draft", map[string]any{"draft_id": did, "state": "failed"}, n)
			}
		case "held":
		default:
			l.lowerStanding(ctx, st) // a run the owner has redone (TP-03 standing)
		}
	}
}
