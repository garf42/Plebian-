package browser

import (
	"context"
	"encoding/json"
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

// D28 (n.browser): a download Chromium ended as completed, within the bound, is put
// whatever a later cancel (the task's end) says: its completed heard while the cancel is in
// flight, and heard only after Chromium answered the cancel (it answers a cancel of a
// completed download with no event, so its completed is the only end there is). The
// DevTools end answers Browser.cancelDownload when the test says; the runner's put is real.
func TestCompletedDownloadBeatsLateCancel(t *testing.T) {
	asked, answer := make(chan struct{}), make(chan bool, 2)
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
				asked <- struct{}{}
				<-answer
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
	g := &Guard{C: x, dls: map[string]*download{}, settled: make(chan struct{}), ctxs: map[string]bool{"": true},
		Downloads: dl, Runner: tools.Client{Socket: sock}}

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
