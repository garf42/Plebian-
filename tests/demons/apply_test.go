// Package demons holds the demons (one patch each) that the workflows install to see their
// kill tests go red: .github/workflows/demons.yml the acceptance-level ones and those whose
// kill test is a module's Go test or firmware/build.sh, app.yml n.proof D26, D27, D33 and
// n.firmware D12 (the app's seam against the server under test), probes.yml n.proof D31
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

// Every demon is installed by a workflow under .github/workflows, which names its patch: a
// patch no workflow installs is seen red only where someone ran it by hand (n.loop D19,
// n.firmware D12 and n.proof D31 were, at 2f31dde: n.proof D40).
func TestEveryDemonInstalled(t *testing.T) {
	patches, _ := filepath.Glob("*.patch")
	wfs, _ := filepath.Glob("../../.github/workflows/*.yml")
	var all strings.Builder
	for _, w := range wfs {
		b, err := os.ReadFile(w)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	if len(wfs) == 0 || len(patches) == 0 {
		t.Fatal("no workflows or no demons here")
	}
	for _, p := range patches {
		// the name whole: n.proof-D2 is not installed by a row for n.proof-D25
		if !regexp.MustCompile(regexp.QuoteMeta(strings.TrimSuffix(p, ".patch")) + `\b`).MatchString(all.String()) {
			t.Errorf("%s is installed by no workflow under .github/workflows", p)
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
