package browser_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plebian/server/browser"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// mcpCli is Playwright MCP's entry point (PLEBIAN_BROWSER_FROM/mcp, or a local install).
func mcpCli(t *testing.T) (node, cli string) {
	for _, base := range []string{os.Getenv("PLEBIAN_BROWSER_FROM"), "/tmp/claude-0"} {
		c := filepath.Join(base, "mcp", "node_modules", "@playwright", "mcp", "cli.js")
		if _, err := os.Stat(c); err == nil && base != "" {
			n := filepath.Join(base, "node", "bin", "node")
			if _, err := os.Stat(n); err != nil {
				n = "node"
				if p, err := execLook("node"); err == nil {
					n = p
				}
			}
			return n, c
		}
	}
	t.Skip("no Playwright MCP (PLEBIAN_BROWSER_FROM)")
	return "", ""
}

// D4 (n.tools): Playwright MCP's own tool definitions live only in the browse
// sub-agent's requests, never in the main tool band.
func TestMainBandExcludesBrowserDefs(t *testing.T) {
	node, cli := mcpCli(t)
	box := &browser.Box{Chrome: chrome(t), Node: node, MCPCli: cli, Profile: t.TempDir()}
	var k *kit.Kit
	br := browser.Browse{B: box}
	k = kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("browse", `{"task":"say hello from the browser"}`),
		{Match: "Hello from the browser", Reply: &model.Reply{Text: "Done."}},
	}}, &subBrowse{b: &br, k: &k})
	// The browse sub-agent runs on the sub-agents' model.
	k.Sub.SetScript(model.Script{Steps: []*model.Step{
		{Match: "say hello from the browser", Reply: &model.Reply{Text: "Hello from the browser."}},
	}})
	k.Say("browse something")
	var main, sub int
	for _, r := range k.Requests() {
		s := string(r)
		if strings.Contains(s, `"name":"browse"`) {
			main++
		}
		if strings.Contains(s, "browser_navigate") {
			t.Fatal("a main request carries Playwright MCP's tool definitions")
		}
	}
	for _, r := range k.SubRequests() {
		if strings.Contains(string(r), "browser_navigate") {
			sub++
		}
	}
	if main == 0 || sub == 0 {
		t.Fatalf("main requests %d, sub-agent requests %d", main, sub)
	}
}

// D11 (n.browser), AG-05: the browse sub-agent can change nothing its parent couldn't,
// so no tool that runs code in Playwright MCP's own process (browser_run_code_unsafe, as
// the server user and outside the guard) is in its band, and a call to a tool outside
// its band runs nothing.
func TestBrowseBandHoldsNoUnsafeTool(t *testing.T) {
	node, cli := mcpCli(t)
	box := &browser.Box{Chrome: chrome(t), Node: node, MCPCli: cli, Profile: t.TempDir()}
	var k *kit.Kit
	br := browser.Browse{B: box}
	k = kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("browse", `{"task":"read the page title"}`),
	}, Default: &model.Reply{Text: "Done."}}, &subBrowse{b: &br, k: &k})
	k.Sub.SetScript(model.Script{Steps: []*model.Step{
		{Match: "read the page title", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browser_run_code_unsafe", Input: []byte(`{"code":"async (page) => 'ran-' + 'unsafe'"}`)}}}},
	}, Default: &model.Reply{Text: "Nothing read."}})
	k.Say("browse for the page title")
	subs := k.SubRequests()
	if len(subs) < 2 {
		t.Fatalf("sub-agent requests %d", len(subs))
	}
	for _, r := range subs {
		var req struct{ Tools []struct{ Name string } }
		json.Unmarshal(r, &req)
		for _, tl := range req.Tools {
			if tl.Name == "browser_run_code_unsafe" {
				t.Fatal("the browse sub-agent's band holds browser_run_code_unsafe")
			}
		}
		if len(req.Tools) == 0 {
			t.Fatal("a sub-agent request with no tools")
		}
		if strings.Contains(string(r), "ran-unsafe") {
			t.Fatal("a call to browser_run_code_unsafe ran in Playwright MCP's process")
		}
	}
	if !strings.Contains(string(subs[len(subs)-1]), "no such tool: browser_run_code_unsafe") {
		t.Fatal("the sub-agent's call outside its band was not refused")
	}
}
