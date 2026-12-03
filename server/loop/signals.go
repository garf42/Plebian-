package loop

import (
	"bytes"
	"context"
	"strings"

	"plebian/server/core"
	"plebian/server/grammar"
)

// settled is a reading the outcome ledger settled: its call (id, step, input as written),
// its signals and whether they failed it.
type settled struct {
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

// learn counts each settled reading's signals once the agent's next move, the calls the
// model wrote having read it, is known: n for every signal, k when that move redoes the
// step (a call of the same step with other arguments, as an owner-side redo is read), for
// the step and across all steps (the empty step).
func (l *Loop) learn(ctx context.Context, read []settled, calls []core.Part) {
	if len(read) == 0 {
		return
	}
	tx, err := l.S.DB.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	for _, r := range read {
		k := 0
		for _, c := range calls {
			if _, name, _ := strings.Cut(c.Meta, " "); step(name, c.Text) == r.step && otherArgs(r.input, c.Text) {
				k = 1
				break
			}
		}
		for _, g := range r.sigs {
			for _, s := range []string{r.step, ""} {
				if _, err := tx.ExecContext(ctx, `INSERT INTO signals(step, signal, n, k) VALUES(?, ?, 1, ?)
					ON CONFLICT(step, signal) DO UPDATE SET n=n+1, k=k+excluded.k`, s, g, k); err != nil {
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

// redoneLater is the owner-side redo read for signals: the newest call of a step the
// agent sent since the owner's last message, redone in the agent's next move after the
// owner's, had its reading come before its step being redone, so its signals' k counts it
// (learn counted their n when the agent's move after the reading made no redo). The
// reading is the job's result for a call that became a job, else the next sheet's. k never
// passes n: a reading learn did not count (a move made with heard rows in view) adds none.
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
	for _, g := range l.signals(ctx, callTurn, id, exit, text) {
		for _, s := range []string{st, ""} {
			l.S.DB.ExecContext(ctx, `UPDATE signals SET k=k+1 WHERE step=? AND signal=? AND k < n`, s, g)
		}
	}
}

// otherArgs reports a call written with other arguments than an earlier one of its step,
// read canonically, so key order and spacing are the same arguments: a redo; a
// word-for-word repeat is none (TP-07).
func otherArgs(earlier, later []byte) bool { return !bytes.Equal(canonical(earlier), canonical(later)) }
