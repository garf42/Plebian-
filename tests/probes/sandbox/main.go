// Probe: bubblewrap as the tools runner drives it (server/tools Runner: its own command
// lines, its four mount shapes), and the host's pdftotext read through it as the agent
// reads a mailed PDF (A10: a read with the outside folder, `pdftotext outside/<n>/x.pdf -`).
//
// The bwrap is the one the release ships (the build runner's Ubuntu 22.04 package, copied
// to bin/bwrap) unless -bwrap names another. The PDFs are the fixture invoice as A10's
// fixture writes it and, with -chrome, the same lines printed to PDF by Chromium (a real
// producer: subset fonts, compressed streams). Run twice; everything but the timings must
// match (the "same" hash covers it).
//
//	go run ./tests/probes/sandbox [-bwrap /usr/bin/bwrap] [-chrome <chrome>]
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"plebian/server/tools"
	"plebian/tests/fixtures"
)

var ctx = context.Background()

type check struct {
	Name string `json:"name"`
	Pass bool   `json:"pass"`
	Got  string `json:"got,omitempty"`
}

func main() {
	bw := flag.String("bwrap", "bwrap", "the bubblewrap binary")
	chrome := flag.String("chrome", "", "a Chromium to print the invoice to PDF with")
	flag.Parse()
	bin, err := exec.LookPath(*bw)
	if err != nil {
		fail(err)
	}
	ver, _ := exec.Command(bin, "--version").Output()
	root, _ := os.MkdirTemp("", "sandbox-probe-")
	defer os.RemoveAll(root)
	ws := filepath.Join(root, "workspace")
	os.MkdirAll(filepath.Join(ws, "outside"), 0o700)
	r := &tools.Runner{Workspace: ws, Outside: filepath.Join(ws, "outside"), Bwrap: bin}

	var checks []check
	var took []time.Duration
	run := func(j tools.Job) tools.Done {
		t := time.Now()
		d := r.Run(ctx, j)
		took = append(took, time.Since(t))
		return d
	}
	add := func(name string, pass bool, got string) {
		checks = append(checks, check{name, pass, strings.TrimSpace(got)})
	}

	d := run(tools.Job{Command: "true"})
	add("sandbox_starts", d.Exit == 0, string(d.Stderr)+d.Error)
	if d.Exit != 0 {
		report(ver, checks, took, nil)
		os.Exit(1)
	}

	// read: the workspace and the host are read-only; /tmp and the outside folder are empty.
	for _, c := range []string{"echo x > /tmp/p", "echo x > " + ws + "/p", "echo x > /var/tmp/p", "touch /p", "mkdir " + ws + "/d"} {
		d = run(tools.Job{Command: c})
		add("read_cannot: "+strings.Replace(c, ws, "$WS", 1), d.Exit != 0, "")
	}
	d = run(tools.Job{Command: "cat /etc/hostname >/dev/null && echo ok"})
	add("read_reads_host", d.Exit == 0 && strings.TrimSpace(string(d.Stdout)) == "ok", string(d.Stderr))

	// The network namespace (/proc/net is the reader's; /sys is the host's, bound read-only):
	// alone, only loopback; with network, the host's interfaces.
	ifaces := "tail -n +3 /proc/net/dev | cut -d: -f1 | tr -d ' ' | sort | tr '\\n' ' '"
	d = run(tools.Job{Command: ifaces})
	add("no_network_only_lo", d.Exit == 0 && slices.Equal(strings.Fields(string(d.Stdout)), []string{"lo"}), string(d.Stdout))
	d = run(tools.Job{Command: ifaces, Network: true, Write: true})
	add("network_sees_host", d.Exit == 0 && len(strings.Fields(string(d.Stdout))) > 1, "")

	// run: the workspace takes writes, the outside folder does not; marked runs the reverse.
	d = run(tools.Job{Command: "echo w > " + ws + "/w && cat " + ws + "/w", Write: true})
	add("run_writes_workspace", d.Exit == 0 && strings.TrimSpace(string(d.Stdout)) == "w", string(d.Stderr))
	d = run(tools.Job{Command: "echo w > " + ws + "/outside/w", Write: true})
	add("run_cannot_write_outside", d.Exit != 0, "")
	d = run(tools.Job{Command: "echo w > " + ws + "/m", Write: true, Network: true})
	add("marked_run_cannot_write_workspace", d.Exit != 0, "")
	d = run(tools.Job{Command: "echo page > " + ws + "/outside/page && cat " + ws + "/outside/page", Write: true, Network: true})
	add("marked_run_writes_outside", d.Exit == 0 && strings.TrimSpace(string(d.Stdout)) == "page", string(d.Stderr))
	d = run(tools.Job{Command: "cat " + ws + "/outside/page"})
	add("unmarked_read_sees_no_outside", d.Exit != 0, string(d.Stdout))

	// The environment is cleared but for PATH, HOME and the named secrets.
	d = run(tools.Job{Command: "env | cut -d= -f1 | sort | tr '\\n' ' '", Env: map[string]string{"TOKEN": "x"}})
	keys := strings.Fields(string(d.Stdout))
	keys = slices.DeleteFunc(keys, func(k string) bool { return k == "PWD" || k == "SHLVL" || k == "_" }) // the shell's own
	add("env_cleared", slices.Equal(keys, []string{"HOME", "PATH", "TOKEN"}), strings.Join(keys, " "))

	// A job past its timeout is ended: the runner kills its sandbox's pid 1, and with it
	// every process in the job's pid namespace.
	t := time.Now()
	d = run(tools.Job{Command: "sleep 30", Timeout: time.Second})
	add("timeout_ends_job", d.Exit != 0 && time.Since(t) < 10*time.Second, fmt.Sprint(d.Exit))

	// pdftotext through the sandbox, as the agent reads an attachment.
	// The fixture writes WinAnsi Helvetica (ASCII here); Chromium's PDF carries every line.
	want := map[string][]string{"1/fixture.pdf": fixtures.InvoiceLines, "2/chromium.pdf": lines}
	pdfs := map[string][]byte{"1/fixture.pdf": fixtures.PDF(fixtures.InvoiceLines)}
	if *chrome != "" {
		b, err := printPDF(*chrome, root)
		if add("chromium_prints_pdf", err == nil, ""); err != nil {
			fail(err)
		}
		pdfs["2/chromium.pdf"] = b
	}
	if d = run(tools.Job{Put: pdfs}); d.Exit != 0 {
		fail(fmt.Errorf("put: %s", d.Error))
	}
	pdfVer, _ := exec.Command("pdftotext", "-v").CombinedOutput()
	names := make([]string, 0, len(pdfs))
	for n := range pdfs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		d = run(tools.Job{Command: "pdftotext outside/" + n + " -", Outside: true})
		var miss []string
		for _, l := range want[n] {
			if !strings.Contains(string(d.Stdout), l) {
				miss = append(miss, l)
			}
		}
		add("pdftotext_reads: "+n, d.Exit == 0 && len(miss) == 0, strings.Join(miss, " | ")+string(d.Stderr))
	}
	report(ver, checks, took, pdfVer)
	for _, c := range checks {
		if !c.Pass {
			os.Exit(1)
		}
	}
}

// lines are the fixture invoice's, with one line of the characters a mailed invoice
// carries beyond ASCII (an en dash, a euro sign, accented letters).
var lines = append(append([]string{}, fixtures.InvoiceLines...), "Récépissé – 12,50 €")

// printPDF prints the invoice lines to PDF with headless Chromium.
func printPDF(chrome, dir string) ([]byte, error) {
	var b strings.Builder
	b.WriteString("<!doctype html><meta charset=utf-8><body style='font-family:sans-serif'>")
	for _, l := range lines {
		b.WriteString("<p>" + html.EscapeString(l) + "</p>")
	}
	page := filepath.Join(dir, "invoice.html")
	out := filepath.Join(dir, "invoice.pdf")
	os.WriteFile(page, []byte(b.String()), 0o600)
	c := exec.Command(chrome, "--headless", "--no-sandbox", "--disable-gpu", "--no-pdf-header-footer", "--user-data-dir="+filepath.Join(dir, "profile"), "--print-to-pdf="+out, "file://"+page)
	if o, err := c.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("%v: %s", err, o)
	}
	return os.ReadFile(out)
}

func report(ver []byte, checks []check, took []time.Duration, pdfVer []byte) {
	b, _ := json.Marshal(checks)
	h := sha256.Sum256(b)
	sort.Slice(took, func(i, j int) bool { return took[i] < took[j] })
	med := 0.0
	if len(took) > 0 {
		med = took[len(took)/2].Seconds() * 1000
	}
	pass := 0
	for _, c := range checks {
		if c.Pass {
			pass++
		}
	}
	first := func(b []byte) string { return strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0]) }
	j, _ := json.Marshal(map[string]any{"bwrap": first(ver), "pdftotext": first(pdfVer), "arch": runtime.GOARCH,
		"checks": checks, "passed": fmt.Sprintf("%d/%d", pass, len(checks)), "job_ms_median": float64(int(med*10)) / 10, "jobs": len(took), "same": hex.EncodeToString(h[:8])})
	fmt.Println(string(j))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "probe:", err)
	os.Exit(1)
}
