package api

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"

	"tailscale.com/ipn"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tsnet"
)

// The door on the public internet (AG-10): Tailscale Funnel from the box's own tsnet node,
// its certificate kept fresh by the server, and the tailnet keys' expiry told to the owner.

// FunnelDoor is the door's listener on Funnel's public 443 (FunnelOnly: no tailnet peer
// reaches it) and the certificate domain it answers at. A node that cannot have it says why
// in the door card's words, read from the same status and the same checks tsnet's
// ListenFunnel runs (tailscale.com v1.106.1), never from an error's text:
//   - the node is not running (ListenFunnel's Up would wait for it): NoTailnet;
//   - no "https" node cap (ipn/serve.go:658, NodeCanFunnel): HTTPSOff;
//   - no "funnel" node cap (ipn/serve.go:661): NoFunnel; a control server without Funnel
//     (Headscale) grants none (G296);
//   - 443 not in the funnel-ports node cap (ipn/serve.go:670, CheckFunnelPort): PortRefused;
//   - no certificate domain (tsnet/tsnet.go:1647): HTTPSOff;
//   - anything else ListenFunnel refuses (its serve config, a listener already open): FunnelRefused.
func FunnelDoor(ctx context.Context, n Node) (net.Listener, string, error) {
	st, err := n.Status(ctx)
	if err != nil || st.BackendState != ipn.Running.String() || st.Self == nil {
		return nil, "", NoTailnet
	}
	switch {
	case !st.Self.HasCap(nodecap.HTTPS):
		return nil, "", HTTPSOff
	case !st.Self.HasCap(nodecap.Funnel):
		return nil, "", NoFunnel
	case ipn.CheckFunnelPort(443, st.Self) != nil:
		return nil, "", PortRefused
	case len(st.CertDomains) == 0:
		return nil, "", HTTPSOff
	}
	// HTTPS's port (RFC 9110 §4.2.2), the one port Claude's connectors call.
	ln, err := n.ListenFunnel("tcp", ":443", tsnet.FunnelOnly())
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", FunnelRefused, err)
	}
	return ln, st.CertDomains[0], nil
}

func (a *Server) node() Node {
	if a.Node == nil {
		return nil
	}
	return a.Node()
}

// NodeChanged is told when the tailnet node comes up and whenever control changes it or a
// peer: the door's listener is brought to what the store holds (a door open but refused is
// tried again, a tailnet that has since turned HTTPS or Funnel on; a listener with no door
// open is taken down), and the keys' expiry is read again.
func (a *Server) NodeChanged(ctx context.Context) {
	if a.Door != nil {
		a.doorSync(ctx)
	}
	a.keys(ctx)
}

// Renew runs on a tick the server already keeps (the night's page cut, ops.Backup.Cut):
// what NodeChanged does, and the door's certificate asked for (G302).
func (a *Server) Renew(ctx context.Context) {
	a.NodeChanged(ctx)
	a.renewCert(ctx)
}

// renewCert asks the node for the door's certificate pair. tsnet's Funnel-only listener gets
// no background renewal at v1.106.1 (feature/acme/refresh.go:38: the refresh loop runs only
// for a serve config's HTTPS web or TerminateTLS entries, and ListenFunnel sets AllowFunnel
// alone), and a renewal started from a handshake runs in the background with its failure only
// logged (feature/acme/cert.go:139-151). So the pair is asked for twice: as tsnet has it
// (issued now if there is none or it has lapsed), then with at least a third of its lifetime
// left, tsnet's own renewal point by expiry (feature/acme/cert.go:249, two thirds through, per
// Let's Encrypt), which renews it now, in this call, when it is due, so a failure is seen.
// A failure is the card's status and one question to the owner; it clears when a renewal passes.
func (a *Server) renewCert(ctx context.Context) {
	a.doorMu.Lock()
	dom := a.door.domain
	a.doorMu.Unlock()
	n := a.node()
	if dom == "" || n == nil {
		return
	}
	err := renew(ctx, n, dom)
	a.doorMu.Lock()
	current := a.door.domain == dom // the door was not closed meanwhile
	if current {
		a.door.certFailed = err != nil
	}
	a.doorMu.Unlock()
	if !current {
		return
	}
	if err != nil && a.Log != nil {
		a.Log.Printf("door: certificate: %v", err)
	}
	a.raiseOnce(ctx, "door_cert_raised", err != nil, fmt.Sprintf("the door's certificate for %s failed to renew: %v", dom, err))
}

func renew(ctx context.Context, n Node, dom string) error {
	c, _, err := n.CertPair(ctx, dom, 0)
	if err != nil {
		return err
	}
	b, _ := pem.Decode(c)
	if b == nil {
		return errors.New("no certificate in the pair")
	}
	leaf, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		return err
	}
	_, _, err = n.CertPair(ctx, dom, leaf.NotAfter.Sub(leaf.NotBefore)/3)
	return err
}

// keys reads the box's own node key expiry and each paired phone's node's from the node's
// status and raises each finite one once, until it is gone (G303). The phone's node is the
// tailnet peer a paired device's requests last came from (pairing records no node, and a
// device's requests on the tailnet come from its own node's address).
func (a *Server) keys(ctx context.Context) {
	n := a.node()
	if n == nil {
		return
	}
	st, err := n.Status(ctx)
	if err != nil || st.Self == nil {
		return
	}
	a.keysMu.Lock()
	defer a.keysMu.Unlock()
	a.raiseKey(ctx, "box", string(st.Self.ID), st.Self.KeyExpiry)
	phones := map[netip.Addr]bool{}
	a.seen.Range(func(_, v any) bool { phones[v.(netip.Addr)] = true; return true })
	for _, p := range st.Peer {
		for _, ip := range p.TailscaleIPs {
			if phones[ip] {
				a.raiseKey(ctx, "phone", string(p.ID), p.KeyExpiry)
				break
			}
		}
	}
}

func (a *Server) raiseKey(ctx context.Context, who, id string, exp *time.Time) {
	text := ""
	if exp != nil {
		text = fmt.Sprintf("the %s's tailnet key expires at %s; the tailnet's admin console can turn its key expiry off", who, exp.UTC().Format(time.RFC3339))
	}
	a.raiseOnce(ctx, "tailnet_key_raised:"+id, exp != nil, text)
}

// boxKeyExpiry is the box's node key expiry while it is finite.
func (a *Server) boxKeyExpiry(ctx context.Context) *time.Time {
	n := a.node()
	if n == nil {
		return nil
	}
	if st, err := n.Status(ctx); err == nil && st.Self != nil {
		return st.Self.KeyExpiry
	}
	return nil
}

// raiseOnce puts text to the owner as a question code raises (the phone's notification) when
// on and not raised already; the store keeps that it was raised, across restarts, until on
// is false again.
func (a *Server) raiseOnce(ctx context.Context, key string, on bool, text string) {
	raised := a.S.Setting(ctx, key) != ""
	switch {
	case on && !raised && a.Hooks.Ask != nil:
		if err := a.Hooks.Ask(ctx, text); err == nil {
			a.S.SetSetting(ctx, key, a.now())
		}
	case !on && raised:
		a.S.SetSetting(ctx, key, "")
	}
}
