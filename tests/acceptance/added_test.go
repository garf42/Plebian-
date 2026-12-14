package acceptance

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestPackageStateIsNotInstalls (n.proof D24): A01 leaves out the state directories of the
// packages already on the box, which their own daemons write (snapd's state.json: CI run
// 46871309925), and nothing else: a directory no package owns is compared, and so is
// systemd's, through which install sets the accounts' linger flags. The unowned directory is
// made in a temporary directory, so the test runs as any user.
func TestPackageStateIsNotInstalls(t *testing.T) {
	if _, err := exec.LookPath("dpkg-query"); err != nil {
		t.Skip("no dpkg on this box")
	}
	d := t.TempDir()
	unowned := filepath.Join(d, "plebian-a01-unowned")
	if err := os.Mkdir(unowned, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := packageStateIn(d); len(got) != 0 {
		t.Fatalf("%v, which no package owns, is left out of A01's comparison: install could keep state there unseen", got)
	}
	owned := ""
	if ents, err := os.ReadDir("/var/lib"); err == nil {
		for _, e := range ents {
			p := filepath.Join("/var/lib", e.Name())
			if e.IsDir() && e.Name() != "systemd" && exec.Command("dpkg-query", "-S", p).Run() == nil {
				owned = p
				break
			}
		}
	}
	got := map[string]bool{}
	for _, p := range packageState() {
		got[p] = true
	}
	if got["/var/lib/systemd"] {
		t.Fatalf("/var/lib/systemd is left out of A01's comparison: a linger flag uninstall leaves would go unseen")
	}
	if owned == "" {
		t.Fatalf("no directory under /var/lib belongs to an installed package (dpkg owns /var/lib/dpkg on any Debian box)")
	}
	if !got[owned] {
		t.Fatalf("%s, which dpkg says an installed package owns, is compared: its daemons' writes turn A01 red", owned)
	}
}
