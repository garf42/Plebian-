package store_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"plebian/server/store"
)

// D12 (n.store), MR-2: a snapshot taken while the store serves is the server account's
// alone from its first byte (TP-T2: the tools user never opens the store, a copy
// included), and it restores to a store whose every sealed turn rebuilds. The copy lands
// in a directory anyone may enter, under a umask that keeps nothing back, while a reader
// watches its mode through the whole copy.
func TestSnapshotOwnerOnly(t *testing.T) {
	dir := t.TempDir()
	s, _ := open(t, dir)
	defer s.Close()
	for i := 0; i < 200; i++ {
		if _, err := s.Seal(ctx, sheet(i), store.TurnMeta{At: "2026-12-02T09:00:00Z"}); err != nil {
			t.Fatal(err)
		}
	}
	// Bulk the store so the copy takes long enough to be watched.
	big := strings.Repeat("the gravel comes Wednesday by the culvert; ", 400)
	for i := 0; i < 2000; i++ {
		if err := s.SetSetting(ctx, "bulk "+strconv.Itoa(i), big); err != nil {
			t.Fatal(err)
		}
	}
	shared := filepath.Join(t.TempDir(), "shared")
	if err := os.MkdirAll(shared, 0o777); err != nil {
		t.Fatal(err)
	}
	os.Chmod(shared, 0o777)
	dst := filepath.Join(shared, "store.db")
	old := syscall.Umask(0)
	defer syscall.Umask(old)

	var seen atomic.Value // the first mode other than 0600 the copy was seen at
	done := make(chan struct{})
	watched := make(chan int)
	go func() {
		n := 0
		for {
			select {
			case <-done:
				watched <- n
				return
			default:
			}
			if fi, err := os.Stat(dst); err == nil {
				n++
				if m := fi.Mode().Perm(); m != 0o600 && seen.Load() == nil {
					seen.Store(m)
				}
			}
		}
	}()
	err := s.Snapshot(ctx, dst)
	close(done)
	n := <-watched
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if m := fi.Mode().Perm(); m != 0o600 {
		t.Fatalf("the snapshot is %v: readable beyond the server's account", m)
	}
	if m := seen.Load(); m != nil {
		t.Fatalf("the snapshot was %v while it was written (seen %d times): readable beyond the server's account before it was whole", m, n)
	}
	if n == 0 {
		t.Fatal("the copy was never seen while it was written: the test watched nothing")
	}
	// MR-2: the copy restores to a store whose every sealed turn rebuilds.
	fresh := t.TempDir()
	os.MkdirAll(filepath.Join(fresh, "data"), 0o700)
	b, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fresh, "data", "store.db"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	r, _ := open(t, fresh)
	defer r.Close()
	turns, _, err := r.Verify(ctx)
	if err != nil || turns != 200 {
		t.Fatalf("the restored snapshot rebuilds %d of 200 sealed turns: %v", turns, err)
	}
}
