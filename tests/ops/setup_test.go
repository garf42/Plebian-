package ops_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The repository's top, from this package's directory (go test runs there).
const top = "../.."

var (
	checkItem = regexp.MustCompile(`(?m)^(\d+)\. (.*)$`)
	itemID    = regexp.MustCompile("^`([a-z]+\\.[a-z0-9-]+)` ")
	stepHead  = regexp.MustCompile(`(?m)^## `)
	numbered  = regexp.MustCompile(`^## \d+\. `)
	// An item the owner's own setting makes pass (G303: key expiry turned off in the tailnet's
	// admin console) needs the step that has them change it, besides the bullet asking it.
	// shortcut: reads the checklist's English "key expiry turned off"; upgrade to a field of
	// the checklist naming the setting once a second such setting is an item.
	turnedOff = regexp.MustCompile(`(?i)\bkey expiry turned off\b`)
	// turnsOff is that step's instruction: the owner turns key expiry off (the checklist's
	// "turned off", as the skill tells it), in the bullet itself, not only its name.
	turnsOff = regexp.MustCompile(`(?i)\bturns key expiry off\b`)
	// A sentence that has the owner read or open a file of the repository (a link to open in a
	// browser has a scheme and is not one).
	// shortcut: reads English: the owner, they or them, up to three words, a verb of reading,
	// then a path in backticks within the sentence; upgrade to a list of the paths the skill may
	// name for Claude alone once a sentence in other words slips past it.
	ownerReads = regexp.MustCompile("(?i)\\b(the owner|they|them)(\\s+\\w+){0,3}?\\s+(reads?|opens?|follows?|works? through|goes through|go through|looks? at)\\b[^.\\n]{0,80}`[\\w.-]*(/[\\w./-]+|\\.md)`")
)

func readSkill(t *testing.T) string {
	b, err := os.ReadFile(filepath.Join(top, ".claude/skills/setup/SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// section returns the text of the skill's "## <title>" section, up to the next "## ".
func section(skill, title string) string {
	_, rest, ok := strings.Cut(skill, "\n## "+title+"\n")
	if !ok {
		return ""
	}
	body, _, _ := strings.Cut(rest, "\n## ")
	return body
}

// D35, D36, D70 (n.ops), D19 (n.proof), PL-08: what only the owner's box, phone, Omi and
// accounts can prove is a numbered line of a checklist under
// tests/probes/<part>/first_run_checklist.md, each carrying an id; the setup skill asks every
// one in conversation in one of its numbered steps, in the one bullet that opens with its id
// (any other mention is a cross-reference), has the owner turn key expiry off in a bullet of
// its own that names the check it is for, and never sends the owner to a checklist or any
// other file of the repository.
func TestSetupAsksEveryFirstRunItem(t *testing.T) {
	lists, _ := filepath.Glob(filepath.Join(top, "tests/probes/*/first_run_checklist.md"))
	if len(lists) == 0 {
		t.Fatal("no first-run checklist under tests/probes")
	}
	skill := readSkill(t)
	if strings.Contains(skill, "first_run_checklist") || strings.Contains(skill, "tests/probes/") {
		t.Error("the setup skill sends the owner to a checklist; it asks each item in conversation")
	}
	for _, m := range ownerReads.FindAllString(skill, -1) {
		t.Errorf("the setup skill sends the owner to a file: %q", m)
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
			switch n := len(regexp.MustCompile("(?m)^\\s*- `"+regexp.QuoteMeta(id)+"`").FindAllString(asked, -1)); {
			case n == 0:
				t.Errorf("%s item %s (%s): no step of the setup skill asks it (no bullet opens with its id)", name, it[1], id)
			case n > 1:
				t.Errorf("%s item %s (%s): %d bullets of the setup skill open with its id; one asks it", name, it[1], id, n)
			}
			if turnedOff.MatchString(it[2]) {
				told := false
				for _, b := range regexp.MustCompile("(?m)^\\s*- Key expiry\\b.*`"+regexp.QuoteMeta(id)+"`.*$").FindAllString(asked, -1) {
					told = told || turnsOff.MatchString(b)
				}
				if !told {
					t.Errorf("%s item %s (%s): no step of the setup skill has the owner turn key expiry off (no bullet opening with Key expiry names it and says the owner turns key expiry off)", name, it[1], id)
				}
			}
		}
	}
	if !t.Failed() {
		t.Logf("%d first-run items in %d checklists, each asked by one bullet of the setup skill", len(seen), len(lists))
	}
}

// The directories Claude Code protects, holding a write there for the owner's prompt
// (its CHANGELOG: `.claude/`, `.git/`, `.vscode/`, `.husky`).
var protected = []string{".claude", ".git", ".vscode", ".husky"}

// D37 (n.ops): the setup skill records each first-run outcome as the owner goes, in one file of
// its checkout that git ignores and Claude Code lets it write: its Records section names that
// file, the record's fields and its four results, and how a fail reaches the repository.
func TestSetupRecordsEachOutcome(t *testing.T) {
	skill := readSkill(t)
	rec := section(skill, "Records")
	if rec == "" {
		t.Fatal("the setup skill has no Records section: nothing says where an outcome is written")
	}
	files := regexp.MustCompile("`([\\w./-]+\\.jsonl)`").FindAllStringSubmatch(rec, -1)
	if files == nil {
		t.Fatal("the Records section names no .jsonl file to append outcomes to")
	}
	path := files[0][1]
	for _, m := range regexp.MustCompile("`([\\w./-]*\\.jsonl)`").FindAllStringSubmatch(skill, -1) {
		if m[1] != path {
			t.Errorf("the skill names a second record file %s besides %s", m[1], path)
		}
	}
	for _, p := range protected {
		if path == p || strings.HasPrefix(path, p+"/") {
			t.Errorf("the record file %s is under %s/, a path Claude Code protects: each write waits on a prompt", path, p)
		}
	}
	if out, err := exec.Command("git", "-C", top, "check-ignore", "-q", "--no-index", path).CombinedOutput(); err != nil {
		t.Errorf("git does not ignore %s, so a record could reach a commit: %v %s", path, err, out)
	}
	for _, w := range []string{`"id":`, `"result":`, `"seen":`, `"at":`, `"release":`, "`pass`", "`fail`", "`later`", "`not run`", "/issues/new?title=", "&body="} {
		if !strings.Contains(rec, w) {
			t.Errorf("the Records section does not name %s", w)
		}
	}
	if !t.Failed() {
		t.Logf("outcomes go to %s (git-ignored, outside Claude Code's guarded directories)", path)
	}
}

// D38 (n.ops): what the setup skill says of the Omi itself comes from the release's omi skill,
// the file Plebian's agent answers from (n.firmware D9 holds that file to the pinned release):
// the setup skill names it, cites no Omi source of its own, takes every line about Omi's own
// app from it, and names only sections it has.
func TestSetupTakesOmiFactsFromTheOmiSkill(t *testing.T) {
	skill := readSkill(t)
	const omiSkill = "server/tools/skills/omi/SKILL.md"
	b, err := os.ReadFile(filepath.Join(top, omiSkill))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(skill, "`"+omiSkill+"`") {
		t.Errorf("the setup skill does not name the release's omi skill, %s", omiSkill)
	}
	if m := regexp.MustCompile(`omi@[0-9a-f]+|firmware/omi\.pin`).FindString(skill); m != "" {
		t.Errorf("the setup skill cites Omi's source itself (%s); its Omi facts come from the omi skill", m)
	}
	omiApp := regexp.MustCompile(`(?i)\bOmi's (own )?app\b`)
	for _, line := range strings.Split(skill, "\n") {
		if omiApp.MatchString(line) && !strings.Contains(strings.ToLower(line), "omi skill") {
			t.Errorf("a line about Omi's own app does not take it from the omi skill: %.100q", line)
		}
	}
	have := map[string]bool{}
	for _, h := range regexp.MustCompile(`(?m)^## (.+)$`).FindAllStringSubmatch(string(b), -1) {
		have[h[1]] = true
	}
	refs := regexp.MustCompile(`omi skill's \*\*([^*]+)\*\*`).FindAllStringSubmatch(skill, -1)
	if refs == nil {
		t.Error("the setup skill names no section of the omi skill")
	}
	for _, r := range refs {
		if !have[r[1]] {
			t.Errorf("the setup skill names the omi skill's **%s**, which it does not have", r[1])
		}
	}
}

// G298, G306 (handoff "What comes out"): mail, the calendar, the agent's browser, web research
// for the owner and text sending are gone whole, setup included, so neither the setup skill nor a
// first-run checklist names one: no step installs, connects or checks a part this release does
// not have, and a v0.1.3 record of such a check is history the skill leaves alone (its Records).
// shortcut: reads English names of the pulled parts; upgrade to the pulled setup cards' ids read
// from server/api once a pulled part is named in other words.
var pulled = regexp.MustCompile(`(?i)\b(e-?mail|mail|imap|smtp|calendar|ical(endar)?|chromium|playwright|poppler|live view|web search|web\.search|search_url|browser bundle|box's (own )?browser|agent's browser|text_send|mail_send|send(s|ing)? (a |the )?texts?|repl(y|ies) to (a |the )?texts?)\b`)

func TestSetupNamesNoPulledPart(t *testing.T) {
	files := []string{".claude/skills/setup/SKILL.md"}
	lists, _ := filepath.Glob(filepath.Join(top, "tests/probes/*/first_run_checklist.md"))
	for _, l := range lists {
		rel, _ := filepath.Rel(top, l)
		files = append(files, rel)
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(top, f))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if m := pulled.FindString(line); m != "" {
				t.Errorf("%s:%d names a pulled part (%q): %.100q", f, i+1, m, line)
			}
		}
	}
}

// Seam n.door->n.ops: the Claude step meets every word the door card's status can read. The
// words are the server's own (server/api/door.go: the card's two statuses and each Refusal
// constant); a reason the server gives that the skill does not name leaves the owner with a
// status nothing explains.
func TestSetupMeetsEveryDoorStatus(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(top, "server/api/door.go"))
	if err != nil {
		t.Fatal(err)
	}
	var words []string
	for _, m := range regexp.MustCompile("(?m)^\\s*\\w+\\s+Refusal\\s*=\\s*\"([^\"]+)\"").FindAllStringSubmatch(string(src), -1) {
		words = append(words, m[1])
	}
	if len(words) == 0 {
		t.Fatal("server/api/door.go declares no Refusal constant this test can read")
	}
	for _, status := range []string{"connected", "not connected"} {
		if !strings.Contains(string(src), `"`+status+`"`) {
			t.Fatalf("server/api/door.go's card no longer reads %q", status)
		}
		words = append(words, status)
	}
	step := section(readSkill(t), "8. Claude")
	for _, w := range words {
		if !strings.Contains(step, "`"+w+"`") {
			t.Errorf("the setup skill's Claude step does not name the door card's status `%s`", w)
		}
	}
	if !t.Failed() {
		t.Logf("%d statuses of the door card, each named in the Claude step", len(words))
	}
}
