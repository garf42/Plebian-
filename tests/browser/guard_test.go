package browser_test

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"plebian/server/browser"
	"plebian/tests/fixtures/web"
	"plebian/tests/kit"
)

func chrome(t *testing.T) string {
	if p := os.Getenv("PLEBIAN_CHROME"); p != "" {
		return p
	}
	for _, p := range []string{"/opt/pw-browsers/chromium-1243/chrome-linux64/chrome"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Skip("no Chromium (PLEBIAN_CHROME)")
	return ""
}

type env struct {
	site   *web.Site
	url    string
	g      *browser.Guard
	page   string
	mu     sync.Mutex
	drafts [][]browser.Request
}

func open(t *testing.T) *env {
	ctx := context.Background()
	e := &env{site: web.New("owner", "pw-fixture")}
	srv := httptest.NewServer(e.site.Handler())
	t.Cleanup(srv.Close)
	e.url = srv.URL
	c, err := browser.Launch(ctx, chrome(t), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	x, err := browser.Dial(ctx, c.WS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.Close() })
	e.g = &browser.Guard{C: x, Draft: func(_ context.Context, _ int64, reqs []browser.Request) (int64, error) {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.drafts = append(e.drafts, reqs)
		return int64(len(e.drafts)), nil
	}}
	if err := e.g.Watch(ctx); err != nil {
		t.Fatal(err)
	}
	e.visit(t)
	return e
}

// visit opens the fixture store as the agent's first action, on e.g's browser, and waits
// for the page's own queries.
func (e *env) visit(t *testing.T) {
	ctx, x := context.Background(), e.g.C
	// The browser's own first tab attaches first, so the store page below is the newest.
	for i := 0; i < 100 && e.g.Page() == ""; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	e.g.Step(ctx) // the agent's first action: open the store
	var tgt struct{ TargetID string }
	if err := x.Call(ctx, "", "Target.createTarget", map[string]any{"url": e.url + "/store/"}, &tgt); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for e.g.Session(tgt.TargetID) == "" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	e.page = e.g.Session(tgt.TargetID)
	// The page loads its queries: wait for the ones it reads unheld (the GET and two POSTs)
	// rather than for a fixed time, which a loaded runner outlasts.
	for deadline = time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if e.count("GET", "/store/graphql?operationName=Products") > 0 && e.startupReads() >= 2 {
			break
		}
	}
}

// click runs one agent action on the page, clicking the element id, and returns the
// draft it raised (act).
func (e *env) click(t *testing.T, id string, held bool) []browser.Request {
	return e.act(t, "document.getElementById('"+id+"').click()", held)
}

// act runs one agent action on the page and returns the draft it raised, if any. The
// action has 700 ms to hold what it sends before its draft is raised, so a request held
// apart from the rest shows; when it is held, its draft is then waited for within the
// suite's 10 s.
func (e *env) act(t *testing.T, expression string, held bool) []browser.Request {
	ctx := context.Background()
	e.g.Step(ctx)
	e.mu.Lock()
	before := len(e.drafts)
	e.mu.Unlock()
	var r any
	if err := e.g.C.Call(ctx, e.page, "Runtime.evaluate", map[string]any{"expression": expression}, &r); err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond)
	raised := func() bool {
		e.g.Settle(ctx)
		e.mu.Lock()
		defer e.mu.Unlock()
		return len(e.drafts) > before
	}
	if held {
		kit.Until(t, 10*time.Second, "the action's draft", raised)
	}
	if !raised() {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.drafts[len(e.drafts)-1]
}

// loaded waits, within the suite's 10 s, for the agent's page to have loaded path.
func (e *env) loaded(t *testing.T, path string) {
	kit.Until(t, 10*time.Second, "the page to load "+path, func() bool {
		var res struct {
			Result struct {
				Value string `json:"value"`
			} `json:"result"`
		}
		e.g.C.Call(context.Background(), e.page, "Runtime.evaluate", map[string]any{"expression": "location.pathname + ' ' + document.readyState", "returnByValue": true}, &res)
		return res.Result.Value == path+" complete"
	})
}

// startupReads counts the page's own POST queries: the Cart document and the batch.
func (e *env) startupReads() int {
	n := 0
	for _, b := range e.bodies("POST", "/store/graphql") {
		if bytes.Contains(b, []byte(`"Cart"`)) || bytes.HasPrefix(b, []byte("[")) {
			n++
		}
	}
	return n
}

func (e *env) count(method, path string) int {
	n := 0
	for _, r := range e.site.Requests("store") {
		if r.Method == method && strings.HasPrefix(r.URL, path) {
			n++
		}
	}
	return n
}

func (e *env) bodies(method, path string) [][]byte {
	var out [][]byte
	for _, r := range e.site.Requests("store") {
		if r.Method == method && strings.HasPrefix(r.URL, path) {
			out = append(out, r.Body)
		}
	}
	return out
}

// D1, MR-2: a fetch() POST, an XHR PUT, a DELETE and a form submit are each held with
// their own bytes; none reaches the site while held.
func TestScriptRequestsHeld(t *testing.T) {
	e := open(t)
	for _, c := range []struct{ id, method, path string }{
		{"buy", "POST", "/store/api/orders"}, {"cart-put", "PUT", "/store/api/cart"}, {"cart-delete", "DELETE", "/store/api/cart"},
	} {
		d := e.click(t, c.id, true)
		if len(d) != 1 || d[0].Method != c.method || !strings.Contains(d[0].URL, c.path) {
			t.Fatalf("%s: held %+v", c.id, d)
		}
		if n := e.count(c.method, c.path); n != 0 {
			t.Fatalf("%s reached the site %d times while held", c.id, n)
		}
	}
	// The form submit (a navigation POST).
	last := e.act(t, "document.getElementById('order').submit()", true)
	if n := e.count("POST", "/store/order"); n != 0 {
		t.Fatalf("the form POST reached the site %d times while held", n)
	}
	if len(last) != 1 || last[0].Method != "POST" || !bytes.Contains(last[0].Body, []byte("sku=gravel-15")) {
		t.Fatalf("form submit held %+v", last)
	}
}

// D5, MR-3: the page's queries load unheld (GET, POST, a batch, a mixed document naming
// its query); a mutation named from the mixed document and a persisted document are held.
func TestGraphQLMutationHeld(t *testing.T) {
	e := open(t)
	if n := e.count("GET", "/store/graphql?operationName=Products"); n == 0 {
		t.Fatal("the GET query did not load")
	}
	if reads := e.startupReads(); reads < 2 {
		t.Fatalf("%d of the page's POST queries loaded", reads)
	}
	d := e.click(t, "gql-order", true)
	if len(d) != 1 || !bytes.Contains(d[0].Body, []byte(`"operationName":"PlaceOrder"`)) {
		t.Fatalf("the mutation was not held: %+v", d)
	}
	d = e.click(t, "gql-reorder", true)
	if len(d) != 1 || !bytes.Contains(d[0].Body, []byte("documentId")) {
		t.Fatalf("the persisted document was not held: %+v", d)
	}
	for _, b := range e.bodies("POST", "/store/graphql") {
		if bytes.Contains(b, []byte(`"operationName":"PlaceOrder"`)) {
			t.Fatal("the mutation reached the site while held")
		}
	}
}

// D4: a beacon is dropped, never sent or drafted.
func TestBeaconDropped(t *testing.T) {
	e := open(t)
	if d := e.click(t, "beacon", false); d != nil {
		t.Fatalf("a beacon raised a draft: %+v", d)
	}
	if n := e.count("POST", "/store/beacon"); n != 0 {
		t.Fatalf("a beacon was sent %d times", n)
	}
}

// D3: released, the site receives exactly the held bytes, once.
func TestReleaseBytesIdentical(t *testing.T) {
	e := open(t)
	d := e.click(t, "gql-order", true)
	if len(d) != 1 {
		t.Fatalf("held %+v", d)
	}
	e.mu.Lock()
	id := int64(len(e.drafts))
	e.mu.Unlock()
	if _, err := e.g.Release(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	// The release has 500 ms to send the held bytes twice, then the site's first receipt
	// is waited for within the suite's 10 s.
	time.Sleep(500 * time.Millisecond)
	var got [][]byte
	kit.Until(t, 10*time.Second, "the site to receive the released mutation", func() bool {
		got = nil
		for _, b := range e.bodies("POST", "/store/graphql") {
			if bytes.Contains(b, []byte(`"operationName":"PlaceOrder"`)) {
				got = append(got, b)
			}
		}
		return len(got) > 0
	})
	if len(got) != 1 || !bytes.Equal(got[0], d[0].Body) {
		t.Fatalf("the site received %d mutation requests; first equals the held bytes: %v", len(got), len(got) > 0 && bytes.Equal(got[0], d[0].Body))
	}
	if _, err := e.g.Release(context.Background(), id); err == nil {
		t.Fatal("a draft released twice")
	}
}

// pageFetch has the agent's page POST an order itself, outside any agent action, and
// returns how the page saw it end: "sent", "failed", or "pending" if it had not ended
// within the suite's 10 s.
func (e *env) pageFetch(t *testing.T, body string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var res struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	expr := "fetch('/store/api/orders', {method: 'POST', headers: {'content-type': 'application/json'}, body: " + strconv.Quote(body) + "}).then(() => 'sent', () => 'failed')"
	if err := e.g.C.Call(ctx, e.page, "Runtime.evaluate", map[string]any{"expression": expr, "awaitPromise": true, "returnByValue": true}, &res); err != nil {
		if ctx.Err() != nil {
			return "pending"
		}
		t.Fatal(err)
	}
	return res.Result.Value
}

// D12 (n.browser), AG-04: a draft is shown whole. A request the page sends once the
// action's draft is raised (the task settled) does not join it: it is failed in the page,
// and releasing the draft sends exactly the one request the owner was shown.
func TestLateRequestNotReleasedUnshown(t *testing.T) {
	e := open(t)
	d := e.click(t, "buy", true)
	if len(d) != 1 {
		t.Fatalf("held %+v", d)
	}
	e.mu.Lock()
	id := int64(len(e.drafts))
	e.mu.Unlock()
	if r := e.pageFetch(t, "unseen"); r != "failed" {
		t.Fatalf("the page's POST after the draft was raised: %s", r)
	}
	out, err := e.g.Release(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, "released "); n != 1 {
		t.Fatalf("the draft showed 1 request and released %d: %q", n, out)
	}
	kit.Until(t, 10*time.Second, "the site to receive the released order", func() bool { return e.count("POST", "/store/api/orders") > 0 })
	for _, b := range e.bodies("POST", "/store/api/orders") {
		if !bytes.Equal(b, d[0].Body) {
			t.Fatalf("the site received a body the owner was not shown: %q", b)
		}
	}
}

// D13 (n.browser): a group the guard cannot raise as a draft (the turn stopped, so its
// draft could not be recorded) is failed in the page: held with no draft, nothing could
// ever release or drop it.
func TestUndraftableGroupFailed(t *testing.T) {
	e := open(t)
	ctx := context.Background()
	e.g.Draft = func(context.Context, int64, []browser.Request) (int64, error) {
		return 0, context.Canceled
	}
	e.g.Step(ctx)
	var r any
	order := "window.ended = 'pending'; fetch('/store/api/orders', {method: 'POST', headers: {'content-type': 'application/json'}, body: '{}'}).then(() => window.ended = 'sent', () => window.ended = 'failed')"
	if err := e.g.C.Call(ctx, e.page, "Runtime.evaluate", map[string]any{"expression": order}, &r); err != nil {
		t.Fatal(err)
	}
	// The POST is held by whichever action is open when it pauses; each Step raises the
	// last action's group, so the stepping ends with it raised.
	kit.Until(t, 10*time.Second, "the undraftable order failed in the page", func() bool {
		e.g.Step(ctx)
		var res struct {
			Result struct {
				Value string `json:"value"`
			} `json:"result"`
		}
		e.g.C.Call(ctx, e.page, "Runtime.evaluate", map[string]any{"expression": "window.ended", "returnByValue": true}, &res)
		return res.Result.Value == "failed"
	})
	if n := e.count("POST", "/store/api/orders"); n != 0 {
		t.Fatalf("the undraftable order reached the site %d times", n)
	}
}
