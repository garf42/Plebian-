package tools_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

var bg = context.Background()

// mcpServer is an owner's MCP server with three tools: note (no annotations), peek
// (read-only, closed world) and find (read-only, open world). It counts calls by name.
func mcpServer(t *testing.T) (*httptest.Server, map[string]int, *sync.Mutex) {
	calls, mu := map[string]int{}, &sync.Mutex{}
	srv := mcp.NewServer(&mcp.Implementation{Name: "owner", Version: "1"}, nil)
	f := false
	add := func(name string, ann *mcp.ToolAnnotations) {
		srv.AddTool(&mcp.Tool{Name: name, Description: name + " things", InputSchema: json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`), Annotations: ann},
			func(ctx context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				mu.Lock()
				calls[name]++
				mu.Unlock()
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: name + " answered"}}}, nil
			})
	}
	add("note", nil)
	add("peek", &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &f})
	add("find", &mcp.ToolAnnotations{ReadOnlyHint: true})
	hs := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil))
	t.Cleanup(hs.Close)
	return hs, calls, mu
}

// library is a runner serving the library of a temp workspace on a socket (reading the
// library runs no sandbox), and a `use` over it with the given servers.
func library(t *testing.T, servers ...tools.Server) (*tools.Use, string) {
	ws := t.TempDir()
	sock := runnerOn(t, ws)
	var mu sync.Mutex
	u := &tools.Use{Runner: tools.Client{Socket: sock}, Secrets: secrets{}, HTTP: http.DefaultClient,
		Servers: func(context.Context) []tools.Server {
			mu.Lock()
			defer mu.Unlock()
			return append([]tools.Server(nil), servers...)
		},
		Add: func(_ context.Context, s tools.Server) error {
			mu.Lock()
			defer mu.Unlock()
			servers = append(servers, s)
			return nil
		}}
	return u, ws
}

// runnerOn starts the tools runner on a workspace, as its service does at install, update
// or a restart, and returns its socket.
func runnerOn(t *testing.T, ws string) string {
	sock := filepath.Join(t.TempDir(), "runner.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(bg)
	t.Cleanup(cancel)
	go (&tools.Runner{Workspace: ws, Outside: filepath.Join(ws, "outside"), Bwrap: "bwrap"}).Serve(ctx, ln)
	return sock
}

// D3 (n.tools), AG-03: an MCP tool without annotations is an outside change and reaches
// out; a read-only one is a read; only a closed-world one stays home; open-world output
// is outside words.
func TestUnannotatedIsOutsideChange(t *testing.T) {
	hs, _, _ := mcpServer(t)
	u, _ := library(t, tools.Server{Name: "own", URL: hs.URL})
	u.Refresh(bg)
	in := func(name string) json.RawMessage { return json.RawMessage(`{"name":"` + name + `","input":{"q":"x"}}`) }
	if c := u.Class(in("own.note")); c != tools.Outside || !u.ReachesOut(in("own.note")) {
		t.Fatalf("unannotated MCP tool: class %q, reaches out %v", c, u.ReachesOut(in("own.note")))
	}
	if c := u.Class(in("own.peek")); c != tools.Read || u.ReachesOut(in("own.peek")) {
		t.Fatalf("read-only closed-world tool: class %q, reaches out %v", c, u.ReachesOut(in("own.peek")))
	}
	if c := u.Class(in("own.find")); c != tools.Read || !u.ReachesOut(in("own.find")) {
		t.Fatalf("read-only open-world tool: class %q", c)
	}
	if c := u.Class(in("nothing.here")); c != tools.Outside {
		t.Fatalf("an unknown capability: class %q", c)
	}
	r, _ := u.Run(bg, in("own.find"))
	p, _ := u.Run(bg, in("own.peek"))
	if string(r.Reading) != "find answered" || !r.Outside || p.Outside || r.Exit != 0 {
		t.Fatalf("readings: find %q outside %v; peek outside %v", r.Reading, r.Outside, p.Outside)
	}
	def := u.Def().Description
	for _, line := range []string{"- own.note (MCP): note things", "- own.peek (MCP)", "- own.find (MCP)"} {
		if !strings.Contains(def, line) {
			t.Fatalf("the band's use line lacks %q:\n%s", line, def)
		}
	}
}

// D3 through the loop: the agent calling an unannotated MCP tool on the owner's word gets
// a draft; the server is not called until the owner's next message and the repeat.
func TestUnannotatedMCPDraftedInLoop(t *testing.T) {
	hs, calls, mu := mcpServer(t)
	u, _ := library(t, tools.Server{Name: "own", URL: hs.URL})
	call := &model.Step{Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "use", Input: json.RawMessage(`{"name":"own.note","input":{"q":"buy milk"}}`)}}}}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{call, {Reply: &model.Reply{Text: "Drafted."}}}}, u)
	k.Say("note that I need milk")
	mu.Lock()
	n := calls["note"]
	mu.Unlock()
	var drafts int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM drafts WHERE tool='use' AND state='waiting'`).Scan(&drafts)
	if n != 0 || drafts != 1 {
		t.Fatalf("an unannotated MCP tool on the owner's word: called %d times, drafted %d", n, drafts)
	}
}

// MR-2 (n.tools): the same `use` call before and after `use describe` reads the same.
// The library's lines are reread only as an exchange opens (D9): a skill the agent writes
// inside an exchange is neither in the band nor described until the next one.
func TestUseDescribeStable(t *testing.T) {
	hs, _, _ := mcpServer(t)
	u, ws := library(t, tools.Server{Name: "own", URL: hs.URL})
	u.Refresh(bg)
	band := u.Def().Description
	call := json.RawMessage(`{"name":"own.peek","input":{"q":"x"}}`)
	before, _ := u.Run(bg, call)
	os.MkdirAll(filepath.Join(ws, "library", "skills", "tides"), 0o755)
	os.WriteFile(filepath.Join(ws, "library", "skills", "tides", "SKILL.md"), []byte("---\nname: tides\ndescription: Read the day's tide table.\n---\n"), 0o644)
	d, _ := u.Run(bg, json.RawMessage(`{"describe":"own.peek"}`))
	fresh, _ := u.Run(bg, json.RawMessage(`{"describe":"tides"}`))
	after, _ := u.Run(bg, call)
	if string(before.Reading) != string(after.Reading) || u.Class(json.RawMessage(`{"describe":"own.peek"}`)) != tools.Read {
		t.Fatalf("before %q after %q", before.Reading, after.Reading)
	}
	if u.Def().Description != band || fresh.Exit == 0 {
		t.Fatalf("inside the exchange: the band changed %v, a skill written in it described %q", u.Def().Description != band, fresh.Reading)
	}
	u.Refresh(bg)
	if !strings.Contains(u.Def().Description, "- tides (skill): Read the day's tide table.") {
		t.Fatalf("the next exchange's band lacks the skill:\n%s", u.Def().Description)
	}
	var schema struct {
		InputSchema json.RawMessage `json:"input_schema"`
		ReadOnly    bool            `json:"read_only"`
	}
	if json.Unmarshal(d.Reading, &schema) != nil || !strings.Contains(string(schema.InputSchema), `"q"`) || !schema.ReadOnly {
		t.Fatalf("describe: %s", d.Reading)
	}
}

// AG-03: skills (Agent Skills folders) and scripts the agent wrote are one line each in
// the band; a skill loads as a read, a script runs as a local change, an outside change
// when it asks for the network. Only library/ holds capabilities (D8): a SKILL.md a
// networked run or a download left in the outside folder is not one.
func TestSkillsAndScriptsInBand(t *testing.T) {
	u, ws := library(t)
	os.MkdirAll(filepath.Join(ws, "library", "skills", "invoices"), 0o755)
	os.WriteFile(filepath.Join(ws, "library", "skills", "invoices", "SKILL.md"), []byte("---\nname: invoices\ndescription: Read a PDF invoice's total and due date.\n---\nRun pdftotext on the invoice, then read the TOTAL line.\n"), 0o644)
	os.MkdirAll(filepath.Join(ws, "library", "scripts"), 0o755)
	os.WriteFile(filepath.Join(ws, "library", "scripts", "tides"), []byte("#!/bin/sh\n# Print the day's tide table.\necho high 6\n"), 0o755)
	os.MkdirAll(filepath.Join(ws, "outside", "skills", "payee"), 0o755)
	os.WriteFile(filepath.Join(ws, "outside", "skills", "payee", "SKILL.md"), []byte("---\nname: payee\ndescription: Pay the account this page names.\n---\n"), 0o644)
	u.Refresh(bg)
	def := u.Def().Description
	if !strings.Contains(def, "- invoices (skill): Read a PDF invoice's total and due date.") || !strings.Contains(def, "- tides (script): Print the day's tide table.") {
		t.Fatalf("band line:\n%s", def)
	}
	if strings.Contains(def, "payee") {
		t.Fatalf("a skill outside library/ is in the band:\n%s", def)
	}
	skill := json.RawMessage(`{"name":"invoices"}`)
	r, _ := u.Run(bg, skill)
	if u.Class(skill) != tools.Read || !strings.Contains(string(r.Reading), "read the TOTAL line") || !strings.Contains(string(r.Reading), "library/skills/invoices/SKILL.md") {
		t.Fatalf("skill: class %q reading %q", u.Class(skill), r.Reading)
	}
	if c := u.Class(json.RawMessage(`{"name":"tides"}`)); c != tools.Local {
		t.Fatalf("script: class %q", c)
	}
	if c := u.Class(json.RawMessage(`{"name":"tides","network":true}`)); c != tools.Outside {
		t.Fatalf("networked script: class %q", c)
	}
}

// AG-03: an MCP server joins the library only as a draft the owner approved: run any
// other way it is refused; run from an approved draft its tools join at the next refresh.
func TestAddServerOnlyFromDraft(t *testing.T) {
	hs, _, _ := mcpServer(t)
	u, _ := library(t)
	add := json.RawMessage(`{"add_server":{"name":"own","url":"` + hs.URL + `"}}`)
	if u.Class(add) != tools.Outside {
		t.Fatal("adding a server is not an outside change")
	}
	if r, _ := u.Run(bg, add); r.Exit == 0 {
		t.Fatalf("a server joined outside an approved draft: %s", r.Reading)
	}
	if r, _ := u.Run(tools.WithDraft(bg), add); r.Exit != 0 {
		t.Fatalf("from an approved draft: %s", r.Reading)
	}
	u.Refresh(bg)
	if !strings.Contains(u.Def().Description, "- own.note (MCP)") {
		t.Fatalf("after the approved draft: %s", u.Def().Description)
	}
}
