package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"plebian/server/tools"
)

// D21 (n.browser): CDP events are handled each on its own goroutine (cdp.go read), so a
// download's events may be heard in any order. Heard as completed, then the inProgress
// that preceded it, then downloadWillBegin, the download is still taken and said, and the
// step's wait ends without waiting out its bound (downloadWait).
func TestDownloadEventsInAnyOrder(t *testing.T) {
	g := &Guard{dls: map[string]*download{}, settled: make(chan struct{}), Downloads: t.TempDir()}
	g.progressed(json.RawMessage(`{"guid":"g1","state":"completed","receivedBytes":3,"totalBytes":3}`))
	g.progressed(json.RawMessage(`{"guid":"g1","state":"inProgress","receivedBytes":1,"totalBytes":3}`))
	g.began(json.RawMessage(`{"guid":"g1","suggestedFilename":"INV-0042.pdf","url":"http://x/"}`))
	kept, arriving := g.Downloaded(context.Background(), false)
	if len(kept) != 1 || len(arriving) != 0 {
		t.Fatalf("a completed download heard out of order is not said: state %q, kept %q, arriving %q", g.dls["g1"].state, kept, arriving)
	}
}

// devtoolsGuard is a Guard on a fake DevTools end that answers every call ok, calling
// onCancel first for a Browser.cancelDownload, and on a real runner's put. It sends no
// event: the test says what Chromium heard.
func devtoolsGuard(t *testing.T, onCancel func()) (*Guard, string) {
	devtools := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		for {
			_, b, err := c.Read(context.Background())
			if err != nil {
				return
			}
			var f frame
			json.Unmarshal(b, &f)
			if f.Method == "Browser.cancelDownload" {
				onCancel()
			}
			out, _ := json.Marshal(frame{ID: f.ID, Result: json.RawMessage(`{}`)})
			c.Write(context.Background(), websocket.MessageText, out)
		}
	}))
	t.Cleanup(devtools.Close)
	x, err := Dial(context.Background(), "ws"+strings.TrimPrefix(devtools.URL, "http"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.Close() })
	root := t.TempDir()
	ws, dl := filepath.Join(root, "workspace"), filepath.Join(root, "Downloads")
	os.MkdirAll(filepath.Join(ws, "outside"), 0o700)
	os.MkdirAll(dl, 0o700)
	sock := filepath.Join(root, "runner.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	go (&tools.Runner{Workspace: ws, Outside: filepath.Join(ws, "outside")}).Serve(ctx, ln)
	return &Guard{C: x, dls: map[string]*download{}, settled: make(chan struct{}), ctxs: map[string]bool{"": true},
		Downloads: dl, Runner: tools.Client{Socket: sock}}, dl
}

// D28 (n.browser): a download Chromium ended as completed, within the bound, is put
// whatever a later cancel (the task's end) says: its completed heard while the cancel is in
// flight, and heard only after Chromium answered the cancel (it answers a cancel of a
// completed download with no event, so its completed is the only end there is). The
// DevTools end answers Browser.cancelDownload when the test says; the runner's put is real.
func TestCompletedDownloadBeatsLateCancel(t *testing.T) {
	asked, answer := make(chan struct{}), make(chan bool, 2)
	g, dl := devtoolsGuard(t, func() { asked <- struct{}{}; <-answer })

	for _, c := range []struct {
		guid, when string
		inFlight   bool
	}{{"g1", "while the cancel was in flight", true}, {"g2", "after Chromium answered the cancel", false}} {
		os.WriteFile(filepath.Join(dl, c.guid), []byte("the whole statement"), 0o600)
		g.began(json.RawMessage(`{"guid":"` + c.guid + `","suggestedFilename":"statement-` + c.guid + `.pdf"}`))
		g.progressed(json.RawMessage(`{"guid":"` + c.guid + `","state":"inProgress","receivedBytes":5,"totalBytes":19}`))
		canceled := make(chan struct{})
		go func() { g.cancel(c.guid, "still arriving when the task ended; canceled"); close(canceled) }()
		<-asked
		completed := json.RawMessage(`{"guid":"` + c.guid + `","state":"completed","receivedBytes":19,"totalBytes":19}`)
		if c.inFlight {
			g.progressed(completed)
		}
		answer <- true
		<-canceled
		if !c.inFlight {
			g.progressed(completed)
		}
		kept, _ := g.Downloaded(context.Background(), false)
		if len(kept) != 1 || !strings.HasPrefix(kept[0], "downloaded statement-"+c.guid+".pdf into the outside folder") {
			t.Errorf("a download Chromium completed, heard %s, was not put: %q", c.when, kept)
		}
	}
}

// D30 (n.browser): a download the guard canceled holds its bytes in the session's sum until
// Chromium says it ended, and grows there as it is heard to: Chromium answers a cancel
// before it stops writing, and one it answers ok without performing writes on. So while
// it is still heard arriving, the sum stays past the bound and the next download is
// canceled too; its canceled end gives its bytes back.
func TestCanceledDownloadCountsUntilItEnds(t *testing.T) {
	g, _ := devtoolsGuard(t, func() {})
	for _, guid := range []string{"g3", "g4"} {
		g.began(json.RawMessage(`{"guid":"` + guid + `","suggestedFilename":"` + guid + `.bin"}`))
	}
	g.progressed(json.RawMessage(fmt.Sprintf(`{"guid":"g3","state":"inProgress","receivedBytes":%d,"totalBytes":0}`, MaxDownload+1)))
	g.progressed(json.RawMessage(fmt.Sprintf(`{"guid":"g3","state":"inProgress","receivedBytes":%d,"totalBytes":0}`, MaxDownload+2)))
	g.progressed(json.RawMessage(`{"guid":"g4","state":"inProgress","receivedBytes":1,"totalBytes":1}`))
	g.mu.Lock()
	used, why4 := g.used, g.dls["g4"].why
	g.mu.Unlock()
	if used != MaxDownload+3 || why4 == "" {
		t.Fatalf("a canceled download still heard arriving is not counted: the sum %d (want %d), the next download canceled %q", used, MaxDownload+3, why4)
	}
	for _, guid := range []string{"g3", "g4"} {
		g.progressed(json.RawMessage(`{"guid":"` + guid + `","state":"canceled","receivedBytes":0,"totalBytes":0}`))
	}
	if kept, _ := g.Downloaded(context.Background(), false); len(kept) != 2 {
		t.Fatalf("two canceled downloads are not said: %q", kept)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.used != 0 {
		t.Fatalf("canceled downloads did not give their bytes back at their end: the sum %d", g.used)
	}
}
