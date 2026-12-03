// Package models is n.models: two wire formats (Anthropic Messages, OpenAI-compatible
// Chat Completions), no gateway. Both carry the same content in the same order; only
// breakpoint markup and field names differ.
package models

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	Anthropic = "anthropic"
	OpenAI    = "openai"
)

// APIVersion is the Anthropic API version every request names: the current one. Its
// changes from 2023-06-01 (sampling parameters, documents in assistant turns, citations
// in user turns) touch nothing these requests carry.
const APIVersion = "2026-10-21"

// Block is one content block. Cache, when set, is a breakpoint after this block with
// that lifetime ("1h" or "5m"); only the Anthropic format renders it.
type Block struct {
	Type      string          `json:"type"` // text | tool_use | tool_result | thinking | redacted_thinking
	Text      string          `json:"text,omitempty"`
	Data      string          `json:"data,omitempty"` // a redacted_thinking block's opaque bytes, passed back unchanged
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
	Signature string          `json:"signature,omitempty"`
	Cache     string          `json:"-"`
}

type Message struct {
	Role    string  `json:"role"` // user | assistant
	Content []Block `json:"content"`
}

type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"input_schema"`
}

// Request is provider-neutral. ToolsCache is the breakpoint lifetime after the tool band.
type Request struct {
	Model      string
	System     []Block
	Tools      []Tool
	ToolsCache string
	Messages   []Message
	MaxTokens  int
}

type Usage struct {
	In, Out, CacheRead, CacheWrite int
}

type Response struct {
	Content   []Block
	Stop      string
	Usage     Usage
	RequestID string
}

// ModelInfo is one entry of a provider's own model listing.
type ModelInfo struct {
	ID      string `json:"id"`
	Context int    `json:"context"` // 0 when the listing gives none
	MaxOut  int    `json:"max_out"`
}

// Provider is one endpoint the owner configured.
type Provider struct {
	ID      string       `json:"id"`
	Format  string       `json:"format"`
	BaseURL string       `json:"base_url"`
	Key     string       `json:"-"`
	HTTP    *http.Client `json:"-"`
}

// Error classes the loop and the router act on. A refusal is the provider declining the
// request (Anthropic's stop_reason "refusal"): nothing it wrote runs, and the next
// provider in the owner's list takes the turn.
type Error struct {
	Class      string // retry | overflow | auth | request | broken | network | refusal
	Status     int
	RetryAfter time.Duration
	Msg        string
	// What a 400 names in its own words (0 where it names none): the model's context
	// limit, its own count of the request's input tokens, and its output cap.
	Limit, Counted, Cap int
}

func (e *Error) Error() string { return fmt.Sprintf("model %s (%d): %s", e.Class, e.Status, e.Msg) }

func classify(status int, h http.Header, body []byte) *Error {
	e := &Error{Status: status, Msg: strings.TrimSpace(string(body))}
	if len(e.Msg) > 2000 {
		e.Msg = e.Msg[:2000]
	}
	switch {
	// 408 and 409 are retried as 429 and 5xx are (the Anthropic SDKs' retry set).
	case status == 408 || status == 409 || status == 429 || status == 529 || status >= 500:
		e.Class = "retry"
		if v := h.Get("Retry-After"); v != "" {
			if s, err := strconv.ParseFloat(v, 64); err == nil {
				e.RetryAfter = time.Duration(s * float64(time.Second))
			} else if t, err := http.ParseTime(v); err == nil {
				e.RetryAfter = time.Until(t)
			}
		}
	case status == 401 || status == 403:
		e.Class = "auth"
	case status == 400 || status == 413:
		if overflowed(e.Msg) {
			e.Class = "overflow"
		} else {
			e.Class = "request"
		}
		e.Limit, e.Counted, e.Cap = named(e.Msg)
	default:
		e.Class = "request"
	}
	// The provider's own word on whether a retry can succeed outranks the status.
	switch h.Get("X-Should-Retry") {
	case "false":
		if e.Class == "retry" {
			e.Class, e.RetryAfter = "request", 0
		}
	case "true":
		e.Class = "retry"
	}
	return e
}

// overflowed reads an error message as the request passing the model's context window.
func overflowed(msg string) bool {
	low := strings.ToLower(msg)
	return strings.Contains(low, "context") && (strings.Contains(low, "length") || strings.Contains(low, "window") || strings.Contains(low, "too long") || strings.Contains(low, "exceed")) ||
		strings.Contains(low, "prompt is too long") || strings.Contains(low, "maximum context")
}

// The numbers a provider's 400 names, in the wording each runtime uses:
//   - Anthropic: "prompt is too long: 215000 tokens > 200000 maximum"; "input length and
//     `max_tokens` exceed context limit: 188240 + 21333 > 200000"; "max_tokens: 200000 >
//     128000, which is the maximum allowed number of output tokens for ...".
//   - OpenAI: "This model's maximum context length is 128000 tokens. However, you
//     requested 140000 tokens (130000 in the messages, 10000 in the completion)";
//     "max_tokens is too large: 200000. This model supports at most 16384 completion tokens".
//   - vLLM (vllm/renderers/params.py): "This model's maximum context length is 8192
//     tokens. However, your prompt contains [at least ]9000 input tokens".
var (
	namedLimit   = regexp.MustCompile(`(?i)maximum context length is (\d+)|\d+ tokens > (\d+) maximum|exceed context limit: \d+ \+ \d+ > (\d+)`)
	namedCounted = regexp.MustCompile(`(?i)(\d+) in the messages|contains (?:at least )?(\d+) input tokens|prompt is too long: (\d+) tokens|exceed context limit: (\d+) \+`)
	namedCap     = regexp.MustCompile(`(?i)max_tokens: \d+ > (\d+), which is the maximum|supports at most (\d+) completion tokens`)
)

// named reads the context limit, the model's own input count and the output cap a 400's
// message names (0 for each it does not name).
func named(msg string) (limit, counted, cap int) {
	// Both formats carry the words in error.message, where JSON may escape them (> as >).
	var body struct{ Error struct{ Message string } }
	if json.Unmarshal([]byte(msg), &body) == nil && body.Error.Message != "" {
		msg = body.Error.Message
	}
	read := func(re *regexp.Regexp) int {
		for _, g := range re.FindStringSubmatch(msg) {
			if n, err := strconv.Atoi(g); err == nil {
				return n
			}
		}
		return 0
	}
	return read(namedLimit), read(namedCounted), read(namedCap)
}

// streamError classes an error event that arrives inside a 200 stream by its type, as
// the same error is classed when it comes as the response's status.
func streamError(typ, msg string) *Error {
	status := map[string]int{"invalid_request_error": 400, "authentication_error": 401, "billing_error": 402, "permission_error": 403,
		"not_found_error": 404, "request_too_large": 413, "rate_limit_error": 429, "api_error": 500, "overloaded_error": 529}[typ]
	if status == 0 {
		status = 500
	}
	return classify(status, http.Header{}, []byte(typ+": "+msg))
}

func (p *Provider) client() *http.Client {
	if p.HTTP != nil {
		return p.HTTP
	}
	return http.DefaultClient
}

func (p *Provider) url(path string) string { return strings.TrimRight(p.BaseURL, "/") + path }

// Detect finds an endpoint's wire format by which listing call it answers, and returns
// its models. No model name is built in.
func Detect(ctx context.Context, baseURL, key string, hc *http.Client) (Provider, []ModelInfo, error) {
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	var errs []string
	for _, f := range []string{Anthropic, OpenAI} {
		p := Provider{Format: f, BaseURL: baseURL, Key: key, HTTP: hc}
		ms, err := p.List(ctx)
		if err == nil && len(ms) > 0 {
			p.ID = f + ":" + baseURL
			return p, ms, nil
		}
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	return Provider{}, nil, fmt.Errorf("no model listing answered at %s: %s", baseURL, strings.Join(errs, "; "))
}

// List reads the provider's model listing in its own format; an answer in the other
// format's shape is not an answer. Anthropic's listing is paged (has_more, last_id), so
// every page is read, at the largest page size it serves.
func (p *Provider) List(ctx context.Context) ([]ModelInfo, error) {
	var out []ModelInfo
	after := ""
	for {
		path := "/v1/models"
		if p.Format == Anthropic {
			path += "?limit=1000"
			if after != "" {
				path += "&after_id=" + url.QueryEscape(after)
			}
		}
		req, err := http.NewRequestWithContext(ctx, "GET", p.url(path), nil)
		if err != nil {
			return nil, err
		}
		p.auth(req)
		resp, err := p.client().Do(req)
		if err != nil {
			return nil, &Error{Class: "network", Msg: err.Error()}
		}
		b, err := readLimited(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != 200 {
			return nil, classify(resp.StatusCode, resp.Header, b)
		}
		var body struct {
			Data    []map[string]any `json:"data"`
			HasMore bool             `json:"has_more"`
			LastID  string           `json:"last_id"`
		}
		if err := json.Unmarshal(b, &body); err != nil {
			return nil, fmt.Errorf("listing: %w", err)
		}
		for _, m := range body.Data {
			kind, _ := m["type"].(string)
			obj, _ := m["object"].(string)
			if (p.Format == Anthropic && kind != "model") || (p.Format == OpenAI && obj != "model") {
				continue
			}
			id, _ := m["id"].(string)
			if id == "" {
				continue
			}
			out = append(out, ModelInfo{ID: id, Context: firstInt(m, "max_input_tokens", "context_length", "context_window", "max_model_len", "max_context_length"), MaxOut: firstInt(m, "max_tokens", "max_output_tokens", "max_completion_tokens")})
		}
		if p.Format != Anthropic || !body.HasMore || body.LastID == "" || body.LastID == after {
			return out, nil
		}
		after = body.LastID
	}
}

func firstInt(m map[string]any, keys ...string) int {
	for _, k := range keys {
		if v, ok := m[k].(float64); ok && v > 0 {
			return int(v)
		}
	}
	return 0
}

func (p *Provider) auth(r *http.Request) {
	switch p.Format {
	case Anthropic:
		if p.Key != "" {
			r.Header.Set("x-api-key", p.Key)
		}
		r.Header.Set("anthropic-version", APIVersion)
	case OpenAI:
		if p.Key != "" {
			r.Header.Set("Authorization", "Bearer "+p.Key)
		}
	}
}

// Send streams one request and returns the whole response. onText receives text as it
// arrives (the app's presence and streamed words).
func (p *Provider) Send(ctx context.Context, r Request, onText func(string)) (Response, error) {
	switch p.Format {
	case Anthropic:
		return p.sendAnthropic(ctx, r, onText)
	case OpenAI:
		return p.sendOpenAI(ctx, r, onText)
	}
	return Response{}, errors.New("models: unknown format " + p.Format)
}

// Body returns the exact request body Send would post (tests compare these).
func (p *Provider) Body(r Request) ([]byte, error) {
	if p.Format == Anthropic {
		return anthropicBody(r, true)
	}
	return openAIBody(r, true, "max_tokens")
}

// Count returns the provider's own token count for r, when the provider has a counter.
func (p *Provider) Count(ctx context.Context, r Request) (int, bool, error) {
	if p.Format != Anthropic {
		return 0, false, nil
	}
	b, err := anthropicBody(r, false)
	if err != nil {
		return 0, false, err
	}
	var m map[string]json.RawMessage
	json.Unmarshal(b, &m)
	delete(m, "max_tokens")
	delete(m, "stream")
	b, _ = json.Marshal(m)
	req, err := http.NewRequestWithContext(ctx, "POST", p.url("/v1/messages/count_tokens"), strings.NewReader(string(b)))
	if err != nil {
		return 0, false, err
	}
	p.auth(req)
	req.Header.Set("content-type", "application/json")
	resp, err := p.client().Do(req)
	if err != nil {
		return 0, false, &Error{Class: "network", Msg: err.Error()}
	}
	defer resp.Body.Close()
	body, _ := readLimited(resp.Body)
	if resp.StatusCode == 404 {
		return 0, false, nil
	}
	if resp.StatusCode != 200 {
		return 0, false, classify(resp.StatusCode, resp.Header, body)
	}
	var v struct {
		InputTokens int `json:"input_tokens"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return 0, false, err
	}
	return v.InputTokens, true, nil
}
