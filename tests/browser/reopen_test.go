package browser_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"plebian/server/browser"
	"plebian/tests/fixtures/model"
	"plebian/tests/fixtures/web"
	"plebian/tests/kit"
)

// liveView is one viewer of Box.Live as the app dials it: its frames counted.
type liveView struct {
	c      *websocket.Conn
	frames chan struct{}
}

func dialLive(t *testing.T, srv *httptest.Server, query string) *liveView {
	t.Helper()
	ctx := context.Background()
	c, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+query, nil)
	if err != nil {
		var body []byte
		if resp != nil && resp.Body != nil {
			body, _ = io.ReadAll(resp.Body)
		}
		t.Fatalf("live view%s: %v: %s", query, err, body)
	}
	v := &liveView{c: c, frames: make(chan struct{}, 1)}
	go func() {
		for {
			typ, _, err := c.Read(ctx)
			if err != nil {
				return
			}
			if typ == websocket.MessageBinary {
				select {
				case v.frames <- struct{}{}:
				default:
				}
			}
		}
	}()
	return v
}

// send is one input as A12 sends it, 200 ms after the last (a12_test.go send).
func (v *liveView) send(in map[string]any) {
	b, _ := json.Marshal(in)
	v.c.Write(context.Background(), websocket.MessageText, b)
	time.Sleep(200 * time.Millisecond)
}

// close leaves the view and waits, within the suite's 10 s, for the box to close the
// browser once nothing else needs it.
func (v *liveView) close(t *testing.T, box *browser.Box, closes bool) {
	t.Helper()
	v.c.Close(websocket.StatusNormalClosure, "")
	if closes {
		kit.Until(t, 10*time.Second, "the browser to close once the view closed", func() bool { return box.Guard() == nil })
	}
}

// D31 (n.browser), PL-09, A12: the browser closes as a browse task ends, and the live
// view the owner opens afterwards, from the browse step in chat, starts it again on the
// agent's page as the task left it, loaded before the view is served, so the owner's
// keys sent at once sign in there; the password is in nothing the server wrote. Driven
// through Box as the server drives it: the real loop, browse and Box.Live. A live view
// when the agent never browsed shows a blank page and reaches no site; a sign-in's
// throwaway view is not remembered as the agent's page.
func TestLiveViewReopensAgentsPage(t *testing.T) {
	node, cli := mcpCli(t)
	dir := t.TempDir()
	const password = "pw-fixture-live"
	site := web.New("owner", password)
	ws := httptest.NewServer(site.Handler())
	t.Cleanup(ws.Close)
	signin, search := ws.URL+"/store/signin", ws.URL+"/store/search?q=throwaway"
	var k *kit.Kit
	work, profile := t.TempDir(), t.TempDir()
	box := &browser.Box{Chrome: chrome(t), Node: node, MCPCli: cli, Profile: profile, Work: work,
		SignIns: map[string]browser.SignIn{"store": {URL: search, Cookies: map[string]string{"never": "127.0.0.1"}, Required: []string{"never"}}},
		HandBack: func(ctx context.Context, page string) {
			if err := k.L.Enqueue(ctx, "wheel", page); err != nil {
				t.Error(err)
			}
		}}
	t.Cleanup(box.StopIfIdle)
	br := browser.Browse{B: box}
	k = kit.NewIn(t, dir, "anthropic", model.Script{Steps: []*model.Step{
		call("browse", `{"task":"Open `+signin+` and wait there for the owner."}`),
		{Match: "sign-in page is open", Reply: &model.Reply{Text: "Take the wheel to sign in."}},
		{Match: `kind="wheel"`, Reply: &model.Reply{Text: "You're back from the sign-in page."}},
	}, Default: &model.Reply{Text: "Noted."}}, nil, &subBrowse{b: &br, k: &k})
	k.Sub.SetScript(model.Script{Steps: []*model.Step{
		{Match: "wait there for the owner", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browser_navigate", Input: json.RawMessage(`{"url":"` + signin + `"}`)}}}},
		{Match: "Password", Reply: &model.Reply{Text: "The sign-in page is open."}},
	}})
	srv := httptest.NewServer(http.HandlerFunc(box.Live))
	t.Cleanup(srv.Close)
	count := func(method, path string) int {
		n := 0
		for _, r := range site.Requests("store") {
			if r.Method == method && strings.HasPrefix(r.URL, path) {
				n++
			}
		}
		return n
	}

	// The agent never browsed: the view opens the browser blank and reaches no site.
	v := dialLive(t, srv, "")
	v.close(t, box, true)
	if n := len(site.Requests("store")); n != 0 {
		t.Fatalf("a live view before the agent browsed reached the site %d times", n)
	}

	// The browse task leaves the agent's page on the sign-in page; the browser closes.
	k.Say("open the store sign-in page")
	if box.Guard() != nil {
		t.Fatal("the browser stayed open after the browse task ended")
	}
	if n := count("GET", "/store/signin"); n != 1 {
		t.Fatalf("the browse task loaded the sign-in page %d times", n)
	}

	// A sign-in's throwaway view, left at once: its page is the owner's, not the agent's.
	v = dialLive(t, srv, "?sign_in=store")
	v.close(t, box, true)
	if n := count("GET", "/store/search"); n != 1 {
		t.Fatalf("the sign-in's throwaway page loaded %d times", n)
	}

	// The owner opens the live view of the agent's page and signs in at once.
	v = dialLive(t, srv, "")
	v.send(map[string]any{"type": "take"})
	v.send(map[string]any{"type": "key", "key": "Tab"})
	v.send(map[string]any{"type": "key", "text": "owner"})
	v.send(map[string]any{"type": "key", "key": "Tab"})
	v.send(map[string]any{"type": "key", "text": password})
	v.send(map[string]any{"type": "key", "key": "Enter"})
	kit.Until(t, 10*time.Second, "the owner's sign-in in the live view to reach the store", func() bool {
		for _, r := range site.Requests("store") {
			if r.Method == "POST" && strings.HasPrefix(r.URL, "/store/signin") && bytes.Contains(r.Body, []byte(password)) {
				return true
			}
		}
		return false
	})
	select {
	case <-v.frames:
	case <-time.After(10 * time.Second):
		t.Fatal("the live view sent no frames")
	}
	// Opened once by the task and once by the view; the throwaway page was not.
	if n, s := count("GET", "/store/signin"), count("GET", "/store/search"); n != 2 || s != 1 {
		t.Fatalf("the live view opened the sign-in page %d times in all and the throwaway page %d times", n, s)
	}
	v.send(map[string]any{"type": "give"})
	v.close(t, box, true)
	k.Run()
	heard := false
	for _, r := range k.Requests() {
		heard = heard || bytes.Contains(r, []byte(`kind=\"wheel\"`))
	}
	if !heard {
		t.Fatal("handing the wheel back opened no turn")
	}
	// Nothing the server wrote holds the password: its store and blobs, and Playwright
	// MCP's directory (the profile is Chromium's own).
	for _, root := range []string{dir, work} {
		filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if b, _ := os.ReadFile(p); bytes.Contains(b, []byte(password)) {
					t.Errorf("the password is in %s", p)
				}
			}
			return nil
		})
	}
}

// PL-09: a live view opened while the browser is up (a held draft keeps it open) shows
// the agent's page as it stands, not loaded again, nor the page an earlier task's
// browser closed on.
func TestLiveViewOnOpenBrowserNotReloaded(t *testing.T) {
	node, cli := mcpCli(t)
	ctx := context.Background()
	site := web.New("owner", "pw-fixture")
	ws := httptest.NewServer(site.Handler())
	t.Cleanup(ws.Close)
	var k *kit.Kit
	var held []int64
	box := &browser.Box{Chrome: chrome(t), Node: node, MCPCli: cli, Profile: t.TempDir(), Work: t.TempDir(),
		Draft: func(ctx context.Context, _ int64, reqs []browser.Request) (int64, error) {
			id, err := k.L.HeldDraft(ctx, reqs[0].Shown())
			held = append(held, id)
			return id, err
		}}
	t.Cleanup(func() {
		if g := box.Guard(); g != nil {
			for _, id := range held {
				g.Drop(ctx, id)
			}
		}
		box.StopIfIdle()
	})
	br := browser.Browse{B: box}
	search, store := ws.URL+"/store/search?q=gravel", ws.URL+"/store/"
	k = kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: "look up gravel", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browse", Input: json.RawMessage(`{"task":"Look up gravel at ` + search + `."}`)}}}},
		{Match: "buy from the store", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browse", Input: json.RawMessage(`{"task":"Open ` + store + ` and press Buy."}`)}}}},
	}, Default: &model.Reply{Text: "Noted."}}, &subBrowse{b: &br, k: &k})
	k.Sub.SetScript(model.Script{Steps: []*model.Step{
		{Match: "Look up gravel at", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browser_navigate", Input: json.RawMessage(`{"url":"` + search + `"}`)}}}},
		{Match: "Results", Reply: &model.Reply{Text: "Found gravel."}},
		{Match: "press Buy", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browser_navigate", Input: json.RawMessage(`{"url":"` + store + `"}`)}}}},
		{Match: "Ridgeline Supply", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browser_evaluate", Input: json.RawMessage(`{"function":"() => { document.getElementById('buy').click(); return 'clicked' }"}`)}}}},
	}, Default: &model.Reply{Text: "Pressed Buy."}})
	k.Say("look up gravel at the store")
	if box.Guard() != nil {
		t.Fatal("the browser stayed open after the first browse task ended")
	}
	k.Say("buy from the store")
	if box.Guard() == nil {
		t.Fatal("the browser closed while a draft held its order")
	}
	loads := func(path string) int {
		n := 0
		for _, r := range site.Requests("store") {
			if r.Method == "GET" && r.URL == path {
				n++
			}
		}
		return n
	}
	srv := httptest.NewServer(http.HandlerFunc(box.Live))
	t.Cleanup(srv.Close)
	v := dialLive(t, srv, "")
	select {
	case <-v.frames:
	case <-time.After(10 * time.Second):
		t.Fatal("the live view sent no frames")
	}
	v.close(t, box, false)
	if s, st := loads("/store/search?q=gravel"), loads("/store/"); s != 1 || st != 1 {
		t.Fatalf("with the browser open, the live view loaded pages again: the first task's page %d times in all, the store page %d times in all", s, st)
	}
}
