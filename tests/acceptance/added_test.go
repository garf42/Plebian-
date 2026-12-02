package acceptance

import (
	"os"
	"os/exec"
	"path/filepath"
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

// TestAddedRunsWithAptsHooks (n.proof D23): apt runs the box's configured hooks with every
// dpkg run, so once install added a package the box lacks, A01 allows the paths those hooks
// name and the paths named by the files they run (Ubuntu's update-notifier: CI run
// 46846796528); with nothing added apt never ran, and nothing of the hooks is allowed. A
// hook configured through APT_CONFIG, read before the box's own parts, stands in.
func TestAddedRunsWithAptsHooks(t *testing.T) {
	if _, err := exec.LookPath("apt-config"); err != nil {
		t.Skip("no apt on this box")
	}
	d := t.TempDir()
	script := filepath.Join(d, "motd-hook")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nstamp=\"/var/lib/plebian-a01-hook/written\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(d, "apt.conf")
	if err := os.WriteFile(conf, []byte(`DPkg::Post-Invoke {"touch /var/lib/plebian-a01-hook/stamp; `+script+` || true";};`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APT_CONFIG", conf)
	before := installedPkgs()
	delete(before, "bash")
	a := added(before, map[string]bool{"bash": true})
	for _, p := range []string{"/var/lib/plebian-a01-hook/stamp", "/var/lib/plebian-a01-hook/written"} {
		if !a.has(p) {
			t.Fatalf("install added %v, so apt ran its hooks, yet %s, which a hook writes, is not allowed", a.names, p)
		}
	}
	if n := added(installedPkgs(), map[string]bool{"bash": true}); n.has("/var/lib/plebian-a01-hook/stamp") {
		t.Fatalf("install added nothing, so apt never ran, yet a hook's path is allowed")
	}
}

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
