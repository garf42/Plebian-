// Package testnet is a tailnet of the tests' own, as tests/probes/tailnet builds it:
// tailscale.com's test control server, a DERP relay with STUN on loopback, and a
// second tsnet node standing in for the box, serving HTTP on port 80 of its tailnet
// address. Tailscale's own servers are never reached.
package testnet

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"golang.org/x/net/websocket"
	"tailscale.com/derp/derpserver"
	"tailscale.com/net/stun/stuntest"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/key"
	"tailscale.com/types/nettype"
)

// JoinWait is the acceptance harness's allowance for any reaction
// (tests/acceptance/tailnet_test.go joinWait).
const JoinWait = 60 * time.Second

// Net is a running test tailnet with the stand-in box on it.
type Net struct {
	Control *testcontrol.Server
	URL     string // the control server as this host reaches it
	Box     string // the box's tailnet ip:80
	box     *tsnet.Server
}

// The stand-in box answers GET /echo/<anything> with {"path": "<the path>"} and
// /ws with a WebSocket that sends back each message it receives.
func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/echo/", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"path": r.URL.Path})
	})
	// websocket.Server with no Handshake: no Origin check (a phone's client sends none).
	mux.Handle("/ws", websocket.Server{Handler: func(c *websocket.Conn) { io.Copy(c, c) }})
	return mux
}

// Start brings the tailnet up. With requireAuth, a node joins only once its login URL
// is completed (Control.CompleteAuth); the box completes its own.
func Start(t testing.TB, requireAuth bool, dir string) *Net {
	return StartWith(t, Options{RequireAuth: requireAuth, Dir: dir})
}

// Options shape the tailnet for a phone on an emulator (cmd/testnet's flags).
type Options struct {
	// RequireAuth: a node joins only once its login URL is completed, by Control.CompleteAuth
	// or by a GET of the URL itself, as a browser signing in would.
	RequireAuth bool
	// Host is the name the control server's own host has where the phone runs (an Android
	// emulator reaches its host's loopback as 10.0.2.2): login URLs carry it, and the DERP
	// region lists it after 127.0.0.1. Empty: 127.0.0.1 alone.
	Host string
	// NoBox leaves the stand-in box out (the server under test joins instead).
	NoBox bool
	Dir   string // the stand-in box's state
}

// StartWith brings the tailnet up as [Options] shape it.
func StartWith(t testing.TB, o Options) *Net {
	derp := derpAndSTUN(t, o.Host)
	c := &testcontrol.Server{DERPMap: derp, RequireAuth: o.RequireAuth, AllNodesSameUser: true, Logf: func(string, ...any) {}}
	mux := http.NewServeMux()
	// testcontrol serves no /auth/ page (v1.106.1): the sign-in a browser does there is this.
	mux.HandleFunc("/auth/", func(w http.ResponseWriter, r *http.Request) {
		if !c.CompleteAuth(r.URL.Path) {
			http.NotFound(w, r)
		}
	})
	mux.Handle("/", c)
	c.HTTPTestServer = httptest.NewUnstartedServer(mux)
	c.HTTPTestServer.Start()
	t.Cleanup(c.HTTPTestServer.Close)
	n := &Net{Control: c, URL: c.HTTPTestServer.URL}
	if o.Host != "" {
		c.ExplicitBaseURL = "http://" + net.JoinHostPort(o.Host, fmt.Sprint(c.HTTPTestServer.Listener.Addr().(*net.TCPAddr).Port))
	}
	if o.NoBox {
		return n
	}

	login := regexp.MustCompile(`https?://\S+/auth/\S+`)
	n.box = &tsnet.Server{Dir: o.Dir, Hostname: "box", ControlURL: n.URL, Logf: func(string, ...any) {},
		UserLogf: func(format string, args ...any) {
			if u := login.FindString(fmt.Sprintf(format, args...)); u != "" {
				c.CompleteAuth(u)
			}
		}}
	t.Cleanup(func() { n.box.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), JoinWait)
	defer cancel()
	if _, err := n.box.Up(ctx); err != nil {
		t.Fatalf("the stand-in box did not join: %v", err)
	}
	ip4, _ := n.box.TailscaleIPs()
	ln, err := n.box.Listen("tcp", ":80")
	if err != nil {
		t.Fatal(err)
	}
	n.Box = net.JoinHostPort(ip4.String(), "80")
	hs := &http.Server{Handler: handler()}
	go hs.Serve(ln)
	t.Cleanup(func() { hs.Close() })
	return n
}

// Silence takes the box off the network without control hearing of it, as a box that
// loses power: its node closes, and control (no Online tracking here) keeps it a peer.
func (n *Net) Silence() { n.box.Close() }

// derpAndSTUN is tstest/integration.RunDERPAndSTUN (tailscale.com v1.106.1,
// BSD-3-Clause, Copyright (c) Tailscale Inc & contributors) on 127.0.0.1, without its
// WebSocket wrapper. That package links every feature (feature/ssh among them), so it
// cannot build under the node's ts_omit_ tags; this one can.
func derpAndSTUN(t testing.TB, host string) *tailcfg.DERPMap {
	const ip = "127.0.0.1"
	d := derpserver.New(key.NewNode(), func(string, ...any) {})
	hs := httptest.NewUnstartedServer(derpserver.Handler(d))
	hs.Config.ErrorLog = log.New(io.Discard, "", 0)
	hs.Config.TLSNextProto = make(map[string]func(*http.Server, *tls.Conn, http.Handler))
	hs.StartTLS()
	stunAddr, stunCleanup := stuntest.ServeWithPacketListener(t, nettype.Std{})
	t.Cleanup(func() {
		hs.CloseClientConnections()
		hs.Close()
		d.Close()
		stunCleanup()
	})
	// A client dials a region's nodes in order and takes the first that answers
	// (derphttp's dialRegion): the host itself at 127.0.0.1, an emulator at host.
	var nodes []*tailcfg.DERPNode
	for i, h := range []string{ip, host} {
		if h == "" {
			continue
		}
		nodes = append(nodes, &tailcfg.DERPNode{Name: fmt.Sprintf("t%d", i+1), RegionID: 1, HostName: h, IPv4: h, IPv6: "none",
			STUNPort: stunAddr.Port, DERPPort: hs.Listener.Addr().(*net.TCPAddr).Port,
			InsecureForTests: true, STUNTestIP: h})
	}
	return &tailcfg.DERPMap{Regions: map[tailcfg.DERPRegionID]*tailcfg.DERPRegion{1: {
		RegionID: 1, RegionCode: "test", Nodes: nodes,
	}}}
}
