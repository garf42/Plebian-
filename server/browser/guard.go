package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"plebian/server/tools"
)

// Chrome is the box's one browser.
type Chrome struct {
	cmd    *exec.Cmd
	exited chan struct{}
	Port   string // the DevTools port on 127.0.0.1
	WS     string // the browser target's WebSocket URL
}

// Launch starts Chromium on a persistent profile, DevTools on a free loopback port. It
// takes the browser's side of the loopback gate first (tools.Loopback, G016), refused
// while a sandbox job with the host's network runs, records the DevTools port there once
// Chromium names it, and lets both go once Chromium has exited.
func Launch(ctx context.Context, bin, profile string) (*Chrome, error) {
	hold, err := tools.Loopback.Browser()
	if err != nil {
		return nil, err
	}
	started := false
	defer func() {
		if !started {
			hold.Release()
		}
	}()
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return nil, fmt.Errorf("chromium profile: %w", err)
	}
	os.Remove(filepath.Join(profile, "DevToolsActivePort"))
	// --restore-last-session keeps the session cookies (no Expires, no Max-Age) the last
	// browser had when it closed (Close: a clean exit), as Chromium keeps them for "continue
	// where you left off"; it would also open that browser's tabs again, so the files it
	// reads them from (the default profile's Sessions and, in Chromium 158, Sessions_Encrypted)
	// are removed first: a start opens one blank page and sends nothing (TestStartRestoresNothing).
	sessions, _ := filepath.Glob(filepath.Join(profile, "Default", "Sessions*"))
	for _, f := range sessions {
		if err := os.RemoveAll(f); err != nil {
			return nil, fmt.Errorf("chromium's last session: %w", err)
		}
	}
	// The crash reporter's handler needs a database directory; under a service account
	// with no desktop session Chromium finds none and exits ("--database is required"),
	// so crash dumps go to the profile and nothing is reported anywhere.
	args := []string{"--headless=new", "--remote-debugging-address=127.0.0.1", "--remote-debugging-port=0",
		"--user-data-dir=" + profile, "--restore-last-session", "--no-first-run", "--no-default-browser-check", "--disable-background-networking",
		"--disable-crash-reporter", "--crash-dumps-dir=" + filepath.Join(profile, "crashes")}
	if os.Geteuid() == 0 {
		args = append(args, "--no-sandbox") // Chromium refuses root with its sandbox; the server's own account keeps it
	}
	// Chromium resolves its config, cache and crash paths from the environment; a service
	// account's is sparse, so all of them are named under the profile and made first.
	crashes := filepath.Join(profile, "crashes")
	if err := os.MkdirAll(crashes, 0o700); err != nil {
		return nil, fmt.Errorf("chromium crash directory: %w", err)
	}
	cmd := exec.CommandContext(ctx, bin, append(args, "about:blank")...)
	cmd.Env = append(os.Environ(), "HOME="+profile, "XDG_CONFIG_HOME="+filepath.Join(profile, "config"), "XDG_CACHE_HOME="+filepath.Join(profile, "cache"), "BREAKPAD_DUMP_LOCATION="+crashes)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // its renderers and helpers stop with it
	said := &tail{}
	cmd.Stderr = said
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	// Wait returns once Chromium and every helper holding its stderr have exited: only then
	// is DevTools surely closed and the gate let go.
	started = true
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited); hold.Release() }()
	for i := 0; i < 300; i++ {
		select {
		case <-exited:
			return nil, fmt.Errorf("chromium exited before opening its DevTools port: %s", said)
		default:
		}
		b, err := os.ReadFile(filepath.Join(profile, "DevToolsActivePort"))
		if err == nil {
			lines := strings.Split(strings.TrimSpace(string(b)), "\n")
			if len(lines) == 2 {
				hold.Listening(lines[0]) // the tools' dialer refuses it from here (tools.Transport)
				said.stop()
				return &Chrome{cmd: cmd, exited: exited, Port: lines[0], WS: "ws://127.0.0.1:" + lines[0] + lines[1]}, nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // its whole group: the gate is let go once all of it has exited
	return nil, fmt.Errorf("chromium did not open its DevTools port: %s", said)
}

// tail keeps what Chromium writes to stderr while it starts, for the error that says why
// it stopped; once DevTools is open it keeps nothing more.
type tail struct {
	mu   sync.Mutex
	b    []byte
	done bool
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.done {
		t.b = append(t.b, p...)
	}
	return len(p), nil
}

func (t *tail) stop() { t.mu.Lock(); t.done, t.b = true, nil; t.mu.Unlock() }

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.b))
}

func (c *Chrome) Endpoint() string { return "http://127.0.0.1:" + c.Port }

// CloseWait bounds each of Close's two waits: for the exit it asks of Chromium, and for
// its group's exit once killed (the wait Close has had after the kill since f56821e,
// picked there from no source, G276; StopIfIdle can hold the box's lock up to
// PageInfoWait + 2*CloseWait for a Chromium that does not answer).
const CloseWait = 10 * time.Second

// Close stops the browser and waits until it has let go of its profile: every close the
// box makes comes here. A stop of the server does not (systemd's SIGTERM reaches
// Chromium's group directly), so what a site set shortly before it is lost (G277). It
// asks Chromium to exit (Browser.close: "Close browser gracefully"), which writes its
// cookies and local storage into the profile first (a kill loses what Chromium had not
// yet written, G274), and waits for that exit within CloseWait; a Chromium that has not
// exited by then is killed with its whole group. It returns once Chromium and every
// helper holding its stderr have exited (Launch lets the loopback gate go then), or once
// the kill's wait has passed.
func (c *Chrome) Close() {
	if c.cmd == nil || c.cmd.Process == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), CloseWait)
	if x, err := Dial(ctx, c.WS); err == nil {
		x.Call(ctx, "", "Browser.close", nil, nil)
		select {
		case <-c.exited:
		case <-ctx.Done():
		}
		x.Close()
	}
	cancel()
	select {
	case <-c.exited:
		return // its group has exited and been waited for: no pid of it is left to signal
	default:
	}
	syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL)
	select {
	case <-c.exited:
	case <-time.After(CloseWait):
	}
}

// Request is a held request exactly as the page made it.
type Request struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Body    []byte            `json:"body,omitempty"`
}

// Shown is the request written out for the owner, nothing left out.
func (r Request) Shown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", r.Method, r.URL)
	ks := make([]string, 0, len(r.Headers))
	for k := range r.Headers {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		fmt.Fprintf(&b, "%s: %s\n", k, r.Headers[k])
	}
	if len(r.Body) > 0 {
		b.WriteString("\n" + string(r.Body))
	}
	return b.String()
}

type held struct {
	session, id string
	req         Request
}

// Guard watches every page target: reads go, beacons drop, the rest is held while an
// agent action is open (from Step to the next Step or to Settle). What one agent action
// set off is one group, raised as one draft; a group is shown whole, so once raised it
// takes nothing more. A request no open action can hold (the task settled, or none ran:
// a page's own request while the live view shows it) is failed in the page, unsent and
// undrafted, so nothing goes out unshown and nothing held is left without a draft.
type Guard struct {
	C *CDP
	// Draft raises a group of held requests as a draft and returns its id.
	Draft func(ctx context.Context, group int64, reqs []Request) (int64, error)
	// Downloads is where Chromium writes every download, under its guid, until the guard
	// has put it into the tools' outside folder through Runner (download.go); with either
	// unset, downloads are denied.
	Downloads string
	Runner    tools.Client

	mu      sync.Mutex
	owner   bool  // the owner holds the wheel: nothing is held, nothing is recorded
	action  int64 // the agent's current action
	open    bool  // the current action takes holds: from Step until Settle
	groups  map[int64][]held
	drafted map[int64]int64          // group → draft
	byDraft map[int64]int64          // draft → group
	pages   []string                 // page sessions, newest last
	targets map[string]string        // target id → session
	raised  []int64                  // drafts raised since the last TakeRaised
	owned   map[string]bool          // browser contexts that are the owner's alone: nothing held there
	navs    map[string]chan struct{} // a sign-in page's session → it navigated or got a response
	attach  chan struct{}            // closed and replaced on every attach
	dls     map[string]*download     // downloads by guid, while the browser is open
	kept    []string                 // what became of each download, until Downloaded
	settled chan struct{}            // closed and replaced as each download is put
	ctxs    map[string]bool          // browser contexts whose downloads come to the guard ("" the default)
	putMu   sync.Mutex               // one download read and put at a time
	used    int64                    // bytes of the session's downloads kept and still arriving (download.go count)
}

// TakeRaised returns the drafts raised since it was last called.
func (g *Guard) TakeRaised() []int64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	r := g.raised
	g.raised = nil
	return r
}

// Watch attaches to every target the browser opens and starts guarding.
func (g *Guard) Watch(ctx context.Context) error {
	g.groups, g.drafted, g.byDraft, g.targets = map[int64][]held{}, map[int64]int64{}, map[int64]int64{}, map[string]string{}
	g.mu.Lock()
	if g.owned == nil {
		g.owned = map[string]bool{}
	}
	g.navs, g.attach = map[string]chan struct{}{}, make(chan struct{})
	g.dls, g.settled, g.ctxs, g.used = map[string]*download{}, make(chan struct{}), map[string]bool{}, 0
	g.mu.Unlock()
	g.watchDownloads()
	g.C.On("Target.attachedToTarget", func(_ string, p json.RawMessage) {
		var a struct {
			SessionID  string `json:"sessionId"`
			TargetInfo struct {
				Type      string `json:"type"`
				TargetID  string `json:"targetId"`
				URL       string `json:"url"`
				ContextID string `json:"browserContextId"`
			} `json:"targetInfo"`
			Waiting bool `json:"waitingForDebugger"`
		}
		json.Unmarshal(p, &a)
		c := context.Background()
		g.mu.Lock()
		owners := g.owned[a.TargetInfo.ContextID]
		g.mu.Unlock()
		g.C.Call(c, a.SessionID, "Target.setAutoAttach", map[string]any{"autoAttach": true, "waitForDebuggerOnStart": true, "flatten": true}, nil)
		// The owner's own context (a sign-in) is never guarded: no agent acts there.
		if !owners && (a.TargetInfo.Type == "page" || a.TargetInfo.Type == "iframe" || strings.HasSuffix(a.TargetInfo.Type, "worker")) {
			g.C.Call(c, a.SessionID, "Fetch.enable", map[string]any{"patterns": []map[string]any{{"urlPattern": "*", "requestStage": "Request"}}}, nil)
		}
		if a.TargetInfo.Type == "page" {
			// Before the page runs: its context's downloads come to the guard, whatever
			// behaviour Playwright set when it made the context.
			g.downloadBehavior(c, a.TargetInfo.ContextID)
		}
		g.C.Call(c, a.SessionID, "Runtime.runIfWaitingForDebugger", nil, nil)
		if a.TargetInfo.Type == "page" {
			g.mu.Lock()
			g.targets[a.TargetInfo.TargetID] = a.SessionID
			if !owners {
				g.pages = append(g.pages, a.SessionID) // the agent's pages, which the live view shows
			}
			close(g.attach)
			g.attach = make(chan struct{})
			g.mu.Unlock()
		}
	})
	g.C.On("Target.detachedFromTarget", func(_ string, p json.RawMessage) {
		var d struct {
			SessionID string `json:"sessionId"`
		}
		json.Unmarshal(p, &d)
		g.mu.Lock()
		for i, s := range g.pages {
			if s == d.SessionID {
				g.pages = append(g.pages[:i], g.pages[i+1:]...)
				break
			}
		}
		g.mu.Unlock()
	})
	g.C.On("Fetch.requestPaused", g.paused)
	// A sign-in page's activity: navigations and responses (a response sets cookies even
	// when its navigation does not commit), each a cue to look at the context's cookies.
	for _, ev := range []string{"Page.frameNavigated", "Page.loadEventFired", "Network.responseReceived", "Network.loadingFinished", "Network.loadingFailed"} {
		g.C.On(ev, func(session string, _ json.RawMessage) {
			g.mu.Lock()
			ch := g.navs[session]
			g.mu.Unlock()
			if ch != nil {
				select {
				case ch <- struct{}{}:
				default:
				}
			}
		})
	}
	// Beacons outlive their page (keepalive) and leave through the browser itself; only
	// those are caught at the browser, so nothing else is paused twice.
	if err := g.C.Call(ctx, "", "Fetch.enable", map[string]any{"patterns": []map[string]any{{"urlPattern": "*", "resourceType": "Ping", "requestStage": "Request"}}}, nil); err != nil {
		return err
	}
	g.downloadBehavior(ctx, "") // the default context, whose first page opened before the guard
	return g.C.Call(ctx, "", "Target.setAutoAttach", map[string]any{"autoAttach": true, "waitForDebuggerOnStart": true, "flatten": true}, nil)
}

// Page is the newest page's session (the one the live view shows).
func (g *Guard) Page() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.pages) == 0 {
		return ""
	}
	return g.pages[len(g.pages)-1]
}

// Session is the session attached to a target, once attached.
func (g *Guard) Session(target string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.targets[target]
}

// PageInfo is the page the live view shows, as the browser's own target list names it:
// its address and title (nothing runs in the page, and no form field is read).
func (g *Guard) PageInfo(ctx context.Context) (url, title string) {
	session := g.Page()
	var target string
	g.mu.Lock()
	for t, s := range g.targets {
		if s == session {
			target = t
		}
	}
	g.mu.Unlock()
	var r struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			URL      string `json:"url"`
			Title    string `json:"title"`
		} `json:"targetInfos"`
	}
	if g.C.Call(ctx, "", "Target.getTargets", nil, &r) != nil {
		return "", ""
	}
	for _, ti := range r.TargetInfos {
		if ti.TargetID == target {
			return ti.URL, ti.Title
		}
	}
	return "", ""
}

// Owner sets who holds the wheel.
func (g *Guard) Owner(on bool) { g.mu.Lock(); g.owner = on; g.mu.Unlock() }

// Holding reports the owner holding the wheel.
func (g *Guard) Holding() bool { g.mu.Lock(); defer g.mu.Unlock(); return g.owner }

// Step marks the start of an agent action; it raises the last action's holds as one draft.
// What the last action sets off from here on is the new action's.
func (g *Guard) Step(ctx context.Context) {
	g.mu.Lock()
	last := g.action
	g.action++
	g.open = true
	g.mu.Unlock()
	g.raise(ctx, last)
}

// Settle ends the agent's task: it raises whatever the current action has held, and no
// action takes holds again until the next Step.
func (g *Guard) Settle(ctx context.Context) {
	g.mu.Lock()
	a := g.action
	g.open = false
	g.mu.Unlock()
	g.raise(ctx, a)
}

// raise drafts a group no open action adds to any more (Step and Settle moved past it
// under the lock), so the draft shows every request it will ever release. Step and
// Settle come from the one browse task a Box runs at a time (Browse.Run), so no two
// raises overlap and a group is raised once, as one draft. A group that
// cannot be drafted is failed in the page: held with no draft, nothing could release it.
func (g *Guard) raise(ctx context.Context, group int64) {
	g.mu.Lock()
	hs := g.groups[group]
	_, done := g.drafted[group]
	g.mu.Unlock()
	if len(hs) == 0 || done {
		return
	}
	reqs := make([]Request, len(hs))
	for i, h := range hs {
		reqs[i] = h.req
	}
	var id int64
	err := fmt.Errorf("no drafts")
	if g.Draft != nil {
		id, err = g.Draft(ctx, group, reqs)
	}
	g.mu.Lock()
	if err != nil {
		delete(g.groups, group)
		g.mu.Unlock()
		g.fail(ctx, hs)
		return
	}
	g.drafted[group], g.byDraft[id] = id, group
	g.raised = append(g.raised, id)
	g.mu.Unlock()
}

// fail fails held requests in the page, unsent: BlockedByClient, as a dropped beacon is
// failed (the box, the page's client, blocked it).
func (g *Guard) fail(ctx context.Context, hs []held) {
	for _, h := range hs {
		g.C.Call(ctx, h.session, "Fetch.failRequest", map[string]any{"requestId": h.id, "errorReason": "BlockedByClient"}, nil)
	}
}

func header(h map[string]string, k string) string {
	for hk, v := range h {
		if strings.EqualFold(hk, k) {
			return v
		}
	}
	return ""
}

func (g *Guard) paused(session string, p json.RawMessage) {
	var ev struct {
		RequestID string `json:"requestId"`
		Request   struct {
			URL             string            `json:"url"`
			Method          string            `json:"method"`
			Headers         map[string]string `json:"headers"`
			PostData        string            `json:"postData"`
			PostDataEntries []struct {
				Bytes string `json:"bytes"`
			} `json:"postDataEntries"`
		} `json:"request"`
		ResourceType string `json:"resourceType"`
	}
	if json.Unmarshal(p, &ev) != nil {
		return
	}
	ctx := context.Background()
	cont := func() {
		g.C.Call(ctx, session, "Fetch.continueRequest", map[string]any{"requestId": ev.RequestID}, nil)
	}
	var body []byte
	if len(ev.Request.PostDataEntries) > 0 {
		for _, e := range ev.Request.PostDataEntries {
			b, _ := base64.StdEncoding.DecodeString(e.Bytes)
			body = append(body, b...)
		}
	} else {
		body = []byte(ev.Request.PostData)
	}
	g.mu.Lock()
	owner := g.owner
	g.mu.Unlock()
	switch {
	case owner:
		cont() // the owner's own hand; nothing is recorded
	case safe(ev.Request.Method):
		cont()
	case graphqlRead(body, header(ev.Request.Headers, "Content-Type")):
		cont()
	case ev.ResourceType == "Ping" || ev.ResourceType == "CSPViolationReport":
		// A beacon or ping: no page waits on its answer, so it is neither sent nor drafted.
		g.C.Call(ctx, session, "Fetch.failRequest", map[string]any{"requestId": ev.RequestID, "errorReason": "BlockedByClient"}, nil)
	default:
		h := held{session: session, id: ev.RequestID,
			req: Request{Method: ev.Request.Method, URL: ev.Request.URL, Headers: ev.Request.Headers, Body: body}}
		g.mu.Lock()
		open := g.open
		if open {
			g.groups[g.action] = append(g.groups[g.action], h)
		}
		g.mu.Unlock()
		if !open {
			g.fail(ctx, []held{h}) // no open action holds it: no draft would ever show it
		}
	}
}

// Drop fails a draft's held requests in the page, unsent, and forgets them: the draft no
// longer waits on the owner (declined, superseded with no repeat carrying it, released
// past its line), so nothing it held may go out or keep the browser open.
func (g *Guard) Drop(ctx context.Context, draft int64) {
	g.mu.Lock()
	group, ok := g.byDraft[draft]
	hs := g.groups[group]
	if ok {
		delete(g.groups, group)
		delete(g.byDraft, draft)
	}
	g.mu.Unlock()
	if ok {
		g.fail(ctx, hs)
	}
}

// Release sends a draft's held requests exactly as they were held, once; a request the
// page can no longer send fails the draft and says so.
func (g *Guard) Release(ctx context.Context, draft int64) (string, error) {
	g.mu.Lock()
	group, ok := g.byDraft[draft]
	hs := g.groups[group]
	delete(g.groups, group)
	delete(g.byDraft, draft)
	g.mu.Unlock()
	if !ok || len(hs) == 0 {
		return "", fmt.Errorf("draft %d holds nothing this browser still has: the page can no longer send it", draft)
	}
	var out bytes.Buffer
	for _, h := range hs {
		if err := g.C.Call(ctx, h.session, "Fetch.continueRequest", map[string]any{"requestId": h.id}, nil); err != nil {
			return out.String(), fmt.Errorf("%s %s: the page can no longer send it (%v)", h.req.Method, h.req.URL, err)
		}
		u, _ := url.Parse(h.req.URL)
		fmt.Fprintf(&out, "released %s %s\n", h.req.Method, u.Redacted())
	}
	return out.String(), nil
}
