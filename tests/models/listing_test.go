package models_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"plebian/server/models"
)

// refusal is the error a provider answering with msg gives a request.
func refusal(t *testing.T, format, msg string) *models.Error {
	_, err := refusing(t, format, msg).Send(context.Background(), models.Request{Model: "m", MaxTokens: 30000, Messages: []models.Message{{Role: "user", Content: []models.Block{{Type: "text", Text: "hi"}}}}}, nil)
	var me *models.Error
	if !errors.As(err, &me) {
		t.Fatalf("%q: not a model error: %v", msg, err)
	}
	return me
}

// D9 (n.models), AG-02: the context limit comes from the listing, else from an overflow
// error or a truncating runtime; the output cap from the listing, else from the refusal
// that names it. For a model whose listing gives both, nothing learned replaces them: a
// refusal naming a smaller limit or cap teaches neither, and is no reason to ask again,
// unless it names the model's own count, which raises the tokens per byte as a report
// does; a longer request read as no more tokens teaches no limit. D10: for a model whose
// listing gives none, what is learned is the limit and the cap (TestRefusalTeachesWhatItNames,
// TestTruncationTeachesLimit).
func TestListingStands(t *testing.T) {
	const bodyBytes = 40000
	m := models.ModelInfo{ID: "m", Context: 200000, MaxOut: 64000}
	for _, tc := range []struct {
		format, msg string
		learned     bool
		ratio       float64
	}{
		{models.OpenAI, "This model's maximum context length is 32768 tokens. However, you requested 40000 tokens (10000 in the messages, 30000 in the completion). Please reduce the length of the messages or completion.", true, 0.25},
		{models.OpenAI, "the request exceeds the available context size, try increasing it", false, 0},
		{models.Anthropic, "max_tokens: 200000 > 128000, which is the maximum allowed number of output tokens for m", false, 0},
		{models.OpenAI, "max_tokens is too large: 200000. This model supports at most 16384 completion tokens, whereas you provided 200000.", false, 0},
	} {
		c := models.NewCounter()
		learned := c.Refused(m, 12000, bodyBytes, refusal(t, tc.format, tc.msg))
		if learned != tc.learned || c.ContextLimit(m) != m.Context || c.OutCap(m) != m.MaxOut || fmt.Sprintf("%.4f", c.Ratio["m"]) != fmt.Sprintf("%.4f", tc.ratio) {
			t.Fatalf("%q on a model listed at %d and %d out: learned %v (want %v), limit %d, cap %d, tokens per byte %.4f (want %.4f)", tc.msg, m.Context, m.MaxOut, learned, tc.learned, c.ContextLimit(m), c.OutCap(m), c.Ratio["m"], tc.ratio)
		}
	}
	c := models.NewCounter()
	prev := c.Observe(m, 30000, models.Report{}, models.Usage{In: 8000})
	c.Observe(m, 40000, prev, models.Usage{In: 8000})
	if l := c.ContextLimit(m); l != m.Context {
		t.Fatalf("a longer request read as no more tokens on a model listed at %d: limit %d", m.Context, l)
	}
}
