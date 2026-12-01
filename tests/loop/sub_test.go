package loop_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"plebian/server/core"
	"plebian/server/models"
	"plebian/server/store"
	"plebian/server/sub"
	"plebian/server/underlay"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// fakeModel counts a token per byte of a request's text (an upper bound, as the counter
// is before any usage report) and answers from a script, recording every request.
type fakeModel struct {
	b     int
	reqs  []models.Request
	sizes []int
	reply func(n int, r models.Request) models.Response
}

func size(r models.Request) int {
	n := 0
	for _, b := range r.System {
		n += len(b.Text)
	}
	for _, t := range r.Tools {
		n += len(t.Name) + len(t.Description) + len(t.Schema)
	}
	for _, m := range r.Messages {
		for _, b := range m.Content {
			n += len(b.Text) + len(b.Input) + len(b.Data)
		}
	}
	return n
}

func (f *fakeModel) B(context.Context) int                                  { return f.b }
func (f *fakeModel) Count(_ context.Context, r models.Request) (int, error) { return size(r), nil }
func (f *fakeModel) CountText(b []byte) int                                 { return len(b) }
func (f *fakeModel) Send(_ context.Context, r models.Request) (models.Response, error) {
	f.reqs = append(f.reqs, r)
	f.sizes = append(f.sizes, size(r))
	if size(r) >= f.b {
		return models.Response{}, fmt.Errorf("request of %d passes B %d", size(r), f.b)
	}
	return f.reply(len(f.reqs), r), nil
}

func text(s string) models.Response {
	return models.Response{Content: []models.Block{{Type: "text", Text: s}}}
}

// D9 (n.loop), AG-01: a reading too long for the sub-agent's B arrives in parts at its
// stretch, message or page boundaries, every unit read, every request within B.
func TestSubAgentReadsInParts(t *testing.T) {
	var units []string
	for i := 0; i < 12; i++ {
		units = append(units, fmt.Sprintf("<heard id=\"%d\">\n%s\n</heard>\n", i, strings.Repeat("w", 200)))
	}
	f := &fakeModel{b: 1500}
	f.reply = func(n int, r models.Request) models.Response { return text(fmt.Sprintf("note %d", n)) }
	a := sub.Agent{System: "read", Model: f}
	res := a.Run(context.Background(), "read the day", units)
	if res.Stopped != "" {
		t.Fatalf("stopped: %s", res.Stopped)
	}
	seen := map[int]bool{}
	for i, r := range f.reqs {
		if f.sizes[i] >= f.b {
			t.Fatalf("request %d of %d tokens passes B %d", i, f.sizes[i], f.b)
		}
		for _, m := range r.Messages {
			for _, b := range m.Content {
				for u := range units {
					if strings.Contains(b.Text, fmt.Sprintf("<heard id=\"%d\">", u)) {
						seen[u] = true
					}
				}
			}
		}
	}
	if len(f.reqs) < 2 || len(seen) != len(units) {
		t.Fatalf("a reading past B was sent whole or lost: %d requests, %d of %d units read", len(f.reqs), len(seen), len(units))
	}
	if !strings.Contains(res.Summary, fmt.Sprintf("note %d", len(f.reqs))) {
		t.Fatalf("summary %q", res.Summary)
	}
}

// D8 (n.loop), AG-01: past its B a sub-agent drops its oldest readings, not its own
// words, and goes on; thinking leaves with the first drop, since the provider binds it to
// an unchanged history. Every raw output it saw is returned to keep.
func TestSubAgentDropsOldest(t *testing.T) {
	f := &fakeModel{b: 2000}
	calls := 0
	f.reply = func(n int, r models.Request) models.Response {
		if n <= 6 {
			return models.Response{Content: []models.Block{{Type: "thinking", Text: "", Signature: "s"}, {Type: "text", Text: fmt.Sprintf("looking %d", n)},
				{Type: "tool_use", ID: fmt.Sprintf("t%d", n), Name: "snap", Input: json.RawMessage(`{}`)}}}
		}
		return text("found it")
	}
	a := sub.Agent{System: "browse", Tools: []models.Tool{{Name: "snap", Description: "snapshot", Schema: json.RawMessage(`{}`)}}, Model: f,
		Call: func(context.Context, string, json.RawMessage) (string, bool) {
			calls++
			return fmt.Sprintf("snapshot %d %s", calls, strings.Repeat("x", 500)), false
		}}
	res := a.Run(context.Background(), "find the price")
	if res.Stopped != "" || res.Summary == "" || !strings.Contains(res.Summary, "found it") {
		t.Fatalf("past its B the sub-agent stopped instead of dropping its oldest readings: %+v", res)
	}
	last := f.reqs[len(f.reqs)-1]
	var dropped, thinking int
	var words []string
	for _, m := range last.Messages {
		for _, b := range m.Content {
			if b.Text == sub.Dropped {
				dropped++
			}
			if b.Type == "thinking" {
				thinking++
			}
			if m.Role == "assistant" && b.Type == "text" {
				words = append(words, b.Text)
			}
		}
	}
	looking := 0
	for _, w := range words {
		if strings.HasPrefix(w, "looking") {
			looking++
		}
	}
	if dropped == 0 || thinking != 0 || looking != 6 {
		t.Fatalf("last request: %d readings dropped, %d thinking blocks, own words %q", dropped, thinking, words)
	}
	if first := last.Messages[2].Content[0].Text; first != sub.Dropped {
		t.Fatalf("the oldest reading stayed: %.40q", first)
	}
	if len(res.Raw) != 6 {
		t.Fatalf("raw outputs kept: %d of 6", len(res.Raw))
	}
}

// AG-01: once its own words alone would pass B it stops and returns what it has.
func TestSubAgentStopsOnOwnWords(t *testing.T) {
	f := &fakeModel{b: 600}
	f.reply = func(n int, r models.Request) models.Response {
		return models.Response{Content: []models.Block{{Type: "text", Text: strings.Repeat("y", 150)},
			{Type: "tool_use", ID: fmt.Sprintf("t%d", n), Name: "snap", Input: json.RawMessage(`{}`)}}}
	}
	a := sub.Agent{System: "s", Tools: []models.Tool{{Name: "snap", Schema: json.RawMessage(`{}`)}}, Model: f,
		Call: func(context.Context, string, json.RawMessage) (string, bool) { return "ok", false }}
	res := a.Run(context.Background(), "go")
	if res.Stopped == "" || !strings.Contains(res.Summary, "yyy") {
		t.Fatalf("own words past B: %+v", res)
	}
	for i, s := range f.sizes {
		if s >= f.b {
			t.Fatalf("request %d passed B", i)
		}
	}
}

// TP-02 step 11, TP-09: rows too long to quote beside the next request are read by a
// sub-agent with the open loops and kept orders; its notes are the lookup's reading,
// held as heard, so a change the agent then makes is drafted.
func TestLongLookupReadBySubAgent(t *testing.T) {
	s := &sends{}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("lookup", `{"words":"gravel"}`),
		{Match: `its notes, held as heard`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: json.RawMessage(`{"to":"dana@example.com","body":"thanks"}`)}}}},
	}, Default: &model.Reply{Text: "ok"}}, s)
	// The sub-agent runs on the sub-agents' model.
	k.Sub.SetScript(model.Script{Steps: []*model.Step{
		{Match: `Read the heard rows`, Reply: &model.Reply{Text: "Dana said the gravel comes Wednesday."}},
	}, Default: &model.Reply{Text: "noted"}})
	ctx := context.Background()
	for i := 0; i < 40; i++ {
		row := underlay.Row{Source: "talk", Lines: []underlay.Line{{Speaker: "Dana", At: fmt.Sprintf("2026-11-27T10:%02d:00Z", i), Text: "the gravel comes Wednesday " + strings.Repeat("and the truck ", 30)}}}
		if _, err := k.S.AddHeard(ctx, store.HeardRow{Source: "talk", At: row.Lines[0].At, End: row.Lines[0].At, Bytes: row.Bytes(), Landed: row.Lines[0].At}); err != nil {
			t.Fatal(err)
		}
	}
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 6000)`, k.Route.Model.ID)
	k.Say("read me the gravel day")
	var sub, quoted bool
	for _, r := range k.SubRequests() {
		if strings.Contains(string(r), "Read the heard rows") {
			sub = true
		}
	}
	for _, r := range k.Requests() {
		if strings.Count(string(r), "<heard id=") > 5 {
			quoted = true
		}
	}
	if !sub || quoted {
		t.Fatalf("long rows: sub-agent read %v, quoted whole in a main request %v", sub, quoted)
	}
	var reading string
	for n := 1; n <= k.Turns(); n++ {
		sh, _ := k.S.Turn(ctx, int64(n))
		for _, p := range sh.Parts {
			if p.Kind == core.PartReading && strings.Contains(string(p.Text), "read by a sub-agent") {
				reading = p.Meta + " " + string(p.Text)
			}
		}
	}
	if !strings.Contains(reading, "Dana said the gravel comes Wednesday.") || !strings.Contains(reading, " heard ") {
		t.Fatalf("the lookup's reading: %q", reading)
	}
	var drafts int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM drafts WHERE tool='mail_send'`).Scan(&drafts)
	if len(s.got) != 0 || drafts != 1 {
		for i, r := range k.Requests() {
			t.Logf("request %d: …%s", i, r[max(0, len(r)-500):])
		}
		t.Fatalf("after the sub-agent's notes on heard rows: sent %d, drafted %d", len(s.got), drafts)
	}
}
