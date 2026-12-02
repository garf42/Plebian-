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
