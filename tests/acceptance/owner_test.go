package acceptance

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// ownerRoot is install's default root, where the owner's install goes.
const ownerRoot = "/opt/plebian"

// usualGap is the loop's cold-start pause before it takes an owner message (core.Defaults
// UsualGap, one minute), on the host's clock: the owner's install has no clock fixture.
const usualGap = time.Minute

// TestOwnerPath drives the setup the owner runs with Claude Code on the box
// (.claude/skills/setup/SKILL.md), each step through the command or request the skill
// names: install with its defaults (root /opt/plebian, the host's clock, the speech models
// and the browser), both services active, the version endpoint, pairing from the link
// install prints as the app's Pair page does, the model on the fixture provider as
// Settings → Model does, a message and its reply, the rebuild check, install again over
// the root (the same command updates), uninstall. The
// tailnet is off: a box in CI has no owner to open its sign-in link. Not a scenario.
func TestOwnerPath(t *testing.T) {
	if _, err := os.Stat(ownerRoot); err == nil {
		t.Fatalf("%s exists: this test installs into the default root of a box without Plebian", ownerRoot)
	}
	bin := Artifact(t)
	args := []string{bin, "install", "--no-tailnet"}
	if d := os.Getenv("PLEBIAN_SPEECH_FROM"); d != "" {
		args = append(args, "--speech-from", d)
	}
	if d := os.Getenv("PLEBIAN_BROWSER_FROM"); d != "" {
		args = append(args, "--browser-from", d)
	}
	installed := filepath.Join(ownerRoot, "bin", "plebian")
	t.Cleanup(func() {
		if _, err := os.Stat(installed); err == nil {
			sudo(installed, "uninstall").Run()
		}
	})
	out := runOut(t, sudo(args...))
	t.Logf("install:\n%s", out)

	// The link install prints is what the Pair page takes (typed or scanned).
	m := regexp.MustCompile(`plebian://pair\?addr=(\S+)&code=(\S+)`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("install printed no pairing link")
	}
	h := &H{T: t, Root: ownerRoot, Addr: m[1], Fixtures: map[string]*Fixture{}, http: &http.Client{Timeout: 60 * time.Second}, Started: time.Now()}

	for _, s := range []struct{ user, unit string }{{"plebian", "plebian.service"}, {"plebian-tools", "plebian-runner.service"}} {
		state, _ := sudo("systemctl", "--user", "-M", s.user+"@", "is-active", s.unit).Output()
		if strings.TrimSpace(string(state)) != "active" {
			t.Errorf("%s of %s is %q", s.unit, s.user, strings.TrimSpace(string(state)))
		}
	}
	var v struct{ Commit, Version string }
	if st := h.Do("GET", "/v1/version", nil, &v, false); st != 200 {
		t.Fatalf("GET /v1/version answered %d", st)
	}
	if want := os.Getenv("PLEBIAN_COMMIT"); want != "" && v.Commit != want {
		t.Errorf("the server reports %q, commit under test is %q", v.Commit, want)
	}

	h.pair(m[2])
	var cards struct{ Cards []map[string]any }
	h.Do("GET", "/v1/setup", nil, &cards, true)
	status := map[string]string{}
	for _, c := range cards.Cards {
		id, _ := c["id"].(string)
		s, _ := c["status"].(string)
		status[id] = s
	}
	if status["pair"] != "1 devices" || status["server"] != v.Version {
		t.Errorf("Settings after pairing: pair %q, server %q (version %q)", status["pair"], status["server"], v.Version)
	}

	reply := "The gravel comes Wednesday, by the culvert."
	f := h.Model("anthropic", []map[string]any{{"match": "gravel", "reply": map[string]any{"text": reply}}})
	h.Do("GET", "/v1/setup", nil, &cards, true)
	for _, c := range cards.Cards {
		if c["id"] == "model" && c["status"] == "not set" {
			t.Errorf("the Model card reads %q after a main model was picked", c["status"])
		}
	}
	if st := h.Do("POST", "/v1/messages", map[string]string{"client_msg_id": "owner-path-1", "text": "when is the gravel coming?", "sent_at": time.Now().UTC().Format(time.RFC3339Nano)}, nil, true); st != 200 {
		t.Fatalf("message: %d", st)
	}
	// Other scenarios allow a reply 60 s once the owner's pause has passed.
	if !Until(usualGap+60*time.Second, func() bool { return len(AgentMessages(h.Today())) > 0 }) {
		t.Errorf("no reply on Today; the model fixture received %d requests", len(Requests(t, f)))
	} else if got := AgentMessages(h.Today()); got[0] != reply {
		t.Errorf("Today shows %q", got)
	}
	rep := h.Replay()
	if turns, _ := rep["turns"].(float64); turns < 1 || rep["ok"] != true {
		t.Errorf("replay --verify: %v", rep)
	}

	// The same command updates (PL-08): install over the root restarts both services on the
	// program it laid down and keeps the store, the pairing and the key. Without a browser
	// to swap in, so nothing but the update itself restarts the server.
	mainPID := func() string {
		b, _ := sudo("systemctl", "--user", "-M", "plebian@", "show", "-p", "MainPID", "--value", "plebian.service").Output()
		return strings.TrimSpace(string(b))
	}
	before := mainPID()
	again := []string{bin, "install", "--no-tailnet", "--browser-from", "none"}
	if d := os.Getenv("PLEBIAN_SPEECH_FROM"); d != "" {
		again = append(again, "--speech-from", d)
	}
	out = runOut(t, sudo(again...))
	if m = regexp.MustCompile(`plebian://pair\?addr=(\S+)&code=(\S+)`).FindStringSubmatch(out); m == nil {
		t.Fatalf("the second install printed no pairing link:\n%s", out)
	}
	h.Addr = m[1] // a restarted server picks a new free local port (PL-07)
	if after := mainPID(); after == before || after == "" || after == "0" {
		t.Errorf("install over the root left the server as it was (MainPID %s, then %s)", before, after)
	}
	if got := AgentMessages(h.Today()); len(got) != 1 || got[0] != reply {
		t.Errorf("after the second install, Today read with the first pairing shows %q", got)
	}

	runOut(t, sudo(installed, "uninstall"))
	if _, err := os.Stat(ownerRoot); err == nil {
		t.Errorf("%s is still there after uninstall", ownerRoot)
	}
	for _, u := range []string{"plebian", "plebian-tools"} {
		if exec.Command("id", u).Run() == nil {
			t.Errorf("account %s is still there after uninstall", u)
		}
		if _, err := os.Stat("/var/lib/systemd/linger/" + u); err == nil {
			t.Errorf("%s still lingers after uninstall", u)
		}
	}
}
