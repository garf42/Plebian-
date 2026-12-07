package browser_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"plebian/server/browser"
	"plebian/server/tools"
	"plebian/tests/kit"
)

// D20, D25 (n.tools), G016, on the real browser: while Chromium is open, fetch reaches
// neither its DevTools port nor, through a name resolving to loopback, the same port,
// each refused with a reading; another loopback port (a fixture site) still answers; once
// Chromium has exited its port is no longer refused.
func TestFetchRefusesRealDevTools(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html><title>fixture</title><body>a fixture on loopback</body></html>"))
	}))
	t.Cleanup(site.Close)
	c, err := browser.Launch(context.Background(), chrome(t), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	fetch := tools.Fetch{HTTP: tools.HTTPClient()}
	get := func(u string) tools.Result {
		res, err := fetch.Run(context.Background(), json.RawMessage(`{"url":"`+u+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	for _, u := range []string{c.Endpoint() + "/json/list", "http://localhost:" + c.Port + "/json/version"} {
		if res := get(u); res.Exit == 0 || !strings.Contains(string(res.Reading), tools.ErrDevTools.Error()) {
			t.Fatalf("a fetch of %s with Chromium open: exit %d %q", u, res.Exit, res.Reading)
		}
	}
	if res := get(site.URL + "/"); res.Exit != 0 || !strings.Contains(string(res.Reading), "a fixture on loopback") {
		t.Fatalf("a fixture on another loopback port with Chromium open: exit %d %q", res.Exit, res.Reading)
	}
	port := c.Port
	c.Close()
	kit.Until(t, 10*time.Second, "Chromium's port no longer refused once it exited", func() bool {
		res := get("http://127.0.0.1:" + port + "/json/version")
		return !strings.Contains(string(res.Reading), tools.ErrDevTools.Error())
	})
}
