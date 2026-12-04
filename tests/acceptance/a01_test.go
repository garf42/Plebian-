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
	"regexp"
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

// What install may write outside its root: the two accounts and their linger flags; and the
// system packages the box lacks for what Plebian runs (addedPkgs).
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

// outsideAllowed is what of paths (a diff against the box before install) install may not
// have written: neither allowed nor a path of a package it added. A package's path counts
// while it is there, not as removed: uninstall leaves the packages.
func outsideAllowed(paths []string, added addedPkgs) []string {
	var bad []string
	for _, p := range paths {
		q := strings.TrimSuffix(p, " (removed)")
		ok := !strings.HasSuffix(p, " (removed)") && added.has(q)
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

// hostPackage is one package install puts on a box that lacks it (pdftotext for the tools).
const hostPackage = "poppler-utils"

func pkgInstalled() bool {
	out, _ := exec.Command("dpkg-query", "-W", "-f=${Status}", hostPackage).Output()
	return strings.Contains(string(out), "install ok installed")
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

// lacking is what the box lacks for what Plebian runs, as A01 installs it (no browser, so
// nothing of Playwright's list): the packages apt resolves for hostPackage asked for the way
// install asks (server/ops aptInstall: --no-install-recommends), new or upgraded, by name
// without architecture; apt's index refreshed first, as install refreshes it.
func lacking(t testing.TB) map[string]bool {
	apt(t, "update")
	return simulated(t, "install", "--no-install-recommends", hostPackage)["Inst"]
}

// simulated is what apt-get -s says it would do, by verb (Inst, Remv) and package.
func simulated(t testing.TB, args ...string) map[string]map[string]bool {
	out, err := exec.Command("apt-get", append([]string{"-s"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("apt-get -s %v: %v %s", args, err, out)
	}
	m := map[string]map[string]bool{"Inst": {}, "Remv": {}}
	for _, l := range strings.Split(string(out), "\n") {
		if f := strings.Fields(l); len(f) > 1 && m[f[0]] != nil {
			m[f[0]][f[1]] = true
		}
	}
	return m
}

// alone lists what only hostPackage keeps on the box: of its dependencies and what they
// recommend (apt-cache depends --recurse), those apt would remove with it (apt-get -s remove
// --auto-remove). apt weighs a package's recommends only while it installs that package, so
// a box that keeps hostPackage's libraries is offered none of theirs (CI demons run
// 47000472853: n.ops D39 added nothing on a runner that kept libpoppler and poppler-data).
func alone(t testing.TB) []string {
	out, err := exec.Command("apt-cache", "depends", "--recurse", "--no-suggests", "--no-conflicts", "--no-breaks", "--no-replaces", "--no-enhances", hostPackage).Output()
	if err != nil {
		t.Fatalf("apt-cache depends %s: %v", hostPackage, err)
	}
	closure := map[string]bool{}
	for _, l := range strings.Split(string(out), "\n") {
		if l != "" && l[0] != ' ' && l[0] != '<' {
			closure[strings.TrimSpace(l)] = true
		}
	}
	var names []string
	for name := range simulated(t, "remove", "--auto-remove", hostPackage)["Remv"] {
		if name != hostPackage && closure[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// offered lists what apt would put on with hostPackage's recommends beyond what the box
// lacks for it: what an install that asks for recommends would add (n.ops D39).
func offered(t testing.TB, lacking map[string]bool) []string {
	var names []string
	for name := range simulated(t, "install", "-o", "APT::Install-Recommends=true", hostPackage)["Inst"] {
		if !lacking[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// addedPkgs are the system packages install put on the box. names: dpkg shows each installed
// after install, new or at another version, and apt resolves it for what the box lacks;
// beyond: every other package install put on or changed, whose paths are not allowed. files:
// every path dpkg -L lists for names, also where its directory resolves (on a merged-/usr box
// dpkg lists /lib/... and the walk reads /usr/lib/...); scripts: their preinst, postinst and
// triggers, which name what the package manager makes for them beyond those files
// (fontconfig-config's postinst makes /usr/local/share/fonts); and, once install added any
// of names, the box's apt hooks (aptHooks), which apt runs with every dpkg run.
type addedPkgs struct {
	names, beyond []string
	files         map[string]bool
	scripts       []string
}

func added(before map[string]string, lacking map[string]bool) addedPkgs {
	a := addedPkgs{files: map[string]bool{}}
	for name, v := range installedPkgs() {
		if before[name] == v {
			continue
		}
		if base, _, _ := strings.Cut(name, ":"); lacking[base] {
			a.names = append(a.names, name)
		} else {
			a.beyond = append(a.beyond, name)
		}
	}
	sort.Strings(a.names)
	sort.Strings(a.beyond)
	if len(a.names) > 0 {
		a.scripts = append(a.scripts, aptHooks()...)
	}
	for _, name := range a.names {
		out, _ := exec.Command("dpkg", "-L", name).Output()
		for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			a.files[l] = true
			if d, err := filepath.EvalSymlinks(filepath.Dir(l)); err == nil {
				a.files[filepath.Join(d, filepath.Base(l))] = true
			}
		}
		out, _ = exec.Command("dpkg-query", "--control-path", name).Output()
		for _, f := range strings.Fields(string(out)) {
			if strings.HasSuffix(f, ".preinst") || strings.HasSuffix(f, ".postinst") || strings.HasSuffix(f, ".triggers") {
				if b, err := os.ReadFile(f); err == nil {
					a.scripts = append(a.scripts, string(b))
				}
			}
		}
	}
	return a
}

// hookKeys are the commands apt runs around a dpkg run or an index update (apt.conf(5)).
var hookKeys = []string{"DPkg::Pre-Invoke", "DPkg::Post-Invoke", "DPkg::Pre-Install-Pkgs",
	"APT::Update::Pre-Invoke", "APT::Update::Post-Invoke", "APT::Update::Post-Invoke-Success"}

// aptHooks are the box's apt hook commands, as `apt-config dump` shows them, and the text of
// each file a command names by its absolute path: what apt does on this box with every
// install, beyond the packages' own files and scripts. Ubuntu's update-notifier-common hooks
// touch /var/lib/update-notifier/dpkg-run-stamp and run update-motd-updates-available, which
// writes /var/lib/update-notifier/updates-available (CI run 46846796528, both runners).
func aptHooks() []string {
	out, err := exec.Command("apt-config", "dump").Output()
	if err != nil {
		return nil
	}
	var hooks []string
	for _, l := range strings.Split(string(out), "\n") {
		for _, k := range hookKeys {
			if strings.HasPrefix(l, k+" ") || strings.HasPrefix(l, k+"::") {
				hooks = append(hooks, l)
			}
		}
	}
	for _, h := range append([]string{}, hooks...) {
		for _, f := range regexp.MustCompile(`/[A-Za-z0-9_.+/-]+`).FindAllString(h, -1) {
			if st, err := os.Stat(f); err == nil && st.Mode().IsRegular() {
				if b, err := os.ReadFile(f); err == nil {
					hooks = append(hooks, string(b))
				}
			}
		}
	}
	return hooks
}

// records are what the package manager's own tools rewrite for a package that calls them:
// ldconfig(8)'s cache, when a package activates libc-bin's ldconfig trigger (a library
// package's triggers file) or runs ldconfig; ucf(1)'s registry and hashes, when a postinst
// registers a configuration file with ucf or ucfr.
var records = []struct {
	tool *regexp.Regexp
	path string
}{{regexp.MustCompile(`\bldconfig\b`), "/etc/ld.so.cache"}, {regexp.MustCompile(`\bucfr?\b`), "/var/lib/ucf"}}

// unitState is deb-systemd-helper(1p)'s record of a unit, under the four state directories
// its source names (SYSTEM_ and USER_INSTANCE_ENABLED_ and MASKED_STATE_DIR): the links it
// made for the unit in <unit>.dsh-also, a marker <target>.wants/<unit>, the masked <unit>.
// A script that hands the helper a unit has that unit's record rewritten: Debian 13's
// poppler-utils brings gnupg's packages, whose postinsts enable their user sockets through
// it (CI run 47011796363, pi (trixie): six .dsh-also files).
var unitState = regexp.MustCompile(`^/var/lib/systemd/deb-systemd-(?:user-)?helper-(?:enabled|masked)/(?:[^/]+\.wants/)?([^/]+?)(?:\.dsh-also)?$`)
var unitHelper = regexp.MustCompile(`\bdeb-systemd-helper\b`)

// has reports a path of an added package: a file dpkg lists for it; a link the package
// manager made for it (update-rc.d, update-alternatives, systemctl enable) that resolves to
// one; a record of a tool its scripts call; deb-systemd-helper's record of a unit a script
// hands it; or a path its scripts name. shortcut: a script naming the path, the tool or the
// unit anywhere counts, its own words not parsed; upgrade when a script's mention admits a
// path the package never makes.
func (a addedPkgs) has(p string) bool {
	if a.files[p] {
		return true
	}
	if t, err := filepath.EvalSymlinks(p); err == nil && a.files[t] {
		return true
	}
	unit := unitState.FindStringSubmatch(p)
	for _, s := range a.scripts {
		if strings.Contains(s, p) {
			return true
		}
		if unit != nil && unitHelper.MatchString(s) && strings.Contains(s, unit[1]) {
			return true
		}
		for _, r := range records {
			if (p == r.path || strings.HasPrefix(p, r.path+"/")) && r.tool.MatchString(s) {
				return true
			}
		}
	}
	return false
}

// unlisted is what of paths has allows though dpkg -L lists it for no added package: what the
// shortcut and the links and records rules let through, logged for review.
func (a addedPkgs) unlisted(paths []string) []string {
	var out []string
	for _, p := range paths {
		if !a.files[p] && a.has(p) {
			out = append(out, p)
		}
	}
	return out
}

func apt(t testing.TB, args ...string) {
	cmd := exec.Command("sudo", append([]string{"-n", "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "-y", "-qq"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("apt-get %v: %v %s", args, err, out)
	}
}

type a01 struct {
	pkgRemoved, pkgAfterInstall, pkgAfterUninstall bool
	pkgsBefore                                     map[string]string // what dpkg showed installed before install, with versions
	lacking                                        map[string]bool   // what apt resolved for hostPackage before install
	offered                                        []string          // what its recommends would add beyond that
	added                                          addedPkgs
	canary                                         canary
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
			// The box lacks a package install needs, and what only that package kept on it:
			// install must put it on, through apt, and apt has recommends to offer.
			gone := alone(t)
			t.Cleanup(func() {
				on := map[string]bool{}
				for name := range installedPkgs() {
					base, _, _ := strings.Cut(name, ":")
					on[base] = true
				}
				var back []string
				for _, name := range append([]string{hostPackage}, gone...) {
					if !on[name] {
						back = append(back, name)
					}
				}
				if len(back) > 0 {
					apt(t, append([]string{"install", "--no-install-recommends"}, back...)...)
				}
			})
			if pkgInstalled() || len(gone) > 0 {
				apt(t, append([]string{"remove", hostPackage}, gone...)...)
			}
			st.pkgRemoved = !pkgInstalled()
			st.pkgsBefore, st.lacking = installedPkgs(), lacking(t)
			st.offered = offered(t, st.lacking)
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
			st.pkgAfterInstall, st.added = pkgInstalled(), added(st.pkgsBefore, st.lacking)
			h.T.Logf("apt resolved %d packages for %s; install added %d: %v; beyond what the box lacks: %v; allowed by their scripts or links alone: %v",
				len(st.lacking), hostPackage, len(st.added.names), st.added.names, st.added.beyond, st.added.unlisted(diff(st.before, st.during)))
			st.listen = listeners()
			st.canaryDuring = st.canary.alive()
			_, err := os.Stat(h.Root)
			st.rootDuring = err == nil
			st.accountsDuring = accounts()
			runOut(h.T, sudo(filepath.Join(h.Root, "bin", "plebian"), "uninstall", "--root", h.Root))
			st.uninstalled = true
			time.Sleep(time.Second)
			st.after = snapshot(h.T, append(st.state, st.canary.dir)...)
			st.pkgAfterUninstall = pkgInstalled()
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
			c.Check("missing_package_installed", st.pkgRemoved && st.pkgAfterInstall, "%s removed before install %v, installed by it %v", hostPackage, st.pkgRemoved, st.pkgAfterInstall)
			c.Check("packages_left_on_uninstall", st.pkgAfterInstall && st.pkgAfterUninstall, "%s still there after uninstall: %v", hostPackage, st.pkgAfterUninstall)
			// Outside the root, the accounts and the packages the box lacks for what Plebian runs
			// (G167: those apt resolves for it that install put on, with their files).
			outside := func(now map[string]string) []string {
				if now == nil {
					return nil // not snapshotted: the conjoined positive is what fails
				}
				return outsideAllowed(diff(st.before, now), st.added)
			}
			c.Check("writes_only_root_accounts_linger", st.rootDuring && len(st.offered) > 0 && len(outside(st.during)) == 0, "root there while serving %v; install wrote outside its root: %v (packages it added: %v; beyond what the box lacks: %v; its recommends offered: %v)", st.rootDuring, outside(st.during), st.added.names, st.added.beyond, st.offered)
			c.Check("canary_untouched_during", st.canaryBefore && st.version && st.canaryDuring, "the canary answered before install %v; while the server served %v", st.canaryBefore, st.canaryDuring)
			c.Check("uninstall_restores", st.rootDuring && st.uninstalled && len(st.offered) > 0 && len(outside(st.after)) == 0, "root there while serving %v, uninstalled %v; after uninstall, changed: %v (packages install added: %v; beyond what the box lacks: %v; its recommends offered: %v)", st.rootDuring, st.uninstalled, outside(st.after), st.added.names, st.added.beyond, st.offered)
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
