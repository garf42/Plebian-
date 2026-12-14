package ops_test

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"plebian/server/config"
	"plebian/server/ops"
	"plebian/tests/kit"
)

// G302: the night's page cut is the tick the door's certificate is renewed on (Backup.Cut),
// and it runs at each cut whether or not backups are set; nothing runs it between cuts.
func TestCutRunsAtPageCut(t *testing.T) {
	clk := kit.NewClock(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC))
	var cuts atomic.Int32
	b := &ops.Backup{Clock: clk, Secrets: &config.Secrets{Path: filepath.Join(t.TempDir(), "secrets.json")},
		Loc: func(context.Context) *time.Location { return time.UTC }, Cut: func(context.Context) { cuts.Add(1) }}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)
	wait := func(n int32) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for clk.Waiting() == 0 || cuts.Load() != n {
			if time.Now().After(deadline) {
				t.Fatalf("%d cuts, want %d", cuts.Load(), n)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	wait(0)
	clk.Advance(59 * time.Minute)
	wait(0)
	clk.Advance(time.Minute) // 4 am: the page cut
	wait(1)
	clk.Advance(23 * time.Hour)
	wait(1)
	clk.Advance(time.Hour)
	wait(2)
}
