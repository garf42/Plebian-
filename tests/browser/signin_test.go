package browser_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"plebian/server/browser"
	"plebian/tests/fixtures/texts"
)

// The texts link's Google sign-in: the owner signs in by hand in a throwaway context
// seen through the live view; once Messages' cookies exist they are handed over, the
// context is disposed, the view closes, and the agent's profile holds none of them
// (D6, D7).
func TestSignInThrowaway(t *testing.T) {
	ctx := context.Background()
	c, err := browser.Launch(ctx, chrome(t), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	x, err := browser.Dial(ctx, c.WS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.Close() })
	var drafts int
	g := &browser.Guard{C: x, Draft: func(context.Context, int64, []browser.Request) (int64, error) { drafts++; return int64(drafts), nil }}
	if err := g.Watch(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100 && g.Page() == ""; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	agentPage := g.Page()
	const password = "pw-google-fixture"
	fake := texts.New("owner@example.com", password)
	gs := httptest.NewServer(fake.Handler())
	defer gs.Close()
	host, _ := url.Parse(gs.URL)
	want := map[string]string{}
	for _, n := range texts.Cookies {
		want[n] = host.Hostname()
	}
	handed := make(chan map[string]string, 1)
	var ctxAtHand []string
	var logs bytes.Buffer
	var handBacks int32
	lv := &browser.Live{G: g, Log: log.New(&logs, "", 0), HandBack: func(string) { atomic.AddInt32(&handBacks, 1) }}
	si := browser.SignIn{URL: gs.URL + "/AccountChooser?continue=" + url.QueryEscape(gs.URL+"/web/config"), Cookies: want, Required: texts.Cookies,
		Hand: func(ctx context.Context, c map[string]string) error {
			ctxAtHand, _ = g.Contexts(ctx)
			handed <- c
			return nil
		}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { lv.SignIn(w, r, si) }))
	defer srv.Close()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	frames, closed := 0, make(chan websocket.StatusCode, 1)
	go func() {
		for {
			typ, _, err := ws.Read(ctx)
			if err != nil {
				closed <- websocket.CloseStatus(err)
				return
			}
			if typ == websocket.MessageBinary {
				frames++
			}
		}
	}()
	time.Sleep(time.Second) // the sign-in page loads
	if !g.Holding() {
		select {
		case code := <-closed:
			t.Logf("view closed %d", code)
		default:
		}
		t.Fatalf("the wheel is not the owner's during the sign-in (log %q)", logs.String())
	}
	inside, _ := g.Contexts(ctx)
	send := func(v map[string]any) {
		b, _ := json.Marshal(v)
		ws.Write(ctx, websocket.MessageText, b)
		time.Sleep(150 * time.Millisecond)
	}
	// No "take": the wheel is the owner's from the start of a sign-in.
	send(map[string]any{"type": "key", "key": "Tab"})
	send(map[string]any{"type": "key", "text": "owner@example.com"})
	send(map[string]any{"type": "key", "key": "Tab"})
	send(map[string]any{"type": "key", "text": password})
	send(map[string]any{"type": "key", "key": "Enter"})
	var cookies map[string]string
	select {
	case cookies = <-handed:
	case <-time.After(20 * time.Second):
		resp, _ := http.Get(gs.URL + "/control/requests")
		var reqs []struct{ Method, URL string }
		json.NewDecoder(resp.Body).Decode(&reqs)
		cs, _ := g.Cookies(ctx, inside[0])
		t.Fatalf("no cookies were handed over; the fake saw %v; the context holds %v", reqs, cs)
	}
	for _, n := range texts.Cookies {
		if cookies[n] == "" {
			t.Fatalf("handed over without %s: %v", n, cookies)
		}
	}
	select {
	case code := <-closed:
		if code != websocket.StatusNormalClosure {
			t.Fatalf("the view closed with %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the live view stayed open after the hand-over")
	}
	if frames == 0 {
		t.Fatal("the sign-in streamed no frames")
	}
	profile, _ := g.Cookies(ctx, "")
	for _, k := range profile {
		if _, ok := want[k.Name]; ok {
			t.Fatalf("D7: the agent's profile holds the Google session's %s", k.Name)
		}
	}
	if len(inside) != 1 || len(ctxAtHand) != 1 || ctxAtHand[0] != inside[0] {
		t.Fatalf("contexts: %v during the sign-in, %v at the hand-over", inside, ctxAtHand)
	}
	var after []string
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if after, _ = g.Contexts(ctx); len(after) == 0 {
			break
		}
	}
	if len(after) != 0 {
		t.Fatalf("D6: the throwaway context outlived the hand-over: %v", after)
	}
	if g.Holding() || g.Page() != agentPage || drafts != 0 {
		t.Fatalf("after the sign-in: wheel held %v, agent page %q (was %q), drafts %d", g.Holding(), g.Page(), agentPage, drafts)
	}
	if strings.Contains(logs.String(), password) {
		t.Fatal("the password reached the log")
	}
	// n.browser D8: the sign-in's page is the owner's alone; ending it is no hand-back of the
	// agent's page, so it opens no turn.
	if n := atomic.LoadInt32(&handBacks); n != 0 {
		t.Fatalf("D8: ending the sign-in was heard as %d hand-back(s) of the agent's page", n)
	}
}
