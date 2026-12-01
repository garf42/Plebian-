package acceptance

import (
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Trees that change on any running host, unrelated to what install writes.
var churn = []string{"/proc", "/sys", "/dev", "/run", "/tmp", "/var/tmp", "/var/log", "/var/cache", "/var/crash",
	"/var/lib/systemd/coredump", "/var/lib/apt", "/var/lib/dpkg", "/home", "/root", "/snap", "/mnt", "/media",
	"/var/lib/docker", "/var/lib/containerd", "/opt/hostedtoolcache", "/opt/runner", "/usr/share/rust", "/swapfile",
	"/var/lib/waagent", "/var/lib/cloud", "/var/lib/sudo", "/var/lib/private", "/var/lib/polkit-1",
	"/opt/hca"} // /opt/hca: the hosted runner's compute agent logs there (CI run 46562714227)

// What install may write outside its root: the two accounts and their linger flags, and
// the files of the system packages the box lacked (hostPackage's, removed before the run).
var allowed = []string{"/etc/passwd", "/etc/group", "/etc/shadow", "/etc/gshadow", "/etc/passwd-", "/etc/group-", "/etc/shadow-", "/etc/gshadow-",
	"/etc/.pwd.lock", "/var/lib/systemd/linger/plebian", "/var/lib/systemd/linger/plebian-tools", "/var/lib/systemd/linger"}

func snapshot(skip string) map[string]string {
	out := map[string]string{}
	filepath.WalkDir("/", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		for _, c := range churn {
			if p == c || strings.HasPrefix(p, c+"/") {
				return fs.SkipDir
			}
		}
		if strings.HasPrefix(p, "/opt/plebian-acc-") || p == skip || strings.HasPrefix(p, skip+"/") {
			return fs.SkipDir
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		if fi.IsDir() {
			// A directory's mtime moves with any entry in it; its entries are compared themselves.
			out[p] = "dir " + fi.Mode().String()
			return nil
		}
		out[p] = fmt.Sprintf("%v %d %d", fi.Mode(), fi.Size(), fi.ModTime().UnixNano())
		return nil
	})
	return out
}

func diff(a, b map[string]string) []string {
	var out []string
	for p, v := range b {
		if a[p] != v {
			out = append(out, p)
		}
	}
	for p := range a {
		if _, ok := b[p]; !ok {
			out = append(out, p+" (removed)")
		}
	}
	sort.Strings(out)
	return out
}

func outsideAllowed(paths []string, pkg map[string]bool) []string {
	var bad []string
	for _, p := range paths {
		q := strings.TrimSuffix(p, " (removed)")
		ok := pkg[q] && !strings.HasSuffix(p, " (removed)")
		for _, a := range allowed {
			if q == a {
				ok = true
			}
		}
		if !ok {
			bad = append(bad, p)
		}
	}
	return bad
}

// listeners returns the listening addresses of processes owned by the plebian accounts.
func listeners() []string {
	out, _ := sudo("ss", "-Hltnup").Output()
	var addrs []string
	for _, ln := range strings.Split(string(out), "\n") {
		f := strings.Fields(ln)
		if len(f) < 6 || !strings.Contains(ln, "pid=") {
			continue
		}
		for _, part := range strings.Split(ln, "pid=")[1:] {
			pid, _ := strconv.Atoi(strings.SplitN(part, ",", 2)[0])
			st, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
			for _, s := range strings.Split(string(st), "\n") {
				if strings.HasPrefix(s, "Uid:") {
					uid := strings.Fields(s)[1]
					for _, u := range []string{"plebian", "plebian-tools"} {
						if id, _ := exec.Command("id", "-u", u).Output(); strings.TrimSpace(string(id)) == uid {
							addrs = append(addrs, f[4])
						}
					}
				}
			}
		}
	}
	return addrs
}

type canary struct {
	port int
	dir  string
	unit string
}

func startCanary(t testing.TB) canary {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	c := canary{port: port, dir: "/srv/plebian-canary", unit: "plebian-canary-acc"}
	runOut(t, sudo("mkdir", "-p", c.dir))
	runOut(t, sudo("sh", "-c", "echo canary > "+c.dir+"/index.html"))
	runOut(t, sudo("systemd-run", "--unit", c.unit, "python3", "-m", "http.server", "--bind", "127.0.0.1", strconv.Itoa(port), "--directory", c.dir))
	t.Cleanup(func() {
		sudo("systemctl", "stop", c.unit).Run()
		sudo("rm", "-rf", c.dir).Run()
	})
	Until(10*time.Second, func() bool { return c.alive() })
	return c
}

func (c canary) alive() bool {
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/", c.port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return strings.TrimSpace(string(b)) == "canary"
}

// hostPackage is one package install puts on a box that lacks it (pdftotext for the tools).
const hostPackage = "poppler-utils"

func pkgInstalled() bool {
	out, _ := exec.Command("dpkg-query", "-W", "-f=${Status}", hostPackage).Output()
	return strings.Contains(string(out), "install ok installed")
}

func pkgFiles() map[string]bool {
	out, _ := exec.Command("dpkg", "-L", hostPackage).Output()
	m := map[string]bool{}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		m[l] = true
	}
	return m
}

func apt(t testing.TB, args ...string) {
	cmd := exec.Command("sudo", append([]string{"-n", "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "-y", "-qq"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("apt-get %v: %v %s", args, err, out)
	}
}

type a01 struct {
	pkgRemoved, pkgAfterInstall, pkgAfterUninstall bool
	pkg                                            map[string]bool
	canary                                         canary
	before, during, after                          map[string]string
	listen                                         []string
	canaryDuring                                   bool
	canaryAfter                                    bool
	rootLeft                                       bool
	accountsLeft                                   []string
	version                                        bool
	commit                                         string
	// Uninstall, then install, on one box.
	reinstalled     bool     // a second install serves after the first's uninstall
	reinstallFailed string   // what the second install said when it failed
	inUseUninstall  string   // uninstall's error with a process userdel counts and kill -u misses
	inUseLeft       []string // accounts that uninstall left
	afterUnfinished bool     // an install serves over what an unfinished uninstall left
	unfinishedSaid  string   // what that install said when it failed
	oldLeft         []string // the unfinished install's processes still running after it
}

func init() {
	var st *a01
	register(Scenario{
		ID: "A01",
		Setup: func(t testing.TB) *H {
			st = &a01{canary: startCanary(t)}
			// The box lacks a package install needs: install must put it on, through apt.
			t.Cleanup(func() {
				if !pkgInstalled() {
					apt(t, "install", "--no-install-recommends", hostPackage)
				}
			})
			if pkgInstalled() {
				apt(t, "remove", hostPackage)
			}
			st.pkgRemoved = !pkgInstalled()
			st.before = snapshot(st.canary.dir)
			return &H{T: t}
		},
		Drive: func(h *H) {
			full := Install(h.T)
			*h = *full
			var v struct{ Commit string }
			st.version = h.Do("GET", "/v1/version", nil, &v, false) == 200
			st.commit = v.Commit
			st.during = snapshot(st.canary.dir)
			st.pkgAfterInstall, st.pkg = pkgInstalled(), pkgFiles()
			st.listen = listeners()
			st.canaryDuring = st.canary.alive()
			runOut(h.T, sudo(filepath.Join(h.Root, "bin", "plebian"), "uninstall", "--root", h.Root))
			time.Sleep(time.Second)
			st.after = snapshot(st.canary.dir)
			st.pkgAfterUninstall = pkgInstalled()
			st.canaryAfter = st.canary.alive()
			_, err := os.Stat(h.Root)
			st.rootLeft = err == nil
			for _, u := range []string{"plebian", "plebian-tools"} {
				if exec.Command("id", u).Run() == nil {
					st.accountsLeft = append(st.accountsLeft, u)
				}
			}
			h.Addr = "" // uninstalled: the version was checked above, while it served
			reinstall(h, st)
		},
		Assert: func(h *H, c *C) {
			c.Check("installed_and_serving", st.version && h.Root != "", "the installed server did not answer /v1/version")
			want := os.Getenv("PLEBIAN_COMMIT")
			c.Check("version_is_commit", want != "" && st.commit == want, "installed server reports %q, commit under test is %q", st.commit, want)
			c.Check("listens", len(st.listen) > 0, "no listening socket found for the plebian accounts")
			for _, a := range st.listen {
				host, _, _ := net.SplitHostPort(a)
				c.Check("listens_localhost_only", host == "127.0.0.1" || host == "::1" || host == "[::1]", "listens on %s", a)
			}
			c.Check("missing_package_installed", st.pkgRemoved && st.pkgAfterInstall, "%s removed before install %v, installed by it %v", hostPackage, st.pkgRemoved, st.pkgAfterInstall)
			c.Check("packages_left_on_uninstall", st.pkgAfterInstall && st.pkgAfterUninstall, "%s still there after uninstall: %v", hostPackage, st.pkgAfterUninstall)
			if st.during != nil {
				bad := outsideAllowed(diff(st.before, st.during), st.pkg)
				c.Check("writes_only_root_accounts_linger", len(bad) == 0, "install wrote outside its root: %v", bad)
				c.Check("canary_untouched_during", st.canaryDuring, "the canary service stopped answering on its port")
			}
			if st.after != nil {
				bad := outsideAllowed(diff(st.before, st.after), st.pkg)
				c.Check("uninstall_restores", len(bad) == 0, "after uninstall, changed: %v", bad)
				c.Check("canary_untouched_after", st.canaryAfter, "the canary stopped answering after uninstall")
				c.Check("root_removed", !st.rootLeft, "the root is still there")
				c.Check("accounts_removed", len(st.accountsLeft) == 0, "accounts left: %v", st.accountsLeft)
			} else {
				c.Check("uninstall_restores", false, "not uninstalled")
			}
			c.Check("reinstall_serves", st.reinstalled, "an install after the uninstall did not serve: %s", st.reinstallFailed)
			c.Check("uninstall_ends_every_process", st.reinstalled && st.inUseUninstall == "" && len(st.inUseLeft) == 0,
				"with a process run as the server's account (real uid) uninstall said %q and left %v", st.inUseUninstall, st.inUseLeft)
			c.Check("install_after_unfinished_uninstall", st.afterUnfinished && len(st.oldLeft) == 0,
				"over what an unfinished uninstall left: served %v (%s), its processes still running %v", st.afterUnfinished, st.unfinishedSaid, st.oldLeft)
		},
	})
}

// reinstall drives uninstall-then-install on one box, the way back for an owner who
// removed Plebian: a plain second install; an uninstall while a process userdel counts (real
// uid the server's account, effective root, as a setuid program the account ran is) is
// running, which a kill by effective uid misses; and an install over what an uninstall that
// did not finish leaves (the accounts and their running manager, the root gone).
func reinstall(h *H, st *a01) {
	t := h.T
	var again *H
	if st.reinstallFailed = Attempt(t, func(t testing.TB) { again = Install(t) }); st.reinstallFailed != "" {
		return
	}
	again.T = t
	st.reinstalled = again.Do("GET", "/v1/version", nil, nil, false) == 200
	u, err := user.Lookup("plebian")
	if err != nil {
		t.Fatalf("after the second install: %v", err)
	}
	holder := sudo("setpriv", "--ruid", u.Uid, "--euid", "0", "sleep", "infinity")
	if err := holder.Start(); err != nil {
		t.Fatalf("setpriv: %v", err)
	}
	// Reaped the moment it ends: a process that has ended but is not reaped keeps its uid in
	// /proc, and userdel counts it (run as root, this test is the holder's parent).
	held := make(chan struct{})
	go func() { holder.Wait(); close(held) }()
	t.Cleanup(func() { sudo("pkill", "-KILL", "-U", u.Uid).Run(); <-held })
	Until(10*time.Second, func() bool { return exec.Command("pgrep", "-U", u.Uid, "-x", "sleep").Run() == nil })
	if out, err := sudo(filepath.Join(again.Root, "bin", "plebian"), "uninstall", "--root", again.Root).CombinedOutput(); err != nil {
		st.inUseUninstall = strings.TrimSpace(string(out))
		t.Logf("uninstall with a process run as the server's account: %v %s", err, out)
	}
	for _, a := range []string{"plebian", "plebian-tools"} {
		if exec.Command("id", a).Run() == nil {
			st.inUseLeft = append(st.inUseLeft, a)
		}
	}
	sudo("pkill", "-KILL", "-U", u.Uid).Run()
	// What an uninstall whose userdel failed leaves: the root removed, the accounts and their
	// services still there.
	// An install refused over accounts the uninstall above left is that uninstall's failure.
	var left, next *H
	if st.unfinishedSaid = Attempt(t, func(t testing.TB) { left = Install(t) }); st.unfinishedSaid != "" {
		return
	}
	runOut(t, sudo("rm", "-rf", left.Root))
	if st.unfinishedSaid = Attempt(t, func(t testing.TB) { next = Install(t) }); st.unfinishedSaid == "" {
		next.T = t
		st.afterUnfinished = next.Do("GET", "/v1/version", nil, nil, false) == 200
	}
	out, _ := exec.Command("ps", "-eo", "args").Output()
	for _, ln := range strings.Split(string(out), "\n") {
		if strings.Contains(ln, left.Root+"/") {
			st.oldLeft = append(st.oldLeft, strings.TrimSpace(ln))
		}
	}
}

func TestA01(t *testing.T) { Run(t, "A01") }
