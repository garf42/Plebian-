package door

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"plebian/server/store"
)

// within bounds every wait in these tests (a test's bound, not the door's).
const within = 30 * time.Second

func newDoor(t *testing.T) *Door {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "store.db"), store.DirBlobs{Dir: filepath.Join(dir, "blobs")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.DB.Close() })
	return New(s, nil)
}

// first is a first request carrying tok, as the gate reads one.
func first(t *testing.T, tok string) *http.Request {
	r, err := http.NewRequest("POST", Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+tok)
	return r
}

// closed reports whether the client end of a pipe sees its connection closed with nothing
// written within the bound.
func closed(c net.Conn) bool {
	c.SetReadDeadline(time.Now().Add(within))
	n, err := c.Read(make([]byte, 1))
	return n == 0 && err == io.EOF
}

func (d *Door) holding(h *held) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.held[h]
	return ok
}

// n.door D40: every ordering of the gate's check and a revoke leaves no connection of the
// revoked door open: the revoke before the gate's read of the store (admits refuses), between
// that read and the gate's mark (the mark finds the connection gone), and after the mark (the
// revoke closes it); a connection still being checked is closed by the revoke, and one
// admitted under the door open now stays through a sweep.
func TestAdmitAndRevokeInEveryOrder(t *testing.T) {
	d := newDoor(t)
	ctx := context.Background()
	tok, err := d.Open(ctx, "PHONE", "2026-12-14T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	pipe := func() (*held, net.Conn) {
		srv, cli := net.Pipe()
		t.Cleanup(func() { cli.Close(); srv.Close() })
		return d.hold(srv), cli
	}

	// Revoked between the read and the mark.
	h, cli := pipe()
	door, ok := d.admits(first(t, tok))
	if !ok {
		t.Fatal("the open door's token is not admitted")
	}
	next, err := d.Open(ctx, "PHONE", "2026-12-14T00:00:01Z") // revokes tok's door
	if err != nil {
		t.Fatal(err)
	}
	if d.admit(h, door) {
		t.Error("a connection checked before a revoke and marked after it was admitted")
	}
	if !closed(cli) || d.holding(h) {
		t.Error("a connection being checked at a revoke was not closed and let go")
	}

	// Revoked after the mark; a connection still being checked is closed by the same revoke.
	h, cli = pipe()
	door, ok = d.admits(first(t, next))
	if !ok || !d.admit(h, door) {
		t.Fatal("the open door's token is not admitted")
	}
	checking, checkingCli := pipe()
	if err := d.Close(ctx, "2026-12-14T00:00:02Z"); err != nil {
		t.Fatal(err)
	}
	if !closed(cli) || d.holding(h) {
		t.Error("a connection admitted under a door revoked after it was not closed and let go")
	}
	if !closed(checkingCli) || d.holding(checking) {
		t.Error("a connection still being checked at a close was not closed and let go")
	}

	// Revoked before the read.
	if _, ok := d.admits(first(t, next)); ok {
		t.Error("a revoked door's token is admitted")
	}

	// A connection admitted under the door open now stays through a sweep.
	third, err := d.Open(ctx, "PHONE", "2026-12-14T00:00:03Z")
	if err != nil {
		t.Fatal(err)
	}
	h, _ = pipe()
	if door, ok = d.admits(first(t, third)); !ok || !d.admit(h, door) {
		t.Fatal("the open door's token is not admitted")
	}
	d.revoked()
	if !d.holding(h) {
		t.Error("a connection admitted under the door open now was closed by a sweep")
	}
}

// n.door D41: no connection outlives its close in the door's set: after connections served,
// refused and hung up have closed, with no revoke to sweep them, the door holds none, and
// after kept-alive ones are swept by a revoke, none either.
func TestTheDoorHoldsNoClosedConnection(t *testing.T) {
	d := newDoor(t)
	ctx := context.Background()
	tok, err := d.Open(ctx, "PHONE", "2026-12-14T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := d.Serve(ln, within)
	defer srv.Close()
	addr := ln.Addr().String()
	const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw","version":"1"}}}`
	req := func(auth, conn string) string {
		return "POST /mcp HTTP/1.1\r\nHost: " + addr + "\r\nContent-Type: application/json\r\nAccept: application/json, text/event-stream\r\nContent-Length: " +
			strconv.Itoa(len(initialize)) + "\r\nConnection: " + conn + "\r\n" + auth + "\r\n" + initialize
	}
	exchange := func(r string) (net.Conn, []byte) {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(within))
		io.WriteString(c, r)
		b := make([]byte, 12)
		n, _ := io.ReadFull(c, b)
		return c, b[:n]
	}
	// empty waits until the door holds no connection or the bound passes: net/http closes a
	// connection after its own lingering wait, on its own goroutine.
	empty := func(what string) {
		t.Helper()
		deadline := time.Now().Add(within)
		for {
			d.mu.Lock()
			left := len(d.held)
			d.mu.Unlock()
			if left == 0 {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("the door still holds %d connections after %s", left, what)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	const n = 20
	for range n {
		c, b := exchange(req("Authorization: Bearer "+tok+"\r\n", "close")) // served, closed by the server
		if !strings.HasPrefix(string(b), "HTTP/1.1 200") {
			t.Fatalf("the token's initialize: %q", b)
		}
		c.Close()
		c, b = exchange(req("", "close")) // refused at the gate
		if len(b) != 0 {
			t.Fatalf("no token: %q", b)
		}
		c.Close()
		c, b = exchange(req("Authorization: Bearer "+tok+"\r\n", "keep-alive")) // kept alive, closed by the client
		if !strings.HasPrefix(string(b), "HTTP/1.1 200") {
			t.Fatalf("the token's initialize: %q", b)
		}
		c.Close()
	}
	empty(fmt.Sprintf("%d connections served, refused and hung up, with no revoke", 3*n))

	// Kept alive and swept by a revoke.
	for range n {
		c, b := exchange(req("Authorization: Bearer "+tok+"\r\n", "keep-alive"))
		if !strings.HasPrefix(string(b), "HTTP/1.1 200") {
			t.Fatalf("the token's initialize: %q", b)
		}
		defer c.Close()
	}
	if err := d.Close(ctx, "2026-12-14T00:00:01Z"); err != nil {
		t.Fatal(err)
	}
	empty(fmt.Sprintf("%d kept-alive connections swept by a revoke", n))
}
