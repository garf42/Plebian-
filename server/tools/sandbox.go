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
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// Job is one command handed to the runner over its socket.
type Job struct {
	Command string            `json:"command"`
	Write   bool              `json:"write"`   // run: the workspace is writable
	Network bool              `json:"network"` // the mechanic's job alone: no agent tool asks for the network (G298)
	Outside bool              `json:"outside"` // the call asked for the outside folder
	Env     map[string]string `json:"env"`     // secrets by name, values filled by the harness
	Timeout time.Duration     `json:"timeout"`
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
	Sandbox string `json:"sandbox"` // "bubblewrap" for a command, which runs only inside it (on a host that refuses user namespaces the step fails with bwrap's error and nothing runs, G007); empty for a library read, which the runner does itself
	Error   string `json:"error,omitempty"`
}

// Runner executes jobs as the tools user, inside bubblewrap. A call sees the workspace
// and, only when it asks, the outside folder (read-only for `read`); the network is the
// mechanic's job's alone (G298, G305). A job that reaches the network or opens the outside
// folder can write only into the outside folder, so outside bytes keep their mark on disk
// (AG-03, D21).
type Runner struct {
	Workspace string // <root>/workspace
	Outside   string // <root>/workspace/outside
	Bwrap     string // path to bwrap
	// socket is the directory of the socket Serve accepts jobs on, hidden from every job:
	// a pathname socket connects across network namespaces and through a read-only bind,
	// so a job that saw it could hand its own runner a networked job (G298).
	socket string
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
	// The runner's socket directory: hidden before the binds when the workspace lies inside
	// it, so the workspace is bound over the tmpfs, and after them otherwise, so no bind of a
	// folder holding it shows it again.
	early := r.socket != "" && Within(r.socket, r.Workspace)
	if early {
		a = append(a, "--tmpfs", r.socket)
		hidden = append(hidden, r.socket)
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
	if r.socket != "" && !early {
		a = append(a, "--tmpfs", r.socket)
		hidden = append(hidden, r.socket)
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
	// bwrap exits only once pid 1 has, so Run returns only once nothing of the job runs. A stop that comes before bwrap has written the pid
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
// connection. Only the server (through the tools group) can reach the socket, and no job
// sees its directory. A job whose client closes its side (the call stopped, or the server
// is gone) is stopped, and answered once its processes are gone.
func (r *Runner) Serve(ctx context.Context, ln net.Listener) error {
	if a, ok := ln.Addr().(*net.UnixAddr); ok && a.Name != "" && a.Name[0] != '@' {
		rr := *r
		rr.socket = filepath.Dir(a.Name)
		r = &rr
	}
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

// Do is the only way the server hands the runner a job. When ctx ends, Do closes its
// side of the connection, which stops the job, and still waits for the runner's answer,
// so it returns only once the job's processes are gone.
func (c Client) Do(ctx context.Context, j Job) (Done, error) {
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
