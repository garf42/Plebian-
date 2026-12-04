package tools

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"plebian/server/models"
)

// The capability library (AG-03, D11): skills are folders in the Agent Skills format
// (SKILL.md and its scripts) under the workspace's library/skills; scripts the agent
// wrote are executables under library/scripts; MCP servers are the ones the owner added,
// each only as a draft the owner approved. Each capability is one line in `use`'s
// description, so the band stays small however many there are; `use describe` returns a
// capability's full schema.

// LibraryDir is the library's place in the workspace (the agent writes skills and
// scripts there with `run`, a local change).
const LibraryDir = "library"

// shipped holds the skills the release carries (server/tools/skills/<name>/SKILL.md and the
// files beside it).
//
//go:embed skills
var shipped embed.FS

// Shipped is the release's skills, by path under library/skills: the server's own copy,
// which it hands the runner with its first library read (Use.Refresh), so install, update
// and deploy, each of which starts the server on the program it laid down, leave the
// library holding that program's skills.
func Shipped() map[string][]byte {
	out := map[string][]byte{}
	fs.WalkDir(shipped, "skills", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out[strings.TrimPrefix(p, "skills/")], _ = shipped.ReadFile(p)
		}
		return err
	})
	return out
}

// ship lays skills (paths under library/skills) into a workspace's library, each replacing
// the folder of its name; a skill the agent wrote under another name stays. A path that
// would leave its folder is refused before anything is written.
// shortcut: a skill a later release no longer carries stays in the library; mark the
// shipped folders when a release first drops one.
func ship(workspace string, files map[string][]byte) error {
	root := filepath.Join(workspace, LibraryDir, "skills")
	folders := map[string]bool{}
	for n := range files {
		rel := filepath.Clean(filepath.FromSlash(n))
		dir, _, ok := strings.Cut(rel, string(filepath.Separator))
		if !ok || filepath.IsAbs(rel) || dir == ".." || !Within(filepath.Join(root, dir), filepath.Join(root, rel)) {
			return fmt.Errorf("refused skill path %q", n)
		}
		folders[dir] = true
	}
	for dir := range folders {
		if err := os.RemoveAll(filepath.Join(root, dir)); err != nil {
			return err
		}
	}
	for n, b := range files {
		p := filepath.Join(root, filepath.Clean(filepath.FromSlash(n)))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Skill is one Agent Skills folder: its frontmatter's name and description, and its
// SKILL.md and the files beside it.
type Skill struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Body        string   `json:"body"`
	Files       []string `json:"files"`
}

// Script is one executable the agent wrote; its description is its first comment line.
type Script struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Catalog is what the runner reads out of the library.
type Catalog struct {
	Skills  []Skill  `json:"skills"`
	Scripts []Script `json:"scripts"`
}

// ReadLibrary reads the library under a workspace (the runner does this, as the tools
// user who owns the workspace). The library holds directories and regular files only, and
// it is read through os.Root on the library folder: a symlink a run left there (out of the
// folder, into the outside folder, or within it), a FIFO or anything else that is not a
// regular file or a directory is skipped, never opened or waited on, and the rest is
// listed. The folder itself is read only when it is the directory at its name, not a
// symlink a run put there.
func ReadLibrary(workspace string) Catalog {
	var c Catalog
	p := filepath.Join(workspace, LibraryDir)
	root, err := os.OpenRoot(p)
	if err != nil {
		return c
	}
	defer root.Close()
	if at, err := os.Lstat(p); err != nil || !sameDir(root, at) {
		return c
	}
	skills, _ := readDir(root, "skills")
	for _, d := range skills {
		if !d.IsDir() {
			continue
		}
		dir := path.Join("skills", d.Name())
		f, err := openRegular(root, path.Join(dir, "SKILL.md"))
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(f, MaxOutput))
		f.Close()
		s := Skill{Name: d.Name(), Body: string(b)}
		meta, _ := frontmatter(string(b))
		if meta["name"] != "" {
			s.Name = meta["name"]
		}
		s.Description = meta["description"]
		s.Files = regularFiles(root, dir)
		c.Skills = append(c.Skills, s)
	}
	scripts, _ := readDir(root, "scripts")
	for _, d := range scripts {
		fi, err := d.Info()
		if err != nil || !fi.Mode().IsRegular() || fi.Mode()&0o111 == 0 {
			continue
		}
		s := Script{Name: d.Name()}
		if f, err := openRegular(root, path.Join("scripts", d.Name())); err == nil {
			sc := bufio.NewScanner(f)
			for i := 0; i < 5 && sc.Scan(); i++ {
				if ln := sc.Text(); strings.HasPrefix(ln, "# ") {
					s.Description = strings.TrimSpace(ln[2:])
					break
				}
			}
			f.Close()
		}
		c.Scripts = append(c.Scripts, s)
	}
	return c
}

// readDir lists a library directory, sorted by name, opening it only as a directory
// (O_DIRECTORY, without blocking), so a FIFO or a symlink a run left at its name is refused
// at once rather than opened and waited on.
func readDir(root *os.Root, name string) ([]fs.DirEntry, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	ds, err := f.ReadDir(-1)
	sort.Slice(ds, func(i, j int) bool { return ds[i].Name() < ds[j].Name() })
	return ds, err
}

// regularFiles lists the regular files under a skill's folder, as paths under the
// workspace, descending only into directories (readDir).
func regularFiles(root *os.Root, dir string) []string {
	var out []string
	ds, _ := readDir(root, dir)
	for _, d := range ds {
		p := path.Join(dir, d.Name())
		switch {
		case d.Type().IsRegular():
			out = append(out, path.Join(LibraryDir, p))
		case d.IsDir():
			out = append(out, regularFiles(root, p)...)
		}
	}
	return out
}

// openRegular opens a library file to read only when it is a regular file at its name: it
// is opened without blocking (O_NONBLOCK: a FIFO a run left is not waited on) and the open
// file must be the regular file an Lstat of the name saw, so a symlink, a FIFO, a device,
// or a name swapped between the two, is refused. Reads go to the returned file, the one
// checked.
func openRegular(root *os.Root, name string) (*os.File, error) {
	at, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !at.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file (%v)", name, at.Mode().Type())
	}
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() || !os.SameFile(st, at) {
		f.Close()
		return nil, fmt.Errorf("%s: not the regular file at its name", name)
	}
	return f, nil
}

// sameDir reports whether the directory a root opened is the one at (an Lstat of its
// name) names: not a symlink there, nor a directory swapped in after the root was opened.
func sameDir(root *os.Root, at os.FileInfo) bool {
	opened, err := root.Stat(".")
	return err == nil && os.SameFile(opened, at)
}

// frontmatter reads the YAML frontmatter's top-level scalar keys (name, description) the
// Agent Skills format puts between --- lines at the top of SKILL.md.
func frontmatter(md string) (map[string]string, string) {
	out := map[string]string{}
	if !strings.HasPrefix(md, "---\n") {
		return out, md
	}
	end := strings.Index(md[4:], "\n---")
	if end < 0 {
		return out, md
	}
	for _, ln := range strings.Split(md[4:4+end], "\n") {
		k, v, ok := strings.Cut(ln, ":")
		if ok && !strings.HasPrefix(ln, " ") {
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return out, md[4+end+4:]
}

// Server is one MCP server the owner added: its streamable HTTP endpoint, and the name
// of a secret the harness sends as its bearer token, if it needs one.
type Server struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Secret string `json:"secret,omitempty"`
}

// mcpTool is one tool of an owner-added server, as its server listed it.
type mcpTool struct {
	server      Server
	name        string
	description string
	schema      json.RawMessage
	readOnly    bool
	openWorld   bool
}

// Use is `use`: it loads a skill, calls an owner-added MCP tool, or runs a library script
// by name, and adds an MCP server to the library when the owner approved that draft.
type Use struct {
	Runner  Client
	Secrets Secrets
	HTTP    *http.Client
	// Servers lists the MCP servers the owner added; Add records one.
	Servers func(ctx context.Context) []Server
	Add     func(ctx context.Context, s Server) error
	// Live gives, by skill name, what the server holds that the skill reads with its body
	// (the omi skill: the Omi's live state). It is read as the skill loads, into the
	// reading, never into the band, which stays the same while the state changes.
	Live map[string]func(ctx context.Context) []byte

	mu      sync.Mutex
	catalog Catalog
	tools   map[string]mcpTool // "<server>.<tool>"
	laid    bool               // a library read has carried the release's skills (Shipped)
}

type useIn struct {
	Name      string          `json:"name"`
	Describe  string          `json:"describe"`
	Input     json.RawMessage `json:"input"`
	Network   bool            `json:"network"`
	AddServer *Server         `json:"add_server"`
}

func (u *Use) parse(in json.RawMessage) (useIn, error) {
	var x useIn
	err := json.Unmarshal(in, &x)
	return x, err
}

// Refresh reads the library and the owner's servers' tool lists; the loop calls it as an
// exchange opens, so the band never changes inside one (TP-04). Until a read has carried
// them, each read hands the runner the release's skills to lay first (Shipped).
func (u *Use) Refresh(ctx context.Context) {
	var c Catalog
	u.mu.Lock()
	j := Job{Library: true}
	if !u.laid {
		j.Ship = Shipped()
	}
	u.mu.Unlock()
	if d, err := u.Runner.Do(ctx, j); err == nil && d.Exit == 0 {
		json.Unmarshal(d.Stdout, &c)
		u.mu.Lock()
		u.laid = true
		u.mu.Unlock()
	}
	ts := map[string]mcpTool{}
	if u.Servers != nil {
		for _, s := range u.Servers(ctx) {
			list, err := u.list(ctx, s)
			if err != nil {
				continue // an unreachable server's tools are not offered until it answers
			}
			for _, t := range list {
				ts[s.Name+"."+t.name] = t
			}
		}
	}
	u.mu.Lock()
	u.catalog, u.tools = c, ts
	u.mu.Unlock()
}

func (u *Use) session(ctx context.Context, s Server) (*mcp.ClientSession, error) {
	hc := u.HTTP
	if hc == nil {
		hc = HTTPClient()
	}
	if s.Secret != "" {
		v := u.Secrets.Get(s.Secret)
		if v == "" {
			return nil, fmt.Errorf("no secret named %s", s.Secret)
		}
		hc = &http.Client{Timeout: hc.Timeout, Transport: bearer{v, hc.Transport}}
	}
	return ConnectMCP(ctx, &mcp.StreamableClientTransport{Endpoint: s.URL, HTTPClient: hc, DisableStandaloneSSE: true})
}

// ConnectMCP is Plebian's one MCP client, for the owner's servers and the browser's
// Playwright MCP alike. It asks for 2026-07-28 and, as that revision's backward
// compatibility directs, falls back to the initialize handshake for a server of the
// handshake era (2025-11-25, which Playwright MCP 0.0.86 speaks); both work (L0006).
func ConnectMCP(ctx context.Context, t mcp.Transport) (*mcp.ClientSession, error) {
	return mcp.NewClient(&mcp.Implementation{Name: "plebian", Version: "1"}, nil).Connect(ctx, t, nil)
}

type bearer struct {
	token string
	next  http.RoundTripper
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	if b.next == nil {
		return Transport.RoundTrip(r)
	}
	return b.next.RoundTrip(r)
}

// list reads a server's tools with their annotations. A tool is a read only when its
// server marks it read-only; it stays inside the machine's world only when marked closed
// (MCP's defaults: readOnlyHint false, openWorldHint true).
func (u *Use) list(ctx context.Context, s Server) ([]mcpTool, error) {
	ss, err := u.session(ctx, s)
	if err != nil {
		return nil, err
	}
	defer ss.Close()
	var out []mcpTool
	for t, err := range ss.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		schema, _ := json.Marshal(t.InputSchema)
		m := mcpTool{server: s, name: t.Name, description: t.Description, schema: schema, openWorld: true}
		if a := t.Annotations; a != nil {
			m.readOnly = a.ReadOnlyHint
			if a.OpenWorldHint != nil {
				m.openWorld = *a.OpenWorldHint
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// Def is one line per capability, in name order, under `use`'s own line.
func (u *Use) Def() models.Tool {
	u.mu.Lock()
	defer u.mu.Unlock()
	var lines []string
	for _, s := range u.catalog.Skills {
		lines = append(lines, fmt.Sprintf("- %s (skill): %s", s.Name, s.Description))
	}
	for _, s := range u.catalog.Scripts {
		lines = append(lines, fmt.Sprintf("- %s (script): %s", s.Name, s.Description))
	}
	for n, t := range u.tools {
		lines = append(lines, fmt.Sprintf("- %s (MCP): %s", n, firstLine(t.description)))
	}
	sort.Strings(lines)
	desc := `Load a skill, call an owner-added MCP tool, or run a library script by name ({"name", "input"}); {"describe": name} returns its full schema; {"add_server": {"name", "url", "secret"}} asks for an MCP server to join the library.`
	if len(lines) > 0 {
		desc += "\nThe library:\n" + strings.Join(lines, "\n")
	}
	return models.Tool{Name: "use", Description: desc, Schema: Schema(nil, map[string][2]string{
		"name":       {"string", "the capability"},
		"input":      {"object", "the MCP tool's arguments; {\"args\": [...]} for a script; {\"question\": \"...\"} for a skill: the owner's question, in their words, that it is loaded for"},
		"network":    {"boolean", "a script needs the network"},
		"describe":   {"string", "a capability whose full schema to return"},
		"add_server": {"object", "an MCP server to add: {\"name\", \"url\", \"secret\"}"},
	})}
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return l
}

func (u *Use) find(name string) (skill *Skill, script *Script, tool *mcpTool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for i := range u.catalog.Skills {
		if u.catalog.Skills[i].Name == name {
			s := u.catalog.Skills[i]
			return &s, nil, nil
		}
	}
	for i := range u.catalog.Scripts {
		if u.catalog.Scripts[i].Name == name {
			s := u.catalog.Scripts[i]
			return nil, &s, nil
		}
	}
	if t, ok := u.tools[name]; ok {
		return nil, nil, &t
	}
	return nil, nil, nil
}

// Class is the target's: a skill loads as a read; a script runs as `run` does (a local
// change, an outside change with the network); an MCP tool is a read only when its owner-
// added server marks it read-only; adding a server, or anything unknown, is an outside
// change.
func (u *Use) Class(in json.RawMessage) Class {
	x, err := u.parse(in)
	switch {
	case err != nil || x.AddServer != nil:
		return Outside
	case x.Describe != "":
		return Read
	}
	sk, sc, t := u.find(x.Name)
	switch {
	case sk != nil:
		return Read
	case sc != nil && x.Network:
		return Outside
	case sc != nil:
		return Local
	case t != nil && t.readOnly:
		return Read
	}
	return Outside
}

// ReachesOut is an open-world MCP tool, a networked script or a server being added.
func (u *Use) ReachesOut(in json.RawMessage) bool {
	x, err := u.parse(in)
	if err != nil || x.AddServer != nil {
		return true
	}
	if x.Describe != "" {
		return false
	}
	sk, sc, t := u.find(x.Name)
	switch {
	case sk != nil:
		return false
	case sc != nil:
		return x.Network
	case t != nil:
		return t.openWorld
	}
	return true
}

func (u *Use) Run(ctx context.Context, in json.RawMessage) (Result, error) {
	x, err := u.parse(in)
	if err != nil {
		return Result{Reading: []byte("bad input: " + err.Error()), Exit: 2}, nil
	}
	if x.AddServer != nil {
		return u.addServer(ctx, *x.AddServer)
	}
	if x.Describe != "" {
		return u.describe(x.Describe)
	}
	sk, sc, t := u.find(x.Name)
	switch {
	case sk != nil:
		out := sk.Body + "\nfiles:\n" + strings.Join(sk.Files, "\n")
		if live := u.Live[sk.Name]; live != nil {
			out += "\nlive:\n" + string(live(ctx))
		}
		return Result{Reading: []byte(out)}, nil
	case sc != nil:
		var a struct {
			Args []string `json:"args"`
		}
		if len(x.Input) > 0 {
			json.Unmarshal(x.Input, &a)
		}
		cmd := shellQuote(filepath.Join(LibraryDir, "scripts", sc.Name))
		for _, arg := range a.Args {
			cmd += " " + shellQuote(arg)
		}
		d, err := u.Runner.Do(ctx, Job{Command: cmd, Write: true, Network: x.Network})
		if errors.Is(err, ErrBrowserOpen) {
			return Result{Reading: []byte(err.Error()), Exit: 1}, nil
		}
		if err != nil {
			return Result{}, err
		}
		out := append(append(d.Stdout, d.Stderr...), d.Error...)
		return Result{Reading: Scrub(out, u.Secrets.Values()), Exit: d.Exit, Outside: x.Network}, nil
	case t != nil:
		return u.call(ctx, *t, x.Input)
	}
	return Result{Reading: []byte("nothing in the library is named " + x.Name), Exit: 127}, nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// describe returns a capability's full schema; it reads only the snapshot, so a call
// before and after it reads the same (n.tools MR-2).
func (u *Use) describe(name string) (Result, error) {
	sk, sc, t := u.find(name)
	var v any
	switch {
	case sk != nil:
		v = map[string]any{"name": sk.Name, "kind": "skill", "description": sk.Description, "files": sk.Files, "call": map[string]any{"name": sk.Name}}
	case sc != nil:
		v = map[string]any{"name": sc.Name, "kind": "script", "description": sc.Description, "call": map[string]any{"name": sc.Name, "input": map[string]any{"args": []string{"..."}}, "network": "only when it needs it"}}
	case t != nil:
		v = map[string]any{"name": name, "kind": "mcp", "description": t.description, "input_schema": t.schema, "read_only": t.readOnly, "open_world": t.openWorld}
	default:
		return Result{Reading: []byte("nothing in the library is named " + name), Exit: 127}, nil
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	return Result{Reading: b}, nil
}

func (u *Use) call(ctx context.Context, t mcpTool, input json.RawMessage) (Result, error) {
	ss, err := u.session(ctx, t.server)
	if err != nil {
		return Result{Reading: Scrub([]byte(err.Error()), u.Secrets.Values()), Exit: 1, Outside: t.openWorld}, nil
	}
	defer ss.Close()
	var args map[string]any
	if len(input) > 0 {
		json.Unmarshal(input, &args)
	}
	res, err := ss.CallTool(ctx, &mcp.CallToolParams{Name: t.name, Arguments: args})
	if err != nil {
		return Result{Reading: Scrub([]byte(err.Error()), u.Secrets.Values()), Exit: 1, Outside: t.openWorld}, nil
	}
	var b strings.Builder
	for _, c := range res.Content {
		switch c := c.(type) {
		case *mcp.TextContent:
			b.WriteString(c.Text)
		default:
			j, _ := json.Marshal(c)
			b.Write(j)
		}
	}
	if res.StructuredContent != nil && b.Len() == 0 {
		j, _ := json.Marshal(res.StructuredContent)
		b.Write(j)
	}
	exit := 0
	if res.IsError {
		exit = 1
	}
	return Result{Reading: Scrub([]byte(b.String()), u.Secrets.Values()), Exit: exit, Outside: t.openWorld}, nil
}

// addServer joins an MCP server to the library. It runs only as a draft the owner
// approved (never on standing, never undrafted): only the harness adds servers.
func (u *Use) addServer(ctx context.Context, s Server) (Result, error) {
	if !FromDraft(ctx) {
		return Result{Reading: []byte("an MCP server joins the library only as a draft the owner approved"), Exit: 1}, nil
	}
	if s.Name == "" || strings.ContainsAny(s.Name, ". \n") || !(strings.HasPrefix(s.URL, "https://") || strings.HasPrefix(s.URL, "http://")) {
		return Result{Reading: []byte("a server needs a name (no dots or spaces) and an http(s) URL"), Exit: 2}, nil
	}
	ts, err := u.list(ctx, s)
	if err != nil {
		return Result{Reading: Scrub([]byte("the server did not answer: "+err.Error()), u.Secrets.Values()), Exit: 1}, nil
	}
	if u.Add == nil {
		return Result{}, errors.New("no place to record servers")
	}
	if err := u.Add(ctx, s); err != nil {
		return Result{}, err
	}
	names := make([]string, 0, len(ts))
	for _, t := range ts {
		names = append(names, s.Name+"."+t.name)
	}
	return Result{Reading: []byte(fmt.Sprintf("added %s with %d tools (in the band from the next exchange): %s", s.Name, len(ts), strings.Join(names, ", ")))}, nil
}

type draftKey struct{}

// WithDraft marks a context as running a draft the owner approved (the loop's runDraft).
func WithDraft(ctx context.Context) context.Context { return context.WithValue(ctx, draftKey{}, true) }

// FromDraft reports a run of a draft the owner approved.
func FromDraft(ctx context.Context) bool { v, _ := ctx.Value(draftKey{}).(bool); return v }

// Refresher is a tool whose line is read from the machine between exchanges.
type Refresher interface{ Refresh(ctx context.Context) }

// Refresh rereads every tool whose line comes from the machine (the library).
func (r *Registry) Refresh(ctx context.Context) {
	for _, t := range r.tools {
		if f, ok := t.(Refresher); ok {
			f.Refresh(ctx)
		}
	}
}
