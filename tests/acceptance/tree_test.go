package acceptance

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTreeReadsPastSkippedFile (n.proof D20): A01's snapshot skips a file among its churn
// (/swapfile) alone. fs.SkipDir returned for a file skips the rest of its directory, so on a
// box with /swapfile the snapshot read nothing from /sys onwards, /usr and /var among them,
// and A01 passed whatever install wrote there.
func TestTreeReadsPastSkippedFile(t *testing.T) {
	root := t.TempDir()
	swap, bin := filepath.Join(root, "swapfile"), filepath.Join(root, "usr", "bin", "plebian")
	os.MkdirAll(filepath.Dir(bin), 0o755)
	for _, f := range []string{swap, bin} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := tree(root, []string{swap}, "/opt/plebian-acc-")
	if _, ok := got[bin]; !ok {
		t.Fatalf("a skipped file hid what follows it in its directory: %s not read (read %d paths)", bin, len(got))
	}
	if _, ok := got[swap]; ok {
		t.Fatalf("a skipped file was read: %s", swap)
	}
}

// Of the box's container store and of /var/backups only the files a host writer is known to
// rewrite are left out; what else is written there is install's to answer for (n.proof D86).
func TestHostCopiesLeftOutByName(t *testing.T) {
	root := t.TempDir()
	out := []string{"/var/lib/containers/storage/storage.lock", "/var/lib/containers/storage/overlay-layers/layers.lock",
		"/var/backups/dpkg.status.0", "/var/backups/dpkg.arch.0", "/var/backups/dpkg.diversions.0", "/var/backups/dpkg.statoverride.0",
		"/var/backups/alternatives.tar.0", "/var/backups/dpkg.status", "/var/backups/dpkg.status.1.gz", "/var/backups/dpkg.status.6.gz",
		"/var/backups/apt.extended_states.0"}
	in := []string{"/var/lib/containers/storage/overlay-layers/layers.json", "/var/lib/containers/storage/overlay-images/images.lock",
		"/var/backups/plebian.tar", "/var/backups/dpkg.status.7.gz", "/var/backups/dpkg.status.0.bak", "/var/backups/passwd.bak"}
	for _, f := range append(append([]string{}, out...), in...) {
		os.MkdirAll(filepath.Dir(root+f), 0o755)
		if err := os.WriteFile(root+f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	skip := []string{}
	for _, c := range churn {
		skip = append(skip, root+c)
	}
	got, _ := tree(root, skip, "/opt/plebian-acc-")
	for _, f := range out {
		if _, ok := got[root+f]; ok {
			t.Errorf("a host writer's file is compared: %s", f)
		}
	}
	for _, f := range in {
		if _, ok := got[root+f]; !ok {
			t.Errorf("a file no host writer is known to write is left out: %s", f)
		}
	}
}
