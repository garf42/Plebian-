package feeds_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"plebian/server/feeds"
	"plebian/server/store"
	"plebian/tests/fixtures/ical"
	"plebian/tests/kit"
)

// due serves events (VEVENTs and VTIMEZONEs) as one feed, ticks the calendar once with the
// clock at now and the owner's usual time to answer reaching to `to`, and returns the
// instants each UID came due at (UTC, sorted).
func due(t *testing.T, events string, now, to time.Time) map[string][]string {
	t.Helper()
	got := map[string][]string{}
	for _, r := range rows(t, tick(t, events, now, to), "calendar") {
		if p := strings.Split(r.ext, "/"); p[0] == "due" {
			got[p[1]] = append(got[p[1]], p[len(p)-1])
		}
	}
	for k := range got {
		slices.Sort(got[k])
	}
	return got
}

// spans ticks as due does and returns each row's span, start/end in UTC, under its UID:
// the entry as written ("entry …") and each instance as it came due.
func spans(t *testing.T, events string, now, to time.Time) map[string][]string {
	t.Helper()
	r, err := tick(t, events, now, to).DB.Query(`SELECT ext, at, end_at FROM heard WHERE source='calendar'`)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got := map[string][]string{}
	for r.Next() {
		var ext, at, end string
		r.Scan(&ext, &at, &end)
		p := strings.Split(ext, "/")
		if p[0] == "entry" {
			at = "entry " + at
		}
		got[p[1]] = append(got[p[1]], at+"/"+end)
	}
	for k := range got {
		slices.Sort(got[k])
	}
	return got
}

// tick serves events as one feed and ticks the calendar once with the clock at now and the
// owner's usual time to answer reaching to `to` (the owner in New York); it returns the store.
func tick(t *testing.T, events string, now, to time.Time) *store.Store {
	t.Helper()
	e := newEnv(t)
	e.clock = kit.NewClock(now)
	e.l.Clock = e.clock
	f := ical.New()
	f.Set([]byte(strings.ReplaceAll("BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//Plebian//Fixture//EN\n"+events+"END:VCALENDAR\n", "\n", "\r\n")))
	srv := httptest.NewServer(f.Handler())
	defer srv.Close()
	c := &feeds.Calendar{L: e.l, Secrets: e.sec, HTTP: srv.Client(), Usual: func(context.Context) time.Duration { return to.Sub(now) },
		Loc: func(context.Context) *time.Location { l, _ := time.LoadLocation("America/New_York"); return l }}
	if err := c.Tick(ctx, srv.URL+"/calendar.ics"); err != nil {
		t.Fatal(err)
	}
	return e.s
}

func utc(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func wantDue(t *testing.T, got map[string][]string, uid string, want ...string) {
	t.Helper()
	if fmt.Sprint(got[uid]) != fmt.Sprint(want) {
		t.Fatalf("%s came due at %v; want %v", uid, got[uid], want)
	}
}

// D12: an EXDATE is a list of values (RFC 5545 3.8.5.1), each excluded, and a property may
// name its instants in another zone than DTSTART's: they are instants, compared as such.
func TestCalendarExdateList(t *testing.T) {
	got := due(t, `BEGIN:VEVENT
UID:gate@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=America/Chicago:20261207T070000
DTEND;TZID=America/Chicago:20261207T071500
RRULE:FREQ=DAILY;COUNT=6
EXDATE;TZID=America/Chicago:20261208T070000,20261210T070000
EXDATE:20261211T130000Z
SUMMARY:Gate check
END:VEVENT
`, utc("2026-12-06T00:00:00Z"), utc("2026-12-31T00:00:00Z"))
	wantDue(t, got, "gate@fixture", "2026-12-07T13:00:00Z", "2026-12-09T13:00:00Z", "2026-12-12T13:00:00Z")
}

// D13: an override's RECURRENCE-ID names the master's instance it replaces (3.8.4.4): that
// instance comes due as the override says, moved or cancelled, never also as the master
// had it; the override may come before its master in the feed.
func TestCalendarOverride(t *testing.T) {
	got := due(t, `BEGIN:VEVENT
UID:lunch@fixture
DTSTAMP:20261120T090000Z
RECURRENCE-ID;TZID=America/Chicago:20261208T120000
DTSTART;TZID=America/Chicago:20261208T150000
DTEND;TZID=America/Chicago:20261208T160000
SUMMARY:Lunch with Dale (moved)
END:VEVENT
BEGIN:VEVENT
UID:lunch@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=America/Chicago:20261207T120000
DTEND;TZID=America/Chicago:20261207T130000
RRULE:FREQ=DAILY;COUNT=4
SUMMARY:Lunch with Dale
END:VEVENT
BEGIN:VEVENT
UID:lunch@fixture
DTSTAMP:20261120T090000Z
RECURRENCE-ID:20261209T180000Z
DTSTART;TZID=America/Chicago:20261209T120000
DTEND;TZID=America/Chicago:20261209T130000
STATUS:CANCELLED
SUMMARY:Lunch with Dale
END:VEVENT
`, utc("2026-12-06T00:00:00Z"), utc("2026-12-31T00:00:00Z"))
	wantDue(t, got, "lunch@fixture", "2026-12-07T18:00:00Z", "2026-12-08T21:00:00Z", "2026-12-10T18:00:00Z")
}

// westEurope is the zone as Windows calendars write it: a name the tz database does not
// know, defined by the feed's own VTIMEZONE with observances from 1601.
const westEurope = `BEGIN:VTIMEZONE
TZID:W. Europe Standard Time
BEGIN:STANDARD
DTSTART:16010101T030000
TZOFFSETFROM:+0200
TZOFFSETTO:+0100
RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10
END:STANDARD
BEGIN:DAYLIGHT
DTSTART:16010101T020000
TZOFFSETFROM:+0100
TZOFFSETTO:+0200
RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=3
END:DAYLIGHT
END:VTIMEZONE
`

// D14: a TZID that is not a tz database name is the zone its VTIMEZONE defines (3.2.19,
// 3.6.5): times in it land at their instants in winter, in summer and across the change.
// A local time a change skips or repeats is read in the offset before the change (3.3.5:
// a skipped time an hour later, a repeated time at its first occurrence), in a defined
// zone and in tz database zones on both sides of UTC (the instants Python's zoneinfo
// gives at fold=0, PEP 495).
func TestCalendarZones(t *testing.T) {
	got := due(t, westEurope+`BEGIN:VEVENT
UID:winter@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=W. Europe Standard Time:20261207T100000
DTEND;TZID=W. Europe Standard Time:20261207T110000
SUMMARY:Supplier call
END:VEVENT
BEGIN:VEVENT
UID:weekly@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=W. Europe Standard Time:20270321T100000
DTEND;TZID=W. Europe Standard Time:20270321T110000
RRULE:FREQ=WEEKLY;COUNT=2
SUMMARY:Site walk
END:VEVENT
BEGIN:VEVENT
UID:gap@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=W. Europe Standard Time:20270328T023000
DTEND;TZID=W. Europe Standard Time:20270328T033000
SUMMARY:Night pour
END:VEVENT
BEGIN:VEVENT
UID:summer@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=W. Europe Standard Time:20270615T100000
DTEND;TZID=W. Europe Standard Time:20270615T110000
SUMMARY:Supplier call
END:VEVENT
BEGIN:VEVENT
UID:repeated@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=W. Europe Standard Time:20271031T023000
DTEND;TZID=W. Europe Standard Time:20271031T033000
SUMMARY:Night pour
END:VEVENT
BEGIN:VEVENT
UID:skipped-chicago@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=America/Chicago:20270314T023000
DTEND;TZID=America/Chicago:20270314T033000
SUMMARY:Night pour
END:VEVENT
BEGIN:VEVENT
UID:repeated-berlin@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=Europe/Berlin:20271031T023000
DTEND;TZID=Europe/Berlin:20271031T033000
SUMMARY:Night pour
END:VEVENT
`, utc("2026-12-06T00:00:00Z"), utc("2027-11-30T00:00:00Z"))
	wantDue(t, got, "winter@fixture", "2026-12-07T09:00:00Z")
	wantDue(t, got, "weekly@fixture", "2027-03-21T09:00:00Z", "2027-03-28T08:00:00Z")
	wantDue(t, got, "gap@fixture", "2027-03-28T01:30:00Z")
	wantDue(t, got, "summer@fixture", "2027-06-15T08:00:00Z")
	wantDue(t, got, "repeated@fixture", "2027-10-31T00:30:00Z")
	wantDue(t, got, "skipped-chicago@fixture", "2027-03-14T08:30:00Z")
	wantDue(t, got, "repeated-berlin@fixture", "2027-10-31T00:30:00Z")
}

// D17: RDATEs add instances to the set (3.8.5.2), with or without an RRULE, each property
// a list.
func TestCalendarRdates(t *testing.T) {
	got := due(t, `BEGIN:VEVENT
UID:pour@fixture
DTSTAMP:20261120T090000Z
DTSTART:20261207T150000Z
DTEND:20261207T160000Z
RDATE:20261209T150000Z,20261214T150000Z
RDATE;TZID=America/Chicago:20261216T090000
SUMMARY:Concrete pour
END:VEVENT
`, utc("2026-12-06T00:00:00Z"), utc("2026-12-31T00:00:00Z"))
	wantDue(t, got, "pour@fixture", "2026-12-07T15:00:00Z", "2026-12-09T15:00:00Z", "2026-12-14T15:00:00Z", "2026-12-16T15:00:00Z")
}

// D25: an entry ends in its own zone by calendar days. An all-day entry with no end lasts
// its one day (3.6.1) to the next local midnight; a DATE DTEND counts calendar days; a
// DURATION's days and weeks are calendar days and its hours exact (3.3.6), so across a
// clock change (New York and Chicago on 2027-03-14 and 2027-11-07) a P1D or a P1W ends at
// the same local time and a PT24H twenty-four hours on. Each instance of a recurrence ends
// by its own start (3.8.5.3). D28: the days are the entry's zone's, not the owner's: a P1D
// in London across its change (2027-03-28, two weeks after New York's) ends at the same
// London time.
func TestCalendarEnds(t *testing.T) {
	got := spans(t, `BEGIN:VEVENT
UID:allday@fixture
DTSTAMP:20261120T090000Z
DTSTART;VALUE=DATE:20270314
SUMMARY:Pour day
END:VEVENT
BEGIN:VEVENT
UID:days@fixture
DTSTAMP:20261120T090000Z
DTSTART;VALUE=DATE:20270313
RRULE:FREQ=DAILY;COUNT=3
SUMMARY:Site closed
END:VEVENT
BEGIN:VEVENT
UID:dates@fixture
DTSTAMP:20261120T090000Z
DTSTART;VALUE=DATE:20270307
DTEND;VALUE=DATE:20270308
RRULE:FREQ=WEEKLY;COUNT=2
SUMMARY:Rest day
END:VEVENT
BEGIN:VEVENT
UID:p1d@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=America/Chicago:20270313T090000
DURATION:P1D
SUMMARY:Curing
END:VEVENT
BEGIN:VEVENT
UID:pt24h@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=America/Chicago:20270313T090000
DURATION:PT24H
SUMMARY:Pump rental
END:VEVENT
BEGIN:VEVENT
UID:fall@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=America/Chicago:20271106T090000
DURATION:P1D
SUMMARY:Curing
END:VEVENT
BEGIN:VEVENT
UID:p1w@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=America/Chicago:20270310T090000
DURATION:P1W
SUMMARY:Scaffold hire
END:VEVENT
BEGIN:VEVENT
UID:london@fixture
DTSTAMP:20261120T090000Z
DTSTART;TZID=Europe/London:20270327T090000
DURATION:P1D
SUMMARY:Supplier visit
END:VEVENT
`, utc("2027-03-01T00:00:00Z"), utc("2027-11-30T00:00:00Z"))
	for uid, want := range map[string][]string{
		"allday@fixture": {"2027-03-14T05:00:00Z/2027-03-15T04:00:00Z", "entry 2027-03-14T05:00:00Z/2027-03-15T04:00:00Z"},
		"days@fixture": {"2027-03-13T05:00:00Z/2027-03-14T05:00:00Z", "2027-03-14T05:00:00Z/2027-03-15T04:00:00Z",
			"2027-03-15T04:00:00Z/2027-03-16T04:00:00Z", "entry 2027-03-13T05:00:00Z/2027-03-14T05:00:00Z"},
		"dates@fixture": {"2027-03-07T05:00:00Z/2027-03-08T05:00:00Z", "2027-03-14T05:00:00Z/2027-03-15T04:00:00Z",
			"entry 2027-03-07T05:00:00Z/2027-03-08T05:00:00Z"},
		"p1d@fixture":    {"2027-03-13T15:00:00Z/2027-03-14T14:00:00Z", "entry 2027-03-13T15:00:00Z/2027-03-14T14:00:00Z"},
		"pt24h@fixture":  {"2027-03-13T15:00:00Z/2027-03-14T15:00:00Z", "entry 2027-03-13T15:00:00Z/2027-03-14T15:00:00Z"},
		"fall@fixture":   {"2027-11-06T14:00:00Z/2027-11-07T15:00:00Z", "entry 2027-11-06T14:00:00Z/2027-11-07T15:00:00Z"},
		"p1w@fixture":    {"2027-03-10T15:00:00Z/2027-03-17T14:00:00Z", "entry 2027-03-10T15:00:00Z/2027-03-17T14:00:00Z"},
		"london@fixture": {"2027-03-27T09:00:00Z/2027-03-28T08:00:00Z", "entry 2027-03-27T09:00:00Z/2027-03-28T08:00:00Z"},
	} {
		if fmt.Sprint(got[uid]) != fmt.Sprint(want) {
			t.Errorf("%s spans %v; want %v", uid, got[uid], want)
		}
	}
}
