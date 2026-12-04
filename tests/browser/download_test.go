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
	"testing"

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
