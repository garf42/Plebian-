// Package watch is the silence watch every feed shares (AG-06): a quiet longer than the
// longest that feed has ever had opens one question, so a dead sign-in can't pass for a
// slow week. No fixed timeout: the line is the feed's own history.
package watch

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sync"
	"time"

	"plebian/server/clock"
	"plebian/server/store"
)

// Landing are the feeds that land, each under its watch: the Omi's audio and the texts link.
// A feeds row under any other name (mail, calendar: G306) is history, and no watch reads it.
var Landing = []string{"omi", "texts"}

type Watch struct {
	S     *store.Store
	Clock clock.Clock
	Feed  string // one of Landing
	Ask   func(ctx context.Context, text string) error

	once sync.Once
	kick chan struct{}

	mu      sync.Mutex
	streams int       // streams under way (src.omi: a stream while connected)
	newest  time.Time // a stream's newest delivery, kept here until the stream closes
}

func (w *Watch) init() { w.once.Do(func() { w.kick = make(chan struct{}, 1) }) }

func parse(s sql.NullString) (time.Time, bool) {
	if !s.Valid {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, s.String)
	return t, err == nil
}

// stored reads the feed's row: its last landing, longest quiet and whether the current
// quiet was asked about.
func (w *Watch) stored(ctx context.Context) (last time.Time, ok bool, longest time.Duration, asked bool) {
	var l sql.NullString
	var ms int64
	var a int
	err := w.S.DB.QueryRowContext(ctx, `SELECT last_landing, longest_quiet_ms, asked_quiet FROM feeds WHERE feed=?`, w.Feed).Scan(&l, &ms, &a)
	if err != nil {
		return time.Time{}, false, 0, false
	}
	last, ok = parse(l)
	return last, ok, time.Duration(ms) * time.Millisecond, a == 1
}

// state is the stored row with a stream's newest delivery as the last landing when later.
func (w *Watch) state(ctx context.Context) (last time.Time, ok bool, longest time.Duration, asked bool) {
	last, ok, longest, asked = w.stored(ctx)
	w.mu.Lock()
	if w.newest.After(last) {
		last, ok = w.newest, true
	}
	w.mu.Unlock()
	return last, ok, longest, asked
}

// Arrived records that the feed delivered something at t; the quiet it ended joins the
// feed's history. While a stream is under way the feed is not quiet, so what arrives
// then ends no quiet: the gap since the stream's newest delivery is the stream's pacing.
func (w *Watch) Arrived(ctx context.Context, t time.Time) {
	w.mu.Lock()
	live := w.streams > 0
	w.mu.Unlock()
	if live {
		w.More(t)
		return
	}
	w.record(ctx, t)
}

func (w *Watch) record(ctx context.Context, t time.Time) {
	w.init()
	last, ok, longest, _ := w.state(ctx)
	if ok && t.Before(last) {
		return // a late arrival ends no quiet
	}
	if ok {
		if q := t.Sub(last); q > longest {
			longest = q
		}
	}
	w.S.DB.ExecContext(ctx, `INSERT INTO feeds(feed, last_landing, longest_quiet_ms, asked_quiet) VALUES(?,?,?,0)
		ON CONFLICT(feed) DO UPDATE SET last_landing=excluded.last_landing, longest_quiet_ms=excluded.longest_quiet_ms, asked_quiet=0`,
		w.Feed, t.UTC().Format(time.RFC3339Nano), longest.Milliseconds())
	select {
	case w.kick <- struct{}{}:
	default:
	}
}

// Opened records a stream's first delivery at t: it ends the feed's quiet as an arrival
// does. Until Closed, the stream's further deliveries (More) keep the feed from being
// quiet without their pacing joining its history.
func (w *Watch) Opened(ctx context.Context, t time.Time) {
	w.record(ctx, t)
	w.mu.Lock()
	w.streams++
	w.mu.Unlock()
}

// More records a stream's next delivery at t. It is kept in memory (a store write per
// live frame would write the disk fifty times a second); Run reads it when its wait ends,
// and Closed writes it.
func (w *Watch) More(t time.Time) {
	w.mu.Lock()
	if t.After(w.newest) {
		w.newest = t
	}
	w.mu.Unlock()
}

// Closed ends a stream: its newest delivery becomes the feed's last landing, where the
// next quiet starts.
func (w *Watch) Closed(ctx context.Context) {
	w.mu.Lock()
	w.streams--
	t := w.newest
	w.mu.Unlock()
	if last, ok, _, _ := w.stored(ctx); ok && t.After(last) {
		w.S.DB.ExecContext(ctx, `UPDATE feeds SET last_landing=? WHERE feed=?`, t.UTC().Format(time.RFC3339Nano), w.Feed)
	}
}

// Run waits for the current quiet to pass the longest and then asks, once per quiet. A feed
// that lands nothing has no watch: Run returns at once.
func (w *Watch) Run(ctx context.Context) {
	if !slices.Contains(Landing, w.Feed) {
		return
	}
	w.init()
	for {
		last, ok, longest, asked := w.state(ctx)
		var fire <-chan time.Time
		if ok && longest > 0 && !asked {
			fire = w.Clock.After(last.Add(longest).Add(time.Millisecond))
		}
		select {
		case <-ctx.Done():
			return
		case <-w.kick:
		case now := <-fire:
			l2, _, _, asked2 := w.state(ctx)
			if asked2 || !l2.Equal(last) {
				continue
			}
			w.S.DB.ExecContext(ctx, `UPDATE feeds SET asked_quiet=1 WHERE feed=?`, w.Feed)
			if w.Ask != nil {
				w.Ask(ctx, fmt.Sprintf("feed %s has been quiet since %s (%s), longer than its longest quiet so far (%s)",
					w.Feed, last.UTC().Format(time.RFC3339), now.Sub(last).Round(time.Second), longest.Round(time.Second)))
			}
		}
	}
}
