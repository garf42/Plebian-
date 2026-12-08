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

// refused: firmware/meta.py on the tag's policy with key set to the raw JSON value (deleted
// when value is empty) fails the build and writes no JSON.
func refused(t *testing.T, rows map[string][2]string) {
	t.Helper()
	b, err := os.ReadFile("omi/cv1-bootloader-policy.json")
	if err != nil {
		t.Fatal(err)
	}
	for name, row := range rows {
		var policy map[string]json.RawMessage
		if err := json.Unmarshal(b, &policy); err != nil {
			t.Fatal(err)
		}
		if key, value := row[0], row[1]; value == "" {
			delete(policy, key)
		} else {
			policy[key] = json.RawMessage(value)
		}
		body, err := json.Marshal(policy)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		p := filepath.Join(t.TempDir(), "policy.json")
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := meta(p); err == nil || len(out) != 0 {
			t.Errorf("%s: a policy %s gave %q (%v)", name, body, out, err)
		}
	}
}

// n.firmware D15: a policy that names no bootloader, or names one that is not a SHA-256 in
// 64 lowercase hex characters, fails the build and writes no JSON: a package that names
// none would be offered to no pendant, and one that names a malformed digest to none either.
func TestPackageMetaRefusesPolicyWithoutLoaders(t *testing.T) {
	d := approved(t)[0]
	const k = "approved_boot_sha256"
	refused(t, map[string][2]string{
		"no list":            {k, ""},
		"null":               {k, `null`},
		"an empty list":      {k, `[]`},
		"a string":           {k, `"` + d + `"`},
		"uppercase":          {k, `["` + d[:63] + `D"]`},
		"63 characters":      {k, `["` + d[:63] + `"]`},
		"65 characters":      {k, `["` + d + `0"]`},
		"a number among":     {k, `["` + d + `",1]`},
		"not hex":            {k, `["` + d[:63] + `g"]`},
		"a trailing newline": {k, `["` + d + `\n"]`},
	})
}

// n.firmware D16: the policy's digests are of what the pendant's 19B10043 reading digests at
// the tag (the policy's schema 1; the 65536 bytes from address 0, unwritten bytes 0xff:
// firmware/meta.py REGION); a policy that says otherwise fails the build, since the app
// would compare its digests with a reading of other bytes.
func TestPackageMetaRefusesPolicyOfAnotherRegion(t *testing.T) {
	refused(t, map[string][2]string{
		"schema 2":     {"schema_version", `2`},
		"schema true":  {"schema_version", `true`},
		"no schema":    {"schema_version", ""},
		"start 4096":   {"region_start", `4096`},
		"no start":     {"region_start", ""},
		"end 32768":    {"region_end", `32768`},
		"end 131072":   {"region_end", `131072`},
		"end a string": {"region_end", `"65536"`},
		"end 65536.5":  {"region_end", `65536.5`},
		"no end":       {"region_end", ""},
		"fill 0":       {"fill", `0`},
		"no fill":      {"fill", ""},
	})
}
