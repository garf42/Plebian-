package acceptance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"tailscale.com/tstest/integration/testcontrol"
)

// installWait bounds the wait for install's sign-in line: install's own wait for the box to
// join (waitTailnet's 15 minutes, server/cmd/plebian/main.go), the longest it prints for.
const installWait = 15 * time.Minute

var (
	signInLine = regexp.MustCompile(`^Sign this box into your tailnet: (\S+)$`)
	onLine     = regexp.MustCompile(`^On your tailnet as (\S+)$`)
)

// a27Reply is the model fixture's answer to the owner's message.
const a27Reply = "The gravel comes Wednesday, by the culvert."

// a27 is what A27's drive saw.
type a27 struct {
	control *testcontrol.Server
	phone   *http.Client // a tsnet node that joined the test's tailnet by itself

	joined     string // what the join said when it failed
	on         string // "On your tailnet as" ip:port
	link, code string // the pairing link's address and code
	addr       string // the address the drive reached the box at

	commit   string // the version the box answered over the tailnet
	osTried  bool   // a plain GET of the version at addr from this host's OS, no proxy
	osCommit string // the commit it answered ("" when nothing answered as the box)
	osSaid   string // its error or status

	unpaired      int // an unpaired read's status over the tailnet, and its body's length
	unpairedBytes int

	paired   bool
	pairSaid string

	reply       []string
	turns       float64
	replayOK    bool
	messageSaid string

	rows      []HeardRow
	heardSaid string
}

func init() {
	// A27 (the box's half; the app's half runs on the emulator, app/integration_test/
	// tailnet_test.dart): an installed release joins a tailnet of the test's own through the
	// sign-in link install prints; the phone's place is taken by a tsnet node that joined it
	// by itself. Everything after the join goes over the tailnet: the harness's address is the
	// box's tailnet address and its client the node's, so pairing, the message and the Omi's
	// live audio run through the same helpers as every scenario. From this host's OS nothing at
	// that address answers as the box.
	var st *a27
	register(Scenario{
		ID: "A27",
		Setup: func(t testing.TB) *H {
			st = &a27{}
			h := &H{T: t, Fixtures: map[string]*Fixture{}, Started: time.Now()}
			h.Clock = StartFixture(t, "time")
			h.Fixtures["speech"] = StartFixture(t, "speech")
			st.control = control(t, true, "")
			st.phone = phone(t, st.control)
			return h
		},
		Drive: func(h *H) { driveA27(h, st) },
		Assert: func(h *H, c *C) {
			// The drive reached the box at the address it joined the tailnet as.
			over := st.on != "" && st.addr == st.on
			c.Check("box_on_tailnet", over && st.link == st.on && strings.HasPrefix(st.on, "100.") && strings.HasSuffix(st.on, ":80"),
				"install said %q; on the tailnet as %q, the pairing link names %q, the drive reached the box at %q", st.joined, st.on, st.link, st.addr)
			c.Check("pairs_over_tailnet", over && st.paired, "over the tailnet at %q (on it as %q) the link's code paired: %v %s", st.addr, st.on, st.paired, st.pairSaid)
			c.Check("reply_over_tailnet", over && st.paired && len(st.reply) == 1 && st.reply[0] == a27Reply,
				"over the tailnet (%v, paired %v) Today shows agent messages %q %s", over, st.paired, st.reply, st.messageSaid)
			c.Check("turn_sealed", over && st.paired && st.turns >= 1 && st.replayOK,
				"over the tailnet (%v, paired %v) replay found %v sealed turns, rebuilt byte exact %v %s", over, st.paired, st.turns, st.replayOK, st.messageSaid)
			var heard HeardRow
			if len(st.rows) > 0 {
				heard = st.rows[0]
			}
			c.Check("heard_over_tailnet", over && st.paired && len(st.rows) == 1 && strings.Contains(heard.Text(), "culvert"),
				"over the tailnet (%v, paired %v) %d talk rows landed, the first heard %q %s", over, st.paired, len(st.rows), heard.Text(), st.heardSaid)
			// Each prohibition holds only with the box reached over the tailnet at that address.
			c.Check("no_os_route", over && st.paired && st.commit != "" && st.osTried && st.osCommit != st.commit,
				"the box paired over the tailnet at %q (%v, paired %v) and answered commit %q there; a plain GET there from this host's OS (tried %v) answered commit %q (%s)", st.addr, over, st.paired, st.commit, st.osTried, st.osCommit, st.osSaid)
			c.Check("unpaired_reads_nothing", over && st.unpaired == 401 && st.unpairedBytes == 0,
				"over the tailnet (%v) an unpaired read of Today answered %d with %d bytes", over, st.unpaired, st.unpairedBytes)
		},
	})
}

func driveA27(h *H, st *a27) {
	if st.joined = h.Step(func() { joinA27(h, st) }); st.joined != "" {
		return
	}
	st.addr = h.Addr
	var v struct{ Commit string }
	h.Try("GET", "/v1/version", nil, &v, false)
	st.commit = v.Commit
	// No route from this host's OS: a plain GET of the version there, with no proxy and
	// bounded as any reaction is, reaches nothing that answers as the box. A connect alone
	// proves nothing: on a host whose outbound connections a proxy takes over, a dial to any
	// address connects.
	st.osTried = true
	resp, err := (&http.Client{Timeout: joinWait, Transport: &http.Transport{}}).Get("http://" + st.addr + "/v1/version")
	if err != nil {
		st.osSaid = err.Error()
	} else {
		var o struct{ Commit string }
		json.NewDecoder(resp.Body).Decode(&o)
		resp.Body.Close()
		st.osCommit, st.osSaid = o.Commit, resp.Status
	}
	h.LastBody = nil
	st.unpaired, _ = h.Try("GET", "/v1/today", nil, nil, false)
	st.unpairedBytes = len(h.LastBody)
	if st.pairSaid = h.Step(func() { h.pair(st.code) }); st.pairSaid != "" {
		return
	}
	st.paired = h.Token != ""
	st.messageSaid = h.Step(func() {
		h.Model("anthropic", []map[string]any{{"match": "gravel", "reply": map[string]any{"text": a27Reply}}})
		h.Say("when is the gravel coming?")
		Until(60*time.Second, func() bool { return len(AgentMessages(h.Today())) > 0 })
		st.reply = AgentMessages(h.Today())
		rep := h.Replay()
		st.turns, _ = rep["turns"].(float64)
		st.replayOK = rep["ok"] == true
	})
	st.heardSaid = h.Step(func() {
		at := h.Now().Add(-10 * time.Minute)
		h.Live(Speech(h.T, h.Fixtures["speech"], talk), 0, at)
		Until(3*time.Minute, func() bool { return len(h.Heard(at)) > 0 })
		st.rows = h.Heard(at)
	})
}

// joinA27 installs the release with the test's control server, opens the sign-in link install
// prints (the control server completes it, as the owner's browser would) and takes the
// pairing link it prints once the box is on the tailnet; the harness then reaches the box at
// the link's address through the phone's node.
func joinA27(h *H, st *a27) {
	bin := Artifact(h.T)
	root := filepath.Join("/opt", fmt.Sprintf("plebian-acc-%d", time.Now().UnixNano()))
	h.Root = root
	// Registered before the install runs, so a failed install never outlives its test.
	h.T.Cleanup(func() {
		if os.Getenv("KEEP_ROOT") == "" {
			if b, err := sudo(bin, "uninstall", "--root", root).CombinedOutput(); err != nil {
				h.T.Logf("uninstall: %v %s", err, b)
			}
		}
	})
	args := []string{bin, "install", "--root", root, "--control-url", st.control.BaseURL(), "--tz", Zone, "--clock-source", h.Clock.URL("/now")}
	if d := os.Getenv("PLEBIAN_SPEECH_FROM"); d != "" {
		args = append(args, "--speech-from", d)
	}
	lines, wait := installLines(h.T, args...)
	var seen []string
	defer func() { h.Out = strings.Join(seen, "\n") }()
	signIn := await(h.T, lines, signInLine, installWait, &seen)
	if !st.control.CompleteAuth(signIn[1]) {
		h.T.Fatalf("the control server knows no sign-in at %s", signIn[1])
	}
	st.on = await(h.T, lines, onLine, joinWait, &seen)[1]
	m := await(h.T, lines, pairLink, joinWait, &seen)
	st.link, st.code = m[1], m[2]
	if err := wait(); err != nil {
		h.T.Fatalf("install: %v\n%s", err, strings.Join(seen, "\n"))
	}
	h.Addr, h.http = st.link, st.phone
}

func TestA27(t *testing.T) { Run(t, "A27") }
