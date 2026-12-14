package core

import "time"

// PageCut is the hour of the owner's clock a page starts (PL-03).
const PageCut = 4 * time.Hour

// PageDate is a page's calendar date. Dates are counted in UTC, where every date has a
// midnight: in a zone whose clocks move at midnight a date's own midnight can be missing.
func PageDate(day string) (time.Time, error) { return time.Parse("2006-01-02", day) }

// At is the moment a calendar date's page reads since on the owner's clock: since after
// that date's 04:00, as the clock shows it, whatever the zone's offset did that night.
func At(y int, m time.Month, d int, since time.Duration, loc *time.Location) time.Time {
	return time.Date(y, m, d, int(PageCut/time.Hour), 0, int(since/time.Second), int(since%time.Second), loc)
}

// CutOn is the page cut of a calendar date: that date's 04:00 on the owner's clock.
func CutOn(y int, m time.Month, d int, loc *time.Location) time.Time { return At(y, m, d, 0, loc) }

// PageDay is the page a moment belongs to, and what the owner's clock shows then, as time
// since 04:00 on it. A habit's hour is kept this way, so it stands at the same clock time
// on a page of 23 or 25 hours.
func PageDay(t time.Time, loc *time.Location) (string, time.Duration) {
	lt := t.In(loc)
	y, m, d := lt.Date()
	since := time.Duration(lt.Hour())*time.Hour + time.Duration(lt.Minute())*time.Minute +
		time.Duration(lt.Second())*time.Second + time.Duration(lt.Nanosecond()) - PageCut
	if since < 0 {
		d, since = d-1, since+24*time.Hour
	}
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), since
}

// PageAt is the moment a page's clock reads since: PageDay's inverse, but for a clock time
// a change skips (the moment an hour on) or shows twice (one of its two).
func PageAt(day string, since time.Duration, loc *time.Location) time.Time {
	d, _ := PageDate(day)
	return At(d.Year(), d.Month(), d.Day(), since, loc)
}

// PageStart is a page's cut.
func PageStart(day string, loc *time.Location) time.Time { return PageAt(day, 0, loc) }
