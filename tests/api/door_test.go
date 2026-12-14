package api_test

import (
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
	"slices"
	"strings"
	"testing"
	"time"

	"plebian/server/api"
	"plebian/server/door"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// n.api D35: a door's owner message and the agent's replies in its exchange carry
// "via":"door" in the message event, the thread and the day page; a phone's carry no via.
// Door replies are never pushed (notify false).
func TestDoorMessagesCarryVia(t *testing.T) {
	p := pairedServer(t, api.Hooks{})
	if err := p.k.Model.SetScript(model.Script{Default: &model.Reply{Text: "Noted."}}); err != nil {
		t.Fatal(err)
	}
	if code, _ := p.do("POST", "/v1/messages", `{"client_msg_id":"c1","text":"the pump is back on","sent_at":"2026-11-27T15:00:00Z"}`, false); code != 200 {
		t.Fatalf("a phone message answered %d", code)
	}
	p.k.Clock.Advance(2 * time.Minute)
	p.k.Run()
	door := p.k.OpenDoor()
	p.k.DoorSay(door, "what did I say about the pump")

	type msg struct{ from, text, via string }
	read := func(where string, evs []any) []msg {
		var out []msg
		for _, e := range evs {
			e := e.(map[string]any)
			if e["type"] != "message" {
				continue
			}
			via, _ := e["via"].(string)
			if v, ok := e["via"]; ok && via != "door" {
				t.Fatalf("%s: via %v", where, v)
			}
			out = append(out, msg{e["from"].(string), e["text"].(string), via})
			if e["from"] == "agent" && via == "door" && e["notify"] != false {
				t.Fatalf("%s: a door reply is pushed: notify %v", where, e["notify"])
			}
		}
		return out
	}
	want := []msg{{"owner", "the pump is back on", ""}, {"agent", "Noted.", ""}, {"owner", "what did I say about the pump", "door"}, {"agent", "Noted.", "door"}}
	check := func(where string, got []msg) {
		if len(got) != len(want) {
			t.Fatalf("%s: %v, want %v", where, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: %v, want %v", where, got, want)
			}
		}
	}

	_, th := p.do("GET", "/v1/thread", "", false)
	check("thread", read("thread", th["events"].([]any)))
	_, day := p.do("GET", "/v1/days/2026-11-27", "", false)
	check("day page", read("day page", day["thread"].([]any)))
	evs, err := p.k.S.EventsAfter(context.Background(), 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	var raw []any
	for _, e := range evs {
		var m map[string]any
		json.Unmarshal(e.Body, &m)
		if m == nil {
			continue
		}
		m["type"] = e.Type
		raw = append(raw, m)
	}
	check("message events", read("message events", raw))
}

// doorServer is a paired server with the door, as serve() assembles it: its listener opens at
// start when a door is open, and each URL it tells is recorded.
type doorServer struct {
	*paired
	a    *api.Server
	urls []string
	n    int
}

func newDoorServer(t *testing.T, k *kit.Kit) *doorServer {
	d := &doorServer{}
	d.a = &api.Server{S: k.S, Clock: k.Clock, Door: door.New(k.S, k.L), OnDoorURL: func(u string) { d.urls = append(d.urls, u) }}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	d.a.StartDoor(ctx)
	srv := httptest.NewServer(d.a.Handler())
	t.Cleanup(srv.Close)
	d.paired = &paired{t: t, k: k, url: srv.URL}
	return d
}

// pair pairs a device on d and keeps its token and key.
func (d *doorServer) pair() {
	code, err := api.NewPairCode(context.Background(), d.k.S, "2026-11-27T00:00:00Z")
	if err != nil {
		d.t.Fatal(err)
	}
	d.key, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&d.key.PublicKey)
	pb, _ := json.Marshal(map[string]string{"code": code, "public_key": base64.StdEncoding.EncodeToString(der), "name": "phone"})
	resp, err := http.Post(d.url+"/v1/pair", "application/json", bytes.NewReader(pb))
	if err != nil || resp.StatusCode != 200 {
		d.t.Fatalf("pair: %v %v", err, resp)
	}
	var p struct{ Token string }
	json.NewDecoder(resp.Body).Decode(&p)
	resp.Body.Close()
	d.token = p.Token
}

func (d *doorServer) act(door string, sign bool) (int, map[string]any) {
	d.n++
	return d.do("POST", "/v1/admin/door", fmt.Sprintf(`{"door":%q,"nonce":"d%d","at":"2026-11-27T15:00:00Z"}`, door, d.n), sign)
}

func (d *doorServer) card() map[string]any {
	_, out := d.do("GET", "/v1/setup", "", false)
	cards, _ := out["cards"].([]any)
	for _, c := range cards {
		if c := c.(map[string]any); c["id"] == "door" {
			return c
		}
	}
	return nil
}

// doorAnswers sends req to the listener at u and returns what it sent back; refused is set
// when nothing listens there.
func doorAnswers(t *testing.T, u, req string) (got []byte, refused bool) {
	t.Helper()
	pu, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.DialTimeout("tcp", pu.Host, 5*time.Second)
	if err != nil {
		return nil, true
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	io.WriteString(c, req)
	b, _ := io.ReadAll(c)
	return b, false
}

func doorRequest(u, method, path, token, body string) string {
	pu, _ := url.Parse(u)
	h := ""
	if token != "" {
		h = "Authorization: Bearer " + token + "\r\n"
	}
	return fmt.Sprintf("%s %s HTTP/1.1\r\nHost: %s\r\n%sContent-Type: application/json\r\nAccept: application/json, text/event-stream\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", method, path, pu.Host, h, len(body), body)
}

const doorInit = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw","version":"1"}}}`

func doorOpen(t *testing.T, u, token string) bool {
	got, _ := doorAnswers(t, u, doorRequest(u, "POST", "/mcp", token, doorInit))
	return bytes.HasPrefix(got, []byte("HTTP/1.1 200 OK"))
}

func (d *doorServer) doors() (all, open int) {
	d.k.S.DB.QueryRow(`SELECT COUNT(*), COUNT(*) FILTER (WHERE revoked_at IS NULL) FROM doors`).Scan(&all, &open)
	return
}

// n.api D25: the door's open and close are signed admin acts, the act named in the signed
// body: a bearer alone, another key, another act's signed body, a door body posted as another
// act, or a replay opens or closes nothing.
func TestDoorActionSigned(t *testing.T) {
	d := newDoorServer(t, kit.New(t, "anthropic", model.Script{}))
	d.pair()
	if code, _ := d.act("open", false); code != http.StatusForbidden {
		t.Fatalf("open with a bearer token alone: %d", code)
	}
	signed := func(path, body string, key *ecdsa.PrivateKey) int {
		req, _ := http.NewRequest("POST", d.url+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+d.token)
		h := sha256.Sum256([]byte(body))
		sig, _ := ecdsa.SignASN1(rand.Reader, key, h[:])
		req.Header.Set("X-Plebian-Signature", base64.StdEncoding.EncodeToString(sig))
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if code := signed("/v1/admin/door", `{"door":"open","nonce":"o1","at":"2026-11-27T15:00:00Z"}`, other); code != http.StatusForbidden {
		t.Fatalf("open signed by another key: %d", code)
	}
	if code := signed("/v1/admin/door", `{"item":"u1","nonce":"o2","at":"2026-11-27T15:00:00Z"}`, d.key); code == 200 {
		t.Fatal("an approve's signed body opened the door")
	}
	if code := signed("/v1/admin/door", `{"door":"ajar","nonce":"o3","at":"2026-11-27T15:00:00Z"}`, d.key); code == 200 {
		t.Fatal("a door act that is neither open nor close was taken")
	}
	if code := signed("/v1/admin/approve", `{"door":"open","nonce":"o4","at":"2026-11-27T15:00:00Z"}`, d.key); code == 200 {
		t.Fatal("a door body posted as an approve was taken")
	}
	if all, _ := d.doors(); all != 0 {
		t.Fatalf("%d doors before a signed open", all)
	}
	body := `{"door":"open","nonce":"o5","at":"2026-11-27T15:00:00Z"}`
	req, _ := http.NewRequest("POST", d.url+"/v1/admin/door", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+d.token)
	h := sha256.Sum256([]byte(body))
	sig, _ := ecdsa.SignASN1(rand.Reader, d.key, h[:])
	req.Header.Set("X-Plebian-Signature", base64.StdEncoding.EncodeToString(sig))
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var opened map[string]string
	json.NewDecoder(r.Body).Decode(&opened)
	r.Body.Close()
	if r.StatusCode != 200 || opened["url"] == "" || opened["token"] == "" || len(opened) != 2 {
		t.Fatalf("a signed open answered %d %v", r.StatusCode, opened)
	}
	if !doorOpen(t, opened["url"], opened["token"]) {
		t.Fatal("the opened door does not answer its token")
	}
	if code := signed("/v1/admin/door", body, d.key); code != http.StatusForbidden {
		t.Fatalf("a replayed open: %d", code)
	}
	if all, open := d.doors(); all != 1 || open != 1 {
		t.Fatalf("%d doors, %d open, after one open and its replay", all, open)
	}
	if code, out := d.act("close", false); code != http.StatusForbidden {
		t.Fatalf("close with a bearer token alone: %d %v", code, out)
	}
	if code, out := d.act("close", true); code != 200 || len(out) != 0 {
		t.Fatalf("a signed close answered %d %v", code, out)
	}
	if code, out := d.act("close", true); code != 200 || len(out) != 0 {
		t.Fatalf("a signed close with no door open answered %d %v", code, out)
	}
	if _, open := d.doors(); open != 0 {
		t.Fatalf("%d doors open after close", open)
	}
}

// n.api D26: the door's listener serves the door's handler alone: no route of the API answers
// there, whatever the token.
func TestDoorListenerServesOnlyTheDoor(t *testing.T) {
	d := newDoorServer(t, kit.New(t, "anthropic", model.Script{}))
	d.pair()
	_, out := d.act("open", true)
	u, tok := out["url"].(string), out["token"].(string)
	if !doorOpen(t, u, tok) {
		t.Fatal("the door does not answer its token")
	}
	for _, path := range []string{"/v1/version", "/v1/setup", "/v1/thread", "/v1/week", "/"} {
		for _, token := range []string{d.token, tok, ""} {
			if got, _ := doorAnswers(t, u, doorRequest(u, "GET", path, token, "")); len(got) != 0 {
				t.Fatalf("GET %s answered on the door's listener: %q", path, got)
			}
		}
	}
}

// n.api D27: the door's listener exists only while a door is open: none at a start with no
// door, opened on open and at a start with one open, closed on close.
func TestDoorListenerOnlyWhileOpen(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{})
	d := newDoorServer(t, k)
	d.pair()
	if len(d.urls) != 0 || d.card()["status"] != "not connected" || d.card()["url"] != nil {
		t.Fatalf("with no door: listener urls %v, card %v", d.urls, d.card())
	}
	_, out := d.act("open", true)
	u, tok := out["url"].(string), out["token"].(string)
	if !slices.Equal(d.urls, []string{u}) || d.card()["status"] != "connected" || d.card()["url"] != u || !doorOpen(t, u, tok) {
		t.Fatalf("after open: listener urls %v, card %v", d.urls, d.card())
	}
	again := newDoorServer(t, k) // a start with a door open
	if len(again.urls) != 1 || !doorOpen(t, again.urls[0], tok) {
		t.Fatalf("a start with a door open: listener urls %v", again.urls)
	}
	d.act("close", true)
	if !slices.Equal(d.urls, []string{u, ""}) || d.card()["status"] != "not connected" || d.card()["url"] != nil {
		t.Fatalf("after close: listener urls %v, card %v", d.urls, d.card())
	}
	if _, refused := doorAnswers(t, u, doorRequest(u, "POST", "/mcp", tok, doorInit)); !refused {
		t.Fatal("the door's listener still listens after close")
	}
	if after := newDoorServer(t, k); len(after.urls) != 0 {
		t.Fatalf("a start with no door open opened a listener: %v", after.urls)
	}
}

// n.api D31: the door's card carries its status and URL, never its token.
func TestDoorCardNeverCarriesToken(t *testing.T) {
	d := newDoorServer(t, kit.New(t, "anthropic", model.Script{}))
	d.pair()
	_, out := d.act("open", true)
	tok := out["token"].(string)
	req, _ := http.NewRequest("GET", d.url+"/v1/setup", nil)
	req.Header.Set("Authorization", "Bearer "+d.token)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if bytes.Contains(b, []byte(tok)) {
		t.Fatalf("GET /v1/setup carries the door's token: %s", b)
	}
	c := d.card()
	var keys []string
	for k := range c {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"id", "required", "status", "url"}) || c["status"] != "connected" || c["url"] != out["url"] || c["required"] != false {
		t.Fatalf("the door's card: %v", c)
	}
}

// waitAsks waits for the node to have been asked for the certificate pair at least k times
// (the door's opening asks for it beside the listener).
func waitAsks(t *testing.T, n *node, k int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for len(n.certAsks()) < k {
		if time.Now().After(deadline) {
			t.Fatalf("the node was asked for the certificate %d times, want %d", len(n.certAsks()), k)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// n.api D28: the door's certificate is asked for by the server itself on its tick (Renew, at
// the night's page cut) and renewed in that call once a third of its lifetime is all that is
// left, since a Funnel-only listener gets no background renewal at the pinned tsnet.
func TestDoorCertRenewedOnTick(t *testing.T) {
	n := funnelNode()
	ns := newNodeServer(t, kit.New(t, "anthropic", model.Script{}), n)
	ns.pair()
	ns.act("open", true)
	waitAsks(t, n, 2)
	if c := ns.waitCard("connected"); c["status"] != "connected" {
		t.Fatalf("the door's card after open: %v", c)
	}
	n.mu.Lock()
	n.notBefore = time.Now().Add(-n.life * 3 / 4) // the night it is due: a quarter of its life left
	issued := n.issued
	n.mu.Unlock()
	ns.a.Renew(context.Background())
	n.mu.Lock()
	renewed := n.issued - issued
	left := time.Until(n.notBefore.Add(n.life))
	n.mu.Unlock()
	asks := n.certAsks()
	if renewed != 1 || left < n.life*2/3 || !slices.Contains(asks, n.life/3) {
		t.Fatalf("the tick renewed %d times (asks %v), leaving %v of %v", renewed, asks, left, n.life)
	}
	ns.a.Renew(context.Background())
	n.mu.Lock()
	again := n.issued - issued
	n.mu.Unlock()
	if again != 1 {
		t.Fatalf("a fresh certificate was renewed again on the next tick: %d renewals", again)
	}
	if c := ns.card(); c["status"] != "connected" {
		t.Fatalf("the door's card after a renewal: %v", c)
	}
}

// n.api D29: a renewal that fails is the door card's status and one question to the owner,
// however many ticks it keeps failing and across a restart; it clears when a renewal passes,
// and a later failure is told again.
func TestDoorCertFailureToldOnce(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{})
	n := funnelNode()
	ns := newNodeServer(t, k, n)
	ns.pair()
	ns.act("open", true)
	waitAsks(t, n, 2)
	ns.waitCard("connected")
	fail := func(on bool) {
		n.mu.Lock()
		n.failRenew = on
		n.notBefore = time.Now().Add(-n.life * 3 / 4)
		n.mu.Unlock()
	}
	fail(true)
	for range 3 {
		ns.a.Renew(context.Background())
	}
	c := ns.card()
	if q := ns.questions(); c["status"] != "certificate failed" || c["url"] != "https://"+funnelDomain+"/mcp" || len(q) != 1 || !strings.Contains(q[0], "certificate") {
		t.Fatalf("three failing ticks: card %v, questions %q", c, q)
	}
	fail(false)
	ns.a.Renew(context.Background())
	if c := ns.card(); c["status"] != "connected" || len(ns.questions()) != 1 {
		t.Fatalf("a renewal that passed: card %v, questions %q", c, ns.questions())
	}
	fail(true)
	ns.a.Renew(context.Background())
	ns.a.Renew(context.Background())
	if q := ns.questions(); len(q) != 2 || ns.card()["status"] != "certificate failed" {
		t.Fatalf("failing again after it passed: questions %q, card %v", q, ns.card())
	}
	again := newNodeServer(t, k, n) // a restart while it still fails
	again.token = ns.token
	if c := again.waitCard("certificate failed"); c["status"] != "certificate failed" {
		t.Fatalf("after a restart, still failing: card %v", c)
	}
	again.a.Renew(context.Background())
	if q := again.questions(); len(q) != 0 {
		t.Fatalf("a restart told the same failure again: %q", q)
	}
}
