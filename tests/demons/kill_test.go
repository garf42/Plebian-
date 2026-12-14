package demons

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// kill.sh's verdicts, read from what go test printed: `pass` only on the kill test seen run and
// passed, `fail` only on a red, so a control that ran nothing or went red stops demons.yml's
// demon job before the demon is installed (n.proof D62). The toolchain is a stand-in on PATH
// that builds empty files and prints the run each case names.
func TestKillVerdicts(t *testing.T) {
	script, err := filepath.Abs("kill.sh")
	if err != nil {
		t.Fatal(err)
	}
	ws, bin, cache := t.TempDir(), t.TempDir(), t.TempDir()
	for _, d := range []string{"tests/fixtures", "tests/acceptance"} {
		if err := os.MkdirAll(filepath.Join(ws, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	v013sh, err := os.ReadFile("../acceptance/v013.sh")
	if err != nil {
		t.Fatal(err)
	}
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	lib := filepath.Join(cache, "github.com/k2-fsa/sherpa-onnx-go-linux@v0/lib", arch+"-unknown-linux-gnu")
	for p, body := range map[string]string{
		filepath.Join(ws, "LICENSE"): "", filepath.Join(ws, "NOTICE.md"): "", filepath.Join(lib, "x.so"): "", filepath.Join(ws, "restic"): "",
		filepath.Join(bin, "bwrap"):                   "#!/bin/sh\n",
		filepath.Join(ws, "tests/acceptance/v013.sh"): string(v013sh),
		filepath.Join(bin, "dpkg"):                    "#!/bin/sh\necho amd64\n",
		// curl as v013.sh calls it: the file -o names, or a failed fetch
		filepath.Join(bin, "curl"): "#!/bin/sh\n[ -n \"$STUB_FETCH_FAILS\" ] && { echo \"curl: (22) The requested URL returned error: 404\" >&2; exit 22; }\n" +
			"while [ $# -gt 0 ]; do [ \"$1\" = -o ] && { shift; echo fetched > \"$1\"; }; shift; done\n",
		filepath.Join(bin, "go"): "#!/bin/sh\ncase \"$1\" in\n" +
			"build) [ -n \"$STUB_BUILD_FAILS\" ] && { echo \"undefined: undefinedThing\"; exit 1; }\n" +
			"  while [ $# -gt 0 ]; do [ \"$1\" = -o ] && { shift; : > \"$1\"; }; shift; done ;;\n" +
			"env) echo \"$STUB_MODCACHE\" ;;\n" +
			"test) case \" $* \" in *\" -count=1 \"*) ;; *) echo \"ok  \tplebian/tests/acceptance\t(cached)\"; exit 0 ;; esac\n" +
			"  printf '%s' \"${PLEBIAN_V013_ARTIFACT-unset}\" > \"$GITHUB_WORKSPACE/v013.env\"\n" +
			"  printf '%s\\n' \"$STUB_OUT\"; exit \"$STUB_CODE\" ;;\nesac\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func(want, test, out, code string, env ...string) (string, error) {
		cmd := exec.Command("bash", script, want)
		cmd.Env = append(append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GITHUB_WORKSPACE="+ws, "GITHUB_SHA=0", "RUNNER_TEMP="+ws,
			"GITHUB_STEP_SUMMARY="+filepath.Join(ws, "summary.md"), "DEMON=n.x-D1", "KILL_TEST="+test, "KILL_DIR=tests/acceptance",
			"STUB_MODCACHE="+cache, "STUB_OUT="+out, "STUB_CODE="+code, "GITHUB_REPOSITORY=o/r"), env...)
		os.Remove(filepath.Join(ws, "summary.md"))
		os.Remove(filepath.Join(ws, "v013.env"))
		b, err := cmd.CombinedOutput()
		return string(b), err
	}
	for _, c := range []struct {
		name, want, test, out, code string
		ok                          bool
		says                        string
		buildFails                  bool
	}{
		{"control green", "pass", "TestA15", "=== RUN   TestA15\n--- PASS: TestA15 (4.18s)\nPASS", "0", true, "green without the demon", false},
		{"control green, a subtest", "pass", "TestNonVacuity/A10", "--- PASS: TestNonVacuity (2.4s)\n    --- PASS: TestNonVacuity/A10 (2.40s)\nPASS", "0", true, "green without the demon", false},
		{"control that ran nothing", "pass", "TestA15", "testing: warning: no tests to run\nPASS\nok  \tplebian/tests/acceptance\t0.006s [no tests to run]", "0", false, "would prove nothing", false},
		{"control that ran only the parent", "pass", "TestNonVacuity/A99", "--- PASS: TestNonVacuity (0.00s)\nPASS", "0", false, "would prove nothing", false},
		{"control that ran another test", "pass", "TestA01", "--- PASS: TestA010 (1.00s)\nPASS", "0", false, "would prove nothing", false},
		{"control skipped", "pass", "TestA19", "--- SKIP: TestA19 (0.00s)\nPASS", "0", false, "would prove nothing", false},
		{"control red", "pass", "TestA15", "--- FAIL: TestA15 (4.18s)\nFAIL", "1", false, "would prove nothing", false},
		{"control printing a pass then exiting red", "pass", "TestA15", "--- PASS: TestA15 (4.18s)\npanic: after", "2", false, "would prove nothing", false},
		// D77: go test's red exit is 1; a PASS-shaped line the test printed before its own FAIL is no control.
		{"control printing a pass then red at exit 1", "pass", "TestA15", "--- PASS: TestA15 (1.00s)\n--- FAIL: TestA15 (1.00s)\nFAIL", "1", false, "would prove nothing", false},
		{"demon red", "fail", "TestA15", "--- FAIL: TestA15 (4.18s)\nFAIL", "1", true, "red, as it must be", false},
		{"demon green", "fail", "TestA15", "--- PASS: TestA15 (4.18s)\nPASS", "0", false, "passed with the demon installed", false},
		{"demon red, a subtest", "fail", "TestNonVacuity/A10", "--- FAIL: TestNonVacuity (2.4s)\n    --- FAIL: TestNonVacuity/A10 (2.40s)\nFAIL", "1", true, "red, as it must be", false},
		// D68: a package that does not build exits 1 with no test run; another test's red is not the kill test's.
		{"demon that broke the build", "fail", "TestDecoyLineFromClosedLoops", "# plebian/tests/underlay\n./decoy_test.go:169:17: undefined: undefinedThing\nFAIL\tplebian/tests/underlay [build failed]\nFAIL", "1", false, "not seen red with the demon", false},
		{"demon red in another test", "fail", "TestA15", "--- FAIL: TestA150 (1.00s)\nFAIL", "1", false, "not seen red with the demon", false},
		// D77: the FAIL line is the kill test's own, at its line's start: one quoted inside a log
		// line, or a test whose name begins the kill test's, is no kill.
		{"demon whose FAIL is inside a line", "fail", "TestA15", "    x_test.go:3: said --- FAIL: TestA15 (1.00s)\nFAIL", "1", false, "not seen red with the demon", false},
		{"demon red in a test whose name begins the kill test's", "fail", "TestA15", "--- FAIL: TestA1 (1.00s)\nFAIL", "1", false, "not seen red with the demon", false},
		// D69: the release artifact not built stops either run; a PASS inside a line is no PASS; a cached run is no run.
		{"artifact not built", "pass", "TestA15", "=== RUN   TestA15\n--- PASS: TestA15 (4.18s)\nPASS", "0", false, "the release artifact did not build", true},
		{"control whose PASS is inside a line", "pass", "TestA15", "    x_test.go:3: said --- PASS: TestA15 (1.00s)\nPASS", "0", false, "would prove nothing", false},
	} {
		var env []string
		if c.buildFails {
			env = append(env, "STUB_BUILD_FAILS=1")
		}
		summary := filepath.Join(ws, "summary.md")
		out, err := run(c.want, c.test, c.out, c.code, env...)
		if (err == nil) != c.ok || !strings.Contains(string(out), c.says) {
			t.Errorf("%s: kill.sh %s exited %v, want ok=%v and %q: %s", c.name, c.want, err, c.ok, c.says, out)
		}
		// D77: the kill test's own line read for a verdict is printed to the job log and the
		// step summary, so a run's reader can quote it.
		if c.ok {
			own := map[string]string{"pass": "--- PASS: ", "fail": "--- FAIL: "}[c.want] + c.test + " ("
			sum, _ := os.ReadFile(summary)
			if !strings.Contains(string(out), own) || !strings.Contains(string(sum), own) {
				t.Errorf("%s: kill.sh %s printed no %q line to the log and the summary: %s; summary: %s", c.name, c.want, own, out, sum)
			}
		}
	}
	// A scenario that stops at a helper's fatal prints no RESULT line and no _test.go line:
	// kill.sh prints every line a Go file printed, so the run's reader sees where it stopped.
	if out, err := run("fail", "TestA15", "    harness.go:169: the box did not come back\n--- FAIL: TestA15 (4.18s)\nFAIL", "1"); err != nil || !strings.Contains(out, "harness.go:169: the box did not come back") {
		t.Errorf("a helper's fatal: kill.sh fail exited %v and printed no harness.go line: %s", err, out)
	}
	// A28's kill tests run over v0.1.3's release artifact, fetched first and named to the
	// test; a fetch that fails stops the run before any test; no other kill test is given one.
	v013 := filepath.Join(ws, "v013", "plebian-linux-amd64.tar.gz")
	for _, c := range []struct {
		name, want, test, out, code, fetchFails string
		ok                                      bool
		says, artifact                          string
	}{
		{"A28 control green", "pass", "TestA28", "--- PASS: TestA28 (300.1s)\nPASS", "0", "", true, "green without the demon", v013},
		{"A28 demon red", "fail", "TestA28", "--- FAIL: TestA28 (300.1s)\nFAIL", "1", "", true, "red, as it must be", v013},
		{"A28 undriven", "fail", "TestNonVacuity/A28", "--- FAIL: TestNonVacuity (90.0s)\n    --- FAIL: TestNonVacuity/A28 (90.0s)\nFAIL", "1", "", true, "red, as it must be", v013},
		{"A28 v0.1.3 not fetched", "pass", "TestA28", "--- PASS: TestA28 (300.1s)\nPASS", "0", "1", false, "v0.1.3's release artifact did not fetch (pass)", ""},
		{"A28 v0.1.3 not fetched, demon run", "fail", "TestA28", "--- FAIL: TestA28 (300.1s)\nFAIL", "1", "1", false, "v0.1.3's release artifact did not fetch (fail)", ""},
		{"another scenario", "pass", "TestA20", "--- PASS: TestA20 (80.0s)\nPASS", "0", "1", true, "green without the demon", "unset"},
	} {
		out, err := run(c.want, c.test, c.out, c.code, "STUB_FETCH_FAILS="+c.fetchFails)
		if (err == nil) != c.ok || !strings.Contains(out, c.says) {
			t.Errorf("%s: kill.sh %s exited %v, want ok=%v and %q: %s", c.name, c.want, err, c.ok, c.says, out)
		}
		got, _ := os.ReadFile(filepath.Join(ws, "v013.env"))
		if string(got) != c.artifact {
			t.Errorf("%s: the kill test ran with PLEBIAN_V013_ARTIFACT %q, want %q", c.name, got, c.artifact)
		}
		if c.artifact == v013 {
			if b, err := os.ReadFile(v013 + ".sha256"); err != nil || len(b) == 0 {
				t.Errorf("%s: no published sha256 beside the fetched artifact: %v", c.name, err)
			}
		}
	}
}
