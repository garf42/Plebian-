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
	if _, ok := a.S.UnrevokedDoor(ctx); ok {
		a.doorUp(ctx)
	}
	go func() { <-ctx.Done(); a.doorDown() }()
}

// doorUp opens the door's listener unless it is up. Its http.Server's Handler is the door
// itself, never a mux, so nothing but the door's handler answers on it; it speaks HTTP/1.1
// alone (no h2 over TLS, no h2c), and net/http's own answer to OPTIONS * is off, so a
// request the door refuses gets nothing at all.
func (a *Server) doorUp(ctx context.Context) {
	a.doorMu.Lock()
	defer a.doorMu.Unlock()
	if a.door.hs != nil {
		return
	}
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

// doorDown closes the door's listener and every connection on it.
func (a *Server) doorDown() {
	a.doorMu.Lock()
	defer a.doorMu.Unlock()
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
// token once; close revokes the open door.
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
		a.doorUp(r.Context())
		a.doorMu.Lock()
		url := a.door.url
		a.doorMu.Unlock()
		writeJSON(w, map[string]string{"url": url, "token": tok})
	case "close":
		if err := a.Door.Close(r.Context(), a.now()); err != nil {
			http.Error(w, "", http.StatusInternalServerError)
			return
		}
		a.doorDown()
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
