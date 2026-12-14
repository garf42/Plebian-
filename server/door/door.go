// Package door is n.door: the remote MCP server Claude's custom connector calls (AG-10,
// PL-10). One tool, message, with one frozen identity; each call is an owner message whose
// device is the door, answered in the same call with the agent's messages of the exchange
// it opened. A client without the bearer token of the door that is open gets no HTTP
// response at all: a connection whose first request is not a POST to /mcp carrying it
// reaches no HTTP server (Serve's gate), a later request that is not one is aborted by the
// handler, and every connection a door admitted is closed by that door's revoke, its
// transport shut before the revoking call returns, so nothing on it is answered after. What
// net/http answers by itself to a request it cannot parse reaches only a connection the open
// door's token opened (G311).
package door

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"plebian/server/loop"
	"plebian/server/store"
)

// Path is the one path the door answers on.
const Path = "/mcp"

// Loop is the loop's half of an exchange (n.door → n.loop): a door message is received as
// the owner's, and a caller waits on the exchange it opened.
type Loop interface {
	DoorMessage(ctx context.Context, door, text string) (int64, error)
	Await(ctx context.Context, row int64) (loop.Exchange, error)
}

// Door is the door's handler and its open and close. It holds no token and no hash: every
// request's bearer is hashed and looked up among the unrevoked doors in the store.
type Door struct {
	S    *store.Store
	Loop Loop
	mcp  http.Handler
	// mu guards held: every connection Serve has accepted and not yet closed, each with the
	// door its first request was admitted under ("" while the gate is still checking it).
	mu   sync.Mutex
	held map[*held]string
}

// New builds the door on the store and the loop. Every revoke of a door, whoever writes it,
// ends what that door admitted (Door.revoked).
func New(s *store.Store, l Loop) *Door {
	d := &Door{S: s, Loop: l, held: map[*held]string{}}
	s.OnRevoke(d.revoked)
	srv := mcp.NewServer(&identity, &mcp.ServerOptions{Capabilities: &capabilities, SupportedProtocolVersions: versions})
	srv.AddTool(&tool, d.message)
	d.mcp = mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
		// Each call is its own request: no session lives in the process, so none is lost to a
		// restart, an update or a deploy (AG-10); the 2026-07-28 revision is served only so.
		Stateless: true,
		// A caller that has gone ends the call's wait, never its exchange (Loop.Await).
		PropagateRequestCancellation: true,
		// One bound on a request body for both ways in: the door's message is no longer
		// than the phone's.
		MaxRequestBodyBytes: store.MaxBody,
	})
	return d
}

// admits reports whether r is a request the door serves, and the door it names: a POST to
// Path whose one Authorization header's bearer names an unrevoked door. It is the gate's
// check of a connection's first request and the handler's of every request: a later request
// on a kept-alive connection reaches the handler without passing the gate again, and a door
// revoked a moment ago is no door now. The bearer is looked up first, whatever the path
// and method, so a wrong token, a wrong path, a wrong method and a revoked door are one
// observable.
func (d *Door) admits(r *http.Request) (string, bool) {
	door, ok := d.door(r)
	return door, ok && r.Method == http.MethodPost && r.URL.Path == Path
}

// serveHTTP is the door's whole http.Server Handler, served by Serve alone: no ServeMux
// stands ahead of it. A request the door does not serve has its connection aborted before
// any body is read and before any MCP code runs (net/http writes nothing for a handler that
// panics with ErrAbortHandler before writing).
func (d *Door) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if _, ok := d.admits(r); !ok {
		panic(http.ErrAbortHandler)
	}
	// One JSON-RPC message per request: a batch (a JSON array) is refused here, in every
	// revision the door serves (the SDK refuses one only from 2025-06-18, and reads a request
	// with no MCP-Protocol-Version header as 2025-03-26), so one POST is at most one call,
	// one owner message and one exchange.
	body, err := store.ReadAllLimit(r.Body, store.MaxBody)
	if err != nil {
		http.Error(w, "the body is past its bound or unreadable", http.StatusRequestEntityTooLarge)
		return
	}
	if t := bytes.TrimLeft(body, " \t\r\n"); len(t) > 0 && t[0] == '[' {
		http.Error(w, "one JSON-RPC message per request", http.StatusBadRequest)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	d.mcp.ServeHTTP(w, r)
}

// door is the unrevoked door the request's one Authorization header names, read from the
// store on every call (a door revoked a moment ago is no door now).
func (d *Door) door(r *http.Request) (string, bool) {
	hs := r.Header.Values("Authorization")
	if len(hs) != 1 {
		return "", false
	}
	// The scheme is matched in any case (RFC 9110 §11.1: auth-scheme is case-insensitive).
	scheme, tok, ok := strings.Cut(hs[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || tok == "" {
		return "", false
	}
	return d.S.DoorByToken(r.Context(), Hash(tok))
}

// Hash is what the store keeps of a token: its SHA-256.
func Hash(token string) []byte { h := sha256.Sum256([]byte(token)); return h[:] }

// tokenBytes is a token's length in random bytes: 256 bits, past OAuth 2.1's 2^-160
// guessing bound (AG-10, G294).
const tokenBytes = 32

// Open makes a new door for the paired device that signed the act, revoking the one that is
// open, and returns its token: 32 bytes from crypto/rand, URL-safe base64 without padding.
// The token is in this return alone; the store keeps its SHA-256.
func (d *Door) Open(ctx context.Context, byDevice, at string) (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	if _, err := d.S.OpenDoor(ctx, Hash(tok), byDevice, at); err != nil {
		return "", err
	}
	return tok, nil
}

// Close revokes the door that is open; with none open it changes nothing.
func (d *Door) Close(ctx context.Context, at string) error { return d.S.CloseDoor(ctx, at) }

// message is the one tool: the text is the owner's message through this door; the call waits
// for the exchange it opened to end and answers with the agent's messages of that exchange,
// each its own text content item, in order; a failed exchange answers isError with the failed
// step in the app's words. The caller's context only bounds its own wait.
func (d *Door) message(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var in struct {
		Text string `json:"text"`
	}
	dec := json.NewDecoder(strings.NewReader(string(req.Params.Arguments)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || strings.TrimSpace(in.Text) == "" {
		return nil, errors.New(`message takes {"text": string} and nothing else`)
	}
	var door string
	if req.Extra != nil {
		door, _ = d.door(&http.Request{Header: req.Extra.Header})
	}
	if door == "" {
		return nil, errors.New("no door")
	}
	row, err := d.Loop.DoorMessage(context.WithoutCancel(ctx), door, in.Text)
	if err != nil {
		return nil, err
	}
	var ex loop.Exchange
	if tok := req.Params.GetProgressToken(); tok != nil {
		ex, err = d.awaitTelling(ctx, row, tok, req.Session)
	} else {
		ex, err = d.Loop.Await(ctx, row)
	}
	if err != nil {
		return nil, err
	}
	if ex.Failed != nil {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: failure(ex.Failed)}}}, nil
	}
	out := &mcp.CallToolResult{Content: []mcp.Content{}}
	for _, m := range ex.Messages {
		out.Content = append(out.Content, &mcp.TextContent{Text: m})
	}
	return out, nil
}

// failure is a failed step as the app shows it: its tool, its status and its summary, in
// the API's lower-case status words (the app draws them in its own case).
func failure(f *loop.Failure) string { return f.Tool + " " + f.State + ": " + f.Summary }

// awaitTelling waits on row's exchange as Await does and, meanwhile, sends the caller one
// progress notification per step event of that exchange: a step event of a turn from the
// row's first sealed turn to its last (exchanges run one at a time, so those are its own;
// the row's end is kept before the next exchange opens, so a signal read after it ended is
// bounded by it, whichever the select takes first). The events are read from the store
// after each signal of the hub, so none is missed when the hub drops a signal.
func (d *Door) awaitTelling(ctx context.Context, row int64, tok any, ss *mcp.ServerSession) (loop.Exchange, error) {
	sig, stop := d.S.Hub.Subscribe()
	defer stop()
	var last int64
	d.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM events`).Scan(&last)
	type done struct {
		ex  loop.Exchange
		err error
	}
	end := make(chan done, 1)
	go func() {
		ex, err := d.Loop.Await(ctx, row)
		end <- done{ex, err}
	}()
	var n float64
	tell := func() {
		rctx := context.WithoutCancel(ctx)
		var from, to int64
		d.S.DB.QueryRowContext(rctx, `SELECT COALESCE(turn, 0), COALESCE(ended, 0) FROM owner_messages WHERE id=?`, row).Scan(&from, &to)
		if from == 0 {
			return // nothing of the exchange is sealed yet, so no step of it has been told
		}
		for {
			evs, err := d.S.EventsAfter(rctx, last, store.EventsPage)
			if err != nil {
				return
			}
			for _, e := range evs {
				last = e.ID
				if e.Type != "step" || e.Turn < from || to > 0 && e.Turn > to {
					continue
				}
				var s struct{ Tool, Summary string }
				json.Unmarshal(e.Body, &s)
				n++
				ss.NotifyProgress(ctx, &mcp.ProgressNotificationParams{ProgressToken: tok, Progress: n, Message: s.Tool + ": " + s.Summary})
			}
			if len(evs) < store.EventsPage {
				return
			}
		}
	}
	for {
		select {
		case r := <-end:
			if r.err == nil {
				tell()
			}
			return r.ex, r.err
		case <-sig:
			tell()
		}
	}
}
