package acceptance

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// sentUnder is the B a model request was sent under, read from what the fixture received:
// the fixture's own count of the prompt (four bytes a token over the raw system, messages
// and tools, the count its count_tokens endpoint gives the server) plus the output room the
// server gave it, B − n while n is within B (TP-06, n.loop).
func sentUnder(body []byte) (int, bool) {
	var r struct {
		MaxTokens int             `json:"max_tokens"`
		System    json.RawMessage `json:"system"`
		Messages  json.RawMessage `json:"messages"`
		Tools     json.RawMessage `json:"tools"`
	}
	if json.Unmarshal(body, &r) != nil || r.MaxTokens == 0 {
		return 0, false
	}
	return (len(r.System)+len(r.Messages)+len(r.Tools)+3)/4 + r.MaxTokens, true
}

// openings are the B each exchange of a fixture's model opened under, in order: each
// exchange's first message call (an exchange opens on an owner message, so its first
// request ends in one).
func openings(h *H, f *Fixture) (all, opened []int) {
	for _, r := range Requests(h.T, f) {
		if !strings.HasSuffix(r.URL, "/v1/messages") {
			continue
		}
		b, ok := sentUnder(r.Body)
		if !ok {
			continue
		}
		all = append(all, b)
		if ownerOpened(r.Body) {
			opened = append(opened, b)
		}
	}
	return all, opened
}

// ownerOpened reports the first request of an exchange an owner message opened: its last
// message holds the owner's words (later rounds end in tool results).
func ownerOpened(body []byte) bool {
	var b struct {
		Messages []struct {
			Content []struct{ Text string } `json:"content"`
		} `json:"messages"`
	}
	if json.Unmarshal(body, &b) != nil || len(b.Messages) == 0 {
		return false
	}
	for _, bl := range b.Messages[len(b.Messages)-1].Content {
		if strings.HasPrefix(bl.Text, "<owner ") {
			return true
		}
	}
	return false
}

// driveBudget: one model settles twenty steps and then fails eight; its next exchange
// opens under a moved B. Another model, asked next, opens at the start (TP-06: each model
// keeps its own budget state). Returns the B of every request of the failing model's first
// exchange, the B its next exchange opened under, and the B the other model opened under.
func driveBudget(h *H) (first, later, kept []int) {
	var steps []map[string]any
	steps = append(steps, map[string]any{"match": "run the checks", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "run", "input": map[string]any{"command": "true check 0"}}}}})
	for i := 1; i < 20; i++ {
		steps = append(steps, call("run", map[string]any{"command": fmt.Sprintf("true check %d", i)}))
	}
	for i := 20; i < 28; i++ {
		steps = append(steps, call("run", map[string]any{"command": fmt.Sprintf("false check %d", i)}))
	}
	steps = append(steps, text("Eight checks failed."), map[string]any{"match": "what failed", "reply": map[string]any{"text": "The last eight."}})
	failing := StartFixture(h.T, "model")
	post(h.T, failing.URL("/control/script"), map[string]any{"steps": steps})
	post(h.T, failing.URL("/control/models"), []map[string]any{{"id": "budget-failing-model", "context": 200000, "max_output": 128000}})
	other := StartFixture(h.T, "model")
	post(h.T, other.URL("/control/script"), map[string]any{"steps": []map[string]any{{"reply": map[string]any{"text": "Nothing new."}}}})
	post(h.T, other.URL("/control/models"), []map[string]any{{"id": "budget-other-model", "context": 200000, "max_output": 128000}})
	said := func(m string) func() bool {
		return func() bool {
			for _, x := range AgentMessages(h.Today()) {
				if x == m {
					return true
				}
			}
			return false
		}
	}
	h.UseModel(failing, "anthropic", "main")
	h.Say("run the checks")
	Until(3*time.Minute, said("Eight checks failed."))
	first, _ = openings(h, failing)
	h.Say("what failed?")
	Until(90*time.Second, said("The last eight."))
	_, opened := openings(h, failing)
	if len(opened) > 1 {
		later = opened[1:]
	}
	h.UseModel(other, "anthropic", "main")
	h.Say("anything new on the gate?")
	Until(90*time.Second, said("Nothing new."))
	_, kept = openings(h, other)
	return first, later, kept
}
