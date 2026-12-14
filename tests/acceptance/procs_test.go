package acceptance

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// n.proof D45: A01 finds the processes it asserts on through /proc, not through procps. With
// only sh on PATH (a bare Debian box carries no pgrep, pkill or ps) a child this test starts
// is seen with its real uid, name and command line; and, as root, a holder shaped like
// A01's (real uid another's, effective root) is seen by that real uid and ended by killReal.
func TestProcsReadProc(t *testing.T) {
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip(err)
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip(err)
	}
	setpriv, _ := exec.LookPath("setpriv")
	bin := t.TempDir()
	if err := os.Symlink(sh, filepath.Join(bin, "sh")); err != nil {
		t.Fatal(err)
	}
	start := func(name string, args ...string) (*exec.Cmd, chan struct{}) {
		c := exec.Command(name, args...)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { c.Wait(); close(done) }()
		t.Cleanup(func() { c.Process.Kill(); <-done })
		return c, done
	}
	child, _ := start(sleep, "infinity")
	t.Setenv("PATH", bin)
	if _, err := exec.LookPath("pgrep"); err == nil {
		t.Fatal("pgrep is still on PATH")
	}
	seen := func(pid int) *process {
		for _, p := range procs() {
			if p.pid == pid {
				return &p
			}
		}
		return nil
	}
	// Start returns while the child's exec is under way: the kernel names the process before
	// it lays its arguments (server run 48048359982, pi (bookworm): name "sleep", args ""),
	// so the read waits for them, as the holder's waits for its uid.
	var p *process
	Until(10*time.Second, func() bool { p = seen(child.Process.Pid); return p == nil || p.args != "" })
	if p == nil {
		t.Fatalf("with no procps on PATH, the child %d is not seen running", child.Process.Pid)
	}
	if p.ruid != strconv.Itoa(os.Getuid()) || p.name != "sleep" || !strings.HasSuffix(p.args, "sleep infinity") {
		t.Fatalf("the child is seen as uid %q name %q args %q", p.ruid, p.name, p.args)
	}
	if os.Geteuid() != 0 || setpriv == "" {
		return // the holder needs root to take another real uid
	}
	uid := 59999 // a real uid no process runs as
	for inUse := true; inUse; {
		inUse = false
		for _, p := range procs() {
			if p.ruid == strconv.Itoa(uid) {
				inUse, uid = true, uid-1
			}
		}
	}
	holder, ended := start(setpriv, "--ruid", strconv.Itoa(uid), "--euid", "0", sleep, "infinity")
	if !Until(10*time.Second, func() bool {
		p := seen(holder.Process.Pid)
		return p != nil && p.ruid == strconv.Itoa(uid) && p.name == "sleep"
	}) {
		t.Fatalf("the holder (real uid %d, effective root) is not seen running as that uid: %+v", uid, seen(holder.Process.Pid))
	}
	killReal(strconv.Itoa(uid))
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("killReal left the holder running")
	}
	if seen(child.Process.Pid) == nil {
		t.Fatal("killReal ended a process of another real uid")
	}
}
