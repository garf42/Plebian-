package acceptance

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// TestCheckStamps: the stamp a RESULT line carries is the one first_red.py computes for the
// same c.Check site, at every site, so a red counts for the predicate it was seen with.
func TestCheckStamps(t *testing.T) {
	seen := map[string]bool{}
	names, _ := fs.Glob(sources, "*.go")
	for _, name := range names {
		src, _ := sources.ReadFile(name)
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for call, id := range CheckCalls(src, fset, f) {
			seen[id+" "+Stamp(src, call, fset)] = true
		}
	}
	var got []string
	for s := range seen {
		got = append(got, s)
	}
	sort.Strings(got)
	out, err := exec.Command("python3", "-I", "first_red.py", "stamps").Output()
	if err != nil {
		t.Fatalf("first_red.py stamps: %v", err)
	}
	want := strings.Split(strings.TrimSpace(string(out)), "\n")
	// Every registered scenario has at least one site, so an empty reading fails here.
	if len(got) < len(scenarios) || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("%d sites stamped here, %d by first_red.py; first difference: %s", len(got), len(want), firstDiff(got, want))
	}

	// The running binary finds its own sources by the caller's file name.
	_, file, _, _ := runtime.Caller(0)
	if source(filepath.Base(file)).file == nil {
		t.Fatalf("%s is not among the sources compiled in", file)
	}
	// A call over several lines is found from any of them, and only by its own id.
	p := &parsedFile{fset: token.NewFileSet(), src: []byte("package p\nfunc f() {\n\tc.Check(\"a\", x == 1,\n\t\t\"(%d)\", x)\n\tc.Check(\"b\", y, \"\")\n}\n")}
	p.file, _ = parser.ParseFile(p.fset, "p.go", p.src, 0)
	if a3, a4 := p.stamp("a", 3), p.stamp("a", 4); a3 == "" || a3 != a4 || p.stamp("b", 4) != "" || p.stamp("a", 5) != "" {
		t.Fatalf("stamps of a at lines 3 and 4: %q %q; b at 4 %q; a at 5 %q", a3, a4, p.stamp("b", 4), p.stamp("a", 5))
	}
}

func firstDiff(a, b []string) string {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] + " here, " + b[i] + " there"
		}
	}
	return "one list is longer"
}
