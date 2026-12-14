package api

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tsnet"
)

// Node is what the server reads and asks of its own tailnet node once it is up: its status
// (the netmap as ipnstate gives it: the node's caps, certificate domains and key expiry, and
// its peers'), the door's Funnel listener, and the certificate pair for a domain, renewed
// synchronously when it has less than minValidity left (0: tsnet's own rule). tsnet is one;
// tests stand in another at this seam.
type Node interface {
	Status(ctx context.Context) (*ipnstate.Status, error)
	ListenFunnel(network, addr string, opts ...tsnet.FunnelOption) (net.Listener, error)
	CertPair(ctx context.Context, domain string, minValidity time.Duration) (certPEM, keyPEM []byte, err error)
}

// tsNode is a Node on tsnet: its LocalClient's Status and CertPairWithValidity, its own
// ListenFunnel.
type tsNode struct {
	*tsnet.Server
	lc *local.Client
}

func (n tsNode) Status(ctx context.Context) (*ipnstate.Status, error) { return n.lc.Status(ctx) }
func (n tsNode) CertPair(ctx context.Context, domain string, minValidity time.Duration) ([]byte, []byte, error) {
	return n.lc.CertPairWithValidity(ctx, domain, minValidity)
}

// Tailnet joins the owner's tailnet as its own device (tsnet; state under the root) and
// serves h there. Its WireGuard port is one the OS finds free (Port 0); the API listens
// on the port its caller names on tsnet's own network stack (serve uses HTTP's 80, so a
// paired address survives restarts).
type Tailnet struct {
	Dir        string
	Hostname   string
	AuthKey    string
	ControlURL string // Headscale; empty = Tailscale
	Log        *log.Logger
	OnLogin    func(url string)
	OnUp       func(addr string)
	// OnNode is told when the node is up and whenever control changes it or a peer (its caps,
	// its certificate domains, a key's expiry): the IPN bus's SelfChange and PeersChanged.
	OnNode func()
	srv    *tsnet.Server
	node   atomic.Pointer[tsNode]
}

// Node is the tailnet node once it has come up; nil before.
func (t *Tailnet) Node() Node {
	if n := t.node.Load(); n != nil {
		return *n
	}
	return nil
}

func (t *Tailnet) Serve(ctx context.Context, port int, h http.Handler) error {
	t.srv = &tsnet.Server{Dir: t.Dir, Hostname: t.Hostname, AuthKey: t.AuthKey, ControlURL: t.ControlURL, Port: 0,
		Logf: func(string, ...any) {}, // tsnet's own chatter stays out of the journal
		UserLogf: func(format string, args ...any) {
			if t.Log != nil {
				t.Log.Print("tailnet: " + fmt.Sprintf(format, args...))
			}
		}}
	defer t.srv.Close()
	// The sign-in link is the backend's own BrowseToURL (the bus's first message carries it
	// when it came before the watch): Tailscale's, or a Headscale's in whatever form it has.
	lc, err := t.srv.LocalClient()
	if err != nil {
		return err
	}
	// The same watch then tells OnNode of each change to the node or a peer, for as long as
	// the server runs (NotifyPeerChanges: a peer's key expiry arrives as a changed peer).
	if w, err := lc.WatchIPNBus(ctx, ipn.NotifyInitialState|ipn.NotifyPeerChanges); err == nil {
		go func() {
			defer w.Close()
			for {
				n, err := w.Next()
				if err != nil {
					return
				}
				if n.BrowseToURL != nil && *n.BrowseToURL != "" && t.OnLogin != nil {
					t.OnLogin(*n.BrowseToURL)
				}
				if (n.SelfChange != nil || len(n.PeersChanged) > 0) && t.node.Load() != nil && t.OnNode != nil {
					t.OnNode()
				}
			}
		}()
	}
	for {
		uctx, cancel := context.WithTimeout(ctx, 24*time.Hour) // Up waits for the owner to open the sign-in link
		st, err := t.srv.Up(uctx)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if t.Log != nil {
				t.Log.Printf("tailnet: %v", err)
			}
			continue
		}
		ip4, _ := t.srv.TailscaleIPs()
		ln, err := t.srv.Listen("tcp", fmt.Sprintf(":%d", port))
		if err != nil {
			return err
		}
		addr := net.JoinHostPort(ip4.String(), fmt.Sprint(port))
		if t.OnUp != nil {
			t.OnUp(addr)
		}
		if t.Log != nil && st != nil && st.Self != nil {
			t.Log.Printf("tailnet: up as %s (%s)", strings.TrimSuffix(st.Self.DNSName, "."), addr)
		}
		t.node.Store(&tsNode{Server: t.srv, lc: lc})
		if t.OnNode != nil {
			t.OnNode()
		}
		hs := &http.Server{Handler: h, ReadHeaderTimeout: 30 * time.Second}
		go func() { <-ctx.Done(); hs.Close() }()
		return hs.Serve(ln)
	}
}
