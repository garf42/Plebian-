package tools_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"plebian/server/tools"
)

// G298, decisions §5: the sweep's web reads reach nothing on the box or its networks. The
// dialer checks each address after resolution, so a URL on loopback, a name resolving to
// it, and every private, link-local, shared (the tailnet's IPv4) and tailnet IPv6 address
// are refused before a connection is made (a redirect's connection is dialed the same way),
// and the API and the door on the box are never reached. On a host with no IPv6 an IPv6
// address fails at its socket, before the check, and reaches nothing either.
func TestWebReadsReachNothingOnTheBox(t *testing.T) {
	var hits atomic.Int32
	box := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte("<html><title>the box</title></html>"))
	}))
	defer box.Close()
	_, port, _ := strings.Cut(strings.TrimPrefix(box.URL, "http://127.0.0.1"), ":")
	hc := tools.HTTPClient()
	for _, u := range []string{
		box.URL,
		"http://localhost:" + port + "/",
		"http://[::1]:" + port + "/",
		"http://10.0.0.1/", "http://172.16.0.1/", "http://192.168.1.1/",
		"http://169.254.169.254/latest/meta-data/",
		"http://100.100.100.100/", "http://100.64.0.1/",
		"http://[fd7a:115c:a1e0::1]/", "http://[fe80::1]/",
		"http://0.0.0.0:" + port + "/", "http://0.1.2.3/",
		"http://[::ffff:127.0.0.1]:" + port + "/",
	} {
		resp, err := hc.Get(u)
		if err == nil {
			resp.Body.Close()
		}
		if strings.Contains(u, "[") && err != nil && strings.Contains(err.Error(), "address family not supported") {
			continue
		}
		if !errors.Is(err, tools.ErrNotPublic) {
			t.Errorf("%s: %v, not refused as not public", u, err)
		}
	}
	r, err := tools.Fetch{HTTP: hc}.Run(ctx, json.RawMessage(`{"url":"`+box.URL+`"}`))
	if err != nil || r.Exit == 0 || !strings.Contains(string(r.Reading), "not a public address") {
		t.Errorf("fetch of the box: %v exit %d: %s", err, r.Exit, r.Reading)
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("a web read reached the box %d times", n)
	}
}
