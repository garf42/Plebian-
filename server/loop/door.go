package loop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"plebian/server/store"
)

// The door's half of an exchange (AG-10, n.door → n.loop). A door message is an owner
// message whose device is a door (store.IsDoor): it is written as the phone's are
// (store.OwnerMessage), taken by step as an exchange of its own at once, and from there
// runs the one exchange every owner message runs. What follows is only how a caller
// waits on that exchange and reads what it came to.

// Exchange is what the exchange an owner message opened came to: its first and last
// sealed turns (0 while none is sealed), the agent's messages of that exchange in order,
// and Failed, the failed step the app shows when it did not end done.
type Exchange struct {
	From, To int64
	Messages []string
	Failed   *Failure
}

// Failure is the failed step the app shows for an exchange that did not end done (the
// model down past the retry window, refused past the ceiling): the step event's own words.
// Its fields are in the order its event body has always been written (a map's, sorted).
type Failure struct {
	State   string `json:"state"`
	Summary string `json:"summary"`
	Tool    string `json:"tool"`
}

func modelFailed(err error) *Failure {
	return &Failure{Tool: "model", Summary: err.Error(), State: "failed"}
}

// DoorMessage receives text through door as an owner message and returns its row. The
// same text while the exchange it opened is still queued or running is that row, never
// a second one (G295); once that exchange has ended, the same text is a new message. Its
// client_msg_id is generated here, never the caller's request id. A door revoked since
// the caller's bearer was checked writes nothing: the store refuses its row (migration 21).
// It does not wake the loop: Await does, once the caller waits.
func (l *Loop) DoorMessage(ctx context.Context, door, text string) (int64, error) {
	if !l.S.IsDoor(ctx, door) {
		return 0, errors.New("not a door")
	}
	l.endMu.Lock()
	defer l.endMu.Unlock()
	var id int64
	err := l.S.DB.QueryRowContext(ctx, `SELECT id FROM owner_messages WHERE device=? AND text=? AND ended IS NULL ORDER BY id DESC LIMIT 1`, door, text).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	now := l.now()
	id, _, err = l.S.OwnerMessage(ctx, door, store.NewID(), text, "", nil, now, now)
	return id, err
}

// Await waits for the exchange the owner message row opened to end and reports it. A row
// whose exchange has ended reports it at once, from the store (its sheets and its message
// events stand in the thread, across restarts). A caller that goes (ctx done) ends only its
// own wait: the exchange runs on the loop's own context and is never cut. An exchange that
// fails before its first sheet leaves its messages queued, as a phone's are, to be asked
// again; the waiter is told of that failure.
func (l *Loop) Await(ctx context.Context, row int64) (Exchange, error) {
	ch := make(chan *Failure, 1)
	l.endMu.Lock()
	ex, ended, err := l.exchangeOf(ctx, row)
	if err != nil || ended {
		l.endMu.Unlock()
		return ex, err
	}
	if l.waiters == nil {
		l.waiters = map[int64][]chan *Failure{}
	}
	l.waiters[row] = append(l.waiters[row], ch)
	l.endMu.Unlock()
	defer l.unwait(row, ch)
	l.Wake()
	select {
	case f := <-ch:
		ex, _, err := l.exchangeOf(context.WithoutCancel(ctx), row)
		if f != nil {
			ex.Failed = f
		}
		return ex, err
	case <-ctx.Done():
		return Exchange{}, ctx.Err()
	}
}

func (l *Loop) unwait(row int64, ch chan *Failure) {
	l.endMu.Lock()
	defer l.endMu.Unlock()
	ws := l.waiters[row]
	for i, w := range ws {
		if w == ch {
			ws = append(ws[:i], ws[i+1:]...)
			break
		}
	}
	if len(ws) == 0 {
		delete(l.waiters, row)
	} else {
		l.waiters[row] = ws
	}
}

// exchangeOf reads what row's exchange has come to from the store: whether it has ended
// and, if it has, its turns and the agent's messages of them (agent message events are
// written by the exchange alone, and exchanges run one at a time, so those of its turns are
// its own). A row refused past the ceiling (turn 0) ended failed.
func (l *Loop) exchangeOf(ctx context.Context, row int64) (Exchange, bool, error) {
	var turn, ended sql.NullInt64
	if err := l.S.DB.QueryRowContext(ctx, `SELECT turn, ended FROM owner_messages WHERE id=?`, row).Scan(&turn, &ended); err != nil {
		return Exchange{}, false, err
	}
	ex := Exchange{From: turn.Int64}
	if turn.Valid && turn.Int64 == 0 {
		return Exchange{Failed: modelFailed(errCeiling)}, true, nil
	}
	if !turn.Valid {
		return ex, false, nil
	}
	ex.To = ex.From
	if ended.Valid {
		ex.To = ended.Int64
	}
	rows, err := l.S.DB.QueryContext(ctx, `SELECT body FROM events WHERE type='message' AND turn BETWEEN ? AND ? ORDER BY id`, ex.From, ex.To)
	if err != nil {
		return ex, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var b string
		var m struct{ From, Text string }
		if rows.Scan(&b) == nil && json.Unmarshal([]byte(b), &m) == nil && m.From == "agent" {
			ex.Messages = append(ex.Messages, m.Text)
		}
	}
	return ex, ended.Valid, rows.Err()
}

// ended is the exchange hook, run as every exchange owner messages opened returns: the rows
// it took end at its last sealed turn (exchanges run one at a time and only an exchange
// seals, so that is the newest), 0 for rows refused past the ceiling; rows a failure left
// untaken stay queued. Then each waiter on those rows is told, with the failure if the
// exchange did not end done: the failed step the exchange emitted, or, for a failure that
// emitted none (no model configured, a store error), that failure emitted here as the
// model's failed step, so what a waiter is told is always a step the app shows. A stop
// (ctx done) emits nothing: the exchange is cut, not failed. Messages open in arrival
// order, so one queued behind rows a failure left untaken is not asked until they are:
// its waiter is told of that failure too, and its row stays queued with theirs.
func (l *Loop) ended(ctx context.Context, rows []int64, err error, failed *Failure) {
	if len(rows) == 0 {
		return
	}
	stopped := ctx.Err() != nil
	ctx = context.WithoutCancel(ctx)
	if err != nil && failed == nil {
		failed = modelFailed(err)
		if !stopped {
			l.emit(ctx, "step", failed, 0)
		}
	}
	for _, id := range rows {
		if _, e := l.S.DB.ExecContext(ctx, `UPDATE owner_messages SET ended=CASE WHEN turn=0 THEN 0 ELSE (SELECT MAX(id) FROM turns) END
			WHERE id=? AND turn IS NOT NULL AND ended IS NULL`, id); e != nil {
			l.Log.Printf("owner message %d: its exchange's end not kept: %v", id, e)
		}
	}
	held := failed != nil && l.queued(ctx, rows)
	l.endMu.Lock()
	defer l.endMu.Unlock()
	for id, chs := range l.waiters {
		if !held && !slices.Contains(rows, id) {
			continue
		}
		for _, ch := range chs {
			ch <- failed
		}
		delete(l.waiters, id)
	}
}

// endInterrupted runs at start: an exchange the stop cut short ended with the newest sheet
// it sealed (exchanges run one at a time, so every sheet after its first is its own); its
// interrupted calls are reported in a later exchange of their own (recoverInterrupted).
func (l *Loop) endInterrupted(ctx context.Context) error {
	_, err := l.S.DB.ExecContext(ctx, `UPDATE owner_messages SET ended=CASE WHEN turn=0 THEN 0 ELSE (SELECT MAX(id) FROM turns) END
		WHERE ended IS NULL AND turn IS NOT NULL`)
	return err
}

// doorOpened reports whether the owner messages that open an exchange came through a door
// (a door message opens its exchange alone).
func (l *Loop) doorOpened(ctx context.Context, rows []int64) bool {
	for _, id := range rows {
		var one int
		if l.S.DB.QueryRowContext(ctx, `SELECT 1 FROM owner_messages o JOIN doors d ON d.id = o.device WHERE o.id=?`, id).Scan(&one) == nil {
			return true
		}
	}
	return false
}
