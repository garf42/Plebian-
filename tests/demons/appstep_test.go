package demons

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// appDemonStep is the run: body of app.yml's "Demons of the app halves" step, as the runner
// runs it (bash -e).
func appDemonStep(t *testing.T) string {
	b, err := os.ReadFile("../../.github/workflows/app.yml")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		if !strings.Contains(l, "- name: Demons of the app halves") {
			continue
		}
		for j := i + 1; j < len(lines) && strings.HasPrefix(lines[j], "        "); j++ {
			if strings.TrimSpace(lines[j]) != "run: |" {
				continue
			}
			var body []string
			for _, r := range lines[j+1:] {
				if strings.TrimSpace(r) != "" && !strings.HasPrefix(r, "          ") {
					break
				}
				body = append(body, strings.TrimPrefix(r, "          "))
			}
			return strings.Join(body, "\n")
		}
	}
	t.Fatal("app.yml has no step \"Demons of the app halves\" with a run: | body")
	return ""
}

// n.proof D78: app.yml counts an app demon killed only when its patch applied, the Omi
// simulator and the test file built with it, and a test of its kill test then ran and failed;
// every other outcome is named and the step red, and a tree the reversal cannot restore stops
// it. The step's own bash runs in a repository made for the test: each demon's patch adds
// d/<demon>, and stand-ins for go and flutter (Flutter is not on the build's box) do what the
// case names when they see that file.
func TestAppDemonStep(t *testing.T) {
	step := appDemonStep(t)
	demons := []string{"n.proof-D26", "n.proof-D27", "n.proof-D33", "n.firmware-D12", "n.app_device-D9"}
	bin := t.TempDir()
	for name, body := range map[string]string{
		// go build fails while the demon named in $GO_FAILS is installed, else writes the demons
		// installed into what it builds
		"go": "#!/bin/sh\n[ \"$1\" = build ] || exit 2\n[ -n \"$GO_FAILS\" ] && [ -e ../../d/\"$GO_FAILS\" ] && { echo 'undefined: undefinedThing'; exit 1; }\n" +
			"while [ $# -gt 0 ]; do [ \"$1\" = -o ] && { shift; (cd ../.. && grep -lx demon d/*) > \"$1\"; chmod 755 \"$1\"; }; shift; done\n",
		// flutter test, given a simulator built with the demon installed, does what $DO_<demon>
		// says (fail when unset)
		"flutter": "#!/bin/bash\nd=$(grep -lx demon ../d/*); d=${d##*/}\n[ -n \"$d\" ] && grep -qx \"d/$d\" \"$FIXTURE_BIN\" || { echo \"no demon, or a simulator built without it: '$d' '$FIXTURE_BIN'\"; exit 9; }\n" +
			"echo \"$d $*\" >> ../ran\nv=DO_${d//[.-]/_}\ncase \"${!v:-fail}\" in\n" +
			"fail) echo 'RESULT {\"pass\":false}'; echo '::group::❌ the seam (failed)'; echo '::error::0 tests passed, 1 failed.'; exit 1 ;;\n" +
			"pass) echo '::group::✅ Passing tests'; exit 0 ;;\n" +
			"load) echo \"::group::❌ loading $PWD/$2 (failed)\"; echo 'Error: Compilation failed'; exit 1 ;;\n" +
			"crash) echo 'Oops; flutter has exited unexpectedly'; exit 1 ;;\n" +
			"dirty) echo more >> ../d/\"$d\"; echo '::group::❌ the seam (failed)'; exit 1 ;;\nesac\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name string
		env  []string
		pre  string // a demon whose file is there before the step, so its patch does not apply
		ok   bool
		says []string
		ran  int // flutter runs
	}{
		{"every demon killed", nil, "", true, []string{"n.proof-D26 killed: the seam (failed)", "n.proof-D27 killed: the seam (failed)", "n.proof-D33 killed", "n.firmware-D12 killed", "n.app_device-D9 killed"}, 5},
		{"a patch that does not apply", nil, "n.proof-D27", false, []string{"demons not killed: n.proof-D27(no longer applies)", "n.proof-D33 killed"}, 4},
		{"a simulator that does not build", []string{"GO_FAILS=n.proof-D27"}, "", false, []string{"demons not killed: n.proof-D27(the Omi simulator did not build)", "n.proof-D33 killed"}, 4},
		{"a kill test that passes with the demon", []string{"DO_n_proof_D33=pass"}, "", false, []string{"demons not killed: n.proof-D33(its kill test passed)"}, 5},
		{"a kill test that does not build", []string{"DO_n_firmware_D12=load"}, "", false, []string{"demons not killed: n.firmware-D12(its kill test did not build)"}, 5},
		{"a red with no test failed", []string{"DO_n_app_device_D9=crash"}, "", false, []string{"demons not killed: n.app_device-D9(no test of its kill test ran and failed: exit 1)"}, 5},
		{"a tree left patched", []string{"DO_n_proof_D26=dirty"}, "", false, []string{"n.proof-D26: the demon's reversal does not apply: the tree stays patched"}, 1},
	} {
		ws, tmp := t.TempDir(), t.TempDir()
		for _, d := range []string{"app", "d", "tests/demons", "tests/fixtures/cmd/fixture"} {
			if err := os.MkdirAll(filepath.Join(ws, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for _, d := range demons {
			p := "diff --git a/d/" + d + " b/d/" + d + "\nnew file mode 100644\n--- /dev/null\n+++ b/d/" + d + "\n@@ -0,0 +1 @@\n+demon\n"
			if err := os.WriteFile(filepath.Join(ws, "tests/demons", d+".patch"), []byte(p), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if out, err := exec.Command("git", "-C", ws, "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("git init: %v %s", err, out)
		}
		if c.pre != "" {
			if err := os.WriteFile(filepath.Join(ws, "d", c.pre), []byte("already\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		// the simulator the job's earlier step built, without any demon
		if err := os.WriteFile(filepath.Join(tmp, "fixture"), nil, 0o755); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", "-e", "-c", step)
		cmd.Dir = ws
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "RUNNER_TEMP="+tmp, "FIXTURE_BIN="+filepath.Join(tmp, "fixture"))
		cmd.Env = append(cmd.Env, c.env...)
		out, err := cmd.CombinedOutput()
		ran, _ := os.ReadFile(filepath.Join(ws, "ran"))
		if n := strings.Count(string(ran), "\n"); (err == nil) != c.ok || n != c.ran {
			t.Errorf("%s: the step exited %v after %d flutter runs, want ok=%v after %d: %s", c.name, err, n, c.ok, c.ran, out)
		}
		for _, w := range c.says {
			if !strings.Contains(string(out), w) {
				t.Errorf("%s: the step did not say %q: %s", c.name, w, out)
			}
		}
		// every demon's reversal applied: d/ holds only what was there before the step
		left, _ := os.ReadDir(filepath.Join(ws, "d"))
		if want := map[bool]int{true: 1, false: 0}[c.pre != "" || c.name == "a tree left patched"]; len(left) != want {
			t.Errorf("%s: the step left %d demon files in the tree, want %d", c.name, len(left), want)
		}
	}
}
