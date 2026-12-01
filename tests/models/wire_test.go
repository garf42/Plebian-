package models_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"plebian/server/models"
	"plebian/tests/kit"
)

// Recorded shapes from the Anthropic Messages API (API version 2026-10-21): a streamed
// reply carrying an empty thinking block with its signature (a model whose thinking
// display is "omitted"), a redacted_thinking block, text, and a tool_use whose input
// arrives as input_json_delta pieces, with a ping between events.
const streamed = "event: message_start\n" +
	`data: {"type":"message_start","message":{"id":"msg_01","type":"message","role":"assistant","content":[],"model":"m","stop_reason":null,"usage":{"input_tokens":120,"cache_creation_input_tokens":30,"cache_read_input_tokens":900,"output_tokens":1}}}` + "\n\n" +
	"event: content_block_start\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}` + "\n\n" +
	"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"sig-abc"}}` + "\n\n" +
	"event: content_block_stop\n" + `data: {"type":"content_block_stop","index":0}` + "\n\n" +
	"event: content_block_start\n" + `data: {"type":"content_block_start","index":1,"content_block":{"type":"redacted_thinking","data":"opaque-bytes=="}}` + "\n\n" +
	"event: content_block_stop\n" + `data: {"type":"content_block_stop","index":1}` + "\n\n" +
	"event: ping\n" + `data: {"type":"ping"}` + "\n\n" +
	"event: content_block_start\n" + `data: {"type":"content_block_start","index":2,"content_block":{"type":"text","text":""}}` + "\n\n" +
	"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":2,"delta":{"type":"text_delta","text":"Looking "}}` + "\n\n" +
	"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":2,"delta":{"type":"text_delta","text":"it up."}}` + "\n\n" +
	"event: content_block_stop\n" + `data: {"type":"content_block_stop","index":2}` + "\n\n" +
	"event: content_block_start\n" + `data: {"type":"content_block_start","index":3,"content_block":{"type":"tool_use","id":"toolu_01","name":"search","input":{}}}` + "\n\n" +
	"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":3,"delta":{"type":"input_json_delta","partial_json":""}}` + "\n\n" +
	"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":3,"delta":{"type":"input_json_delta","partial_json":"{\"query\": \"ti"}}` + "\n\n" +
	"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":3,"delta":{"type":"input_json_delta","partial_json":"des\"}"}}` + "\n\n" +
	"event: content_block_stop\n" + `data: {"type":"content_block_stop","index":3}` + "\n\n" +
	"event: message_delta\n" + `data: {"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null,"stop_details":null},"usage":{"output_tokens":42}}` + "\n\n" +
	"event: message_stop\n" + `data: {"type":"message_stop"}` + "\n\n"

// anthropic serves one recorded answer to every message request and keeps the request.
func anthropic(t *testing.T, status int, header http.Header, body string) (*models.Provider, *[]*http.Request, *[]string) {
	var reqs []*http.Request
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		reqs, bodies = append(reqs, r), append(bodies, string(b))
		for k, v := range header {
			w.Header()[k] = v
		}
		if status == 200 {
			w.Header().Set("content-type", "text/event-stream")
		} else {
			w.Header().Set("content-type", "application/json")
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return &models.Provider{Format: models.Anthropic, BaseURL: srv.URL, Key: "k"}, &reqs, &bodies
}

func ask() models.Request {
	return models.Request{Model: "m", MaxTokens: 100, Messages: []models.Message{{Role: "user", Content: []models.Block{{Type: "text", Text: "tides?"}}}}}
}

// AG-02: the stream's blocks come back whole; thinking (empty, with its signature) and
// redacted thinking go back to the provider within the tool round exactly as received.
func TestAnthropicStreamRecorded(t *testing.T) {
	p, reqs, bodies := anthropic(t, 200, nil, streamed)
	resp, err := p.Send(context.Background(), ask(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := (*reqs)[0].Header.Get("anthropic-version"); got != "2026-10-21" {
		t.Fatalf("anthropic-version %q", got)
	}
	if len(resp.Content) != 4 || resp.Content[0].Type != "thinking" || resp.Content[0].Signature != "sig-abc" ||
		resp.Content[1].Type != "redacted_thinking" || resp.Content[1].Data != "opaque-bytes==" ||
		resp.Content[2].Text != "Looking it up." || resp.Content[3].Name != "search" || string(resp.Content[3].Input) != `{"query": "tides"}` {
		t.Fatalf("content %+v", resp.Content)
	}
	if resp.Stop != "tool_use" || resp.Usage != (models.Usage{In: 120, Out: 42, CacheRead: 900, CacheWrite: 30}) || resp.RequestID != "msg_01" {
		t.Fatalf("stop %q usage %+v id %q", resp.Stop, resp.Usage, resp.RequestID)
	}
	// The next request of the tool round carries both thinking blocks back unchanged.
	next := ask()
	next.Messages = append(next.Messages, models.Message{Role: "assistant", Content: resp.Content},
		models.Message{Role: "user", Content: []models.Block{{Type: "tool_result", ToolUseID: "toolu_01", Text: "high at 6"}}})
	p.Send(context.Background(), next, nil)
	var sent struct {
		Messages []struct {
			Content []map[string]any `json:"content"`
		} `json:"messages"`
	}
	json.Unmarshal([]byte((*bodies)[1]), &sent)
	back := sent.Messages[1].Content
	if back[0]["type"] != "thinking" || back[0]["thinking"] != "" || back[0]["signature"] != "sig-abc" {
		t.Fatalf("thinking passed back as %v", back[0])
	}
	if back[1]["type"] != "redacted_thinking" || back[1]["data"] != "opaque-bytes==" || len(back[1]) != 2 {
		t.Fatalf("redacted thinking passed back as %v", back[1])
	}
}

// An error event inside a 200 stream is classed by its type: overloaded is retried, an
// invalid request is not, a prompt past the window is an overflow.
func TestAnthropicStreamErrorClassed(t *testing.T) {
	head := "event: message_start\n" + `data: {"type":"message_start","message":{"id":"msg_02","usage":{"input_tokens":5}}}` + "\n\n"
	for typ, want := range map[string]string{"overloaded_error": "retry", "rate_limit_error": "retry", "api_error": "retry", "invalid_request_error": "request"} {
		p, _, _ := anthropic(t, 200, nil, head+"event: error\n"+`data: {"type":"error","error":{"type":"`+typ+`","message":"m"}}`+"\n\n")
		_, err := p.Send(context.Background(), ask(), nil)
		var me *models.Error
		if !errors.As(err, &me) || me.Class != want {
			t.Fatalf("%s mid-stream: %v, want class %s", typ, err, want)
		}
	}
	p, _, _ := anthropic(t, 400, nil, `{"type":"error","error":{"type":"invalid_request_error","message":"prompt is too long: 1000001 tokens > 1000000 maximum"},"request_id":"req_1"}`)
	_, err := p.Send(context.Background(), ask(), nil)
	var me *models.Error
	if !errors.As(err, &me) || me.Class != "overflow" {
		t.Fatalf("over the window: %v", err)
	}
}

// A refusal (stop_reason "refusal") is an error the router hands to the next provider;
// nothing the declined response wrote comes back to run.
func TestAnthropicRefusalHandsOn(t *testing.T) {
	refused := "event: message_start\n" + `data: {"type":"message_start","message":{"id":"msg_03","usage":{"input_tokens":5}}}` + "\n\n" +
		"event: content_block_start\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_9","name":"mail_send","input":{}}}` + "\n\n" +
		"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{}"}}` + "\n\n" +
		"event: content_block_stop\n" + `data: {"type":"content_block_stop","index":0}` + "\n\n" +
		"event: message_delta\n" + `data: {"type":"message_delta","delta":{"stop_reason":"refusal","stop_details":{"type":"refusal","category":"cyber","explanation":"declined"}},"usage":{"output_tokens":3}}` + "\n\n" +
		"event: message_stop\n" + `data: {"type":"message_stop"}` + "\n\n"
	p, _, _ := anthropic(t, 200, nil, refused)
	resp, err := p.Send(context.Background(), ask(), nil)
	var me *models.Error
	if !errors.As(err, &me) || me.Class != "refusal" || !strings.Contains(me.Msg, "cyber") || len(resp.Content) != 0 {
		t.Fatalf("refusal: %v %+v", err, resp)
	}
}

// x-should-retry: false outranks a retryable status: the turn moves on at once.
func TestShouldRetryHeader(t *testing.T) {
	p, reqs, _ := anthropic(t, 529, http.Header{"X-Should-Retry": {"false"}, "Retry-After": {"1"}}, `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`)
	clk := kit.NewClock(time.Now())
	_, err := models.SendWithin(context.Background(), p, ask(), time.Hour, clk, nil)
	var me *models.Error
	if !errors.As(err, &me) || me.Class == "retry" || len(*reqs) != 1 {
		t.Fatalf("x-should-retry false: %v after %d requests", err, len(*reqs))
	}
}

// The model listing is read page by page (limit, after_id) until has_more is false.
func TestAnthropicListingPaged(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.RawQuery)
		w.Header().Set("content-type", "application/json")
		if r.URL.Query().Get("after_id") == "" {
			io.WriteString(w, `{"data":[{"type":"model","id":"a","display_name":"A","created_at":"2026-01-01T00:00:00Z","max_input_tokens":1000000,"max_tokens":128000}],"has_more":true,"first_id":"a","last_id":"a"}`)
			return
		}
		io.WriteString(w, `{"data":[{"type":"model","id":"b","display_name":"B","created_at":"2026-01-01T00:00:00Z","max_input_tokens":200000,"max_tokens":64000}],"has_more":false,"first_id":"b","last_id":"b"}`)
	}))
	defer srv.Close()
	p := models.Provider{Format: models.Anthropic, BaseURL: srv.URL, Key: "k"}
	ms, err := p.List(context.Background())
	if err != nil || len(ms) != 2 || ms[1] != (models.ModelInfo{ID: "b", Context: 200000, MaxOut: 64000}) {
		t.Fatalf("listing %+v %v", ms, err)
	}
	if len(got) != 2 || got[0] != "limit=1000" || got[1] != "limit=1000&after_id=a" {
		t.Fatalf("queries %q", got)
	}
}
