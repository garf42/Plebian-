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
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	lib := filepath.Join(cache, "github.com/k2-fsa/sherpa-onnx-go-linux@v0/lib", arch+"-unknown-linux-gnu")
	for p, body := range map[string]string{
		filepath.Join(ws, "LICENSE"): "", filepath.Join(ws, "NOTICE.md"): "", filepath.Join(lib, "x.so"): "", filepath.Join(ws, "restic"): "",
		filepath.Join(bin, "bwrap"): "#!/bin/sh\n",
		filepath.Join(bin, "go"): "#!/bin/sh\ncase \"$1\" in\n" +
			"build) while [ $# -gt 0 ]; do [ \"$1\" = -o ] && { shift; : > \"$1\"; }; shift; done ;;\n" +
			"env) echo \"$STUB_MODCACHE\" ;;\n" +
			"test) printf '%s\\n' \"$STUB_OUT\"; exit \"$STUB_CODE\" ;;\nesac\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, want, test, out, code string
		ok                          bool
		says                        string
	}{
		{"control green", "pass", "TestA15", "=== RUN   TestA15\n--- PASS: TestA15 (4.18s)\nPASS", "0", true, "green without the demon"},
		{"control green, a subtest", "pass", "TestNonVacuity/A10", "--- PASS: TestNonVacuity (2.4s)\n    --- PASS: TestNonVacuity/A10 (2.40s)\nPASS", "0", true, "green without the demon"},
		{"control that ran nothing", "pass", "TestA15", "testing: warning: no tests to run\nPASS\nok  \tplebian/tests/acceptance\t0.006s [no tests to run]", "0", false, "would prove nothing"},
		{"control that ran only the parent", "pass", "TestNonVacuity/A99", "--- PASS: TestNonVacuity (0.00s)\nPASS", "0", false, "would prove nothing"},
		{"control that ran another test", "pass", "TestA01", "--- PASS: TestA010 (1.00s)\nPASS", "0", false, "would prove nothing"},
		{"control skipped", "pass", "TestA19", "--- SKIP: TestA19 (0.00s)\nPASS", "0", false, "would prove nothing"},
		{"control red", "pass", "TestA15", "--- FAIL: TestA15 (4.18s)\nFAIL", "1", false, "would prove nothing"},
		{"control printing a pass then exiting red", "pass", "TestA15", "--- PASS: TestA15 (4.18s)\npanic: after", "2", false, "would prove nothing"},
		{"demon red", "fail", "TestA15", "--- FAIL: TestA15 (4.18s)\nFAIL", "1", true, "red, as it must be"},
		{"demon green", "fail", "TestA15", "--- PASS: TestA15 (4.18s)\nPASS", "0", false, "passed with the demon installed"},
	} {
		cmd := exec.Command("bash", script, c.want)
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GITHUB_WORKSPACE="+ws, "GITHUB_SHA=0", "RUNNER_TEMP="+ws,
			"GITHUB_STEP_SUMMARY="+filepath.Join(ws, "summary.md"), "DEMON=n.x-D1", "KILL_TEST="+c.test, "KILL_DIR=tests/acceptance",
			"STUB_MODCACHE="+cache, "STUB_OUT="+c.out, "STUB_CODE="+c.code)
		out, err := cmd.CombinedOutput()
		if (err == nil) != c.ok || !strings.Contains(string(out), c.says) {
			t.Errorf("%s: kill.sh %s exited %v, want ok=%v and %q: %s", c.name, c.want, err, c.ok, c.says, out)
		}
	}
}
