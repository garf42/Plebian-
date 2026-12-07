package acceptance

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// The command A19 asks the model to run with the read tool, and what it prints: the digest of
// the string A19 has always asked about, by coreutils' sha256sum, which the read sandbox has
// (it binds the host's / read-only, PATH /usr/local/bin:/usr/bin:/bin). The prompt holds the
// command, never its output, so a reply holding the output read it from the call.
const a19Command = "printf plebian-live-check | sha256sum"

var a19Output = func() string { s := sha256.Sum256([]byte("plebian-live-check")); return hex.EncodeToString(s[:]) }()

// a19Bare takes off a command what a shell takes off it (quotes, escapes, spacing), so the
// command reads the same however a model typed it: `printf 'plebian-live-check' | sha256sum`
// prints the same digest.
var a19Bare = strings.NewReplacer(`'`, "", `"`, "", `\`, "", " ", "").Replace

// a19Read reads a page for the exchange A19 asks for: ran, a read step done whose summary
// (its input) names the command, bare; carried, an agent message after that step in the thread
// holding the command's output; steps, every read step as "<state> <summary>".
func a19Read(page map[string]any) (ran, carried bool, steps []string) {
	th, _ := page["thread"].([]any)
	for _, e := range th {
		m, _ := e.(map[string]any)
		switch {
		case m["type"] == "step" && m["tool"] == "read":
			steps = append(steps, fmt.Sprint(m["state"], " ", m["summary"]))
			ran = ran || m["state"] == "done" && strings.Contains(a19Bare(fmt.Sprint(m["summary"])), a19Bare(a19Command))
		case ran && m["type"] == "message" && m["from"] == "agent":
			carried = carried || strings.Contains(fmt.Sprint(m["text"]), a19Output)
		}
	}
	return ran, carried, steps
}

// A19: with the provisioned key, one real exchange with a tool call completes on the
// owner's provider (PLEBIAN_LIVE_BASE_URL, or Anthropic's API when unset).
func init() {
	type a19 struct {
		format, model           string
		reply, steps            []string
		ranCommand, outputAfter bool
	}
	var st *a19
	register(Scenario{
		ID: "A19",
		Setup: func(t testing.TB) *H {
			st = &a19{}
			return fresh(t)
		},
		Drive: func(h *H) {
			base, key, wait := os.Getenv("PLEBIAN_LIVE_BASE_URL"), os.Getenv("PLEBIAN_LIVE_KEY"), 5*time.Minute
			if f := h.Fixtures["provider"]; f != nil { // TestA19StandIn's provider: the model fixture
				key, _ = f.Info["key"].(string)
				base, wait = f.URL("/anthropic"), 60*time.Second // A03's wait on the fixture's reply
			}
			var r struct {
				ProviderID string `json:"provider_id"`
				Format     string
				Models     []struct{ ID string }
			}
			if c := h.Do("POST", "/v1/setup/model", map[string]string{"base_url": base, "api_key": key}, &r, true); c != 200 || len(r.Models) == 0 {
				h.T.Logf("live model setup: %d %s", c, h.LastBody)
				return
			}
			st.format, st.model = r.Format, r.Models[0].ID
			h.Do("POST", "/v1/setup/model/select", map[string]string{"provider_id": r.ProviderID, "model": st.model, "role": "main"}, nil, true)
			h.Say("Use the read tool to run the command `" + a19Command + "` and tell me exactly what it printed.")
			// One wait for both halves: a model may speak before it calls (server/loop writes a
			// round's text before its calls run), so a message naming the command ends nothing.
			var page map[string]any
			Until(wait, func() bool {
				page = h.Today()
				st.ranCommand, st.outputAfter, st.steps = a19Read(page)
				return st.outputAfter
			})
			st.reply = AgentMessages(page)
		},
		Assert: func(h *H, c *C) {
			c.Check("provider_detected", st.model != "", "no model from the provider's listing")
			c.Check("tool_call_ran", st.ranCommand, "no read step done with %q (model %s, %s format); read steps %q", a19Command, st.model, st.format, st.steps)
			c.Check("exchange_completed", st.outputAfter, "no agent message after a read step done with %q holds its output %s (that step done: %v); replies %q", a19Command, a19Output, st.ranCommand, st.reply)
		},
	})
}

// TestA19StandIn holds A19's predicate to what it asks, with the model fixture standing in
// for the live provider (no key): a reply that only repeats the command is red; a model that
// speaks before it calls, then reports the output, is green, as is one that quotes the
// command's argument; a call of another read command, its reply holding the output all the
// same, is red; the output said before the call ran and not after holds the call alone. Each
// case's RESULT lines carry the scenario "A19/<case>": first_red.py counts their reds as A19's
// own, driven.
func TestA19StandIn(t *testing.T) {
	s := scenarios["A19"]
	asked := "tell me exactly what it printed"
	call := func(cmd string) []map[string]any {
		return []map[string]any{{"name": "read", "input": map[string]any{"command": cmd}}}
	}
	report := map[string]any{"text": "It printed " + a19Output + "  -"}
	// A tool's first call is read by a sub-agent on the same provider (server/loop/sub.go: "this
	// tool has no readings yet"); here a reader that hands back what it was given, as h.Model's
	// sub model is.
	notes := map[string]any{"match": "The agent's call: read", "reply": map[string]any{"echo": true}}
	// The sub-agent's first request answered 429 with Retry-After: 1, the least whole second the
	// fixture sends (retry_after_s) that outlasts Until's 200 ms poll (harness.go), which the
	// server honors: the read step stays running past a poll, with the preamble already on the
	// page, as a live provider's slower answers keep it.
	busy := map[string]any{"match": "The agent's call: read", "error": map[string]any{"status": 429, "retry_after_s": 1}}
	for _, k := range []struct {
		name  string
		steps []map[string]any
		holds []string
	}{
		{"echo", []map[string]any{
			{"match": asked, "reply": map[string]any{"text": "Run `" + a19Command + "` with the read tool and it prints its digest."}},
		}, []string{"provider_detected"}},
		{"preamble", []map[string]any{
			{"match": asked, "reply": map[string]any{"text": "I'll run `" + a19Command + "` with the read tool.", "tool_calls": call(a19Command)}},
			busy, notes,
			{"match": a19Output, "reply": report},
		}, []string{"provider_detected", "tool_call_ran", "exchange_completed"}},
		// The command as a model may type it: its argument quoted, the pipe unspaced.
		{"quoted", []map[string]any{
			{"match": asked, "reply": map[string]any{"tool_calls": call("printf 'plebian-live-check'|sha256sum")}},
			notes,
			{"match": a19Output, "reply": report},
		}, []string{"provider_detected", "tool_call_ran", "exchange_completed"}},
		// The command less its pipe: what it prints is the string, never the digest.
		{"other_command", []map[string]any{
			{"match": asked, "reply": map[string]any{"tool_calls": call("printf plebian-live-check")}},
			notes,
			{"match": "plebian-live-check", "reply": report},
		}, []string{"provider_detected"}},
		// The output said with the call, before it ran, and not after: the call ran, and nothing
		// carried what it printed.
		{"early", []map[string]any{
			{"match": asked, "reply": map[string]any{"text": "It will print " + a19Output + "  -", "tool_calls": call(a19Command)}},
			notes,
			{"match": a19Output, "reply": map[string]any{"text": "It ran."}},
		}, []string{"provider_detected", "tool_call_ran"}},
	} {
		t.Run(k.name, func(t *testing.T) {
			h := s.Setup(t)
			f := StartFixture(t, "model")
			post(t, f.URL("/control/script"), map[string]any{"steps": k.steps})
			h.Fixtures["provider"] = f
			s.Drive(h)
			c := &C{Scenario: "A19/" + k.name}
			s.Assert(h, c)
			if fmt.Sprint(c.Passed) != fmt.Sprint(k.holds) {
				t.Errorf("A19 against a provider whose reply is %s holds %v, want %v: %q", k.name, c.Passed, k.holds, c.Errors)
			}
		})
	}
}
