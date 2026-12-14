package door_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"plebian/server/door"
	"plebian/tests/fixtures/model"
)

// serve serves d on a fresh localhost listener through the door's own Serve and returns its
// base URL; head is the test's own bound on a request's head.
func serve(t *testing.T, d *door.Door, head time.Duration) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c := d.Serve(ln, head)
	t.Cleanup(func() { c.Close() })
	return "http://" + ln.Addr().String()
}

// serveTLS serves d as the Funnel listener has it: a TLS listener (tls.NewListener) whose
// config holds a certificate and no ALPN protocol; it returns the base URL and a client
// config that trusts the test's certificate.
func serveTLS(t *testing.T, d *door.Door, head time.Duration) (string, *tls.Config) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "door"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c := d.Serve(tls.NewListener(inner, &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}}}), head)
	t.Cleanup(func() { c.Close() })
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	return "https://" + inner.Addr().String(), &tls.Config{RootCAs: roots}
}

// wire is an HTTP/1.1 request as written, kept alive: method, target, headers and body.
func wire(host, method, target string, headers []string, body string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s %s HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nAccept: application/json, text/event-stream\r\nContent-Length: %d\r\n", method, target, host, len(body))
	for _, h := range headers {
		sb.WriteString(h + "\r\n")
	}
	return sb.String() + "\r\n" + body
}

// conn is a raw client connection to a door.
type conn struct {
	t  *testing.T
	c  net.Conn
	br *bufio.Reader
}

func dial(t *testing.T, base string, tc *tls.Config) *conn {
	t.Helper()
	pu, _ := url.Parse(base)
	var c net.Conn
	var err error
	if tc != nil {
		c, err = tls.Dial("tcp", pu.Host, tc)
	} else {
		c, err = net.Dial("tcp", pu.Host)
	}
	if err != nil {
		t.Fatalf("dial %s: %v", pu.Host, err)
	}
	t.Cleanup(func() { c.Close() })
	return &conn{t: t, c: c, br: bufio.NewReader(c)}
}

// send writes req on its own goroutine (a server that closes before reading it all makes
// the write fail, which is not the test's concern).
func (c *conn) send(req string) {
	go io.WriteString(c.c, req)
}

// rest is every byte the server sends from now until it closes the connection, and
// whether it closed it within w (false: the wait ran out with the connection open).
func (c *conn) rest(w time.Duration) ([]byte, bool) {
	c.c.SetReadDeadline(time.Now().Add(w))
	b, err := io.ReadAll(c.br)
	var ne net.Error
	return b, !(errors.As(err, &ne) && ne.Timeout())
}

// answer reads one response and its whole body.
func (c *conn) answer() (*http.Response, []byte) {
	c.t.Helper()
	c.c.SetReadDeadline(time.Now().Add(within))
	r, err := http.ReadResponse(c.br, nil)
	if err != nil {
		c.t.Fatalf("no answer: %v", err)
	}
	b, err := io.ReadAll(r.Body)
	if err != nil {
		c.t.Fatalf("the answer's body: %v", err)
	}
	return r, b
}

// silent fails the test unless the server closes c within within with no HTTP byte written
// (over TLS, no application data: the handshake is crypto/tls's, before any request).
func silent(t *testing.T, c *conn, name string) {
	t.Helper()
	if b, closed := c.rest(within); len(b) != 0 || !closed {
		t.Errorf("%s: %q, closed %v; want nothing and a closed connection", name, b, closed)
	}
}

// n.door D36: no HTTP byte to a client the owner has not authorised, including what net/http
// answers by itself before any handler runs (417 to another Expect, 501 to a transfer coding
// it does not take, 400 to a head it cannot parse, 431 to one past its bound, 505 to another
// version, and the 400 to plaintext on a TLS listener): a connection whose first request the
// door does not serve never reaches the HTTP server. Over TLS crypto/tls's handshake is
// written before any request (the certificate to whoever connects); plaintext to the TLS
// listener gets no byte at all.
func TestGateAnswersNothingUnauthorised(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	u, revoked := b.open()
	_, tok := b.open()
	pu, _ := url.Parse(u)
	h := pu.Host
	base := "http://" + h
	cases := map[string]string{
		"another Expect":             wire(h, "POST", "/mcp", []string{"Expect: something"}, "{}"),
		"Transfer-Encoding gzip":     "POST /mcp HTTP/1.1\r\nHost: " + h + "\r\nTransfer-Encoding: gzip, chunked\r\n\r\n0\r\n\r\n",
		"Transfer-Encoding identity": "POST /mcp HTTP/1.1\r\nHost: " + h + "\r\nTransfer-Encoding: identity\r\n\r\n",
		"a header name with a space": "POST /mcp HTTP/1.1\r\nHost: " + h + "\r\nBad Name: x\r\n\r\n",
		"two Content-Lengths":        "POST /mcp HTTP/1.1\r\nHost: " + h + "\r\nContent-Length: 1\r\nContent-Length: 2\r\n\r\n",
		"no request line":            "\x16\x03\x01\x00\x05hello\r\n\r\n",
		"HTTP/3.0":                   "POST /mcp HTTP/3.0\r\nHost: " + h + "\r\n\r\n",
		"a head past the bound":      "POST /mcp HTTP/1.1\r\nHost: " + h + "\r\nX: " + strings.Repeat("a", 2*http.DefaultMaxHeaderBytes) + "\r\n\r\n",
		"an HTTP/2 preface":          "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n\x00\x00\x00\x04\x00\x00\x00\x00\x00",
		"a wrong token":              wire(h, "POST", "/mcp", []string{"Authorization: Bearer " + base64.RawURLEncoding.EncodeToString(make([]byte, 32)), "Expect: something"}, initialize),
		"a revoked token":            wire(h, "POST", "/mcp", []string{"Authorization: Bearer " + revoked, "Expect: something"}, initialize),
		"a device's token":           wire(h, "POST", "/mcp", []string{"Authorization: Bearer " + b.device, "Expect: something"}, initialize),
	}
	for name, req := range cases {
		c := dial(t, base, nil)
		c.send(req)
		silent(t, c, name)
	}

	// The Funnel listener's form: TLS with no ALPN protocol.
	tu, tc := serveTLS(t, door.New(b.k.S, spy{b: b}), within)
	c := dial(t, tu, nil)
	c.send(wire(h, "POST", "/mcp", []string{"Authorization: Bearer " + tok}, initialize))
	silent(t, c, "plaintext to the TLS listener")
	c = dial(t, tu, tc)
	c.send(wire(h, "POST", "/mcp", []string{"Expect: something"}, initialize))
	silent(t, c, "another Expect over TLS")
	c = dial(t, tu, tc)
	c.send("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n\x00\x00\x00\x04\x00\x00\x00\x00\x00")
	silent(t, c, "an HTTP/2 preface over TLS")

	// A head that never completes is closed at the head's bound with nothing written.
	short := 300 * time.Millisecond // the test's own bound
	su := serve(t, door.New(b.k.S, spy{b: b}), short)
	start := time.Now() // before the dial: the bound runs from the accept, which the dial precedes
	c = dial(t, su, nil)
	c.send("POST /mcp HTTP/1.1\r\nHost: " + h + "\r\nAuthorization: Bearer " + tok + "\r\n")
	silent(t, c, "a head that never completes")
	if d := time.Since(start); d < short {
		t.Errorf("a head that never completes was closed after %v, before the bound %v", d, short)
	}
}

// n.door D37: the gate keeps the authorised path whole: a full exchange with the SDK's own
// client over TLS (initialize, tools/list, a call answered in the same call, streamed with
// progress), a body larger than one read, and two requests on one kept-alive connection;
// every byte the gate read reaches the server once.
func TestGateKeepsTheAuthorisedPath(t *testing.T) {
	b := newBox(t, pumpScript(), nil)
	_, tok := b.open()
	tu, tc := serveTLS(t, door.New(b.k.S, spy{b: b}), within)
	var mu sync.Mutex
	var progress []string
	cs := claudeVia(t, tu+door.Path, tok, &mcp.ClientOptions{ProgressNotificationHandler: func(_ context.Context, r *mcp.ProgressNotificationClientRequest) {
		mu.Lock()
		progress = append(progress, r.Params.Message)
		mu.Unlock()
	}}, &http.Transport{TLSClientConfig: tc, ResponseHeaderTimeout: within})
	if res, err := cs.ListTools(context.Background(), nil); err != nil || len(res.Tools) != 1 || res.Tools[0].Name != "message" {
		t.Fatalf("tools/list over TLS through the gate: %v %v", res, err)
	}
	p := &mcp.CallToolParams{Name: "message", Arguments: map[string]any{"text": "how is the pump"}}
	p.SetProgressToken("p1")
	ctx, cancel := context.WithTimeout(context.Background(), within)
	defer cancel()
	res, err := cs.CallTool(ctx, p)
	want := []string{"Looking at the pump.", "Nothing heard about the pump."}
	if err != nil || res.IsError || !slices.Equal(texts(res), want) {
		t.Fatalf("the call over TLS through the gate: %v %v, want %q", res, err, want)
	}
	mu.Lock()
	n := len(progress)
	mu.Unlock()
	if n == 0 {
		t.Fatal("no progress notification was streamed through the gate")
	}

	// A body larger than one read, written with its head in one write: the gate's read takes
	// the head and the body's start, and the server gets every byte once. Its size is just
	// past one TLS record's plaintext (16 KiB, RFC 8446 §5.1) and the gate's bufio buffer
	// (4 KiB, bufio's default) together, so it spans records and reads.
	text := strings.Repeat("the culvert by the north gate ", (16<<10+4<<10)/30+1)
	call, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": map[string]any{"name": "message", "arguments": map[string]string{"text": text}}})
	th, _ := url.Parse(tu)
	c := dial(t, tu, tc)
	c.send(wire(th.Host, "POST", door.Path, []string{"Authorization: Bearer " + tok, "MCP-Protocol-Version: 2025-06-18"}, string(call)))
	if r, body := c.answer(); r.StatusCode != 200 || !bytes.Contains(body, []byte("Noted.")) {
		t.Fatalf("a body of %d bytes: %d %q", len(call), r.StatusCode, body)
	}
	var got string
	b.k.S.DB.QueryRow(`SELECT text FROM owner_messages ORDER BY id DESC LIMIT 1`).Scan(&got)
	if got != text {
		t.Fatalf("the door message of %d bytes stands as %d bytes", len(text), len(got))
	}

	// Two requests on one kept-alive connection: the first through the gate, the second
	// straight to the server.
	c.send(wire(th.Host, "POST", door.Path, []string{"Authorization: Bearer " + tok}, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`))
	if r, body := c.answer(); r.StatusCode != 200 || !bytes.Contains(body, []byte(`"message"`)) {
		t.Fatalf("the second request on a kept-alive connection: %d %q", r.StatusCode, body)
	}
}

// n.door D38: the gate and the handler are one predicate: every request the handler refuses
// the gate refuses, and every request the handler serves the gate lets through. The gate's
// side is the request first on a connection, carrying an Expect net/http answers 417 by
// itself, so the 417 shows the gate let it through; the handler's side is the same request
// second on a connection the gate let through.
func TestGateAndHandlerAreOnePredicate(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	u, revoked := b.open()
	_, tok := b.open()
	pu, _ := url.Parse(u)
	h := pu.Host
	base := "http://" + h
	auth := "Authorization: Bearer " + tok
	cases := []struct {
		name, method, target string
		headers              []string
		serves               bool
	}{
		{"the door's token", "POST", "/mcp", []string{auth}, true},
		{"a lower-case scheme", "POST", "/mcp", []string{"Authorization: bearer " + tok}, true},
		{"a query", "POST", "/mcp?x", []string{auth}, true},
		{"no token", "POST", "/mcp", nil, false},
		{"a wrong token", "POST", "/mcp", []string{"Authorization: Bearer x" + tok}, false},
		{"a revoked token", "POST", "/mcp", []string{"Authorization: Bearer " + revoked}, false},
		{"a device's token", "POST", "/mcp", []string{"Authorization: Bearer " + b.device}, false},
		{"another scheme", "POST", "/mcp", []string{"Authorization: Basic " + tok}, false},
		{"the token twice", "POST", "/mcp", []string{auth, auth}, false},
		{"GET", "GET", "/mcp", []string{auth}, false},
		{"PUT", "PUT", "/mcp", []string{auth}, false},
		{"OPTIONS *", "OPTIONS", "*", []string{auth}, false},
		{"POST /", "POST", "/", []string{auth}, false},
		{"POST /mcp/", "POST", "/mcp/", []string{auth}, false},
		{"POST /MCP", "POST", "/MCP", []string{auth}, false},
		{"POST /v1/version", "POST", "/v1/version", []string{auth}, false},
	}
	for _, tc := range cases {
		// The gate's side.
		c := dial(t, base, nil)
		c.send(wire(h, tc.method, tc.target, append(slices.Clone(tc.headers), "Expect: something"), initialize))
		got, closed := c.rest(within)
		if tc.serves && !bytes.HasPrefix(got, []byte("HTTP/1.1 417 ")) {
			t.Errorf("%s first on a connection: %q, want net/http's 417 past the gate", tc.name, got)
		}
		if !tc.serves && (len(got) != 0 || !closed) {
			t.Errorf("%s first on a connection: %q, closed %v; want nothing", tc.name, got, closed)
		}
		// The handler's side.
		c = dial(t, base, nil)
		c.send(wire(h, "POST", "/mcp", []string{auth}, initialize))
		if r, _ := c.answer(); r.StatusCode != 200 {
			t.Fatalf("an authorised first request: %d", r.StatusCode)
		}
		c.send(wire(h, tc.method, tc.target, append(slices.Clone(tc.headers), "Connection: close"), initialize))
		got, closed = c.rest(within)
		if tc.serves && !bytes.HasPrefix(got, []byte("HTTP/1.1 200 OK\r\n")) {
			t.Errorf("%s second on a connection: %q, want 200", tc.name, got)
		}
		if !tc.serves && (len(got) != 0 || !closed) {
			t.Errorf("%s second on a connection: %q, closed %v; want nothing", tc.name, got, closed)
		}
	}
}

// n.door D39: revoke ends access on a connection already let through: after the door is
// revoked by the next open (the listener stays up), every kept-alive connection the old token
// opened is closed at the revoke, so neither a well-formed request on it nor one net/http
// would answer by itself (417, 501, 505, 400, 431) gets a byte, a head arriving across the
// revoke gets nothing, and a new connection with the old token gets nothing; after close, a kept-alive connection is closed with nothing more
// written.
func TestRevokeEndsAKeptAliveConnection(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	u, first := b.open()
	pu, _ := url.Parse(u)
	h := pu.Host
	base := "http://" + h
	opened := func() *conn {
		c := dial(t, base, nil)
		c.send(wire(h, "POST", "/mcp", []string{"Authorization: Bearer " + first}, initialize))
		if r, _ := c.answer(); r.StatusCode != 200 {
			t.Fatalf("the first token: %d", r.StatusCode)
		}
		return c
	}
	malformed := map[string]string{
		"another Expect":             wire(h, "POST", "/mcp", []string{"Authorization: Bearer " + first, "Expect: something"}, initialize),
		"Transfer-Encoding gzip":     "POST /mcp HTTP/1.1\r\nHost: " + h + "\r\nAuthorization: Bearer " + first + "\r\nTransfer-Encoding: gzip, chunked\r\n\r\n0\r\n\r\n",
		"HTTP/3.0":                   "POST /mcp HTTP/3.0\r\nHost: " + h + "\r\nAuthorization: Bearer " + first + "\r\n\r\n",
		"a header name with a space": "POST /mcp HTTP/1.1\r\nHost: " + h + "\r\nBad Name: x\r\n\r\n",
		"a head past the bound":      "POST /mcp HTTP/1.1\r\nHost: " + h + "\r\nX: " + strings.Repeat("a", 2*http.DefaultMaxHeaderBytes) + "\r\n\r\n",
	}
	kept := map[string]*conn{}
	for name := range malformed {
		kept[name] = opened()
	}
	c := opened()
	// A head still arriving at the revoke: the gate is checking its connection then.
	arriving := dial(t, base, nil)
	partial := wire(h, "POST", "/mcp", []string{"Authorization: Bearer " + first}, initialize)
	io.WriteString(arriving.c, partial[:len(partial)/2])
	_, second := b.open() // revokes the first
	arriving.send(partial[len(partial)/2:])
	silent(t, arriving, "the revoked token's head arriving across the revoke")
	for name, req := range malformed {
		kept[name].send(req)
		silent(t, kept[name], name+" on a kept-alive connection of the revoked token")
	}
	c.send(wire(h, "POST", "/mcp", []string{"Authorization: Bearer " + first}, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	silent(t, c, "the revoked token on its kept-alive connection")
	c = dial(t, base, nil)
	c.send(wire(h, "POST", "/mcp", []string{"Authorization: Bearer " + first}, initialize))
	silent(t, c, "the revoked token on a new connection")

	c = dial(t, base, nil)
	c.send(wire(h, "POST", "/mcp", []string{"Authorization: Bearer " + second}, initialize))
	if r, _ := c.answer(); r.StatusCode != 200 {
		t.Fatalf("the second token: %d", r.StatusCode)
	}
	b.close()
	silent(t, c, "a kept-alive connection at close")
}
