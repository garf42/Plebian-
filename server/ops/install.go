package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// WatchdogSec is how long systemd waits for a heartbeat before restarting the server.
// The server beats at half of it (sd_notify convention). Gap: picked value.
const WatchdogSec = 60

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(out.String()))
	}
	return nil
}

func uidOf(name string) (int, int, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return 0, 0, err
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	return uid, gid, nil
}

// ensureUser creates a system account whose home is inside the root; useradd writes
// only the account files (no home is created, no mail spool for system accounts).
func ensureUser(name, home string, groups ...string) error {
	if _, err := user.Lookup(name); err == nil {
		return nil
	}
	args := []string{"--system", "--user-group", "--no-create-home", "--home-dir", home, "--shell", "/usr/sbin/nologin"}
	if len(groups) > 0 {
		args = append(args, "--groups", strings.Join(groups, ","))
	}
	return run("useradd", append(args, name)...)
}

// userCtl runs systemctl --user for an account through its own user manager. The manager
// is started first, and systemd returns once it is ready (user@.service is Type=notify);
// systemctl then reaches it on its own socket under XDG_RUNTIME_DIR, so a box without a
// user D-Bus (no dbus-user-session, as on minimal Debian) needs nothing more.
func userCtl(name string, args ...string) error {
	uid, _, err := uidOf(name)
	if err != nil {
		return err
	}
	if err := run("systemctl", "start", fmt.Sprintf("user@%d.service", uid)); err != nil {
		return err
	}
	full := append([]string{"-u", name, "--", "env", fmt.Sprintf("XDG_RUNTIME_DIR=/run/user/%d", uid), "systemctl", "--user"}, args...)
	return run("runuser", full...)
}

func unit(desc, exec string, root Root, notify bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[Unit]\nDescription=%s\n\n[Service]\n", desc)
	if notify {
		fmt.Fprintf(&b, "Type=notify\nNotifyAccess=main\nWatchdogSec=%d\n", WatchdogSec)
	}
	fmt.Fprintf(&b, "Environment=PLEBIAN_ROOT=%s\nEnvironment=LD_LIBRARY_PATH=%s\nExecStart=%s\nRestart=always\nUMask=0077\n\n[Install]\nWantedBy=default.target\n", root, root.P("lib"), exec)
	return b.String()
}

func writeFile(path string, b []byte, mode os.FileMode, uid, gid int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, b, mode); err != nil {
		return err
	}
	return os.Chown(path, uid, gid)
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// InstallOptions are install's flags.
type InstallOptions struct {
	Root       Root
	Config     Config
	Out        io.Writer
	SpeechFrom string // a directory holding the speech model files; empty = download
	// FirmwareURL is this release's Omi firmware package, the asset name without its
	// extension (n.firmware); empty when the build names no release.
	FirmwareURL string
	// Commit is the installing program's commit (api.Commit): the server is up once it
	// answers /v1/version with it; empty (a build that names none) takes any answer.
	Commit string
}

// Install lays the root down, creates the accounts, enables their linger flags and starts
// their user services. Run as root.
func Install(o InstallOptions) (err error) {
	if os.Geteuid() != 0 {
		return errors.New("install needs root (it creates two system accounts)")
	}
	r := o.Root
	if !filepath.IsAbs(string(r)) {
		return errors.New("--root must be absolute")
	}
	fresh := true
	if fi, err := os.Stat(string(r)); err == nil && fi.IsDir() {
		if _, err := os.Stat(r.Bin()); err != nil {
			if ents, _ := os.ReadDir(string(r)); len(ents) > 0 {
				return fmt.Errorf("%s exists and is not a Plebian root; choose another --root", r)
			}
		} else {
			fresh = false // an existing root: its store is never rolled back
		}
	}
	// An account whose root is gone is what an uninstall that stopped part way left: it is
	// removed, and the install goes on as on a box without it. An account whose root holds
	// Plebian elsewhere is that install's.
	for _, name := range []string{ServerUser, ToolsUser} {
		u, err := user.Lookup(name)
		if err != nil {
			continue
		}
		at, ours := accountRoot(u)
		if !ours {
			return fmt.Errorf("an account named %s (home %s) exists that Plebian did not make; install needs the name", name, u.HomeDir)
		}
		if _, err := os.Stat(at.Bin()); err == nil {
			if at != r {
				return fmt.Errorf("Plebian is installed at %s: sudo %s update --root %s updates it, sudo %s uninstall --root %s removes it", at, at.Bin(), at, at.Bin(), at)
			}
			continue
		}
		if err := removeAccount(name); err != nil {
			return fmt.Errorf("the account %s, left by an uninstall of %s that did not finish, could not be removed: %w", name, at, err)
		}
	}
	_, hadServer := user.Lookup(ServerUser)
	_, hadTools := user.Lookup(ToolsUser)
	fresh = fresh && hadServer != nil && hadTools != nil
	// A fresh install that fails leaves nothing behind: the box is as it was (A01).
	defer func() {
		if err == nil || !fresh {
			return
		}
		if uid, _, e := uidOf(ServerUser); e == nil {
			if out, e := exec.Command("journalctl", fmt.Sprintf("_UID=%d", uid), "-n", "40", "--no-pager", "-o", "cat").Output(); e == nil && len(out) > 0 {
				err = fmt.Errorf("%w\nserver log:\n%s", err, strings.TrimSpace(string(out)))
			}
		}
		if e := Uninstall(r); e != nil {
			err = fmt.Errorf("%w\nrolling back: %v", err, e)
		}
	}()
	// Over an installed root, what the install replaces is kept first: the program and its
	// libraries, the settings, the two unit files and the firmware package. Until the new
	// server answers as this program nothing else of the root changes (the store, the secrets,
	// the browser directory: the server settles them only once run/previous is gone, Settle),
	// so any failure until then puts the kept files back and starts the program they hold,
	// through the deploy's own keep and start check (G306). The program kept is the one the
	// running server names: nothing in the root, which the server's account may replace, is
	// run as root.
	paths := append(append([]string(nil), program...), "config.json", serverUnit, runnerUnit, "firmware")
	var was string
	held := false // while held, a failure puts back what keep kept
	if !fresh {
		was, _ = answers(r, 60*time.Second)
		var kerr error
		if was, kerr = keep(r, was, paths...); kerr != nil {
			return fmt.Errorf("keeping the program this update replaces: %w", kerr)
		}
		held = true
		defer func() {
			if err != nil && held {
				err = fmt.Errorf("%w\n%s", err, putBack(r, was, paths))
			}
		}()
	}
	// The server joins the tools group so it can reach the runner's socket; the tools
	// user joins no group of the server's, so the store and secrets stay out of its reach.
	if err := ensureUser(ToolsUser, r.ToolsHome()); err != nil {
		return err
	}
	if err := ensureUser(ServerUser, r.ServerHome(), ToolsUser); err != nil {
		return err
	}
	suid, sgid, _ := uidOf(ServerUser)
	tuid, tgid, _ := uidOf(ToolsUser)
	dirs := []struct {
		path     string
		uid, gid int
		mode     os.FileMode
	}{
		{string(r), 0, 0, 0o755},
		{r.P("bin"), suid, sgid, 0o755}, // the server's own: an approved update replaces its program
		{r.P("lib"), suid, sgid, 0o755},
		{r.P("data"), suid, sgid, 0o700},
		{r.Blobs(), suid, sgid, 0o700},
		{r.P("secrets"), suid, sgid, 0o700},
		{r.Run(), suid, sgid, 0o755},
		{r.P("run", "runner"), tuid, tgid, 0o750}, // the runner's socket: the tools user's; the server reaches it through the tools group
		{r.P("home"), 0, 0, 0o755},
		{r.ServerHome(), suid, sgid, 0o700},
		{r.ToolsHome(), tuid, tgid, 0o700},
		{r.Workspace(), tuid, tgid, 0o700},
		{r.Outside(), tuid, tgid, 0o700},
		{r.Tailnet(), suid, sgid, 0o700},
		{r.Speech(), suid, sgid, 0o755},
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d.path, d.mode); err != nil {
			return err
		}
		if err := os.Chmod(d.path, d.mode); err != nil {
			return err
		}
		if err := os.Chown(d.path, d.uid, d.gid); err != nil {
			return err
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.EvalSymlinks(exe)
	// A release (plebian/bin: the program, the sandbox's bubblewrap, the backup tool;
	// plebian/lib: the speech libraries) is laid as a deploy lays it (swapIn); a program
	// built on its own is copied alone.
	if rel := filepath.Dir(filepath.Dir(exe)); filepath.Base(rel) == "plebian" && filepath.Base(filepath.Dir(exe)) == "bin" {
		if rel != string(r) {
			if err := swapIn(rel, string(r), false, program...); err != nil {
				return err
			}
		}
	} else if exe != r.Bin() {
		if err := copyFile(exe, r.Bin(), 0o755); err != nil {
			return err
		}
	}
	// The Omi firmware package, when CI built one for this release; the app offers it on
	// the Omi page. A build that names no release carries none.
	if o.FirmwareURL == "" {
		os.RemoveAll(r.Firmware())
	} else if err := FetchFirmware(context.Background(), o.FirmwareURL, r.Firmware()); err != nil {
		fmt.Fprintln(o.Out, "Omi firmware package not installed:", err)
	}
	if o.SpeechFrom == "none" {
		fmt.Fprintln(o.Out, "speech models skipped (--speech-from none)")
	} else if kept, err := FetchSpeech(r.Speech(), o.SpeechFrom); err != nil {
		// Install goes on; Settings shows speech as missing until a later install fetches it.
		fmt.Fprintln(o.Out, "speech models not installed:", err)
	} else if kept == len(SpeechFiles) {
		fmt.Fprintln(o.Out, "speech models kept: as installed, by their pinned sums")
	}
	if o.Config.AuthKeyFile != "" {
		// Read here, as root: the owner's file may be where only they can read. The server's
		// account reads its copy, kept beside the tailnet state, at each start.
		b, err := os.ReadFile(o.Config.AuthKeyFile)
		if err != nil {
			return fmt.Errorf("--auth-key-file: %w", err)
		}
		key := filepath.Join(r.Tailnet(), "authkey")
		if err := writeFile(key, bytes.TrimSpace(b), 0o600, suid, sgid); err != nil {
			return err
		}
		o.Config.AuthKeyFile = key
	}
	cb, _ := json.MarshalIndent(o.Config, "", " ")
	if err := writeFile(r.Config(), cb, 0o644, 0, 0); err != nil {
		return err
	}
	if err := writeFile(r.P(serverUnit),
		[]byte(unit("Plebian server", r.Bin()+" serve", r, true)), 0o644, suid, sgid); err != nil {
		return err
	}
	if err := writeFile(r.P(runnerUnit),
		[]byte(unit("Plebian tools runner", r.Bin()+" runner", r, false)), 0o644, tuid, tgid); err != nil {
		return err
	}
	for _, d := range []struct {
		dir      string
		uid, gid int
	}{{r.ServerHome(), suid, sgid}, {r.ToolsHome(), tuid, tgid}} {
		filepath.Walk(d.dir, func(p string, _ os.FileInfo, _ error) error { os.Lchown(p, d.uid, d.gid); return nil })
	}
	read, write := []string{r.Bin(), r.P("lib"), r.Config()}, []string{r.ServerHome()}
	if _, err := os.Stat(r.Speech()); err == nil {
		read = append(read, r.Speech())
	}
	for _, a := range []struct {
		user        string
		read, write []string
	}{
		{ServerUser, read, write},
		{ToolsUser, []string{r.Bin(), r.P("lib")}, []string{r.Workspace(), r.Outside(), r.P("run", "runner")}},
	} {
		if _, err := os.Stat(r.P("bin", "bwrap")); err == nil && a.user == ToolsUser {
			a.read = append(a.read, r.P("bin", "bwrap"))
		}
		if err := run("runuser", "-u", a.user, "--", "env", "LD_LIBRARY_PATH="+r.P("lib"), r.Bin(), "access", "--read", strings.Join(a.read, ","), "--write", strings.Join(a.write, ",")); err != nil {
			return err
		}
	}
	for _, u := range []string{ServerUser, ToolsUser} {
		if err := run("loginctl", "enable-linger", u); err != nil {
			return err
		}
	}
	if err := userCtl(ToolsUser, "daemon-reload"); err != nil {
		return err
	}
	if err := userCtl(ToolsUser, "enable", "--now", "plebian-runner.service"); err != nil {
		return err
	}
	if err := userCtl(ServerUser, "daemon-reload"); err != nil {
		return err
	}
	if err := userCtl(ServerUser, "enable", "--now", "plebian.service"); err != nil {
		return err
	}
	if !fresh {
		// A running service is the program it started as, with the libraries it found then: an install over a root restarts both, so the same command updates (PL-08).
		os.Remove(r.APIFile())
		if err := userCtl(ToolsUser, "restart", "plebian-runner.service"); err != nil {
			return err
		}
		if err := userCtl(ServerUser, "restart", "plebian.service"); err != nil {
			return err
		}
	}
	if !started(r, o.Commit, 60*time.Second) {
		return errors.New("the server did not start as this program; see: journalctl --user-unit plebian.service (as " + ServerUser + ")")
	}
	// The new program answers as itself: the update holds from here, nothing after it puts the
	// kept files back, and with them gone the new server settles what v0.1.3 left (Settle).
	if held {
		held = false
		if err := os.RemoveAll(r.previous()); err != nil {
			return err
		}
	}
	// A v0.1.3 root's browser and its staging directory go once the new server answers: the
	// profile holds Google cookies (G306). No system package is this program's to add or
	// remove: the setup skill's update step takes out what v0.1.3's install added.
	for _, d := range []string{"browser", ".browser-stage"} {
		if err := os.RemoveAll(r.P(d)); err != nil {
			return err
		}
	}
	return nil
}

// serverUnit and runnerUnit are the two user services' unit files, under the root.
const (
	serverUnit = "home/server/.config/systemd/user/plebian.service"
	runnerUnit = "home/tools/.config/systemd/user/plebian-runner.service"
)

// putBack is a failed update's way back: what keep kept goes back in the root exactly
// (restore), run/previous goes once it has, and both services restart on it, as a failed
// deploy's start is undone (DeployHelper); it says whether the program the update replaced
// (commit was) answers again.
func putBack(r Root, was string, paths []string) string {
	if err := restore(r, paths); err != nil {
		return "the program this update replaced could not be put back: " + err.Error()
	}
	os.RemoveAll(r.previous())
	os.Remove(r.APIFile())
	for _, s := range []struct{ user, unit string }{{ToolsUser, "plebian-runner.service"}, {ServerUser, "plebian.service"}} {
		userCtl(s.user, "daemon-reload")
		// A program that keeps failing hits systemd's start limit; clear it first.
		userCtl(s.user, "reset-failed", s.unit)
		if err := userCtl(s.user, "restart", s.unit); err != nil {
			return "the program this update replaced is back but did not restart: " + err.Error()
		}
	}
	if !started(r, was, 60*time.Second) {
		return "the program this update replaced is back but does not answer; see: journalctl --user-unit plebian.service (as " + ServerUser + ")"
	}
	return "the program this update replaced is back and serving (" + was + ")"
}

// accountRoot is the root a Plebian account lives in, read from its home (<root>/home/server
// or <root>/home/tools); ours is false for an account of that name Plebian did not make.
func accountRoot(u *user.User) (r Root, ours bool) {
	r = Root(filepath.Dir(filepath.Dir(u.HomeDir)))
	return r, u.HomeDir == map[string]string{ServerUser: r.ServerHome(), ToolsUser: r.ToolsHome()}[u.Username]
}

// removeAccount ends all an account runs and deletes it, with its group. userdel refuses
// an account any process still runs as, so first its linger flag goes, its user manager is
// stopped (systemctl returns once systemd has stopped it and every process in it), and any
// process left under its uid (one root started as it, outside the manager) is killed and
// waited for, as long as systemd waits on the manager's own stop.
func removeAccount(name string) error {
	u, err := user.Lookup(name)
	if err != nil {
		return nil
	}
	if _, ours := accountRoot(u); !ours {
		return fmt.Errorf("the account %s (home %s) is not one Plebian made; it is left as it is", name, u.HomeDir)
	}
	uid, _ := strconv.Atoi(u.Uid)
	var errs []string
	if err := run("loginctl", "disable-linger", name); err != nil {
		errs = append(errs, err.Error())
	}
	manager := fmt.Sprintf("user@%d.service", uid)
	if err := run("systemctl", "stop", manager); err != nil {
		errs = append(errs, err.Error())
	}
	if err := killUID(uid, stopTimeout(manager)); err != nil {
		errs = append(errs, err.Error())
	}
	if err := run("userdel", name); err != nil {
		errs = append(errs, err.Error())
	} else if _, err := user.LookupGroup(name); err == nil {
		if err := run("groupdel", name); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// stopTimeout is how long systemd waits for a unit to stop (its TimeoutStopUSec, as
// systemctl show prints it: "5s", "1min 30s"); infinity, or a value it cannot read, is no
// bound, as it is for systemd.
func stopTimeout(unit string) time.Duration {
	out, err := exec.Command("systemctl", "show", "--property", "TimeoutStopUSec", "--value", unit).Output()
	if err != nil {
		return -1
	}
	d, err := time.ParseDuration(strings.NewReplacer("min", "m", " ", "").Replace(strings.TrimSpace(string(out))))
	if err != nil {
		return -1
	}
	return d
}

// killUID kills every process running as uid (real, effective or saved: what userdel
// checks) until none is left; with wait >= 0, it gives up after wait.
func killUID(uid int, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		var left []int
		ents, _ := os.ReadDir("/proc")
		for _, e := range ents {
			pid, err := strconv.Atoi(e.Name())
			if err != nil {
				continue
			}
			b, _ := os.ReadFile(filepath.Join("/proc", e.Name(), "status"))
			for _, ln := range strings.Split(string(b), "\n") {
				if f := strings.Fields(ln); len(f) >= 4 && f[0] == "Uid:" && (f[1] == strconv.Itoa(uid) || f[2] == strconv.Itoa(uid) || f[3] == strconv.Itoa(uid)) {
					left = append(left, pid)
				}
			}
		}
		if len(left) == 0 {
			return nil
		}
		if wait >= 0 && time.Now().After(deadline) {
			return fmt.Errorf("processes %v still run as uid %d", left, uid)
		}
		for _, pid := range left {
			syscall.Kill(pid, syscall.SIGKILL)
		}
		time.Sleep(100 * time.Millisecond) // shortcut: polls /proc; a pidfd per process would wake on each exit
	}
}

func waitAPI(r Root, d time.Duration) error {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(r.APIFile()); err == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("the server did not start; see: journalctl --user-unit plebian.service (as " + ServerUser + ")")
}

// Uninstall removes everything Install created.
func Uninstall(r Root) error {
	if os.Geteuid() != 0 {
		return errors.New("uninstall needs root")
	}
	var errs []string
	for _, u := range []string{ServerUser, ToolsUser} {
		if err := removeAccount(u); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		// The root, the program in it, stays while an account does: the same command retries.
		return fmt.Errorf("%s; %s stays until the accounts are removed: run uninstall again", strings.Join(errs, "; "), r)
	}
	if _, err := os.Stat(r.Bin()); err == nil {
		if err := os.RemoveAll(string(r)); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}
