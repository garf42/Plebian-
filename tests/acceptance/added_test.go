package acceptance

import (
	"os"
	"os/exec"
	"testing"
)

// TestAddedKeepsToWhatTheBoxLacks (n.proof D22): A01 allows outside the root the files of a
// package install put on only when apt resolves that package for what the box lacks; any
// other package install adds is beyond it, its files not allowed. A path dpkg lists under a
// directory that resolves elsewhere (merged /usr: /bin is usr/bin) counts at the path the
// walk reads. The box's own dpkg stands in: dpkg and bash, taken out of "before" as if
// install had put them on.
func TestAddedKeepsToWhatTheBoxLacks(t *testing.T) {
	if _, err := exec.LookPath("dpkg-query"); err != nil {
		t.Skip("no dpkg on this box")
	}
	before := installedPkgs()
	delete(before, "dpkg")
	delete(before, "bash")
	if a := added(before, map[string]bool{"bash": true}); a.has("/usr/bin/dpkg") || len(a.beyond) != 1 || a.beyond[0] != "dpkg" {
		t.Fatalf("a package apt does not resolve for what the box lacks counted as install's: /usr/bin/dpkg allowed %v; beyond %v; added %v", a.has("/usr/bin/dpkg"), a.beyond, a.names)
	}
	a := added(before, map[string]bool{"dpkg": true, "bash": true})
	if !a.has("/usr/bin/dpkg") || len(a.beyond) != 0 {
		t.Fatalf("a package the box lacks: /usr/bin/dpkg allowed %v; beyond %v", a.has("/usr/bin/dpkg"), a.beyond)
	}
	if l, err := os.Readlink("/bin"); err == nil && l == "usr/bin" && !a.has("/usr/bin/bash") {
		t.Fatalf("on a merged-/usr box, bash's /bin/bash is not allowed where the walk reads it, /usr/bin/bash")
	}
}
