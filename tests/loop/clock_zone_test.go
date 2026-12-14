package loop_test

import (
	"context"
	"testing"
	"time"

	"plebian/server/loop"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// PL-03, TP-11, n.loop D137, D138, D140, D141: a page is cut at 04:00 on the owner's clock
// on the morning the zone's clocks moved too, in the small hours or at midnight. A habit's
// window stands at its hour that day, a habit begun that day has had as many periods as
// pages since, two weeks are fourteen pages whatever their hours add up to, and a habit of
// the small hours, run on the night of the change, stands at its clock time after it.
func TestWindowKeepsItsHourAcrossAZoneChange(t *testing.T) {
	defer func(l *time.Location) { time.Local = l }(time.Local)
	for _, zone := range []string{"America/Chicago", "Europe/Berlin", "America/Santiago", "America/Havana"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		changes := kit.ZoneChanges(loc, 2027)
		if len(changes) != 2 {
			t.Fatalf("%s moved its clocks on %d mornings of 2027, want 2", zone, len(changes))
		}
		time.Local = loc // the box's own zone is most often the owner's
		for _, c := range changes {
			y, m, d := c.Date()
			for _, tc := range []struct {
				what      string
				hour      int   // the habit's hour, at :30
				runs      []int // days from the change
				read, due int   // the day read at 04:10, and the day the window is due
			}{
				{"on the morning the clocks moved", 5, []int{-2, -1}, 0, 0},
				{"a habit begun that morning", 5, []int{0, 1}, 2, 2},
				{"a weekly habit, two weeks across that morning", 5, []int{-7, 0}, 7, 7},
				{"a habit of 03:30, run on the night of the change", 3, []int{0, 1}, 1, 2},
			} {
				habit := func(n int) time.Time { return time.Date(y, m, d+n, tc.hour, 30, 0, 0, loc) }
				var runs []time.Time
				for _, n := range tc.runs {
					runs = append(runs, habit(n))
				}
				now := time.Date(y, m, d+tc.read, 4, 10, 0, 0, loc)
				at, k, n, ok := loop.Window(runs, now, loc)
				if !ok || !at.Equal(habit(tc.due)) || k != 2 || n != 2 {
					t.Errorf("%s, clocks moved %s, %s: the window is at %s (ok %v), run in %d of %d periods; want %s, 2 of 2",
						zone, c.Format("2006-01-02"), tc.what, at.In(loc).Format("2006-01-02 15:04 MST"), ok, k, n, habit(tc.due).Format("2006-01-02 15:04 MST"))
				}
			}
		}
	}
}

// AG-01, n.loop D137, D139, D141: with nothing due, the loop's next look is the page's
// end, 04:00 on the owner's clock, on the page that holds a clock change (23 or 25 hours
// long) and on the page after it: not an hour before, a time already past for the page's
// last hour, which the loop would ask for in a circle; not an hour after, past a window
// due in the new page's first hour.
func TestNextLookIsThePagesEndAcrossAZoneChange(t *testing.T) {
	entry := `{"lines":[{"text":"Dale brings the gravel Wednesday."}]}`
	for _, zone := range []string{"America/Chicago", "America/Santiago"} {
		loc, _ := time.LoadLocation(zone)
		changes := kit.ZoneChanges(loc, 2027)
		if len(changes) != 2 {
			t.Fatalf("%s moved its clocks on %d mornings of 2027, want 2", zone, len(changes))
		}
		for _, c := range changes {
			for _, end := range []int{0, 1} { // the end of the change's own page, and of the page after
				y, m, d := c.Date()
				k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
					{Match: "entry", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "entry", Input: []byte(entry)}}}},
					{Match: "held until", Reply: &model.Reply{Text: "Written."}},
				}})
				k.S.SetSetting(ctx, "tz", zone)
				k.Clock.Advance(time.Date(y, m, d+end-1, 5, 30, 0, 0, loc).Sub(k.Clock.Now()))
				k.Say("write today's entry")                    // one run: the clock has a history, and no window yet
				now := time.Date(y, m, d+end, 3, 10, 0, 0, loc) // the page's last hour
				k.Clock.Advance(now.Sub(k.Clock.Now()))
				cr := &crossing{Clock: k.Clock}
				k.L.Clock = cr
				run, stop := context.WithCancel(ctx)
				done := make(chan struct{})
				k.L.Wake()
				go func() { k.L.Run(run); close(done) }()
				kit.Until(t, 5*time.Second, "the loop's second wait on a timer", func() bool { w, _ := cr.Waits(); return len(w) >= 2 })
				stop()
				<-done
				_, until := cr.Waits()
				want := time.Date(y, m, d+end, 4, 0, 0, 0, loc)
				for i, u := range until {
					if !u.Equal(want) {
						t.Errorf("%s, clocks moved %s, read at %s: the loop's wait %d of %d is for %s, want the page's end %s",
							zone, c.Format("2006-01-02"), now.Format("2006-01-02 15:04 MST"), i+1, len(until), u.In(loc).Format("2006-01-02 15:04 MST"), want.Format("2006-01-02 15:04 MST"))
						break
					}
				}
			}
		}
	}
}
