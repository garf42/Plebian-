// Package demons holds the demons (one patch each) that the workflows install to see their
// kill tests go red: .github/workflows/demons.yml the acceptance-level ones and those whose
// kill test is a module's Go test or firmware/build.sh, app.yml n.proof D26, D27, D33 and
// n.firmware D12 (the app's seam against the server under test), probes.yml n.proof D31
// (the S3 probe against MinIO).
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
