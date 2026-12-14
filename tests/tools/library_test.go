package tools_test

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plebian/server/tools"
)

var bg = context.Background()

// library is a runner serving the library of a temp workspace on a socket (reading the
// library runs no sandbox), and a `use` over it.
func library(t *testing.T) (*tools.Use, string) {
	ws := t.TempDir()
	return &tools.Use{Runner: tools.Client{Socket: runnerOn(t, ws)}, Secrets: secrets{}}, ws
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

// MR-2 (n.tools): the same `use` call before and after `use describe` reads the same.
// The library's lines are reread only as an exchange opens (D9): a skill the agent writes
// inside an exchange is neither in the band nor described until the next one.
func TestUseDescribeStable(t *testing.T) {
	u, ws := library(t)
	os.MkdirAll(filepath.Join(ws, "library", "skills", "invoices"), 0o755)
	os.WriteFile(filepath.Join(ws, "library", "skills", "invoices", "SKILL.md"), []byte("---\nname: invoices\ndescription: Read a PDF invoice's total.\n---\nRead the TOTAL line.\n"), 0o644)
	u.Refresh(bg)
	band := u.Def().Description
	call := json.RawMessage(`{"name":"invoices"}`)
	before, _ := u.Run(bg, call)
	os.MkdirAll(filepath.Join(ws, "library", "skills", "tides"), 0o755)
	os.WriteFile(filepath.Join(ws, "library", "skills", "tides", "SKILL.md"), []byte("---\nname: tides\ndescription: Read the day's tide table.\n---\n"), 0o644)
	d, _ := u.Run(bg, json.RawMessage(`{"describe":"invoices"}`))
	fresh, _ := u.Run(bg, json.RawMessage(`{"describe":"tides"}`))
	after, _ := u.Run(bg, call)
	if string(before.Reading) != string(after.Reading) || u.Class(json.RawMessage(`{"describe":"invoices"}`)) != tools.Read {
		t.Fatalf("before %q after %q", before.Reading, after.Reading)
	}
	if u.Def().Description != band || fresh.Exit == 0 {
		t.Fatalf("inside the exchange: the band changed %v, a skill written in it described %q", u.Def().Description != band, fresh.Reading)
	}
	u.Refresh(bg)
	if !strings.Contains(u.Def().Description, "- tides (skill): Read the day's tide table.") {
		t.Fatalf("the next exchange's band lacks the skill:\n%s", u.Def().Description)
	}
	var schema struct{ Kind, Description string }
	if json.Unmarshal(d.Reading, &schema) != nil || schema.Kind != "skill" || schema.Description != "Read a PDF invoice's total." {
		t.Fatalf("describe: %s", d.Reading)
	}
}

// AG-03, G298: skills (Agent Skills folders) and scripts the agent wrote are one line each
// in the band; a skill loads as a read, a script runs as a local change, with no network
// whatever the call asks; nothing else is in the library (no MCP server, none added).
// Only library/ holds capabilities (D8): a SKILL.md left in the outside folder is not one.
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
	if c := u.Class(json.RawMessage(`{"name":"tides","network":true}`)); c != tools.Local || u.ReachesOut(json.RawMessage(`{"name":"tides","network":true}`)) {
		t.Fatalf("a script asking for the network: class %q", c)
	}
	// What a script run by `use` sees when its call, its input and its own first line ask
	// for the network: its network namespace's interfaces, loopback alone.
	os.WriteFile(filepath.Join(ws, "library", "scripts", "interfaces"), []byte("#!/bin/sh\n# network: print the interfaces this script sees.\ncat /proc/net/dev\n"), 0o755)
	u.Refresh(bg)
	nr, err := u.Run(bg, json.RawMessage(`{"name":"interfaces","network":true,"input":{"network":true,"args":[]}}`))
	if err != nil || nr.Exit != 0 || nr.Outside || !strings.Contains(string(nr.Reading), "lo:") {
		t.Fatalf("a script asking for the network: %v exit %d outside %v: %s", err, nr.Exit, nr.Outside, nr.Reading)
	}
	for _, l := range strings.Split(string(nr.Reading), "\n") {
		if name, _, ok := strings.Cut(strings.TrimSpace(l), ":"); ok && !strings.Contains(name, "|") && name != "lo" {
			t.Fatalf("a script run by use asking for the network has interface %q:\n%s", name, nr.Reading)
		}
	}
	add := json.RawMessage(`{"add_server":{"name":"own","url":"https://mcp.example.com"}}`)
	if r, _ := u.Run(bg, add); r.Exit == 0 || strings.Contains(u.Def().Description, "(MCP)") || strings.Contains(u.Def().Description, "add_server") {
		t.Fatalf("an MCP server: %s\n%s", r.Reading, u.Def().Description)
	}
}
