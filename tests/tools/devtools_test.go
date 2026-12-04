package tools_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"plebian/server/tools"
)

// devtools is a listener standing in for the browser's DevTools on a loopback port: it
// counts what reaches it.
func devtools(t *testing.T) (url, port string, hits *atomic.Int64) {
	hits = &atomic.Int64{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte(`[{"id":"T1","title":"the owner's open page","url":"https://bank.example/"}]`))
	}))
	t.Cleanup(srv.Close)
	_, port, _ = net.SplitHostPort(srv.Listener.Addr().String())
	return srv.URL, port, hits
}

// D20, D21, D22, D23 (n.tools), G016: while the browser is open no HTTP client the agent's
// input steers (fetch, search, an owner-added MCP server) connects to its DevTools port:
// not directly, not by a redirect, not by a name or the unspecified address that reach
// loopback; while its port is not yet known no loopback port is reached; each is refused
// with a reading. Another loopback port (a fixture, a local server) still answers.
func TestFetchRefusesDevTools(t *testing.T) {
	dt, port, hits := devtools(t)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, dt+"/json/list", http.StatusFound)
			return
		}
		w.Write([]byte("<html><title>fixture</title><body>another loopback port</body></html>"))
	}))
	t.Cleanup(other.Close)
	fetch := tools.Fetch{HTTP: tools.HTTPClient()}
	get := func(u string) tools.Result {
		res, err := fetch.Run(bg, json.RawMessage(`{"url":"`+u+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	refused := func(what string, res tools.Result) {
		t.Helper()
		if res.Exit == 0 || !strings.Contains(string(res.Reading), tools.ErrDevTools.Error()) || hits.Load() != 0 {
			t.Fatalf("%s with the browser open: exit %d %q; DevTools reached %d times", what, res.Exit, res.Reading, hits.Load())
		}
	}
	h, err := tools.Loopback.Browser()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Release)
	h.Listening(port)
	refused("a fetch of DevTools' port", get("http://127.0.0.1:"+port+"/json/list"))
	refused("a fetch redirected to DevTools' port", get(other.URL+"/redirect"))
	refused("a fetch of a name resolving to loopback on DevTools' port", get("http://localhost:"+port+"/json/list"))
	refused("a fetch of the unspecified address on DevTools' port", get("http://0.0.0.0:"+port+"/json/version"))
	search := tools.Search{HTTP: tools.HTTPClient(), URL: func() string { return other.URL + "/redirect?q=" }}
	res, err := search.Run(bg, json.RawMessage(`{"query":"open tabs"}`))
	if err != nil {
		t.Fatal(err)
	}
	refused("a search whose results page redirects to DevTools' port", res)
	// The owner's MCP servers, one with a bearer secret and one without, on DevTools' port:
	// `use` builds its client itself when given none.
	use := &tools.Use{Runner: tools.Client{Socket: t.TempDir() + "/none.sock"}, Secrets: secrets{"own": "k-123"},
		Servers: func(context.Context) []tools.Server {
			return []tools.Server{{Name: "plain", URL: dt + "/mcp"}, {Name: "own", URL: dt + "/mcp", Secret: "own"}}
		}}
	use.Refresh(bg)
	if hits.Load() != 0 {
		t.Fatalf("an owner-added MCP server's client reached DevTools' port %d times", hits.Load())
	}
	works := func(what string) {
		t.Helper()
		if res := get(other.URL + "/"); res.Exit != 0 || !strings.Contains(string(res.Reading), "another loopback port") {
			t.Fatalf("another loopback port %s: exit %d %q", what, res.Exit, res.Reading)
		}
	}
	works("with the browser open")
	// A second browser starting: until Chromium names its port, any loopback port it may
	// have bound is refused (a connection already open, as to the fixture above, was
	// dialed before that browser started, so it cannot be to its DevTools).
	fresh, _, _ := devtools(t)
	starting, err := tools.Loopback.Browser()
	if err != nil {
		t.Fatal(err)
	}
	refused("a loopback port while a browser's DevTools port is not yet known", get(fresh+"/json/version"))
	starting.Release()
	if res := get(fresh + "/json/version"); res.Exit != 0 {
		t.Fatalf("a loopback port once the starting browser let go: exit %d %q", res.Exit, res.Reading)
	}
	h.Release()
	if res := get("http://127.0.0.1:" + port + "/json/list"); res.Exit != 0 || hits.Load() != 1 {
		t.Fatalf("the browser closed, its port still refused: exit %d %q", res.Exit, res.Reading)
	}
}
