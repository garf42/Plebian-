package acceptance

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
)

// TestManifest: the manifest lists exactly the scenarios registered here, in order of
// their ids, each with a runner; a retired id is listed nowhere and never reused.
func TestManifest(t *testing.T) {
	b, err := os.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Scenarios []struct{ ID, Runner string }
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for id := range scenarios {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if want := "A01 A02 A03 A04 A05 A06 A07 A08 A09 A10 A13 A15 A16 A17 A18 A19 A20 A21 A22 A23 A24 A25 A26 A27 A28"; strings.Join(ids, " ") != want {
		t.Fatalf("registered %v, the intent predicate names %s", ids, want)
	}
	if len(m.Scenarios) != len(ids) {
		t.Fatalf("manifest lists %d scenarios, %d are registered (%v)", len(m.Scenarios), len(ids), ids)
	}
	for i, s := range m.Scenarios {
		if s.ID != ids[i] || s.Runner == "" {
			t.Fatalf("entry %d is %q (runner %q), want %s", i, s.ID, s.Runner, ids[i])
		}
	}
	for _, gone := range []string{"A11", "A12", "A14"} {
		if _, ok := scenarios[gone]; ok {
			t.Fatalf("%s is retired and registered again", gone)
		}
	}
}

// TestVersionIsCommitUnderTest: the installed server reports the commit under test,
// so no scenario passes against a mock or a dev build.
func TestVersionIsCommitUnderTest(t *testing.T) {
	h := Install(t)
	c := &C{Scenario: "version"}
	h.VersionIsCommit(c)
	if len(c.Errors) > 0 {
		t.Fatal(c.Errors)
	}
}
