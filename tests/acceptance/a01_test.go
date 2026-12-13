package acceptance

import (
	"errors"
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

// Trees that change on any running host, unrelated to what install writes; and the state apt
// and dpkg keep for every package.
var churn = []string{"/proc", "/sys", "/dev", "/run", "/tmp", "/var/tmp", "/var/log", "/var/cache", "/var/crash",
	"/var/lib/systemd/coredump", "/var/lib/apt", "/var/lib/dpkg", "/home", "/root", "/snap", "/mnt", "/media",
	"/var/lib/docker", "/var/lib/containerd", "/opt/hostedtoolcache", "/opt/runner", "/usr/share/rust", "/swapfile",
	"/var/lib/waagent", "/var/lib/cloud", "/var/lib/sudo", "/var/lib/private", "/var/lib/polkit-1",
	"/opt/hca", // the hosted runner's compute agent logs there (CI run 46562714227)
	// systemd's stamps for system timers with Persistent= (systemd.timer(5)), touched when any
	// system timer fires (CI run 46862703043, arm64: stamp-fstrim.timer); Plebian's timers are
	// the accounts' user units, whose stamps stay under their homes
	"/var/lib/systemd/timers",
	// Ubuntu Pro client's state: its private apt root (apt-esm) that esm-cache.service refreshes
	// when stale, started without waiting by apt's APT::Update::Pre-Invoke hook, and ua-timer's
	// (CI run 46862713998, amd64: apt-esm/var/cache/apt/pkgcache.bin, its lists)
	"/var/lib/ubuntu-advantage",
	// the two lock files a process rewrites when it shuts the box's container store down
	// (containers/storage store.Shutdown: its last-writer token into both); which process did
	// was not seen. The rest of the store is compared (CI runs 47224302752, arm64; 47230722347,
	// amd64; 47230675877, both)
	"/var/lib/containers/storage/storage.lock", "/var/lib/containers/storage/overlay-layers/layers.lock"}

// The copies the box's own daily jobs keep of its package databases, trees that are churn
// above: dpkg-db-backup's of /var/lib/dpkg (its timer at 00:00; CI run 47230722347, amd64,
// across 00:00 UTC: the five .0 files) and apt.systemd.daily's of apt's extended_states (from
// its script; not yet seen in a run). Each is copied under its own name, then cycled by
// savelog -c 7: .0, and .1.gz to .6.gz. Anything else under /var/backups is compared.
func init() {
	for _, n := range []string{"dpkg.arch", "dpkg.status", "dpkg.diversions", "dpkg.statoverride", "alternatives.tar", "apt.extended_states"} {
		churn = append(churn, "/var/backups/"+n, "/var/backups/"+n+".0")
		for c := 1; c < 7; c++ {
			churn = append(churn, fmt.Sprintf("/var/backups/%s.%d.gz", n, c))
		}
	}
}

// What install may write outside its root: the two accounts and their linger flags.
var allowed = []string{"/etc/passwd", "/etc/group", "/etc/shadow", "/etc/gshadow", "/etc/passwd-", "/etc/group-", "/etc/shadow-", "/etc/gshadow-",
	"/etc/.pwd.lock", "/var/lib/systemd/linger/plebian", "/var/lib/systemd/linger/plebian-tools", "/var/lib/systemd/linger"}

// snapshot is tree of / walked as root: CI's runner, not root, would walk past every directory
// only root may search, unseen (n.proof D48).
func snapshot(t testing.TB, skip ...string) map[string]string {
	return rootTree(t, "/", append(append([]string{}, churn...), skip...), "/opt/plebian-acc-")
}

// packageState is the state of the packages already on the box: each /var/lib/<name> that
// dpkg says belongs to an installed package (dpkg-query -S), written by that package's own
// daemons and timers whatever install does (snapd's state.json, CI run 46871309925; Ubuntu
// Pro's apt-esm root). systemd's is left compared, since install acts through it (the
// accounts' linger flags; its timer stamps are churn). A directory no package owns, where
// install might keep state outside its root, is compared.
func packageState() []string { return packageStateIn("/var/lib") }

// packageStateIn is packageState over the directories in dir.
func packageStateIn(dir string) []string {
	ents, _ := os.ReadDir(dir)
	var out []string
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		if e.IsDir() && e.Name() != "systemd" && exec.Command("dpkg-query", "-S", p).Run() == nil {
			out = append(out, p)
		}
	}
	return out
}

// tree reads every path under root but those in skip (each a tree, or a file alone) and the
// trees whose path starts with prefix: each file's mode, size and mtime, each directory's
// mode; denied are the paths it was not let read. A skipped file returns nil: fs.SkipDir from
// a file skips the rest of its directory (n.proof D20: /swapfile hid /sys onwards, /usr and
// /var among them).
func tree(root string, skip []string, prefix string) (out map[string]string, denied []string) {
	out = map[string]string{}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrPermission) {
				denied = append(denied, p)
			}
			return nil // a path gone between its directory's read and its own
		}
		for _, c := range skip {
			if p == c || strings.HasPrefix(p, c+"/") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
		}
		if strings.HasPrefix(p, prefix) {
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
	return out, denied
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

// outsideAllowed is what of paths (a diff against the box before install) is not allowed.
func outsideAllowed(paths []string) []string {
	var bad []string
	for _, p := range paths {
		ok := false
		for _, a := range allowed {
			if strings.TrimSuffix(p, " (removed)") == a {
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

// accounts is which of Plebian's two accounts the box has.
func accounts() []string {
	var out []string
	for _, u := range []string{"plebian", "plebian-tools"} {
		if exec.Command("id", u).Run() == nil {
			out = append(out, u)
		}
	}
	return out
}

// beyondLoopback is what of addrs (host:port) listens past the loopback interface.
func beyondLoopback(addrs []string) []string {
	var out []string
	for _, a := range addrs {
		if host, _, _ := net.SplitHostPort(a); host != "127.0.0.1" && host != "::1" && host != "[::1]" {
			out = append(out, a)
		}
	}
	return out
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

// installedPkgs is every package dpkg shows installed, by the name dpkg -L takes, with its
// version.
func installedPkgs() map[string]string {
	out, _ := exec.Command("dpkg-query", "-W", "-f=${binary:Package}\t${Version}\t${Status}\n").Output()
	m := map[string]string{}
	for _, l := range strings.Split(string(out), "\n") {
		if f := strings.Split(l, "\t"); len(f) == 3 && f[2] == "install ok installed" {
			m[f[0]] = f[1]
		}
	}
	return m
}

// changedPkgs is what of before dpkg no longer shows at its version, and what it shows that
// before did not: a package install put on, took off or changed.
func changedPkgs(before, now map[string]string) []string {
	var out []string
	for name, v := range now {
		if before[name] != v {
			out = append(out, name)
		}
	}
	for name := range before {
		if _, ok := now[name]; !ok {
			out = append(out, name+" (removed)")
		}
	}
	sort.Strings(out)
	return out
}

type a01 struct {
	pkgsBefore, pkgsDuring map[string]string // what dpkg showed installed before install and while the server served, with versions
	canary                 canary
	before, during, after                          map[string]string
	state                                          []string // packageState, read before install
	listen                                         []string
	canaryBefore                                   bool // the canary answered before install
	canaryDuring                                   bool
	canaryAfter                                    bool
	rootDuring                                     bool     // the root was there while the server served
	accountsDuring                                 []string // the accounts there while the server served
	uninstalled                                    bool     // uninstall ran and said it was done
	rootLeft                                       bool
	accountsLeft                                   []string
	version                                        bool
	commit                                         string
	// Uninstall, then install, on one box.
	reinstalled     bool     // a second install serves after the first's uninstall
	reinstallFailed string   // what the second install said when it failed
	held            bool     // the holder process was seen running as the server's account before that uninstall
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
			st.pkgsBefore = installedPkgs()
			st.state = packageState()
			st.before = snapshot(t, append(st.state, st.canary.dir)...)
			st.canaryBefore = st.canary.alive()
			return &H{T: t}
		},
		Drive: func(h *H) {
			full := Install(h.T)
			*h = *full
			var v struct{ Commit string }
			st.version = h.Do("GET", "/v1/version", nil, &v, false) == 200
			st.commit = v.Commit
			st.during = snapshot(h.T, append(st.state, st.canary.dir)...)
			st.pkgsDuring = installedPkgs()
			st.listen = listeners()
			st.canaryDuring = st.canary.alive()
			_, err := os.Stat(h.Root)
			st.rootDuring = err == nil
			st.accountsDuring = accounts()
			runOut(h.T, sudo(filepath.Join(h.Root, "bin", "plebian"), "uninstall", "--root", h.Root))
			st.uninstalled = true
			time.Sleep(time.Second)
			st.after = snapshot(h.T, append(st.state, st.canary.dir)...)
			st.canaryAfter = st.canary.alive()
			_, err = os.Stat(h.Root)
			st.rootLeft = err == nil
			st.accountsLeft = accounts()
			h.Addr = "" // uninstalled: the version was checked above, while it served
			reinstall(h, st)
		},
		Assert: func(h *H, c *C) {
			c.Check("installed_and_serving", st.version && h.Root != "", "the installed server did not answer /v1/version")
			want := os.Getenv("PLEBIAN_COMMIT")
			c.Check("version_is_commit", want != "" && st.commit == want, "installed server reports %q, commit under test is %q", st.commit, want)
			c.Check("listens", len(st.listen) > 0, "no listening socket found for the plebian accounts")
			// Each prohibition below holds only together with the positive it presupposes, so an
			// empty store's run (TestNonVacuity) evaluates it and sees it red.
			c.Check("listens_localhost_only", len(st.listen) > 0 && len(beyondLoopback(st.listen)) == 0, "of %d listening sockets, on %v", len(st.listen), beyondLoopback(st.listen))
			c.Check("installs_no_system_package", st.rootDuring && len(st.pkgsBefore) > 0 && len(changedPkgs(st.pkgsBefore, st.pkgsDuring)) == 0,
				"root there while serving %v; dpkg showed %d packages before install; install changed %v", st.rootDuring, len(st.pkgsBefore), changedPkgs(st.pkgsBefore, st.pkgsDuring))
			// Outside the root, the accounts and their linger flags alone.
			outside := func(now map[string]string) []string {
				if now == nil {
					return nil // not snapshotted: the conjoined positive is what fails
				}
				return outsideAllowed(diff(st.before, now))
			}
			c.Check("writes_only_root_accounts_linger", st.rootDuring && len(outside(st.during)) == 0, "root there while serving %v; install wrote outside its root: %v", st.rootDuring, outside(st.during))
			c.Check("canary_untouched_during", st.canaryBefore && st.version && st.canaryDuring, "the canary answered before install %v; while the server served %v", st.canaryBefore, st.canaryDuring)
			c.Check("uninstall_restores", st.rootDuring && st.uninstalled && len(outside(st.after)) == 0, "root there while serving %v, uninstalled %v; after uninstall, changed: %v", st.rootDuring, st.uninstalled, outside(st.after))
			c.Check("canary_untouched_after", st.canaryBefore && st.uninstalled && st.canaryAfter, "the canary answered before install %v; uninstalled %v; answered after %v", st.canaryBefore, st.uninstalled, st.canaryAfter)
			c.Check("root_removed", st.rootDuring && st.uninstalled && !st.rootLeft, "root there while serving %v, uninstalled %v, there after %v", st.rootDuring, st.uninstalled, st.rootLeft)
			c.Check("accounts_removed", len(st.accountsDuring) == 2 && st.uninstalled && len(st.accountsLeft) == 0, "accounts while serving %v; uninstalled %v; left %v", st.accountsDuring, st.uninstalled, st.accountsLeft)
			c.Check("reinstall_serves", st.reinstalled, "an install after the uninstall did not serve: %s", st.reinstallFailed)
			c.Check("uninstall_ends_every_process", st.reinstalled && st.held && st.inUseUninstall == "" && len(st.inUseLeft) == 0,
				"with a process run as the server's account (real uid; seen running %v) uninstall said %q and left %v", st.held, st.inUseUninstall, st.inUseLeft)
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
	t.Cleanup(func() { killReal(u.Uid); <-held })
	st.held = Until(10*time.Second, func() bool {
		for _, p := range procs() {
			if p.ruid == u.Uid && p.name == "sleep" {
				return true
			}
		}
		return false
	})
	if out, err := sudo(filepath.Join(again.Root, "bin", "plebian"), "uninstall", "--root", again.Root).CombinedOutput(); err != nil {
		st.inUseUninstall = strings.TrimSpace(string(out))
		t.Logf("uninstall with a process run as the server's account: %v %s", err, out)
	}
	for _, a := range []string{"plebian", "plebian-tools"} {
		if exec.Command("id", a).Run() == nil {
			st.inUseLeft = append(st.inUseLeft, a)
		}
	}
	killReal(u.Uid)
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
	for _, p := range procs() {
		if strings.Contains(p.args, left.Root+"/") {
			st.oldLeft = append(st.oldLeft, p.args)
		}
	}
}

// process is a running process as /proc shows it: its real uid and name (status), and its
// command line (cmdline, its NULs as spaces).
type process struct {
	pid        int
	ruid, name string
	args       string
}

// procs reads /proc itself, as uninstall does (server/ops killUID): a box need not carry
// procps, and a bare Debian carries no pgrep, pkill or ps (CI run 47028965015, both pi jobs:
// the holder was never seen running).
func procs() []process {
	var ps []process
	ents, _ := os.ReadDir("/proc")
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", e.Name(), "status"))
		if err != nil {
			continue // ended since the listing
		}
		p := process{pid: pid}
		for _, ln := range strings.Split(string(b), "\n") {
			switch f := strings.Fields(ln); {
			case len(f) >= 2 && f[0] == "Name:":
				p.name = f[1]
			case len(f) >= 2 && f[0] == "Uid:":
				p.ruid = f[1]
			}
		}
		c, _ := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		p.args = strings.TrimSpace(strings.ReplaceAll(string(c), "\x00", " "))
		ps = append(ps, p)
	}
	return ps
}

// killReal kills every process whose real uid is uid, through the shell's own kill.
func killReal(uid string) {
	for _, p := range procs() {
		if p.ruid == uid {
			sudo("sh", "-c", "kill -KILL "+strconv.Itoa(p.pid)).Run()
		}
	}
}

func TestA01(t *testing.T) { Run(t, "A01") }
