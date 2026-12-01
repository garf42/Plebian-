package ops_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The repository's top, from this package's directory (go test runs there).
const top = "../.."

var (
	checkItem = regexp.MustCompile(`(?m)^(\d+)\. (.*)$`)
	itemID    = regexp.MustCompile("^`([a-z]+\\.[a-z-]+)` ")
	stepHead  = regexp.MustCompile(`(?m)^## `)
	numbered  = regexp.MustCompile(`^## \d+\. `)
)

// D35, D36 (n.ops), D19 (n.proof), PL-08: what only the owner's box, phone, Omi and accounts
// can prove is a numbered line of a checklist under tests/probes/<part>/first_run_checklist.md,
// each carrying an id; the setup skill asks every one in conversation, by its id, in one of its
// numbered steps (its records example does not count), and never sends the owner to a checklist.
func TestSetupAsksEveryFirstRunItem(t *testing.T) {
	lists, _ := filepath.Glob(filepath.Join(top, "tests/probes/*/first_run_checklist.md"))
	if len(lists) == 0 {
		t.Fatal("no first-run checklist under tests/probes")
	}
	b, err := os.ReadFile(filepath.Join(top, ".claude/skills/setup/SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	skill := string(b)
	if strings.Contains(skill, "first_run_checklist") || strings.Contains(skill, "tests/probes/") {
		t.Error("the setup skill sends the owner to a checklist; it asks each item in conversation")
	}
	var steps strings.Builder
	for _, s := range stepHead.Split(skill, -1) {
		if numbered.MatchString("## " + s) {
			steps.WriteString(s)
		}
	}
	asked := steps.String()
	seen := map[string]string{}
	for _, l := range lists {
		b, err := os.ReadFile(l)
		if err != nil {
			t.Fatal(err)
		}
		name, _ := filepath.Rel(top, l)
		items := checkItem.FindAllStringSubmatch(string(b), -1)
		if len(items) == 0 {
			t.Errorf("%s: no numbered items", name)
		}
		for _, it := range items {
			m := itemID.FindStringSubmatch(it[2])
			if m == nil {
				t.Errorf("%s item %s carries no id: %.60q", name, it[1], it[2])
				continue
			}
			id := m[1]
			if other, dup := seen[id]; dup {
				t.Errorf("%s item %s: id %s is also %s's", name, it[1], id, other)
			}
			seen[id] = name
			if !strings.Contains(asked, "`"+id+"`") {
				t.Errorf("%s item %s (%s): no step of the setup skill asks it", name, it[1], id)
			}
		}
	}
	if !t.Failed() {
		t.Logf("%d first-run items in %d checklists, each asked by the setup skill", len(seen), len(lists))
	}
}
