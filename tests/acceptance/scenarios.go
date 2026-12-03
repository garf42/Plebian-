package acceptance

import (
	"os/exec"
	"os/user"
	"sort"
	"strings"
	"testing"
)

// Scenario is one row of the intent predicate. Drive acts through outside surfaces;
// Assert checks positive existence first, then prohibitions. Assert never drives.
type Scenario struct {
	ID     string
	Setup  func(t testing.TB) *H
	Drive  func(h *H)
	Assert func(h *H, c *C)
}

var scenarios = map[string]Scenario{}

func register(s Scenario) { scenarios[s.ID] = s }

// Run runs one scenario: setup, drive, assert; any failed assertion fails the test.
func Run(t *testing.T, id string) {
	s, ok := scenarios[id]
	if !ok || s.Drive == nil {
		t.Fatalf("%s: not built", id)
	}
	h := s.Setup(t)
	s.Drive(h)
	c := &C{Scenario: id}
	if h.Addr != "" {
		h.VersionIsCommit(c)
	}
	s.Assert(h, c)
	if len(c.Errors) > 0 {
		// The server's own account of the run: what it logged while the scenario drove it.
		if u, err := user.Lookup("plebian"); err == nil {
			if out, err := exec.Command("sudo", "-n", "journalctl", "_UID="+u.Uid, "--since", h.Started.Format("2006-01-02 15:04:05"), "--no-pager", "-o", "cat").Output(); err == nil {
				t.Logf("%s server journal since setup:\n%s", id, strings.TrimSpace(string(out)))
			}
		}
		t.Fatalf("%s failed:\n  %s", id, strings.Join(c.Errors, "\n  "))
	}
	if len(c.Passed) == 0 {
		t.Fatalf("%s asserted nothing", id)
	}
}

// Undriven runs a scenario's Assert on its setup alone (an empty store): every assertion must
// be evaluated, and fail. One its Assert skips (gated on what the drive left) could hold on an
// empty store unseen (n.proof D25).
func Undriven(t *testing.T, id string) {
	s, ok := scenarios[id]
	if !ok || s.Drive == nil {
		t.Skipf("%s: not built", id)
	}
	sites := Sites(id)
	if len(sites) == 0 {
		t.Fatalf("%s: no c.Check site found in its Assert among the sources compiled in", id)
	}
	h := s.Setup(t)
	c := &C{Scenario: id + "/undriven"}
	s.Assert(h, c)
	if len(c.Passed) > 0 {
		t.Fatalf("%s: %v hold on an empty store", id, c.Passed)
	}
	var unseen []string
	for key, site := range sites {
		if !c.Seen[key] {
			unseen = append(unseen, site.ID+"@"+site.Stamp)
		}
	}
	if len(unseen) > 0 {
		sort.Strings(unseen)
		t.Fatalf("%s: %v never evaluated on an empty store: each must hold only with the positive it presupposes, not be skipped without it", id, unseen)
	}
}

// Setup used by most scenarios: one fresh install, paired.
func fresh(t testing.TB) *H { return Install(t) }
