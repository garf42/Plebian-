package tools_test

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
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
// address fails at its socket, before the check, and reaches nothing either. The same
// holds with a proxy named in the environment (G266): the client takes none, so every
// connection is still its own dialer's.
func TestWebReadsReachNothingOnTheBox(t *testing.T) {
	// net/http reads the proxy variables once per process, so the reads run again in a
	// process of their own whose environment names a proxy (proxy.invalid, RFC 6761's name
	// that never resolves) and excepts no address from it.
	if os.Getenv("PLEBIAN_WEB_PROXIED") == "" {
		p := "http://proxy.invalid"
		cmd := exec.Command(os.Args[0], "-test.run=^TestWebReadsReachNothingOnTheBox$", "-test.count=1")
		cmd.Env = append(os.Environ(), "PLEBIAN_WEB_PROXIED=1", "HTTP_PROXY="+p, "http_proxy="+p, "HTTPS_PROXY="+p, "https_proxy="+p, "NO_PROXY=", "no_proxy=")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("with a proxy in the environment: %v\n%s", err, out)
		}
	}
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

// G298: the box's own addresses are refused too, a public one included (an IPv6 global
// address, or here any address an interface holds), so a service on the box that listens on
// every interface is out of a web read's reach. A host whose interfaces hold only loopback
// and private addresses proves this through the first test alone.
func TestWebReadsReachNoneOfTheBoxsAddresses(t *testing.T) {
	var hits atomic.Int32
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) })}
	go srv.Serve(ln)
	defer srv.Close()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	as, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	hc := tools.HTTPClient()
	for _, a := range as {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.IsLinkLocalUnicast() { // a link-local address needs its zone to be dialed
			continue
		}
		u := "http://" + net.JoinHostPort(n.IP.String(), port) + "/"
		resp, err := hc.Get(u)
		if err == nil {
			resp.Body.Close()
		}
		if !errors.Is(err, tools.ErrNotPublic) {
			t.Errorf("%s: %v, not refused as the box's own", u, err)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("a web read reached the box %d times", n)
	}
}
