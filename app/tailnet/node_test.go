package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plebian/app/tailnet/internal/testnet"
	"tailscale.com/feature/buildfeatures"
)

// waitFor reads status at every change until cond holds, for at most the harness's
// allowance for any reaction.
func waitFor(t *testing.T, what string, cond func(Status) bool) Status {
	t.Helper()
	deadline := time.After(testnet.JoinWait)
	var v int64
	for {
		s := status()
		if cond(s) {
			return s
		}
		next := make(chan int64, 1)
		go func(seen int64) { next <- wait(seen) }(v)
		select {
		case v = <-next:
		case <-deadline:
			t.Fatalf("%s: not within %v; status %+v", what, testnet.JoinWait, s)
		}
	}
}

func running(s Status) bool { return s.State == "Running" && s.Socket }

// get makes one HTTP request written by hand onto conn and returns the reply's body.
func get(conn net.Conn, path string) (string, error) {
	conn.SetDeadline(time.Now().Add(testnet.JoinWait))
	if _, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: box\r\n\r\n", path); err != nil {
		return "", err
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

func want(path string) string { return fmt.Sprintf("{\"path\":%q}\n", path) }

// The node uploads no logs: the code is not linked (ts_omit_logtail), and the Hostinfo it
// sends control says so. Run under build.sh's tags (build.sh test).
func TestNoLogUpload(t *testing.T) {
	if buildfeatures.HasLogTail {
		t.Fatal("logtail is linked: run the tests with build.sh test")
	}
	tn, c := node1(t, false)
	if err := start(c); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running", running)
	seen := false
	for _, n := range tn.Control.AllNodes() {
		if n.Hostinfo.Hostname() == c.Hostname {
			seen = true
			if !n.Hostinfo.NoLogsNoSupport() {
				t.Fatalf("control was not told the node uploads no logs: %v", n.Hostinfo)
			}
		}
	}
	if !seen {
		t.Fatal("control has no node named phone")
	}
}

func node1(t *testing.T, requireAuth bool) (*testnet.Net, Config) {
	t.Helper()
	tn := testnet.Start(t, requireAuth, t.TempDir())
	dir := t.TempDir()
	c := Config{Dir: filepath.Join(dir, "state"), Hostname: "phone", Control: tn.Control.BaseURL(),
		Socket: filepath.Join(dir, "box.sock"), Target: tn.Box}
	t.Cleanup(stop)
	return tn, c
}

// (a) Requests written to the socket reach the box and their replies return, with two
// connections open at once, answered in the order opposite to their opening.
func TestForward(t *testing.T) {
	_, c := node1(t, false)
	if err := start(c); err != nil {
		t.Fatal(err)
	}
	if err := start(c); err != nil { // the second engine's start in the same process
		t.Fatalf("start again: %v", err)
	}
	waitFor(t, "running with the socket", running)
	a, err := net.Dial("unix", c.Socket)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := net.Dial("unix", c.Socket)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	for _, x := range []struct {
		conn net.Conn
		path string
	}{{b, "/echo/b"}, {a, "/echo/a"}, {b, "/echo/b2"}} {
		got, err := get(x.conn, x.path)
		if err != nil || got != want(x.path) {
			t.Fatalf("%s through the socket: %q, %v", x.path, got, err)
		}
	}
	if s := status(); s.TargetDial != "ok" || s.TargetOnline == nil || len(s.Addresses) == 0 { // testcontrol reports no peer online
		t.Errorf("status after forwarding: %+v", s)
	}
}

// (b), (c), (d): before the node runs, status says so and the socket is absent; the
// login URL in status, completed, brings it to Running; stopped and started again
// from its stored state it runs with no new login.
func TestLoginPath(t *testing.T) {
	tn, c := node1(t, true)
	if err := start(c); err != nil {
		t.Fatal(err)
	}
	s := waitFor(t, "a login URL in status", func(s Status) bool { return s.Login != "" })
	if s.State == "Running" || s.Socket {
		t.Fatalf("status before login: %+v", s)
	}
	// Absent, so a dial fails at once (ENOENT) rather than waiting on the node.
	if _, err := net.Dial("unix", c.Socket); err == nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the socket before login: dial %v", err)
	}
	if !tn.Control.CompleteAuth(s.Login) {
		t.Fatalf("control knows no login at %s", s.Login)
	}
	waitFor(t, "running after the login", running)
	conn, err := net.Dial("unix", c.Socket)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := get(conn, "/echo/1"); got != want("/echo/1") {
		t.Fatalf("after login: %q, %v", got, err)
	}
	conn.Close()

	stop()
	if _, err := os.Stat(c.Socket); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the socket after stop: %v", err)
	}
	if s := status(); s.State != "NoState" {
		t.Fatalf("status after stop: %+v", s)
	}
	if err := start(c); err != nil {
		t.Fatal(err)
	}
	s = waitFor(t, "running from the stored state", func(s Status) bool { return running(s) || s.Login != "" })
	if s.Login != "" {
		t.Fatalf("the restart asked for a login: %+v", s)
	}
	conn, err = net.Dial("unix", c.Socket)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if got, err := get(conn, "/echo/2"); got != want("/echo/2") {
		t.Fatalf("after restart: %q, %v", got, err)
	}
}

// hostNetwork is this host's interfaces in setInterfaces' form, as the Kotlin side
// sends the phone's.
func hostNetwork(t *testing.T) []byte {
	ifs, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	var nw Network
	for _, i := range ifs {
		f := Iface{Name: i.Name, Index: i.Index, MTU: i.MTU, Up: i.Flags&net.FlagUp != 0,
			Loopback: i.Flags&net.FlagLoopback != 0, P2P: i.Flags&net.FlagPointToPoint != 0, Multicast: i.Flags&net.FlagMulticast != 0}
		as, _ := i.Addrs()
		for _, a := range as {
			f.Addrs = append(f.Addrs, a.String())
		}
		nw.Interfaces = append(nw.Interfaces, f)
	}
	b, _ := json.Marshal(nw)
	return b
}

// (e) The network goes away and comes back, each time told by setInterfaces and a
// poke: the socket goes while there is no network (a client takes the ordinary route
// at once) and the forward is restored when it returns.
func TestPoke(t *testing.T) {
	_, c := node1(t, false)
	if err := start(c); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running", running)
	if err := setInterfaces([]byte(`{"interfaces":[]}`)); err != nil {
		t.Fatal(err)
	}
	if err := poke(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "no network and no socket after the poke", func(s Status) bool { return !s.Network && !s.Socket })
	if err := setInterfaces(hostNetwork(t)); err != nil {
		t.Fatal(err)
	}
	if err := poke(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the forward back after the poke", func(s Status) bool { return s.Network && running(s) })
	conn, err := net.Dial("unix", c.Socket)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if got, err := get(conn, "/echo/back"); got != want("/echo/back") {
		t.Fatalf("after the network returned: %q, %v", got, err)
	}
}

// (f) The socket file admits its owner only.
func TestSocketMode(t *testing.T) {
	_, c := node1(t, false)
	if err := start(c); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running", running)
	fi, err := os.Stat(c.Socket)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Type() != os.ModeSocket || fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode %v", fi.Mode())
	}
}

// Refused arguments are refused, and status says why.
func TestRefusals(t *testing.T) {
	if err := record(start(Config{Dir: t.TempDir(), Hostname: "phone", Socket: "s", Target: "box:80"})); err == nil {
		t.Fatal("a target that is not ip:port was taken")
	}
	if s := status(); s.State != "NoState" || !strings.Contains(s.Error, "target") {
		t.Fatalf("status after a refusal: %+v", s)
	}
	if err := setInterfaces([]byte(`{"interfaces":[{"name":"x","addrs":["nope"]}]}`)); err == nil {
		t.Fatal("a bad address was taken")
	}
	if poke() == nil || setTarget("100.64.0.1:80") == nil {
		t.Fatal("a call with no node was taken")
	}
}
