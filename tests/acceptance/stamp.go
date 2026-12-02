package acceptance

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// The package's own sources, compiled in: a test binary copied to a box (server.yml's pi
// job) stamps its RESULT lines from the text it was built from.
//
//go:embed *.go
var sources embed.FS

var parsed sync.Map // file name → *parsedFile

type parsedFile struct {
	src  []byte
	fset *token.FileSet
	file *ast.File
}

// Stamp is the hash of a c.Check call's predicate (its second argument's text, every space,
// tab and line break removed): first_red.py computes the same from the sources and counts a
// red only for the predicate it was seen with (G118). The id and the message are left out:
// a renamed assertion's red, moved to its new id, still holds, and so does a reworded one's.
// shortcut: hashes the predicate as written, not the code that computes the values it
// reads; a change there keeps the stamp.
func Stamp(src []byte, call *ast.CallExpr, fset *token.FileSet) string {
	if len(call.Args) < 2 {
		return ""
	}
	text := src[fset.Position(call.Args[1].Pos()).Offset:fset.Position(call.Args[1].End()).Offset]
	text = []byte(strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, string(text)))
	h := sha256.Sum256(text)
	return hex.EncodeToString(h[:])[:12]
}

// CheckCalls returns every c.Check call under node f (a file, a function's body) whose id is
// a string literal.
func CheckCalls(src []byte, fset *token.FileSet, f ast.Node) map[*ast.CallExpr]string {
	out := map[*ast.CallExpr]string{}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		lit, isLit := call.Args[0].(*ast.BasicLit)
		if !ok || sel.Sel.Name != "Check" || !isLit || lit.Kind != token.STRING {
			return true
		}
		if id, err := strconv.Unquote(lit.Value); err == nil {
			out[call] = id
		}
		return true
	})
	return out
}

func source(name string) *parsedFile {
	if p, ok := parsed.Load(name); ok {
		return p.(*parsedFile)
	}
	p := &parsedFile{fset: token.NewFileSet()}
	if src, err := sources.ReadFile(name); err == nil {
		p.src = src
		p.file, _ = parser.ParseFile(p.fset, name, src, 0)
	}
	parsed.Store(name, p)
	return p
}

// stampAt is the stamp of the Check call with this id at the caller's line, skip frames up;
// "" when it cannot be found, which first_red.py counts for no assertion.
func stampAt(skip int, id string) string {
	_, file, line, ok := runtime.Caller(skip + 1)
	if !ok {
		return ""
	}
	return source(filepath.Base(file)).stamp(id, line)
}

// stamp is the stamp of the Check call with this id whose text spans line.
func (p *parsedFile) stamp(id string, line int) string {
	if p.file == nil {
		return ""
	}
	for call, cid := range CheckCalls(p.src, p.fset, p.file) {
		if cid == id && p.fset.Position(call.Pos()).Line <= line && line <= p.fset.Position(call.End()).Line {
			return Stamp(p.src, call, p.fset)
		}
	}
	return ""
}

// Sites is every c.Check site a scenario's Assert reaches, stamp → assertion id: the calls in
// the Assert of the Scenario its register call holds, and in each package function or method
// that code hands its *C to, transitively (assertA04, assertA05). The harness's own
// VersionIsCommit, which Run calls and no Assert does, is not among them. Undriven fails
// while any of them goes unevaluated on an empty store.
func Sites(id string) map[string]string {
	type body struct {
		p    *parsedFile
		node ast.Node
		c    string // the name its *C goes by
	}
	decls := map[string][]body{} // functions and methods taking a *C, by name
	var queue []body
	names, _ := fs.Glob(sources, "*.go")
	for _, name := range names {
		p := source(name)
		if p.file == nil {
			continue
		}
		for _, d := range p.file.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil && cParam(fd.Type) != "" {
				decls[fd.Name.Name] = append(decls[fd.Name.Name], body{p, fd.Body, cParam(fd.Type)})
			}
		}
		ast.Inspect(p.file, func(n ast.Node) bool {
			if sid, assert := registered(n); sid == id && assert != nil {
				queue = append(queue, body{p, assert.Body, cParam(assert.Type)})
			}
			return true
		})
	}
	out, done := map[string]string{}, map[ast.Node]bool{}
	for len(queue) > 0 {
		b := queue[0]
		queue = queue[1:]
		if done[b.node] {
			continue
		}
		done[b.node] = true
		for call, aid := range CheckCalls(b.p.src, b.p.fset, b.node) {
			out[Stamp(b.p.src, call, b.p.fset)] = aid
		}
		ast.Inspect(b.node, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			for _, a := range call.Args {
				if i, ok := a.(*ast.Ident); ok && i.Name == b.c {
					switch f := call.Fun.(type) {
					case *ast.Ident:
						queue = append(queue, decls[f.Name]...)
					case *ast.SelectorExpr:
						queue = append(queue, decls[f.Sel.Name]...)
					}
					break
				}
			}
			return true
		})
	}
	return out
}

// registered is the ID and the Assert of the Scenario a register call holds, if n is one.
func registered(n ast.Node) (string, *ast.FuncLit) {
	call, ok := n.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return "", nil
	}
	if f, ok := call.Fun.(*ast.Ident); !ok || f.Name != "register" {
		return "", nil
	}
	lit, ok := call.Args[0].(*ast.CompositeLit)
	if !ok {
		return "", nil
	}
	var id string
	var assert *ast.FuncLit
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "ID" {
			if v, ok := kv.Value.(*ast.BasicLit); ok {
				id, _ = strconv.Unquote(v.Value)
			}
		} else if ok && k.Name == "Assert" {
			assert, _ = kv.Value.(*ast.FuncLit)
		}
	}
	return id, assert
}

// cParam is the name of a function type's *C parameter, "" if it has none.
func cParam(t *ast.FuncType) string {
	for _, f := range t.Params.List {
		if st, ok := f.Type.(*ast.StarExpr); ok && len(f.Names) == 1 {
			if i, ok := st.X.(*ast.Ident); ok && i.Name == "C" {
				return f.Names[0].Name
			}
		}
	}
	return ""
}
