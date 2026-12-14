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

// TestManifestCalendarCue: A28's calendar cue reads the v0.1.3 fixture's one calendar row and
// its first line, as the fixture's README lists them (row 2, "Gravel delivery").
func TestManifestCalendarCue(t *testing.T) {
	b, err := os.ReadFile(v013Dir + "/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m v013Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	id, line := m.calendarCue()
	if id != 2 || line != "Gravel delivery" {
		t.Fatalf("calendar cue row %d line %q, want row 2 line %q", id, line, "Gravel delivery")
	}
	if !strings.Contains(calendarWords, strings.ToLower(line)) {
		t.Fatalf("A28's calendar words %q do not name the row's line %q", calendarWords, line)
	}
}
