// Package sub is the sub-agent (AG-01, TP-02 step 11): a fresh, plain loop with its own
// context, a task and a tool subset, held within its model's B. A reading too long for B
// arrives in parts at stretch, message or page boundaries; when the next request would
// pass B its oldest readings leave first and its own words stay; once its own words alone
// would pass B it stops and returns what it has. It returns a summary (its own words) and
// every raw output it saw, which the harness keeps as readings.
package sub

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"plebian/server/models"
)

// Model is the sub-agent's model as the harness holds it: its B, its counts and one call.
type Model interface {
	// B is the budget for the sub-agent's model (TP-06), capped at its context limit.
	B(ctx context.Context) int
	// Count counts a request in the model's tokens; CountText a span of text, never short.
	Count(ctx context.Context, r models.Request) (int, error)
	CountText(b []byte) int
	// Send makes one call within B, on the owner's routes for sub-agents.
	Send(ctx context.Context, r models.Request) (models.Response, error)
}

// Raw is one raw output the sub-agent saw, kept by the harness as a reading.
type Raw struct {
	Tool   string          `json:"tool"`
	Input  json.RawMessage `json:"input"`
	Failed bool            `json:"failed"`
	Output string          `json:"output"`
}

// Agent is one sub-agent: its fixed rules, its tools and how a call of them runs.
type Agent struct {
	System string
	Tools  []models.Tool
	// Call runs one of its tool calls and returns the output and whether it failed.
	Call  func(ctx context.Context, name string, input json.RawMessage) (string, bool)
	Model Model
}

// Result is what the sub-agent returns.
type Result struct {
	Summary string // its own words
	Raw     []Raw  // every raw output it saw: its readings and its tools' outputs
	Stopped string // why it stopped before answering, if it did
}

// Dropped stands in for a reading that left to keep the request within B; the reading
// itself is kept by the harness (Result.Raw).
const Dropped = "(this reading left the request to keep it within B; it is kept as a reading)"

// part is one reading part waiting to be read.
type part struct {
	text    string
	fromRun bool // a part of a tool's output (a later call makes it stale)
}

// Run gives the agent its task and its readings (each a list of units: stretches,
// messages or pages) and runs it until it answers without a call and every part is read.
func (a *Agent) Run(ctx context.Context, task string, readings ...[]string) Result {
	var res Result
	msgs := []models.Message{{Role: "user", Content: []models.Block{{Type: "text", Text: task}}}}
	var queue []part
	for i, units := range readings {
		res.Raw = append(res.Raw, Raw{Tool: "reading", Input: json.RawMessage(fmt.Sprint(i)), Output: strings.Join(units, "")})
		for _, p := range a.parts(ctx, msgs, units) {
			queue = append(queue, part{text: p})
		}
	}
	// The first part rides with the task.
	total, read := len(queue), 0
	if total > 0 {
		msgs[0].Content = append(msgs[0].Content, models.Block{Type: "text", Text: label(queue[0].text, 1, total)})
		queue, read = queue[1:], 1
	}
	return a.loop(ctx, msgs, queue, res, read, total)
}

func label(text string, i, n int) string {
	if n <= 1 {
		return text
	}
	return fmt.Sprintf("(part %d of %d)\n%s", i, n, text)
}

func (a *Agent) loop(ctx context.Context, msgs []models.Message, queue []part, res Result, read, total int) Result {
	var said []string
	for {
		req, ok := a.fit(ctx, msgs)
		if !ok {
			res.Stopped = "its own words reached its B"
			break
		}
		msgs = req.Messages
		resp, err := a.Model.Send(ctx, req)
		if err != nil {
			res.Stopped = err.Error()
			break
		}
		msgs = append(msgs, models.Message{Role: "assistant", Content: resp.Content})
		var results []models.Block
		var calls []models.Block
		for _, b := range resp.Content {
			switch b.Type {
			case "text":
				if t := strings.TrimSpace(b.Text); t != "" {
					said = append(said, t)
				}
			case "tool_use":
				calls = append(calls, b)
			}
		}
		if len(calls) > 0 {
			// A new call makes what is left of an earlier tool output stale.
			kept := queue[:0]
			for _, q := range queue {
				if !q.fromRun {
					kept = append(kept, q)
				}
			}
			queue = kept
		}
		for _, c := range calls {
			out, failed := "no such tool: "+c.Name, true
			if a.Call != nil && a.has(c.Name) {
				out, failed = a.Call(ctx, c.Name, c.Input)
			}
			res.Raw = append(res.Raw, Raw{Tool: c.Name, Input: c.Input, Failed: failed, Output: out})
			ps := a.parts(ctx, append(msgs, models.Message{Role: "user", Content: results}), []string{out})
			first := ""
			if len(ps) > 0 {
				first = label(ps[0], 1, len(ps))
			}
			for i, p := range ps[min(1, len(ps)):] {
				queue = append(queue, part{text: label(p, i+2, len(ps)), fromRun: true})
			}
			results = append(results, models.Block{Type: "tool_result", ToolUseID: c.ID, Text: first, IsError: failed})
		}
		if len(results) > 0 {
			msgs = append(msgs, models.Message{Role: "user", Content: results})
			continue
		}
		if len(queue) == 0 {
			break
		}
		next := queue[0]
		queue = queue[1:]
		text := next.text
		if !next.fromRun {
			read++
			text = label(next.text, read, total)
		}
		msgs = append(msgs, models.Message{Role: "user", Content: []models.Block{{Type: "text", Text: text}}})
	}
	res.Summary = strings.Join(said, "\n")
	if res.Stopped != "" {
		res.Summary = strings.TrimSpace(res.Summary + "\n(stopped: " + res.Stopped + ")")
	}
	return res
}

// has reports a tool among the agent's own: it can call nothing else.
func (a *Agent) has(name string) bool {
	for _, t := range a.Tools {
		if t.Name == name {
			return true
		}
	}
	return false
}

// fit returns the next request within B: while it would pass B its oldest reading leaves
// (its words replaced by Dropped) and every thinking block goes with it, since the
// provider binds thinking to an unchanged history; false once only its own words remain.
func (a *Agent) fit(ctx context.Context, msgs []models.Message) (models.Request, bool) {
	B := a.Model.B(ctx)
	for {
		req := models.Request{System: []models.Block{{Type: "text", Text: a.System}}, Tools: a.Tools, Messages: msgs}
		n, err := a.Model.Count(ctx, req)
		if err == nil && n < B {
			return req, true
		}
		var ok bool
		msgs, ok = dropOldest(msgs)
		if !ok {
			return req, false
		}
	}
}

// dropOldest replaces the oldest reading still in the messages: a tool result's words or
// a reading part (any user text after the task), and strips thinking.
func dropOldest(msgs []models.Message) ([]models.Message, bool) {
	out := make([]models.Message, len(msgs))
	copy(out, msgs)
	for i, m := range out {
		if m.Role != "user" {
			continue
		}
		for j, b := range m.Content {
			if i == 0 && j == 0 {
				continue // the task stays
			}
			if (b.Type == "tool_result" || b.Type == "text") && b.Text != Dropped {
				c := append([]models.Block(nil), m.Content...)
				c[j].Text = Dropped
				out[i].Content = c
				for k, mm := range out {
					if mm.Role != "assistant" {
						continue
					}
					var keep []models.Block
					for _, bb := range mm.Content {
						if bb.Type != "thinking" && bb.Type != "redacted_thinking" {
							keep = append(keep, bb)
						}
					}
					out[k].Content = keep
				}
				return out, true
			}
		}
	}
	return msgs, false
}

// parts packs a reading's units into parts, each at most half of what B leaves after the
// request it joins (the other half is the room for the sub-agent's own words: the
// strata-fill rule, "half of the rest", TP Parameter schedule). A unit longer than a part
// splits at its line boundaries.
func (a *Agent) parts(ctx context.Context, msgs []models.Message, units []string) []string {
	req := models.Request{System: []models.Block{{Type: "text", Text: a.System}}, Tools: a.Tools, Messages: msgs}
	n, err := a.Model.Count(ctx, req)
	if err != nil {
		n = 0
	}
	room := (a.Model.B(ctx) - n) / 2
	if room < 1 {
		room = 1
	}
	fits := func(s string) bool { return a.Model.CountText([]byte(s)) <= room }
	var pieces []string
	for _, u := range units {
		if fits(u) {
			pieces = append(pieces, u)
			continue
		}
		var cur strings.Builder
		for _, ln := range strings.SplitAfter(u, "\n") {
			if cur.Len() > 0 && !fits(cur.String()+ln) {
				pieces = append(pieces, cur.String())
				cur.Reset()
			}
			for !fits(ln) {
				// shortcut: a single line longer than a part is cut by bytes at the counter's
				// ratio; a page format with its own boundaries (PDF pages) cuts there instead.
				k := max(1, len(ln)*room/max(1, a.Model.CountText([]byte(ln))))
				pieces = append(pieces, ln[:k])
				ln = ln[k:]
			}
			cur.WriteString(ln)
		}
		if cur.Len() > 0 {
			pieces = append(pieces, cur.String())
		}
	}
	var out []string
	var cur strings.Builder
	for _, p := range pieces {
		if cur.Len() > 0 && !fits(cur.String()+p) {
			out = append(out, cur.String())
			cur.Reset()
		}
		cur.WriteString(p)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}
