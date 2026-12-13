// Package sub is the sub-agent (AG-01, TP-02 step 11): a fresh, plain loop with its own
// context and a task, held within its model's B. A reading too long for B
// arrives in parts at stretch, message or page boundaries; when the next request would
// pass B its oldest readings leave first and its own words stay; once its own words alone
// would pass B it stops and returns what it has. It returns a summary (its own words) and
// every reading it was given, which the harness keeps as readings.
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

// Raw is one reading the sub-agent was given, kept by the harness as a reading.
type Raw struct {
	Tool   string          `json:"tool"`
	Input  json.RawMessage `json:"input"`
	Failed bool            `json:"failed"`
	Output string          `json:"output"`
}

// Agent is one sub-agent: its fixed rules and its model. It holds no tools.
type Agent struct {
	System string
	Model  Model
}

// Result is what the sub-agent returns.
type Result struct {
	Summary string // its own words
	Raw     []Raw  // every reading it was given
	Stopped string // why it stopped before answering, if it did
}

// Dropped stands in for a reading that left to keep the request within B; the reading
// itself is kept by the harness (Result.Raw).
const Dropped = "(this reading left the request to keep it within B; it is kept as a reading)"

// Run gives the agent its task and its readings (each a list of units: stretches,
// messages or pages) and runs it until it answers without a call and every part is read.
func (a *Agent) Run(ctx context.Context, task string, readings ...[]string) Result {
	var res Result
	msgs := []models.Message{{Role: "user", Content: []models.Block{{Type: "text", Text: task}}}}
	var queue []string
	for i, units := range readings {
		res.Raw = append(res.Raw, Raw{Tool: "reading", Input: json.RawMessage(fmt.Sprint(i)), Output: strings.Join(units, "")})
		queue = append(queue, a.parts(ctx, msgs, units)...)
	}
	// The first part rides with the task.
	total, read := len(queue), 0
	if total > 0 {
		msgs[0].Content = append(msgs[0].Content, models.Block{Type: "text", Text: label(queue[0], 1, total)})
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

func (a *Agent) loop(ctx context.Context, msgs []models.Message, queue []string, res Result, read, total int) Result {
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
		for _, b := range resp.Content {
			if t := strings.TrimSpace(b.Text); b.Type == "text" && t != "" {
				said = append(said, t)
			}
		}
		if len(queue) == 0 {
			break
		}
		read++
		msgs = append(msgs, models.Message{Role: "user", Content: []models.Block{{Type: "text", Text: label(queue[0], read, total)}}})
		queue = queue[1:]
	}
	res.Summary = strings.Join(said, "\n")
	if res.Stopped != "" {
		res.Summary = strings.TrimSpace(res.Summary + "\n(stopped: " + res.Stopped + ")")
	}
	return res
}

// fit returns the next request within B: while it would pass B its oldest reading leaves
// (its words replaced by Dropped) and every thinking block goes with it, since the
// provider binds thinking to an unchanged history; false once only its own words remain.
func (a *Agent) fit(ctx context.Context, msgs []models.Message) (models.Request, bool) {
	B := a.Model.B(ctx)
	for {
		req := models.Request{System: []models.Block{{Type: "text", Text: a.System}}, Messages: msgs}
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

// dropOldest replaces the oldest reading still in the messages: a reading part (any user
// text after the task), and strips thinking.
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
			if b.Type == "text" && b.Text != Dropped {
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
	req := models.Request{System: []models.Block{{Type: "text", Text: a.System}}, Messages: msgs}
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
