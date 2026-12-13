// The app's own tailnet node (G301): tsnet, userspace only, no TUN and no VpnService.
// Nothing on the phone is routed through it. A unix socket in app-private storage is
// the one way in: each connection accepted there is forwarded over the tailnet to the
// paired box's address. The socket exists only while the node can carry a connection
// (backend Running, an interface up, a target set), so a client that finds it absent
// or refused takes the phone's ordinary route at once instead of waiting.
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
	"sync"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/envknob"
	"tailscale.com/ipn"
	"tailscale.com/net/netmon"
	"tailscale.com/syncs"
	"tailscale.com/tsnet"
)

// main is never run: the package is built -buildmode=c-shared (export.go).
func main() {}

// Config is what start takes.
type Config struct {
	Dir      string // state directory: app-private, excluded from backup
	Hostname string
	Control  string // control server URL; empty = Tailscale's
	Socket   string // path of the unix socket to listen on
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
	ln       net.Listener
	lastDial string // "" before the first forward, "ok", or the dial error
}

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

func validTarget(t string) error {
	if t == "" {
		return nil
	}
	_, err := netip.ParseAddrPort(t)
	return err
}

// start joins (or rejoins from the stored state) and returns at once; the backend
// reaches Running on its own, or waits in NeedsLogin with a login URL in status.
func start(c Config) error {
	if c.Dir == "" || c.Socket == "" || c.Hostname == "" {
		return errors.New("dir, hostname and socket are required")
	}
	if err := validTarget(c.Target); err != nil {
		return fmt.Errorf("target: %w", err)
	}
	nodeMu.Lock()
	defer nodeMu.Unlock()
	if cur != nil {
		if cur.cfg.Dir != c.Dir || cur.cfg.Socket != c.Socket || cur.cfg.Control != c.Control || cur.cfg.Hostname != c.Hostname {
			return errors.New("a node with another configuration is running in this process")
		}
		cur.setTarget(c.Target)
		return nil
	}
	// The node uploads no logs: logtail is compiled out (ts_omit_logtail, build.sh), and
	// the Hostinfo it sends says so, as tailscaled --no-logs-no-support does.
	envknob.SetNoLogsNoSupport()
	n := &node{cfg: c, target: c.Target}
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
	w, err := lc.WatchIPNBus(n.ctx, ipn.NotifyInitialState)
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

// watch follows the backend's state on the IPN bus.
func (n *node) watch(w *local.IPNBusWatcher) {
	defer w.Close()
	for {
		msg, err := w.Next()
		if err != nil {
			return
		}
		if msg.State != nil {
			n.mu.Lock()
			n.running = *msg.State == ipn.Running
			n.reconcileLocked()
			n.mu.Unlock()
		}
		bump()
	}
}

// reconcileLocked makes the socket exist exactly when the node can carry a connection.
func (n *node) reconcileLocked() {
	want := n.running && n.up && n.target != "" && n.ctx.Err() == nil
	switch {
	case want && n.ln == nil:
		os.Remove(n.cfg.Socket) // a socket file left by a process that died
		ln, err := net.Listen("unix", n.cfg.Socket)
		if err != nil {
			n.lastDial = "listen: " + err.Error()
			return
		}
		// Owner only. The window between bind and chmod is inside app-private storage,
		// which no other uid can enter.
		if err := os.Chmod(n.cfg.Socket, 0o600); err != nil {
			ln.Close()
			n.lastDial = "listen: " + err.Error()
			return
		}
		n.ln = ln
		go n.accept(ln)
	case !want && n.ln != nil:
		n.ln.Close() // unlinks the socket file
		n.ln = nil
	}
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

// forward carries one accepted connection to the target over the tailnet, both ways,
// passing each side's end of writing on to the other.
func (n *node) forward(c net.Conn) {
	defer c.Close()
	n.mu.Lock()
	t := n.target
	n.mu.Unlock()
	r, err := n.srv.Dial(n.ctx, "tcp", t)
	n.mu.Lock()
	if err != nil {
		n.lastDial = err.Error()
	} else {
		n.lastDial = "ok"
	}
	n.mu.Unlock()
	if err != nil {
		return
	}
	defer r.Close()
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

func (n *node) setTarget(t string) {
	n.mu.Lock()
	n.target = t
	if n.ln != nil {
		// Close so connections made from now on reach the new target only.
		n.ln.Close()
		n.ln = nil
	}
	n.reconcileLocked()
	n.mu.Unlock()
	bump()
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

// poke tells the node the network changed (Android gives no netlink to watch): the
// monitor re-reads the interfaces now instead of at its next poll, and on a change
// the engine rebinds its UDP sockets and re-STUNs and the backend re-evaluates
// (wgengine/userspace.go linkChange, ipn/ipnlocal/local.go linkChange, v1.106.1).
func poke() error {
	nodeMu.Lock()
	defer nodeMu.Unlock()
	if cur == nil {
		return errors.New("not started")
	}
	cur.srv.Sys().NetMon.Get().InjectEvent()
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
	// TargetOnline is control's word on the peer holding the target's address; absent
	// when no peer holds it. TargetDial is the last forward's dial: "ok" or its error.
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
	n.mu.Unlock()
	st, err := n.lc.Status(n.ctx)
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
	if ap, err := netip.ParseAddrPort(s.Target); err == nil {
		for _, p := range st.Peer {
			for _, ip := range p.TailscaleIPs {
				if ip == ap.Addr() {
					on := p.Online
					s.TargetOnline = &on
				}
			}
		}
	}
	return s
}

func statusJSON() []byte {
	b, _ := json.Marshal(status())
	return b
}
