package loop_test

import (
	"testing"
	"time"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// PL-06, G076: a tool whose clock another part keeps (the sweep's `propose`, with its own
// inbound) gets no turn from the loop's clock, however the owner asked for it; another
// tool's step asked for the same way does.
func TestClockLeavesOwnClockTools(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{{Match: "asked for", Reply: &model.Reply{Text: "Done."}}}})
	k.L.OwnClock = map[string]bool{"propose": true}
	k.S.SetSetting(ctx, "tz", "UTC")
	start := k.Clock.Now()
	night := func(day int) time.Time {
		return time.Date(start.Year(), start.Month(), start.Day()+day, 21, 0, 0, 0, time.UTC)
	}
	for day := 0; day < 2; day++ {
		at := night(day).Format(time.RFC3339Nano)
		k.S.DB.Exec(`INSERT INTO step_runs(step, tool, at, opener, turn) VALUES('propose breakage','propose',?,'owner',0)`, at)
	}
	k.Clock.Advance(night(2).Add(3 * time.Minute).Sub(k.Clock.Now()))
	k.Run()
	var opened int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM inbounds WHERE kind='clock'`).Scan(&opened)
	if opened != 0 {
		t.Fatalf("the loop's clock opened %d turns for a tool whose clock is the sweep's", opened)
	}
	for day := 0; day < 2; day++ {
		at := night(day).Format(time.RFC3339Nano)
		k.S.DB.Exec(`INSERT INTO step_runs(step, tool, at, opener, turn) VALUES('entry','entry',?,'owner',0)`, at)
	}
	k.Clock.Advance(time.Minute)
	k.Run()
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM inbounds WHERE kind='clock'`).Scan(&opened)
	if opened != 1 {
		t.Fatalf("the loop's clock opened %d turns for a step the owner asked for on two nights", opened)
	}
}
