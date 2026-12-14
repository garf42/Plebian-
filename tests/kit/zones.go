package kit

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// zones are the zones whose clock changes a test stands on, each by the rule that ends its
// file in the tz database's 2026e release (a POSIX TZ string). They are the kit's own and
// not the host's, because a release of the database moves a zone's mornings: 2026f took
// Havana's of November 2026 and March 2027. A zone a test names that is not here is the
// host's, and may be asked for nothing a release could move.
var zones = map[string]string{
	"America/Chicago":     "CST6CDT,M3.2.0,M11.1.0",
	"Europe/Berlin":       "CET-1CEST,M3.5.0,M10.5.0/3",
	"America/Santiago":    "<-04>4<-03>,M9.1.6/24,M4.1.6/24",
	"America/Havana":      "CST5CDT,M3.2.0/0,M11.1.0/1",
	"Atlantic/Azores":     "<-01>1<+00>,M3.5.0/0,M10.5.0/1",
	"Australia/Lord_Howe": "<+1030>-10:30<+11>-11,M10.1.0,M4.1.0",
}

// tzif is a TZif file (RFC 9636) that holds a rule and nothing else: no transition, one
// local time type that no moment reads, and the rule as its footer, so the rule is the
// zone's local time in every year.
// shortcut: Go's time moves such a zone's clocks a day late in the years before 1970 (tzset
// takes the second of the day by a remainder that is negative there), and glibc reads the
// file as UTC; give each file a transition at 1970 when a test reads a kit zone before it.
func tzif(rule string) []byte {
	head := append([]byte("TZif2"), make([]byte, 39)...) // magic, version, 15 unused, six counts
	head[39], head[43] = 1, 4                            // one local time type, four bytes of names
	block := append(head, 0, 0, 0, 0, 0, 0, '-', '0', '0', 0)
	return append(append(append([]byte{}, block...), block...), "\n"+rule+"\n"...) // the 32-bit block, the 64-bit one, the footer
}

// Every zone this process loads by name, the server in it and any Go process it starts
// included, is looked for among the kit's before the host's: ZONEINFO names the kit's
// directory, and Go's time reads that variable once, at the first zone loaded by name.
func init() {
	// shortcut: each test process leaves this directory of six small files in the host's
	// temp directory; lay it once per table when that weighs.
	dir, err := os.MkdirTemp("", "plebian-zones-")
	if err != nil {
		panic(err)
	}
	for name, rule := range zones {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			panic(err)
		}
		if err := os.WriteFile(p, tzif(rule), 0o644); err != nil {
			panic(err)
		}
	}
	os.Setenv("ZONEINFO", dir)
	if err := ownZones(); err != nil {
		panic(err) // a package this one imports loaded a zone by name as it started
	}
}

// ownZones is nil when each of the kit's zones, loaded by name, is the kit's rule and not
// the host's file: its clocks differ between January and July in the year of time's zero
// value, long before any place moved them.
func ownZones() error {
	y := time.Time{}.Year()
	for name := range zones {
		loc, err := time.LoadLocation(name)
		if err != nil {
			return err
		}
		_, jan := time.Date(y, time.January, 1, 0, 0, 0, 0, loc).Zone()
		_, jul := time.Date(y, time.July, 1, 0, 0, 0, 0, loc).Zone()
		if jan == jul {
			return fmt.Errorf("%s is the host's zone and not the kit's: in year %d its clocks in July are its clocks in January", name, y)
		}
	}
	return nil
}
