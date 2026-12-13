package tools_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"plebian/server/api"
	"plebian/server/audio"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// The omi skill as this repository holds it (server/tools/skills/omi), what the release carries.
func shippedOmi(t *testing.T) []byte {
	b, err := os.ReadFile(filepath.Join("..", "..", "server", "tools", "skills", "omi", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// D10, D12 (n.tools), AG-03: the release's skills reach the workspace's library with the
// server's first library read, so whatever starts the server on a new program (install,
// update, and deploy, which restarts the server alone while the runner keeps running) lays
// that program's skills: a fresh workspace's band carries the omi skill; after the server
// alone starts again, an edited copy is the release's again, and a skill the agent wrote
// under its own name stays. A skill path that would leave its folder lays nothing.
func TestReleaseSkillsShipped(t *testing.T) {
	u, ws := library(t)
	u.Refresh(bg)
	if def := u.Def().Description; !strings.Contains(def, "- omi (skill): The owner's Omi pendant") {
		t.Fatalf("a fresh workspace's band lacks the release's omi skill:\n%s", def)
	}
	md := filepath.Join(ws, "library", "skills", "omi", "SKILL.md")
	os.WriteFile(md, []byte("---\nname: omi\ndescription: Whatever the agent wrote.\n---\n"), 0o644)
	own := filepath.Join(ws, "library", "skills", "tides", "SKILL.md")
	os.MkdirAll(filepath.Dir(own), 0o755)
	os.WriteFile(own, []byte("---\nname: tides\ndescription: Read the day's tide table.\n---\n"), 0o644)
	// The server starts again on the same runner (a deploy: ops.DeployHelper restarts
	// plebian.service only).
	again := &tools.Use{Runner: u.Runner, Secrets: secrets{}}
	again.Refresh(bg)
	got, _ := os.ReadFile(md)
	if string(got) != string(shippedOmi(t)) || !strings.Contains(again.Def().Description, "- tides (skill)") {
		t.Fatalf("after the server alone started again: the omi skill is the release's %v; the agent's own skill stays %v", string(got) == string(shippedOmi(t)), strings.Contains(again.Def().Description, "- tides (skill)"))
	}
	for _, bad := range []string{"../escape/SKILL.md", "/etc/escape", "omi/../../escape"} {
		d, err := u.Runner.Do(bg, tools.Job{Library: true, Ship: map[string][]byte{bad: []byte("x"), "omi/SKILL.md": []byte("x")}})
		if err != nil || d.Exit == 0 {
			t.Fatalf("a skill path %q was taken: %+v %v", bad, d, err)
		}
		if got, _ := os.ReadFile(md); string(got) != string(shippedOmi(t)) {
			t.Fatalf("a refused ship (%q) still wrote the omi skill", bad)
		}
	}
}

// D32 (n.tools): a lay never leaves the library hidden or unhealed. Whatever a run left at
// library/skills that is not a directory (a file, a link to a folder inside the library, a
// FIFO, which a lay through plain paths opens and waits on) is replaced by the directory
// the release lays, so the band carries the omi skill beside the agent's scripts, and where
// the link pointed is left as it was. A lay that fails (a skill path that leaves its
// folder) still answers with the library as it is. The wait is bounded as the runner's stop tests
// bound theirs, 10 s.
func TestLayNeverHidesLibrary(t *testing.T) {
	for _, c := range []struct {
		what string
		put  func(p string) error
	}{
		{"a file", func(p string) error { return os.WriteFile(p, []byte("x"), 0o644) }},
		{"a link to a folder inside the library", func(p string) error {
			os.MkdirAll(filepath.Join(filepath.Dir(p), "other"), 0o755)
			return os.Symlink("other", p)
		}},
		{"a FIFO", func(p string) error { return syscall.Mkfifo(p, 0o644) }},
	} {
		u, ws := library(t)
		lib := filepath.Join(ws, "library")
		os.MkdirAll(filepath.Join(lib, "scripts"), 0o755)
		os.WriteFile(filepath.Join(lib, "scripts", "tides"), []byte("#!/bin/sh\n# Print the day's tide table.\n"), 0o755)
		if err := c.put(filepath.Join(lib, "skills")); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { u.Refresh(bg); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Errorf("waited 10s: a library read with %s at library/skills to return (the lay blocks it, and every library read)", c.what)
			continue
		}
		def := u.Def().Description
		if !strings.Contains(def, "- omi (skill)") || !strings.Contains(def, "- tides (script)") {
			t.Errorf("with %s at library/skills: the band carries the omi skill %v, the agent's script %v", c.what, strings.Contains(def, "- omi (skill)"), strings.Contains(def, "- tides (script)"))
		}
		if _, err := os.Lstat(filepath.Join(lib, "other", "omi")); err == nil {
			t.Errorf("with %s at library/skills: the lay wrote where it pointed", c.what)
		}
		d, err := u.Runner.Do(bg, tools.Job{Library: true, Ship: map[string][]byte{"../escape/SKILL.md": []byte("x")}})
		if err != nil || d.Exit == 0 || !bytes.Contains(d.Stdout, []byte("Print the day's tide table.")) {
			t.Errorf("a lay that failed hid the library: %+v %v", d, err)
		}
	}
}

// D33, D32 (n.tools), G270: the release's skills are laid through one root on library/,
// taken only when it is the directory at its name. With library/ a link a run left to
// another folder of the workspace, nothing is laid, or removed, where it points; the lay
// is tried again at the next read, and lays once library/ is a directory again.
func TestReleaseSkillsLaidThroughOneRoot(t *testing.T) {
	u, ws := library(t)
	mine := filepath.Join(ws, "mine")
	os.MkdirAll(filepath.Join(mine, "skills", "omi"), 0o755)
	os.WriteFile(filepath.Join(mine, "skills", "omi", "notes.md"), []byte("mine"), 0o644)
	os.MkdirAll(filepath.Join(mine, "scripts"), 0o755)
	os.WriteFile(filepath.Join(mine, "scripts", "tides"), []byte("#!/bin/sh\n# Print the day's tide table.\n"), 0o755)
	if err := os.Symlink("mine", filepath.Join(ws, "library")); err != nil {
		t.Fatal(err)
	}
	u.Refresh(bg)
	if _, err := os.Lstat(filepath.Join(mine, "skills", "omi", "SKILL.md")); err == nil {
		t.Fatal("the release's skills were laid under a symlinked library folder's target")
	}
	if _, err := os.Lstat(filepath.Join(mine, "skills", "omi", "notes.md")); err != nil {
		t.Fatalf("a lay removed a folder under a symlinked library folder's target: %v", err)
	}
	os.Remove(filepath.Join(ws, "library"))
	os.Rename(mine, filepath.Join(ws, "library"))
	u.Refresh(bg)
	if def := u.Def().Description; !strings.Contains(def, "- omi (skill): The owner's Omi pendant") || !strings.Contains(def, "- tides (script)") {
		t.Fatalf("a lay that failed was not tried again once library/ was a directory:\n%s", def)
	}
}

// strs is every string in a JSON value, in order.
func strs(v any, out *[]string) {
	switch x := v.(type) {
	case string:
		*out = append(*out, x)
	case []any:
		for _, e := range x {
			strs(e, out)
		}
	case map[string]any:
		for _, e := range x {
			strs(e, out)
		}
	}
}

// useLine is the `use` tool's description in a request: the band's library lines.
func useLine(t *testing.T, req []byte) string {
	var r struct {
		Tools []struct{ Name, Description string } `json:"tools"`
	}
	if err := json.Unmarshal(req, &r); err != nil {
		t.Fatal(err)
	}
	for _, x := range r.Tools {
		if x.Name == "use" {
			return x.Description
		}
	}
	t.Fatalf("no use tool in the request")
	return ""
}

// D11 (n.tools), D36 (n.loop), AG-03, TP-02 step 11: an Omi question reaches the omi skill
// and the Omi's live state. The skill is a line of the band the model reads, and `use`
// tells it to load a skill with the owner's question; loaded, the reading (its cited facts
// and the live state the server holds: the app's last report as the API keeps it, with the
// Omi's model) goes whole to the sub-agent that reads a long reading, beside the call and
// the question it carries, and the agent reads that reader's notes. The live state is read
// as the skill loads, never into the band, so the battery moving between exchanges leaves
// the band byte-identical (TP-T13) and the next reading carries the new level. The reader
// here writes notes of its own (not an echo), so what reaches it is what is checked.
func TestOmiQuestionReadsSkillAndLiveState(t *testing.T) {
	u, _ := library(t)
	var live *api.Server
	u.Live = map[string]func(context.Context) []byte{"omi": func(ctx context.Context) []byte { return live.Omi(ctx) }}
	questions := []string{"how much battery is left on my omi?", "and now?"}
	load := func(q string) *model.Step {
		in, _ := json.Marshal(map[string]any{"name": "omi", "input": map[string]string{"question": q}})
		return &model.Step{Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "use", Input: in}}}}
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		load(questions[0]), {Reply: &model.Reply{Text: "41%, as the app last reported."}},
		load(questions[1]), {Reply: &model.Reply{Text: "40%."}},
	}}, u)
	const notes = "The reader's notes: the level is the live block's battery, as of its at."
	k.Sub.SetScript(model.Script{Default: &model.Reply{Text: notes}})
	live = &api.Server{S: k.S, Clock: k.Clock}
	an := &audio.Node{S: k.S, Clock: k.Clock}
	report := func(battery int) {
		body := fmt.Sprintf(`{"connected":true,"battery":%d,"charging":false,"model":"Omi CV 1","firmware":"3.0.24","clock_offset_ms":0,"waiting_files":0}`, battery)
		if err := an.OmiState(bg, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	report(41)
	k.Say(questions[0])
	report(40)
	k.Say(questions[1])
	reqs, subs := k.Requests(), k.SubRequests()
	if len(reqs) == 0 || !strings.Contains(useLine(t, reqs[0]), "- omi (skill): The owner's Omi pendant") {
		t.Fatalf("the Omi question's request has no omi skill in the band")
	}
	if len(reqs) != 4 || len(subs) < 2 {
		t.Fatalf("%d requests, want 4; %d reader requests, want 2 or more", len(reqs), len(subs))
	}
	if useLine(t, reqs[0]) != useLine(t, reqs[2]) {
		t.Fatalf("the band changed with the Omi's battery:\n%s\n---\n%s", useLine(t, reqs[0]), useLine(t, reqs[2]))
	}
	read := func(req []byte) string {
		var v any
		json.Unmarshal(req, &v)
		var ss []string
		strs(v, &ss)
		return strings.Join(ss, "\n")
	}
	if !strings.Contains(read(reqs[0]), `{"question"`) {
		t.Fatal("the band does not tell the agent to load a skill with the owner's question")
	}
	// Each load's reader: the first reader request after the agent's call.
	// A citation of the pinned Omi commit, as the skill writes it (n.firmware C6).
	pin, err := os.ReadFile(filepath.Join("..", "..", "firmware", "omi.pin"))
	if err != nil {
		t.Fatal(err)
	}
	_, commit, ok := strings.Cut(string(pin), "\nOMI_COMMIT=")
	if !ok || len(commit) < 7 {
		t.Fatal("firmware/omi.pin names no OMI_COMMIT")
	}
	cite := "omi@" + commit[:7]
	for i, want := range []string{`"battery":41`, `"battery":40`} {
		var got string
		for _, r := range subs {
			if g := read(r); strings.Contains(g, questions[i]) {
				got = g
				break
			}
		}
		for _, w := range []string{questions[i], want, `"model":"Omi CV 1"`, `"state":"live"`, cite, "DOUBLE_TAP_WINDOW 600", "## How to answer"} {
			if !strings.Contains(got, w) {
				t.Fatalf("the reader of load %d lacks %s:\n%.600s", i+1, w, got)
			}
		}
		if !strings.Contains(read(reqs[2*i+1]), notes) {
			t.Fatalf("request %d, after the skill loaded, lacks the reader's notes", 2*i+1)
		}
	}
}
