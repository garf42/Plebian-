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

// Counter counts requests in each target model's tokens before they are sent (AG-02): the
// provider's own counter where it has one, else that model's highest tokens per byte in
// its usage reports (its first request measures it). Before any report a byte counts as a
// token, an upper bound: a token covers at least one byte (byte-level BPE builds every
// token from one or more of the 256 byte symbols; SentencePiece falls back to bytes). A
// request denser than every report before it is counted short once; its own report
// raises the ratio. A span of text (a band, a reading, the spotlight's share) counts by
// the same ratio.
//
// It also keeps what each model's reports and errors teach: its context limit and output
// cap where the listing gives none, and the room its replies take.
type Counter struct {
	mu    sync.Mutex
	Ratio map[string]float64 `json:"ratio"` // model -> highest tokens/byte reported
	Limit map[string]int     `json:"limit"` // model -> context limit learned from errors or truncation
	Out   map[string]int     `json:"out"`   // model -> most output tokens one reply took
	Cap   map[string]int     `json:"cap"`   // model -> output cap a provider's 400 named
}

func NewCounter() *Counter {
	return &Counter{Ratio: map[string]float64{}, Limit: map[string]int{}, Out: map[string]int{}, Cap: map[string]int{}}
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
	for _, m := range []*map[string]int{&c.Limit, &c.Out, &c.Cap} {
		if *m == nil {
			*m = map[string]int{}
		}
	}
}

// ratio is the model's tokens per byte: its highest report, one before any.
func (c *Counter) ratio(model string) float64 {
	if r, ok := c.Ratio[model]; ok {
		return r
	}
	return 1
}

// Count returns the token count of r for p's model.
func (c *Counter) Count(ctx context.Context, p *Provider, r Request) (int, error) {
	if n, ok, err := p.Count(ctx, r); err == nil && ok {
		return n, nil
	}
	body, err := p.Body(r)
	if err != nil {
		return 0, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return int(math.Ceil(float64(len(body)) * c.ratio(r.Model))), nil
}

// CountText counts a span of text for model by the same ratio (to fill bands and readings).
func (c *Counter) CountText(model string, b []byte) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return int(math.Ceil(float64(len(b)) * c.ratio(model)))
}

// Report is what a usage report said of one request: its body's bytes and the input
// tokens the model read.
type Report struct{ Bytes, In int }

// Observe records the usage report of a request of bodyBytes: the highest tokens per byte
// so far, the longest reply, and a context limit when the runtime read no more input
// tokens than it read of a shorter request earlier in the same exchange (prev, the
// exchange's previous report for this model) and its listing names no limit: the bytes
// added read as no tokens, so the runtime cut this request, and what it read is its limit
// (a runtime that truncates keeps
// as much as its window holds, so the first cut request may read more than the one before
// and the next one shows the cut). Counts are estimates, so a report below a count shows
// no cut; only a report no higher than an earlier one for fewer bytes does. It returns
// this report, the next one's prev.
func (c *Counter) Observe(m ModelInfo, bodyBytes int, prev Report, u Usage) Report {
	model := m.ID
	in := u.In + u.CacheRead + u.CacheWrite
	if bodyBytes <= 0 {
		return prev
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if r := float64(in) / float64(bodyBytes); r > c.Ratio[model] {
		c.Ratio[model] = r
	}
	if u.Out > c.Out[model] {
		c.Out[model] = u.Out
	}
	if m.Context <= 0 && prev.In > 0 && in > 0 && bodyBytes > prev.Bytes && in <= prev.In {
		if l, ok := c.Limit[model]; !ok || in < l {
			c.Limit[model] = in
		}
	}
	return Report{Bytes: bodyBytes, In: in}
}

// Refused records what a provider's 400 named of a request it refused, counted n tokens
// with bodyBytes sent: the model's own count of the request raises its tokens per byte as
// a usage report does; a named context limit or output cap is learned as named where the
// model's listing names none (where it names one, the listing's stands, AG-02). An
// overflow that names no limit teaches one below the request: below the model's own
// count where it gives one, else below this count. It reports whether a retry would be
// sent differently.
func (c *Counter) Refused(m ModelInfo, n, bodyBytes int, e *Error) bool {
	model := m.ID
	if e == nil || (e.Class != "overflow" && e.Cap == 0) {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	lower := func(m map[string]int, v int) bool {
		if l, ok := m[model]; v > 0 && (!ok || v < l) {
			m[model] = v
			return true
		}
		return false
	}
	learned := false
	if e.Counted > 0 && bodyBytes > 0 {
		if r := float64(e.Counted) / float64(bodyBytes); r > c.Ratio[model] {
			c.Ratio[model], learned = r, true
		}
	}
	if e.Cap > 0 && m.MaxOut <= 0 && lower(c.Cap, e.Cap) {
		learned = true
	}
	if e.Class == "overflow" && m.Context <= 0 {
		lim := e.Limit
		switch {
		case lim > 0:
		case e.Counted > 0:
			lim = e.Counted - 1
		default:
			lim = n - 1
		}
		if lower(c.Limit, lim) {
			learned = true
		}
	}
	return learned
}

// least is the smaller of two limits, either of which may be unknown (0).
func least(a, b int) int {
	if a <= 0 || (b > 0 && b < a) {
		return b
	}
	return a
}

// listed is the listing's value where it gives one, else the learned one (0: unknown).
func listed(listing, learned int) int {
	if listing > 0 {
		return listing
	}
	return learned
}

// ContextLimit is the model's context limit (AG-02): its listing's, else what its
// provider's errors or a truncating runtime showed; 0 while neither is known.
func (c *Counter) ContextLimit(m ModelInfo) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return listed(m.Context, c.Limit[m.ID])
}

// OutCap is the most one reply of the model may take: its listing's, else the cap its
// provider's 400 named; 0 while neither is known.
func (c *Counter) OutCap(m ModelInfo) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return listed(m.MaxOut, c.Cap[m.ID])
}

// Room is the room a reply needs: the most output tokens one of the model's replies has
// taken (its usage reports count them; one before any), within its output cap.
func (c *Counter) Room(m ModelInfo) int {
	cap := c.OutCap(m)
	c.mu.Lock()
	defer c.mu.Unlock()
	return least(max(1, c.Out[m.ID]), cap)
}

// Usable is the most a request to the model may count and still leave its reply its room
// within the context limit; 0 while the limit is unknown.
func (c *Counter) Usable(m ModelInfo) int {
	if l := c.ContextLimit(m); l > 0 {
		return l - c.Room(m)
	}
	return 0
}

// Ceiling is the most a request to the model may count: the budget ceiling (a stop) less
// the reply's room, and never past Usable.
func (c *Counter) Ceiling(m ModelInfo, ceiling int) int {
	top := ceiling - c.Room(m)
	if c.ContextLimit(m) > 0 {
		top = min(top, c.Usable(m))
	}
	return top
}

// MaxTokens is the output room a request of n tokens gives its reply: all the context
// limit leaves (the ceiling, while the limit is unknown), within the output cap. A request
// within Ceiling leaves it at least Room.
func (c *Counter) MaxTokens(m ModelInfo, n, ceiling int) int {
	lim := c.ContextLimit(m)
	if lim <= 0 {
		lim = ceiling
	}
	room := lim - n
	if cap := c.OutCap(m); cap > 0 && cap < room {
		room = cap
	}
	return room
}
