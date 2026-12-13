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
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"

	"plebian/server/models"
)

// The capability library (AG-03, D11): skills are folders in the Agent Skills format
// (SKILL.md and its scripts) under the workspace's library/skills; scripts the agent
// wrote are executables under library/scripts. Each capability is one line in `use`'s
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
// would leave its folder is refused before anything is written. Every write goes through
// one root on library/ taken only when it is the directory at its name (openDir), so a
// library folder that is a symlink a run left gets nothing, nor anything laid where it
// points; the first lay on a fresh workspace makes library/ and library/skills. Whatever
// else is at library/skills or at a shipped folder's name (a file, a link, a FIFO) is
// replaced by the directory laid there: nothing the agent wrote lives inside it. Every
// open below library/ is one name relative to a directory checked as the read checks it.
// shortcut: a skill a later release no longer carries stays in the library; mark the
// shipped folders when a release first drops one.
func ship(workspace string, files map[string][]byte) error {
	if len(files) == 0 {
		return nil
	}
	root := filepath.Join(workspace, LibraryDir, "skills")
	laid := map[string][]byte{}
	folders := map[string]bool{}
	for n, b := range files {
		rel := filepath.Clean(filepath.FromSlash(n))
		dir, _, ok := strings.Cut(rel, string(filepath.Separator))
		if !ok || filepath.IsAbs(rel) || dir == ".." || !Within(filepath.Join(root, dir), filepath.Join(root, rel)) {
			return fmt.Errorf("refused skill path %q", n)
		}
		folders[dir] = true
		laid[rel] = b
	}
	ws, err := os.OpenRoot(workspace)
	if err != nil {
		return err
	}
	defer ws.Close()
	if err := ws.Mkdir(LibraryDir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	lib, err := openDir(ws, LibraryDir)
	if err != nil {
		return err
	}
	defer lib.Close()
	skills, err := dirAt(lib, "skills")
	if err != nil {
		return err
	}
	defer skills.Close()
	for dir := range folders {
		if err := skills.RemoveAll(dir); err != nil {
			return err
		}
	}
	for rel, b := range laid {
		if err := layFile(skills, strings.Split(rel, string(filepath.Separator)), b); err != nil {
			return err
		}
	}
	return nil
}

// layFile writes one file of a shipped skill a name at a time: each folder on its path is
// the directory dirAt takes there, and the file is created new (O_CREATE|O_EXCL, which
// os.Root never resolves through a link and which fails on a FIFO rather than opening it),
// so nothing a run swaps in on the path between the lay's removal and its write takes the
// bytes; a name taken meanwhile fails the lay, which the next read tries again.
func layFile(dir *os.Root, names []string, b []byte) error {
	if len(names) > 1 {
		sub, err := dirAt(dir, names[0])
		if err != nil {
			return err
		}
		defer sub.Close()
		return layFile(sub, names[1:], b)
	}
	f, err := dir.OpenFile(names[0], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// dirAt is the directory at a name under a root, as openDir takes it: made there when
// nothing is, and replacing whatever else is there (a file, a link, a FIFO; removing a link
// leaves where it points as it was).
func dirAt(parent *os.Root, name string) (*os.Root, error) {
	if at, err := parent.Lstat(name); err == nil && !at.IsDir() {
		if err := parent.Remove(name); err != nil {
			return nil, err
		}
	}
	if err := parent.Mkdir(name, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	return openDir(parent, name)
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
// every open is one name relative to a directory already checked: a directory through
// openDir, a file through openRegular. So a symlink a run left anywhere in it (at library/,
// skills, scripts, a skill's folder or a folder inside one, a skill's SKILL.md or a
// script), there when it is listed or swapped in before the open, out of the folder or
// within it, is never followed; a FIFO or anything else that is not a regular file or a
// directory is skipped, never opened to read or waited on; and the rest is listed.
func ReadLibrary(workspace string) Catalog {
	var c Catalog
	ws, err := os.OpenRoot(workspace)
	if err != nil {
		return c
	}
	defer ws.Close()
	lib, err := openDir(ws, LibraryDir)
	if err != nil {
		return c
	}
	defer lib.Close()
	if skills, err := openDir(lib, "skills"); err == nil {
		for _, d := range list(skills) {
			if !d.IsDir() {
				continue
			}
			if s, err := readSkill(skills, d.Name()); err == nil {
				c.Skills = append(c.Skills, s)
			}
		}
		skills.Close()
	}
	scripts, err := openDir(lib, "scripts")
	if err != nil {
		return c
	}
	defer scripts.Close()
	for _, d := range list(scripts) {
		fi, err := scripts.Lstat(d.Name())
		if err != nil || !fi.Mode().IsRegular() || fi.Mode()&0o111 == 0 {
			continue
		}
		s := Script{Name: d.Name()}
		if f, err := openRegular(scripts, d.Name()); err == nil {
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

// readSkill reads the skill whose folder a listing of library/skills named: the folder is
// opened once (openDir), and its SKILL.md and files are read relative to it, so a folder
// swapped for a link after the listing is refused, not read as another skill's.
func readSkill(skills *os.Root, name string) (Skill, error) {
	dir, err := openDir(skills, name)
	if err != nil {
		return Skill{}, err
	}
	defer dir.Close()
	f, err := openRegular(dir, "SKILL.md")
	if err != nil {
		return Skill{}, err
	}
	b, _ := io.ReadAll(io.LimitReader(f, MaxOutput))
	f.Close()
	s := Skill{Name: name, Body: string(b)}
	meta, _ := frontmatter(string(b))
	if meta["name"] != "" {
		s.Name = meta["name"]
	}
	s.Description = meta["description"]
	s.Files = regularFiles(dir, path.Join(LibraryDir, "skills", name))
	return s, nil
}

// list is a checked directory's entries, sorted by name.
func list(dir *os.Root) []fs.DirEntry {
	f, err := dir.Open(".")
	if err != nil {
		return nil
	}
	defer f.Close()
	ds, _ := f.ReadDir(-1)
	sort.Slice(ds, func(i, j int) bool { return ds[i].Name() < ds[j].Name() })
	return ds
}

// regularFiles lists the regular files under a skill's folder, as paths under the
// workspace (at is the folder's), descending only into directories (openDir).
func regularFiles(dir *os.Root, at string) []string {
	var out []string
	for _, d := range list(dir) {
		switch {
		case d.Type().IsRegular():
			out = append(out, path.Join(at, d.Name()))
		case d.IsDir():
			if sub, err := openDir(dir, d.Name()); err == nil {
				out = append(out, regularFiles(sub, path.Join(at, d.Name()))...)
				sub.Close()
			}
		}
	}
	return out
}

// oneName reports a single path component: what openDir and openRegular take, so no open
// in the library resolves a path through a name it did not check.
func oneName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.Contains(name, "/")
}

// openDir opens one name under a checked directory as a root of its own, only when it is
// the directory at that name: an Lstat of the name through its parent sees a directory;
// it is opened only as a directory ("<name>/.": os.Root opens a path's inner names with
// O_DIRECTORY, so a FIFO swapped in fails at once rather than being waited on); and the
// directory opened is the one the Lstat saw (sameDir), so a link there, followed by
// os.Root while it stays inside the root, is refused. The caller closes it.
func openDir(parent *os.Root, name string) (*os.Root, error) {
	if !oneName(name) {
		return nil, fmt.Errorf("%q: not one name", name)
	}
	at, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !at.IsDir() {
		return nil, fmt.Errorf("%s: not a directory (%v)", name, at.Mode().Type())
	}
	r, err := parent.OpenRoot(name + "/.")
	if err != nil {
		return nil, err
	}
	if !sameDir(r, at) {
		r.Close()
		return nil, fmt.Errorf("%s: not the directory at its name", name)
	}
	return r, nil
}

// openRegular opens one name under a checked directory to read only when it is a regular
// file at that name: it is opened without blocking (O_NONBLOCK: a FIFO a run left is not
// waited on) and the open file must be the regular file an Lstat of the name saw, so a
// symlink, a FIFO, a device, or a name swapped between the two, is refused. Reads go to
// the returned file, the one checked.
func openRegular(dir *os.Root, name string) (*os.File, error) {
	if !oneName(name) {
		return nil, fmt.Errorf("%q: not one name", name)
	}
	at, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !at.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file (%v)", name, at.Mode().Type())
	}
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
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

// Use is `use`: it loads a skill or runs a library script by name. A script runs as `run`
// does: in the workspace, with no network (G298).
type Use struct {
	Runner  Client
	Secrets Secrets
	// Live gives, by skill name, what the server holds that the skill reads with its body
	// (the omi skill: the Omi's live state). It is read as the skill loads, into the
	// reading, never into the band, which stays the same while the state changes.
	Live map[string]func(ctx context.Context) []byte

	mu      sync.Mutex
	catalog Catalog
	laid    bool // a library read has carried the release's skills (Shipped)
}

type useIn struct {
	Name     string          `json:"name"`
	Describe string          `json:"describe"`
	Input    json.RawMessage `json:"input"`
}

func (u *Use) parse(in json.RawMessage) (useIn, error) {
	var x useIn
	err := json.Unmarshal(in, &x)
	return x, err
}

// Refresh reads the library; the loop calls it as an exchange opens, so the band never changes inside one (TP-04). Until a read has laid
// them (the runner answers a lay that failed with exit 1 and the library as it is), each
// read hands the runner the release's skills to lay first (Shipped).
func (u *Use) Refresh(ctx context.Context) {
	var c Catalog
	u.mu.Lock()
	j := Job{Library: true}
	if !u.laid {
		j.Ship = Shipped()
	}
	u.mu.Unlock()
	if d, err := u.Runner.Do(ctx, j); err == nil {
		json.Unmarshal(d.Stdout, &c) // the library as it is, whether or not the lay took
		if d.Exit == 0 {
			u.mu.Lock()
			u.laid = true
			u.mu.Unlock()
		}
	}
	u.mu.Lock()
	u.catalog = c
	u.mu.Unlock()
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
	sort.Strings(lines)
	desc := `Load a skill or run a library script by name ({"name", "input"}); {"describe": name} returns its full schema.`
	if len(lines) > 0 {
		desc += "\nThe library:\n" + strings.Join(lines, "\n")
	}
	return models.Tool{Name: "use", Description: desc, Schema: Schema(nil, map[string][2]string{
		"name":     {"string", "the capability"},
		"input":    {"object", "{\"args\": [...]} for a script; {\"question\": \"...\"} for a skill: the owner's question, in their words, that it is loaded for"},
		"describe": {"string", "a capability whose full schema to return"},
	})}
}

func (u *Use) find(name string) (skill *Skill, script *Script) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for i := range u.catalog.Skills {
		if u.catalog.Skills[i].Name == name {
			s := u.catalog.Skills[i]
			return &s, nil
		}
	}
	for i := range u.catalog.Scripts {
		if u.catalog.Scripts[i].Name == name {
			s := u.catalog.Scripts[i]
			return nil, &s
		}
	}
	return nil, nil
}

// Class is the target's: a skill loads as a read, a script runs as a local change;
// anything else is an outside change, which cannot be shown.
func (u *Use) Class(in json.RawMessage) Class {
	x, err := u.parse(in)
	switch {
	case err != nil:
		return Outside
	case x.Describe != "":
		return Read
	}
	sk, sc := u.find(x.Name)
	switch {
	case sk != nil:
		return Read
	case sc != nil:
		return Local
	}
	return Outside
}

// ReachesOut: nothing `use` runs leaves the machine.
func (*Use) ReachesOut(json.RawMessage) bool { return false }

func (u *Use) Run(ctx context.Context, in json.RawMessage) (Result, error) {
	x, err := u.parse(in)
	if err != nil {
		return Result{Reading: []byte("bad input: " + err.Error()), Exit: 2}, nil
	}
	if x.Describe != "" {
		return u.describe(x.Describe)
	}
	sk, sc := u.find(x.Name)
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
		d, err := u.Runner.Do(ctx, Job{Command: cmd, Write: true})
		if err != nil {
			return Result{}, err
		}
		out := append(append(d.Stdout, d.Stderr...), d.Error...)
		return Result{Reading: Scrub(out, u.Secrets.Values()), Exit: d.Exit}, nil
	}
	return Result{Reading: []byte("nothing in the library is named " + x.Name), Exit: 127}, nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// describe returns a capability's full schema; it reads only the snapshot, so a call
// before and after it reads the same (n.tools MR-2).
func (u *Use) describe(name string) (Result, error) {
	sk, sc := u.find(name)
	var v any
	switch {
	case sk != nil:
		v = map[string]any{"name": sk.Name, "kind": "skill", "description": sk.Description, "files": sk.Files, "call": map[string]any{"name": sk.Name}}
	case sc != nil:
		v = map[string]any{"name": sc.Name, "kind": "script", "description": sc.Description, "call": map[string]any{"name": sc.Name, "input": map[string]any{"args": []string{"..."}}}}
	default:
		return Result{Reading: []byte("nothing in the library is named " + name), Exit: 127}, nil
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	return Result{Reading: b}, nil
}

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
