package api_test

import (
	"testing"
	"time"

	"plebian/server/api"
	"plebian/server/core"
	"plebian/tests/kit"
)

// PL-03, n.api D39: the page a moment is on is the page whose range holds it, minute by
// minute through the mornings a zone's clocks moved (an hour in most zones, half of one on
// Lord Howe), and the page's cut and the time since it name the moment again.
func TestDayOfIsThePageThatHoldsTheMoment(t *testing.T) {
	for _, zone := range []string{"America/Chicago", "Europe/Berlin", "Australia/Lord_Howe"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		changes := kit.ZoneChanges(loc, 2027)
		if len(changes) != 2 {
			t.Fatalf("%s moved its clocks on %d mornings of 2027, want 2", zone, len(changes))
		}
		for _, c := range changes {
			for at := c.Add(-24 * time.Hour); at.Before(c.Add(48 * time.Hour)); at = at.Add(time.Minute) {
				day := api.DayOf(at, loc)
				start, end, err := api.DayRange(day, loc)
				if err != nil || at.Before(start) || !at.Before(end) {
					t.Fatalf("%s: %s is put on page %s, which runs %s to %s (%v)", zone, at.Format("2006-01-02 15:04 MST"), day, start.In(loc).Format("2006-01-02 15:04 MST"), end.In(loc).Format("2006-01-02 15:04 MST"), err)
				}
				if d, since := core.PageDay(at, loc); d != day || !core.PageStart(d, loc).Add(since).Equal(at) || !core.PageStart(d, loc).Equal(start) {
					t.Fatalf("%s: %s is %s after the cut of page %s, which is cut at %s", zone, at.Format("2006-01-02 15:04 MST"), since, d, core.PageStart(d, loc).Format("2006-01-02 15:04 MST"))
				}
			}
		}
	}
}
