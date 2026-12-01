// Probe: tsnet (tailscale.com v1.106.1) called as server/api/tailnet.go calls it: a
// tsnet.Server with its state directory, hostname, auth key or none, control URL and
// WireGuard port 0; the sign-in link read from the IPN bus (BrowseToURL); Up; HTTP served
// on port 80 of tsnet's own stack. A second node stands in for the phone running the
// Tailscale app. The control plane is Tailscale's own test control server with a DERP
// relay and STUN on loopback (the owner's tailnet, Tailscale's or a Headscale, is reached
// only at first run). Checked: the sign-in path, the auth-key path, the phone reaching the
// box at the address the box reports, and the address surviving a restart from the same
// state (a paired phone keeps it). Run twice per arch.
//
//	cd tests/probes/tailnet && go test -count=1 -v .
package tailnet

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"runtime"
	"sync"
	"testing"
	"time"

	"tailscale.com/ipn"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
)

// joinWait is the acceptance harness's allowance for any reaction (tests/acceptance
// tailnet_test.go joinWait).
const joinWait = 60 * time.Second

func control(t *testing.T, requireAuth bool, authKey string) *testcontrol.Server {
	derp := integration.RunDERPAndSTUN(t, func(string, ...any) {}, "127.0.0.1")
	c := &testcontrol.Server{DERPMap: derp, RequireAuth: requireAuth, RequireAuthKey: authKey, AllNodesSameUser: true, Logf: func(string, ...any) {}}
	c.HTTPTestServer = httptest.NewUnstartedServer(c)
	c.HTTPTestServer.Start()
	t.Cleanup(c.HTTPTestServer.Close)
	return c
}

// box is server/api's Tailnet.Serve, call for call, up to the listener.
type box struct {
	srv   *tsnet.Server
	login chan string
	addr  string
	wait  func() error
}

func up(t *testing.T, dir, authKey, controlURL string) *box {
	b := &box{login: make(chan string, 4)}
	b.srv = &tsnet.Server{Dir: dir, Hostname: "plebian", AuthKey: authKey, ControlURL: controlURL, Port: 0,
		Logf: func(string, ...any) {}, UserLogf: func(string, ...any) {}}
	lc, err := b.srv.LocalClient()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*joinWait)
	t.Cleanup(cancel)
	if w, err := lc.WatchIPNBus(ctx, ipn.NotifyInitialState); err == nil {
		go func() {
			defer w.Close()
			for {
				n, err := w.Next()
				if err != nil {
					return
				}
				if n.BrowseToURL != nil && *n.BrowseToURL != "" {
					b.login <- *n.BrowseToURL
				}
				if n.State != nil && *n.State == ipn.Running {
					return
				}
			}
		}()
	}
	var wg sync.WaitGroup
	var upErr error
	wg.Add(1)
	go func() { defer wg.Done(); _, upErr = b.srv.Up(ctx) }()
	b.wait = func() error { wg.Wait(); return upErr }
	return b
}

func (b *box) serve(t *testing.T) {
	if err := b.wait(); err != nil {
		t.Fatalf("Up: %v", err)
	}
	ip4, _ := b.srv.TailscaleIPs()
	ln, err := b.srv.Listen("tcp", ":80")
	if err != nil {
		t.Fatal(err)
	}
	b.addr = net.JoinHostPort(ip4.String(), "80")
	hs := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"commit": "probe"})
	})}
	go hs.Serve(ln)
	t.Cleanup(func() { hs.Close() })
}

func phone(t *testing.T, c *testcontrol.Server, authKey string) *http.Client {
	ts := &tsnet.Server{Dir: t.TempDir(), Hostname: "phone", ControlURL: c.BaseURL(), AuthKey: authKey, Ephemeral: true, Logf: func(string, ...any) {},
		UserLogf: func(format string, args ...any) {
			if u := regexp.MustCompile(`https?://\S+/auth/\S+`).FindString(fmt.Sprintf(format, args...)); u != "" {
				c.CompleteAuth(u)
			}
		}}
	t.Cleanup(func() { ts.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), joinWait)
	defer cancel()
	if _, err := ts.Up(ctx); err != nil {
		t.Fatalf("the phone did not join: %v", err)
	}
	hc := ts.HTTPClient()
	hc.Timeout = joinWait
	return hc
}

func get(t *testing.T, hc *http.Client, addr string) (time.Duration, bool) {
	t0 := time.Now()
	resp, err := hc.Get("http://" + addr + "/v1/version")
	if err != nil {
		t.Errorf("the phone cannot reach %s: %v", addr, err)
		return 0, false
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return time.Since(t0), resp.StatusCode == 200 && string(b) == "{\"commit\":\"probe\"}\n"
}

func TestTsnet(t *testing.T) {
	res := map[string]any{"arch": runtime.GOARCH}
	defer func() { b, _ := json.Marshal(res); fmt.Fprintln(os.Stdout, "PROBE", string(b)) }()

	t.Run("sign-in link, then a restart from the same state", func(t *testing.T) {
		c := control(t, true, "")
		dir := t.TempDir()
		t0 := time.Now()
		b := up(t, dir, "", c.BaseURL())
		var link string
		select {
		case link = <-b.login:
		case <-time.After(joinWait):
			t.Fatal("no sign-in link on the IPN bus")
		}
		res["login_link_s"] = time.Since(t0).Round(10 * time.Millisecond).Seconds()
		if !c.CompleteAuth(link) {
			t.Fatalf("the control server knows no sign-in at %s", link)
		}
		b.serve(t)
		res["joined_s"] = time.Since(t0).Round(10 * time.Millisecond).Seconds()
		hc := phone(t, c, "")
		d, ok := get(t, hc, b.addr)
		res["first_get_ms"], res["reached"] = d.Milliseconds(), ok
		first := b.addr
		b.srv.Close()

		t0 = time.Now()
		b = up(t, dir, "", c.BaseURL())
		b.serve(t)
		t.Cleanup(func() { b.srv.Close() })
		res["restart_s"] = time.Since(t0).Round(10 * time.Millisecond).Seconds()
		res["address_kept"] = b.addr == first
		select {
		case l := <-b.login:
			t.Errorf("the restart asked to sign in again: %s", l)
		default:
		}
		d, ok = get(t, hc, b.addr)
		res["reached_after_restart"] = ok
		if b.addr != first || !ok {
			t.Errorf("after a restart the box is at %s (was %s), reached %v", b.addr, first, ok)
		}
	})

	t.Run("auth key", func(t *testing.T) {
		key := "tskey-probe-" + fmt.Sprint(time.Now().UnixNano())
		c := control(t, false, key)
		t0 := time.Now()
		b := up(t, t.TempDir(), key, c.BaseURL())
		b.serve(t)
		t.Cleanup(func() { b.srv.Close() })
		res["auth_key_joined_s"] = time.Since(t0).Round(10 * time.Millisecond).Seconds()
		select {
		case l := <-b.login:
			t.Errorf("an auth-key join asked to sign in: %s", l)
		default:
		}
		_, ok := get(t, phone(t, c, key), b.addr)
		res["auth_key_reached"] = ok
	})
}
