package loop

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"plebian/server/core"
	"plebian/server/tools"
)

// Jobs (AG-01, TP-02 step 11). A call still running when another inbound arrives (an
// owner message included) becomes a job with an id, and the loop takes the inbound; the
// call's reading in its own exchange says so. The job's result opens a later turn matched
// by that id, which keeps the opener of the turn that started the job, so the draft rule
// reads what that turn's opener allowed. A step with standing is a job from the moment it
// is announced, so its stop window never holds the loop. Jobs survive restarts: one still
// in its stop window waits out the rest of it; one the server stopped while it ran is
// reported, by its id, as interrupted and never re-run on its own (AG-06).

// mark is the newest owner message and inbound when an exchange opened: anything newer
// that is not yet taken arrived while the exchange ran.
type mark struct{ owner, inbound int64 }

func (l *Loop) markNow(ctx context.Context) mark {
	var m mark
	l.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(id),0) FROM owner_messages`).Scan(&m.owner)
	l.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(id),0) FROM inbounds`).Scan(&m.inbound)
	return m
}

// arrivedSince reports an inbound, not yet taken, that arrived after m.
func (l *Loop) arrivedSince(ctx context.Context, m mark) bool {
	var n int
	l.S.DB.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM owner_messages WHERE id > ? AND turn IS NULL) + (SELECT COUNT(*) FROM inbounds WHERE id > ? AND done=0)`,
		m.owner, m.inbound).Scan(&n)
	return n > 0
}

// arrival is closed at the next Wake: something may have arrived.
func (l *Loop) arrival() <-chan struct{} {
	l.arrMu.Lock()
	defer l.arrMu.Unlock()
	if l.arr == nil {
		l.arr = make(chan struct{})
	}
	return l.arr
}

// await waits for a run to end; it returns false once another inbound has arrived after
// since (the call's start) and before the run ended.
func (l *Loop) await(ctx context.Context, done <-chan tools.Result, since mark) (tools.Result, bool) {
	for {
		arr := l.arrival()
		select {
		case res := <-done:
			return res, true
		default:
		}
		if l.arrivedSince(ctx, since) {
			return tools.Result{}, false
		}
		select {
		case res := <-done:
			return res, true
		case <-arr:
		}
	}
}

// newJob records a job for a sealed call: its id, the call, and the opener of the
// exchange that started it.
func (l *Loop) newJob(ctx context.Context, turn int64, callID, state string, runsAt time.Time, event int64) string {
	// Jobs are numbered as they start and never removed: the next number is one past the
	// table's last row, read off its end however many jobs there have been (TP-08).
	var n int64
	l.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(rowid), 0) FROM jobs`).Scan(&n)
	id := fmt.Sprint(n + 1)
	var ra any
	if !runsAt.IsZero() {
		ra = runsAt.UTC().Format(time.RFC3339Nano)
	}
	l.S.Durable(ctx, `INSERT INTO jobs(id, turn, call_id, opener, state, runs_at, event) VALUES(?,?,?,?,?,?,?)`, id, turn, callID, string(l.openedBy), state, ra, event)
	l.S.Durable(ctx, `UPDATE calls SET state='job', job=? WHERE turn=? AND call_id=?`, id, turn, callID)
	return id
}

// jobPart is a job's result as it opens its turn: the call's reading under the job's id.
func jobPart(job, tool string, rd core.Part) core.Part {
	f := strings.Fields(rd.Meta) // <call id> <exit> <class> <outside> <heard>
	for len(f) < 5 {
		f = append(f, "-")
	}
	f[0] = job
	return core.Part{Kind: core.PartJob, Writer: core.Tool, At: rd.At, Meta: strings.Join(append(f[:5], tool), " "), Text: rd.Text}
}

// jobDone records a job's result and queues the turn it opens, in one transaction, so a
// restart finds either the job still running or its result waiting.
func (l *Loop) jobDone(ctx context.Context, job string, turn int64, id, name string, part core.Part, state string) {
	var opener string
	l.S.DB.QueryRowContext(ctx, `SELECT opener FROM jobs WHERE id=?`, job).Scan(&opener)
	b, _ := json.Marshal(map[string]any{"opener": opener, "parts": []core.Part{jobPart(job, name, part)}})
	var exit int
	if f := strings.Fields(part.Meta); len(f) > 1 {
		fmt.Sscan(f[1], &exit)
	}
	tx, err := l.S.DB.BeginTx(ctx, nil)
	if err != nil {
		l.Log.Printf("job %s: %v", job, err)
		return
	}
	tx.ExecContext(ctx, `UPDATE jobs SET state=?, exit_code=?, result=? WHERE id=?`, state, exit, part.Text, job)
	tx.ExecContext(ctx, `INSERT INTO inbounds(kind, body, at) VALUES('readings', ?, ?)`, string(b), l.now())
	if err := tx.Commit(); err != nil {
		l.Log.Printf("job %s: %v", job, err)
		return
	}
	if exit == 0 {
		l.ranStep(ctx, turn, core.Opener(opener), name, l.callInput(ctx, turn, id), part)
	}
	l.emit(ctx, "step", map[string]any{"tool": name, "summary": "job " + job + " " + state, "state": state}, turn)
	l.Wake()
}

// callInput is a sealed call's input, read from its sheet.
func (l *Loop) callInput(ctx context.Context, turn int64, id string) []byte {
	sh, err := l.S.Turn(ctx, turn)
	if err != nil {
		return nil
	}
	for _, p := range sh.Parts {
		if p.Kind == core.PartCall && strings.HasPrefix(p.Meta, id+" ") {
			return p.Text
		}
	}
	return nil
}

// goJob runs a job on its own goroutine, counted so Wait can wait for it.
func (l *Loop) goJob(f func()) {
	l.jobs.Add(1)
	go func() {
		defer l.jobs.Done()
		f()
	}()
}

// Wait returns once every job this loop started has ended: a call's job when the call
// returns and its result is recorded, a standing step's when it runs or its context ends
// (the row keeps the wait for a restart).
func (l *Loop) Wait() { l.jobs.Wait() }

// runJob runs a call the loop no longer waits for, then records its result.
func (l *Loop) runJob(ctx context.Context, job string, turn int64, id, name string, class tools.Class, input []byte, done <-chan tools.Result) {
	res := <-done
	rd := l.finish(ctx, turn, id, name, class, input, res)
	state := "done"
	if res.Exit != 0 {
		state = "failed"
	}
	l.jobDone(ctx, job, turn, id, name, rd, state)
}

// standingJob waits out a standing step's stop window, then runs it; an owner message
// in the window stops it (TP-07). The wait survives a restart: it is read back from the
// job's row.
func (l *Loop) standingJob(ctx context.Context, job string, turn int64, id, name string, class tools.Class, input []byte, runsAt time.Time, event int64) {
	for {
		arr := l.arrival()
		var wrote bool
		l.S.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM owner_messages WHERE event > ?)`, event).Scan(&wrote)
		if wrote {
			l.lowerStanding(ctx, step(name, input))
			l.S.DB.ExecContext(ctx, `UPDATE calls SET state='failed', exit_code=1 WHERE turn=? AND call_id=?`, turn, id)
			rd := reading(l.now(), id, 1, class, false, false, []byte(fmt.Sprintf("stopped: the owner wrote during the stop window (%s); it did not run", l.window(ctx))))
			l.jobDone(ctx, job, turn, id, name, rd, "stopped")
			return
		}
		if !l.Clock.Now().Before(runsAt) {
			break
		}
		select {
		case <-ctx.Done():
			return // the row keeps the wait; a restart resumes it
		case <-arr:
		case <-l.Clock.After(runsAt):
		}
	}
	t, ok := l.Tools.Get(name)
	if !ok {
		l.jobDone(ctx, job, turn, id, name, reading(l.now(), id, 127, class, false, false, []byte("no such tool: "+name)), "failed")
		return
	}
	// Write-ahead: the job is marked running durably before the call runs.
	l.S.Durable(ctx, `UPDATE jobs SET state='running' WHERE id=?`, job)
	l.S.Durable(ctx, `UPDATE calls SET state='running' WHERE turn=? AND call_id=?`, turn, id)
	l.emit(ctx, "step", map[string]any{"tool": name, "summary": summarize(input), "state": "running"}, turn)
	done := make(chan tools.Result, 1)
	go func() { done <- runTool(ctx, t, input) }()
	l.runJob(ctx, job, turn, id, name, class, input, done)
}

// recoverJobs runs once at start: a job the server stopped while it ran is reported as
// interrupted by its id and never re-run; a standing step still in its stop window waits
// out the rest of it.
func (l *Loop) recoverJobs(ctx context.Context) error {
	type row struct {
		id, callID, opener, state string
		turn, event               int64
		runsAt                    sql.NullString
	}
	rows, err := l.S.DB.QueryContext(ctx, `SELECT id, turn, call_id, opener, state, runs_at, COALESCE(event,0) FROM jobs WHERE state IN ('running','waiting') ORDER BY CAST(id AS INTEGER)`)
	if err != nil {
		return err
	}
	var js []row
	for rows.Next() {
		var r row
		rows.Scan(&r.id, &r.turn, &r.callID, &r.opener, &r.state, &r.runsAt, &r.event)
		js = append(js, r)
	}
	rows.Close()
	for _, j := range js {
		var name string
		l.S.DB.QueryRowContext(ctx, `SELECT tool FROM calls WHERE turn=? AND call_id=?`, j.turn, j.callID).Scan(&name)
		input := l.callInput(ctx, j.turn, j.callID)
		class := l.Tools.ClassOf(name, input)
		if j.state == "waiting" {
			runsAt, _ := time.Parse(time.RFC3339Nano, j.runsAt.String)
			l.goJob(func() { l.standingJob(ctx, j.id, j.turn, j.callID, name, class, input, runsAt, j.event) })
			continue
		}
		l.S.DB.ExecContext(ctx, `UPDATE calls SET state='interrupted' WHERE turn=? AND call_id=?`, j.turn, j.callID)
		l.emit(ctx, "step", map[string]any{"tool": name, "summary": "interrupted", "state": "interrupted"}, j.turn)
		rd := reading(l.now(), j.callID, -1, class, false, false, []byte("interrupted: the server stopped while this job was running; it was not re-run"))
		l.jobDone(ctx, j.id, j.turn, j.callID, name, rd, "interrupted")
	}
	return nil
}

// jobOf is the job a sealed call became, if it became one.
func (l *Loop) jobOf(ctx context.Context, turn int64, id string) string {
	var j string
	l.S.DB.QueryRowContext(ctx, `SELECT id FROM jobs WHERE turn=? AND call_id=?`, turn, id).Scan(&j)
	return j
}

// jobCall is the sealed call a job runs: its turn, its part and its tool.
func (l *Loop) jobCall(ctx context.Context, job string) (int64, core.Part, bool) {
	var turn int64
	var id string
	if l.S.DB.QueryRowContext(ctx, `SELECT turn, call_id FROM jobs WHERE id=?`, job).Scan(&turn, &id) != nil {
		return 0, core.Part{}, false
	}
	sh, err := l.S.Turn(ctx, turn)
	if err != nil {
		return 0, core.Part{}, false
	}
	for _, p := range sh.Parts {
		if p.Kind == core.PartCall && strings.HasPrefix(p.Meta, id+" ") {
			return turn, p, true
		}
	}
	return 0, core.Part{}, false
}
