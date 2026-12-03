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
