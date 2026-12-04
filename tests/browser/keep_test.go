package browser_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"plebian/server/browser"
	"plebian/tests/fixtures/model"
	"plebian/tests/fixtures/web"
	"plebian/tests/kit"
)

// navigate drives the agent's page through Playwright MCP, as a browse step does, and
// returns what the step read.
func navigate(t *testing.T, s *mcp.ClientSession, u string) string {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: "browser_navigate", Arguments: map[string]any{"url": u}})
	if err != nil {
		t.Fatal(err)
	}
	var text string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text += tc.Text
		}
	}
	return text
}

// stop closes the browser as the server does once nothing needs it, and finds it closed
// as StopIfIdle returns.
func stop(t *testing.T, box *browser.Box) time.Duration {
	t.Helper()
	t0 := time.Now()
	box.StopIfIdle()
	d := time.Since(t0)
	if box.Guard() != nil {
		t.Fatal("the browser stayed open with nothing needing it")
	}
	return d
}

// D34, D35 (n.browser), PL-09, AG-04, G274: the owner's sign-in in the live view outlasts
// the browser's idle stop. A browse task leaves the agent's page on the store's sign-in
// page and the browser closes; the owner opens the live view, signs in as A12 does and
// hands back; the view closes and the browser with it at once. The next browse task
// reaches the store signed in: the account page's request carries the session cookie the
// sign-in set (a session cookie: no Expires, no Max-Age), and so does every later start's.
func TestSignInKeptAcrossClose(t *testing.T) {
	node, cli := mcpCli(t)
	const password = "pw-fixture-keep"
	site := web.New("owner", password)
	ws := httptest.NewServer(site.Handler())
	t.Cleanup(ws.Close)
	signin, account := ws.URL+"/store/signin", ws.URL+"/store/account"
	box := &browser.Box{Chrome: chrome(t), Node: node, MCPCli: cli, Profile: t.TempDir(), Work: t.TempDir()}
	t.Cleanup(box.StopIfIdle)
	br := browser.Browse{B: box}
	var k *kit.Kit
	k = kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: "open the store sign-in page", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browse", Input: json.RawMessage(`{"task":"Open ` + signin + ` and wait there for the owner."}`)}}}},
		{Match: "read my store account", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browse", Input: json.RawMessage(`{"task":"Read the account page at ` + account + `."}`)}}}},
	}, Default: &model.Reply{Text: "Noted."}}, &subBrowse{b: &br, k: &k})
	k.Sub.SetScript(model.Script{Steps: []*model.Step{
		{Match: "wait there for the owner", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browser_navigate", Input: json.RawMessage(`{"url":"` + signin + `"}`)}}}},
		{Match: "Read the account page at", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browser_navigate", Input: json.RawMessage(`{"url":"` + account + `"}`)}}}},
	}, Default: &model.Reply{Text: "Done."}})
	// sessions is the session cookie on each request for the account page, in order.
	sessions := func() []string {
		var out []string
		for _, r := range site.Requests("store") {
			if r.Method == "GET" && r.URL == "/store/account" {
				c, _ := (&http.Request{Header: r.Headers}).Cookie("session")
				if c == nil {
					out = append(out, "")
				} else {
					out = append(out, c.Value)
				}
			}
		}
		return out
	}

	k.Say("open the store sign-in page")
	if box.Guard() != nil {
		t.Fatal("the browser stayed open after the browse task ended")
	}
	srv := httptest.NewServer(http.HandlerFunc(box.Live))
	t.Cleanup(srv.Close)
	v := dialLive(t, srv, "")
	v.send(map[string]any{"type": "take"})
	v.send(map[string]any{"type": "key", "key": "Tab"})
	v.send(map[string]any{"type": "key", "text": "owner"})
	v.send(map[string]any{"type": "key", "key": "Tab"})
	v.send(map[string]any{"type": "key", "text": password})
	v.send(map[string]any{"type": "key", "key": "Enter"})
	// The sign-in's answer sets the cookie and sends the page on to the account page.
	kit.Until(t, 10*time.Second, "the signed-in account page to load in the live view", func() bool {
		s := sessions()
		return len(s) == 1 && s[0] != ""
	})
	sid := sessions()[0]
	v.send(map[string]any{"type": "give"})
	v.close(t, box, true)

	// The next browse task, at once.
	k.Say("read my store account")
	if box.Guard() != nil {
		t.Fatal("the browser stayed open after the browse task ended")
	}
	if s := sessions(); len(s) != 2 || s[1] != sid {
		t.Fatalf("the browse task after the live view closed reached the account page without the sign-in's session: cookies on the account page's requests %q, the sign-in's %q", s, sid)
	}
	// Every later start: the same, the browser closed again each time.
	for i := 0; i < 2; i++ {
		_, s, err := box.Start(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		navigate(t, s, account)
		stop(t, box)
		if got := sessions(); len(got) != 3+i || got[2+i] != sid {
			t.Fatalf("start %d after the sign-in: cookies on the account page's requests %q, the sign-in's %q", 3+i, got, sid)
		}
	}
}

// keepSite sets what a site leaves to keep someone signed in: a cookie with Max-Age, a
// session cookie and a local-storage entry, on a page that asks to stay (beforeunload);
// its read page names the entry in its title, which a browse step reads. It logs each
// request's path and cookies.
type keepSite struct {
	mu   sync.Mutex
	reqs []string
}

func (k *keepSite) log() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]string{}, k.reqs...)
}

func (k *keepSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/keep/") {
		http.NotFound(w, r)
		return
	}
	k.mu.Lock()
	k.reqs = append(k.reqs, r.URL.Path+" "+r.Header.Get("Cookie"))
	k.mu.Unlock()
	w.Header().Set("Content-Type", "text/html")
	switch r.URL.Path {
	case "/keep/set":
		http.SetCookie(w, &http.Cookie{Name: "expiring", Value: "e1", Path: "/", MaxAge: 3600})
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "s1", Path: "/"})
		w.Write([]byte(`<html><head><title>set</title></head><body><p>set</p><script>localStorage.setItem("kept", "l1"); addEventListener("beforeunload", e => { e.preventDefault(); e.returnValue = "stay" })</script></body></html>`))
	default:
		w.Write([]byte(`<html><head><title>read</title></head><body><script>document.title = "local storage: " + localStorage.getItem("kept")</script></body></html>`))
	}
}

// D34, D35 (n.browser), PL-09, AG-04, G274: a cookie with Max-Age, a session cookie and a
// local-storage entry, set as the browser closes (the page asking to stay), are there at
// the next start and at each start after it.
func TestStorageKeptAcrossClose(t *testing.T) {
	node, cli := mcpCli(t)
	site := &keepSite{}
	ws := httptest.NewServer(site)
	t.Cleanup(ws.Close)
	box := &browser.Box{Chrome: chrome(t), Node: node, MCPCli: cli, Profile: t.TempDir(), Work: t.TempDir()}
	t.Cleanup(box.StopIfIdle)
	_, s, err := box.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	navigate(t, s, ws.URL+"/keep/set")
	stop(t, box)
	for i := 1; i <= 3; i++ {
		_, s, err := box.Start(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		read := navigate(t, s, ws.URL+"/keep/read")
		stop(t, box)
		l := site.log()
		last := l[len(l)-1]
		if !strings.Contains(last, "expiring=e1") || !strings.Contains(last, "session=s1") || !strings.Contains(read, "Page Title: local storage: l1") {
			t.Fatalf("start %d after the close: the read page's request %q (want expiring=e1 and session=s1), its local storage read %q", i, last, between(read, "local storage:"))
		}
	}
}

func between(s, from string) string {
	if i := strings.Index(s, from); i >= 0 {
		s = s[i:]
		if j := strings.IndexAny(s, "\n\""); j >= 0 {
			s = s[:j]
		}
		return s
	}
	return "no local storage line"
}

// D36 (n.browser), PL-09, AG-04: a start after a close restores nothing: its only page is
// blank, no tab the last browser had comes back, and the site hears nothing until the
// agent navigates.
func TestStartRestoresNothing(t *testing.T) {
	node, cli := mcpCli(t)
	site := &keepSite{}
	ws := httptest.NewServer(site)
	t.Cleanup(ws.Close)
	box := &browser.Box{Chrome: chrome(t), Node: node, MCPCli: cli, Profile: t.TempDir(), Work: t.TempDir()}
	t.Cleanup(box.StopIfIdle)
	ctx := context.Background()
	_, s, err := box.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	navigate(t, s, ws.URL+"/keep/set")
	if _, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "browser_tabs", Arguments: map[string]any{"action": "new"}}); err != nil {
		t.Fatal(err)
	}
	navigate(t, s, ws.URL+"/keep/read")
	stop(t, box)
	for i := 1; i <= 2; i++ {
		n := len(site.log())
		g, s, err := box.Start(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var r struct {
			TargetInfos []struct{ Type, URL string } `json:"targetInfos"`
		}
		if err := g.C.Call(ctx, "", "Target.getTargets", nil, &r); err != nil {
			t.Fatal(err)
		}
		var pages []string
		for _, ti := range r.TargetInfos {
			if ti.Type == "page" {
				pages = append(pages, ti.URL)
			}
		}
		if len(pages) != 1 || pages[0] != "about:blank" {
			t.Fatalf("start %d after a close opened the pages %q, not one blank page", i, pages)
		}
		navigate(t, s, ws.URL+"/keep/read")
		stop(t, box)
		if l := site.log()[n:]; len(l) != 1 || !strings.HasPrefix(l[0], "/keep/read ") {
			t.Fatalf("start %d after a close: the site heard %q, not the one page the agent opened", i, l)
		}
	}
}

// chromium is the pid of the browser process (not a helper) running on a profile.
func chromium(t *testing.T, profile string) int {
	t.Helper()
	ms, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, m := range ms {
		b, _ := os.ReadFile(m)
		if bytes.Contains(b, []byte("--user-data-dir="+profile+"\x00")) && !bytes.Contains(b, []byte("--type=")) {
			pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(m)))
			return pid
		}
	}
	t.Fatal("no Chromium on the profile")
	return 0
}

// on lists the processes still running on a profile: Chromium and its helpers.
func on(profile string) []string {
	var out []string
	ms, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, m := range ms {
		if b, _ := os.ReadFile(m); bytes.Contains(b, []byte(profile)) {
			out = append(out, filepath.Base(filepath.Dir(m)))
		}
	}
	return out
}

// D37 (n.browser), G016: a Chromium that does not answer the request to exit (stopped)
// is killed with its group within the close's bounds; once StopIfIdle returns nothing of
// it runs, and the box starts a browser again on the same profile.
func TestUnansweringChromeKilled(t *testing.T) {
	node, cli := mcpCli(t)
	profile := t.TempDir()
	box := &browser.Box{Chrome: chrome(t), Node: node, MCPCli: cli, Profile: profile, Work: t.TempDir()}
	t.Cleanup(box.StopIfIdle)
	ctx := context.Background()
	if _, _, err := box.Start(ctx); err != nil {
		t.Fatal(err)
	}
	pid := chromium(t, profile)
	if err := syscall.Kill(pid, syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Kill(pid, syscall.SIGKILL) })
	// The page's reading (PageInfoWait), the exit asked for (CloseWait), the kill's wait (CloseWait).
	bound := browser.PageInfoWait + 2*browser.CloseWait
	if d := stop(t, box); d > bound {
		t.Fatalf("closing a Chromium that does not answer took %v, past %v", d, bound)
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("the stopped Chromium (%d) still runs after the close: %v", pid, err)
	}
	if p := on(profile); len(p) != 0 {
		t.Fatalf("processes on the profile after the close: %v", p)
	}
	if _, _, err := box.Start(ctx); err != nil {
		t.Fatalf("the box could not start a browser after killing one: %v", err)
	}
	stop(t, box)
}
