package acceptance

import (
	"os/exec"
	"strings"
	"testing"
)

// TestSitesReachEveryAssertion: what Undriven requires of each scenario (Sites) is every site
// first_red.py places in that scenario's block, and each helper site (assertA04, assertA05)
// is reached from the Assert of a scenario that calls it; only the harness's own
// VersionIsCommit, which Run calls, is reached from none. Runs without a box.
func TestSitesReachEveryAssertion(t *testing.T) {
	out, err := exec.Command("python3", "-I", "first_red.py", "sites").Output()
	if err != nil {
		t.Fatalf("first_red.py sites: %v", err)
	}
	reached := map[string]map[string]string{} // scenario → stamp → id
	any := map[string]bool{}
	for id, s := range scenarios {
		if s.Drive != nil {
			reached[id] = Sites(id)
			for st := range reached[id] {
				any[st] = true
			}
		}
	}
	var lost []string
	for _, ln := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(ln)
		sc, id, st := f[0], f[1], f[2]
		switch {
		case sc != "*" && reached[sc][st] != id:
			lost = append(lost, sc+"/"+id+"@"+st)
		case sc == "*" && !any[st] && id != "version_is_commit":
			lost = append(lost, "helper "+id+"@"+st)
		}
	}
	if len(lost) > 0 {
		t.Fatalf("sites no scenario's Assert reaches, so TestNonVacuity would not require them: %v", lost)
	}
	if a05 := Sites("A05"); len(a05) == 0 || !containsID(a05, "words_heard") {
		t.Fatalf("A05's Assert hands its *C to assertA05, whose words_heard is not reached: %v", a05)
	}
}

func containsID(m map[string]string, id string) bool {
	for _, v := range m {
		if v == id {
			return true
		}
	}
	return false
}
