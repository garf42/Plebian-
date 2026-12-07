package assemble_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"plebian/server/core"
	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// D36, D43 (n.assemble), TP-08, TP-T4, G106: an opening whose owner's words alone pass B goes
// out with them whole, past B and within the ceiling, and its readings filled to the line:
// TP-08 cuts only readings, never the owner's or the agent's words, so this is the one
// opening B does not hold. A reading in the tail beside them goes as the fill leaves it,
// fragments of the reading and a gap marker, never whole.
func TestOwnerWordsPastBGoWhole(t *testing.T) {
	var big bytes.Buffer
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&big, "log line %d: the pump at station %d reported pressure nominal\n", i, i%37)
	}
	dump := tools.Func{
		D: models.Tool{Name: "dump", Description: "Dump the log.", Schema: tools.Schema(nil, map[string][2]string{})},
		C: tools.Read, R: true,
		RunFunc: func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Reading: big.Bytes()}, nil
		},
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: "dump the log", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "dump", Input: json.RawMessage(`{}`)}}}},
		{Reply: &model.Reply{Text: "The pumps are nominal."}},
	}, Default: &model.Reply{Text: "Read it all."}}, dump)
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 8000)`, k.Route.Model.ID)
	k.Say("dump the log")
	var words strings.Builder
	for i := 0; words.Len() < 40000; i++ {
		fmt.Fprintf(&words, "line %d of the gate log the owner pasted: north gate stalled at forty percent\n", i)
	}
	k.Say(words.String())
	reqs := k.Requests()
	last := reqs[len(reqs)-1]
	B, n := bFor(k.S, k.Route.Model.ID), count(t, k, last)
	if !strings.Contains(texts(last), words.String()) {
		t.Fatalf("the owner's %d bytes were cut to hold the opening to B %d (it counted %d tokens)", words.Len(), B, n)
	}
	if n <= B {
		t.Fatalf("the opening counted %d tokens within B %d: the owner's %d bytes did not pass it", n, B, words.Len())
	}
	if n > core.Defaults.BudgetCeiling {
		t.Fatalf("the opening counted %d tokens past the ceiling %d", n, core.Defaults.BudgetCeiling)
	}
	// The tail's reading, as the opening carried it.
	var m struct {
		Messages []struct {
			Content []struct {
				Type    string          `json:"type"`
				Content json.RawMessage `json:"content"`
			} `json:"content"`
		} `json:"messages"`
	}
	json.Unmarshal(last, &m)
	var result string
	for _, msg := range m.Messages {
		for _, c := range msg.Content {
			if c.Type == "tool_result" {
				var s string
				if json.Unmarshal(c.Content, &s) != nil {
					var ps []struct{ Text string }
					json.Unmarshal(c.Content, &ps)
					for _, p := range ps {
						s += p.Text
					}
				}
				result = s
			}
		}
	}
	if result == "" {
		t.Fatal("the tail's reading left the opening: the newest sheet folded")
	}
	if strings.Contains(result, big.String()) || !strings.Contains(result, `<harness kind="gap"`) {
		t.Fatalf("beside the owner's words past B, the tail's %d-byte reading went whole (%d bytes), not filled to the line", big.Len(), len(result))
	}
	for _, piece := range strings.Split(result, "\n") {
		if piece != "" && !strings.HasPrefix(piece, `<harness kind="gap"`) && !strings.Contains(big.String(), piece) {
			t.Fatalf("%q in the filled reading is not a span of it", piece)
		}
	}
	// D43: the owner's words count against the readings' room, and past B they leave none:
	// the reading is its gap marker alone.
	for _, piece := range strings.Split(result, "\n") {
		if piece != "" && !strings.HasPrefix(piece, `<harness kind="gap"`) {
			t.Fatalf("beside the owner's words past B, which leave the readings no room, the tail's reading took %q", piece)
		}
	}
}

// D44 (n.assemble), TP-08 against TP-T4 (G106): an opening whose owner's words alone pass
// the ceiling (a message the API accepts, its body within server/api/api.go's maxBody of
// 1 MiB, past 200K at the fixture's 4 bytes a token) is neither cut nor sent: the turn fails
// with the "model" step past the ceiling, no request reaches the model and nothing is sealed.
func TestOwnerWordsPastCeilingRefused(t *testing.T) {
	const maxBody = 1 << 20
	// A message call that reaches the model is counted and refused there (a 400 that teaches
	// nothing), so a request sent past the ceiling ends the turn at once, unsealed.
	var sent atomic.Int32
	refuse := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "POST" && r.URL.Path == "/anthropic/v1/messages" {
				sent.Add(1)
				http.Error(w, `{"type":"error","error":{"type":"invalid_request_error","message":"sent"}}`, http.StatusBadRequest)
				return
			}
			h.ServeHTTP(w, r)
		})
	}
	k := kit.NewIn(t, t.TempDir(), "anthropic", model.Script{Default: &model.Reply{Text: "noted"}}, refuse)
	empty, _ := json.Marshal(map[string]string{"client_msg_id": "1", "text": ""})
	var words strings.Builder
	for i := 0; ; i++ {
		line := fmt.Sprintf("line %d of the gate log the owner pasted: north gate stalled at forty percent\n", i)
		if len(empty)+words.Len()+len(line) > maxBody {
			break
		}
		words.WriteString(line)
	}
	alone, _ := json.Marshal(map[string]any{"model": k.Route.Model.ID, "messages": []map[string]string{{"role": "user", "content": words.String()}}})
	ceiling := k.L.Counter.Ceiling(k.Route.Model, core.Defaults.BudgetCeiling)
	if n := count(t, k, alone); n <= ceiling {
		t.Fatalf("the owner's %d bytes count %d tokens alone, within the ceiling %d", words.Len(), n, ceiling)
	}
	k.Post(words.String())
	k.Clock.Advance(2 * time.Minute)
	err := k.L.Step(ctx)
	if n := sent.Load(); n != 0 {
		t.Fatalf("the owner's words alone past the ceiling %d: %d requests sent, the turn ended %v; want none sent", ceiling, n, err)
	}
	var failed int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE type='step' AND json_extract(body,'$.tool')='model' AND json_extract(body,'$.state')='failed' AND json_extract(body,'$.summary') LIKE '%past the ceiling%'`).Scan(&failed)
	if err == nil || !strings.Contains(err.Error(), "past the ceiling") || failed != 1 {
		t.Fatalf("the owner's words alone past the ceiling %d: the turn ended %v with %d failed model steps past the ceiling, want past the ceiling and 1", ceiling, err, failed)
	}
	if sent, sealed := sent.Load(), k.Turns(); sent != 0 || sealed != 0 {
		t.Fatalf("the owner's words alone past the ceiling %d: %d requests sent, %d turns sealed; want none", ceiling, sent, sealed)
	}
}
