package acceptance

import "testing"

// TestAttempt: a step an assertion reports (A01's second and unfinished-uninstall installs)
// runs under Attempt, so its Fatal ends the step alone and comes back as what it said, for
// the assertion to show as its red line; the test it ran in goes on.
func TestAttempt(t *testing.T) {
	after := false
	said := Attempt(t, func(t testing.TB) {
		t.Fatalf("install: %s", "refused")
		after = true
	})
	if said != "install: refused" || after {
		t.Fatalf("a failed step said %q (ran past its Fatal: %v)", said, after)
	}
	if said := Attempt(t, func(t testing.TB) {}); said != "" {
		t.Fatalf("a step that ran through said %q", said)
	}
}
