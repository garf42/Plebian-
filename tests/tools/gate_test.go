package tools_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"plebian/server/browser"
	"plebian/server/tools"
	"plebian/tests/kit"
)

// G016: Chromium's DevTools listens on the host's loopback with no credentials, and a
// sandbox job given the network shares the host's network, loopback included. The one
// gate (tools.Loopback) keeps them apart in time: a networked job passes it in
// Client.Do, the browser in browser.Launch, and at no instant do both hold it.

// fakeRunner answers the runner's socket: a library read gets a catalog holding the
// script "tides"; every other job is recorded and, while hold is open, answered only
// once hold is closed.
type fakeRunner struct {
	sock string
	mu   sync.Mutex
	jobs []tools.Job
	got  chan tools.Job
	hold chan struct{}
}

func newFakeRunner(t *testing.T) *fakeRunner {
	f := &fakeRunner{sock: filepath.Join(t.TempDir(), "runner.sock"), got: make(chan tools.Job, 16)}
	ln, err := net.Listen("unix", f.sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				var j tools.Job
				if json.NewDecoder(c).Decode(&j) != nil {
					return
				}
				if j.Library {
					b, _ := json.Marshal(tools.Catalog{Scripts: []tools.Script{{Name: "tides", Description: "Print the day's tide table."}}})
					json.NewEncoder(c).Encode(tools.Done{Stdout: b})
					return
				}
				f.mu.Lock()
				f.jobs = append(f.jobs, j)
				hold := f.hold
				f.mu.Unlock()
				f.got <- j
				if hold != nil {
					<-hold
				}
				json.NewEncoder(c).Encode(tools.Done{Stdout: []byte("ran")})
			}()
		}
	}()
	return f
}

func (f *fakeRunner) networked() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, j := range f.jobs {
		if j.Network {
			n++
		}
	}
	return n
}

// D14, D15 (n.tools): while the browser holds the gate, no networked job reaches the
// runner, whichever caller hands it over: `run`, a library script run by `use`, or a
// caller holding only the client (the mechanic's way); a job without the network goes on.
func TestNetworkedJobsRefusedWhileBrowserOpen(t *testing.T) {
	f := newFakeRunner(t)
	c := tools.Client{Socket: f.sock}
	release, err := tools.Loopback.Browser()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release.Release)
	run := tools.Shell{Write: true, Runner: c, Secrets: none{}}
	res, err := run.Run(bg, json.RawMessage(`{"command":"curl http://127.0.0.1:9222/json/list","network":true}`))
	if err != nil || res.Exit == 0 || !strings.Contains(string(res.Reading), "browser is open") {
		t.Fatalf("a networked run with the browser open: %v %q", err, res.Reading)
	}
	use := &tools.Use{Runner: c, Secrets: none{}}
	use.Refresh(bg)
	res, err = use.Run(bg, json.RawMessage(`{"name":"tides","network":true}`))
	if err != nil || res.Exit == 0 || !strings.Contains(string(res.Reading), "browser is open") || f.networked() != 0 {
		t.Fatalf("a networked library script with the browser open: %v %q; networked jobs at the runner %d", err, res.Reading, f.networked())
	}
	if _, err := c.Do(bg, tools.Job{Command: "curl http://127.0.0.1:9222/json/list", Write: true, Network: true}); !errors.Is(err, tools.ErrBrowserOpen) || f.networked() != 0 {
		t.Fatalf("a networked job handed to the client with the browser open: %v; networked jobs at the runner %d", err, f.networked())
	}
	if res, err := run.Run(bg, json.RawMessage(`{"command":"true"}`)); err != nil || string(res.Reading) != "ran" {
		t.Fatalf("a run without the network with the browser open: %v %q", err, res.Reading)
	}
	release.Release()
	if res, err := use.Run(bg, json.RawMessage(`{"name":"tides","network":true}`)); err != nil || string(res.Reading) != "ran" || f.networked() != 1 {
		t.Fatalf("a networked library script with the browser closed: %v %q", err, res.Reading)
	}
}

// fakeChrome is a stand-in for Chromium that records its start, waits on the fifo
// <profile>/go when there is one, then writes DevToolsActivePort as Chromium does.
func fakeChrome(t *testing.T) string {
	p := filepath.Join(t.TempDir(), "chrome")
	os.WriteFile(p, []byte(`#!/bin/sh
for a; do case "$a" in --user-data-dir=*) d="${a#--user-data-dir=}";; esac; done
touch "$d/started"
[ -p "$d/go" ] && cat "$d/go" >/dev/null
printf '9\n/devtools/browser/fake\n' > "$d/DevToolsActivePort"
exec sleep 1000
`), 0o755)
	return p
}

// D16 (n.tools, n.browser): a networked job already running when the browser is asked
// to open: the browser is refused, and Chromium never starts, until the job has ended.
func TestBrowserRefusedWhileNetworkedJobRuns(t *testing.T) {
	f := newFakeRunner(t)
	f.hold = make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := tools.Client{Socket: f.sock}.Do(bg, tools.Job{Command: "curl http://127.0.0.1:9222/json/list", Write: true, Network: true})
		done <- err
	}()
	<-f.got // the runner has the job
	bin, profile := fakeChrome(t), t.TempDir()
	if c, err := browser.Launch(bg, bin, profile); !errors.Is(err, tools.ErrNetworked) {
		if c != nil {
			c.Close()
		}
		t.Fatalf("the browser opened while a networked job ran: %v", err)
	}
	if _, err := os.Stat(filepath.Join(profile, "started")); err == nil {
		t.Fatal("Chromium started while a networked job ran")
	}
	close(f.hold)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	c, err := browser.Launch(bg, bin, profile)
	if err != nil {
		t.Fatalf("the job ended, the browser still refused: %v", err)
	}
	c.Close()
	kit.Until(t, 10*time.Second, "the gate free once the browser exited", func() bool {
		r, err := tools.Loopback.Job()
		if err == nil {
			r()
		}
		return err == nil
	})
}

// D17 (n.tools, n.browser): the browser holds the gate from before Chromium starts, not
// from when its DevTools is open: a networked job asked for while Chromium is starting
// is refused. Chromium is held mid-start on a fifo, so the race is driven, not slept.
func TestJobRefusedWhileBrowserStarts(t *testing.T) {
	f := newFakeRunner(t)
	bin, profile := fakeChrome(t), t.TempDir()
	fifo := filepath.Join(profile, "go")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	launched := make(chan *browser.Chrome, 1)
	go func() {
		c, err := browser.Launch(bg, bin, profile)
		if err != nil {
			t.Error(err)
		}
		launched <- c
	}()
	t.Cleanup(func() { // a failed run leaves no stand-in behind: let it start, then close it
		if w, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close()
		}
		select {
		case c := <-launched:
			if c != nil {
				c.Close()
			}
		case <-time.After(10 * time.Second):
		}
	})
	kit.Until(t, 10*time.Second, "Chromium started", func() bool {
		_, err := os.Stat(filepath.Join(profile, "started"))
		return err == nil
	})
	_, err := tools.Client{Socket: f.sock}.Do(bg, tools.Job{Command: "curl http://127.0.0.1:9222/json/list", Write: true, Network: true})
	if !errors.Is(err, tools.ErrBrowserOpen) || f.networked() != 0 {
		t.Fatalf("a networked job while Chromium started: %v; networked jobs at the runner %d", err, f.networked())
	}
	w, err := os.OpenFile(fifo, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	c := <-launched
	launched <- nil // the cleanup finds it closed already
	if c == nil {
		t.FailNow()
	}
	c.Close()
	kit.Until(t, 10*time.Second, "a networked job reaching the runner once the browser exited", func() bool {
		_, err := tools.Client{Socket: f.sock}.Do(bg, tools.Job{Command: "true", Write: true, Network: true})
		return err == nil && f.networked() == 1
	})
}

// D18 (n.tools): a networked job whose call stops (its turn's context ends, or the server
// is gone) holds the gate until its processes are gone: the runner stops the sandbox when
// the client closes its side, and the client lets the gate go only on the runner's answer.
func TestStoppedJobHoldsGateUntilGone(t *testing.T) {
	r := runner(t)
	sock := filepath.Join(t.TempDir(), "runner.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	sctx, stop := context.WithCancel(bg)
	t.Cleanup(stop)
	go r.Serve(sctx, ln)
	mark := "g016-" + filepath.Base(t.TempDir())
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
	if r, err := tools.Loopback.Browser(); err == nil {
		r.Release()
		t.Fatal("the browser took the gate while a networked job ran")
	}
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
		t.Fatal("the gate was let go while the stopped job's process still ran")
	}
	rel, err := tools.Loopback.Browser()
	if err != nil {
		t.Fatalf("the job is gone, the browser still refused: %v", err)
	}
	rel.Release()
}

// D19 (n.tools): a job stopped at any instant of its start, before bwrap has written its
// pid 1 included, is answered once its processes are gone, so its call returns and a
// networked job's side of the gate is let go. Killed before its child had set
// --die-with-parent, bwrap left the child blocked in setup holding the job's output
// pipes: the runner never answered and the gate stayed held for good. The stop is swept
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
	mark := "g016-start-" + filepath.Base(t.TempDir())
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
		rel, err := tools.Loopback.Browser()
		if err != nil {
			t.Fatalf("a job stopped %v into its start returned, the gate still held: %v", off, err)
		}
		rel.Release()
	}
	ps, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, p := range ps {
		if b, err := os.ReadFile(p); err == nil && strings.Contains(string(b), mark) {
			t.Fatalf("a stopped job's process is left: %s", strings.ReplaceAll(string(b), "\x00", " "))
		}
	}
}
