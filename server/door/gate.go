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
// has not authorised. A connection refused is closed with nothing written.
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
		go g.check(c)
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

// check reads c's first request head under the head bound, its bytes bounded by net/http's
// own default (http.DefaultMaxHeaderBytes), with net/http's own reader, which writes
// nothing; the first read of a TLS connection is its handshake, so a failed handshake is a
// head that did not come. c is handed on, replaying every byte read, only when the door
// serves that request; otherwise it is closed. A connection still being checked when the
// gate closes is closed then.
func (g *gate) check(c net.Conn) {
	stop := context.AfterFunc(g.ctx, func() { c.Close() })
	var read bytes.Buffer
	c.SetReadDeadline(time.Now().Add(g.head))
	r, err := http.ReadRequest(bufio.NewReader(io.TeeReader(io.LimitReader(c, http.DefaultMaxHeaderBytes), &read)))
	if err != nil || !g.d.admits(r) || c.SetReadDeadline(time.Time{}) != nil || !stop() {
		c.Close()
		return
	}
	select {
	case g.conns <- &replay{Conn: c, r: io.MultiReader(&read, c)}:
	case <-g.ctx.Done():
		c.Close()
	}
}

// replay is a connection whose reads give the bytes the gate read, then the connection's own.
type replay struct {
	net.Conn
	r io.Reader
}

func (c *replay) Read(p []byte) (int, error) { return c.r.Read(p) }

// CloseWrite is the connection's own, as net/http uses it before closing after an answer
// (a TCP FIN, or TLS's close_notify), so a connection through the gate closes as it would
// without it.
func (c *replay) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return nil
}
