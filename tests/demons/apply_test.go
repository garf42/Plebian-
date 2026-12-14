// Package demons holds the demons (one patch each) that the workflows install to see their
// kill tests go red: .github/workflows/demons.yml the acceptance-level ones and those whose
// kill test is a module's Go test or firmware/build.sh, app.yml n.proof D26, D27, D33,
// n.firmware D12 (the app's seam against the server under test) and n.app_device D9 (the
// device layer's own test), probes.yml n.proof D31
// (the S3 probe against MinIO).
package demons

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every demon is installed by a workflow under .github/workflows, which names its patch at an
// install site: a patch no workflow installs is seen red only where someone ran it by hand
// (n.loop D19, n.firmware D12 and n.proof D31 were, at 2f31dde: n.proof D40). A name in a
// comment or a paths: filter installs nothing, nor does a glob that reads as a shorter name
// (n.proof-D2[67] is not n.proof-D2: n.proof D44).
func TestEveryDemonInstalled(t *testing.T) {
	patches, _ := filepath.Glob("*.patch")
	wfs, _ := filepath.Glob("../../.github/workflows/*.yml")
	if len(wfs) == 0 || len(patches) == 0 {
		t.Fatal("no workflows or no demons here")
	}
	have := map[string]bool{}
	for _, w := range wfs {
		b, err := os.ReadFile(w)
		if err != nil {
			t.Fatal(err)
		}
		for d := range installed(string(b)) {
			have[d] = true
		}
	}
	for _, p := range patches {
		if !have[strings.TrimSuffix(p, ".patch")] {
			t.Errorf("%s is installed by no workflow under .github/workflows", p)
		}
	}
}

var (
	comment   = regexp.MustCompile(`(?m)(^|\s)#(\s.*|)$`)
	pathsLine = regexp.MustCompile(`(?m)^\s*paths:.*$`)
	// an install site: a demons.yml matrix row (demon: X, or demon: [X, Y]), app.yml's red X,
	// a git apply of tests/demons/X.patch (git apply -R and --check put a flag first)
	matrixRow = regexp.MustCompile(`\bdemon:\s*(\[[^\]]*\]|[\w.-]+)`)
	redRow    = regexp.MustCompile(`(?m)^\s*red\s+([\w.-]+)`)
	applied   = regexp.MustCompile(`\bgit apply "?tests/demons/([\w.-]+)\.patch\b`)
	demonName = regexp.MustCompile(`[\w.-]+`)
)

// installed is the set of demons a workflow's text installs, read only at install sites.
func installed(wf string) map[string]bool {
	wf = pathsLine.ReplaceAllString(comment.ReplaceAllString(wf, ""), "")
	out := map[string]bool{}
	for _, m := range matrixRow.FindAllStringSubmatch(wf, -1) {
		for _, d := range demonName.FindAllString(m[1], -1) {
			out[d] = true
		}
	}
	for _, re := range []*regexp.Regexp{redRow, applied} {
		for _, m := range re.FindAllStringSubmatch(wf, -1) {
			out[m[1]] = true
		}
	}
	return out
}

// D44: the names a workflow holds outside an install site, and globs that read as a shorter
// name, install nothing (the verifier's mutants A and B against 5c6ce31's whole-text match).
func TestInstalledReadsInstallSites(t *testing.T) {
	for _, c := range []struct {
		name, wf string
		want     []string
	}{
		{"paths and comments only", "on:\n  push:\n    paths: ['tests/demons/n.firmware-D12.patch', 'tests/demons/n.proof-D31.patch']\n# red n.firmware-D12 in the app job\n      # n.proof D31: the probe\n      # git apply tests/demons/n.proof-D8.patch, then demon: n.proof-D7\n          go build # demon: n.proof-D6\n", nil},
		{"a glob of two", "    paths: ['tests/demons/n.proof-D2[67].patch']\n          red n.proof-D26 \"$X\" t.dart\n", []string{"n.proof-D26"}},
		{"a reversal", "          git apply -R tests/demons/n.proof-D31.patch\n", nil},
		{"every install site", "          - {demon: n.proof-D2, scenario: TestNonVacuity/A10}\n        demon: [n.firmware-D11, n.ops-D1]\n          red n.firmware-D12 \"$F\" t.dart # red n.proof-D9\n          git apply tests/demons/n.proof-D27.patch && go build\n          git apply tests/demons/n.proof-D31.patch && go build; built=$?\n",
			[]string{"n.proof-D2", "n.firmware-D11", "n.ops-D1", "n.firmware-D12", "n.proof-D27", "n.proof-D31"}},
	} {
		got := installed(c.wf)
		want := map[string]bool{}
		for _, d := range c.want {
			want[d] = true
		}
		if len(got) != len(want) {
			t.Errorf("%s: installed %v, want %v", c.name, got, c.want)
			continue
		}
		for d := range want {
			if !got[d] {
				t.Errorf("%s: installed %v, want %v", c.name, got, c.want)
			}
		}
	}
}

// Every demon still applies to the code it attacks: demons.yml runs only when a patch
// changes, so a patch the code has moved under would otherwise go unnoticed until then.
func TestEveryDemonApplies(t *testing.T) {
	patches, _ := filepath.Glob("*.patch")
	if len(patches) == 0 {
		t.Fatal("no demons here")
	}
	for _, p := range patches {
		abs, _ := filepath.Abs(p)
		if out, err := exec.Command("git", "-C", "../..", "apply", "--check", abs).CombinedOutput(); err != nil {
			t.Errorf("%s no longer applies: %s", p, out)
		}
	}
}

// A push that changes a kill test runs the demons under it. Every kill test, and what it
// reads beside the product (the kit, the fixtures, the scenarios' manifest, scripts and first
// reds), is under tests/, and the firmware job's is firmware/build.sh: demons.yml's push
// paths name tests/ and firmware/ whole, beside the workflow and the four files at the root a
// kill test is built from or lays into its artifact, exclude nothing, and every
// directory a matrix row names is under tests/ (n.proof D113). A change to the product alone
// runs none: its patches must still apply (TestEveryDemonApplies).
func TestKillTestChangeRunsTheDemons(t *testing.T) {
	wf, err := os.ReadFile("../../.github/workflows/demons.yml")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^on:\n  push:\n    paths: \[(.*)\]$`).FindSubmatch(wf)
	if m == nil {
		t.Fatal("demons.yml's push paths are not one bracketed line under on: push:")
	}
	paths := map[string]bool{}
	for _, p := range strings.Split(string(m[1]), ",") {
		p = strings.Trim(strings.TrimSpace(p), "'")
		if strings.HasPrefix(p, "!") {
			t.Errorf("demons.yml's push paths exclude %s: a kill test changed there runs no demon", p)
		}
		paths[p] = true
	}
	// go.mod and go.sum are what every kill test is built from; kill.sh lays LICENSE and
	// NOTICE.md into the artifact a scenario installs.
	for _, p := range []string{"tests/**", "firmware/**", "go.mod", "go.sum", "LICENSE", "NOTICE.md", ".github/workflows/demons.yml"} {
		if !paths[p] {
			t.Errorf("a push changing a kill test under %s does not run the demons workflow: its push paths are %s", p, m[1])
		}
	}
	rows := regexp.MustCompile(`(?m)^ +- \{demon: .*\}$`).FindAll(wf, -1)
	dirs := 0
	for _, r := range rows {
		if !strings.Contains(string(r), "dir:") {
			continue // its kill test is a scenario, in tests/acceptance
		}
		dirs++
		d := regexp.MustCompile(`, dir: ([^,}\s]+)\}$`).FindSubmatch(r)
		if d == nil || !strings.HasPrefix(string(d[1]), "tests/") || strings.Contains(string(d[1]), "..") {
			t.Errorf("the matrix row %s runs its kill test in a directory the push paths do not hold: not one under tests/", r)
		}
	}
	if len(rows) == 0 || dirs == 0 {
		t.Fatalf("read %d matrix rows, %d naming a dir: the pattern reads none", len(rows), dirs)
	}
	if n := strings.Count(string(wf), "dir: "); n != dirs {
		t.Errorf("demons.yml names a dir %d times, %d of them in matrix rows read here", n, dirs)
	}
	if !regexp.MustCompile(`(?m)^ +firmware/build\.sh `).Match(wf) {
		t.Error("the firmware job no longer runs firmware/build.sh: its kill test may have left firmware/")
	}
}
