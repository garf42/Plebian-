package loop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"plebian/server/core"
	"plebian/server/tools"
)

// Grant gives a step standing. It is reached only from a signed admin action (This week,
// behind the owner's fingerprint); no tool the agent holds calls it (TP-T9). The grant
// records the step's record τ at the moment, the line its standing holds above.
func (l *Loop) Grant(ctx context.Context, step, grantID string) error {
	step = strings.TrimSpace(step)
	if step == "" {
		return errors.New("grant needs a step")
	}
	tau := 0.5
	if l.R != nil {
		tau = l.R.Trust(ctx, []byte(step))
	}
	_, err := l.S.DB.ExecContext(ctx, `INSERT INTO standing(step, has_standing, granted_tau, grant_id) VALUES(?, 1, ?, ?)
		ON CONFLICT(step) DO UPDATE SET has_standing=1, granted_tau=excluded.granted_tau, grant_id=excluded.grant_id`, step, tau, grantID)
	if err == nil {
		l.emit(ctx, "step", map[string]any{"tool": step, "summary": "standing granted", "state": "done"}, 0)
	}
	return err
}

// lowerStanding takes standing back: a run the owner stopped or had redone, a failure.
func (l *Loop) lowerStanding(ctx context.Context, step string) {
	l.S.DB.ExecContext(ctx, `UPDATE standing SET has_standing=0 WHERE step=?`, step)
}

// hasStandingFor reports standing for a call's step, held while the step's record stays
// at or above where it was granted.
func (l *Loop) hasStandingFor(ctx context.Context, name string, input []byte) bool {
	st := step(name, input)
	var has int
	var granted float64
	if l.S.DB.QueryRowContext(ctx, `SELECT has_standing, COALESCE(granted_tau, 0) FROM standing WHERE step=?`, st).Scan(&has, &granted) != nil || has != 1 {
		return false
	}
	if l.R != nil && l.R.Trust(ctx, []byte(st)) < granted {
		l.lowerStanding(ctx, st)
		return false
	}
	return true
}

// standingRun announces a step with standing; it runs as a job after a stop window as
// long as the owner's usual time to answer the agent, and an owner message in the window
// stops it. The exchange goes on meanwhile: the window never holds the loop (jobs.go).
func (l *Loop) standingRun(ctx context.Context, turn int64, id, name string, class tools.Class, input []byte) core.Part {
	runsAt := l.Clock.Now().Add(l.window(ctx))
	when := runsAt.UTC().Format(time.RFC3339)
	ev, _ := l.S.Emit(ctx, l.now(), "step", map[string]any{"tool": name, "summary": "runs at " + when + ": " + summarize(input), "state": "announced"}, turn)
	j := l.newJob(ctx, turn, id, "waiting", runsAt, ev)
	l.goJob(func() { l.standingJob(ctx, j, turn, id, name, class, input, runsAt, ev) })
	return reading(l.now(), id, 0, class, false, false, []byte(fmt.Sprintf("announced: runs at %s unless the owner writes before then; job %s: its result opens a later turn", when, j)))
}

// HeldDraft records requests the browser holds as one draft. Its call is
// `browser_send {"held": <id>}`: the agent repeating that call in an exchange the
// owner's word opened after the draft was shown releases exactly what is held.
func (l *Loop) HeldDraft(ctx context.Context, shown string) (int64, error) {
	var turn int64
	l.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(id),0) FROM turns`).Scan(&turn)
	res, err := l.S.DB.ExecContext(ctx, `INSERT INTO drafts(turn, call_id, step, tool, call, payload, shown, state, shown_at) VALUES(?, '', 'browser_send', 'browser_send', '{}', '{}', ?, 'waiting', ?)`,
		turn, shown, l.now())
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	call := fmt.Sprintf(`{"held":%d}`, id)
	l.S.DB.ExecContext(ctx, `UPDATE drafts SET call=?, payload=? WHERE id=?`, call, call, id)
	l.countDraft(ctx, "browser_send")
	ev, _ := l.S.Emit(ctx, l.now(), "draft", map[string]any{"draft_id": id, "step": "browser_send", "shown": shown, "state": "waiting", "record": l.record(ctx, "browser_send")}, turn)
	l.S.DB.ExecContext(ctx, `UPDATE drafts SET event=? WHERE id=?`, ev, id)
	return id, nil
}

// unheld is called with drafts that have just left waiting: for each that carried
// browser_send {"held": n}, once no waiting draft carries n (a repeat drafted again does,
// so it is called after that repeat is recorded), Unheld drops what the browser holds
// for n, so the browser can close (G011).
func (l *Loop) unheld(ctx context.Context, ids ...int64) {
	if l.Unheld == nil {
		return
	}
	heldOf := func(call []byte) int64 {
		var x struct{ Held int64 }
		json.Unmarshal(call, &x)
		return x.Held
	}
	waiting := map[int64]bool{}
	if rows, err := l.S.DB.QueryContext(ctx, `SELECT call FROM drafts WHERE tool='browser_send' AND state='waiting'`); err == nil {
		for rows.Next() {
			var call []byte
			if rows.Scan(&call) == nil {
				waiting[heldOf(call)] = true
			}
		}
		rows.Close()
	}
	for _, id := range ids {
		var call []byte
		if l.S.DB.QueryRowContext(ctx, `SELECT call FROM drafts WHERE id=? AND tool='browser_send' AND state!='waiting'`, id).Scan(&call) != nil {
			continue
		}
		if n := heldOf(call); n != 0 && !waiting[n] {
			l.Unheld(ctx, n)
		}
	}
}
