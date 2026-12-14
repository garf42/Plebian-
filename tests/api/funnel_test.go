package api_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tsnet"

	"plebian/server/api"
	"plebian/server/door"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// node stands in for the box's tsnet node at the server's seam (api.Node): its status as
// control would give it, a Funnel listener that is a plain localhost one (Funnel's ingress
// and TLS are tsnet's own and are not crossed here), and a certificate pair of a set
// lifetime, renewed in the call when asked for more validity than it has.
type node struct {
	mu        sync.Mutex
	st        ipnstate.Status
	listenErr error
	life      time.Duration // the certificate's lifetime, from notBefore
	notBefore time.Time
	failRenew bool            // a renewal (or a first issue) fails
	asked     []time.Duration // minValidity of each CertPair
	issued    int
	addr      string // where the last Funnel listener listens
	// hold, when set, keeps ListenFunnel waiting until it is closed, as tsnet's does while
	// the node's Up waits for Running; entered is told as one starts waiting.
	hold, entered chan struct{}
}

const funnelDomain = "plebian.example.ts.net"

// funnelNode is a running node with every cap Funnel on 443 needs and a certificate a third
// of its lifetime from new.
func funnelNode() *node {
	n := &node{life: 90 * 24 * time.Hour}
	n.st = ipnstate.Status{BackendState: "Running", CertDomains: []string{funnelDomain},
		Self: &ipnstate.PeerStatus{ID: "BOX", CapMap: tailcfg.NodeCapMap{
			nodecap.HTTPS: nil, nodecap.Funnel: nil, nodecap.FunnelPorts + "?ports=443": nil}}}
	n.notBefore = time.Now().Add(-n.life / 3)
	n.issued = 1
	return n
}

func (n *node) set(f func(st *ipnstate.Status)) {
	n.mu.Lock()
	defer n.mu.Unlock()
	f(&n.st)
}

func (n *node) Status(context.Context) (*ipnstate.Status, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	st := n.st
	if n.st.Self != nil {
		self := *n.st.Self
		st.Self = &self
	}
	return &st, nil
}

func (n *node) ListenFunnel(network, addr string, opts ...tsnet.FunnelOption) (net.Listener, error) {
	n.mu.Lock()
	hold, entered := n.hold, n.entered
	n.mu.Unlock()
	if hold != nil {
		entered <- struct{}{}
		<-hold
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if network != "tcp" || addr != ":443" || len(opts) != 1 || opts[0] != tsnet.FunnelOnly() {
		return nil, errors.New("not the door's Funnel call")
	}
	if n.listenErr != nil {
		return nil, n.listenErr
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		n.addr = ln.Addr().String()
	}
	return ln, err
}

func (n *node) CertPair(_ context.Context, domain string, minValidity time.Duration) ([]byte, []byte, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.asked = append(n.asked, minValidity)
	if domain != funnelDomain {
		return nil, nil, errors.New("no such domain")
	}
	left := time.Until(n.notBefore.Add(n.life))
	if left <= 0 || minValidity > 0 && left < minValidity {
		if n.failRenew {
			return nil, nil, errors.New("acme: authorization failed")
		}
		n.notBefore = time.Now()
		n.issued++
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(int64(n.issued)), Subject: pkix.Name{CommonName: domain}, DNSNames: []string{domain},
		NotBefore: n.notBefore, NotAfter: n.notBefore.Add(n.life)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), []byte("key"), nil
}

func (n *node) certAsks() []time.Duration {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]time.Duration(nil), n.asked...)
}

// nodeServer is a door server on a tailnet node: the questions it raised are kept, and its
// setup hook lists a pair card.
type nodeServer struct {
	*doorServer
	n     *node
	mu    sync.Mutex
	asked []string
}

func newNodeServer(t *testing.T, k *kit.Kit, n *node) *nodeServer {
	ns := &nodeServer{doorServer: &doorServer{}, n: n}
	d := ns.doorServer
	var on func() api.Node
	if n != nil {
		on = func() api.Node { return n }
	} else {
		on = func() api.Node { return nil }
	}
	d.a = &api.Server{S: k.S, Clock: k.Clock, Door: door.New(k.S, k.L), Node: on,
		OnDoorURL: func(u string) { d.urls = append(d.urls, u) },
		Hooks: api.Hooks{
			Ask: func(_ context.Context, text string) error {
				ns.mu.Lock()
				defer ns.mu.Unlock()
				ns.asked = append(ns.asked, text)
				return nil
			},
			SetupCards: func(context.Context) (any, error) {
				return map[string]any{"cards": []map[string]any{{"id": "pair", "status": "1 devices", "required": true}}}, nil
			}}}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	d.a.StartDoor(ctx)
	srv := httptest.NewServer(d.a.Handler())
	t.Cleanup(srv.Close)
	d.paired = &paired{t: t, k: k, url: srv.URL}
	return ns
}

func (ns *nodeServer) questions() []string {
	ns.mu.Lock()
	defer ns.mu.Unlock()
	return append([]string(nil), ns.asked...)
}

// waitCard waits for the door card's status to read want (the certificate is asked for
// beside the listener's opening, not in it).
func (ns *nodeServer) waitCard(want string) map[string]any {
	ns.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		c := ns.card()
		if c["status"] == want || time.Now().After(deadline) {
			return c
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// AG-10: each way a tailnet refuses Funnel reaches the door's card as its own status word,
// read from the node's status as tsnet's own checks read it; the door's open still answers,
// the API keeps serving, and once control grants what was missing the door comes up. All
// granted: the listener is Funnel's, at https://<first certificate domain>/mcp, and the URL
// is told to run/api.json's writer.
func TestFunnelRefusalWords(t *testing.T) {
	cases := []struct {
		word  string
		node  func() *node
		grant func(*node)
	}{
		{"no tailnet", func() *node { return nil }, nil},
		{"no tailnet", func() *node { n := funnelNode(); n.st.BackendState = "NeedsLogin"; return n },
			func(n *node) { n.set(func(st *ipnstate.Status) { st.BackendState = "Running" }) }},
		{"https off", func() *node { n := funnelNode(); delete(n.st.Self.CapMap, nodecap.HTTPS); return n },
			func(n *node) { n.set(func(st *ipnstate.Status) { st.Self.CapMap[nodecap.HTTPS] = nil }) }},
		{"https off", func() *node { n := funnelNode(); n.st.CertDomains = nil; return n },
			func(n *node) { n.set(func(st *ipnstate.Status) { st.CertDomains = []string{funnelDomain} }) }},
		{"no funnel", func() *node { n := funnelNode(); delete(n.st.Self.CapMap, nodecap.Funnel); return n },
			func(n *node) { n.set(func(st *ipnstate.Status) { st.Self.CapMap[nodecap.Funnel] = nil }) }},
		{"port refused", func() *node {
			n := funnelNode()
			delete(n.st.Self.CapMap, nodecap.FunnelPorts+"?ports=443")
			n.st.Self.CapMap[nodecap.FunnelPorts+"?ports=8443,10000"] = nil
			return n
		}, func(n *node) {
			n.set(func(st *ipnstate.Status) {
				delete(st.Self.CapMap, nodecap.FunnelPorts+"?ports=8443,10000")
				st.Self.CapMap[nodecap.FunnelPorts+"?ports=8443,443"] = nil
			})
		}},
		{"port refused", func() *node { n := funnelNode(); delete(n.st.Self.CapMap, nodecap.FunnelPorts+"?ports=443"); return n }, nil},
		{"funnel refused", func() *node { n := funnelNode(); n.listenErr = errors.New("tsnet: listener already open"); return n },
			func(n *node) { n.mu.Lock(); n.listenErr = nil; n.mu.Unlock() }},
	}
	for _, c := range cases {
		t.Run(c.word, func(t *testing.T) {
			n := c.node()
			ns := newNodeServer(t, kit.New(t, "anthropic", model.Script{}), n)
			ns.pair()
			code, out := ns.act("open", true)
			if code != 200 || out["url"] != "" || out["token"] == "" {
				t.Fatalf("open on a refusing tailnet answered %d %v", code, out)
			}
			if card := ns.card(); card["status"] != c.word || card["url"] != nil {
				t.Fatalf("the door's card reads %v, want %q", card, c.word)
			}
			if len(ns.urls) != 0 {
				t.Fatalf("a refused listener told its URL: %v", ns.urls)
			}
			if code, _ := ns.do("GET", "/v1/thread", "", false); code != 200 {
				t.Fatalf("the API stopped serving after a refusal: %d", code)
			}
			if c.grant == nil {
				return
			}
			c.grant(n)
			ns.a.NodeChanged(context.Background())
			card := ns.waitCard("connected")
			if card["status"] != "connected" || card["url"] != "https://"+funnelDomain+"/mcp" || len(ns.urls) != 1 || ns.urls[0] != card["url"] {
				t.Fatalf("after control granted it: card %v, urls %v", card, ns.urls)
			}
			// The listener is the one ListenFunnel gave: the door answers there, and only the door.
			ln := listenedAt(t, n)
			if !doorOpen(t, ln, tokenOf(t, ns)) {
				t.Fatal("the door does not answer on the Funnel listener")
			}
			if got, _ := doorAnswers(t, ln, doorRequest(ln, "GET", "/v1/version", ns.token, "")); len(got) != 0 {
				t.Fatalf("an API route answered on the Funnel listener: %q", got)
			}
		})
	}
}

// listenedAt is the stand-in Funnel listener's address, as a URL to the door.
func listenedAt(t *testing.T, n *node) string {
	t.Helper()
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.addr == "" {
		t.Fatal("no Funnel listener was taken")
	}
	return "http://" + n.addr + "/mcp"
}

// tokenOf opens the door again on ns (its listener is up, so the open revokes and mints)
// and returns the new token.
func tokenOf(t *testing.T, ns *nodeServer) string {
	t.Helper()
	_, out := ns.act("open", true)
	tok, _ := out["token"].(string)
	return tok
}

// AG-10, n.door "revoke ends access", n.api D27: the door's listener follows the store. A
// close that lands while the listener is being opened (control has just granted Funnel and
// tsnet's ListenFunnel is waiting on the node) neither waits for it nor is undone by it: the
// close answers, the setup card answers, and once ListenFunnel returns the listener it gave
// is closed and no URL is told.
func TestDoorListenerFollowsTheStore(t *testing.T) {
	n := funnelNode()
	n.st.BackendState = "Starting"
	ns := newNodeServer(t, kit.New(t, "anthropic", model.Script{}), n)
	ns.pair()
	if code, _ := ns.act("open", true); code != 200 {
		t.Fatalf("open: %d", code)
	}
	hold, entered := make(chan struct{}), make(chan struct{}, 1)
	n.mu.Lock()
	n.hold, n.entered = hold, entered
	n.mu.Unlock()
	n.set(func(st *ipnstate.Status) { st.BackendState = "Running" })
	synced := make(chan struct{})
	go func() { ns.a.NodeChanged(context.Background()); close(synced) }()
	defer func() {
		select {
		case <-hold:
		default:
			close(hold)
		}
		<-synced
	}()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("NodeChanged did not ask for the Funnel listener")
	}
	answered := func(what string, f func()) {
		done := make(chan struct{})
		go func() { f(); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s waited on a listener being opened", what)
		}
	}
	answered("the setup card", func() { ns.card() })
	var code int
	answered("the close", func() { code, _ = ns.act("close", true) })
	if code != 200 {
		t.Fatalf("close: %d", code)
	}
	close(hold)
	<-synced
	if card := ns.card(); card["status"] != "not connected" {
		t.Fatalf("after the close the card reads %v", card)
	}
	if c, err := net.DialTimeout("tcp", listenedAt(t, n), 2*time.Second); err == nil {
		c.Close()
		t.Fatalf("the listener ListenFunnel gave after the close still accepts (urls told %v)", ns.urls)
	}
	for _, u := range ns.urls {
		if u != "" {
			t.Fatalf("a listener came up with no door open: urls told %v", ns.urls)
		}
	}
}
