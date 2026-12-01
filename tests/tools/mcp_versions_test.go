package tools_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"plebian/server/tools"
)

// versioned is an owner's MCP server that speaks only protocol v, recording each request
// as "<method> <MCP-Protocol-Version>". A server of the handshake era (2025-11-25 and
// before) answers a request that precedes initialize as the TypeScript SDK's streamable
// HTTP server does (webStandardStreamableHttp.ts validateSession, v1.25.2, the SDK
// Playwright MCP 0.0.86 runs on): 400, JSON-RPC -32000 "Bad Request: Server not
// initialized". That is what such a server gives server/discover.
func versioned(t *testing.T, v string) (*httptest.Server, func() []string) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "owner", Version: "1"}, &mcp.ServerOptions{SupportedProtocolVersions: []string{v}})
	closed := false
	srv.AddTool(&mcp.Tool{Name: "peek", Description: "peek things", InputSchema: json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`),
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed}},
		func(ctx context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "peek answered"}}}, nil
		})
	// 2026-07-28's streamable HTTP has no sessions: such a server serves each request alone.
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{Stateless: v >= "2026-07-28"})
	var mu sync.Mutex
	var seen []string
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		var m struct {
			Method string `json:"method"`
		}
		json.Unmarshal(body, &m)
		mu.Lock()
		seen = append(seen, m.Method+" "+r.Header.Get("MCP-Protocol-Version"))
		mu.Unlock()
		if v < "2026-07-28" && r.Method == http.MethodPost && m.Method != "initialize" && r.Header.Get("Mcp-Session-Id") == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"jsonrpc":"2.0","error":{"code":-32000,"message":"Bad Request: Server not initialized"},"id":null}`)
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(hs.Close)
	return hs, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), seen...) }
}

// L0006 (n.tools): the MCP client works with a server that negotiates 2025-11-25 (the
// initialize handshake) as well as one that speaks 2026-07-28 (no handshake; every
// request carries its version): each server's tool is in the band, answers a call, and
// the call goes out at that server's version.
func TestMCPProtocolVersions(t *testing.T) {
	for _, v := range []string{"2025-11-25", "2026-07-28"} {
		t.Run(v, func(t *testing.T) {
			hs, seen := versioned(t, v)
			u, _ := library(t, tools.Server{Name: "own", URL: hs.URL})
			u.Refresh(bg)
			if !strings.Contains(u.Def().Description, "- own.peek (MCP): peek things") {
				t.Fatalf("a server speaking %s: its tool is not in the band; requests %q", v, seen())
			}
			r, _ := u.Run(bg, json.RawMessage(`{"name":"own.peek","input":{"q":"x"}}`))
			if string(r.Reading) != "peek answered" || r.Exit != 0 {
				t.Fatalf("a server speaking %s: reading %q exit %d; requests %q", v, r.Reading, r.Exit, seen())
			}
			var calls, inits int
			for _, s := range seen() {
				method, version, _ := strings.Cut(s, " ")
				switch method {
				case "tools/call":
					calls++
					if version != v {
						t.Fatalf("a server speaking %s was called at %q; requests %q", v, version, seen())
					}
				case "initialize":
					inits++
				}
			}
			if calls != 1 || (v >= "2026-07-28") != (inits == 0) {
				t.Fatalf("a server speaking %s: %d calls, %d handshakes; requests %q", v, calls, inits, seen())
			}
		})
	}
}
