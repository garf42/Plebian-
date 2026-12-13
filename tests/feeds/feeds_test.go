package feeds_test

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"plebian/server/config"
	"plebian/server/feeds"
	"plebian/server/grammar"
	"plebian/server/store"
	"plebian/server/watch"
	"plebian/tests/kit"
)

var ctx = context.Background()

type env struct {
	s      *store.Store
	clock  *kit.Clock
	sec    *config.Secrets
	l      *feeds.Lander
	landed []int64
}

// newEnv is a store, secrets and lander in a temporary directory; wrap, if given, stands
// between the store and its blobs.
func newEnv(t *testing.T, wrap ...func(store.Blobs) store.Blobs) *env {
	dir := t.TempDir()
	var blobs store.Blobs = store.DirBlobs{Dir: filepath.Join(dir, "blobs")}
	for _, w := range wrap {
		blobs = w(blobs)
	}
	s, err := store.Open(filepath.Join(dir, "store.db"), blobs)
	if err != nil {
		t.Fatal(err)
	}
	g, err := grammar.Open(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	s.SetSpeller(g)
	e := &env{s: s, clock: kit.NewClock(time.Date(2026, 12, 3, 13, 0, 0, 0, time.UTC)), sec: &config.Secrets{Path: filepath.Join(dir, "secrets.json")}}
	e.l = &feeds.Lander{S: s, Clock: e.clock, Land: func(_ context.Context, id int64) { e.landed = append(e.landed, id) }}
	return e
}

func hour(context.Context) time.Duration { return time.Hour }

type row struct {
	ext, at string
	b       []byte
}

func rows(t *testing.T, s *store.Store, source string) []row {
	r, err := s.DB.Query(`SELECT id, ext, at FROM heard WHERE source=? AND id NOT IN (SELECT covers FROM heard WHERE covers IS NOT NULL) ORDER BY at, ext`, source)
	if err != nil {
		t.Fatal(err)
	}
	type idrow struct {
		id int64
		row
	}
	var ids []idrow
	for r.Next() {
		var x idrow
		r.Scan(&x.id, &x.ext, &x.at)
		ids = append(ids, x)
	}
	r.Close()
	var out []row
	for _, x := range ids {
		b, err := s.HeardBytes(ctx, x.id)
		if err != nil {
			t.Fatal(err)
		}
		x.b = b
		out = append(out, x.row)
	}
	return out
}

// D3: the silence line is the feed's own longest quiet, never a fixed timeout.
func TestSilenceFromHistory(t *testing.T) {
	for _, gap := range []time.Duration{5 * time.Minute, 50 * time.Minute} {
		e := newEnv(t)
		var mu sync.Mutex
		var asked []string
		count := func() int { mu.Lock(); defer mu.Unlock(); return len(asked) }
		w := &watch.Watch{S: e.s, Clock: e.clock, Feed: "texts", Ask: func(_ context.Context, q string) error {
			mu.Lock()
			asked = append(asked, q)
			mu.Unlock()
			return nil
		}}
		wctx, cancel := context.WithCancel(ctx)
		go w.Run(wctx)
		for i := 0; i < 3; i++ {
			w.Arrived(ctx, e.clock.Now())
			e.clock.Advance(gap)
		}
		w.Arrived(ctx, e.clock.Now())
		e.clock.Advance(gap) // a quiet as long as the longest, not longer
		// window gives a watch that asks wrongly the time to show it.
		window := func() { time.Sleep(100 * time.Millisecond) }
		window()
		if n := count(); n != 0 {
			t.Fatalf("history of %v quiets: asked %d times at a quiet as long as the longest", gap, n)
		}
		e.clock.Advance(time.Minute) // a quiet one minute past the longest
		// The suite's standing 10 s for the watch to ask.
		kit.Until(t, 10*time.Second, fmt.Sprintf("history of %v quiets: the watch to ask", gap), func() bool { return count() > 0 })
		window()
		cancel()
		if n := count(); n != 1 {
			t.Fatalf("history of %v quiets: asked %d times", gap, n)
		}
	}
}
