package audio_test

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"plebian/server/audio"
	"plebian/server/store"
	"plebian/tests/kit"
)

// A stretch keeps the taps and the ribbon's minutes of its span, to the nanosecond, though
// kept times drop their trailing zeros ("…T10:04:00Z", "…T10:00:00.52Z") and so differ in
// width.
func TestResolveKeepsItsSpan(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "store.db"), store.DirBlobs{Dir: filepath.Join(dir, "blobs")})
	if err != nil {
		t.Fatal(err)
	}
	at := func(min, sec, ms int) time.Time { return time.Date(2026, 12, 3, 10, min, sec, ms*1e6, time.UTC) }
	start, end := at(0, 30, 500), at(4, 0, 300)
	taps := map[time.Time]bool{at(0, 30, 480): false, at(0, 30, 520): true, at(4, 0, 0): true, at(4, 0, 300): true, at(4, 0, 320): false}
	for tm := range taps {
		s.DB.ExecContext(ctx, `INSERT INTO taps(at, how) VALUES(?, 'omi')`, tm.Format(time.RFC3339Nano))
	}
	minutes := map[string]bool{"2026-12-03T09:59:00Z": false, "2026-12-03T10:00:00Z": true, "2026-12-03T10:04:00Z": true, "2026-12-03T10:05:00Z": false}
	for m := range minutes {
		s.DB.ExecContext(ctx, `INSERT INTO speech(minute, seconds) VALUES(?, 1)`, m)
	}
	audio.Resolve(ctx, s, 7, start, end)
	var wrong []string
	for tm, in := range taps {
		var id *int64
		s.DB.QueryRowContext(ctx, `SELECT stretch FROM taps WHERE at=?`, tm.Format(time.RFC3339Nano)).Scan(&id)
		if (id != nil) != in {
			wrong = append(wrong, fmt.Sprintf("tap %s kept=%v", tm.Format(time.RFC3339Nano), id != nil))
		}
	}
	for m, in := range minutes {
		var id *int64
		s.DB.QueryRowContext(ctx, `SELECT stretch FROM speech WHERE minute=?`, m).Scan(&id)
		if (id != nil) != in {
			wrong = append(wrong, fmt.Sprintf("minute %s kept=%v", m, id != nil))
		}
	}
	sort.Strings(wrong)
	if len(wrong) > 0 {
		t.Fatalf("the stretch %s to %s kept the wrong ones: %v", start.Format(time.RFC3339Nano), end.Format(time.RFC3339Nano), wrong)
	}
}

// A stretch keeps exactly the taps from its start to its end, as time.Time compares them,
// for taps and ends of every width (0 to 9 fractional digits) in the ends' seconds and the
// seconds either side of them, an end in the same second as the start among them.
func TestResolveEveryWidth(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "store.db"), store.DirBlobs{Dir: filepath.Join(dir, "blobs")})
	if err != nil {
		t.Fatal(err)
	}
	sec := func(min, sec int) time.Time { return time.Date(2026, 12, 3, 10, min, sec, 0, time.UTC) }
	taps := kit.Widths(sec(0, 29), sec(0, 30), sec(0, 31), sec(3, 59), sec(4, 0), sec(4, 1))
	for _, tm := range taps {
		s.DB.ExecContext(ctx, `INSERT INTO taps(at, how) VALUES(?, 'omi')`, tm.Format(time.RFC3339Nano))
	}
	var wrong []string
	for _, start := range kit.Widths(sec(0, 30)) {
		for _, end := range kit.Widths(sec(0, 30), sec(4, 0)) {
			s.DB.ExecContext(ctx, `UPDATE taps SET stretch=NULL`)
			audio.Resolve(ctx, s, 7, start, end)
			for _, tm := range taps {
				var id *int64
				s.DB.QueryRowContext(ctx, `SELECT stretch FROM taps WHERE at=?`, tm.Format(time.RFC3339Nano)).Scan(&id)
				if in := !tm.Before(start) && !tm.After(end); (id != nil) != in {
					wrong = append(wrong, fmt.Sprintf("%s to %s: tap %s kept=%v", start.Format(time.RFC3339Nano), end.Format(time.RFC3339Nano), tm.Format(time.RFC3339Nano), id != nil))
				}
			}
		}
	}
	if len(wrong) > 0 {
		t.Fatalf("%d of the stretches' taps kept wrong, the first: %v", len(wrong), wrong[:min(len(wrong), 3)])
	}
}
