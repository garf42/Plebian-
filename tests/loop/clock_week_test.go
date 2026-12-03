package loop_test

import (
	"strings"
	"testing"
	"time"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// clockAsks scripts an entry the owner asks for twice and the clock asks for once.
func clockAsks(t *testing.T) (*kit.Kit, func(time.Time)) {
	entry := `{"lines":[{"text":"Dale brings the gravel Wednesday."}]}`
	steps := []*model.Step{}
	for i := 0; i < 2; i++ {
		steps = append(steps, &model.Step{Match: "entry", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "entry", Input: []byte(entry)}}}}, &model.Step{Match: "held until", Reply: &model.Reply{Text: "Written."}})
	}
	steps = append(steps, &model.Step{Match: "asked for", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "entry", Input: []byte(entry)}}}}, &model.Step{Match: "held until", Reply: &model.Reply{Text: "Written."}})
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "ok"}})
	k.S.SetSetting(ctx, "tz", "America/Chicago")
	return k, func(at time.Time) {
		if d := at.Sub(k.Clock.Now()); d > 0 {
			k.Clock.Advance(d)
		}
		k.Run()
	}
}

// TP-11 clock turn, n.loop: a step the owner asked for on two Mondays at nine opens the
// clock's turn on the third Monday at nine (the same weekday within 90 minutes, once the
// step has two weekly periods of its own) and on no day between; the time of day alone
// would give it 2 of 14 days.
func TestClockWeekdayWindow(t *testing.T) {
	k, at := clockAsks(t)
	loc, _ := time.LoadLocation("America/Chicago")
	monday := func(week, day, hour, min int) time.Time {
		return time.Date(2026, 11, 30+7*week+day, hour, min, 0, 0, loc) // 2026-11-30 is a Monday
	}
	for w := 0; w < 2; w++ {
		at(monday(w, 0, 9, 0))
		k.Say("write today's entry")
	}
	for d := 1; d < 7; d++ {
		at(monday(1, d, 9, 5))
		if c := clockTurns(k); c != 0 {
			t.Fatalf("the clock opened %d turns on %s", c, monday(1, d, 9, 5).Weekday())
		}
	}
	at(monday(2, 0, 8, 0))
	if c := clockTurns(k); c != 0 {
		t.Fatalf("the clock opened %d turns before the third Monday's hour", c)
	}
	at(monday(2, 0, 9, 3))
	if c := clockTurns(k); c != 1 {
		t.Fatalf("the clock opened %d turns on the third Monday at nine", c)
	}
	var body string
	k.S.DB.QueryRow(`SELECT body FROM inbounds WHERE kind='clock'`).Scan(&body)
	if !strings.Contains(body, "2 of the 2 Mondays") {
		t.Fatalf("clock inbound %q", body)
	}
}

// TP-11 clock turn, n.loop: a step the owner asked for on the first of two months opens the
// clock's turn on the first of the third (the same date within a day and three hours,
// which guessed better than any weekday: the firsts fell on a Friday and a Monday), and on
// no day of the month between.
func TestClockDateWindow(t *testing.T) {
	k, at := clockAsks(t)
	loc, _ := time.LoadLocation("America/Chicago")
	at(time.Date(2027, 1, 1, 10, 0, 0, 0, loc))
	k.Say("write today's entry")
	at(time.Date(2027, 2, 1, 10, 0, 0, 0, loc))
	k.Say("write today's entry")
	for d := 2; d <= 28; d++ {
		at(time.Date(2027, 2, d, 10, 5, 0, 0, loc))
		if c := clockTurns(k); c != 0 {
			t.Fatalf("the clock opened %d turns on February %d", c, d)
		}
	}
	at(time.Date(2027, 3, 1, 10, 3, 0, 0, loc))
	if c := clockTurns(k); c != 1 {
		t.Fatalf("the clock opened %d turns on the first of March", c)
	}
	var body string
	k.S.DB.QueryRow(`SELECT body FROM inbounds WHERE kind='clock'`).Scan(&body)
	if !strings.Contains(body, "2 of the 2 months") {
		t.Fatalf("clock inbound %q", body)
	}
}
