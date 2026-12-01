package browser

import (
	"context"
	"net/http"
	"strings"
)

// SignIn is a sign-in the owner does by hand in a throwaway browser context, for a
// session another part of the server needs (the texts link's Google cookies).
type SignIn struct {
	URL      string            // where the sign-in starts
	Cookies  map[string]string // the cookies it waits for: name → domain (".example.com" takes subdomains)
	Required []string          // the names that must all be present
	// Hand takes the cookies once the required ones exist; the context closes after.
	Hand func(ctx context.Context, cookies map[string]string) error
	// Open is told the sign-in opened (true) and ended (false).
	Open func(on bool)
}

// Cookie is one cookie as Chromium's Storage domain reports it.
type Cookie struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain"`
}

// Throwaway opens url in a fresh browser context of the owner's alone (incognito-like:
// its own cookie jar, nothing of the profile's): the guard holds nothing there, and the
// agent's live view never shows it. It returns the context, its page's session, and a
// close that disposes the context with everything in it.
func (g *Guard) Throwaway(ctx context.Context, url string) (string, string, func(), error) {
	var bc struct {
		BrowserContextID string `json:"browserContextId"`
	}
	if err := g.C.Call(ctx, "", "Target.createBrowserContext", map[string]any{}, &bc); err != nil {
		return "", "", nil, err
	}
	g.mu.Lock()
	g.owned[bc.BrowserContextID] = true
	g.mu.Unlock()
	closed := false
	dispose := func() {
		if closed {
			return
		}
		closed = true
		g.C.Call(context.Background(), "", "Target.disposeBrowserContext", map[string]any{"browserContextId": bc.BrowserContextID}, nil)
		g.mu.Lock()
		delete(g.owned, bc.BrowserContextID)
		g.mu.Unlock()
	}
	var tg struct {
		TargetID string `json:"targetId"`
	}
	if err := g.C.Call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank", "browserContextId": bc.BrowserContextID}, &tg); err != nil {
		dispose()
		return "", "", nil, err
	}
	session, err := g.attached(ctx, tg.TargetID)
	if err != nil {
		dispose()
		return "", "", nil, err
	}
	g.mu.Lock()
	g.navs[session] = make(chan struct{}, 1)
	g.mu.Unlock()
	g.C.Call(ctx, session, "Page.enable", nil, nil)
	if err := g.C.Call(ctx, session, "Page.navigate", map[string]any{"url": url}, nil); err != nil {
		dispose()
		return "", "", nil, err
	}
	return bc.BrowserContextID, session, func() {
		g.mu.Lock()
		delete(g.navs, session)
		g.mu.Unlock()
		dispose()
	}, nil
}

// attached waits for a target's page session.
func (g *Guard) attached(ctx context.Context, target string) (string, error) {
	for {
		g.mu.Lock()
		s, wait := g.targets[target], g.attach
		g.mu.Unlock()
		if s != "" {
			return s, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-wait:
		}
	}
}

// Contexts lists the browser's contexts besides the profile's own.
func (g *Guard) Contexts(ctx context.Context) ([]string, error) {
	var r struct {
		IDs []string `json:"browserContextIds"`
	}
	err := g.C.Call(ctx, "", "Target.getBrowserContexts", nil, &r)
	return r.IDs, err
}

// Cookies are a browser context's cookies ("" is the profile's own).
func (g *Guard) Cookies(ctx context.Context, browserContext string) ([]Cookie, error) {
	var r struct {
		Cookies []Cookie `json:"cookies"`
	}
	p := map[string]any{}
	if browserContext != "" {
		p["browserContextId"] = browserContext
	}
	err := g.C.Call(ctx, "", "Storage.getCookies", p, &r)
	return r.Cookies, err
}

// taken is the cookies the sign-in waits for, once every required one is there.
func (si SignIn) taken(cs []Cookie) map[string]string {
	got := map[string]string{}
	for _, c := range cs {
		want, ok := si.Cookies[c.Name]
		if !ok {
			continue
		}
		have, w := strings.TrimPrefix(c.Domain, "."), strings.TrimPrefix(want, ".")
		if have == w || (strings.HasPrefix(want, ".") && strings.HasSuffix(have, "."+w)) {
			got[c.Name] = c.Value
		}
	}
	for _, name := range si.Required {
		if got[name] == "" {
			return nil
		}
	}
	return got
}

// signIn serves the live view of a sign-in: a throwaway context on the sign-in page,
// the wheel the owner's from the start (the agent waits). Once the cookies it waits for
// exist they are handed over, the context is disposed and the view closes; a view the
// owner leaves first disposes it too, and hands nothing.
func (b *Box) signIn(w http.ResponseWriter, r *http.Request, si SignIn) {
	g, _, err := b.Start(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	b.mu.Lock()
	if b.live == nil || b.live.G != g {
		b.live = &Live{G: g}
	}
	lv := b.live
	b.viewers++
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.viewers--
		b.mu.Unlock()
		b.StopIfIdle()
	}()
	ctx := r.Context()
	id, session, dispose, err := g.Throwaway(ctx, si.URL)
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	defer dispose()
	if si.Open != nil {
		si.Open(true)
	}
	g.Owner(true)
	defer g.Owner(false)
	g.mu.Lock()
	nav := g.navs[session]
	g.mu.Unlock()
	done, stop, got := make(chan struct{}), make(chan struct{}), make(chan map[string]string, 1)
	go func() {
		for {
			if cs, err := g.Cookies(ctx, id); err == nil {
				if c := si.taken(cs); c != nil {
					got <- c
					close(done)
					return
				}
			}
			select {
			case <-nav:
			case <-stop:
				return
			}
		}
	}()
	lv.serve(w, r, session, done)
	close(stop)
	var cookies map[string]string
	select {
	case cookies = <-got:
	default:
	}
	if cookies == nil {
		if si.Open != nil {
			si.Open(false)
		}
		return
	}
	// Handed over, then the context goes (deferred): the pairing runs on without it.
	hand := context.WithoutCancel(ctx)
	go func() {
		if err := si.Hand(hand, cookies); err != nil && lv.Log != nil {
			lv.Log.Printf("sign-in: %v", err)
		}
	}()
}
