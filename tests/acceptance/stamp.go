package acceptance

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"go/ast"
	"go/parser"
	"go/token"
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

// CheckCalls returns every c.Check call in a source file whose id is a string literal.
func CheckCalls(src []byte, fset *token.FileSet, f *ast.File) map[*ast.CallExpr]string {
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
