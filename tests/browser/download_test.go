package browser_test

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"plebian/server/browser"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/fixtures/web"
	"plebian/tests/kit"
)

// D17 to D20 (n.browser), AG-03 "Outside folder": every file the browser downloads is put
// into the tools' outside folder by the runner's put, each in a folder of its own, and the
// step that set it off is told where (outside/<guid>/<name>). The invoice is clicked in the
// default context; the statement, under the invoice's own name over other bytes, there
// too; the statement again in an isolated context Playwright MCP made, under a name that
// tries to leave the folder. Once the browser closes, nothing of a download is anywhere
// under the root but the outside folder: not in Playwright MCP's working directory (run/),
// which a later task's upload would reach, nor in the browser's profile.
func TestBrowseDownloadsIntoOutside(t *testing.T) {
	node, cli := mcpCli(t)
	site := httptest.NewServer(web.New("owner", "pw-fixture").Handler())
	t.Cleanup(site.Close)
	get := func(path string) []byte {
		r, err := http.Get(site.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return b
	}
	invoice, statement := get("/store/invoice.pdf"), get("/store/statement.pdf")
	root := t.TempDir()
	work, ws := filepath.Join(root, "run"), filepath.Join(root, "workspace")
	out := filepath.Join(ws, "outside")
	os.MkdirAll(work, 0o700)
	os.MkdirAll(out, 0o700)
	sock := filepath.Join(root, "runner.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go (&tools.Runner{Workspace: ws, Outside: out}).Serve(ctx, ln)
	box := &browser.Box{Chrome: chrome(t), Node: node, MCPCli: cli, Profile: filepath.Join(root, "profile"), Work: work,
		Runner: tools.Client{Socket: sock}}
	var k *kit.Kit
	br := browser.Browse{B: box}
	k = kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("browse", `{"task":"download the invoice and the statement"}`),
	}, Default: &model.Reply{Text: "Done."}}, &subBrowse{b: &br, k: &k})
	k.Sub.SetScript(model.Script{Steps: []*model.Step{
		call("browser_navigate", `{"url":"`+site.URL+`/store/"}`),
		call("browser_click", `{"target":"a[href='/store/invoice.pdf']"}`),
		call("browser_click", `{"target":"a[href='/store/statement.pdf']"}`),
		call("browser_tabs", `{"action":"new","isolatedContext":"elsewhere","url":"`+site.URL+`/store/"}`),
		call("browser_click", `{"target":"a[href*='as=']"}`),
	}, Default: &model.Reply{Text: "Downloaded both."}})
	k.Say("download the invoice and the statement")
	subs := k.SubRequests()
	if len(subs) < 6 {
		t.Fatalf("sub-agent requests %d, want the 5 steps and the answer", len(subs))
	}
	named := regexp.MustCompile(`outside/[^"\\\s]+`)
	// Each request carries every reading so far: a step's own is what its request adds.
	step := func(i int) (ps []string) {
		for _, p := range named.FindAllString(string(subs[i]), -1) {
			if !strings.Contains(string(subs[i-1]), p) {
				ps = append(ps, p)
			}
		}
		return ps
	}
	want := []struct {
		step  int
		bytes []byte
		what  string
	}{{2, invoice, "the invoice"}, {3, statement, "the statement under the invoice's name"}, {5, statement, "the statement under a name that tries to leave"}}
	seen := map[string]bool{}
	for _, w := range want {
		ps := step(w.step)
		if len(ps) == 0 {
			t.Fatalf("step %d's reading names no file in the outside folder for %s: %s", w.step, w.what, tail(subs[w.step]))
		}
		p := filepath.Join(ws, ps[0])
		if rel, err := filepath.Rel(out, p); err != nil || strings.HasPrefix(rel, "..") {
			t.Fatalf("%s was put outside the outside folder: %s", w.what, p)
		}
		b, err := os.ReadFile(p)
		if err != nil || !bytes.Equal(b, w.bytes) {
			t.Fatalf("%s at %s does not hold the downloaded bytes (%v)", w.what, ps[0], err)
		}
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Fatalf("%s at %s is %v, not as the runner writes (0600)", w.what, ps[0], fi.Mode().Perm())
		}
		seen[ps[0]] = true
	}
	if len(seen) != 3 {
		t.Fatalf("three downloads share a path: %v", seen)
	}
	// Nothing of a download is anywhere else under the root once the browser has closed.
	if box.Guard() != nil {
		t.Fatal("the browser stayed open after the task")
	}
	filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || strings.HasPrefix(p, out+"/") || (fi.Size() != int64(len(invoice)) && fi.Size() != int64(len(statement))) {
			return nil
		}
		if b, _ := os.ReadFile(p); bytes.Equal(b, invoice) || bytes.Equal(b, statement) {
			t.Errorf("a download's bytes remain outside the outside folder: %s", p)
		}
		return nil
	})
	// The browse reading tells the main agent where each file is.
	all := string(k.Requests()[len(k.Requests())-1])
	for p := range seen {
		if !strings.Contains(all, p) {
			t.Fatalf("the browse reading does not name %s", p)
		}
	}
}

func tail(b []byte) string {
	if len(b) > 1500 {
		b = b[len(b)-1500:]
	}
	return string(b)
}

// D22 to D24 (n.browser): a page decides neither how much of the disk a download takes nor
// how long a step waits for it. A download growing past the bound a put carries is canceled
// as it arrives and its step says so; one still arriving when its step's wait ends is named
// as arriving, and canceled and said when the task ends; and a download set off before the
// task (the live view, a sign-in) is put but is not read as the task's own.
func TestBrowseDownloadsBounded(t *testing.T) {
	node, cli := mcpCli(t)
	const chunk, bigCap = 1 << 20, 256 << 20 // the big download stops at four times the bound
	var bigSent, dripSent atomic.Int64
	var bigCut, dripCut atomic.Bool
	stream := func(name string, n, every time.Duration, size int, sent *atomic.Int64, cut *atomic.Bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
			b := make([]byte, size)
			for i := time.Duration(0); i < n; i++ {
				if _, err := w.Write(b); err != nil {
					cut.Store(true)
					return
				}
				w.(http.Flusher).Flush()
				sent.Add(int64(size))
				time.Sleep(every)
			}
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/p", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<a id=big href="/big">big</a> <a id=drip href="/drip">drip</a> <a id=before href="/before">before</a>`)
	})
	mux.HandleFunc("/big", stream("big.bin", bigCap/chunk, 10*time.Millisecond, chunk, &bigSent, &bigCut))
	mux.HandleFunc("/drip", stream("drip.bin", 300, 100*time.Millisecond, 1, &dripSent, &dripCut)) // 30 s of a byte each 100 ms
	mux.HandleFunc("/before", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="before.pdf"`)
		io.WriteString(w, "set off before the task")
	})
	site := httptest.NewServer(mux)
	t.Cleanup(site.Close)
	root := t.TempDir()
	work, ws := filepath.Join(root, "run"), filepath.Join(root, "workspace")
	out := filepath.Join(ws, "outside")
	os.MkdirAll(work, 0o700)
	os.MkdirAll(out, 0o700)
	sock := filepath.Join(root, "runner.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go (&tools.Runner{Workspace: ws, Outside: out}).Serve(ctx, ln)
	box := &browser.Box{Chrome: chrome(t), Node: node, MCPCli: cli, Profile: filepath.Join(root, "profile"), Work: work,
		Runner: tools.Client{Socket: sock}}
	t.Cleanup(box.StopIfIdle)
	// Before the task: the browser is open (as the live view keeps it) and a page downloads.
	_, s, err := box.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		args map[string]any
	}{{"browser_navigate", map[string]any{"url": site.URL + "/p"}}, {"browser_click", map[string]any{"target": "#before"}}} {
		if _, err := s.CallTool(ctx, &mcp.CallToolParams{Name: c.name, Arguments: c.args}); err != nil {
			t.Fatal(err)
		}
	}
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if m, _ := filepath.Glob(filepath.Join(out, "*", "before.pdf")); len(m) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the download set off before the task was not put into the outside folder")
		}
	}
	var k *kit.Kit
	br := browser.Browse{B: box}
	k = kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("browse", `{"task":"download the big file and the slow one"}`),
	}, Default: &model.Reply{Text: "Done."}}, &subBrowse{b: &br, k: &k})
	k.Sub.SetScript(model.Script{Steps: []*model.Step{
		call("browser_navigate", `{"url":"`+site.URL+`/p"}`),
		call("browser_click", `{"target":"#big"}`),
		call("browser_click", `{"target":"#drip"}`),
	}, Default: &model.Reply{Text: "Downloaded both."}})
	k.Say("download the big file and the slow one")
	subs := k.SubRequests()
	if len(subs) < 4 {
		t.Fatalf("sub-agent requests %d, want the 3 steps and the answer", len(subs))
	}
	said := func(i int, want string) bool {
		return strings.Contains(string(subs[i]), want) && !strings.Contains(string(subs[i-1]), want)
	}
	all := string(k.Requests()[len(k.Requests())-1])
	if !said(2, "big.bin was not kept: over the 67108864 bytes a put carries; canceled as it arrived") || !bigCut.Load() || bigSent.Load() >= bigCap {
		t.Fatalf("a download growing past the bound was not canceled as it arrived (sent %d of %d, cut %v): %s", bigSent.Load(), bigCap, bigCut.Load(), tail(subs[2]))
	}
	t.Logf("big: %d of %d bytes sent before Chromium cut it", bigSent.Load(), bigCap)
	if !said(3, "downloading drip.bin: still arriving") {
		t.Fatalf("a step waited on a download still arriving instead of naming it (sent %d bytes): %s", dripSent.Load(), tail(subs[3]))
	}
	if !strings.Contains(all, "download drip.bin was not kept: still arriving when the task ended; canceled") {
		t.Fatalf("the browse reading does not say the download still arriving was canceled: %s", tail([]byte(all)))
	}
	for i, r := range append(subs, []byte(all)) {
		if strings.Contains(string(r), "before.pdf") {
			t.Fatalf("request %d reads a download set off before the task as the task's: %s", i, tail(r))
		}
	}
	if box.Guard() != nil {
		t.Fatal("the browser stayed open after the task")
	}
	if fs, err := os.ReadDir(filepath.Join(root, "profile", "Downloads")); err == nil || len(fs) > 0 {
		t.Fatalf("the browser's download folder outlived it: %v", fs)
	}
}
