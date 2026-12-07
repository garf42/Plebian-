package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"plebian/server/tools"
)

// MaxDownload bounds what one browser session (from the guard's Watch to the browser's
// close) puts into the outside folder: the bytes of its downloads kept and still arriving,
// summed (Guard.used). One download is under it too, which the put route needs: it reads a
// download whole into the server's memory and sends it in one job, and the runner's wire
// (tools.Client.Do, tools.Runner.Serve) has no frame or body limit of its own.
// shortcut: picked, the ceiling the code already sets on a body read whole into memory
// (models' wire, the calendar feed, firmware: 64 MiB); a download past it is not kept and
// its reading says so (G269). Upgrade: hand the runner the file itself.
const MaxDownload = 64 << 20

// overBound is why a download that takes the session's sum past MaxDownload is not kept.
var overBound = fmt.Sprintf("past the %d bytes one browser session puts into the outside folder", MaxDownload)

// downloadWait bounds how long a step waits for the task's downloads still arriving:
// Playwright MCP's own wait for the responses to the requests an action set off when none
// of them is a navigation (waitForCompletion, 5e3 ms, @playwright/mcp 0.0.86
// coreBundle.js:66336; a navigation waits for the page's load instead, 1e4 ms, :66323). A
// download still arriving then is named in the step's reading and said at a later step;
// one still arriving when the task ends is canceled, and its end waited for as long again.
const downloadWait = 5 * time.Second

type download struct {
	name   string // the name the page suggested, as Chromium made it a file name
	begun  bool   // Browser.downloadWillBegin heard
	state  string // "" until Browser.downloadProgress says it ended: completed or canceled
	why    string // the guard canceled it: why
	before bool   // begun before the browse task now running: its line is not the task's
	size   int64  // its bytes counted in the session's sum (Guard.used): 0 once given back
	taken  bool   // ended and begun: being put, so later events change nothing
	kept   bool   // put, or said why not
}

// downloadBehavior makes the guard the one place every download passes: Chromium writes each,
// in every context, under its guid (never the page's name) into the guard's directory,
// which only the server user reads, and tells the guard's own session when it begins,
// grows and ends (eventsEnabled). Without a directory and a runner, downloads are denied.
func (g *Guard) downloadBehavior(ctx context.Context, browserContext string) {
	p := map[string]any{"behavior": "deny"}
	if g.Downloads != "" && g.Runner.Socket != "" {
		p = map[string]any{"behavior": "allowAndName", "downloadPath": g.Downloads, "eventsEnabled": true}
	}
	if browserContext != "" {
		p["browserContextId"] = browserContext
	}
	g.mu.Lock()
	g.ctxs[browserContext] = true
	g.mu.Unlock()
	g.C.Call(ctx, "", "Browser.setDownloadBehavior", p, nil)
}

// watchDownloads hears Chromium's download events.
func (g *Guard) watchDownloads() {
	g.C.On("Browser.downloadWillBegin", func(_ string, p json.RawMessage) { g.began(p) })
	g.C.On("Browser.downloadProgress", func(_ string, p json.RawMessage) { g.progressed(p) })
}

func (g *Guard) began(p json.RawMessage) {
	var e struct{ GUID, SuggestedFilename string }
	json.Unmarshal(p, &e)
	g.downloadEvent(e.GUID, func(d *download) { d.begun, d.name = true, e.SuggestedFilename })
}

// progressed hears a download grow or end. Events are handled each on its own goroutine
// (cdp.go read), so they may be heard in any order: only an end is recorded, and only the
// first, so no progress heard late re-opens a download that has ended. A download still
// arriving counts toward the session's sum as its largest size heard (received, or the
// total the site announced); one whose progress takes the sum past MaxDownload is canceled
// as it arrives, so neither one download nor many hold more of the disk than Chromium
// writes between two progress events past the bound. A canceled one still heard arriving
// is counted, not canceled again.
func (g *Guard) progressed(p json.RawMessage) {
	var e struct {
		GUID, State               string
		ReceivedBytes, TotalBytes float64
	}
	json.Unmarshal(p, &e)
	if e.State == "inProgress" {
		if e.GUID == "" {
			return
		}
		g.mu.Lock()
		d := g.download(e.GUID)
		over := d.state == "" && g.count(d, max(d.size, int64(max(e.ReceivedBytes, e.TotalBytes)))) && d.why == ""
		g.mu.Unlock()
		if over {
			g.cancel(e.GUID, overBound+"; canceled as it arrived")
		}
		return
	}
	g.downloadEvent(e.GUID, func(d *download) {
		if d.state == "" {
			d.state = e.State
		}
	})
}

// count sets what a download holds toward the session's sum (n bytes; 0 gives them back)
// and reports whether the sum is past MaxDownload: the one check for one download and for
// all of a session's. g.mu is held.
func (g *Guard) count(d *download, n int64) bool {
	g.used += n - d.size
	d.size = n
	return g.used > MaxDownload
}

// download is the guid's record, made on its first event. g.mu is held.
func (g *Guard) download(guid string) *download {
	d := g.dls[guid]
	if d == nil {
		d = &download{}
		g.dls[guid] = d
	}
	return d
}

// cancel stops a download Chromium is still writing (Browser.cancelDownload, which takes the
// download's browser context: each context the guard set is tried). Its bytes stay in the
// session's sum, growing as it is heard to, until its end (keep gives them back), since
// Chromium answers before it stops writing. Chromium ends a download it canceled with its canceled event, and
// answers a cancel of one it has already completed with no event (its completed is the
// end), so the end is Chromium's to say; only when no context took the cancel is it
// recorded ended here, so nothing waits for it.
func (g *Guard) cancel(guid, why string) {
	g.mu.Lock()
	d := g.download(guid)
	if d.why != "" || d.state != "" {
		g.mu.Unlock()
		return
	}
	d.why = why
	var ctxs []string
	for c := range g.ctxs {
		ctxs = append(ctxs, c)
	}
	g.mu.Unlock()
	for _, c := range ctxs {
		p := map[string]any{"guid": guid}
		if c != "" {
			p["browserContextId"] = c
		}
		if g.C.Call(context.Background(), "", "Browser.cancelDownload", p, nil) == nil {
			return
		}
	}
	g.downloadEvent(guid, func(d *download) {
		if d.state == "" {
			d.state = "canceled"
		}
	})
}

func (g *Guard) downloadEvent(guid string, f func(*download)) {
	if guid == "" {
		return
	}
	g.mu.Lock()
	d := g.download(guid)
	if !d.taken {
		f(d)
	}
	ready := d.begun && d.state != "" && !d.taken
	d.taken = d.taken || ready
	g.mu.Unlock()
	if ready {
		go g.keep(guid, d)
	}
}

// keep puts a finished download into the tools' outside folder by the runner's put, as
// <guid>/<suggested name>: a folder of its own per download, so a name the page picks
// overwrites no earlier download, and the runner refuses one that would leave the folder
// (Chromium has already made it a plain file name). A download Chromium completed is put
// whatever a cancel sent after it says, if it fits the session's sum; one not put gives its
// bytes back. One put at a time, so the server holds at most one download in memory. The
// browser's copy is removed once read, kept or not; what is left in the guard's directory
// (a cancel no context took) Box removes as the browser closes.
func (g *Guard) keep(guid string, d *download) {
	p := filepath.Join(g.Downloads, guid)
	g.putMu.Lock()
	g.mu.Lock()
	state, why, name := d.state, d.why, d.name
	g.mu.Unlock()
	var said string
	put := false
	switch {
	case state != "completed" && why != "":
		said = fmt.Sprintf("download %s was not kept: %s", name, why)
	case state != "completed":
		said = fmt.Sprintf("download %s was canceled; nothing was kept", name)
	default:
		b, err := g.readDownload(d, p)
		os.Remove(p)
		if err == nil {
			var done tools.Done
			done, err = g.Runner.Do(context.Background(), tools.Job{Put: map[string][]byte{guid + "/" + name: b}})
			if err == nil && done.Exit != 0 {
				err = errors.New(done.Error)
			}
			if err == nil {
				put = true
				said = fmt.Sprintf("downloaded %s into the outside folder: %s", name, strings.TrimSpace(string(done.Stdout)))
			}
		}
		if err != nil {
			said = fmt.Sprintf("download %s was not kept: %v", name, err)
		}
	}
	g.putMu.Unlock()
	g.mu.Lock()
	if !put {
		g.count(d, 0)
	}
	d.kept = true
	if !d.before {
		g.kept = append(g.kept, said)
	}
	close(g.settled)
	g.settled = make(chan struct{})
	g.mu.Unlock()
}

// readDownload reads a completed download once its size, counted in the session's sum,
// fits MaxDownload.
func (g *Guard) readDownload(d *download, p string) ([]byte, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	g.mu.Lock()
	over := g.count(d, st.Size())
	g.mu.Unlock()
	if over {
		return nil, fmt.Errorf("%d bytes, %s", st.Size(), overBound)
	}
	return os.ReadFile(p)
}

// forgetDownloads starts a browse task: what downloads set off before it (the live view, a
// sign-in) became of is not the task's to read. They are still put.
// One browse task runs at a time (Browse.Run refuses a second), so no other task's downloads
// are forgotten here.
func (g *Guard) forgetDownloads() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.kept = nil
	for _, d := range g.dls {
		d.before = true
	}
}

// Downloaded waits, at most downloadWait, until none of the task's downloads (every one
// begun since the task started, an earlier step's included) is still arriving, and returns
// what became of each since it was last called, and a line for each still arriving. At the
// task's end (last) what still arrives is canceled, and its end, which Chromium says, is
// waited for at most downloadWait again.
func (g *Guard) Downloaded(ctx context.Context, last bool) (kept, arriving []string) {
	wait, stop := context.WithTimeout(ctx, downloadWait)
	defer stop()
	cur := wait // then, once what still arrives at the task's end is canceled, the wait for its ends
	for {
		g.mu.Lock()
		var guids []string
		for guid, d := range g.dls {
			if d.begun && !d.kept && !d.before {
				guids = append(guids, guid)
			}
		}
		if len(guids) == 0 || ctx.Err() != nil || (cur.Err() != nil && (!last || cur != wait)) {
			kept, g.kept = g.kept, nil
			line := "downloading %s: still arriving; a later step says where it is kept"
			if last {
				line = "downloading %s: still arriving when the task ended"
			}
			for _, guid := range guids {
				arriving = append(arriving, fmt.Sprintf(line, g.dls[guid].name))
			}
			g.mu.Unlock()
			return kept, arriving
		}
		ch := g.settled
		g.mu.Unlock()
		if cur.Err() != nil {
			for _, guid := range guids {
				g.cancel(guid, "still arriving when the task ended; canceled")
			}
			ends, stopEnds := context.WithTimeout(ctx, downloadWait)
			defer stopEnds()
			cur = ends
		}
		select {
		case <-ch:
		case <-cur.Done():
		}
	}
}
