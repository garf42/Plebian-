package firmware

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	pkg "plebian/server/firmware"
)

// meta runs firmware/meta.py as firmware/build.sh does, on policy.
func meta(policy string) ([]byte, error) {
	return exec.Command("python3", "-I", "-B", "../../firmware/meta.py", "Omi_CV1_vX", "c0ffee", "Omi CV 1", "3.0.0", policy).Output()
}

// approved is the tag's policy's approved_boot_sha256, from the copy here, which
// firmware/build.sh checks equal to the tag's.
func approved(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile("omi/cv1-bootloader-policy.json")
	if err != nil {
		t.Fatal(err)
	}
	var policy struct {
		Approved []string `json:"approved_boot_sha256"`
	}
	if err := json.Unmarshal(b, &policy); err != nil || len(policy.Approved) == 0 {
		t.Fatalf("the tag's policy approves no bootloader: %v", err)
	}
	return policy.Approved
}

// n.firmware D14 (the seam n.firmware → n.api): the package's JSON, as the server reads it
// (firmware.Meta), names the bootloaders the tag's policy approves, every one in the policy's
// order, beside the tag, commit, model and revision build.sh hands it.
func TestPackageMetaNamesApprovedBootloaders(t *testing.T) {
	want := approved(t)
	out, err := meta("omi/cv1-bootloader-policy.json")
	if err != nil {
		t.Fatalf("firmware/meta.py on the tag's policy: %v", err)
	}
	var m pkg.Meta
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("the package's JSON %s: %v", out, err)
	}
	if m.Tag != "Omi_CV1_vX" || m.Commit != "c0ffee" || m.Model != "Omi CV 1" || m.Firmware != "3.0.0" || !slices.Equal(m.Bootloaders, want) {
		t.Fatalf("the package's JSON %s names bootloaders %q; the tag's policy approves %q", out, m.Bootloaders, want)
	}
}

// n.firmware D15: a policy that names no bootloader, or names one that is not a SHA-256 in
// 64 lowercase hex characters, fails the build and writes no JSON: a package that names
// none would be offered to no pendant, and one that names a malformed digest to none either.
func TestPackageMetaRefusesPolicyWithoutLoaders(t *testing.T) {
	d := approved(t)[0]
	for name, body := range map[string]string{
		"no list":            `{"schema_version":1}`,
		"null":               `{"approved_boot_sha256":null}`,
		"an empty list":      `{"approved_boot_sha256":[]}`,
		"a string":           `{"approved_boot_sha256":"` + d + `"}`,
		"uppercase":          `{"approved_boot_sha256":["` + d[:63] + `D"]}`,
		"63 characters":      `{"approved_boot_sha256":["` + d[:63] + `"]}`,
		"65 characters":      `{"approved_boot_sha256":["` + d + `0"]}`,
		"a number among":     `{"approved_boot_sha256":["` + d + `",1]}`,
		"not hex":            `{"approved_boot_sha256":["` + d[:63] + `g"]}`,
		"a trailing newline": `{"approved_boot_sha256":["` + d + `\n"]}`,
	} {
		p := filepath.Join(t.TempDir(), "policy.json")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := meta(p); err == nil || len(out) != 0 {
			t.Errorf("%s: a policy %s gave %q (%v)", name, body, out, err)
		}
	}
}
