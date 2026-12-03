package loop

import (
	"bytes"
	"context"
	"strings"

	"plebian/server/core"
	"plebian/server/grammar"
)

// settled is a reading the outcome ledger settled: its call (turn, id, step, input as
// written), its signals and whether they failed it.
type settled struct {
	turn     int64
	id, step string
	input    []byte
	sigs     []string
	failed   bool
}

// signals are what a reading says about its call (TP-07 tool results): its exit code when
// it is not 0, and each of its own words, distinct and lowercased as grammar.Words reads a
// text's words. A reading a sub-agent read (TP-02 step 11) is the harness's framing around
// the sub-agent's notes, which count as the agent's words; its own words are the raw
// output the harness kept of each command run (sub_readings), so those are read instead.
func (l *Loop) signals(ctx context.Context, callTurn int64, id, exit string, text []byte) []string {
	var out []string
	if exit != "0" {
		out = append(out, "exit "+exit)
	}
	rows, err := l.S.DB.QueryContext(ctx, `SELECT blob FROM sub_readings WHERE turn=? AND call_id=? ORDER BY seq`, callTurn, id)
	if err == nil {
		var shas []string
		for rows.Next() {
			var sha string
			if rows.Scan(&sha) == nil {
				shas = append(shas, sha)
			}
		}
		rows.Close()
		if len(shas) > 0 {
			text = nil
			for _, sha := range shas {
				if b, err := l.S.Blobs.Get(ctx, sha); err == nil {
					text = append(append(text, b...), '\n')
				}
			}
		}
	}
	return append(out, grammar.Words(text)...)
}

// fails reads a reading's signals the way its step has learned (TP-07): a signal counts as
// failure for a step once it has come before that step being redone more often than not,
// by the clock's rule of succession, (k+1)/(n+2) > ½. Until the step has ColdStart readings
// of its own carrying the signal, the signal's count across all steps stands in (the cold
// start's prior); until that count has ColdStart, nothing has been taught, and an exit
// status other than 0 is failure, as POSIX defines exit status, while a reading's words
// fail nothing.
func (l *Loop) fails(ctx context.Context, st string, sigs []string) bool {
	for _, g := range sigs {
		if l.learned(ctx, st, g) {
			return true
		}
	}
	return false
}

func (l *Loop) learned(ctx context.Context, st, g string) bool {
	for _, s := range []string{st, ""} {
		var n, k int
		l.S.DB.QueryRowContext(ctx, `SELECT n, k FROM signals WHERE step=? AND signal=?`, s, g).Scan(&n, &k)
		if n >= l.P.ColdStart {
			return 2*(k+1) > n+2
		}
	}
	return strings.HasPrefix(g, "exit ")
}

// learn counts each settled reading's signals (n), for the step and across all steps (the
// empty step), once the agent's move that read it is known, so a move made with heard rows
// in view (its caller's check) counts nothing. What it counts as having come before its
// step being redone (k) is TP-07's redo alone, the one the owner's message leads the agent
// to (redos, then redoneLater): the agent's own next calls of the step, a grep of other
// words after a grep, are the agent working, not the step being redone. The reading's call
// records that its signals were counted (calls.taught 1) in the transaction that counts
// them, so a reading is counted once.
func (l *Loop) learn(ctx context.Context, read []settled) {
	if len(read) == 0 {
		return
	}
	tx, err := l.S.DB.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	for _, r := range read {
		res, err := tx.ExecContext(ctx, `UPDATE calls SET taught=1 WHERE turn=? AND call_id=? AND taught=0`, r.turn, r.id)
		if err != nil {
			l.Log.Printf("signals: %v", err)
			return
		}
		if !closedOne(res, nil) {
			continue
		}
		for _, g := range r.sigs {
			for _, s := range []string{r.step, ""} {
				if _, err := tx.ExecContext(ctx, `INSERT INTO signals(step, signal, n, k) VALUES(?, ?, 1, 0)
					ON CONFLICT(step, signal) DO UPDATE SET n=n+1`, s, g); err != nil {
					l.Log.Printf("signals: %v", err)
					return
				}
			}
		}
	}
	if err := tx.Commit(); err != nil {
		l.Log.Printf("signals: %v", err)
	}
}

// redoneLater is TP-07's redo read for signals: the call redone in the agent's next move
// after the owner's (the newest of its step the agent sent since the owner's last message,
// or the call a held newest repeat was held against) had
// its reading come before its step being redone, so its signals' k counts it. Only a
// reading learn counted is credited, and once: its call's record moves from counted to
// credited (calls.taught 1 to 2) in the transaction that adds to k, so k counts readings n
// counted and never passes n; a reading learn did not count (read in a move made with
// heard rows in view, or in none) adds nothing. The reading is the job's result for a call
// that became a job, else the next sheet's.
func (l *Loop) redoneLater(ctx context.Context, callTurn int64, id, st string) {
	var exit string
	var text []byte
	if l.S.DB.QueryRowContext(ctx, `SELECT exit_code, result FROM jobs WHERE turn=? AND call_id=? AND result IS NOT NULL`, callTurn, id).Scan(&exit, &text) != nil {
		sh, err := l.S.Turn(ctx, callTurn+1)
		if err != nil {
			return
		}
		for _, p := range sh.Parts {
			if f := strings.Fields(p.Meta); p.Kind == core.PartReading && len(f) > 1 && f[0] == id {
				exit, text = f[1], p.Text
			}
		}
		if exit == "" {
			return
		}
	}
	sigs := l.signals(ctx, callTurn, id, exit, text)
	tx, err := l.S.DB.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE calls SET taught=2 WHERE turn=? AND call_id=? AND taught=1`, callTurn, id)
	if err != nil {
		l.Log.Printf("signals: %v", err)
	}
	if !closedOne(res, err) {
		return
	}
	for _, g := range sigs {
		for _, s := range []string{st, ""} {
			if _, err := tx.ExecContext(ctx, `UPDATE signals SET k=k+1 WHERE step=? AND signal=?`, s, g); err != nil {
				l.Log.Printf("signals: %v", err)
				return
			}
		}
	}
	if err := tx.Commit(); err != nil {
		l.Log.Printf("signals: %v", err)
	}
}

// otherArgs reports a call written with other arguments than an earlier one of its step,
// read canonically, so key order and spacing are the same arguments: a redo; a
// word-for-word repeat is none (TP-07).
func otherArgs(earlier, later []byte) bool { return !bytes.Equal(canonical(earlier), canonical(later)) }
