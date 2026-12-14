package door

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"time"
)

// Serve serves the door on ln, behind its gate, until the returned Closer is closed: Close
// closes ln and every connection on it. It is the only way the door is served: the door
// has no exported handler, so no caller can hand it to an http.Server of its own. head
// bounds a request's head, at the gate and in net/http alike; it must be positive.
//
// The http.Server speaks HTTP/1.1 alone (no h2 over TLS, no h2c), its own answer to
// OPTIONS * is off and its log is discarded.
func (d *Door) Serve(ln net.Listener, head time.Duration) io.Closer {
	var p http.Protocols
	p.SetHTTP1(true)
	hs := &http.Server{Handler: http.HandlerFunc(d.serveHTTP), Protocols: &p, DisableGeneralOptionsHandler: true,
		ReadHeaderTimeout: head, ErrorLog: log.New(io.Discard, "", 0)}
	ctx, cancel := context.WithCancel(context.Background())
	g := &gate{Listener: ln, d: d, head: head, ctx: ctx, cancel: cancel, conns: make(chan net.Conn), errs: make(chan error)}
	go g.run()
	go hs.Serve(g)
	return hs
}

// gate is the door's listener as net/http sees it: a connection reaches net/http only once
// its first request is one the door serves (admits), so nothing net/http would answer by
// itself (400, 417, 431, 501, 505, the 400 to plaintext on TLS) reaches a client the owner
// has not authorised. A connection refused is closed with no HTTP byte written. Over TLS,
// crypto/tls writes before any request is read: its handshake (the certificate) to whoever
// connects, and an alert on most failed handshakes; plaintext on a TLS listener gets
// nothing.
//
// Every connection accepted is held by the door from its accept to its close, the gate's
// check included (Door.hold), so a revoke closes every connection a door no longer open
// admitted, and one still being checked, whatever the order of the check and the revoke,
// before the revoking call returns (Door.revoked).
type gate struct {
	net.Listener
	d      *Door
	head   time.Duration
	ctx    context.Context // done once the gate is closed
	cancel context.CancelFunc
	conns  chan net.Conn
	errs   chan error
}

// run accepts from the listener and checks each connection on its own goroutine, so a
// client that is slow to send its head holds up no other; an accept error is net/http's to
// judge (it retries a temporary one and closes the gate on any other).
func (g *gate) run() {
	for {
		c, err := g.Listener.Accept()
		if err != nil {
			select {
			case g.errs <- err:
				continue
			case <-g.ctx.Done():
				return
			}
		}
		go g.check(g.d.hold(c))
	}
}

func (g *gate) Accept() (net.Conn, error) {
	select {
	case c := <-g.conns:
		return c, nil
	case err := <-g.errs:
		return nil, err
	case <-g.ctx.Done():
		return nil, net.ErrClosed
	}
}

func (g *gate) Close() error { g.cancel(); return g.Listener.Close() }

// check reads h's first request head under the head bound, its bytes bounded by net/http's
// own default (http.DefaultMaxHeaderBytes), with net/http's own reader, which writes
// nothing; the first read of a TLS connection is its handshake, so a failed handshake is a
// head that did not come. h is handed on, replaying every byte read, only when the door
// serves that request and the door still held it when it was marked (a revoke before the
// mark has closed it; one after the mark shuts its transport, so whatever net/http then
// makes of it reaches no one); otherwise it is closed. A connection still being checked when the gate closes
// is closed then.
func (g *gate) check(h *held) {
	stop := context.AfterFunc(g.ctx, func() { h.Close() })
	var read bytes.Buffer
	h.Conn.SetReadDeadline(time.Now().Add(g.head))
	r, err := http.ReadRequest(bufio.NewReader(io.TeeReader(io.LimitReader(h.Conn, http.DefaultMaxHeaderBytes), &read)))
	if err != nil {
		h.Close()
		return
	}
	door, ok := g.d.admits(r)
	if !ok || h.Conn.SetReadDeadline(time.Time{}) != nil || !stop() || !g.d.admit(h, door) {
		h.Close()
		return
	}
	h.r = io.MultiReader(&read, h.Conn)
	select {
	case g.conns <- h:
	case <-g.ctx.Done():
		h.Close()
	}
}

// hold puts c among the door's connections, admitted under no door yet.
func (d *Door) hold(c net.Conn) *held {
	h := &held{Conn: c, d: d}
	d.mu.Lock()
	d.held[h] = ""
	d.mu.Unlock()
	return h
}

// admit marks h admitted under door, and reports whether h is still held: a revoke between
// the gate's read of the store and this has closed it.
func (d *Door) admit(h *held, door string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.held[h]; !ok {
		return false
	}
	d.held[h] = door
	return true
}

// revoked runs after every write that revokes a door (store.OnRevoke), before that write's
// call returns: every held connection not admitted under the door open now is closed, its
// transport shut under it with nothing written (no TLS close_notify either), so a later
// request on it, malformed or not, reaches no HTTP server. A connection still being checked
// is closed too: the door open after a revoke is one whose token its open has not handed out
// yet, so none being checked carries it. An exchange in flight on a connection so closed is
// cut as for a client that hangs up: its turn seals and its reply is in the thread.
func (d *Door) revoked() {
	d.mu.Lock()
	defer d.mu.Unlock()
	open, _ := d.S.UnrevokedDoor(context.Background())
	for h, door := range d.held {
		if door == "" || door != open {
			delete(d.held, h)
			h.shut()
		}
	}
}

// held is a connection the door holds: its reads give the bytes the gate read (r, set before
// the gate hands it on), then the connection's own; its Close lets the door go of it.
type held struct {
	net.Conn
	d *Door
	r io.Reader
}

func (h *held) Read(p []byte) (int, error) { return h.r.Read(p) }

func (h *held) Close() error {
	h.d.mu.Lock()
	delete(h.d.held, h)
	h.d.mu.Unlock()
	return h.Conn.Close()
}

// shut closes the transport under h: a TLS connection's own, so nothing more is written.
func (h *held) shut() {
	c := h.Conn
	if t, ok := c.(interface{ NetConn() net.Conn }); ok {
		c = t.NetConn()
	}
	c.Close()
}

// CloseWrite is the connection's own, as net/http uses it before closing after an answer
// (a TCP FIN, or TLS's close_notify), so a connection through the gate closes as it would
// without it.
func (h *held) CloseWrite() error {
	if cw, ok := h.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return nil
}
