package main

import (
	"bufio"
	"context"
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
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/netmon"
	"tailscale.com/tailcfg"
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
		Sockets: filepath.Join(dir, "sockets"), Target: tn.Box}
	t.Cleanup(stop)
	return tn, c
}

// sock is the socket a connection to target goes through.
func sock(c Config, target string) string { return filepath.Join(c.Sockets, target) }

// ends reads conn until it ends, for at most the harness's allowance.
func ends(t *testing.T, conn net.Conn, what string) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(testnet.JoinWait))
	if _, err := io.Copy(io.Discard, conn); err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			t.Fatalf("%s: the forwarded connection is still open after %v", what, testnet.JoinWait)
		}
	}
}

// forwarded opens a connection through the socket and has one exchange on it.
func forwarded(t *testing.T, c Config, path string) net.Conn {
	t.Helper()
	conn, err := net.Dial("unix", sock(c, c.Target))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if got, err := get(conn, path); got != want(path) {
		t.Fatalf("%s through the socket: %q, %v", path, got, err)
	}
	return conn
}

// boxID is the box's node in control, and phone the node key of the node under test.
func boxID(t *testing.T, tn *testnet.Net) tailcfg.NodeID {
	for _, n := range tn.Control.AllNodes() {
		if n.Hostinfo.Hostname() == "box" {
			return n.ID
		}
	}
	t.Fatal("control has no box")
	return 0
}

func phone(t *testing.T) *ipnstate.PeerStatus {
	st, err := cur.lc.StatusWithoutPeers(context.Background())
	if err != nil || st.Self == nil {
		t.Fatalf("own status: %v", err)
	}
	return st.Self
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
	a, err := net.Dial("unix", sock(c, c.Target))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := net.Dial("unix", sock(c, c.Target))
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
	// testcontrol gives no Online word (its AllOnline is off), so target_online is absent.
	if s := status(); s.TargetDial != "ok" || !s.TargetPeer || s.TargetOnline != nil || len(s.Addresses) == 0 {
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
	if _, err := net.Dial("unix", sock(c, c.Target)); err == nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the socket before login: dial %v", err)
	}
	if !tn.Control.CompleteAuth(s.Login) {
		t.Fatalf("control knows no login at %s", s.Login)
	}
	waitFor(t, "running after the login", running)
	conn, err := net.Dial("unix", sock(c, c.Target))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := get(conn, "/echo/1"); got != want("/echo/1") {
		t.Fatalf("after login: %q, %v", got, err)
	}
	conn.Close()

	stop()
	if _, err := os.Stat(sock(c, c.Target)); !errors.Is(err, os.ErrNotExist) {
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
	conn, err = net.Dial("unix", sock(c, c.Target))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if got, err := get(conn, "/echo/2"); got != want("/echo/2") {
		t.Fatalf("after restart: %q, %v", got, err)
	}
}

// The test tailnet as A27 runs it for an emulator (cmd/testnet -auth -host): the login
// URL names the phone's name for the host, a GET of it signs the node in, as the phone's
// browser does, and the DERP region still serves a node that reaches it by 127.0.0.1.
// Here "localhost" stands in for the emulator's 10.0.2.2.
func TestLoginByBrowser(t *testing.T) {
	tn := testnet.StartWith(t, testnet.Options{RequireAuth: true, Host: "localhost", Dir: t.TempDir()})
	if got := len(tn.Control.DERPMap.Regions[1].Nodes); got != 2 {
		t.Fatalf("DERP nodes: %d", got)
	}
	dir := t.TempDir()
	c := Config{Dir: filepath.Join(dir, "state"), Hostname: "phone", Control: tn.Control.BaseURL(),
		Sockets: filepath.Join(dir, "sockets"), Target: tn.Box}
	t.Cleanup(stop)
	if err := start(c); err != nil {
		t.Fatal(err)
	}
	s := waitFor(t, "a login URL in status", func(s Status) bool { return s.Login != "" })
	if !strings.HasPrefix(s.Login, "http://localhost:") {
		t.Fatalf("login URL %q does not name the phone's host", s.Login)
	}
	r, err := http.Get(s.Login)
	if err != nil || r.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %v %v", s.Login, r, err)
	}
	r.Body.Close()
	waitFor(t, "running after the browser's sign-in", running)
	forwarded(t, c, "/echo/1")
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
	conn, err := net.Dial("unix", sock(c, c.Target))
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
	fi, err := os.Stat(sock(c, c.Target))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Type() != os.ModeSocket || fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode %v", fi.Mode())
	}
}

// Refused arguments are refused, and status says why. A target must be an ip:port in
// Tailscale's own ranges, written as netip writes it.
func TestRefusals(t *testing.T) {
	for _, target := range []string{"box:80", "127.0.0.1:80", "192.168.1.5:80", "100.064.0.1:80"} {
		if err := record(start(Config{Dir: t.TempDir(), Hostname: "phone", Sockets: t.TempDir(), Target: target})); err == nil {
			t.Fatalf("target %s was taken", target)
		}
		if s := status(); s.State != "NoState" || !strings.Contains(s.Error, "target") {
			t.Fatalf("status after a refusal: %+v", s)
		}
	}
	if err := setInterfaces([]byte(`{"interfaces":`)); err == nil {
		t.Fatal("malformed JSON was taken")
	}
	if poke() == nil || setTarget("100.64.0.1:80") == nil {
		t.Fatal("a call with no node was taken")
	}
}

// One entry the node cannot read is left out and named; the rest of the network is
// taken, so the node is not left with none.
func TestOddEntrySkipped(t *testing.T) {
	t.Cleanup(func() { ifMu.Lock(); fed, isFed = nil, false; ifMu.Unlock() })
	err := setInterfaces([]byte(`{"interfaces":[{"name":"wlan0","up":true,"addrs":["192.168.1.5/24","192.168.1.6/99"]},{"name":"","up":true}],"gateway":"nope"}`))
	if err == nil || !strings.Contains(err.Error(), "wlan0") || !strings.Contains(err.Error(), "no name") || !strings.Contains(err.Error(), "gateway") {
		t.Fatalf("what was left out is not named: %v", err)
	}
	ifs, _ := interfaces()
	if len(ifs) != 1 || ifs[0].Name != "wlan0" || len(ifs[0].AltAddrs) != 1 || ifs[0].AltAddrs[0].String() != "192.168.1.5/24" {
		t.Fatalf("the readable rest was not taken: %+v", ifs)
	}
}

// A target no peer holds gets no socket, so nothing can be forwarded towards it; pointed
// back at the box, the node forwards there again, and a connection to the old target
// ends when the target changes.
func TestTargetHeldByAPeer(t *testing.T) {
	_, c := node1(t, false)
	if err := start(c); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running", running)
	conn := forwarded(t, c, "/echo/before")
	const nobody = "100.64.99.99:80" // in Tailscale's range, held by no node here
	if err := setTarget(nobody); err != nil {
		t.Fatal(err)
	}
	if s := status(); s.Socket || s.TargetPeer || s.Target != nobody {
		t.Fatalf("a target no peer holds: %+v", s)
	}
	for _, p := range []string{sock(c, nobody), sock(c, c.Target)} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s with the target held by no peer: %v", p, err)
		}
	}
	ends(t, conn, "the target changed")
	if err := setTarget(c.Target); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the box's socket back", running)
	forwarded(t, c, "/echo/after")
}

// Control reporting the box offline, or dropping it from the netmap, takes the socket
// away and ends the connections already forwarded; back online, the socket returns.
func TestBoxOfflineOrGone(t *testing.T) {
	tn, c := node1(t, false)
	if err := start(c); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running", running)
	id, me := boxID(t, tn), phone(t).PublicKey
	send := func(mr *tailcfg.MapResponse) {
		if !tn.Control.AddRawMapResponse(me, mr) {
			t.Fatal("control has no map session with the node")
		}
	}
	off, on := false, true

	conn := forwarded(t, c, "/echo/1")
	send(&tailcfg.MapResponse{PeersChangedPatch: []*tailcfg.PeerChange{{NodeID: id, Online: &off}}})
	waitFor(t, "no socket with the box offline", func(s Status) bool { return !s.Socket && s.TargetOnline != nil && !*s.TargetOnline })
	ends(t, conn, "the box offline")

	send(&tailcfg.MapResponse{PeersChangedPatch: []*tailcfg.PeerChange{{NodeID: id, Online: &on}}})
	waitFor(t, "the socket back with the box online", running)
	conn = forwarded(t, c, "/echo/2")

	send(&tailcfg.MapResponse{PeersRemoved: []tailcfg.NodeID{id}})
	waitFor(t, "no socket with the box gone", func(s Status) bool { return !s.Socket && !s.TargetPeer })
	ends(t, conn, "the box gone")
}

// The backend leaving Running ends the connections already forwarded.
func TestNotRunningEndsForwards(t *testing.T) {
	_, c := node1(t, false)
	if err := start(c); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running", running)
	conn := forwarded(t, c, "/echo/1")
	if _, err := cur.lc.EditPrefs(context.Background(), &ipn.MaskedPrefs{WantRunningSet: true}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "stopped, no socket", func(s Status) bool { return s.State != "Running" && !s.Socket })
	ends(t, conn, "the backend left Running")
}

// A box that goes silent without control hearing of it (power lost): a connection made
// meanwhile ends within tsdial's peer dial timeout instead of hanging in netstack's
// retries, and status says why.
func TestSilentBoxDialBounded(t *testing.T) {
	tn, c := node1(t, false)
	if err := start(c); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running", running)
	tn.Silence()
	conn, err := net.Dial("unix", sock(c, c.Target))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ends(t, conn, "dialing a silent box")
	if s := status(); s.TargetDial == "ok" || s.TargetDial == "" {
		t.Fatalf("status after the dial failed: %+v", s)
	}
}

// A poke with nothing changed wakes nothing: the monitor reads the interfaces again
// but calls no one (netmon Poll). Each step waits for the monitor to have read, as
// the monitor handles one change at a time.
func TestPokeWithoutChange(t *testing.T) {
	_, c := node1(t, false)
	if err := start(c); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running", running)
	reads := make(chan struct{}, 64)
	netmon.RegisterInterfaceGetter(func() ([]netmon.Interface, error) {
		reads <- struct{}{}
		return interfaces()
	})
	t.Cleanup(func() { netmon.RegisterInterfaceGetter(interfaces) })
	calls := make(chan bool, 64)
	unreg := cur.srv.Sys().NetMon.Get().RegisterChangeCallback(func(d *netmon.ChangeDelta) { calls <- d.AnyInterfaceUp() })
	defer unreg()
	read := func() {
		select {
		case <-reads:
		case <-time.After(testnet.JoinWait):
			t.Fatal("the monitor did not read the interfaces")
		}
	}
	call := func(up bool) {
		select {
		case got := <-calls:
			if got != up {
				t.Fatalf("a change callback with an interface up=%v before the change to up=%v", got, up)
			}
		case <-time.After(testnet.JoinWait):
			t.Fatalf("no change callback for up=%v", up)
		}
	}
	drain := func() {
		for len(reads) > 0 {
			<-reads
		}
	}

	setInterfaces([]byte(`{"interfaces":[]}`))
	drain()
	poke()
	call(false)
	drain()
	poke() // nothing changed
	read()
	setInterfaces(hostNetwork(t))
	poke()
	call(true) // the first call after the unchanged poke is the change, not a forced one
}
