package models_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"plebian/server/models"
)

// refusing answers every message call with one 400, in the given format's error shape.
func refusing(t *testing.T, format, msg string) *models.Provider {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(400)
		if format == models.Anthropic {
			json.NewEncoder(w).Encode(map[string]any{"type": "error", "error": map[string]string{"type": "invalid_request_error", "message": msg}})
		} else {
			json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": msg, "type": "invalid_request_error"}})
		}
	}))
	t.Cleanup(srv.Close)
	return &models.Provider{ID: "p", Format: format, BaseURL: srv.URL}
}

// D5 (n.models): a refusal is read for what it names, never as the request alone passing
// the window (gap F). An overflow caused by the completion's room names the model's
// limit and its own count of the input: the limit is learned as named (not the request's
// count less one) and the count raises the model's tokens per byte; a refusal of the
// output room names the cap, which is learned; an overflow that names nothing teaches a
// limit below the request.
func TestRefusalTeachesWhatItNames(t *testing.T) {
	ctx := context.Background()
	const bodyBytes = 40000
	cases := []struct {
		format, msg               string
		limit, cap                int
		ratio                     float64
		limitFromCount, countOnly bool
	}{
		{models.OpenAI, "This model's maximum context length is 32768 tokens. However, you requested 40000 tokens (10000 in the messages, 30000 in the completion). Please reduce the length of the messages or completion.", 32768, 0, 0.25, false, false},
		{models.OpenAI, "This model's maximum context length is 8192 tokens. However, your prompt contains at least 8193 input tokens, which exceeds this limit even without any output tokens. Please reduce the length of the input prompt.", 8192, 0, 8193.0 / bodyBytes, false, false},
		{models.Anthropic, "input length and `max_tokens` exceed context limit: 188240 + 21333 > 200000, decrease input length or `max_tokens` and try again", 200000, 0, 188240.0 / bodyBytes, false, false},
		{models.Anthropic, "prompt is too long: 215000 tokens > 200000 maximum", 200000, 0, 215000.0 / bodyBytes, false, false},
		{models.Anthropic, "max_tokens: 200000 > 128000, which is the maximum allowed number of output tokens for m", 0, 128000, 0, false, false},
		{models.OpenAI, "max_tokens is too large: 200000. This model supports at most 16384 completion tokens, whereas you provided 200000.", 0, 16384, 0, false, false},
		{models.OpenAI, "the request exceeds the available context size, try increasing it", 11999, 0, 0, true, false},
	}
	for _, tc := range cases {
		p := refusing(t, tc.format, tc.msg)
		_, err := p.Send(ctx, models.Request{Model: "m", MaxTokens: 30000, Messages: []models.Message{{Role: "user", Content: []models.Block{{Type: "text", Text: "hi"}}}}}, nil)
		var me *models.Error
		if !errors.As(err, &me) {
			t.Fatalf("%q: not a model error: %v", tc.msg, err)
		}
		c := models.NewCounter()
		learned := c.Refused("m", 12000, bodyBytes, me)
		m := models.ModelInfo{ID: "m"}
		if !learned || c.ContextLimit(m) != tc.limit || c.OutCap(m) != tc.cap {
			t.Fatalf("%q (class %s): learned %v, limit %d (want %d), cap %d (want %d)", tc.msg, me.Class, learned, c.ContextLimit(m), tc.limit, c.OutCap(m), tc.cap)
		}
		if tc.ratio > 0 && fmt.Sprintf("%.4f", c.Ratio["m"]) != fmt.Sprintf("%.4f", tc.ratio) {
			t.Fatalf("%q: tokens per byte %.4f, want the model's own count over the bytes sent, %.4f", tc.msg, c.Ratio["m"], tc.ratio)
		}
	}
}

// D6 (n.models): a runtime that truncates teaches its limit by a usage report counting
// fewer input tokens than it read of a shorter request earlier in the same exchange; a
// report lower than an earlier one for a request with fewer bytes (a fold, a smaller
// spotlight) or lower than the count (counts are estimates) teaches none.
func TestTruncationTeachesLimit(t *testing.T) {
	m := models.ModelInfo{ID: "m"}
	c := models.NewCounter()
	prev := c.Observe("m", 20000, models.Report{}, models.Usage{In: 5000})
	prev = c.Observe("m", 16000, prev, models.Usage{In: 4000}) // a fold: fewer bytes, fewer tokens
	if l := c.ContextLimit(m); l != 0 {
		t.Fatalf("a request of fewer bytes read as fewer tokens taught a limit of %d", l)
	}
	prev = c.Observe("m", 30000, prev, models.Usage{In: 7500})
	prev = c.Observe("m", 34000, prev, models.Usage{In: 8000}) // the first cut: the window holds 8000
	if l := c.ContextLimit(m); l != 0 {
		t.Fatalf("a longer request read as more tokens taught a limit of %d", l)
	}
	c.Observe("m", 40000, prev, models.Usage{In: 8000}) // 6000 bytes more, no tokens more: cut
	if l := c.ContextLimit(m); l != 8000 {
		t.Fatalf("a longer request read as no more tokens than a shorter one taught a limit of %d, want the 8000 it read", l)
	}
}

// D7 (n.models): a reply's room is never 0 and never past what the model takes. Room is
// the most output tokens one of the model's replies took (one before any report), within
// its output cap; a request within Ceiling leaves its reply at least Room, and MaxTokens
// never passes the cap nor, with the request, the context limit.
func TestReplyRoom(t *testing.T) {
	const ceiling = 200000
	for _, m := range []models.ModelInfo{{ID: "small", Context: 15000, MaxOut: 128000}, {ID: "big", Context: 1000000, MaxOut: 128000}, {ID: "unlisted"}, {ID: "capped", Context: 8192, MaxOut: 512}} {
		c := models.NewCounter()
		for _, out := range []int{0, 300, 4000, 900} {
			if out > 0 {
				c.Observe(m.ID, 1000, models.Report{}, models.Usage{In: 250, Out: out})
			}
			room, top := c.Room(m), c.Ceiling(m, ceiling)
			if room < 1 || (m.MaxOut > 0 && room > m.MaxOut) {
				t.Fatalf("%s after a reply of %d: room %d", m.ID, out, room)
			}
			for _, n := range []int{1, top / 2, top} {
				mt := c.MaxTokens(m, n, ceiling)
				limit := m.Context
				if limit == 0 {
					limit = ceiling
				}
				if mt < room || (m.MaxOut > 0 && mt > m.MaxOut) || n+mt > limit {
					t.Fatalf("%s after a reply of %d: a request of %d (ceiling %d) leaves its reply %d of a room of %d within %d", m.ID, out, n, top, mt, room, limit)
				}
			}
		}
	}
}
