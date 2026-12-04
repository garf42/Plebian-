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

// maxDownload bounds a download the guard puts: the put route reads it whole into the
// server's memory and sends it in one job, and the runner's wire (tools.Client.Do,
// tools.Runner.Serve) has no frame or body limit of its own.
// shortcut: picked, the ceiling the code already sets on a body read whole into memory
// (models' wire, the calendar feed, firmware: 64 MiB); a download past it is not kept and
// its reading says so (G268). Upgrade: hand the runner the file itself.
const maxDownload = 64 << 20

// downloadWait bounds how long a step waits for the downloads it set off: Playwright MCP's
// own wait for the requests an action set off (waitForCompletion, 5e3 ms, @playwright/mcp
// 0.0.86 coreBundle.js:66336). A download still arriving then is named in the step's
// reading and said at a later step; one still arriving when the task ends is canceled.
const downloadWait = 5 * time.Second

type download struct {
	name   string // the name the page suggested, as Chromium made it a file name
	begun  bool   // Browser.downloadWillBegin heard
	state  string // "" until Browser.downloadProgress says it ended: completed or canceled
	why    string // the guard canceled it: why
	before bool   // begun before the browse task now running: its line is not the task's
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
// first, so no progress heard late re-opens a download that has ended. One growing past
// maxDownload is canceled as it arrives, so the disk holds no more of it than Chromium
// writes between two progress events.
func (g *Guard) progressed(p json.RawMessage) {
	var e struct {
		GUID, State               string
		ReceivedBytes, TotalBytes float64
	}
	json.Unmarshal(p, &e)
	if e.State == "inProgress" {
		if max(e.ReceivedBytes, e.TotalBytes) > maxDownload {
			g.cancel(e.GUID, fmt.Sprintf("over the %d bytes a put carries; canceled as it arrived", maxDownload))
		}
		return
	}
	g.downloadEvent(e.GUID, func(d *download) {
		if d.state == "" {
			d.state = e.State
		}
	})
}

// cancel stops a download Chromium is still writing (Browser.cancelDownload, which takes the
// download's browser context: each context the guard set is tried) and records it ended.
func (g *Guard) cancel(guid, why string) {
	g.mu.Lock()
	d := g.dls[guid]
	if d == nil {
		d = &download{}
		g.dls[guid] = d
	}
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
			break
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
	d := g.dls[guid]
	if d == nil {
		d = &download{}
		g.dls[guid] = d
	}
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
// (Chromium has already made it a plain file name). One put at a time, so the server holds
// at most one download in memory. The browser's copy stays in the guard's directory, which
// Box empties as the browser starts and removes as it closes.
func (g *Guard) keep(guid string, d *download) {
	var said string
	g.putMu.Lock()
	switch b, err := readDownload(filepath.Join(g.Downloads, guid)); {
	case d.why != "":
		said = fmt.Sprintf("download %s was not kept: %s", d.name, d.why)
	case d.state == "canceled":
		said = fmt.Sprintf("download %s was canceled; nothing was kept", d.name)
	case err != nil:
		said = fmt.Sprintf("download %s was not kept: %v", d.name, err)
	default:
		done, err := g.Runner.Do(context.Background(), tools.Job{Put: map[string][]byte{guid + "/" + d.name: b}})
		if err == nil && done.Exit != 0 {
			err = errors.New(done.Error)
		}
		if err != nil {
			said = fmt.Sprintf("download %s was not kept: %v", d.name, err)
		} else {
			said = fmt.Sprintf("downloaded %s into the outside folder: %s", d.name, strings.TrimSpace(string(done.Stdout)))
		}
	}
	g.putMu.Unlock()
	g.mu.Lock()
	d.kept = true
	if !d.before {
		g.kept = append(g.kept, said)
	}
	close(g.settled)
	g.settled = make(chan struct{})
	g.mu.Unlock()
}

func readDownload(p string) ([]byte, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if st.Size() > maxDownload {
		return nil, fmt.Errorf("%d bytes, over the %d a put carries", st.Size(), maxDownload)
	}
	return os.ReadFile(p)
}

// forgetDownloads starts a browse task: what downloads set off before it (the live view, a
// sign-in) became of is not the task's to read. They are still put.
// shortcut: one browse task at a time, as TakeRaised; a second task running alongside would
// read the first one's downloads.
func (g *Guard) forgetDownloads() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.kept = nil
	for _, d := range g.dls {
		d.before = true
	}
}

// Downloaded waits, at most downloadWait, until no download the task set off is still
// arriving, and returns what became of each since it was last called, and a line for
// each still arriving. At the task's end (last) what still arrives is canceled and said.
func (g *Guard) Downloaded(ctx context.Context, last bool) (kept, arriving []string) {
	wait, stop := context.WithTimeout(ctx, downloadWait)
	defer stop()
	for {
		g.mu.Lock()
		var guids []string
		for guid, d := range g.dls {
			if d.begun && !d.kept && !d.before {
				guids = append(guids, guid)
			}
		}
		if len(guids) == 0 || ctx.Err() != nil || (wait.Err() != nil && !last) {
			kept, g.kept = g.kept, nil
			for _, guid := range guids {
				arriving = append(arriving, fmt.Sprintf("downloading %s: still arriving; a later step says where it is kept", g.dls[guid].name))
			}
			g.mu.Unlock()
			return kept, arriving
		}
		ch, done := g.settled, wait.Done()
		g.mu.Unlock()
		if wait.Err() != nil {
			for _, guid := range guids {
				g.cancel(guid, "still arriving when the task ended; canceled")
			}
			done = ctx.Done()
		}
		select {
		case <-ch:
		case <-done:
		}
	}
}
