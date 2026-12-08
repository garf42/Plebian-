package seams

import (
	"regexp"
	"testing"
	"time"

	"plebian/server/api"
	"plebian/tests/fixtures/clock"
)

// The day the seam harness's server is on. serve.sh gives the server the zone the fixtures
// name for the server's own turn of the day, once, and at every minute the harness can
// start, that zone's page (the server's DayOf and DayRange) began half a day or more
// before and ends more than eleven hours after, the Etc zones standing a whole hour
// apart: no driver's run reaches the turn.
func TestHarnessServerStandsHalfADayFromItsTurn(t *testing.T) {
	sh := read(t, "serve.sh")
	m := regexp.MustCompile(`\ntz=\$\{PLEBIAN_TZ:-\$\("\$FIXTURE_BIN" zone -cut (\S+)\)\}\n`).FindStringSubmatch(sh)
	if m == nil {
		t.Fatal("serve.sh does not take the server's zone from the fixtures")
	}
	if cut, err := time.ParseDuration(m[1]); err != nil || cut != api.DayCut {
		t.Fatalf("serve.sh names the day's turn as %s; the server turns it at %s", m[1], api.DayCut)
	}
	if n := len(regexp.MustCompile(`"tz":`).FindAllString(sh, -1)); n != 1 || !regexp.MustCompile(`\{"tz":"%s",[^\n]*\\n' "\$tz" `).MatchString(sh) {
		t.Fatal("serve.sh does not write that zone as the server's")
	}
	if n := len(regexp.MustCompile(`\btz=`).FindAllString(sh, -1)); n != 1 {
		t.Fatalf("serve.sh names the server's zone %d times", n)
	}
	day := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	for at := day; at.Before(day.Add(24 * time.Hour)); at = at.Add(time.Minute) {
		zone := clock.FarZone(at, api.DayCut)
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatalf("%s: %v", at.Format("15:04"), err)
		}
		start, end, err := api.DayRange(api.DayOf(at, loc), loc)
		if err != nil {
			t.Fatal(err)
		}
		if at.Sub(start) < 12*time.Hour || end.Sub(at) <= 11*time.Hour {
			t.Fatalf("started at %s UTC the harness's server is in %s, %s into its page and %s from the turn", at.Format("15:04"), zone, at.Sub(start), end.Sub(at))
		}
	}
}
