package browser

import (
	"context"
	"encoding/json"
	"testing"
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
