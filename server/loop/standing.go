package loop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"plebian/server/core"
	"plebian/server/tools"
)

// Grant gives a step standing. No surface reaches it (G299: with no outside-class tool
// registered, standing acts on nothing); no tool the agent holds calls it (TP-T9). The grant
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

// ReleasePulled settles released every waiting draft whose tool is not in the owner's band:
// a draft runs only from an exchange an owner message opened (runOrDraft), which carries
// that band, so a draft of any other tool (a store from before a tool left the server, or
// one left the owner's band for the sweep's, as fetch and search did) could never run
// (G306). Such a draft is closed
// unsettled, as the held-loop release closes one (no outcome, no tally), and its bytes
// never run. A second call finds none.
func (l *Loop) ReleasePulled(ctx context.Context) error {
	rows, err := l.S.DB.QueryContext(ctx, `SELECT id, tool FROM drafts WHERE state='waiting' ORDER BY id`)
	if err != nil {
		return err
	}
	var pulled []int64
	for rows.Next() {
		var id int64
		var tool string
		if err := rows.Scan(&id, &tool); err != nil {
			rows.Close()
			return err
		}
		if _, ok := l.Tools.Get(tool); ok {
			continue
		}
		pulled = append(pulled, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range pulled {
		if closedOne(l.S.DB.ExecContext(ctx, `UPDATE drafts SET state='released' WHERE id=? AND state='waiting'`, id)) {
			l.emit(ctx, "draft", map[string]any{"draft_id": id, "state": "released"}, 0)
		}
	}
	return nil
}
