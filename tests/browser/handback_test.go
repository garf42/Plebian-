package browser_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"plebian/server/browser"
	"plebian/tests/kit"
)

// D15 (n.loop), AG-01, AG-04: the owner's actions in the live view ending is heard once,
// with the page as it stands (its address and title) and nothing the owner typed; a
// hand-back while the owner holds nothing is not heard.
func TestHandBackHeard(t *testing.T) {
	e := open(t)
	ctx := context.Background()
	var mu sync.Mutex
	var pages []string
	lv := &browser.Live{G: e.g, HandBack: func(p string) { mu.Lock(); pages = append(pages, p); mu.Unlock() }}
	e.g.C.Call(ctx, e.page, "Page.navigate", map[string]any{"url": e.url + "/store/signin"}, nil)
	time.Sleep(800 * time.Millisecond)
	srv := httptest.NewServer(http.HandlerFunc(lv.Handler))
	defer srv.Close()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	go func() {
		for {
			if _, _, err := c.Read(ctx); err != nil {
				return
			}
		}
	}()
	send := func(v map[string]any) {
		b, _ := json.Marshal(v)
		c.Write(ctx, websocket.MessageText, b)
		time.Sleep(150 * time.Millisecond)
	}
	const password = "pw-typed-not-sent"
	send(map[string]any{"type": "give"})
	mu.Lock()
	early := len(pages)
	mu.Unlock()
	send(map[string]any{"type": "take"})
	send(map[string]any{"type": "key", "key": "Tab"})
	send(map[string]any{"type": "key", "text": "owner"})
	send(map[string]any{"type": "key", "key": "Tab"})
	send(map[string]any{"type": "key", "text": password})
	send(map[string]any{"type": "give"})
	// The give has 300 ms to be heard twice, then its hand-back is waited for within the
	// suite's 10 s.
	time.Sleep(300 * time.Millisecond)
	kit.Until(t, 10*time.Second, "the hand-back to be heard", func() bool { mu.Lock(); defer mu.Unlock(); return len(pages) > 0 })
	mu.Lock()
	defer mu.Unlock()
	if early != 0 || len(pages) != 1 {
		t.Fatalf("hand-backs heard: %d before the owner held the wheel, %d after", early, len(pages))
	}
	if !strings.Contains(pages[0], "page: "+e.url+"/store/signin") || !strings.Contains(pages[0], "\ntitle: ") || strings.Contains(pages[0], password) {
		t.Fatalf("the hand-back's page: %q", pages[0])
	}
}
