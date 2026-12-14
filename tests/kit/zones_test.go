package kit

import (
	"testing"
	"time"
)

// n.proof D116: the zones whose clock changes the tests stand on are the kit's own rules,
// whatever tz database the host carries, and in each the year the tests read has its two
// mornings.
func TestZonesAreTheKitsOwn(t *testing.T) {
	if err := ownZones(); err != nil {
		t.Fatal(err)
	}
	for name := range zones {
		loc, _ := time.LoadLocation(name)
		if c := ZoneChanges(loc, 2027); len(c) != 2 {
			t.Errorf("%s moves its clocks on %d mornings of 2027, want 2: %v", name, len(c), c)
		}
	}
}
