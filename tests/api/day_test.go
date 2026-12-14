package api_test

import (
	"context"
	"testing"
	"time"

	"plebian/server/api"
	"plebian/server/core"
	"plebian/tests/kit"
)

// PL-03, n.api D39, D41: the page a moment is on is the page whose range holds it, minute
// by minute through the mornings a zone's clocks moved: by an hour in the small hours, by
// an hour at midnight (Santiago, Havana, the Azores, where a date can have no midnight), by
// half of one on Lord Howe. The page's cut is the range's start, and the page and the time
// since 04:00 on its clock name the moment's clock time again.
func TestDayOfIsThePageThatHoldsTheMoment(t *testing.T) {
	defer func(l *time.Location) { time.Local = l }(time.Local)
	for _, zone := range []string{"America/Chicago", "Europe/Berlin", "Australia/Lord_Howe", "America/Santiago", "America/Havana", "Atlantic/Azores"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		changes := kit.ZoneChanges(loc, 2027)
		if len(changes) != 2 {
			t.Fatalf("%s moved its clocks on %d mornings of 2027, want 2", zone, len(changes))
		}
		for _, c := range changes {
			// The box's own zone is most often the owner's: a date read in it must fare no
			// worse than on a box set to UTC.
			time.Local = loc
			for at := c.Add(-36*time.Hour + 30123456789); at.Before(c.Add(36 * time.Hour)); at = at.Add(time.Minute) {
				day := api.DayOf(at, loc)
				start, end, err := api.DayRange(day, loc)
				if err != nil || at.Before(start) || !at.Before(end) {
					t.Fatalf("%s: %s is put on page %s, which runs %s to %s (%v)", zone, at.Format("2006-01-02 15:04 MST"), day, start.In(loc).Format("2006-01-02 15:04 MST"), end.In(loc).Format("2006-01-02 15:04 MST"), err)
				}
				d, since := core.PageDay(at, loc)
				_, was := at.Zone()
				_, is := core.PageAt(d, since, loc).Zone() // they differ only in an hour the clock shows twice
				if again := core.PageAt(d, since, loc); d != day || !core.PageStart(d, loc).Equal(start) || again.Format("2006-01-02 15:04:05.000000000") != at.Format("2006-01-02 15:04:05.000000000") || (was == is && !again.Equal(at)) {
					t.Fatalf("%s: %s is %s after 04:00 on page %s, which is cut at %s; that reads %s", zone, at.Format("2006-01-02 15:04 MST"), since, d, core.PageStart(d, loc).Format("2006-01-02 15:04 MST"), again.Format("2006-01-02 15:04 MST"))
				}
			}
		}
	}
}

// A search hit names the page it is on, in the owner's zone and on the morning the clocks
// change: the app opens the day as told and holds no cut of its own.
func TestSearchHitNamesItsPage(t *testing.T) {
	p := pairedServer(t, api.Hooks{})
	if err := p.k.S.SetSetting(context.Background(), "tz", "America/Chicago"); err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("America/Chicago")
	c := kit.ZoneChanges(loc, 2027)[0]
	// The hour before the cut (the page of the day before) and the hour after it on the
	// morning the clocks moved, where four fixed hours back is the day before.
	early := time.Date(2026, 11, 15, 3, 30, 0, 0, loc)
	moved := time.Date(c.Year(), c.Month(), c.Day(), 4, 30, 0, 0, loc)
	for _, at := range []time.Time{early, moved} {
		if _, err := p.k.S.DB.Exec(`INSERT INTO taps(at, how, title, note) VALUES(?, 'omi', 'the culvert', '')`, at.UTC().Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
	}
	code, out := p.do("GET", "/v1/search?q=culvert", "", false)
	if code != 200 {
		t.Fatalf("search: %d %v", code, out)
	}
	hits := out["taps"].(map[string]any)["hits"].([]any)
	if len(hits) != 2 {
		t.Fatalf("%d hits, want 2: %v", len(hits), hits)
	}
	for i, want := range []string{"2026-11-14", c.Format("2006-01-02")} {
		if h := hits[i].(map[string]any); h["day"] != want {
			t.Errorf("the hit at %v is on page %v, want %s", h["at"], h["day"], want)
		}
	}
}
