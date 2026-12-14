package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"time"
)

// The door's listener (AG-10, seam n.api → n.door): it serves the door's handler and
// nothing else, and exists only while a door is open: opened at start when an unrevoked door
// exists and on the signed open, closed on the signed close.

// Refusal is why the door's listener is not up while a door is open, in the door card's own
// status words (api-door.md); a listener that cannot be had says which.
type Refusal string

const (
	NoTailnet         Refusal = "no tailnet" // the tailnet is off or not joined
	HTTPSOff          Refusal = "https off"  // the tailnet has no HTTPS certificates
	NoFunnel          Refusal = "no funnel"  // no funnel node attribute, or a control server without Funnel (G296)
	PortRefused       Refusal = "port refused"
	FunnelRefused     Refusal = "funnel refused"
	CertificateFailed Refusal = "certificate failed"
)

func (r Refusal) Error() string { return string(r) }

// DoorLocalhost is the door's listener with the tailnet off (CI, tests, a box before it
// joins): a free localhost port, plain HTTP, as the API's own.
func DoorLocalhost() (net.Listener, string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", PortRefused
	}
	return ln, "http://" + ln.Addr().String() + "/mcp", nil
}

// doorPort is the door's listener as it stands: domain is its certificate's name on Funnel
// ("" on localhost); certFailed, the certificate's last renewal failed (G302).
type doorPort struct {
	hs         *http.Server
	url        string
	domain     string
	refusal    Refusal
	certFailed bool
}

// StartDoor opens the door's listener if a door is open (one survives a restart, an update
// and a deploy as a row of the store) and closes it when ctx ends.
func (a *Server) StartDoor(ctx context.Context) {
	if a.Door == nil {
		return
	}
	a.doorSync(ctx)
	go func() { <-ctx.Done(); a.doorShut() }()
}

// The listener follows the store: it is up only while a door is open. Two locks keep the two
// together however a signed open, a signed close, NodeChanged and Renew overlap:
//   - doorMu guards the listener as it stands (a.door), and is held only for short reads and
//     changes of it, never across a call to the node, so the setup card and a close never wait
//     on a listener being opened;
//   - doorSyncMu lets one doorSync open a listener at a time (FunnelDoor's ListenFunnel can
//     wait on the node's Up with no deadline of its own, tsnet.go:1624).
//
// A listener is installed only after the store is read again under doorMu, and close revokes
// the door in the store and takes the listener down under doorMu, so a listener never stays
// up with no door open; a door opened is followed by a doorSync, and a listener taken down for
// want of a door is taken down only if the store, read under doorMu, holds none, so a door
// never stays open with no listener but for the node's refusal.

// doorSync brings the door's listener to what the store holds: up while a door is open,
// down while none is.
func (a *Server) doorSync(ctx context.Context) {
	a.doorSyncMu.Lock()
	defer a.doorSyncMu.Unlock()
	if _, ok := a.S.UnrevokedDoor(ctx); !ok {
		a.doorDown(ctx)
		return
	}
	a.doorMu.Lock()
	up := a.door.hs != nil
	a.doorMu.Unlock()
	if !up {
		a.doorUp(ctx)
	}
}

// doorUp opens the door's listener. Its http.Server's Handler is the door itself, never a
// mux, so nothing but the door's handler answers on it; it speaks HTTP/1.1 alone (no h2 over
// TLS, no h2c), and net/http's own answer to OPTIONS * is off, so a request the door refuses
// gets nothing at all. Called under doorSyncMu.
func (a *Server) doorUp(ctx context.Context) {
	var ln net.Listener
	var url, domain string
	var err error
	switch n := a.node(); {
	case a.Node == nil:
		ln, url, err = DoorLocalhost()
	case n == nil:
		err = NoTailnet
	default:
		ln, domain, err = FunnelDoor(ctx, n)
		url = "https://" + domain + "/mcp"
	}
	a.doorMu.Lock()
	defer a.doorMu.Unlock()
	if err != nil {
		was := a.door.refusal
		if !errors.As(err, &a.door.refusal) {
			a.door.refusal = PortRefused
		}
		if a.Log != nil && a.door.refusal != was { // told when it changes, not at each retry
			a.Log.Printf("door: %v", err)
		}
		return
	}
	if _, ok := a.S.UnrevokedDoor(ctx); !ok || a.door.hs != nil { // closed while it was being opened
		ln.Close()
		return
	}
	var p http.Protocols
	p.SetHTTP1(true)
	hs := &http.Server{Handler: a.Door, Protocols: &p, DisableGeneralOptionsHandler: true,
		ReadHeaderTimeout: 30 * time.Second, // as the API's own listeners
		ErrorLog:          log.New(io.Discard, "", 0)}
	a.door = doorPort{hs: hs, url: url, domain: domain}
	go hs.Serve(ln)
	if a.OnDoorURL != nil {
		a.OnDoorURL(url)
	}
	if domain != "" {
		// The certificate is asked for now, not at the first caller's handshake (G302).
		go a.renewCert(context.WithoutCancel(ctx))
	}
}

// doorDown closes the door's listener unless a door is open, read under doorMu, so a door
// opened since doorSync read the store keeps its listener.
func (a *Server) doorDown(ctx context.Context) {
	a.doorMu.Lock()
	defer a.doorMu.Unlock()
	if _, ok := a.S.UnrevokedDoor(ctx); ok {
		return
	}
	a.closeDoorPort()
}

// doorShut closes the door's listener as the server stops.
func (a *Server) doorShut() {
	a.doorMu.Lock()
	defer a.doorMu.Unlock()
	a.closeDoorPort()
}

// closeDoorPort closes the listener and every connection on it; doorMu is held.
func (a *Server) closeDoorPort() {
	if a.door.hs != nil {
		a.door.hs.Close()
		if a.OnDoorURL != nil {
			a.OnDoorURL("")
		}
	}
	a.door = doorPort{}
}

// doorAct is the signed admin action POST /v1/admin/door, its act named in its body (the
// signature covers the body alone): open mints a door, revoking the one open, and answers its
// token once; close revokes the open door and takes its listener down in one hold of doorMu.
func (a *Server) doorAct(w http.ResponseWriter, r *http.Request, act, dev string) {
	if a.Door == nil {
		http.Error(w, "", http.StatusNotImplemented)
		return
	}
	switch act {
	case "open":
		tok, err := a.Door.Open(r.Context(), dev, a.now())
		if err != nil {
			http.Error(w, "", http.StatusInternalServerError)
			return
		}
		a.doorSync(r.Context())
		a.doorMu.Lock()
		url := a.door.url
		a.doorMu.Unlock()
		writeJSON(w, map[string]string{"url": url, "token": tok})
	case "close":
		a.doorMu.Lock()
		err := a.Door.Close(r.Context(), a.now())
		if err == nil {
			a.closeDoorPort()
		}
		a.doorMu.Unlock()
		if err != nil {
			http.Error(w, "", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{})
	}
}

// doorCard is the door's setup card: its status and, while a door is open and its listener
// is up, its URL; never its token (the server holds none). A listener up whose certificate
// last failed to renew reads "certificate failed".
func (a *Server) doorCard(ctx context.Context) map[string]any {
	card := map[string]any{"id": "door", "status": "not connected", "required": false}
	if _, ok := a.S.UnrevokedDoor(ctx); !ok {
		return card
	}
	a.doorMu.Lock()
	defer a.doorMu.Unlock()
	switch {
	case a.door.hs != nil && a.door.certFailed:
		card["status"], card["url"] = string(CertificateFailed), a.door.url
	case a.door.hs != nil:
		card["status"], card["url"] = "connected", a.door.url
	case a.door.refusal != "":
		card["status"] = string(a.door.refusal)
	default:
		card["status"] = string(NoTailnet)
	}
	return card
}

// withDoorCard appends the door's card to the cards the hook listed, and puts the box's
// tailnet key expiry on the pair card while it is finite (G303).
func (a *Server) withDoorCard(ctx context.Context, v any) any {
	exp := a.boxKeyExpiry(ctx)
	if a.Door == nil && exp == nil {
		return v
	}
	var out map[string]any
	if b, err := json.Marshal(v); err != nil || json.Unmarshal(b, &out) != nil || out == nil {
		out = map[string]any{}
	}
	cards, _ := out["cards"].([]any)
	if exp != nil {
		for _, c := range cards {
			if c, ok := c.(map[string]any); ok && c["id"] == "pair" {
				c["box_key_expires"] = exp.UTC().Format(time.RFC3339)
			}
		}
	}
	if a.Door != nil {
		cards = append(cards, a.doorCard(ctx))
	}
	out["cards"] = cards
	return out
}
