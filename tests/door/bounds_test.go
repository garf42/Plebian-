package door_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"plebian/server/door"
	"plebian/server/loop"
	"plebian/server/store"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// n.door, RFC 9110 §11.1: the auth-scheme is case-insensitive, so the door's token answers
// under "bearer" and "BEARER" as under "Bearer"; only the token decides.
func TestBearerSchemeAnyCase(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	u, tok := b.open()
	pu, _ := url.Parse(u)
	for _, scheme := range []string{"bearer", "BEARER", "beArer"} {
		got := raw(t, u, post(pu.Host, "POST", "/mcp", []string{"Authorization: " + scheme + " " + tok}, initialize))
		if !strings.Contains(string(got), "HTTP/1.1 200 OK\r\n") {
			t.Fatalf("the door's token under the scheme %q: %q", scheme, got)
		}
	}
}

// n.door, AG-10 (one owner message per call): a POST is at most one JSON-RPC message, in
// every revision the door serves and with no revision header at all: a batch of calls is
// refused and writes no owner message; a body past the API's own bound is refused too.
func TestOneMessagePerRequest(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	u, tok := b.open()
	pu, _ := url.Parse(u)
	call := func(id int, text string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"message","arguments":{"text":%q}}}`, id, text)
	}
	batch := "[" + call(1, "batch one") + "," + call(2, "batch two") + "]"
	auth := "Authorization: Bearer " + tok
	for _, v := range []string{"", "2025-03-26", "2024-11-05"} {
		hs := []string{auth}
		if v != "" {
			hs = append(hs, "MCP-Protocol-Version: "+v)
		}
		got := raw(t, u, post(pu.Host, "POST", "/mcp", hs, " \n"+batch))
		if st := status(got[len("HTTP/1.1 100 Continue\r\n\r\n"):]); st != "HTTP/1.1 400 Bad Request" {
			t.Fatalf("a batch of two calls (revision %q): %q", v, got)
		}
	}
	big := call(3, strings.Repeat("a", store.MaxBody))
	if got := raw(t, u, post(pu.Host, "POST", "/mcp", []string{auth}, big)); !strings.Contains(string(got), "HTTP/1.1 413 ") {
		t.Fatalf("a call past the body's bound: %.200q", got)
	}
	if rs := b.rows(); len(rs) != 0 {
		t.Fatalf("refused requests wrote owner messages %+v", rs)
	}
}

// slowLoop is a loop whose exchange for a door message seals at turn n and ends there, then,
// before its waiter is told, the next exchange (turn n+1) emits its own step event and the
// hub's signal is read: the door's caller is told its own steps alone.
type slowLoop struct {
	s *store.Store
	n int64
}

func (l *slowLoop) DoorMessage(ctx context.Context, d, text string) (int64, error) {
	id, _, err := l.s.OwnerMessage(ctx, d, store.NewID(), text, "", nil, "2026-12-13T10:00:00Z", "2026-12-13T10:00:00Z")
	return id, err
}

func (l *slowLoop) Await(ctx context.Context, row int64) (loop.Exchange, error) {
	at := "2026-12-13T10:00:00Z"
	l.s.DB.Exec(`UPDATE owner_messages SET turn=?, ended=? WHERE id=?`, l.n, l.n, row)
	l.s.Emit(ctx, at, "step", map[string]any{"tool": "lookup", "summary": "pump", "state": "done"}, l.n)
	l.s.Emit(ctx, at, "step", map[string]any{"tool": "lookup", "summary": "the next exchange's", "state": "done"}, l.n+1)
	time.Sleep(300 * time.Millisecond) // the hub's signal is read before the end
	return loop.Exchange{From: l.n, To: l.n, Messages: []string{"Nothing heard about the pump."}}, nil
}

// n.door D19: progress notifications are one per step event of the call's own exchange: a
// step event of the exchange after it, emitted before the call's wait is told it ended, is
// not the caller's.
func TestProgressOnlyItsOwnSteps(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
	d := door.New(k.S, &slowLoop{s: k.S, n: 7})
	tok, err := d.Open(context.Background(), "kit", "2026-12-13T10:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	var mu sync.Mutex
	var got []string
	cs := claude(t, srv.URL+door.Path, tok, &mcp.ClientOptions{ProgressNotificationHandler: func(_ context.Context, r *mcp.ProgressNotificationClientRequest) {
		mu.Lock()
		got = append(got, r.Params.Message)
		mu.Unlock()
	}})
	p := &mcp.CallToolParams{Name: "message", Arguments: map[string]any{"text": "how is the pump"}}
	p.SetProgressToken("p1")
	ctx, cancel := context.WithTimeout(context.Background(), within)
	defer cancel()
	if _, err := cs.CallTool(ctx, p); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond) // a notification past the steps would come with them
	mu.Lock()
	defer mu.Unlock()
	if fmt.Sprint(got) != "[lookup: pump]" {
		t.Fatalf("progress notifications %q, want the call's own step alone", got)
	}
}
