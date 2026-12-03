// Probe: go-ical and rrule-go as the calendar feed drives them (server/feeds Calendar.Tick:
// a conditional GET, go-ical decoding, the feed's own recurrence sets and zones with
// rrule-go expanding each RRULE, every VEVENT landed as written and each instance landed
// as it comes due), on the forms RFC 5545 allows that src.calendar names:
// a recurrence across a daylight-saving change, EXDATE with a list of values (3.8.5.1), a
// RECURRENCE-ID override (3.8.4.4), a TZID that is not an IANA name, defined by its own
// VTIMEZONE (3.2.19, 3.6.5), a DATE value (3.3.4), a floating time (3.3.5), and
// STATUS:CANCELLED (3.8.1.11).
//
// The expected instants were expanded by python-dateutil 2.9.0 (rrulestr, an independent
// implementation) for the recurrences, and read from the RFC's rules for the rest. The
// owner's zone is America/New_York, the clock 2026-10-26 00:00 there, and the look-ahead
// (the owner's usual time to answer, which due landings run early by) reaches the end of
// the longest series. Run twice; the output must match.
//
//	go run ./tests/probes/ical
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"plebian/server/config"
	"plebian/server/feeds"
	"plebian/server/grammar"
	"plebian/server/store"
	"plebian/tests/kit"
)

var ctx = context.Background()

// feed is one VCALENDAR holding every case; each UID is one case.
var feed = strings.ReplaceAll(`BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Plebian//Probe//EN
BEGIN:VTIMEZONE
TZID:Eastern Standard Time
BEGIN:STANDARD
DTSTART:16010101T020000
TZOFFSETFROM:-0400
TZOFFSETTO:-0500
RRULE:FREQ=YEARLY;BYDAY=1SU;BYMONTH=11
END:STANDARD
BEGIN:DAYLIGHT
DTSTART:16010101T020000
TZOFFSETFROM:-0500
TZOFFSETTO:-0400
RRULE:FREQ=YEARLY;BYDAY=2SU;BYMONTH=3
END:DAYLIGHT
END:VTIMEZONE
BEGIN:VEVENT
UID:dst-weekly
DTSTAMP:20261020T120000Z
DTSTART;TZID=America/New_York:20261026T090000
DTEND;TZID=America/New_York:20261026T093000
RRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;INTERVAL=2;UNTIL=20261224T000000Z
SUMMARY:Crew call
END:VEVENT
BEGIN:VEVENT
UID:exdate-list
DTSTAMP:20261020T120000Z
DTSTART;TZID=America/New_York:20261027T080000
DTEND;TZID=America/New_York:20261027T081500
RRULE:FREQ=DAILY;COUNT=10
EXDATE;TZID=America/New_York:20261028T080000,20261030T080000
SUMMARY:Gate check
END:VEVENT
BEGIN:VEVENT
UID:override
DTSTAMP:20261020T120000Z
DTSTART;TZID=America/New_York:20261027T120000
DTEND;TZID=America/New_York:20261027T130000
RRULE:FREQ=DAILY;COUNT=5
SUMMARY:Lunch with Dale
END:VEVENT
BEGIN:VEVENT
UID:override
DTSTAMP:20261020T120000Z
RECURRENCE-ID;TZID=America/New_York:20261029T120000
DTSTART;TZID=America/New_York:20261029T150000
DTEND;TZID=America/New_York:20261029T160000
SUMMARY:Lunch with Dale (moved)
END:VEVENT
BEGIN:VEVENT
UID:windows-zone
DTSTAMP:20261020T120000Z
DTSTART;TZID=Eastern Standard Time:20261102T100000
DTEND;TZID=Eastern Standard Time:20261102T110000
SUMMARY:Quarry walk
END:VEVENT
BEGIN:VEVENT
UID:all-day
DTSTAMP:20261020T120000Z
DTSTART;VALUE=DATE:20261105
DTEND;VALUE=DATE:20261106
SUMMARY:Gravel delivery
END:VEVENT
BEGIN:VEVENT
UID:floating
DTSTAMP:20261020T120000Z
DTSTART:20261106T090000
DTEND:20261106T100000
SUMMARY:Culvert inspection
END:VEVENT
BEGIN:VEVENT
UID:cancelled
DTSTAMP:20261020T120000Z
DTSTART:20261107T150000Z
DTEND:20261107T160000Z
STATUS:CANCELLED
SUMMARY:Called off
END:VEVENT
END:VCALENDAR
`, "\n", "\r\n")

// want are the instants each case comes due at (UTC).
var want = map[string][]string{
	"dst-weekly": {"2026-10-26T13:00:00Z", "2026-10-28T13:00:00Z", "2026-10-30T13:00:00Z", "2026-11-09T14:00:00Z", "2026-11-11T14:00:00Z", "2026-11-13T14:00:00Z",
		"2026-11-23T14:00:00Z", "2026-11-25T14:00:00Z", "2026-11-27T14:00:00Z", "2026-12-07T14:00:00Z", "2026-12-09T14:00:00Z", "2026-12-11T14:00:00Z",
		"2026-12-21T14:00:00Z", "2026-12-23T14:00:00Z"},
	"exdate-list": {"2026-10-27T12:00:00Z", "2026-10-29T12:00:00Z", "2026-10-31T12:00:00Z", "2026-11-01T13:00:00Z", "2026-11-02T13:00:00Z",
		"2026-11-03T13:00:00Z", "2026-11-04T13:00:00Z", "2026-11-05T13:00:00Z"},
	"override":     {"2026-10-27T16:00:00Z", "2026-10-28T16:00:00Z", "2026-10-29T19:00:00Z", "2026-10-30T16:00:00Z", "2026-10-31T16:00:00Z"},
	"windows-zone": {"2026-11-02T15:00:00Z"},
	"all-day":      {"2026-11-05T05:00:00Z"},
	"floating":     {"2026-11-06T14:00:00Z"},
	"cancelled":    nil,
}

type result struct {
	Case string   `json:"case"`
	Pass bool     `json:"pass"`
	Got  []string `json:"got,omitempty"`
}

func main() {
	ny, err := time.LoadLocation("America/New_York")
	must(err)
	now := time.Date(2026, 10, 26, 0, 0, 0, 0, ny)
	end, _ := time.Parse(time.RFC3339, "2026-12-23T14:00:00Z") // the last instance of the longest series
	dir, _ := os.MkdirTemp("", "ical-probe-")
	defer os.RemoveAll(dir)
	s, err := store.Open(filepath.Join(dir, "store.db"), store.DirBlobs{Dir: filepath.Join(dir, "blobs")})
	must(err)
	g, err := grammar.Open(ctx, s)
	must(err)
	s.SetSpeller(g)

	var gets, notModified int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gets++
		const etag = `"probe-1"`
		if r.Header.Get("If-None-Match") == etag {
			notModified++
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
		w.Write([]byte(feed))
	}))
	defer srv.Close()
	c := &feeds.Calendar{L: &feeds.Lander{S: s, Clock: kit.NewClock(now)}, Secrets: &config.Secrets{Path: filepath.Join(dir, "secrets.json")}, HTTP: srv.Client(),
		Usual: func(context.Context) time.Duration { return end.Sub(now) },
		Loc:   func(context.Context) *time.Location { return ny }}
	must(c.Connect(ctx, srv.URL))
	must(c.Tick(ctx, srv.URL))
	must(c.Tick(ctx, srv.URL)) // unchanged: 304, and nothing lands twice

	got := map[string][]string{}
	var written int
	rows, err := s.DB.Query(`SELECT ext FROM heard WHERE source='calendar' ORDER BY ext`)
	must(err)
	for rows.Next() {
		var ext string
		rows.Scan(&ext)
		if strings.HasPrefix(ext, "entry/") {
			written++
			continue
		}
		p := strings.Split(strings.TrimPrefix(ext, "due/"), "/")
		got[p[0]] = append(got[p[0]], p[len(p)-1])
	}
	rows.Close()
	var out []result
	pass := 0
	cases := make([]string, 0, len(want))
	for k := range want {
		cases = append(cases, k)
	}
	slices.Sort(cases)
	for _, k := range cases {
		slices.Sort(got[k])
		ok := slices.Equal(got[k], want[k])
		if ok {
			pass++
		}
		r := result{Case: k, Pass: ok}
		if !ok {
			r.Got = got[k]
		}
		out = append(out, r)
	}
	det := map[string]any{"cases": out, "passed": fmt.Sprintf("%d/%d", pass, len(cases)), "entries_written": written, "gets": gets, "not_modified": notModified}
	b, _ := json.Marshal(det)
	h := sha256.Sum256(b)
	det["same"] = hex.EncodeToString(h[:8])
	j, _ := json.Marshal(det)
	fmt.Println(string(j))
	if pass != len(cases) {
		os.Exit(1)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "probe:", err)
		os.Exit(1)
	}
}
