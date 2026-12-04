package tools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Loopback is the box's one gate between the two things that would share the host's
// loopback: a sandbox job given the host's network (bwrap --share-net, Runner.Args) and
// the browser, whose DevTools listens on 127.0.0.1 and takes no credentials (G016). A
// side is taken only while the other is free, under one lock, so at no instant does a job
// with the host's network run while DevTools listens, whichever starts first. A networked
// job takes its side in Client.Do, the only way the server hands the runner a job, and
// holds it until the runner has answered, which it does once the job's processes are
// gone (Runner.Run); the browser takes its side in browser.Launch before Chromium starts
// and holds it until Chromium has exited. The side that finds the other held is refused
// with a reading that says why; nothing is stopped or waited for.
// shortcut: exclusion in time, so a networked run is refused while the browser is open
// and the browser while a networked run runs; upgrade: networked jobs in a network
// namespace without the host's loopback, or DevTools over --remote-debugging-pipe relayed
// on a socket only the server user opens (G016), once either is probed on the owner's OS.
var Loopback = &Gate{}

// ErrBrowserOpen refuses a networked job while the browser holds the gate; ErrNetworked
// refuses the browser while a networked job does; ErrDevTools refuses a connection the
// tools' dialer (Transport) would open to the browser's DevTools.
var (
	ErrBrowserOpen = errors.New("the box's browser is open (a task, the live view or a held request) and its DevTools listens on the loopback a networked run would share: a networked run is refused until the browser closes")
	ErrNetworked   = errors.New("a sandbox run with the network is running (a run, a library script or the mechanic) and shares the loopback DevTools would listen on: the browser is refused until it ends")
	ErrDevTools    = errors.New("the box's browser's DevTools listens on this loopback port (or its port is not yet known): the connection is refused")
)

// Gate is mutual exclusion between networked jobs and browsers; each side may be held
// any number of times at once. It also knows each open browser's DevTools port, which
// the tools' dialer refuses on loopback (Dial).
type Gate struct {
	mu             sync.Mutex
	jobs, browsers int
	unnamed        int            // browsers whose DevTools port is not yet known
	devtools       map[string]int // DevTools ports of open browsers
}

// Job takes the networked jobs' side; release lets it go (once, however often called).
func (g *Gate) Job() (release func(), err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.browsers > 0 {
		return nil, ErrBrowserOpen
	}
	g.jobs++
	var o sync.Once
	return func() { o.Do(func() { g.mu.Lock(); g.jobs--; g.mu.Unlock() }) }, nil
}

// Browser takes the browser's side. The hold names its DevTools port once known
// (Listening) and lets go of the side and the port together (Release).
func (g *Gate) Browser() (*BrowserHold, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.jobs > 0 {
		return nil, ErrNetworked
	}
	g.browsers++
	g.unnamed++
	return &BrowserHold{g: g}, nil
}

// BrowserHold is one browser's side of the gate.
type BrowserHold struct {
	g          *Gate
	port       string
	named, let bool
}

// Listening records the browser's DevTools port (once; after Release it does nothing).
func (h *BrowserHold) Listening(port string) {
	h.g.mu.Lock()
	defer h.g.mu.Unlock()
	if h.named || h.let {
		return
	}
	if h.g.devtools == nil {
		h.g.devtools = map[string]int{}
	}
	h.named, h.port = true, port
	h.g.unnamed--
	h.g.devtools[port]++
}

// Release lets the side go, and the port with it (once, however often called).
func (h *BrowserHold) Release() {
	h.g.mu.Lock()
	defer h.g.mu.Unlock()
	if h.let {
		return
	}
	h.let = true
	h.g.browsers--
	if !h.named {
		h.g.unnamed--
	} else if h.g.devtools[h.port]--; h.g.devtools[h.port] == 0 {
		delete(h.g.devtools, h.port)
	}
}

// Dial is the connect-time check of the tools' dialer (Transport), on the address the
// name resolved to: a loopback address, or the unspecified one Linux connects to
// loopback, is refused on a DevTools port of an open browser, and on every port while a
// browser's port is not yet known. Redirects and names that resolve to loopback come
// through here too; other loopback ports (fixtures, a local MCP server) are not refused.
func (g *Gate) Dial(network, address string, _ syscall.RawConn) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || !(ip.IsLoopback() || ip.IsUnspecified()) {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.unnamed > 0 || g.devtools[port] > 0 {
		return ErrDevTools
	}
	return nil
}

// Job is one command handed to the runner over its socket.
type Job struct {
	Command string            `json:"command"`
	Write   bool              `json:"write"`   // run: the workspace is writable
	Network bool              `json:"network"` // the call asked for the network
	Outside bool              `json:"outside"` // the call asked for the outside folder
	Env     map[string]string `json:"env"`     // secrets by name, values filled by the harness
	Timeout time.Duration     `json:"timeout"`
	// Put writes these files (paths relative to the outside folder) instead of running a
	// command: the runner is the only writer into the workspace.
	Put map[string][]byte `json:"put,omitempty"`
	// Library reads the workspace's library (skills and scripts) instead of running a
	// command: the workspace is the tools user's alone.
	Library bool `json:"library,omitempty"`
	// Ship, with Library, lays these skills (paths under library/skills: the server's own
	// copy of the release's) into the library before it is read, each replacing the folder
	// of its name; a lay that fails answers exit 1, its error, and the read all the same.
	Ship map[string][]byte `json:"ship,omitempty"`
}

// Done is what the runner returns.
type Done struct {
	Stdout  []byte `json:"stdout"`
	Stderr  []byte `json:"stderr"`
	Exit    int    `json:"exit"`
	Sandbox string `json:"sandbox"` // "bubblewrap" for a command, which runs only inside it (on a host that refuses user namespaces the step fails with bwrap's error and nothing runs, G007); empty for a put or a library read, which the runner does itself
	Error   string `json:"error,omitempty"`
}

// Runner executes jobs as the tools user, inside bubblewrap. A call sees the workspace
// and, only when it asks, the network or the outside folder; a call that reaches the
// network or opens the outside folder can write only into the outside folder, so outside
// bytes keep their mark on disk (AG-03, D21).
type Runner struct {
	Workspace string // <root>/workspace
	Outside   string // <root>/workspace/outside
	Bwrap     string // path to bwrap
}

// Args builds the bubblewrap command line for a job.
func (r *Runner) Args(j Job) []string {
	a := []string{"--die-with-parent", "--new-session", "--unshare-all", "--ro-bind", "/", "/", "--dev", "/dev", "--proc", "/proc"}
	// Hide the host's writable places that sit outside the root; they are made read-only
	// after the binds below, which may need mount points inside them.
	var hidden []string
	for _, p := range []string{"/tmp", "/var/tmp", "/run", "/dev/shm", "/home", "/root"} {
		if _, err := os.Stat(p); err == nil {
			a = append(a, "--tmpfs", p)
			hidden = append(hidden, p)
		}
	}
	marked := j.Network || j.Outside
	switch {
	case j.Write && !marked:
		a = append(a, "--bind", r.Workspace, r.Workspace, "--tmpfs", r.Outside, "--remount-ro", r.Outside)
	case j.Write && marked:
		a = append(a, "--ro-bind", r.Workspace, r.Workspace, "--bind", r.Outside, r.Outside)
	case marked:
		a = append(a, "--ro-bind", r.Workspace, r.Workspace, "--ro-bind", r.Outside, r.Outside)
	default:
		a = append(a, "--ro-bind", r.Workspace, r.Workspace, "--tmpfs", r.Outside, "--remount-ro", r.Outside)
	}
	for _, p := range hidden {
		a = append(a, "--remount-ro", p)
	}
	if j.Network {
		a = append(a, "--share-net")
	}
	a = append(a, "--chdir", r.Workspace, "--clearenv", "--setenv", "PATH", "/usr/local/bin:/usr/bin:/bin", "--setenv", "HOME", r.Workspace)
	for k, v := range j.Env {
		a = append(a, "--setenv", k, v)
	}
	return append(a, "--", "/bin/sh", "-c", j.Command)
}

// Run executes one job.
func (r *Runner) Run(ctx context.Context, j Job) Done {
	if len(j.Put) > 0 {
		return r.put(j.Put)
	}
	if j.Library {
		var d Done
		if err := ship(r.Workspace, j.Ship); err != nil {
			d.Exit, d.Error = 1, err.Error() // the read still answers; the lay is tried again at the next one
		}
		d.Stdout, _ = json.Marshal(ReadLibrary(r.Workspace))
		return d
	}
	if j.Timeout <= 0 {
		j.Timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	// bwrap writes the pid of the sandbox's pid 1 on its info fd. A job is stopped there:
	// with pid 1 gone the kernel kills every process of the sandbox's pid namespace, and
	// bwrap exits only once pid 1 has, so Run returns only once nothing of the job runs (the
	// gate, Loopback, waits on that). A stop that comes before bwrap has written the pid
	// waits for it: killed then, bwrap can die before its child has set --die-with-parent,
	// and the child, left blocked in setup, holds the job's output pipes for good. Only an
	// info fd closed with no pid (bwrap failed before its child ran) kills bwrap's process
	// group, which its child shares until --new-session.
	info, infoW, err := os.Pipe()
	if err != nil {
		return Done{Exit: 126, Error: err.Error()}
	}
	defer info.Close()
	cmd := exec.CommandContext(ctx, r.Bwrap, append([]string{"--info-fd", "3"}, r.Args(j)...)...)
	cmd.ExtraFiles = []*os.File{infoW}
	var pid1 atomic.Int64
	known := make(chan struct{}) // closed once the info fd gave the pid, or closed without it
	cmd.Cancel = func() error {
		<-known
		if p := pid1.Load(); p > 0 {
			return syscall.Kill(int(p), syscall.SIGKILL)
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &limited{b: &out}, &limited{b: &errb}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = cmd.Start()
	infoW.Close()
	if err == nil {
		go func() {
			defer close(known)
			var x struct {
				Pid int64 `json:"child-pid"`
			}
			if json.NewDecoder(info).Decode(&x) == nil {
				pid1.Store(x.Pid)
			}
		}()
		err = cmd.Wait()
	}
	d := Done{Stdout: out.Bytes(), Stderr: errb.Bytes(), Sandbox: "bubblewrap"}
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		d.Exit = ee.ExitCode()
		if d.Exit < 0 {
			d.Exit = 128 + int(ee.Sys().(syscall.WaitStatus).Signal())
		}
	default:
		d.Exit, d.Error = 126, err.Error()
	}
	return d
}

// put writes files into the outside folder only; a path that would leave it is refused,
// and so is one through a symlink a call that opened the folder left there (os.Root).
func (r *Runner) put(files map[string][]byte) Done {
	root, err := os.OpenRoot(r.Outside)
	if err != nil {
		return Done{Exit: 1, Error: err.Error()}
	}
	defer root.Close()
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var out bytes.Buffer
	for _, n := range names {
		rel := filepath.Clean(n)
		if filepath.IsAbs(rel) || rel == "." || strings.HasPrefix(rel, "..") {
			return Done{Exit: 2, Error: "refused path " + n}
		}
		if err := root.MkdirAll(filepath.Dir(rel), 0o700); err != nil {
			return Done{Exit: 1, Error: err.Error()}
		}
		if err := putFile(root, rel, files[n]); err != nil {
			return Done{Exit: 1, Error: err.Error()}
		}
		fmt.Fprintf(&out, "outside/%s\n", rel)
	}
	return Done{Stdout: out.Bytes()}
}

// putFile writes a regular file only. A call that opened the outside folder can leave
// something else at a name a put will take (lookup's outside/<row>/<name> is predictable):
// a FIFO, opened to write, blocks until a reader comes, and the runner's put with it. So the
// name is opened without blocking (O_NONBLOCK: a FIFO with no reader fails at once, ENXIO)
// and without truncating, and what was opened is looked at before a byte is written: the
// check and the write are on one open file, so no second call can swap the name between.
func putFile(root *os.Root, rel string, b []byte) error {
	f, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|syscall.O_NONBLOCK, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil {
		return err
	} else if !st.Mode().IsRegular() {
		return fmt.Errorf("refused path %s: not a regular file (%v)", rel, st.Mode().Type())
	}
	if err := f.Truncate(0); err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		return err
	}
	return f.Close()
}

// MaxOutput bounds a reading kept from one stream (the rest is cut and marked).
const MaxOutput = 1 << 20

type limited struct {
	b   *bytes.Buffer
	cut bool
}

func (l *limited) Write(p []byte) (int, error) {
	if room := MaxOutput - l.b.Len(); room > 0 {
		if len(p) > room {
			l.b.Write(p[:room])
			l.b.WriteString("\n[cut at 1 MiB]")
			l.cut = true
		} else {
			l.b.Write(p)
		}
	}
	return len(p), nil
}

// Serve accepts jobs on the runner's socket, one JSON request and one JSON answer per
// connection. Only the server (through the tools group) can reach the socket. A job
// whose client closes its side (the call stopped, or the server is gone) is stopped, and
// answered once its processes are gone.
func (r *Runner) Serve(ctx context.Context, ln net.Listener) error {
	go func() { <-ctx.Done(); ln.Close() }()
	for {
		c, err := ln.Accept()
		if err != nil {
			return nil
		}
		go func() {
			defer c.Close()
			var j Job
			if err := json.NewDecoder(bufio.NewReader(c)).Decode(&j); err != nil {
				json.NewEncoder(c).Encode(Done{Exit: 126, Error: "bad job: " + err.Error()})
				return
			}
			jctx, stop := context.WithCancel(ctx)
			defer stop()
			go func() { io.Copy(io.Discard, c); stop() }() // the client sends nothing more: EOF is its side closing
			json.NewEncoder(c).Encode(r.Run(jctx, j))
		}()
	}
}

// Client hands jobs to the runner.
type Client struct{ Socket string }

// Do is the only way the server hands the runner a job. A job with the network passes
// the gate first (Loopback) and holds it until the runner answers. When ctx ends, Do
// closes its side of the connection, which stops the job, and still waits for the
// runner's answer, so the gate is let go only once the job's processes are gone.
func (c Client) Do(ctx context.Context, j Job) (Done, error) {
	if j.Network {
		release, err := Loopback.Job()
		if err != nil {
			return Done{}, err
		}
		defer release()
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", c.Socket)
	if err != nil {
		return Done{}, fmt.Errorf("tools runner: %w", err)
	}
	defer conn.Close()
	if err := json.NewEncoder(conn).Encode(j); err != nil {
		return Done{}, err
	}
	end := context.AfterFunc(ctx, func() { conn.(*net.UnixConn).CloseWrite() })
	defer end()
	var done Done
	if err := json.NewDecoder(conn).Decode(&done); err != nil {
		return Done{}, fmt.Errorf("tools runner: %w", err)
	}
	if ctx.Err() != nil {
		return done, fmt.Errorf("tools runner: %w", ctx.Err())
	}
	return done, nil
}

// Scrub removes every secret value from bytes, whatever stream they came from.
func Scrub(b []byte, secrets []string) []byte {
	for _, s := range secrets {
		if len(s) < 4 {
			continue // too short to tell from ordinary text; such a secret is refused when set
		}
		b = bytes.ReplaceAll(b, []byte(s), []byte("[secret]"))
	}
	return b
}

// Within reports whether path p lies inside dir.
func Within(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}
