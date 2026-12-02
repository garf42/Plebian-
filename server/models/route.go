package models

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sync"
	"time"
)

// Route is one entry of the owner's ordered provider list: a provider and a model.
type Route struct {
	Provider Provider  `json:"provider"`
	Model    ModelInfo `json:"model"`
}

// Sleeper waits on the server's clock.
type Sleeper interface {
	Now() time.Time
	After(t time.Time) <-chan time.Time
}

// SendWithin sends r, retrying as the provider's Retry-After directs while the total wait
// stays within window (the owner's usual time to answer, D19). Past it, it returns the
// last error so the next provider can take the turn.
func SendWithin(ctx context.Context, p *Provider, r Request, window time.Duration, clk Sleeper, onText func(string)) (Response, error) {
	start := clk.Now()
	for {
		resp, err := p.Send(ctx, r, onText)
		if err == nil {
			return resp, nil
		}
		var me *Error
		if !errors.As(err, &me) || (me.Class != "retry" && me.Class != "broken" && me.Class != "network") {
			return Response{}, err
		}
		wait := me.RetryAfter
		if wait <= 0 {
			// No Retry-After: the provider gave no wait to honor, so the next provider takes the turn.
			return Response{}, err
		}
		if clk.Now().Add(wait).Sub(start) > window {
			return Response{}, err
		}
		select {
		case <-ctx.Done():
			return Response{}, ctx.Err()
		case <-clk.After(clk.Now().Add(wait)):
		}
	}
}

// Counter counts requests in each target model's tokens before they are sent: the
// provider's own counter where it has one, else one token per byte of the request, raised
// to the model's highest tokens per byte in its usage reports where one passes it. A token
// covers at least one byte (byte-level BPE builds every token from one or more of the 256
// byte symbols; SentencePiece falls back to bytes), so a request's bytes bound its tokens
// whatever it carries; a lower report never lowers the bound, since a later request can be
// denser than every report before it (a hex dump after English). A span of text (a band, a
// reading, the spotlight's cap) counts by the same bound, except for a model its provider
// counts: there the span's count plans a fill at the highest tokens per byte reported, and
// the request's own count holds it to B.
type Counter struct {
	mu      sync.Mutex
	Ratio   map[string]float64 `json:"ratio"`   // model -> highest tokens/byte reported
	Limit   map[string]int     `json:"limit"`   // model -> context limit learned from errors or truncation
	Counted map[string]bool    `json:"counted"` // model -> its provider counts its requests
}

func NewCounter() *Counter {
	return &Counter{Ratio: map[string]float64{}, Limit: map[string]int{}, Counted: map[string]bool{}}
}

func (c *Counter) MarshalState() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, _ := json.Marshal(c)
	return b
}

func (c *Counter) LoadState(b []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	json.Unmarshal(b, c)
	if c.Ratio == nil {
		c.Ratio = map[string]float64{}
	}
	if c.Limit == nil {
		c.Limit = map[string]int{}
	}
	if c.Counted == nil {
		c.Counted = map[string]bool{}
	}
}

// Count returns the token count of r for p's model, never short of the provider's.
func (c *Counter) Count(ctx context.Context, p *Provider, r Request) (int, error) {
	if n, ok, err := p.Count(ctx, r); err == nil && ok {
		c.mu.Lock()
		c.Counted[r.Model] = true
		c.mu.Unlock()
		return n, nil
	}
	body, err := p.Body(r)
	if err != nil {
		return 0, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return int(math.Ceil(float64(len(body)) * max(1, c.Ratio[r.Model]))), nil
}

// CountText counts a span of text for model (to fill bands and readings): one token per
// byte or the model's highest report past it; for a model its provider counts, the
// highest report (one token per byte before any).
func (c *Counter) CountText(model string, b []byte) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	ratio, ok := c.Ratio[model]
	if !ok || !c.Counted[model] {
		ratio = max(1, ratio)
	}
	return int(math.Ceil(float64(len(b)) * ratio))
}

// Observe records a usage report: the highest tokens per byte so far, and a context
// limit when the provider counted fewer input tokens than were sent. Within an exchange
// the request only grows, so a report below the previous request's in the same exchange
// (prevIn) means the runtime cut the request: what it kept is its limit.
func (c *Counter) Observe(model string, bodyBytes int, prevIn int, u Usage) {
	if bodyBytes <= 0 {
		return
	}
	in := u.In + u.CacheRead + u.CacheWrite
	c.mu.Lock()
	defer c.mu.Unlock()
	if r := float64(in) / float64(bodyBytes); r > c.Ratio[model] {
		c.Ratio[model] = r
	}
	if prevIn > 0 && in > 0 && in < prevIn {
		if l, ok := c.Limit[model]; !ok || in < l {
			c.Limit[model] = in
		}
	}
}

// Overflowed records that a request of n tokens was refused as too long.
func (c *Counter) Overflowed(model string, n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if l, ok := c.Limit[model]; !ok || n-1 < l {
		c.Limit[model] = n - 1
	}
}

// ContextLimit is the model's context limit: the listing's, else one learned.
func (c *Counter) ContextLimit(m ModelInfo) int {
	if m.Context > 0 {
		return m.Context
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Limit[m.ID]
}
