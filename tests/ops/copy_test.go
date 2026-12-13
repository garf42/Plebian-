package ops_test

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"plebian/server/config"
	"plebian/server/core"
	"plebian/server/ops"
	"plebian/server/store"
	"plebian/tests/kit"
)

// bundle is a release tarball holding files (name → body).
func bundle(t *testing.T, files map[string]string) []byte {
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	tw := tar.NewWriter(zw)
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	zw.Close()
	return b.Bytes()
}

// replayer is a stand-in program for both sides of an update's replay: it names its
// commit, and for `replay --pages <since> --store <file>` writes down the mode and size of
// the store copy it was handed, as the program replaying it sees them, and prints a page.
const replayer = `#!/bin/sh
case "$1" in
version) echo "plebian 0123456789abcdef";;
replay) stat -c '%a %s' "$5" >> "$PLEBIAN_COPY_SEEN"; echo "2026-12-02 page";;
esac
`

// watch stats path until stop is called, which returns how often it saw the file and the
// first mode other than 0600 it saw it at (0 for none).
func watch(path string) (stop func() (int, os.FileMode)) {
	done, out := make(chan struct{}), make(chan [2]int)
	go func() {
		n, bad := 0, 0
		for {
			select {
			case <-done:
				out <- [2]int{n, bad}
				return
			default:
			}
			if fi, err := os.Stat(path); err == nil {
				n++
				if m := fi.Mode().Perm(); m != 0o600 && bad == 0 {
					bad = int(m)
				}
			}
		}
	}()
	return func() (int, os.FileMode) { close(done); r := <-out; return r[0], os.FileMode(r[1]) }
}

// D40 (n.ops), n.store -> n.ops: the store is copied one way, Store.Snapshot, so every
// copy n.ops makes (the backup's stage, an update's replay) is the server account's alone
// from its first byte, like the store itself (TP-T2). The candidate the update replays reads
// a copy of mode 600, though the copy sits under run/, which the tools user may enter, and
// the server runs under a umask that keeps nothing back; no file of the server's but the
// store's own copies the store with VACUUM INTO; and each copy, watched while it is
// written, is never seen at another mode (a copy made its own way, then made 0600).
func TestStoreCopiedThroughSnapshot(t *testing.T) {
	vacuum := regexp.MustCompile(`(?i)VACUUM\s+INTO`)
	filepath.Walk("../../server", func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasPrefix(filepath.ToSlash(p), "../../server/store/") {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for n := 1; sc.Scan(); n++ {
			if line := strings.TrimSpace(sc.Text()); !strings.HasPrefix(line, "//") && vacuum.MatchString(line) {
				t.Errorf("%s:%d copies the store its own way: %s", p, n, line)
			}
		}
		return nil
	})

	r := ops.Root(t.TempDir())
	for _, d := range []string{"bin", "lib", "data/blobs", "run"} {
		os.MkdirAll(r.P(d), 0o755)
	}
	os.WriteFile(r.Bin(), []byte(replayer), 0o755)
	s := open(t, r)
	defer s.Close()
	// Bulk the store so each copy takes long enough to be watched.
	big := strings.Repeat("the gravel comes Wednesday by the culvert; ", 400)
	for i := 0; i < 2000; i++ {
		if err := s.SetSetting(ctx, fmt.Sprint("bulk ", i), big); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		sh := core.Sheet{Opener: core.ByOwner, Parts: []core.Part{{Kind: core.PartOwner, Writer: core.Owner, At: "2026-12-02T09:00:00Z", Text: []byte(fmt.Sprintf("note %d: the culvert pipe", i))}}}
		if _, err := s.Seal(ctx, sh, store.TurnMeta{At: "2026-12-02T09:00:00Z"}); err != nil {
			t.Fatal(err)
		}
	}
	tgz := bundle(t, map[string]string{"plebian/bin/plebian": replayer})
	cand := filepath.Join(t.TempDir(), "plebian-linux-amd64.tar.gz")
	os.WriteFile(cand, tgz, 0o644)
	sum := sha256.Sum256(tgz)
	os.WriteFile(cand+".sha256", []byte(hex.EncodeToString(sum[:])+"  plebian-linux-amd64.tar.gz\n"), 0o644)

	t.Setenv("PLEBIAN_COPY_SEEN", filepath.Join(t.TempDir(), "seen"))
	old := syscall.Umask(0)
	defer syscall.Umask(old)
	stop := watch(r.P("run", "candidate", "store.db"))
	_, commit, same, differ, err := ops.Prepare(ctx, r, s, cand, "2026-12-01")
	if n, bad := stop(); bad != 0 || n == 0 {
		t.Fatalf("the update's copy of the store, watched while it was written, was seen %d times, at %v: readable beyond the server's account before it was whole", n, bad)
	}
	if err != nil {
		t.Fatal(err)
	}
	if commit != "0123456789abcdef" || same != 1 || len(differ) != 0 {
		t.Fatalf("the replay of the stand-in candidate: commit %q, %d pages the same, %v differ", commit, same, differ)
	}
	seen, _ := os.ReadFile(os.Getenv("PLEBIAN_COPY_SEEN"))
	lines := strings.Split(strings.TrimSpace(string(seen)), "\n")
	if len(lines) != 2 {
		t.Fatalf("the running program and the candidate replayed %d copies: %q", len(lines), seen)
	}
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) != 2 || f[1] == "0" {
			t.Fatalf("a side of the replay read no copy of the store: %q", l)
		}
		if f[0] != "600" {
			t.Fatalf("the update replayed a copy of the store of mode %s, readable beyond the server's account (run/ is open to the tools user)", f[0])
		}
	}

	// The backup's stage: a stand-in restic writes down the mode of the store copy it is
	// handed to send, as restic would read it.
	os.Remove(os.Getenv("PLEBIAN_COPY_SEEN"))
	os.Remove(r.P("bin", "restic"))
	// restic runs with an environment of its own, so the stand-in names its record outright.
	os.WriteFile(r.P("bin", "restic"), []byte("#!/bin/sh\n[ \"$1\" = backup ] && stat -c '%a %s' \"$5/store.db\" >> "+os.Getenv("PLEBIAN_COPY_SEEN")+"\nexit 0\n"), 0o755)
	sec := &config.Secrets{Path: filepath.Join(t.TempDir(), "secrets.json")}
	sec.Set("backups", `{"key":"k","repos":["/nowhere"]}`)
	b := &ops.Backup{S: s, Root: r, Secrets: sec, Clock: kit.NewClock(time.Now())}
	stop = watch(r.P("run", "backup", "store.db"))
	err = b.Once(ctx)
	if n, bad := stop(); bad != 0 || n == 0 {
		t.Fatalf("the backup's copy of the store, watched while it was written, was seen %d times, at %v: readable beyond the server's account before it was whole", n, bad)
	}
	if err != nil {
		t.Fatal(err)
	}
	seen, _ = os.ReadFile(os.Getenv("PLEBIAN_COPY_SEEN"))
	if f := strings.Fields(string(seen)); len(f) != 2 || f[1] == "0" {
		t.Fatalf("the backup handed restic no copy of the store: %q", seen)
	} else if f[0] != "600" {
		t.Fatalf("the backup staged a copy of the store of mode %s, readable beyond the server's account", f[0])
	}
}
