// Package door_test is n.door's oracle: the door's listener, auth, frozen identity and
// exchanges, driven as Claude drives them (the SDK's own client over streamable HTTP, in
// Claude's place) and by raw HTTP for what the door must refuse.
package door_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"plebian/server/api"
	"plebian/server/door"
	"plebian/server/loop"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// box is the server as main.go assembles it, in-process: the loop running, the API on its
// listener with a paired device, and the door on its own.
type box struct {
	t      *testing.T
	k      *kit.Kit
	a      *api.Server
	api    string // the API's base URL
	device string // the paired device's token
	key    *ecdsa.PrivateKey
	nonce  int
	stop   func()
	dir    string
	// received is told each row the door's loop seam returned, as the call goes on to wait.
	received chan int64
}

// spy is the box's loop (the one running now) as the door sees it, telling the test each
// row a call received.
type spy struct{ b *box }

func (s spy) Step(ctx context.Context) error { return s.b.k.L.Step(ctx) }

func (s spy) DoorMessage(ctx context.Context, door, text string) (int64, error) {
	row, err := s.b.k.L.DoorMessage(ctx, door, text)
	if err == nil {
		select {
		case s.b.received <- row:
		default:
		}
	}
	return row, err
}

func (s spy) Await(ctx context.Context, row int64) (loop.Exchange, error) {
	return s.b.k.L.Await(ctx, row)
}

// newBox builds a box on a fresh store with the fixture model scripted; wrap, when set,
// wraps the fixture model's handler.
func newBox(t *testing.T, script model.Script, wrap func(http.Handler) http.Handler) *box {
	dir := t.TempDir()
	k := kit.NewIn(t, dir, "anthropic", script, wrap)
	b := &box{t: t, k: k, dir: dir, received: make(chan int64, 16)}
	b.start()
	code, err := api.NewPairCode(context.Background(), k.S, "2026-11-27T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	b.key, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&b.key.PublicKey)
	pb, _ := json.Marshal(map[string]string{"code": code, "public_key": base64.StdEncoding.EncodeToString(der), "name": "phone"})
	resp, err := http.Post(b.api+"/v1/pair", "application/json", bytes.NewReader(pb))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("pair: %v %v", err, resp)
	}
	var p struct{ Token string }
	json.NewDecoder(resp.Body).Decode(&p)
	resp.Body.Close()
	b.device = p.Token
	return b
}

// start runs the loop and serves the API and the door as serve() does: the door's listener
// opens at start when a door is open.
func (b *box) start() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { b.k.L.Run(ctx); close(done) }()
	// The listener closes after the context ends, on its own goroutine: its word that the
	// door is down is not written once the box has stopped, when the directory is going.
	var mu sync.Mutex
	stopped := false
	b.a = &api.Server{S: b.k.S, Clock: b.k.Clock, Door: door.New(b.k.S, spy{b: b}),
		OnDoorURL: func(u string) {
			mu.Lock()
			defer mu.Unlock()
			if stopped {
				return
			}
			j, _ := json.Marshal(map[string]string{"door": u})
			os.WriteFile(filepath.Join(b.dir, "api.json"), j, 0o644)
		}}
	b.a.StartDoor(ctx)
	hs := httptest.NewServer(b.a.Handler())
	b.api = hs.URL
	b.stop = func() {
		hs.Close()
		cancel()
		<-done
		b.k.L.Wait()
		mu.Lock()
		stopped = true
		mu.Unlock()
	}
	b.t.Cleanup(func() {
		if b.stop != nil {
			b.stop()
			b.stop = nil
		}
	})
}

// restart is the server going down and coming back on the same store: a new loop, a new API
// server and a new door; the paired device stays paired.
func (b *box) restart() {
	b.stop()
	b.stop = nil
	b.k.Restart()
	b.start()
}

// act posts a signed door act and returns the status and the answer.
func (b *box) act(body string, sign bool) (int, map[string]any) {
	req, _ := http.NewRequest("POST", b.api+"/v1/admin/door", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+b.device)
	if sign {
		h := sha256.Sum256([]byte(body))
		sig, _ := ecdsa.SignASN1(rand.Reader, b.key, h[:])
		req.Header.Set("X-Plebian-Signature", base64.StdEncoding.EncodeToString(sig))
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer r.Body.Close()
	var out map[string]any
	json.NewDecoder(r.Body).Decode(&out)
	return r.StatusCode, out
}

func (b *box) body(act string) string {
	b.nonce++
	return fmt.Sprintf(`{"door":%q,"nonce":"n%d","at":"2026-11-27T15:00:00Z"}`, act, b.nonce)
}

// open opens a door with the device's signature and returns its URL and token.
func (b *box) open() (string, string) {
	code, out := b.act(b.body("open"), true)
	u, _ := out["url"].(string)
	tok, _ := out["token"].(string)
	if code != 200 || u == "" || tok == "" {
		b.t.Fatalf("open: %d %v", code, out)
	}
	return u, tok
}

func (b *box) close() {
	if code, out := b.act(b.body("close"), true); code != 200 {
		b.t.Fatalf("close: %d %v", code, out)
	}
}

// doorURL is the door's URL as its setup card gives it ("" with none).
func (b *box) doorURL() string {
	req, _ := http.NewRequest("GET", b.api+"/v1/setup", nil)
	req.Header.Set("Authorization", "Bearer "+b.device)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer r.Body.Close()
	var out struct{ Cards []map[string]any }
	json.NewDecoder(r.Body).Decode(&out)
	for _, c := range out.Cards {
		if c["id"] == "door" {
			u, _ := c["url"].(string)
			return u
		}
	}
	return ""
}

// bearer adds one Authorization header to every request.
type bearer struct {
	token string
	base  http.RoundTripper
}

func (t bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(r)
}

// claude connects the SDK's own client to the door with token, in Claude's place.
func claude(t *testing.T, u, token string, opts *mcp.ClientOptions) *mcp.ClientSession {
	t.Helper()
	return claudeVia(t, u, token, opts, http.DefaultTransport)
}

// claudeVia is claude over the transport rt (a TLS client's, for a door served over TLS).
func claudeVia(t *testing.T, u, token string, opts *mcp.ClientOptions, rt http.RoundTripper) *mcp.ClientSession {
	t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "fixture-claude", Version: "1"}, opts)
	tr := &mcp.StreamableClientTransport{Endpoint: u, HTTPClient: &http.Client{Transport: bearer{token, rt}}, MaxRetries: -1}
	cs, err := c.Connect(context.Background(), tr, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// within bounds every wait on the door in these tests, so a call left waiting fails its test
// instead of hanging the package (a test's bound, not the door's: the door has none).
const within = 30 * time.Second

// say calls the door's tool with text and returns the result.
func say(t *testing.T, cs *mcp.ClientSession, text string) *mcp.CallToolResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), within)
	defer cancel()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "message", Arguments: map[string]any{"text": text}})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	return res
}

func texts(res *mcp.CallToolResult) []string {
	var out []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			out = append(out, tc.Text)
		} else {
			out = append(out, fmt.Sprintf("%T", c))
		}
	}
	return out
}

// raw sends req as written to the listener at u and returns every byte the server sent
// before it closed the connection (or the deadline passed).
func raw(t *testing.T, u string, req string) []byte {
	t.Helper()
	pu, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.Dial("tcp", pu.Host)
	if err != nil {
		t.Fatalf("dial %s: %v", pu.Host, err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(c, req); err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(c)
	return b
}

// post is a raw HTTP/1.1 request to /mcp-like paths: method, path, headers and a JSON-RPC
// body, sent with Expect: 100-continue, so a server that reads the body says so first.
func post(host, method, path string, headers []string, body string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s %s HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nAccept: application/json, text/event-stream\r\nExpect: 100-continue\r\nContent-Length: %d\r\nConnection: close\r\n", method, path, host, len(body))
	for _, h := range headers {
		sb.WriteString(h + "\r\n")
	}
	sb.WriteString("\r\n" + body)
	return sb.String()
}

// status reads the status line of a raw answer, "" for none.
func status(b []byte) string {
	l, _ := bufio.NewReader(bytes.NewReader(b)).ReadString('\n')
	return strings.TrimSpace(l)
}

const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw","version":"1"}}}`
