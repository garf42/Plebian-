package models_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"plebian/server/models"
)

// D3 (n.models): each model's tokens are counted by that model's own reports, and a
// count never falls short of what the model reported for the same bytes: before any
// report a byte is a token (a token covers at least one byte); after one, the model's
// highest tokens per byte. One model's reports never lower another's count.
func TestCountsNeverShort(t *testing.T) {
	ctx := context.Background()
	p := &models.Provider{ID: "local", Format: "openai"} // no counter of its own
	req := func(model string) models.Request {
		return models.Request{Model: model, MaxTokens: 1, Messages: []models.Message{{Role: "user", Content: []models.Block{{Type: "text", Text: strings.Repeat("gravel by the culvert ", 200)}}}}}
	}
	body, _ := p.Body(req("dense"))
	c := models.NewCounter()
	if n, _ := c.Count(ctx, p, req("dense")); n < len(body) {
		t.Fatalf("before any report a %d-byte request counted %d tokens: a token covers at least one byte", len(body), n)
	}
	// Two models with different tokenizers report on the same bytes.
	c.Observe("dense", len(body), 0, models.Usage{In: len(body) / 2})
	c.Observe("sparse", len(body), 0, models.Usage{In: len(body) / 5})
	if n, _ := c.Count(ctx, p, req("dense")); n < len(body)/2 {
		t.Fatalf("the dense model reported %d tokens for these bytes; counted %d", len(body)/2, n)
	}
	if n, _ := c.Count(ctx, p, req("sparse")); n < len(body)/5 {
		t.Fatalf("the sparse model reported %d tokens for these bytes; counted %d", len(body)/5, n)
	}
	// A later, lower report for the dense model does not lower its count.
	c.Observe("dense", len(body), 0, models.Usage{In: len(body) / 4})
	if n, _ := c.Count(ctx, p, req("dense")); n < len(body)/2 {
		t.Fatalf("after a lower report the dense model counted %d, below its highest %d", n, len(body)/2)
	}
}

// D4 (n.models): a count never falls short after usage reports arrive. The model here
// tokenizes as byte-level BPE does at its two ends: English at a token per four bytes, a
// hex dump at a token per byte. After a run of English requests and their reports, a
// request carrying a hex dump (more tokens per byte than every report before it) is
// counted before it is sent at no fewer tokens than its own report then gives; so is the
// dump alone as a span.
func TestCountsNeverShortAfterReports(t *testing.T) {
	ctx := context.Background()
	p := &models.Provider{ID: "local", Format: "openai"} // no counter of its own
	const model = "local-model"
	hex := strings.Repeat("9f3a07c2e1b4d65088ae", 200)
	text := func(i int) string { return fmt.Sprintf("note %d: the gravel comes Wednesday by the culvert ", i) }
	req := func(s string) models.Request {
		return models.Request{Model: model, MaxTokens: 1, Messages: []models.Message{{Role: "user", Content: []models.Block{{Type: "text", Text: s}}}}}
	}
	tokens := func(s string) int { // what the model reports for a request carrying s
		body, _ := p.Body(req(s))
		h := strings.Count(s, hex) * len(hex)
		return h + (len(body)-h+3)/4
	}
	c := models.NewCounter()
	highest := 0.0
	for i := 0; i < 20; i++ {
		s := strings.Repeat(text(i), 40)
		body, _ := p.Body(req(s))
		c.Observe(model, len(body), 0, models.Usage{In: tokens(s)})
		highest = max(highest, float64(tokens(s))/float64(len(body)))
	}
	s := text(20) + hex
	body, _ := p.Body(req(s))
	want := tokens(s)
	if r := float64(want) / float64(len(body)); r <= highest {
		t.Fatalf("the dump's request is %.3f tokens per byte, not past every report (%.3f)", r, highest)
	}
	n, err := c.Count(ctx, p, req(s))
	if err != nil {
		t.Fatal(err)
	}
	if n < want {
		t.Fatalf("after %d reports of at most %.3f tokens per byte, a %d-byte request the model reads as %d tokens counted %d", 20, highest, len(body), want, n)
	}
	if n := c.CountText(model, []byte(hex)); n < len(hex) {
		t.Fatalf("the %d-byte dump the model reads as %d tokens counted %d as a span", len(hex), len(hex), n)
	}
}
