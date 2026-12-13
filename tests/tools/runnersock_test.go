package tools_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plebian/server/tools"
)

// D34: no job sees the socket its runner serves on. A pathname socket connects across
// network namespaces and through a read-only bind, so a `run` or a `use` script that saw it
// could hand its own runner a job with the network (G298). The socket sits inside the
// workspace, then in the folder holding it, so that only the runner's own hiding keeps it
// from the job; the workspace stays the job's either way.
func TestJobsDoNotSeeTheirRunner(t *testing.T) {
	r := runner(t)
	for _, dir := range []string{filepath.Join(r.Workspace, "run"), filepath.Dir(r.Workspace)} {
		os.MkdirAll(dir, 0o750)
		sock := filepath.Join(dir, "runner.sock")
		ln, err := netListen(sock)
		if err != nil {
			t.Fatal(err)
		}
		sctx, stop := context.WithCancel(ctx)
		t.Cleanup(stop)
		go r.Serve(sctx, ln)
		c := tools.Client{Socket: sock}
		for _, j := range []tools.Job{{Write: true}, {}, {Outside: true}, {Write: true, Outside: true}} {
			j.Command = "test -d " + r.Outside + " || echo no-workspace; if test -e " + sock + "; then echo seen; else echo hidden; fi"
			d, err := c.Do(ctx, j)
			if err != nil || d.Exit != 0 {
				t.Fatalf("job %+v: %v exit %d: %s %s", j, err, d.Exit, d.Stderr, d.Error)
			}
			if got := strings.TrimSpace(string(d.Stdout)); got != "hidden" {
				t.Fatalf("a job (write %v, outside %v) with its runner's socket in %s: %s", j.Write, j.Outside, dir, got)
			}
		}
	}
}
