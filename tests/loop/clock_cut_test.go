package loop_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// A13 at any hour (n.loop): asked just after the page cut on two nights, the clock opens
// the third night's turn at that hour too.
func TestClockFromTwoAsksAtTheCut(t *testing.T) {
	entry := `{"lines":[{"text":"Dale brings the gravel Wednesday."}]}`
	for _, start := range []struct{ hour, min int }{{4, 9}, {3, 50}, {21, 0}} {
		steps := []*model.Step{}
		for i := 0; i < 2; i++ {
			steps = append(steps, &model.Step{Match: "entry", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "entry", Input: []byte(entry)}}}}, &model.Step{Match: "held until", Reply: &model.Reply{Text: "Written."}})
		}
		steps = append(steps, &model.Step{Match: "asked for", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "entry", Input: []byte(entry)}}}}, &model.Step{Match: "held until", Reply: &model.Reply{Text: "Written."}})
		k := kit.New(t, "anthropic", model.Script{Steps: steps})
		k.S.SetSetting(ctx, "tz", "America/Chicago")
		loc, _ := time.LoadLocation("America/Chicago")
		t0 := time.Date(2026, 11, 28, start.hour, start.min, 0, 0, loc) // after the kit's clock starts
		at := func(d time.Duration) {
			if x := t0.Add(d).Sub(k.Clock.Now()); x > 0 {
				k.Clock.Advance(x)
			}
			k.Run()
		}
		at(0)
		k.Say("write today's entry")
		at(24 * time.Hour)
		k.Say("write today's entry")
		at(47 * time.Hour)
		if c := clockTurns(k); c != 0 {
			t.Fatalf("from %02d:%02d: the clock opened %d turns an hour early", start.hour, start.min, c)
		}
		at(48*time.Hour + 5*time.Minute)
		if c := clockTurns(k); c != 1 {
			t.Fatalf("from %02d:%02d: the clock opened %d turns on the third night", start.hour, start.min, c)
		}
	}
}

// A13 as the server runs it (n.loop): the loop's own cycle, not a test stepping it, wakes
// for the third night's window after a page day on which nothing was due.
func TestClockWakesTheRunningLoop(t *testing.T) {
	entry := `{"lines":[{"text":"Dale brings the gravel Wednesday."}]}`
	steps := []*model.Step{}
	for i := 0; i < 2; i++ {
		steps = append(steps, &model.Step{Match: "entry", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "entry", Input: []byte(entry)}}}}, &model.Step{Match: "held until", Reply: &model.Reply{Text: "Written."}})
	}
	steps = append(steps, &model.Step{Match: "asked for", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "entry", Input: []byte(entry)}}}}, &model.Step{Match: "held until", Reply: &model.Reply{Text: "Written."}})
	k := kit.New(t, "anthropic", model.Script{Steps: steps})
	k.S.SetSetting(ctx, "tz", "America/Chicago")
	loc, _ := time.LoadLocation("America/Chicago")
	t0 := time.Date(2026, 11, 28, 4, 9, 0, 0, loc)
	k.Clock.Advance(t0.Sub(k.Clock.Now()))
	k.Say("write today's entry")
	k.Clock.Advance(t0.Add(24 * time.Hour).Sub(k.Clock.Now()))
	k.Say("write today's entry")
	k.Clock.Advance(t0.Add(47 * time.Hour).Sub(k.Clock.Now())) // the next page day hasn't begun
	run, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { k.L.Run(run); close(done) }()
	defer func() { stop(); <-done }()
	time.Sleep(200 * time.Millisecond) // the loop settles on its timer
	k.Clock.Advance(t0.Add(48*time.Hour + 5*time.Minute).Sub(k.Clock.Now()))
	deadline := time.Now().Add(5 * time.Second)
	for clockTurns(k) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if c := clockTurns(k); c != 1 {
		t.Fatalf("the running loop opened %d clock turns on the third night", c)
	}
}

// crossing is the kit's clock with something passing between two of the loop's reads: its
// nth read is the last before the clock moves on by d (n 0: it never moves). It keeps what
// the loop asked of it: the reads made before each wait on a timer, and the time waited for.
type crossing struct {
	*kit.Clock
	mu    sync.Mutex
	reads int
	n     int
	d     time.Duration
	waits []int
	until []time.Time
}

func (c *crossing) After(t time.Time) <-chan time.Time {
	c.mu.Lock()
	c.waits, c.until = append(c.waits, c.reads), append(c.until, t)
	c.mu.Unlock()
	return c.Clock.After(t)
}

// Waits are the reads the loop had made as it began each wait on a timer, and the times it
// waited for.
func (c *crossing) Waits() ([]int, []time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]int(nil), c.waits...), append([]time.Time(nil), c.until...)
}

func (c *crossing) Now() time.Time {
	c.mu.Lock()
	c.reads++
	move := c.reads == c.n
	c.mu.Unlock()
	t := c.Clock.Now()
	if move {
		c.Clock.Advance(c.d)
	}
	return t
}

// AG-01, n.loop D136: the clock's tick takes one reading of the clock, so a page cut that
// passes between two of the loop's reads cannot be answered for the old page and scheduled
// from the new one, leaving the loop waiting a day past a window due on the new page:
// whichever of the loop's reads the cut follows, the third night's turn opens.
func TestCutPassingMidTickKeepsTheWindow(t *testing.T) {
	entry := `{"lines":[{"text":"Dale brings the gravel Wednesday."}]}`
	loc, _ := time.LoadLocation("America/Chicago")
	t0 := time.Date(2026, 11, 28, 5, 30, 0, 0, loc) // after the kit's clock starts, past the page's cut
	// night asks on two nights, then runs the loop on a clock that moves from the second
	// night to the third page, an hour before the window, after the loop's nth read; it
	// returns the clock turns opened once the window has come and the reads the loop made
	// before it came to rest. A wake is pending as the loop starts, as after any message,
	// so the loop ticks twice before it rests, and the second tick's answer is the one it
	// rests on: the reads counted are both ticks', up to the second wait on a timer.
	night := func(n int) (opened, reads int) {
		steps := []*model.Step{}
		for i := 0; i < 2; i++ {
			steps = append(steps, &model.Step{Match: "entry", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "entry", Input: []byte(entry)}}}}, &model.Step{Match: "held until", Reply: &model.Reply{Text: "Written."}})
		}
		steps = append(steps, &model.Step{Match: "asked for", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "entry", Input: []byte(entry)}}}}, &model.Step{Match: "held until", Reply: &model.Reply{Text: "Written."}})
		k := kit.New(t, "anthropic", model.Script{Steps: steps})
		k.S.SetSetting(ctx, "tz", "America/Chicago")
		k.Clock.Advance(t0.Sub(k.Clock.Now()))
		k.Say("write today's entry")
		k.Clock.Advance(t0.Add(24 * time.Hour).Sub(k.Clock.Now()))
		k.Say("write today's entry")
		cr := &crossing{Clock: k.Clock, n: n, d: t0.Add(47 * time.Hour).Sub(k.Clock.Now())}
		k.L.Clock = cr
		run, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		k.L.Wake()
		go func() { k.L.Run(run); close(done) }()
		defer func() { stop(); <-done }()
		kit.Until(t, 5*time.Second, "the loop's second wait on a timer", func() bool { w, _ := cr.Waits(); return len(w) >= 2 })
		waits, _ := cr.Waits()
		reads = waits[1]
		k.Clock.Advance(t0.Add(48*time.Hour + 5*time.Minute).Sub(k.Clock.Now()))
		deadline := time.Now().Add(5 * time.Second) // a test's bound on real time
		for clockTurns(k) == 0 && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		return clockTurns(k), reads
	}
	opened, reads := night(0)
	if opened != 1 || reads == 0 {
		t.Fatalf("no cut passing: the clock opened %d turns on the third night after %d reads before the loop rested, want 1", opened, reads)
	}
	for n := 1; n <= reads; n++ {
		if opened, _ := night(n); opened != 1 {
			t.Fatalf("a cut passing after the loop's read %d of %d: the clock opened %d turns on the third night, want 1", n, reads, opened)
		}
	}
}
