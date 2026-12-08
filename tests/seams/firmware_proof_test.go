// Package seams drives seams statically: what one node hands another, read where both sides
// name it.
package seams

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"plebian/server/firmware"
)

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// job returns a workflow job's block: from its key to the next job's.
func job(t *testing.T, yml, name string) string {
	t.Helper()
	i := strings.Index(yml, "\n  "+name+":\n")
	if i < 0 {
		t.Fatalf("no job %q", name)
	}
	rest := yml[i+1:]
	if j := regexp.MustCompile(`\n  [a-z]+:\n`).FindStringIndex(rest[len(name)+3:]); j != nil {
		return rest[:len(name)+3+j[0]]
	}
	return rest
}

// n.firmware → n.proof: the DFU package. The release builds it from its own commit with the
// firmware workflow, publishes exactly the assets build.sh writes under the name the server's
// install fetches, keeps Omi's packaging evidence out of the release, and ships the server
// whether or not the package was built.
func TestFirmwareToProof(t *testing.T) {
	rel := read(t, "../../.github/workflows/release.yml")
	fw := job(t, rel, "firmware")
	if !strings.Contains(fw, "uses: ./.github/workflows/firmware.yml") || !strings.Contains(fw, "ref: ${{ needs.which.outputs.sha }}") {
		t.Fatalf("the release does not build the package from its commit:\n%s", fw)
	}
	pub := job(t, rel, "publish")
	if !regexp.MustCompile(`needs: \[[^\]]*\bfirmware\b`).MatchString(pub) {
		t.Fatal("publish does not wait for the package")
	}
	if strings.Contains(pub, "needs.firmware.result") || !strings.Contains(pub, "needs.server.result == 'success'") {
		t.Fatal("the server's release must not wait on the package building")
	}
	if !strings.Contains(pub, "pattern: '!firmware-evidence'") {
		t.Fatal("Omi's packaging evidence would be published as release assets")
	}

	wf := read(t, "../../.github/workflows/firmware.yml")
	if !strings.Contains(wf, "name: firmware\n          path: dist/"+firmware.Asset+"*") {
		t.Fatalf("the firmware workflow does not upload the %s assets as the artifact publish takes", firmware.Asset)
	}
	if !strings.Contains(wf, "workflow_call:") || !strings.Contains(wf, "firmware/build.sh dist") {
		t.Fatal("the firmware workflow is not the release's package build")
	}
	build := read(t, "../../firmware/build.sh")
	for _, a := range []string{firmware.Asset + ".zip", firmware.Asset + ".zip.sha256", firmware.Asset + ".json"} {
		if !strings.Contains(build, a) {
			t.Errorf("firmware/build.sh writes no %s", a)
		}
	}
	// The JSON is firmware/meta.py's, run on the tag's bootloader policy; its fields are the
	// ones the server reads (firmware.Meta; tests/firmware/meta_test.go decodes it into one).
	if !strings.Contains(build, `"$here/meta.py"`) || !strings.Contains(build, `"$policy" > "$work/`+firmware.Asset+`.json"`) {
		t.Error("firmware/build.sh does not write the package's JSON with firmware/meta.py on the tag's policy")
	}
	meta := read(t, "../../firmware/meta.py")
	for _, k := range []string{`"tag"`, `"commit"`, `"model"`, `"firmware"`, `"bootloaders"`} {
		if !strings.Contains(meta, k) {
			t.Errorf("firmware/meta.py's JSON has no %s", k)
		}
	}
}

// n.proof D98: the pin's probe reads firmware/omi.pin, so a push that moves the pin runs the
// probes workflow and the move's own probe result is CI's, not a hand's.
func TestPinMoveRunsItsProbe(t *testing.T) {
	if !strings.Contains(read(t, "../probes/firmware/probe_pin.sh"), `. "$repo/firmware/omi.pin"`) {
		t.Fatal("the pin's probe no longer reads firmware/omi.pin")
	}
	paths := regexp.MustCompile(`(?m)^  push:\n(?:    #.*\n)*    paths: \[(.*)\]$`).FindStringSubmatch(read(t, "../../.github/workflows/probes.yml"))
	if paths == nil || !strings.Contains(paths[1], "'firmware/omi.pin'") {
		t.Fatal("a push moving firmware/omi.pin does not run the probes workflow")
	}
}
