package acceptance

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// a20Mark is the file each candidate carries beside its binary (plebian/bin/<a20Mark>),
// holding that candidate's own mark: swapIn lays every file of the release's bin/ into the
// root's, so the root holds the mark of the release it was last given, and the artifact
// installed holds none. The binary is the artifact's byte for byte, so the server a good
// candidate starts is the one it replaces.
const a20Mark = "a20-release"

// candidate writes a release tarball and its .sha256 where the server can read them: the
// artifact under test with mark in plebian/bin/<a20Mark>; broken keeps every command but
// makes `serve` fail, so the deploy's start fails.
func candidate(t testing.TB, mark string, broken bool) string {
	src, err := os.ReadFile(os.Getenv("PLEBIAN_ARTIFACT"))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	tw := tar.NewWriter(zw)
	var mtime time.Time
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		if h.Name == "plebian/bin/plebian" {
			mtime = h.ModTime
			if broken {
				h.Name = "plebian/bin/plebian.real"
				tw.WriteHeader(h)
				tw.Write(b)
				script := []byte("#!/bin/sh\ncase \"$1\" in serve) exit 1;; esac\nexec \"$(dirname \"$0\")/plebian.real\" \"$@\"\n")
				tw.WriteHeader(&tar.Header{Name: "plebian/bin/plebian", Mode: 0o755, Size: int64(len(script)), Typeflag: tar.TypeReg, ModTime: h.ModTime})
				tw.Write(script)
				continue
			}
		}
		tw.WriteHeader(h)
		tw.Write(b)
	}
	tw.WriteHeader(&tar.Header{Name: "plebian/bin/" + a20Mark, Mode: 0o644, Size: int64(len(mark)), Typeflag: tar.TypeReg, ModTime: mtime})
	tw.Write([]byte(mark))
	tw.Close()
	zw.Close()
	src = out.Bytes()
	p := fmt.Sprintf("/var/tmp/plebian-candidate-%d.tar.gz", time.Now().UnixNano())
	sum := sha256.Sum256(src)
	os.WriteFile(p, src, 0o644)
	os.WriteFile(p+".sha256", []byte(hex.EncodeToString(sum[:])+"  "+filepath.Base(p)+"\n"), 0o644)
	t.Cleanup(func() { os.Remove(p); os.Remove(p + ".sha256") })
	return p
}

// proc is the process answering on the server's port as the box shows it, not the server:
// its pid (ss), its start in seconds since boot (/proc/<pid>/stat's starttime over getconf's
// CLK_TCK), and the file it runs (/proc/<pid>/exe, which ends " (deleted)" once the file it
// was started from has been replaced).
type proc struct {
	PID   int
	Start float64
	Exe   string
}

var pidOf = regexp.MustCompile(`pid=(\d+)`)

func serving(h *H) proc {
	_, port, _ := net.SplitHostPort(h.Addr)
	out, _ := sudo("ss", "-Hltnp", "sport", "=", ":"+port).Output()
	m := pidOf.FindSubmatch(out)
	if m == nil {
		return proc{}
	}
	p := proc{}
	p.PID, _ = strconv.Atoi(string(m[1]))
	exe, _ := sudo("readlink", fmt.Sprintf("/proc/%d/exe", p.PID)).Output()
	p.Exe = strings.TrimSpace(string(exe))
	st, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", p.PID))
	tck, _ := exec.Command("getconf", "CLK_TCK").Output()
	hz, _ := strconv.ParseFloat(strings.TrimSpace(string(tck)), 64)
	// After the command's closing parenthesis the fields start at the 3rd; starttime is the 22nd (proc(5)).
	if i := bytes.LastIndexByte(st, ')'); i > 0 && hz > 0 {
		if f := strings.Fields(string(st[i+1:])); len(f) > 19 {
			ticks, _ := strconv.ParseFloat(f[19], 64)
			p.Start = ticks / hz
		}
	}
	return p
}

// uptime is the seconds since boot (/proc/uptime), the clock a process's start is read on.
func uptime() float64 {
	b, _ := os.ReadFile("/proc/uptime")
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return v
}

// release is what the root holds of the program, as the box shows it: the mark in its bin/
// (none for the artifact installed) and its binary's sha256.
func release(h *H) [2]string {
	m, _ := sudo("cat", filepath.Join(h.Root, "bin", a20Mark)).Output()
	s, _ := sudo("sha256sum", filepath.Join(h.Root, "bin", "plebian")).Output()
	sum := ""
	if f := strings.Fields(string(s)); len(f) > 0 {
		sum = f[0]
	}
	return [2]string{string(m), sum}
}

// Reconnect follows the server to the address it wrote after a restart.
func (h *H) Reconnect(d time.Duration) bool {
	return Until(d, func() bool {
		b, err := os.ReadFile(filepath.Join(h.Root, "run", "api.json"))
		if err != nil {
			return false
		}
		var a struct{ Addr string }
		if json.Unmarshal(b, &a) != nil || a.Addr == "" {
			return false
		}
		h.Addr = a.Addr
		st, err := h.Try("GET", "/v1/version", nil, nil, false)
		return err == nil && st == 200
	})
}

func (h *H) updatesStatus() string {
	var cards struct{ Cards []struct{ ID, Status string } }
	if st, err := h.Try("GET", "/v1/setup", nil, &cards, true); err != nil || st != 200 {
		return ""
	}
	for _, c := range cards.Cards {
		if c.ID == "updates" {
			return c.Status
		}
	}
	return ""
}

func init() {
	type a20 struct {
		before, afterDeploy, afterRollback []byte
		deployed, rolledBack               string
		commitAfterDeploy, commitAfterBack string
		signed, signedBroken               int
		// the box's own view: the process serving before, after the deploy and after the
		// rollback; the uptime each deploy was asked at; each candidate's mark; the root's
		// mark and binary before, after the deploy and after the rollback
		served, servedDeploy, servedBack proc
		askedGood, askedBad              float64
		markGood, markBad                string
		rootBefore, rootDeploy, rootBack [2]string
	}
	var st *a20
	commit := func(h *H) string {
		var v struct{ Commit string }
		h.Try("GET", "/v1/version", nil, &v, false)
		return v.Commit
	}
	waitStatus := func(h *H, prefix string) string {
		var s string
		Until(4*time.Minute, func() bool {
			h.Reconnect(5 * time.Second)
			s = h.updatesStatus()
			return strings.HasPrefix(s, prefix)
		})
		return s
	}
	register(Scenario{
		ID: "A20",
		Setup: func(t testing.TB) *H {
			st = &a20{}
			h := fresh(t)
			h.Model("anthropic", []map[string]any{{"match": "gravel", "reply": map[string]any{"text": "Wednesday, by the culvert."}}})
			return h
		},
		Drive: func(h *H) {
			h.Say("when is the gravel coming?")
			Until(60*time.Second, func() bool { return len(AgentMessages(h.Today())) > 0 })
			date := PageDate(h.Now())
			h.Do("GET", "/v1/days/"+date, nil, nil, true)
			st.before = append([]byte(nil), h.LastBody...)
			st.served, st.rootBefore = serving(h), release(h)
			st.markGood = fmt.Sprintf("good %d", time.Now().UnixNano())
			st.markBad = fmt.Sprintf("broken %d", time.Now().UnixNano())
			good, bad := candidate(h.T, st.markGood, false), candidate(h.T, st.markBad, true)
			st.askedGood = uptime()
			st.signed = h.Signed("/v1/admin/deploy", map[string]any{"candidate": good})
			st.deployed = waitStatus(h, "deployed")
			st.commitAfterDeploy = commit(h)
			st.servedDeploy, st.rootDeploy = serving(h), release(h)
			h.Do("GET", "/v1/days/"+date, nil, nil, true)
			st.afterDeploy = append([]byte(nil), h.LastBody...)
			st.askedBad = uptime()
			st.signedBroken = h.Signed("/v1/admin/deploy", map[string]any{"candidate": bad})
			st.rolledBack = waitStatus(h, "rolled back")
			h.Reconnect(60 * time.Second)
			st.commitAfterBack = commit(h)
			st.servedBack, st.rootBack = serving(h), release(h)
			h.Do("GET", "/v1/days/"+date, nil, nil, true)
			st.afterRollback = append([]byte(nil), h.LastBody...)
		},
		Assert: func(h *H, c *C) {
			want := os.Getenv("PLEBIAN_COMMIT")
			c.Check("page_has_reply", bytes.Contains(st.before, []byte("Wednesday, by the culvert.")), "the page before: %s", st.before)
			c.Check("deploy_signed", st.signed == 200 && st.signedBroken == 200, "signed deploys answered %d, %d", st.signed, st.signedBroken)
			c.Check("replayed_before_deploy", strings.Contains(st.deployed, "replayed") && !strings.Contains(st.deployed, "replayed 0 "), "updates card %q", st.deployed)
			held := bytes.Contains(st.before, []byte("Wednesday, by the culvert."))
			// The box's own view of the swap and the restart (n.ops D61): the server serving
			// after each deploy is a new process, started after that deploy was asked, from the
			// file now at the root's bin/plebian (no " (deleted)"), the root holding the good
			// candidate's mark and the binary that served before; after the rollback, a newer
			// process again, from that same release, the broken candidate's mark and script gone.
			bin := filepath.Join(h.Root, "bin", "plebian")
			fromGood := func(p proc, asked float64, root [2]string) bool {
				return p.PID != 0 && asked > 0 && p.Start >= asked && p.Exe == bin && st.markGood != "" && root[0] == st.markGood && root[1] != "" && root[1] == st.rootBefore[1]
			}
			swapped := fromGood(st.servedDeploy, st.askedGood, st.rootDeploy) && st.servedDeploy.PID != st.served.PID && st.rootBefore[0] == ""
			c.Check("deployed", strings.HasPrefix(st.deployed, "deployed") && st.commitAfterDeploy == want && held && bytes.Equal(st.before, st.afterDeploy) && swapped,
				"status %q, commit %s, the page held the reply %v, unchanged %v; serving pid %d, then %d (started %.2f s after boot, the deploy asked at %.2f) from %q; the root's mark %q, then %q (the candidate's %q), its binary %s, then %s",
				st.deployed, st.commitAfterDeploy, held, bytes.Equal(st.before, st.afterDeploy), st.served.PID, st.servedDeploy.PID, st.servedDeploy.Start, st.askedGood, st.servedDeploy.Exe, st.rootBefore[0], st.rootDeploy[0], st.markGood, st.rootBefore[1], st.rootDeploy[1])
			back := fromGood(st.servedBack, st.askedBad, st.rootBack) && st.servedBack.PID != st.servedDeploy.PID && st.askedBad > st.askedGood
			c.Check("rolled_back_on_failed_start", strings.HasPrefix(st.rolledBack, "rolled back") && st.commitAfterBack == want && held && bytes.Equal(st.before, st.afterRollback) && back,
				"status %q, commit %s, the page held the reply %v, unchanged %v; serving pid %d, then %d (started %.2f s after boot, the broken deploy asked at %.2f) from %q; the root's mark %q (the good candidate's %q, the broken one's %q), its binary %s (before the deploys %s)",
				st.rolledBack, st.commitAfterBack, held, bytes.Equal(st.before, st.afterRollback), st.servedDeploy.PID, st.servedBack.PID, st.servedBack.Start, st.askedBad, st.servedBack.Exe, st.rootBack[0], st.markGood, st.markBad, st.rootBack[1], st.rootBefore[1])
		},
	})
}

func TestA20(t *testing.T) { Run(t, "A20") }
