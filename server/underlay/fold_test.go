package underlay

import (
	"fmt"
	"testing"
	"unicode"
	"unicode/utf8"
)

// fold's classes are the closure of Unicode's simple case mappings, over every rune a string
// can hold (a surrogate cannot: it decodes as U+FFFD): r, its upper, lower and title case and
// its SimpleFold fold alike, and two runes fold alike only when those mappings connect them,
// the classes found here by the test's own union of the mappings, never by fold.
func TestFoldIsTheClosure(t *testing.T) {
	maps := []func(rune) rune{unicode.ToUpper, unicode.ToLower, unicode.ToTitle, unicode.SimpleFold}
	up := make([]rune, unicode.MaxRune+1)
	for r := range up {
		up[r] = rune(r)
	}
	var root func(rune) rune
	root = func(r rune) rune {
		if up[r] != r {
			up[r] = root(up[r])
		}
		return up[r]
	}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		for _, m := range maps {
			a, b := root(r), root(m(r))
			up[max(a, b)] = min(a, b)
		}
	}
	class := map[string]rune{}
	var wrong []string
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		f := fold(string(r))
		for _, m := range maps {
			if g := fold(string(m(r))); g != f {
				wrong = append(wrong, fmt.Sprintf("%U folds to %q, its mapping %U to %q", r, f, m(r), g))
			}
		}
		if c, ok := class[f]; !ok {
			class[f] = root(r)
		} else if c != root(r) {
			wrong = append(wrong, fmt.Sprintf("%U and %U fold alike (%q), unconnected by the mappings", c, r, f))
		}
	}
	if len(wrong) > 0 {
		t.Fatalf("%d wrong, the first: %v", len(wrong), wrong[:min(len(wrong), 3)])
	}
}
