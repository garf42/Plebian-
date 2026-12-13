package api

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"tailscale.com/ipn"
	"tailscale.com/tsnet"
)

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
	srv        *tsnet.Server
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
	if w, err := lc.WatchIPNBus(ctx, ipn.NotifyInitialState); err == nil {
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
				if n.State != nil && *n.State == ipn.Running {
					return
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
		hs := &http.Server{Handler: h, ReadHeaderTimeout: 30 * time.Second}
		go func() { <-ctx.Done(); hs.Close() }()
		return hs.Serve(ln)
	}
}

// ListenDoor is the door's listener on this tailnet: Funnel's public 443, serving the door's
// handler alone (AG-10; ListenFunnel("tcp", ":443", tsnet.FunnelOnly()) on t.srv once it is
// up, its URL https://<the node's first certificate domain>/mcp, a tailnet's refusal mapped to
// a Refusal word: "HTTPS must be enabled" HTTPSOff, the funnel node attribute NoFunnel, a
// port not allowed for funnel PortRefused, anything else FunnelRefused).
// shortcut: Funnel is not built yet, so with the tailnet on the door's card reads "no
// tailnet" and the door has no listener; this is where the Funnel listener goes.
func (t *Tailnet) ListenDoor() (net.Listener, string, error) { return nil, "", NoTailnet }
