package store_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// n.store D15: the store has one connection (store.Open), so a call that reaches the
// store while a cursor over it is open waits on the connection the cursor holds, and
// nothing ends the wait. No loop over a cursor under server/ hands the context on: what
// the rows need is read once the cursor is closed.
func TestNoCallUnderOpenRows(t *testing.T) {
	var found []string
	fset := token.NewFileSet()
	err := filepath.WalkDir("../../server", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			loop, ok := n.(*ast.ForStmt)
			if !ok || loop.Init != nil || loop.Post != nil || !isCall(loop.Cond, "Next") {
				return true
			}
			ast.Inspect(loop.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				for _, a := range call.Args {
					if id, ok := a.(*ast.Ident); ok && id.Name == "ctx" {
						found = append(found, fmt.Sprintf("%s: a call takes ctx while the cursor of the loop at line %d is open", fset.Position(call.Pos()), fset.Position(loop.Pos()).Line))
					}
				}
				return true
			})
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Fatalf("on the store's one connection these wait on themselves:\n%s", strings.Join(found, "\n"))
	}
}

// isCall reports whether e is a call of a method of that name with no arguments.
func isCall(e ast.Expr, name string) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == name
}
