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

// asRoot does op with in through this binary run again under sudo -n and decodes its result
// into out. A read that fails is an error with root's reason, never an empty result.
func asRoot(op string, in, out any) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	arg, err := json.Marshal(in)
	if err != nil {
		return err
	}
	cmd := sudo("env", asRootEnv+"="+op, self)
	cmd.Stdin = bytes.NewReader(arg)
	b, err := cmd.Output()
	if err == nil {
		err = json.Unmarshal(b, out)
	}
	var x *exec.ExitError
	if errors.As(err, &x) {
		err = fmt.Errorf("%v: %s", err, bytes.TrimSpace(x.Stderr))
	}
	return err
}

// rootTree is tree walked as root (asRoot): a user that is not root walks past every
// directory it may not search, unseen (/etc/ssl/private, root's, 0700, in a 22.04 box). A
// walk that fails, or is denied anywhere, stops the test with why.
func rootTree(t testing.TB, dir string, skip []string, prefix string) map[string]string {
	t.Helper()
	var m map[string]string
	if err := asRoot("tree", treeArgs{dir, prefix, skip}, &m); err != nil {
		t.Fatalf("tree of %s as root: %v", dir, err)
	}
	return m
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
	// A01's snapshot: what lies in a directory only root may search is read.
	if got := rootTree(t, filepath.Dir(data), nil, "/opt/plebian-acc-"); got[api] == "" || got[store] == "" {
		t.Errorf("a walk read %d paths and not %s or %s, in a directory only root may search", len(got), api, store)
	}
}

// TestNoInstallFileReadInProcess (n.proof D47): no read in this package (os.ReadFile, os.Open,
// os.OpenFile, os.ReadDir, sql.Open, filepath.Walk, filepath.WalkDir) is of a path built from
// an install's root (an H's Root), directly, through a variable, or through a parameter of
// the function it is in; those reads go through sudo -n (readRoot, asRoot). Runs without a box.
func TestNoInstallFileReadInProcess(t *testing.T) {
	src := "package acceptance\n\n" +
		"func a(h *H) { os.ReadFile(filepath.Join(h.Root, \"run\", \"api.json\")) }\n" +
		"func b(h *H) { p := filepath.Join(h.Root, \"data\", \"store.db\"); sql.Open(\"sqlite\", \"file:\"+p) }\n" +
		"func c(h *H) { rd(filepath.Join(h.Root, \"workspace\")) }\n" +
		"func rd(p string) { os.ReadFile(p) }\n" +
		"func d(t *testing.T) { os.ReadFile(filepath.Join(t.TempDir(), \"x\")) }\n"
	if got := rootReads(fstest.MapFS{"x.go": {Data: []byte(src)}}); strings.Join(got, "; ") != "x.go:3: os.ReadFile; x.go:4: sql.Open; x.go:6: os.ReadFile" {
		t.Fatalf("of three reads of an install's file in the test process (x.go:3, 4, 6) and one of a temporary file, found %v", got)
	}
	if src, _ := filepath.Glob("*.go"); len(src) == 0 {
		t.Fatal("no sources of this package where the test runs")
	}
	if got := rootReads(os.DirFS(".")); len(got) > 0 {
		t.Fatalf("read in the test process, which on CI's runners is not root, from an install's root: %v", got)
	}
}

// rootReads lists, as file:line: call, the reads in the Go files of fsys whose path is built
// from a Root field.
func rootReads(fsys fs.FS) []string {
	reads := map[string]bool{"os.ReadFile": true, "os.Open": true, "os.OpenFile": true, "os.ReadDir": true,
		"sql.Open": true, "filepath.Walk": true, "filepath.WalkDir": true}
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
	calls := map[string][]*ast.CallExpr{}
	for _, f := range files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				i := 0
				for _, fl := range fd.Type.Params.List {
					params[fl] = param{fd.Name.Name, i}
					i += max(len(fl.Names), 1)
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				switch fn := c.Fun.(type) {
				case *ast.Ident:
					calls[fn.Name] = append(calls[fn.Name], c)
				case *ast.SelectorExpr:
					calls[fn.Sel.Name] = append(calls[fn.Sel.Name], c)
				}
			}
			return true
		})
	}
	seen := map[any]bool{}
	var fromRoot func(e ast.Expr) bool
	fromRoot = func(e ast.Expr) bool {
		found := false
		ast.Inspect(e, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				found = found || x.Sel.Name == "Root"
			case *ast.Ident:
				if x.Obj == nil || seen[x.Obj] {
					return true
				}
				seen[x.Obj] = true
				switch d := x.Obj.Decl.(type) {
				case *ast.AssignStmt:
					for i, l := range d.Lhs {
						if id, ok := l.(*ast.Ident); ok && id.Name == x.Name {
							found = found || fromRoot(d.Rhs[min(i, len(d.Rhs)-1)])
						}
					}
				case *ast.ValueSpec:
					for i, id := range d.Names {
						if id.Name == x.Name && len(d.Values) > 0 {
							found = found || fromRoot(d.Values[min(i, len(d.Values)-1)])
						}
					}
				case *ast.Field:
					if p, ok := params[d]; ok {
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
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			s, ok := c.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := s.X.(*ast.Ident)
			if !ok || !reads[pkg.Name+"."+s.Sel.Name] {
				return true
			}
			for _, a := range c.Args {
				if fromRoot(a) {
					p := fset.Position(c.Pos())
					out = append(out, fmt.Sprintf("%s:%d: %s.%s", p.Filename, p.Line, pkg.Name, s.Sel.Name))
					break
				}
			}
			return true
		})
	}
	sort.Strings(out)
	return out
}
