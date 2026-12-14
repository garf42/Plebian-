package core

import "time"

// PageCut is the hour of the owner's local time a page starts (PL-03).
const PageCut = 4 * time.Hour

// CutOn is the page cut of a calendar date: that date's 04:00 on the owner's clock,
// whatever the zone's offset did in the night before it.
func CutOn(y int, m time.Month, d int, loc *time.Location) time.Time {
	return time.Date(y, m, d, int(PageCut/time.Hour), 0, 0, 0, loc)
}

// PageDay is the page a moment belongs to, and how long after that page's cut it is.
func PageDay(t time.Time, loc *time.Location) (string, time.Duration) {
	lt := t.In(loc)
	cut := CutOn(lt.Year(), lt.Month(), lt.Day(), loc)
	if lt.Before(cut) {
		cut = CutOn(lt.Year(), lt.Month(), lt.Day()-1, loc)
	}
	return cut.Format("2006-01-02"), lt.Sub(cut)
}

// PageStart is a page's cut, the inverse of PageDay: PageStart(day).Add(since) is the
// moment PageDay named.
func PageStart(day string, loc *time.Location) time.Time {
	d, _ := time.ParseInLocation("2006-01-02", day, loc)
	return CutOn(d.Year(), d.Month(), d.Day(), loc)
}
