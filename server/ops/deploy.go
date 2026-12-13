package ops

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"plebian/server/store"
)

// DeployState is what the deploy helper leaves for the server to read at its next start.
type DeployState struct {
	State   string `json:"state"` // deployed | rolled back | blocked
	Version string `json:"version"`
	Detail  string `json:"detail"`
	At      string `json:"at"`
}

func (r Root) deployFile() string { return r.P("run", "deploy.json") }

// ReadDeploy is the helper's last word: the newest deploy's outcome.
func ReadDeploy(r Root) (DeployState, bool) {
	b, err := os.ReadFile(r.deployFile())
	if err != nil {
		return DeployState{}, false
	}
	var d DeployState
	return d, json.Unmarshal(b, &d) == nil
}

// LastDeployed is when a deploy last succeeded (zero before the first).
func LastDeployed(r Root) time.Time {
	b, _ := os.ReadFile(r.P("run", "deployed-at"))
	t, _ := time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
	return t
}

// WriteDeploy records a deploy's outcome (the server writes "blocked" itself).
func WriteDeploy(r Root, d DeployState) { writeDeploy(r, d) }

func writeDeploy(r Root, d DeployState) {
	d.At = time.Now().UTC().Format(time.RFC3339)
	b, _ := json.Marshal(d)
	os.WriteFile(r.deployFile(), b, 0o600)
}

// readSource reads a release file from an absolute path or an https URL.
func readSource(ctx context.Context, p string) ([]byte, error) {
	if strings.HasPrefix(p, "https://") {
		req, err := http.NewRequestWithContext(ctx, "GET", p, nil)
		if err != nil {
			return nil, err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("%s answered %d", p, resp.StatusCode)
		}
		return store.ReadAllLimit(resp.Body, 1<<30)
	}
	if !filepath.IsAbs(p) {
		return nil, errors.New("a candidate is an absolute path or an https URL")
	}
	return os.ReadFile(p)
}

// publishedSum is the sha256 published beside a release file (<src>.sha256).
func publishedSum(ctx context.Context, src string) (string, error) {
	sum, err := readSource(ctx, src+".sha256")
	if err != nil {
		return "", fmt.Errorf("the candidate's sha256: %w", err)
	}
	f := strings.Fields(string(sum))
	if len(f) == 0 {
		return "", errors.New("the candidate's sha256 is empty")
	}
	return f[0], nil
}

// fetchCandidate reads a release tarball from a path or an https URL and checks it
// against the sha256 published beside it (<candidate>.sha256).
func fetchCandidate(ctx context.Context, src string) ([]byte, error) {
	tgz, err := readSource(ctx, src)
	if err != nil {
		return nil, err
	}
	want, err := publishedSum(ctx, src)
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(tgz)
	if want != hex.EncodeToString(h[:]) {
		return nil, errors.New("the candidate does not match its sha256")
	}
	return tgz, nil
}

// unpack extracts a release tarball (plebian/bin, plebian/lib) under dir.
func unpack(tgz []byte, dir string) error {
	zr, err := gzip.NewReader(bytes.NewReader(tgz))
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(h.Name)
		if filepath.IsAbs(name) || strings.HasPrefix(name, "..") {
			return fmt.Errorf("refused path %q in the candidate", h.Name)
		}
		p := filepath.Join(dir, name)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(h.Mode)&0o755)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, io.LimitReader(tr, h.Size)); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		}
	}
}

func pages(bin, lib, storeFile, since string) (string, error) {
	cmd := exec.Command(bin, "replay", "--pages", since, "--store", storeFile)
	cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+lib)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s replay: %v: %s", bin, err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

// Prepare fetches and unpacks a candidate, then replays every page and request since the
// last deploy (PL-06) with the running program and with the candidate on one snapshot of
// the store: each page as served, each exchange's opening request as the owner lived it
// (Loop.Requests). It returns the candidate's directory, its commit, how many pages and
// requests matched and those that differ (a page by its day, a request as "turn <n>"); a
// difference blocks the deploy until the owner approves it (Brief).
func Prepare(ctx context.Context, r Root, s *store.Store, candidate, since string) (string, string, int, []string, error) {
	tgz, err := fetchCandidate(ctx, candidate)
	if err != nil {
		return "", "", 0, nil, err
	}
	dir := r.P("run", "candidate")
	os.RemoveAll(dir)
	if err := unpack(tgz, dir); err != nil {
		return "", "", 0, nil, err
	}
	cbin, clib := filepath.Join(dir, "plebian", "bin", "plebian"), filepath.Join(dir, "plebian", "lib")
	vc := exec.Command(cbin, "version")
	vc.Env = append(os.Environ(), "LD_LIBRARY_PATH="+clib)
	vo, err := vc.Output()
	if err != nil {
		return "", "", 0, nil, fmt.Errorf("the candidate's version: %w", err)
	}
	commit := ""
	if f := strings.Fields(string(vo)); len(f) > 1 {
		commit = f[1]
	}
	snap := filepath.Join(dir, "store.db")
	if err := s.Snapshot(ctx, snap); err != nil {
		return "", "", 0, nil, err
	}
	defer os.Remove(snap)
	now, err := pages(r.Bin(), r.P("lib"), snap, since)
	if err != nil {
		return "", "", 0, nil, err
	}
	next, err := pages(cbin, clib, snap, since)
	if err != nil {
		return "", "", 0, nil, err
	}
	// Each line names a page ("<date> <sha>") or a request ("turn <n> <sha>", then
	// " lived <sha>" when its rebuild is not the request the owner lived); a line either
	// program prints that the other does not print the same differs, and so does a request
	// the running program marks as not lived, whatever the candidate prints.
	label := func(l string) string {
		f := strings.Fields(l)
		if len(f) > 1 && f[0] == "turn" {
			return f[0] + " " + f[1]
		}
		if len(f) > 0 {
			return f[0]
		}
		return l
	}
	lines := func(out string) (map[string]string, []string) {
		m, order := map[string]string{}, []string(nil)
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				if _, seen := m[label(l)]; !seen {
					order = append(order, label(l))
				}
				m[label(l)] = l
			}
		}
		return m, order
	}
	a, order := lines(now)
	b, border := lines(next)
	var differ []string
	same := 0
	for _, k := range order {
		if a[k] == b[k] && !strings.Contains(a[k], " lived ") {
			same++
		} else {
			differ = append(differ, k)
		}
	}
	for _, k := range border {
		if _, ok := a[k]; !ok {
			differ = append(differ, k)
		}
	}
	return dir, commit, same, differ, nil
}

// Deploy hands the swap to a transient unit of the server's own user manager, so the
// swap outlives the server it restarts.
func Deploy(r Root, dir, expect string, replayed int) error {
	bin := filepath.Join(dir, "plebian", "bin", "plebian")
	cmd := ownManager(exec.Command("systemd-run", "--user", "--collect", "--unit", fmt.Sprintf("plebian-deploy-%d", time.Now().Unix()),
		"--setenv=LD_LIBRARY_PATH="+filepath.Join(dir, "plebian", "lib"),
		bin, "deploy-helper", "--root", string(r), "--from", filepath.Join(dir, "plebian"), "--expect", expect, "--replayed", fmt.Sprint(replayed)))
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("systemd-run as uid %d: %v: %s", os.Geteuid(), err, strings.TrimSpace(out.String()))
	}
	return nil
}

// ownManager points a systemctl or systemd-run call at this account's own user manager:
// its runtime directory by uid, not whatever the environment carried in.
func ownManager(cmd *exec.Cmd) *exec.Cmd {
	rt := fmt.Sprintf("/run/user/%d", os.Geteuid())
	env := []string{"XDG_RUNTIME_DIR=" + rt, "DBUS_SESSION_BUS_ADDRESS=unix:path=" + rt + "/bus"}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "XDG_RUNTIME_DIR=") && !strings.HasPrefix(kv, "DBUS_SESSION_BUS_ADDRESS=") {
			env = append(env, kv)
		}
	}
	cmd.Env = env
	return cmd
}

// program is what a release lays in a root and a deploy or an update swaps: the files of its
// bin/ and lib/.
var program = []string{"bin", "lib"}

// swapIn lays each of paths (relative to both trees: a directory's own files, or one file)
// from the tree at from into the tree at root, each file whole (written beside, then renamed
// over), with its mode. With own, run as root, each keeps its owner (keep and restore: the
// root's own files to run/previous and back); without, a file is the laying account's (a
// release laid by root is root's, whoever unpacked it). A path from does not hold is skipped.
func swapIn(from, root string, own bool, paths ...string) error {
	for _, p := range paths {
		fi, err := os.Stat(filepath.Join(from, p))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		files := []string{p}
		if fi.IsDir() {
			ents, err := os.ReadDir(filepath.Join(from, p))
			if err != nil {
				return err
			}
			files = nil
			for _, e := range ents {
				if !e.IsDir() && !strings.HasSuffix(e.Name(), ".new") {
					files = append(files, filepath.Join(p, e.Name()))
				}
			}
		}
		for _, f := range files {
			src, dst := filepath.Join(from, f), filepath.Join(root, f)
			fi, err := os.Stat(src)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := copyFile(src, dst, fi.Mode()&0o755); err != nil {
				return err
			}
			if st, ok := fi.Sys().(*syscall.Stat_t); ok && own && os.Geteuid() == 0 {
				if err := os.Lchown(dst, int(st.Uid), int(st.Gid)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (r Root) previous() string { return r.P("run", "previous") }

// keptFile is keep's record in run/previous, written once all it kept is there.
const keptFile = "kept.json"

type kept struct {
	Commit string   `json:"commit"`
	Paths  []string `json:"paths"`
}

// keep copies paths of the root into run/previous with their owners, which a start that
// fails puts back (restore), and records them and commit, the program that held them. A record
// already there is a keep whose update or deploy never finished (cut off before its start
// was seen): what it kept goes back first, and its commit is the one returned. The server
// settles nothing while run/previous exists (Settle).
func keep(r Root, commit string, paths ...string) (string, error) {
	prev := r.previous()
	if b, err := os.ReadFile(filepath.Join(prev, keptFile)); err == nil {
		var k kept
		if err := json.Unmarshal(b, &k); err != nil {
			return "", fmt.Errorf("%s: %w", filepath.Join(prev, keptFile), err)
		}
		if err := restore(r, k.Paths); err != nil {
			return "", fmt.Errorf("an update that did not finish left %s; putting it back: %w", prev, err)
		}
		commit = k.Commit
	}
	if err := os.RemoveAll(prev); err != nil {
		return "", err
	}
	if err := os.MkdirAll(prev, 0o755); err != nil {
		return "", err
	}
	if err := swapIn(string(r), prev, true, paths...); err != nil {
		return "", err
	}
	b, _ := json.Marshal(kept{commit, paths})
	return commit, os.WriteFile(filepath.Join(prev, keptFile), b, 0o644)
}

// restore puts what keep kept back in the root exactly: each kept file as it was, with its
// owner, and under a kept path whatever keep did not see goes (a file only the failed release
// carried, a directory the replaced program had none of).
func restore(r Root, paths []string) error {
	prev := r.previous()
	for _, p := range paths {
		fi, err := os.Stat(filepath.Join(prev, p))
		if os.IsNotExist(err) {
			if err := os.RemoveAll(filepath.Join(string(r), p)); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if !fi.IsDir() {
			continue
		}
		ents, _ := os.ReadDir(filepath.Join(string(r), p))
		for _, e := range ents {
			if _, err := os.Lstat(filepath.Join(prev, p, e.Name())); !e.IsDir() && os.IsNotExist(err) {
				if err := os.Remove(filepath.Join(string(r), p, e.Name())); err != nil {
					return err
				}
			}
		}
	}
	return swapIn(prev, string(r), true, paths...)
}

// answers is the commit the server named in run/api.json reports (/v1/version); ok is false
// when none answers within d.
func answers(r Root, d time.Duration) (string, bool) {
	b, err := os.ReadFile(r.APIFile())
	if err != nil {
		return "", false
	}
	var a struct{ Addr string }
	if json.Unmarshal(b, &a) != nil || a.Addr == "" {
		return "", false
	}
	resp, err := (&http.Client{Timeout: d}).Get("http://" + a.Addr + "/v1/version")
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	var v struct{ Commit string }
	json.NewDecoder(resp.Body).Decode(&v)
	return v.Commit, true
}

func started(r Root, expect string, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if c, ok := answers(r, time.Until(deadline)); ok && (expect == "" || c == expect) {
			return true
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}

// DeployHelper keeps the running program, puts the candidate's in its place, restarts
// the server and waits for it; a failed start puts the kept program back.
func DeployHelper(r Root, from, expect string, replayed int) error {
	if _, err := keep(r, "", program...); err != nil {
		return err
	}
	restart := func() error {
		os.Remove(r.APIFile())
		// A program that keeps failing hits systemd's start limit; clear it first.
		ownManager(exec.Command("systemctl", "--user", "reset-failed", "plebian.service")).Run()
		return ownManager(exec.Command("systemctl", "--user", "restart", "plebian.service")).Run()
	}
	version := strings.TrimSpace(expect)
	if err := swapIn(from, string(r), false, program...); err == nil {
		restart()
		if started(r, expect, 60*time.Second) {
			writeDeploy(r, DeployState{State: "deployed", Version: version, Detail: fmt.Sprintf("replayed %d pages and requests identical", replayed)})
			os.WriteFile(r.P("run", "deployed-at"), []byte(time.Now().UTC().Format(time.RFC3339)), 0o600)
			os.RemoveAll(r.previous())
			return nil
		}
	}
	if err := restore(r, program); err != nil {
		return err
	}
	os.RemoveAll(r.previous())
	writeDeploy(r, DeployState{State: "rolled back", Version: version, Detail: "the candidate did not start; the previous program is back"})
	return restart()
}
