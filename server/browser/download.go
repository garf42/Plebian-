package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"plebian/server/tools"
)

// maxDownload bounds a download the guard puts: the put route reads it whole into the
// server's memory and sends it in one job, and the runner's wire (tools.Client.Do,
// tools.Runner.Serve) has no frame or body limit of its own.
// shortcut: picked, the ceiling the code already sets on a body read whole into memory
// (models' wire, the calendar feed, firmware: 64 MiB); a download past it is not kept and
// its reading says so (G268). Upgrade: hand the runner the file itself.
const maxDownload = 64 << 20

type download struct {
	name  string // the name the page suggested, as Chromium made it a file name
	begun bool   // Browser.downloadWillBegin seen
	state string // Browser.downloadProgress: inProgress, completed, canceled
	taken bool   // ended and begun: being put, so later events change nothing
	kept  bool   // put, or said why not
}

// downloadBehavior makes the guard the one place every download passes: Chromium writes each,
// in every context, under its guid (never the page's name) into the guard's directory,
// which only the server user reads, and tells the guard's own session when it begins and
// ends (eventsEnabled). Without a directory and a runner, downloads are denied.
func (g *Guard) downloadBehavior(ctx context.Context, browserContext string) {
	p := map[string]any{"behavior": "deny"}
	if g.Downloads != "" && g.Runner.Socket != "" {
		p = map[string]any{"behavior": "allowAndName", "downloadPath": g.Downloads, "eventsEnabled": true}
	}
	if browserContext != "" {
		p["browserContextId"] = browserContext
	}
	g.C.Call(ctx, "", "Browser.setDownloadBehavior", p, nil)
}

// watchDownloads hears Chromium's download events. Events are handled each on its own
// goroutine, so a download's end may be heard before its beginning: it is kept once both are.
func (g *Guard) watchDownloads() {
	g.C.On("Browser.downloadWillBegin", func(_ string, p json.RawMessage) {
		var e struct{ GUID, SuggestedFilename string }
		json.Unmarshal(p, &e)
		g.downloadEvent(e.GUID, func(d *download) { d.begun, d.name = true, e.SuggestedFilename })
	})
	g.C.On("Browser.downloadProgress", func(_ string, p json.RawMessage) {
		var e struct{ GUID, State string }
		json.Unmarshal(p, &e)
		g.downloadEvent(e.GUID, func(d *download) { d.state = e.State })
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
	if !d.taken { // a progress event can be heard after the end it preceded
		f(d)
	}
	ready := d.begun && (d.state == "completed" || d.state == "canceled") && !d.taken
	d.taken = d.taken || ready
	g.mu.Unlock()
	if ready {
		go g.keep(guid, d)
	}
}

// keep puts a finished download into the tools' outside folder by the runner's put, as
// <guid>/<suggested name>: a folder of its own per download, so a name the page picks
// overwrites no earlier download, and the runner refuses one that would leave the folder
// (Chromium has already made it a plain file name). The browser's copy stays in the
// guard's directory, which Box empties as the browser starts and removes as it closes.
func (g *Guard) keep(guid string, d *download) {
	var said string
	switch b, err := readDownload(filepath.Join(g.Downloads, guid)); {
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
	g.mu.Lock()
	d.kept = true
	g.kept = append(g.kept, said)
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

// Downloaded waits until no download that has begun is still on its way into the outside
// folder (or ctx ends) and returns what became of each since it was last called.
func (g *Guard) Downloaded(ctx context.Context) []string {
	for {
		g.mu.Lock()
		busy := false
		for _, d := range g.dls {
			busy = busy || (d.begun && !d.kept)
		}
		if !busy || ctx.Err() != nil {
			k := g.kept
			g.kept = nil
			g.mu.Unlock()
			return k
		}
		ch := g.settled
		g.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
		}
	}
}
