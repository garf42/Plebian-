package acceptance

import (
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"
)

// TestSitesReachEveryAssertion: what Undriven requires of each scenario (Sites) is every site
// first_red.py places in that scenario's block, and each helper site (assertA04, assertA05)
// is reached from the Assert of a scenario that calls it; only the harness's own
// VersionIsCommit, which Run calls, is reached from none. Sites are compared by place
// (file:line:column), so one whose predicate reads like another's is not taken for it
// (n.proof D34). Runs without a box.
func TestSitesReachEveryAssertion(t *testing.T) {
	out, err := exec.Command("python3", "-I", "first_red.py", "sites").Output()
	if err != nil {
		t.Fatalf("first_red.py sites: %v", err)
	}
	reached := map[string]map[string]Site{} // scenario → place → site
	any := map[string]Site{}
	for id, s := range scenarios {
		if s.Drive != nil {
			reached[id] = Sites(id)
			for at, site := range reached[id] {
				any[at] = site
			}
		}
	}
	var lost []string
	for _, ln := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(ln)
		sc, site, at := f[0], Site{f[1], f[2]}, f[3]
		switch {
		case sc != "*" && reached[sc][at] != site:
			lost = append(lost, sc+"/"+site.ID+"@"+site.Stamp+" "+at)
		case sc == "*" && any[at] != site && site.ID != "version_is_commit":
			lost = append(lost, "helper "+site.ID+"@"+site.Stamp+" "+at)
		}
	}
	if len(lost) > 0 {
		t.Fatalf("sites no scenario's Assert reaches, so TestNonVacuity would not require them: %v", lost)
	}
	if a05 := Sites("A05"); len(a05) == 0 || !containsID(a05, "words_heard") {
		t.Fatalf("A05's Assert hands its *C to assertA05, whose words_heard is not reached: %v", a05)
	}
}

// TestSitesKeyedBySite: two c.Check calls whose predicates read alike, one in a scenario's
// Assert and one in a helper it hands its *C to, are two sites, each required of the
// undriven run on its own (n.proof D34: keyed by stamp, the helper's went unrequired
// whenever the Assert's own was evaluated).
func TestSitesKeyedBySite(t *testing.T) {
	// Written with stand-ins for register and Check, so first_red.py does not read these as
	// the package's own sites.
	src := strings.NewReplacer("REG", "register", "CHK", "Check").Replace("package acceptance\n\nfunc init() {\n\tREG(Scenario{ID: \"A99\", Assert: func(h *H, c *C) {\n\t\tc.CHK(\"own\", ok, \"\")\n\t\thelper(c)\n\t}})\n}\n\nfunc helper(c *C) {\n\tc.CHK(\"own\", ok, \"\")\n}\n")
	got := sitesIn(fstest.MapFS{"x.go": {Data: []byte(src)}}, "A99")
	if len(got) != 2 || got["x.go:5:5"].ID != "own" || got["x.go:11:4"] != got["x.go:5:5"] {
		t.Fatalf("two sites alike in id and predicate, at x.go:5:5 and x.go:11:4; Sites holds %v", got)
	}
}

func containsID(m map[string]Site, id string) bool {
	for _, v := range m {
		if v.ID == id {
			return true
		}
	}
	return false
}
