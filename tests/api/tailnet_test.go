package api_test

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"

	"plebian/server/api"
	"plebian/server/door"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// joinWait is the acceptance harness's allowance for any reaction (tests/acceptance
// tailnet_test.go joinWait).
const joinWait = 60 * time.Second

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(joinWait)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("not within %v: %s", joinWait, what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// AG-10 on a real tsnet node (tailscale.com v1.106.1) joined to Tailscale's own test control
// server: the door's open takes ListenFunnel on 443 and tells https://<first certificate
// domain>/mcp; control taking away the funnel attribute, HTTPS or port 443 is the card's own
// word at the next open; control granting them back brings the door up by itself (the IPN
// bus's SelfChange); a certificate tsnet cannot get (here its ACME directory answers nothing)
// is "certificate failed" and one question; a key expiry control sets on the box is one
// question and the pair card's box_key_expires. Funnel's public ingress and Let's Encrypt
// are not reached here: they are the first-run checks.
func TestFunnelOnTestControl(t *testing.T) {
	acme := httptest.NewServer(http.NotFoundHandler()) // an ACME directory that is not there
	t.Cleanup(acme.Close)
	t.Setenv("TS_DEBUG_ACME_DIRECTORY_URL", acme.URL)
	derp := integration.RunDERPAndSTUN(t, func(string, ...any) {}, "127.0.0.1")
	c := &testcontrol.Server{DERPMap: derp, AllNodesSameUser: true, DNSConfig: &tailcfg.DNSConfig{Proxied: true},
		MagicDNSDomain: "tail-scale.ts.net", Logf: func(string, ...any) {}}
	c.HTTPTestServer = httptest.NewUnstartedServer(c)
	c.HTTPTestServer.Start()
	t.Cleanup(c.HTTPTestServer.Close)

	k := kit.New(t, "anthropic", model.Script{})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	var mu sync.Mutex
	var urls, asked []string
	a := &api.Server{S: k.S, Clock: k.Clock, Door: door.New(k.S, k.L),
		OnDoorURL: func(u string) { mu.Lock(); urls = append(urls, u); mu.Unlock() },
		Hooks: api.Hooks{Ask: func(_ context.Context, text string) error {
			mu.Lock()
			asked = append(asked, text)
			mu.Unlock()
			return nil
		},
			SetupCards: func(context.Context) (any, error) {
				return map[string]any{"cards": []map[string]any{{"id": "pair", "status": "1 devices", "required": true}}}, nil
			}}}
	tn := &api.Tailnet{Dir: t.TempDir(), Hostname: "plebian", ControlURL: c.BaseURL(), OnNode: func() { go a.NodeChanged(ctx) }}
	a.Node = tn.Node
	a.StartDoor(ctx)
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	served := make(chan error, 1)
	go func() { served <- tn.Serve(ctx, 80, a.Handler()) }()
	t.Cleanup(func() { cancel(); <-served })
	eventually(t, "the box joins the test tailnet", func() bool { return tn.Node() != nil })
	status := func() *ipnstate.Status {
		st, err := tn.Node().Status(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	st := status()
	if len(st.CertDomains) == 0 {
		t.Fatalf("test control gave the box no certificate domain: %+v", st)
	}
	want := "https://" + st.CertDomains[0] + "/mcp"
	boxKey := st.Self.PublicKey

	d := &doorServer{a: a, paired: &paired{t: t, k: k, url: srv.URL}}
	d.pair()
	if code, out := d.act("open", true); code != 200 || out["url"] != want {
		t.Fatalf("open on the test tailnet answered %d %v, want url %s", code, out, want)
	}
	eventually(t, "the door's card reads certificate failed", func() bool { return d.card()["status"] == "certificate failed" })
	mu.Lock()
	if len(urls) != 1 || urls[0] != want || len(asked) != 1 || !strings.Contains(asked[0], "certificate") {
		t.Errorf("listener urls %v, questions %q", urls, asked)
	}
	mu.Unlock()

	// setCaps is control granting the box exactly m: its cap map and the older capability list
	// the client also reads (test control registers a node with both).
	setCaps := func(m tailcfg.NodeCapMap) {
		nd := c.Node(boxKey)
		nd.Capabilities = slices.Collect(maps.Keys(m))
		c.UpdateNode(nd)
		c.SetNodeCapMap(boxKey, m)
	}
	caps := func(drop ...string) tailcfg.NodeCapMap {
		m := tailcfg.NodeCapMap{nodecap.HTTPS: nil, nodecap.Funnel: nil, nodecap.FunnelPorts + "?ports=8080,443": nil}
		for _, c := range drop {
			delete(m, tailcfg.NodeCapability(c))
		}
		return m
	}
	for _, step := range []struct {
		word string
		caps tailcfg.NodeCapMap
	}{
		{"no funnel", caps(string(nodecap.Funnel))},
		{"https off", caps(string(nodecap.HTTPS))},
		{"port refused", tailcfg.NodeCapMap{nodecap.HTTPS: nil, nodecap.Funnel: nil, nodecap.FunnelPorts + "?ports=8443": nil}},
	} {
		d.act("close", true)
		setCaps(step.caps)
		eventually(t, "control's caps reach the box for "+step.word, func() bool {
			s := status().Self
			for _, c := range []tailcfg.NodeCapability{nodecap.HTTPS, nodecap.Funnel, nodecap.FunnelPorts + "?ports=8080,443", nodecap.FunnelPorts + "?ports=8443"} {
				if hasKey(s.CapMap, c) != hasKey(step.caps, c) {
					return false
				}
			}
			return true
		})
		if code, out := d.act("open", true); code != 200 || out["url"] != "" {
			t.Fatalf("open refused as %s answered %d %v", step.word, code, out)
		}
		if got := d.card()["status"]; got != step.word {
			t.Fatalf("the door's card reads %v, want %q", got, step.word)
		}
	}
	setCaps(caps())
	eventually(t, "the door comes up once control grants Funnel again", func() bool {
		s := d.card()["status"]
		return s == "connected" || s == "certificate failed"
	})
	mu.Lock()
	if n := len(asked); n != 1 {
		t.Errorf("the certificate's failure was told %d times: %q", n, asked)
	}
	mu.Unlock()

	if d.pairCard()["box_key_expires"] != nil {
		t.Fatalf("a box key with no expiry is on the pair card: %v", d.pairCard())
	}
	exp := time.Now().Add(180 * 24 * time.Hour).Round(time.Second).UTC()
	nd := c.Node(boxKey).Clone()
	nd.KeyExpiry = exp
	c.UpdateNode(nd)
	eventually(t, "the box's key expiry is raised", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(asked) == 2 && strings.Contains(asked[1], "box")
	})
	if got := d.pairCard()["box_key_expires"]; got != exp.Format(time.RFC3339) {
		t.Fatalf("the pair card's box_key_expires is %v, want %s", got, exp.Format(time.RFC3339))
	}
}

func hasKey(m tailcfg.NodeCapMap, c tailcfg.NodeCapability) bool { _, ok := m[c]; return ok }

func (d *doorServer) pairCard() map[string]any {
	_, out := d.do("GET", "/v1/setup", "", false)
	cards, _ := out["cards"].([]any)
	for _, c := range cards {
		if c := c.(map[string]any); c["id"] == "pair" {
			return c
		}
	}
	return nil
}
