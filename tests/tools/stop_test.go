package tools_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plebian/server/tools"
	"plebian/tests/kit"
)

// D18 (n.tools): a job whose call stops (its turn's context ends, or the server is gone)
// returns only once its processes are gone: the runner stops the sandbox when the client
// closes its side, and the client returns only on the runner's answer.
func TestStoppedJobReturnsOnceGone(t *testing.T) {
	r := runner(t)
	sock := filepath.Join(t.TempDir(), "runner.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	sctx, stop := context.WithCancel(bg)
	t.Cleanup(stop)
	go r.Serve(sctx, ln)
	mark := "stop-" + filepath.Base(t.TempDir())
	cctx, cancel := context.WithCancel(bg)
	done := make(chan error, 1)
	go func() {
		_, err := tools.Client{Socket: sock}.Do(cctx, tools.Job{Command: "sleep 1000; : " + mark, Write: true, Network: true})
		done <- err
	}()
	alive := func() bool {
		ps, _ := filepath.Glob("/proc/[0-9]*/cmdline")
		for _, p := range ps {
			if b, err := os.ReadFile(p); err == nil && strings.Contains(string(b), mark) && !strings.Contains(string(b), "bwrap") {
				return true
			}
		}
		return false
	}
	kit.Until(t, 10*time.Second, "the job's shell running", alive)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a stopped job's call returned no error")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("waited 10s: the stopped job's call to return (the runner kept the job its client stopped)")
	}
	if alive() {
		t.Fatal("the stopped job's call returned while its process still ran")
	}
}

// D19 (n.tools): a job stopped at any instant of its start, before bwrap has written its
// pid 1 included, is answered once its processes are gone, so its call returns. Killed
// before its child had set --die-with-parent, bwrap left the child blocked in setup
// holding the job's output pipes: the runner never answered and the call never returned.
// The stop is swept
// across the start in steps of 50µs, from 0 to twice a whole `true` job's run here.
func TestJobStoppedInItsStartReturns(t *testing.T) {
	r := runner(t)
	sock := filepath.Join(t.TempDir(), "runner.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	sctx, stop := context.WithCancel(bg)
	t.Cleanup(stop)
	go r.Serve(sctx, ln)
	t0 := time.Now()
	if d := r.Run(bg, tools.Job{Command: "true", Network: true}); d.Exit != 0 {
		t.Fatalf("a true job: %s %s", d.Stderr, d.Error)
	}
	whole := time.Since(t0)
	mark := "stop-start-" + filepath.Base(t.TempDir())
	for off := time.Duration(0); off <= 2*whole; off += 50 * time.Microsecond {
		cctx, cancel := context.WithTimeout(bg, off)
		done := make(chan error, 1)
		go func() {
			_, err := tools.Client{Socket: sock}.Do(cctx, tools.Job{Command: "sleep 1000; : " + mark, Network: true})
			done <- err
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			cancel()
			t.Fatalf("waited 10s: a job stopped %v into its start to return (its sandbox left holding the runner's pipes)", off)
		}
		cancel()
	}
	ps, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, p := range ps {
		if b, err := os.ReadFile(p); err == nil && strings.Contains(string(b), mark) {
			t.Fatalf("a stopped job's process is left: %s", strings.ReplaceAll(string(b), "\x00", " "))
		}
	}
}
