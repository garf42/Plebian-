// The app's own tailnet node (G301): tsnet, userspace only, no TUN and no VpnService.
// Nothing on the phone is routed through it. A unix socket in app-private storage is
// the one way in: each connection accepted there is forwarded over the tailnet, and
// only the tailnet, to the paired box's address. The socket is named after that
// address (<sockets>/<ip:port>) and exists only while the node can carry a connection
// there: backend Running, an interface up, and a peer in the netmap holding the address
// that control does not report offline. A client that finds it absent or refused knows
// at once, and a connection already forwarded ends when the node stops carrying.
//
// One node per process: the foreground service's engine and the UI's engine share
// the process, and start is idempotent.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/envknob"
	"tailscale.com/ipn"
	"tailscale.com/net/netmon"
	"tailscale.com/net/tsaddr"
	"tailscale.com/syncs"
	"tailscale.com/tsnet"
	"tailscale.com/wgengine/netstack"
)

// main is never run: the package is built -buildmode=c-shared (export.go).
func main() {}

// Config is what start takes.
type Config struct {
	Dir      string // state directory: app-private, excluded from backup
	Hostname string
	Control  string // control server URL; empty = Tailscale's
	Sockets  string // directory of the unix socket, which is named after the target
	Target   string // the box's tailnet ip:port
}

type node struct {
	cfg    Config
	srv    *tsnet.Server
	lc     *local.Client
	ctx    context.Context
	cancel context.CancelFunc
	unreg  func()

	mu       sync.Mutex
	target   string
	running  bool
	up       bool
	held     bool                  // a peer in the netmap holds the target's address
	online   *bool                 // control's word on that peer; nil when it gives none
	ln       net.Listener          // listening at sock while the node carries and has a network
	sock     string                // the listener's path
	conns    map[net.Conn]struct{} // both ends of every forwarded connection
	lastDial string                // "" before the first forward, "ok", or the dial error
}

// peerDialTimeout bounds a forward's connect to the box: the timeout tsdial gives its
// own dialer of tailnet peers (net/tsdial/tsdial.go getPeerDialer, v1.106.1).
const peerDialTimeout = 30 * time.Second

var (
	nodeMu sync.Mutex // serialises start, stop and the node pointer
	cur    *node

	// Every change a status reader could see bumps the version; wait blocks on it.
	verMu   sync.Mutex
	verCond = sync.NewCond(&verMu)
	version int64
)

func bump() {
	verMu.Lock()
	version++
	verMu.Unlock()
	verCond.Broadcast()
}

// wait blocks until the version differs from seen and returns it.
func wait(seen int64) int64 {
	verMu.Lock()
	defer verMu.Unlock()
	for version == seen {
		verCond.Wait()
	}
	return version
}

// validTarget takes "" (not paired) or an ip:port in Tailscale's own address ranges
// (net/tsaddr IsTailscaleIP), written as netip writes it, since the socket is named so.
func validTarget(t string) error {
	if t == "" {
		return nil
	}
	ap, err := netip.ParseAddrPort(t)
	if err != nil {
		return err
	}
	if !tsaddr.IsTailscaleIP(ap.Addr()) {
		return fmt.Errorf("%s is not a tailnet address", ap.Addr())
	}
	if ap.String() != t {
		return fmt.Errorf("write %s as %s", t, ap)
	}
	return nil
}

// start joins (or rejoins from the stored state) and returns at once; the backend
// reaches Running on its own, or waits in NeedsLogin with a login URL in status.
func start(c Config) error {
	if c.Dir == "" || c.Sockets == "" || c.Hostname == "" {
		return errors.New("dir, hostname and sockets are required")
	}
	if err := validTarget(c.Target); err != nil {
		return fmt.Errorf("target: %w", err)
	}
	nodeMu.Lock()
	defer nodeMu.Unlock()
	if cur != nil {
		if cur.cfg.Dir != c.Dir || cur.cfg.Sockets != c.Sockets || cur.cfg.Control != c.Control || cur.cfg.Hostname != c.Hostname {
			return errors.New("a node with another configuration is running in this process")
		}
		cur.setTarget(c.Target)
		return nil
	}
	if err := os.MkdirAll(c.Sockets, 0o700); err != nil {
		return err
	}
	// The node uploads no logs: logtail is compiled out (ts_omit_logtail, build.sh), and
	// the Hostinfo it sends says so, as tailscaled --no-logs-no-support does.
	envknob.SetNoLogsNoSupport()
	n := &node{cfg: c, target: c.Target, conns: map[net.Conn]struct{}{}}
	n.srv = &tsnet.Server{Dir: c.Dir, Hostname: c.Hostname, ControlURL: c.Control,
		Logf: func(string, ...any) {}, UserLogf: func(string, ...any) {}}
	if err := n.srv.Start(); err != nil {
		// Start failed partway; Close is safe once Start has returned.
		n.srv.Close()
		return err
	}
	lc, err := n.srv.LocalClient()
	if err != nil {
		n.srv.Close()
		return err
	}
	n.lc = lc
	n.ctx, n.cancel = context.WithCancel(context.Background())
	w, err := lc.WatchIPNBus(n.ctx, watchOpts)
	if err != nil {
		n.cancel()
		n.srv.Close()
		return err
	}
	nm := n.srv.Sys().NetMon.Get()
	n.mu.Lock()
	n.up = nm.InterfaceState().AnyInterfaceUp()
	n.mu.Unlock()
	n.unreg = nm.RegisterChangeCallback(func(d *netmon.ChangeDelta) {
		n.mu.Lock()
		n.up = d.AnyInterfaceUp()
		n.reconcileLocked()
		n.mu.Unlock()
		bump()
	})
	go n.watch(w)
	cur = n
	bump()
	return nil
}

// The bus carries the backend's state and, with NotifyPeerPatches, every peer added,
// removed or changed, Online included, as narrow patches (ipn/backend.go, v1.106.1:
// "Without this bit, peer adds/removes/replacements are not delivered over the bus at
// all"; v1.106.1 in fact still sends each such message with the peer fields stripped,
// local.go notifyForSessionLocked, which check would act on too, but that is not
// what the bus promises).
const watchOpts = ipn.NotifyInitialState | ipn.NotifyPeerPatches

// watch follows the backend on the IPN bus: its state, and after every message the peer
// holding the target. A watcher that falls behind is closed by the backend; it is
// opened again, and its first message replays the state.
func (n *node) watch(w *local.IPNBusWatcher) {
	for {
		msg, err := w.Next()
		if err != nil {
			w.Close()
			if n.ctx.Err() != nil {
				return
			}
			if w, err = n.lc.WatchIPNBus(n.ctx, watchOpts); err != nil {
				return
			}
			continue
		}
		if msg.State != nil {
			n.mu.Lock()
			n.running = *msg.State == ipn.Running
			n.reconcileLocked()
			n.mu.Unlock()
		}
		n.check()
	}
}

// check asks the backend which peer holds the target's address (WhoIs reads the
// netmap, peer patches applied) and reconciles.
func (n *node) check() {
	n.mu.Lock()
	t := n.target
	n.mu.Unlock()
	held, online := false, (*bool)(nil)
	if t != "" {
		if r, err := n.lc.WhoIs(n.ctx, t); err == nil && r.Node != nil {
			held, online = true, r.Node.Online
		}
	}
	n.mu.Lock()
	if n.target == t {
		n.held, n.online = held, online
		n.reconcileLocked()
	}
	n.mu.Unlock()
	bump()
}

// carriesLocked: a connection to the target can go over the tailnet now, the phone's
// network aside (a blip leaves connections to magicsock's rebind).
func (n *node) carriesLocked() bool {
	return n.running && n.target != "" && n.held && (n.online == nil || *n.online) && n.ctx.Err() == nil
}

// reconcileLocked makes the socket exist exactly when the node can carry a connection,
// and ends the forwarded ones when it cannot carry them any more.
func (n *node) reconcileLocked() {
	carries := n.carriesLocked()
	if !carries {
		for c := range n.conns {
			c.Close()
		}
	}
	sock := filepath.Join(n.cfg.Sockets, n.target)
	if n.ln != nil && (!carries || !n.up || n.sock != sock) {
		n.ln.Close() // unlinks the socket file
		n.ln = nil
	}
	if n.ln != nil || !carries || !n.up {
		return
	}
	os.Remove(sock) // a socket file left by a process that died
	ln, err := net.Listen("unix", sock)
	if err != nil {
		n.lastDial = "listen: " + err.Error()
		return
	}
	// Owner only. The window between bind and chmod is inside app-private storage,
	// which no other uid can enter.
	if err := os.Chmod(sock, 0o600); err != nil {
		ln.Close()
		n.lastDial = "listen: " + err.Error()
		return
	}
	n.ln, n.sock = ln, sock
	go n.accept(ln)
}

func (n *node) accept(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go n.forward(c)
	}
}

// track adds c to the forwarded connections while the node carries, and returns the
// target; "" (and c closed) when it does not carry.
func (n *node) track(c net.Conn) string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.carriesLocked() {
		c.Close()
		return ""
	}
	n.conns[c] = struct{}{}
	return n.target
}

func (n *node) untrack(c net.Conn) {
	n.mu.Lock()
	delete(n.conns, c)
	n.mu.Unlock()
	c.Close()
}

// forward carries one accepted connection to the target over the tailnet, both ways,
// passing each side's end of writing on to the other. It dials the node's netstack
// itself: tsnet's Dial sends an address no peer holds out through the phone's own
// network (tsdial UserDial falls to the system dialer, v1.106.1), and nothing here
// may leave any way but the tailnet.
func (n *node) forward(c net.Conn) {
	t := n.track(c)
	if t == "" {
		return
	}
	defer n.untrack(c)
	ap := netip.MustParseAddrPort(t) // validTarget took it
	v4, v6 := n.srv.TailscaleIPs()
	src := v4
	if ap.Addr().Is6() {
		src = v6
	}
	ctx, cancel := context.WithTimeout(n.ctx, peerDialTimeout)
	r, err := n.srv.Sys().Netstack.Get().(*netstack.Impl).DialContextTCPWithBind(ctx, src, ap)
	cancel()
	n.mu.Lock()
	if err != nil {
		n.lastDial = err.Error()
	} else {
		n.lastDial = "ok"
	}
	n.mu.Unlock()
	if err != nil || n.track(r) == "" {
		return
	}
	defer n.untrack(r)
	done := make(chan struct{}, 2)
	pipe := func(dst, src net.Conn) {
		io.Copy(dst, src)
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			cw.CloseWrite()
		} else {
			dst.Close()
		}
		done <- struct{}{}
	}
	go pipe(r, c)
	go pipe(c, r)
	<-done
	<-done
}

// setTarget points the node at another box. Connections forwarded to the old one end,
// its socket goes, and the new one's appears once a peer holds the new address.
func (n *node) setTarget(t string) {
	n.mu.Lock()
	if n.target != t {
		n.target, n.held, n.online = t, false, nil
		n.reconcileLocked()
	}
	n.mu.Unlock()
	n.check()
}

func setTarget(t string) error {
	if err := validTarget(t); err != nil {
		return err
	}
	nodeMu.Lock()
	defer nodeMu.Unlock()
	if cur == nil {
		return errors.New("not started")
	}
	cur.setTarget(t)
	return nil
}

// poke tells the node the network may have changed (Android gives no netlink to
// watch): the monitor re-reads the interfaces now instead of at its next poll, and
// only if they differ from what it had does the engine rebind its UDP sockets and
// re-STUN and the backend re-evaluate (netmon Poll, not InjectEvent, which forces all
// that even when nothing changed; wgengine/userspace.go and ipn/ipnlocal/local.go
// linkChange, v1.106.1). So a burst of Android callbacks wakes the radio only for a
// real change. shortcut: a new network that gives the phone the same interfaces and
// addresses is not seen as a change; magicsock's own periodic re-STUN covers it.
// Upgrade if a device shows paths lost on such a switch.
func poke() error {
	nodeMu.Lock()
	defer nodeMu.Unlock()
	if cur == nil {
		return errors.New("not started")
	}
	cur.srv.Sys().NetMon.Get().Poll()
	return nil
}

func stop() {
	nodeMu.Lock()
	defer nodeMu.Unlock()
	if cur == nil {
		return
	}
	n := cur
	cur = nil
	n.mu.Lock()
	n.cancel()
	n.reconcileLocked()
	n.mu.Unlock()
	n.unreg()
	n.srv.Close()
	bump()
}

// Status is what status returns, as JSON.
type Status struct {
	State     string     `json:"state"`                // the backend's state; "NoState" before start
	Login     string     `json:"login,omitempty"`      // the URL to open when the node wants a login
	Addresses []string   `json:"addresses,omitempty"`  // the node's tailnet addresses
	KeyExpiry *time.Time `json:"key_expiry,omitempty"` // absent when the node's key does not expire
	Network   bool       `json:"network"`              // an interface is up
	Socket    bool       `json:"socket"`               // the unix socket is listening
	Target    string     `json:"target,omitempty"`
	// TargetPeer: a peer in the netmap holds the target's address. TargetOnline is
	// control's word on that peer, absent when it gives none. TargetDial is the last
	// forward's dial: "ok" or its error.
	TargetPeer   bool   `json:"target_peer"`
	TargetOnline *bool  `json:"target_online,omitempty"`
	TargetDial   string `json:"target_dial,omitempty"`
	Error        string `json:"error,omitempty"` // why the last refused call was refused
}

// refusal is the last refused call's reason, cleared by the next call that succeeds.
var refusal syncs.AtomicValue[string]

func record(err error) error {
	if err != nil {
		refusal.Store(err.Error())
	} else {
		refusal.Store("")
	}
	bump()
	return err
}

func status() Status {
	nodeMu.Lock()
	n := cur
	nodeMu.Unlock()
	s := Status{Error: refusal.Load()}
	if n == nil {
		s.State = ipn.NoState.String()
		return s
	}
	n.mu.Lock()
	s.Network, s.Socket, s.Target, s.TargetDial = n.up, n.ln != nil, n.target, n.lastDial
	s.TargetPeer, s.TargetOnline = n.held, n.online
	n.mu.Unlock()
	st, err := n.lc.StatusWithoutPeers(n.ctx)
	if err != nil {
		s.State, s.Error = ipn.NoState.String(), err.Error() // stopped while reading
		return s
	}
	s.State, s.Login = st.BackendState, st.AuthURL
	for _, a := range st.TailscaleIPs {
		s.Addresses = append(s.Addresses, a.String())
	}
	if st.Self != nil {
		s.KeyExpiry = st.Self.KeyExpiry
	}
	return s
}

func statusJSON() []byte {
	b, _ := json.Marshal(status())
	return b
}
