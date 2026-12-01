// Package demons holds the acceptance-level demons (one patch each) that
// .github/workflows/demons.yml installs to see their kill tests go red.
package demons

import (
	"os/exec"
	"path/filepath"
	"testing"
)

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
