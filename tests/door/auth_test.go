package door_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plebian/tests/fixtures/model"
)

// nothing reports whether the listener at u sent no byte at all for req: the connection
// refused, or closed with nothing written.
func nothing(t *testing.T, u, req string) (bool, []byte) {
	t.Helper()
	pu, _ := url.Parse(u)
	if c, err := net.DialTimeout("tcp", pu.Host, 5*time.Second); err != nil {
		return true, nil
	} else {
		c.Close()
	}
	b := raw(t, u, req)
	return len(b) == 0, b
}

// answered reports whether an authorised initialize with token is answered 200 at u.
func answered(t *testing.T, u, token string) bool {
	t.Helper()
	pu, _ := url.Parse(u)
	b := raw(t, u, post(pu.Host, "POST", "/mcp", []string{"Authorization: Bearer " + token}, initialize))
	return bytes.Contains(b, []byte("HTTP/1.1 200 OK\r\n"))
}

// n.door D2, D3, MR-2: a request with no token, a wrong one, a revoked one, on any other path
// or with any other method gets no HTTP response at all: not a 401, 404 or 405, and not the
// 100 Continue a server sends once something reads the body.
func TestUnauthorisedGetsNoResponse(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	u, revoked := b.open()
	_, tok := b.open() // opening again revokes the first door
	pu, _ := url.Parse(u)
	host := pu.Host
	auth := "Authorization: Bearer " + tok
	// What the door answers its token, as Claude asks it: the body is read (100 Continue),
	// then answered.
	if got := raw(t, u, post(host, "POST", "/mcp", []string{auth}, initialize)); !bytes.HasPrefix(got, []byte("HTTP/1.1 100 Continue\r\n\r\nHTTP/1.1 200 OK\r\n")) {
		t.Fatalf("the door's token on POST /mcp: %q", got)
	}
	cases := map[string]string{
		"no token":             post(host, "POST", "/mcp", nil, initialize),
		"an empty bearer":      post(host, "POST", "/mcp", []string{"Authorization: Bearer "}, initialize),
		"a wrong token":        post(host, "POST", "/mcp", []string{"Authorization: Bearer " + base64.RawURLEncoding.EncodeToString(make([]byte, 32))}, initialize),
		"a revoked token":      post(host, "POST", "/mcp", []string{"Authorization: Bearer " + revoked}, initialize),
		"another scheme":       post(host, "POST", "/mcp", []string{"Authorization: Basic " + tok}, initialize),
		"the token twice":      post(host, "POST", "/mcp", []string{auth, auth}, initialize),
		"the token in a query": post(host, "POST", "/mcp?token="+tok, nil, initialize),
		"OPTIONS *":            post(host, "OPTIONS", "*", []string{auth}, ""),
		"OPTIONS * untokened":  post(host, "OPTIONS", "*", nil, ""),
	}
	for _, p := range []string{"/", "/mcp/", "/MCP", "/mcp/x", "//mcp", "/v1/version", "/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server"} {
		cases["POST "+p] = post(host, "POST", p, []string{auth}, initialize)
		cases["POST "+p+" untokened"] = post(host, "POST", p, nil, initialize)
	}
	for _, m := range []string{"GET", "HEAD", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE"} {
		cases[m+" /mcp"] = post(host, m, "/mcp", []string{auth}, initialize)
		cases[m+" /mcp untokened"] = post(host, m, "/mcp", nil, initialize)
	}
	for name, req := range cases {
		if ok, got := nothing(t, u, req); !ok {
			t.Errorf("%s: the door answered %q", name, got)
		}
	}
	if !answered(t, u, tok) {
		t.Fatal("the door stopped answering its token")
	}
}

// n.door D4, D5: a paired device's token reads nothing on the door, and the door's token reads
// nothing on the API.
func TestTokensDoNotCross(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	u, tok := b.open()
	pu, _ := url.Parse(u)
	apiGet := func(path, token string) int {
		req, _ := http.NewRequest("GET", b.api+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if !answered(t, u, tok) || apiGet("/v1/setup", b.device) != 200 {
		t.Fatal("the door's token on the door, or the device's on the API, is not answered")
	}
	if ok, got := nothing(t, u, post(pu.Host, "POST", "/mcp", []string{"Authorization: Bearer " + b.device}, initialize)); !ok {
		t.Fatalf("a device's token on the door: %q", got)
	}
	for _, path := range []string{"/v1/setup", "/v1/thread", "/v1/today", "/v1/open", "/v1/week", "/v1/days", "/v1/thread?token=" + tok} {
		token := tok
		if strings.Contains(path, "?token=") {
			token = ""
		}
		if code := apiGet(path, token); code != http.StatusUnauthorized {
			t.Errorf("the door's token on GET %s: %d, want 401", path, code)
		}
	}
	req, _ := http.NewRequest("POST", b.api+"/v1/messages", strings.NewReader(`{"client_msg_id":"c1","text":"hello"}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the door's token on POST /v1/messages: %d, want 401", r.StatusCode)
	}
}

// n.door D14, D15: opening again revokes the open door, so at most one token reads the door,
// and the token is looked up on every request, never held from start: a door open across a
// restart is revoked by the next open at once; close ends access and the listener.
func TestRevokeEndsAccess(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	_, first := b.open()
	b.restart()
	if !answered(t, b.doorURL(), first) {
		t.Fatal("the open door's token is not answered after a restart")
	}
	_, second := b.open()
	var open int
	b.k.S.DB.QueryRow(`SELECT COUNT(*) FROM doors WHERE revoked_at IS NULL`).Scan(&open)
	if open != 1 {
		t.Fatalf("%d unrevoked doors after opening twice", open)
	}
	if !answered(t, b.doorURL(), second) {
		t.Fatal("the new token is not answered")
	}
	pu, _ := url.Parse(b.doorURL())
	if ok, got := nothing(t, b.doorURL(), post(pu.Host, "POST", "/mcp", []string{"Authorization: Bearer " + first}, initialize)); !ok {
		t.Fatalf("the revoked token: %q", got)
	}
	u := b.doorURL()
	b.close()
	if ok, got := nothing(t, u, post(pu.Host, "POST", "/mcp", []string{"Authorization: Bearer " + second}, initialize)); !ok {
		t.Fatalf("the closed door's token: %q", got)
	}
}

// n.door D16: the token is in the open answer alone: no file the server writes holds it (the
// store, its log, the secrets file, the address file), and the store holds its SHA-256.
func TestOnlyTheHashIsKept(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	_, tok := b.open()
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if err != nil || len(raw) != 32 {
		t.Fatalf("the token %q is not 32 bytes in URL-safe base64 without padding", tok)
	}
	sum := sha256.Sum256([]byte(tok))
	var n int
	b.k.S.DB.QueryRow(`SELECT COUNT(*) FROM doors WHERE token_hash=? AND revoked_at IS NULL`, sum[:]).Scan(&n)
	if n != 1 {
		t.Fatal("the store does not hold the token's SHA-256")
	}
	b.stop() // the store and its log written out as they stand
	b.stop = nil
	files := 0
	filepath.WalkDir(b.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		c, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		files++
		if bytes.Contains(c, []byte(tok)) || bytes.Contains(c, raw) {
			t.Errorf("%s holds the token", p)
		}
		return nil
	})
	if files == 0 {
		t.Fatal("no file read")
	}
}

// n.door D21: the door speaks HTTP/1.1 alone: an HTTP/2 preface gets no HTTP/2 frame, and an
// h2c upgrade on an authorised request is not taken.
func TestDoorSpeaksHTTP11Only(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	u, tok := b.open()
	pu, _ := url.Parse(u)
	settings := "\x00\x00\x00\x04\x00\x00\x00\x00\x00" // an empty SETTINGS frame
	got := raw(t, u, "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"+settings)
	if len(got) >= 9 && got[3] == 0x04 {
		t.Fatalf("an HTTP/2 preface was answered with an HTTP/2 SETTINGS frame: %q", got)
	}
	if bytes.Contains(got, []byte("200")) {
		t.Fatalf("an HTTP/2 preface was answered: %q", got)
	}
	up := post(pu.Host, "POST", "/mcp", []string{"Authorization: Bearer " + tok, "Upgrade: h2c", "HTTP2-Settings: AAMAAABkAAQAoAAAAAIAAAAA", "Connection: Upgrade, HTTP2-Settings"}, initialize)
	got = raw(t, u, up)
	if bytes.Contains(got, []byte("101 Switching Protocols")) {
		t.Fatalf("an h2c upgrade was taken: %q", got)
	}
	if !bytes.Contains(got, []byte("HTTP/1.1 200 OK")) {
		t.Fatalf("an authorised request offering h2c was not answered over HTTP/1.1: %q", got)
	}
}
