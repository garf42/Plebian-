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
	c.Observe(models.ModelInfo{ID: "dense"}, len(body), models.Report{}, models.Usage{In: len(body) / 2})
	c.Observe(models.ModelInfo{ID: "sparse"}, len(body), models.Report{}, models.Usage{In: len(body) / 5})
	if n, _ := c.Count(ctx, p, req("dense")); n < len(body)/2 {
		t.Fatalf("the dense model reported %d tokens for these bytes; counted %d", len(body)/2, n)
	}
	if n, _ := c.Count(ctx, p, req("sparse")); n < len(body)/5 {
		t.Fatalf("the sparse model reported %d tokens for these bytes; counted %d", len(body)/5, n)
	}
	// A later, lower report for the dense model does not lower its count.
	c.Observe(models.ModelInfo{ID: "dense"}, len(body), models.Report{}, models.Usage{In: len(body) / 4})
	if n, _ := c.Count(ctx, p, req("dense")); n < len(body)/2 {
		t.Fatalf("after a lower report the dense model counted %d, below its highest %d", n, len(body)/2)
	}
}

// D4 (n.models): AG-02 counts a model without a counter of its own by its highest tokens
// per byte in its usage reports. Both halves of what that holds: (1) a request no denser
// than the densest reported counts at or above what the model reads, whatever reports
// came between (sparser ones included); (2) a request denser than every report is counted
// short once, and its own report raises the ratio, so the same request, and the same
// bytes as a span, then count at or above what the model reads. The model tokenizes as
// byte-level BPE does at its two ends: English at a token per four bytes, a hex dump at a
// token per byte.
func TestCountsByHighestReport(t *testing.T) {
	ctx := context.Background()
	p := &models.Provider{ID: "local", Format: "openai"} // no counter of its own
	const model = "local-model"
	hex := strings.Repeat("9f3a07c2e1b4d65088ae", 200)
	text := func(i int) string { return fmt.Sprintf("note %d: the gravel comes Wednesday by the culvert ", i) }
	req := func(s string) models.Request {
		return models.Request{Model: model, MaxTokens: 1, Messages: []models.Message{{Role: "user", Content: []models.Block{{Type: "text", Text: s}}}}}
	}
	tokens := func(s string) int { // what the model reads of a request carrying s
		body, _ := p.Body(req(s))
		h := 0 // the dump's bytes: s ends in a run of the dump
		for h < len(s) && h < len(hex) && strings.Contains(hex, s[len(s)-h-1:]) {
			h++
		}
		return h + (len(body)-h+3)/4
	}
	c := models.NewCounter()
	report := func(s string) {
		body, _ := p.Body(req(s))
		c.Observe(models.ModelInfo{ID: model}, len(body), models.Report{}, models.Usage{In: tokens(s)})
	}
	// (1) A half-dump request is reported, then sparser English ones; a request as dense
	// as the half-dump one counts in full.
	half := strings.Repeat(text(0), 20) + hex[:len(hex)/2]
	report(half)
	for i := 1; i < 20; i++ {
		report(strings.Repeat(text(i), 40))
	}
	again := strings.Repeat(text(30), 20) + hex[len(hex)/2:]
	if n, _ := c.Count(ctx, p, req(again)); n < tokens(again) {
		t.Fatalf("a request as dense as the densest reported, which the model reads as %d tokens, counted %d after sparser reports", tokens(again), n)
	}
	// (2) The whole dump is denser than every report: counted short once, then raised by
	// its own report.
	s := text(40) + hex
	body, _ := p.Body(req(s))
	if n, _ := c.Count(ctx, p, req(s)); n >= tokens(s) {
		t.Fatalf("the dump's request (%d bytes, %d tokens) is not denser than every report: counted %d", len(body), tokens(s), n)
	}
	report(s)
	if n, _ := c.Count(ctx, p, req(s)); n < tokens(s) {
		t.Fatalf("after its own report the %d-byte request the model reads as %d tokens counted %d", len(body), tokens(s), n)
	}
	if n := c.CountText(model, body); n < tokens(s) {
		t.Fatalf("after its own report the same %d bytes the model reads as %d tokens counted %d as a span", len(body), tokens(s), n)
	}
}
