package acceptance

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
)

// asRootEnv names what this test binary, run again under sudo -n (asRoot), does in place of
// its tests (TestMain): the scenarios run as a user that is not root, as CI's runner does,
// and what only root or the server's account can read is read there (n.proof D47, D48).
const asRootEnv = "PLEBIAN_ACC_AS_ROOT"

// rootOps are those reads: each takes its arguments as JSON on stdin and returns what is
// printed as JSON on stdout.
var rootOps = map[string]func(in []byte) (any, error){
	"budget": func(in []byte) (any, error) {
		var a [2]string
		if err := json.Unmarshal(in, &a); err != nil {
			return nil, err
		}
		return readBudgetRow(a[0], a[1])
	},
	"rows": func(in []byte) (any, error) {
		var a rowsArgs
		if err := json.Unmarshal(in, &a); err != nil {
			return nil, err
		}
		return readRows(a.Store, a.Query, a.Args)
	},
	"tree": func(in []byte) (any, error) {
		var a treeArgs
		if err := json.Unmarshal(in, &a); err != nil {
			return nil, err
		}
		m, denied := tree(a.Dir, a.Skip, a.Prefix)
		if len(denied) > 0 {
			return nil, fmt.Errorf("walking %s as root, denied %v", a.Dir, denied)
		}
		return m, nil
	},
}

type treeArgs struct {
	Dir, Prefix string
	Skip        []string
}

// asRoot does op with in through this binary run again under sudo -n and returns what it
// printed. A read that fails is an error with root's reason, never an empty result.
func asRoot(op string, in any) ([]byte, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	arg, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	cmd := sudo("env", asRootEnv+"="+op, self)
	cmd.Stdin = bytes.NewReader(arg)
	b, err := cmd.Output()
	var x *exec.ExitError
	if errors.As(err, &x) {
		err = fmt.Errorf("%v: %s", err, bytes.TrimSpace(x.Stderr))
	}
	return b, err
}

// rootTree is tree walked as root (asRoot): a user that is not root walks past every
// directory it may not search, unseen (/etc/ssl/private, root's, 0700, in a 22.04 box). A
// walk that fails, or is denied anywhere, stops the test with why.
func rootTree(t testing.TB, dir string, skip []string, prefix string) map[string]string {
	t.Helper()
	b, err := asRoot("tree", treeArgs{dir, prefix, skip})
	m, err := treeOf(dir, b, err)
	if err != nil {
		t.Fatalf("tree of %s as root: %v", dir, err)
	}
	return m
}

// treeOf is what root printed for a walk of dir: a walk that failed, output that does not
// decode, or decodes without dir itself, which every walk of it holds ("null", "{}"), is no
// tree, never an empty one (n.proof D48).
func treeOf(dir string, b []byte, err error) (map[string]string, error) {
	var m map[string]string
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err == nil && m[dir] == "" {
		err = fmt.Errorf("no walk of %s in %q", dir, b)
	}
	return m, err
}

func TestMain(m *testing.M) {
	if op := os.Getenv(asRootEnv); op != "" {
		err := fmt.Errorf("no read %q", op)
		if f := rootOps[op]; f != nil {
			var in []byte
			var r any
			if in, err = io.ReadAll(os.Stdin); err == nil {
				if r, err = f(in); err == nil {
					err = json.NewEncoder(os.Stdout).Encode(r)
				}
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// n.proof D47, D48: what only root can read is read by a test process that is not root, as
// CI's runner runs the scenarios: a budget row from the store (the row a model holds, no row
// for a model that holds none, and a store that cannot be read is no read at all, never "no
// row"), run/api.json, and a walk of a tree with a directory only root may search.
func TestReadsTheOwnersFiles(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("the read under test is a user's that is not root: run as one with sudo -n, as CI's runner does")
	}
	data := filepath.Join(t.TempDir(), "data")
	store := filepath.Join(data, "store.db")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+store+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close(); sudo("rm", "-rf", data).Run() })
	if _, err := db.Exec(`CREATE TABLE budget(model TEXT PRIMARY KEY, b INTEGER NOT NULL, state TEXT NOT NULL DEFAULT '{}'); INSERT INTO budget(model, b) VALUES ('held', 40960)`); err != nil {
		t.Fatal(err)
	}
	api := filepath.Join(data, "api.json")
	if err := os.WriteFile(api, []byte(`{"addr":"127.0.0.1:1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// As an install lays them: the store's directory and files another's (here root's), 0700,
	// the server holding the store open in WAL mode; api.json another's, 0600.
	runOut(t, sudo("chown", "-R", "root:root", data))
	if _, err := os.ReadFile(store); err == nil {
		t.Fatalf("this process, uid %d, still reads %s", os.Geteuid(), store)
	}
	if b, err := readRoot(api); string(b) != `{"addr":"127.0.0.1:1"}` {
		t.Errorf("api.json, the server's alone, read as %q: %v", b, err)
	}
	if b, row, ok := budgetRow(t, store, "held"); !ok || !row || b != 40960 {
		t.Errorf("the row of a model holding 40960 read as b %d, row %v, ok %v", b, row, ok)
	}
	if b, row, ok := budgetRow(t, store, "other"); !ok || row {
		t.Errorf("a model with no row read as b %d, row %v, ok %v", b, row, ok)
	}
	if _, row, ok := budgetRow(t, filepath.Join(data, "absent.db"), "held"); ok || row {
		t.Errorf("a store that cannot be opened read as ok %v, row %v", ok, row)
	}
	// A01's snapshot: what lies in a directory only root may search is read; the same walk in
	// this process is denied there, and the walk refuses a denial, never reads it as nothing.
	if got := rootTree(t, filepath.Dir(data), nil, "/opt/plebian-acc-"); got[api] == "" || got[store] == "" {
		t.Errorf("a walk read %d paths and not %s or %s, in a directory only root may search", len(got), api, store)
	}
	in, _ := json.Marshal(treeArgs{Dir: filepath.Dir(data), Prefix: "/opt/plebian-acc-"})
	if m, err := rootOps["tree"](in); err == nil || !strings.Contains(err.Error(), data) {
		t.Errorf("a walk by uid %d of a directory holding %s, root's, 0700, read %v and refused with %v", os.Geteuid(), data, m, err)
	}
}

// TestNoReadIsNoRow (n.proof D47): a budget read root did not print whole (an error, output
// that does not decode, or decodes without its Read) is no read, never "no row". Runs
// without a box.
func TestNoReadIsNoRow(t *testing.T) {
	for _, c := range []struct {
		out string
		err error
	}{{"", errors.New("exit status 1")}, {"unable to open database file", nil}, {"null", nil}, {"{}", nil},
		{`{"B":0,"Row":false}`, nil}, {`{"Read":true,"B":"40960"}`, nil}, {`{"/":"dir drwxr-xr-x"}`, nil}} {
		if r, err := budgetOf([]byte(c.out), c.err); err == nil {
			t.Errorf("root printed %q (%v), read as %+v", c.out, c.err, r)
		}
	}
	if r, err := budgetOf([]byte(`{"B":0,"Row":false,"Read":true}`), nil); err != nil || r.Row {
		t.Errorf("no row, read whole, came out %+v, %v", r, err)
	}
}

// TestNoReadIsNoTree (n.proof D48): a walk root did not print whole (an error, output that
// does not decode, or decodes without the walked directory) is no tree, never an empty one,
// so A01's snapshots never compare two empty trees. Runs without a box.
func TestNoReadIsNoTree(t *testing.T) {
	for _, c := range []struct {
		out string
		err error
	}{{"", errors.New("exit status 1")}, {"null", nil}, {"null\n", nil}, {"walking / as root, denied [/x]", nil},
		{"{}", nil}, {`{"/etc":"dir drwxr-xr-x"}`, nil}, {`{"/":"dir drwxr-xr-x"} {}`, nil}} {
		if m, err := treeOf("/", []byte(c.out), c.err); err == nil {
			t.Errorf("root printed %q (%v), read as a tree of %d paths", c.out, c.err, len(m))
		}
	}
	if m, err := treeOf("/", []byte(`{"/":"dir drwxr-xr-x"}`+"\n"), nil); err != nil || len(m) != 1 {
		t.Errorf("a walk of / holding / came out %v, %v", m, err)
	}
}

// TestNoInstallFileReadInProcess (n.proof D47, D48): in this package no read (os.ReadFile,
// os.Open, os.OpenFile, os.ReadDir, os.DirFS, ioutil.ReadFile, ioutil.ReadDir, sql.Open) and
// no exec.Command or exec.CommandContext but sudo's own and those running "sudo" is given a
// path built from an install's root (an H's Root): directly, through a variable (any
// assignment to it in its file), through a parameter of a function declared in the package,
// or through what such a function returns; nothing walks a tree (filepath.Walk,
// filepath.WalkDir, fs.WalkDir) but tree; and nothing names tree or rootOps, called or not,
// but tree, the rootOps declaration, TestMain, tree_test.go, and TestReadsTheOwnersFiles
// rootOps alone. Those reads go through sudo -n (readRoot, asRoot). Runs without a box.
func TestNoInstallFileReadInProcess(t *testing.T) {
	src := "package acceptance\n\n" +
		"func a(h *H) { os.ReadFile(filepath.Join(h.Root, \"run\", \"api.json\")) }\n" +
		"func b(h *H) { p := filepath.Join(h.Root, \"data\", \"store.db\"); sql.Open(\"sqlite\", \"file:\"+p) }\n" +
		"func c(h *H) { rd(filepath.Join(h.Root, \"workspace\")) }\n" +
		"func rd(p string) { os.ReadFile(p) }\n" +
		"func d(t *testing.T) { os.ReadFile(filepath.Join(t.TempDir(), \"x\")) }\n" +
		"func e(h *H) { fs.ReadFile(os.DirFS(h.Root), \"run/api.json\") }\n" +
		"func (h *H) at(p string) string { return filepath.Join(h.Root, p) }\n" +
		"func f(h *H) { os.ReadFile(h.at(\"run/api.json\")); exec.Command(\"cat\", h.at(\"x\")); exec.Command(\"sudo\", \"-n\", \"cat\", h.at(\"x\")) }\n" +
		"func snapshot() { tree(\"/\", nil, \"\"); filepath.WalkDir(\"/\", nil) }\n" +
		"func tree() { filepath.WalkDir(\"/\", nil) }\n" +
		"var rootOps = map[string]func(){\"tree\": func() { tree(\"/\", nil, \"\") }}\n" +
		"func g(x X) { w := tree; w(\"/\", nil, \"\"); rootOps[\"tree\"](nil); x.tree() }\n" +
		"func TestReadsTheOwnersFiles() { rootOps[\"tree\"](nil); tree(\"/\", nil, \"\") }\n" +
		"func TestMain() { rootOps[\"tree\"](nil) }\n" +
		"func i(h *H) { var p string; p = filepath.Join(h.Root, \"x\"); os.ReadFile(p); q := \"\"; q = h.Root; ioutil.ReadDir(q) }\n"
	want := "x.go:10: exec.Command; x.go:10: os.ReadFile; x.go:11: filepath.WalkDir; x.go:11: tree; x.go:14: rootOps; x.go:14: tree; x.go:15: tree; x.go:17: ioutil.ReadDir; x.go:17: os.ReadFile; x.go:3: os.ReadFile; x.go:4: sql.Open; x.go:6: os.ReadFile; x.go:8: os.DirFS"
	if got := rootReads(fstest.MapFS{"x.go": {Data: []byte(src)}}); strings.Join(got, "; ") != want {
		t.Fatalf("of reads of an install's file in the test process (x.go:3, 4, 6, 8, 10 twice, 17 twice through a variable assigned after its declaration), a walk and a tree outside tree and the root ops (x.go:11), tree or rootOps named outside them (x.go:14 twice, 15), and none in a temporary file, through sudo, in tree, in the root ops, in TestMain, of rootOps in TestReadsTheOwnersFiles or a field named tree, found %v", got)
	}
	if src, _ := filepath.Glob("*.go"); len(src) == 0 {
		t.Fatal("no sources of this package where the test runs")
	}
	if got := rootReads(os.DirFS(".")); len(got) > 0 {
		t.Fatalf("read in the test process, which on CI's runners is not root, from an install's root, or walked there: %v", got)
	}
}

// rootReads lists, as file:line: call, the reads and commands in the Go files of fsys given a
// path built from a Root field, and the walks outside tree and the root ops.
func rootReads(fsys fs.FS) []string {
	reads := map[string]bool{"os.ReadFile": true, "os.Open": true, "os.OpenFile": true, "os.ReadDir": true,
		"os.DirFS": true, "ioutil.ReadFile": true, "ioutil.ReadDir": true, "sql.Open": true, "exec.Command": true, "exec.CommandContext": true}
	walks := map[string]bool{"filepath.Walk": true, "filepath.WalkDir": true, "fs.WalkDir": true}
	fset := token.NewFileSet()
	var files []*ast.File
	names, _ := fs.Glob(fsys, "*.go")
	for _, n := range names {
		b, _ := fs.ReadFile(fsys, n)
		if f, err := parser.ParseFile(fset, n, b, 0); err == nil {
			files = append(files, f)
		}
	}
	type param struct {
		fn string
		at int
	}
	params := map[*ast.Field]param{} // a parameter's field → its function, its first index
	funcs := map[string][]*ast.FuncDecl{}
	calls := map[string][]*ast.CallExpr{}
	name := func(c *ast.CallExpr) string {
		switch fn := c.Fun.(type) {
		case *ast.Ident:
			return fn.Name
		case *ast.SelectorExpr:
			return fn.Sel.Name
		}
		return ""
	}
	for _, f := range files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				funcs[fd.Name.Name] = append(funcs[fd.Name.Name], fd)
				i := 0
				for _, fl := range fd.Type.Params.List {
					params[fl] = param{fd.Name.Name, i}
					i += max(len(fl.Names), 1)
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				calls[name(c)] = append(calls[name(c)], c)
			}
			return true
		})
	}
	assigned := map[*ast.Object][]ast.Expr{} // a variable → every value assigned to it in its file
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			if a, ok := n.(*ast.AssignStmt); ok {
				for i, l := range a.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Obj != nil {
						assigned[id.Obj] = append(assigned[id.Obj], a.Rhs[min(i, len(a.Rhs)-1)])
					}
				}
			}
			return true
		})
	}
	seen, bound := map[any]bool{}, map[string]bool{}
	var fromRoot func(e ast.Expr) bool
	fromRoot = func(e ast.Expr) bool {
		found := false
		ast.Inspect(e, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				found = found || x.Sel.Name == "Root"
			case *ast.CallExpr: // what a function of the package returns, its parameters this call's arguments (read as part of e)
				for _, fd := range funcs[name(x)] {
					if fd.Body == nil || seen[fd] {
						continue
					}
					seen[fd], bound[fd.Name.Name] = true, true
					ast.Inspect(fd.Body, func(n ast.Node) bool {
						if r, ok := n.(*ast.ReturnStmt); ok {
							for _, e := range r.Results {
								found = found || fromRoot(e)
							}
						}
						_, lit := n.(*ast.FuncLit)
						return !lit && !found
					})
					delete(seen, fd)
					delete(bound, fd.Name.Name)
				}
			case *ast.Ident:
				if x.Obj == nil || seen[x.Obj] {
					return true
				}
				seen[x.Obj] = true
				for _, v := range assigned[x.Obj] {
					found = found || fromRoot(v)
				}
				switch d := x.Obj.Decl.(type) {
				case *ast.ValueSpec:
					for i, id := range d.Names {
						if id.Name == x.Name && len(d.Values) > 0 {
							found = found || fromRoot(d.Values[min(i, len(d.Values)-1)])
						}
					}
				case *ast.Field:
					if p, ok := params[d]; ok && !bound[p.fn] {
						for i, id := range d.Names {
							if id.Name != x.Name {
								continue
							}
							for _, c := range calls[p.fn] {
								if p.at+i < len(c.Args) {
									found = found || fromRoot(c.Args[p.at+i])
								}
							}
						}
					}
				}
				delete(seen, x.Obj)
			}
			return !found
		})
		return found
	}
	var out []string
	for _, f := range files {
		for _, d := range f.Decls {
			in := "" // the function, or the package-level var, d declares
			switch d := d.(type) {
			case *ast.FuncDecl:
				in = d.Name.Name
			case *ast.GenDecl:
				if v, ok := d.Specs[0].(*ast.ValueSpec); ok && len(d.Specs) == 1 {
					in = v.Names[0].Name
				}
			}
			sel := map[*ast.Ident]bool{} // a field's or a method's name: x.tree is not tree
			ast.Inspect(d, func(n ast.Node) bool {
				if s, ok := n.(*ast.SelectorExpr); ok {
					sel[s.Sel] = true
				}
				if id, ok := n.(*ast.Ident); ok && !sel[id] && (id.Name == "tree" || id.Name == "rootOps") {
					at := fset.Position(id.Pos())
					if in != "tree" && in != "rootOps" && in != "TestMain" && at.Filename != "tree_test.go" &&
						!(in == "TestReadsTheOwnersFiles" && id.Name == "rootOps") {
						out = append(out, fmt.Sprintf("%s:%d: %s", at.Filename, at.Line, id.Name))
					}
				}
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				call := name(c)
				if s, ok := c.Fun.(*ast.SelectorExpr); ok {
					if pkg, ok := s.X.(*ast.Ident); ok {
						call = pkg.Name + "." + s.Sel.Name
					}
				}
				at := fset.Position(c.Pos())
				bad := false
				switch {
				case walks[call]:
					bad = in != "tree"
				case reads[call]:
					args := c.Args
					if strings.HasPrefix(call, "exec.") {
						if call == "exec.CommandContext" && len(args) > 0 {
							args = args[1:]
						}
						if l, ok := args[0].(*ast.BasicLit); in == "sudo" || ok && l.Value == `"sudo"` {
							args = nil
						}
					}
					for _, a := range args {
						bad = bad || fromRoot(a)
					}
				}
				if bad {
					out = append(out, fmt.Sprintf("%s:%d: %s", at.Filename, at.Line, call))
				}
				return true
			})
		}
	}
	sort.Strings(out)
	return out
}
