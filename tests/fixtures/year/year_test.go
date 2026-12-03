package year

import (
	"reflect"
	"strings"
	"testing"
)

func TestYearShape(t *testing.T) {
	a, b := Year(1), Year(1)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("the same seed gave two years")
	}
	turns, probes, tasks := 0, 0, 0
	told := map[*Fact]int{}
	for _, e := range a {
		turns++
		switch e.Kind {
		case Task:
			turns++
			tasks++
		case Tell:
			told[e.Fact] = e.Day
		case Probe:
			probes++
			if d, ok := told[e.Fact]; !ok || d >= e.Day {
				t.Fatalf("day %d asks for %q before it was told", e.Day, e.Fact.Topic)
			}
		case Chat:
			for _, f := range Facts {
				if strings.Contains(e.Text, f.Answer) || strings.Contains(e.Reply, f.Answer) {
					t.Fatalf("chat %q / %q holds the answer %q", e.Text, e.Reply, f.Answer)
				}
			}
			for _, s := range Steps {
				if strings.Contains(e.Text, s.Lesson) || strings.Contains(e.Reply, s.Lesson) {
					t.Fatalf("chat %q holds the lesson %q", e.Text, s.Lesson)
				}
			}
		}
		for _, sep := range []string{"\n", ". ", "? ", "! ", "```"} {
			if strings.Contains(e.Text, sep) || strings.Contains(e.Reply, sep) {
				t.Fatalf("%q is more than one line", e.Text)
			}
		}
	}
	if turns != Turns || len(told) != len(Facts) || probes == 0 || tasks == 0 {
		t.Fatalf("%d turns (want %d), %d facts told, %d probes, %d tasks", turns, Turns, len(told), probes, tasks)
	}
	for _, s := range Steps {
		if r, ok := Run(s.Bare); ok || !strings.Contains(r, s.Lesson) {
			t.Fatalf("%q ran without its lesson: %q", s.Bare, r)
		}
		if _, ok := Run(s.Bare + " " + s.Lesson); !ok {
			t.Fatalf("%q failed with its lesson", s.Bare)
		}
	}
}
