package ops

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
)

// tree lays files (path -> content) under dir.
func tree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, c := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// listing is every file under dir but run/, with its content.
func listing(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		rel, _ := filepath.Rel(dir, p)
		if err != nil || rel == "run" && fi.IsDir() {
			return filepath.SkipDir
		}
		if !fi.IsDir() {
			b, _ := os.ReadFile(p)
			out[rel] = string(b)
		}
		return nil
	})
	return out
}

func keys(m map[string]string) string {
	var ks []string
	for k, v := range m {
		ks = append(ks, k+"="+v)
	}
	sort.Strings(ks)
	return strings.Join(ks, " ")
}

var updatePaths = []string{"bin", "lib", "config.json", serverUnit, runnerUnit, "firmware"}

// A failed update's put-back leaves the kept paths exactly as they were: the files only the
// failed release carried (bin/plebian.real, a library, a firmware package the replaced program
// had none of) go with the rest of it, and run/previous goes once its files are back.
func TestRestoreIsExact(t *testing.T) {
	r := Root(t.TempDir())
	before := map[string]string{"bin/plebian": "v013", "bin/bwrap": "bw", "lib/a.so": "a", "config.json": "{}",
		serverUnit: "s", runnerUnit: "u", "data/store.db": "store", "secrets/secrets.json": "k"}
	tree(t, string(r), before)
	if _, err := keep(r, "old", updatePaths...); err != nil {
		t.Fatal(err)
	}
	tree(t, string(r), map[string]string{"bin/plebian": "#!/bin/sh", "bin/plebian.real": "new", "lib/a.so": "a2", "lib/b.so": "b",
		"lib/c.so.new": "half", "config.json": `{"tz":"x"}`, "firmware/omi.zip": "fw"})
	if err := restore(r, updatePaths); err != nil {
		t.Fatal(err)
	}
	if got, want := keys(listing(t, string(r))), keys(before); got != want {
		t.Fatalf("after the put-back the root holds\n %s\nnot as before\n %s", got, want)
	}
}

// An update cut off after its swap (an SSH drop, a power cut) leaves run/previous holding
// the replaced program; the next update's keep puts that back first and names its commit,
// never discarding the only copy for the half-new root.
func TestKeepAfterCutOffUpdate(t *testing.T) {
	r := Root(t.TempDir())
	tree(t, string(r), map[string]string{"bin/plebian": "v013", "lib/a.so": "a", "config.json": "{}"})
	if _, err := keep(r, "old", updatePaths...); err != nil {
		t.Fatal(err)
	}
	tree(t, string(r), map[string]string{"bin/plebian": "half", "bin/plebian.real": "new"})
	was, err := keep(r, "half-commit", updatePaths...)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(r.previous(), "bin", "plebian"))
	if _, real := os.Stat(r.P("bin", "plebian.real")); was != "old" || string(b) != "v013" || real == nil {
		t.Fatalf("the second keep: commit %q, run/previous/bin/plebian %q, bin/plebian.real left %v; want old, v013, gone", was, b, real == nil)
	}
}

// A release laid as root is root's, whoever unpacked it: the program, bubblewrap, the
// backup tool and the libraries are what root runs through sudo. keep and restore keep owners.
func TestReleaseLaidAsRootIsRoots(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root to own files as another account")
	}
	rel, r := t.TempDir(), Root(t.TempDir())
	tree(t, rel, map[string]string{"bin/plebian": "new", "lib/a.so": "a"})
	tree(t, string(r), map[string]string{"bin/plebian": "old"})
	for _, f := range []string{"bin/plebian", "lib/a.so"} {
		os.Chown(filepath.Join(rel, f), 1000, 1000)
	}
	os.Chown(r.P("bin", "plebian"), 1001, 1001)
	if _, err := keep(r, "", program...); err != nil {
		t.Fatal(err)
	}
	if err := swapIn(rel, string(r), false, program...); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"bin/plebian", "lib/a.so"} {
		fi, _ := os.Stat(r.P(f))
		if st := fi.Sys().(*syscall.Stat_t); st.Uid != 0 || st.Gid != 0 {
			t.Errorf("%s laid as root is owned by %d:%d, the unpacker's; want 0:0", f, st.Uid, st.Gid)
		}
	}
	if err := restore(r, program); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(r.P("bin", "plebian"))
	if st := fi.Sys().(*syscall.Stat_t); st.Uid != 1001 {
		t.Errorf("bin/plebian put back is owned by %d; it was 1001's", st.Uid)
	}
}
