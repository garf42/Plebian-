package acceptance

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"os/user"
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

// ownerZone is the zone the skill passes with --tz when the box's own is a default (the
// CI box's is UTC): the owner's, which an update must keep.
const ownerZone = Zone

// userCtl runs systemctl --user for an account against its own manager, as the skill's
// checks do: through the manager's socket, so a box without a user D-Bus answers too.
func userCtl(t testing.TB, account string, args ...string) string {
	u, err := user.Lookup(account)
	if err != nil {
		t.Fatalf("account %s: %v", account, err)
	}
	b, _ := sudo(append([]string{"runuser", "-u", account, "--", "env", "XDG_RUNTIME_DIR=/run/user/" + u.Uid, "systemctl", "--user"}, args...)...).Output()
	return strings.TrimSpace(string(b))
}

// noFailures checks install's output for the lines it prints when a part could not be put
// on the box and it went on without it (the skill reads these): on the owner's path, none.
func noFailures(t *testing.T, out string) {
	for _, l := range strings.Split(out, "\n") {
		for _, p := range []string{"speech models not installed:"} {
			if strings.HasPrefix(l, p) {
				t.Errorf("install: %s", l)
			}
		}
	}
}

// TestOwnerPath drives the setup the owner runs with Claude Code on the box
// (.claude/skills/setup/SKILL.md), each step through the command or request the skill
// names: install with its defaults but the owner's zone (root /opt/plebian, the host's
// clock and the speech models, nothing it could not put on the box), both
// services active, the version endpoint, pairing from the link install prints as the app's
// Pair page does, the model on the fixture provider as Settings → Model does (the key kept
// in the server account's secrets), a message whose turn runs a command in the tools
// sandbox and replies, the rebuild check, update over the root (the owner's settings, the
// store and the pairing kept, a v0.1.3 root's browser removed), uninstall. The tailnet is off: a box in CI has no owner to
// open its sign-in link (TestTailnetPath drives that half). Not a scenario.
func TestOwnerPath(t *testing.T) {
	if _, err := os.Stat(ownerRoot); err == nil {
		t.Fatalf("%s exists: this test installs into the default root of a box without Plebian", ownerRoot)
	}
	bin := Artifact(t)
	args := []string{bin, "install", "--no-tailnet", "--tz", ownerZone}
	if d := os.Getenv("PLEBIAN_SPEECH_FROM"); d != "" {
		args = append(args, "--speech-from", d)
	}
	installed := filepath.Join(ownerRoot, "bin", "plebian")
	t.Cleanup(func() {
		if _, err := os.Stat(installed); err == nil {
			sudo(installed, "uninstall").Run()
		}
	})
	out := runOut(t, sudo(args...))
	t.Logf("install:\n%s", out)
	noFailures(t, out)

	// The link install prints is what the Pair page takes (typed or scanned).
	m := regexp.MustCompile(`plebian://pair\?addr=(\S+)&code=(\S+)`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("install printed no pairing link")
	}
	h := &H{T: t, Root: ownerRoot, Addr: m[1], Fixtures: map[string]*Fixture{}, http: &http.Client{Timeout: 60 * time.Second}, Started: time.Now()}

	for _, s := range []struct{ user, unit string }{{"plebian", "plebian.service"}, {"plebian-tools", "plebian-runner.service"}} {
		if state := userCtl(t, s.user, "is-active", s.unit); state != "active" {
			t.Errorf("%s of %s is %q", s.unit, s.user, state)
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

	// The turn's one step runs in the tools sandbox; only a run there prints the marker
	// with the box's machine name expanded.
	arch, err := exec.Command("uname", "-m").Output()
	if err != nil {
		t.Fatalf("uname: %v", err)
	}
	ran := "sandbox-" + strings.TrimSpace(string(arch))
	reply := "The gravel comes Wednesday, by the culvert."
	f := h.Model("anthropic", []map[string]any{
		{"match": "gravel", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "read", "input": map[string]any{"command": "printf %s-%s sandbox $(uname -m)"}}}}},
		text(reply),
	})
	h.Do("GET", "/v1/setup", nil, &cards, true)
	for _, c := range cards.Cards {
		if c["id"] == "model" && c["status"] == "not set" {
			t.Errorf("the Model card reads %q after a main model was picked", c["status"])
		}
	}
	// The key typed in Settings → Model is kept on the box in the server account's secrets.
	secrets := filepath.Join(ownerRoot, "secrets", "secrets.json")
	if got := strings.Fields(runOut(t, sudo("stat", "-c", "%U %a", secrets, filepath.Dir(secrets)))); strings.Join(got, " ") != "plebian 600 plebian 700" {
		t.Errorf("%s and its directory are %v, not the server account's alone", secrets, got)
	}
	var kept map[string]string
	json.Unmarshal([]byte(runOut(t, sudo("cat", secrets))), &kept)
	key, _ := f.Info["key"].(string)
	found := false
	for _, v := range kept {
		found = found || (key != "" && v == key)
	}
	if !found {
		t.Errorf("the model key is not in %s", secrets)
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
	sandboxed := false
	for _, q := range Requests(t, f) {
		sandboxed = sandboxed || bytes.Contains(q.Body, []byte(ran))
	}
	if !sandboxed {
		t.Errorf("no request to the model carried the sandboxed command's output %q", ran)
	}
	rep := h.Replay()
	if turns, _ := rep["turns"].(float64); turns < 1 || rep["ok"] != true {
		t.Errorf("replay --verify: %v", rep)
	}

	// Update (AG-09; install run again over the root does the same, PL-08): both services
	// restart on the program it laid down; the store, the pairing, the key and the settings
	// the first install was given stay. No settings flags, as the owner runs it. A v0.1.3
	// root's browser, its profile holding Google cookies, and its staging directory go (G306).
	mainPID := func() string { return userCtl(t, "plebian", "show", "-p", "MainPID", "--value", "plebian.service") }
	before := mainPID()
	runOut(t, sudo("mkdir", "-p", filepath.Join(ownerRoot, "browser", "profile", "Default"), filepath.Join(ownerRoot, ".browser-stage")))
	runOut(t, sudo("touch", filepath.Join(ownerRoot, "browser", "profile", "Default", "Cookies")))
	again := []string{bin, "update"}
	if d := os.Getenv("PLEBIAN_SPEECH_FROM"); d != "" {
		again = append(again, "--speech-from", d)
	}
	out = runOut(t, sudo(again...))
	noFailures(t, out)
	// The models install laid down match the release's pins: the update keeps them (G073).
	if os.Getenv("PLEBIAN_SPEECH_FROM") != "" && !regexp.MustCompile(`(?m)^speech models kept: as installed, by their pinned sums$`).MatchString(out) {
		t.Errorf("the update did not keep the speech models install laid down:\n%s", out)
	}
	if m = regexp.MustCompile(`plebian://pair\?addr=(\S+)&code=(\S+)`).FindStringSubmatch(out); m == nil {
		t.Fatalf("the update printed no pairing link:\n%s", out)
	}
	h.Addr = m[1] // a restarted server picks a new free local port (PL-07)
	if after := mainPID(); after == before || after == "" || after == "0" {
		t.Errorf("the update left the server as it was (MainPID %s, then %s)", before, after)
	}
	for _, d := range []string{"browser", ".browser-stage"} {
		if sudo("test", "-e", filepath.Join(ownerRoot, d)).Run() == nil {
			t.Errorf("after the update %s is still under the root", d)
		}
	}
	var cfg struct {
		TZ      string `json:"tz"`
		Tailnet bool   `json:"tailnet"`
	}
	json.Unmarshal([]byte(runOut(t, sudo("cat", filepath.Join(ownerRoot, "config.json")))), &cfg)
	if cfg.TZ != ownerZone || cfg.Tailnet {
		t.Errorf("after the update the root's settings are zone %q, tailnet %v; installed with %s, tailnet off", cfg.TZ, cfg.Tailnet, ownerZone)
	}
	if got := AgentMessages(h.Today()); len(got) != 1 || got[0] != reply {
		t.Errorf("after the update, Today read with the first pairing shows %q", got)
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
