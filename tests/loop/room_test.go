package loop_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// rows is a read whose reading is the harness's own record (no sub-agent reads it): a
// block of rows that grows the request by about the same each round.
var rows = func() tools.Func {
	var b bytes.Buffer
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, "row %d: the culvert sensor reads dry\n", i)
	}
	return tools.Func{
		D: models.Tool{Name: "rows", Description: "Read rows.", Schema: tools.Schema([]string{"n"}, map[string][2]string{"n": {"string", "which"}})},
		C: tools.Read, R: true,
		RunFunc: func(_ context.Context, in json.RawMessage) (tools.Result, error) {
			return tools.Result{Reading: append(append([]byte{}, in...), b.Bytes()...)}, nil
		},
	}
}()

func readRows(n int) model.Script {
	var steps []*model.Step
	for i := 0; i < n; i++ {
		steps = append(steps, call("rows", fmt.Sprintf(`{"n":"%d"}`, i)))
	}
	return model.Script{Steps: append(steps, say("All dry.")), Default: &model.Reply{Text: "noted"}}
}

// windowed is a kit whose main model the fixture serves as m, its route set as Setup
// would from that listing.
func windowed(t *testing.T, format string, m model.Model, script model.Script) *kit.Kit {
	k := kit.New(t, format, script, rows)
	m.ID = k.Route.Model.ID
	k.Model.SetModels([]model.Model{m})
	rt := k.Route
	rt.Model = models.ModelInfo{ID: m.ID}
	if !m.Unlisted {
		rt.Model.Context, rt.Model.MaxOut = m.Context, m.MaxOutput
	}
	rs, _ := json.Marshal([]models.Route{rt})
	k.S.SetSetting(ctx, "routes", string(rs))
	k.Route = rt
	return k
}

func maxTokens(body []byte) int {
	var m struct {
		MaxTokens int `json:"max_tokens"`
	}
	json.Unmarshal(body, &m)
	return m.MaxTokens
}

// D59 (n.loop), G124: a reply's room is all the context limit leaves after the request,
// never past the model's output cap: on the listed 1M-context, 128K-output model every
// request gives its reply the cap (the room is never cut to what B leaves).
func TestReplyRoomWithinCap(t *testing.T) {
	k := kit.New(t, "anthropic", readRows(3), rows)
	k.Say("read the rows")
	k.Say("anything else?")
	for i, r := range k.Requests() {
		if mt := maxTokens(r); mt != 128000 {
			t.Fatalf("request %d gave its reply %d tokens; the model takes 128000 and its context leaves more", i, mt)
		}
	}
}

// D61 (n.loop), G124 (2): a model whose listing names no output cap is asked for what its
// context leaves; the provider's 400 names its cap, which is learned, and the same route
// is asked again within it, so the reply arrives on the turn it was asked for.
func TestUnlistedCapLearned(t *testing.T) {
	for _, format := range []string{"anthropic", "openai"} {
		k := windowed(t, format, model.Model{MaxOutput: 4096, Unlisted: true, Over: "refuse"}, readRows(2))
		k.Say("read the rows")
		reqs := k.Requests()
		if got := k.L.Counter.OutCap(k.Route.Model); got != 4096 {
			t.Fatalf("%s: after the provider named its cap of 4096 the cap held is %d", format, got)
		}
		var reply string
		k.S.DB.QueryRow(`SELECT COALESCE(json_extract(body,'$.text'),'') FROM events WHERE type='message' AND json_extract(body,'$.from')='agent' ORDER BY id DESC LIMIT 1`).Scan(&reply)
		if reply != "All dry." {
			t.Fatalf("%s: the reply did not arrive (%q) after the cap was named", format, reply)
		}
		if mt := maxTokens(reqs[len(reqs)-1]); mt < 1 || mt > 4096 {
			t.Fatalf("%s: the last request gave its reply %d tokens, past the cap of 4096", format, mt)
		}
	}
}

// D62 (n.loop), gap F: an overflow caused by the completion's room teaches the limit the
// provider names, not the request's count less one: an OpenAI-compatible runtime that
// lists no context answers the first request (asked for what the ceiling leaves) with its
// maximum context length; the exchange goes on within it.
func TestOverflowTeachesNamedLimit(t *testing.T) {
	k := windowed(t, "openai", model.Model{Context: 6000, Unlisted: true, Over: "refuse"}, readRows(4))
	k.Say("read the rows")
	if got := k.L.Counter.ContextLimit(k.Route.Model); got != 6000 {
		t.Fatalf("the runtime named a context of 6000; the limit held is %d", got)
	}
	var reply string
	k.S.DB.QueryRow(`SELECT COALESCE(json_extract(body,'$.text'),'') FROM events WHERE type='message' AND json_extract(body,'$.from')='agent' ORDER BY id DESC LIMIT 1`).Scan(&reply)
	if reply != "All dry." {
		t.Fatalf("the exchange did not go on within the named limit (%q)", reply)
	}
}

// D60 (n.loop), AG-02: a runtime that truncates teaches its context limit through the
// exchange's own usage reports: once a longer request reads as no more tokens than the
// one before it, what it read is the limit, and the exchange's later requests stay within
// it, leaving the reply its room.
func TestTruncatingRuntimeTeachesLimit(t *testing.T) {
	k := windowed(t, "openai", model.Model{Context: 3000, Unlisted: true, Over: "truncate"}, readRows(8))
	k.Say("read the rows")
	if got := k.L.Counter.ContextLimit(k.Route.Model); got != 3000 {
		t.Fatalf("the runtime read at most 3000 tokens of each request; the limit learned is %d", got)
	}
}
