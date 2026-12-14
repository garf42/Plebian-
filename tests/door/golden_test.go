package door_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plebian/tests/fixtures/model"
)

var update = flag.Bool("update", false, "write the golden answers of the door's identity")

// identityRequests are what a client asks of the door's identity, in every protocol revision
// the door serves: initialize in the revisions that have it, server/discover in the one that
// replaces it, and tools/list in every revision and with no revision header (which the SDK
// reads as 2025-03-26).
var identityRequests = []struct{ name, version, body string }{
	{"initialize-2025-11-25", "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"claude","version":"1"}}}`},
	{"initialize-2025-06-18", "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"claude","version":"1"}}}`},
	{"initialize-2025-03-26", "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"claude","version":"1"}}}`},
	{"initialize-2024-11-05", "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"claude","version":"1"}}}`},
	{"tools-list-2025-11-25", "2025-11-25", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`},
	{"tools-list-2025-06-18", "2025-06-18", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`},
	{"tools-list-2025-03-26", "2025-03-26", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`},
	{"tools-list-2024-11-05", "2024-11-05", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`},
	{"tools-list-unversioned", "", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`},
	// What the SDK answers beside the door's one capability, pinned so no SDK update changes
	// it unseen.
	{"ping-2025-11-25", "2025-11-25", `{"jsonrpc":"2.0","id":3,"method":"ping"}`},
	{"prompts-list-2025-11-25", "2025-11-25", `{"jsonrpc":"2.0","id":3,"method":"prompts/list"}`},
	{"resources-list-2025-11-25", "2025-11-25", `{"jsonrpc":"2.0","id":3,"method":"resources/list"}`},
	{"resources-templates-list-2025-11-25", "2025-11-25", `{"jsonrpc":"2.0","id":3,"method":"resources/templates/list"}`},
	{"logging-setlevel-2025-11-25", "2025-11-25", `{"jsonrpc":"2.0","id":3,"method":"logging/setLevel","params":{"level":"info"}}`},
	{"discover-2026-07-28", "2026-07-28", `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"claude","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}}}}`},
	{"tools-list-2026-07-28", "2026-07-28", `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"claude","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}}}}`},
}

// identity asks the door at u each identity request with token and returns each answer's
// JSON-RPC message bytes, by name.
func identity(t *testing.T, u, token string) map[string][]byte {
	t.Helper()
	pu, _ := url.Parse(u)
	out := map[string][]byte{}
	for _, r := range identityRequests {
		hs := []string{"Authorization: Bearer " + token}
		if r.version != "" {
			hs = append(hs, "MCP-Protocol-Version: "+r.version)
		}
		if r.version >= "2026-07-28" {
			var m struct{ Method string }
			json.Unmarshal([]byte(r.body), &m)
			hs = append(hs, "Mcp-Method: "+m.Method)
		}
		b := raw(t, u, post(pu.Host, "POST", pu.Path, hs, r.body))
		if !bytes.Contains(b, []byte("Content-Type: text/event-stream\r\n")) {
			t.Fatalf("%s: %q", r.name, b)
		}
		var data [][]byte
		sc := bufio.NewScanner(bytes.NewReader(b))
		for sc.Scan() {
			if d, ok := bytes.CutPrefix(sc.Bytes(), []byte("data: ")); ok {
				data = append(data, append([]byte{}, d...))
			}
		}
		if len(data) != 1 {
			t.Fatalf("%s: %d messages in %q", r.name, len(data), b)
		}
		out[r.name] = data[0]
	}
	return out
}

// n.door D6, D7, G297: the bytes of initialize, discover and tools/list are the frozen identity
// the golden files hold, whatever the build: the name plebian, the version 1, one tool message
// taking {"text": string} alone, no hint that it is read-only, destructive or open-world.
func TestFrozenIdentity(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	u, tok := b.open()
	got := identity(t, u, tok)
	for _, r := range identityRequests {
		path := filepath.Join("testdata", r.name+".json")
		if *update {
			if err := os.WriteFile(path, append(got[r.name], '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got[r.name], bytes.TrimSuffix(want, []byte("\n"))) {
			t.Fatalf("%s: the door answered\n%s\nthe frozen identity is\n%s", r.name, got[r.name], want)
		}
	}
	// What the golden holds, read: the identity itself, so a golden rewritten wrongly is caught too.
	for _, r := range identityRequests {
		var m struct {
			Result struct {
				ServerInfo *struct{ Name, Version string } `json:"serverInfo"`
				Meta       map[string]json.RawMessage      `json:"_meta"`
				Tools      []struct {
					Name        string
					InputSchema struct {
						Properties           map[string]any
						Required             []string
						AdditionalProperties *bool
					}
					Annotations map[string]any
				}
			}
		}
		if err := json.Unmarshal(got[r.name], &m); err != nil {
			t.Fatal(err)
		}
		if si := m.Result.ServerInfo; si != nil && (si.Name != "plebian" || si.Version != "1") {
			t.Fatalf("%s: serverInfo %+v", r.name, *si)
		}
		if strings.HasPrefix(r.name, "initialize") && m.Result.ServerInfo == nil {
			t.Fatalf("%s: no serverInfo", r.name)
		}
		if !strings.HasPrefix(r.name, "tools-list") {
			continue
		}
		if len(m.Result.Tools) != 1 || m.Result.Tools[0].Name != "message" {
			t.Fatalf("%s: tools %+v, want message alone", r.name, m.Result.Tools)
		}
		tl := m.Result.Tools[0]
		var props []string
		for k := range tl.InputSchema.Properties {
			props = append(props, k)
		}
		if !slices.Equal(props, []string{"text"}) || !slices.Equal(tl.InputSchema.Required, []string{"text"}) || tl.InputSchema.AdditionalProperties == nil || *tl.InputSchema.AdditionalProperties {
			t.Fatalf("%s: input %+v, want {text} and nothing else", r.name, tl.InputSchema)
		}
		for _, h := range []string{"readOnlyHint", "destructiveHint", "openWorldHint"} {
			if tl.Annotations[h] != false {
				t.Fatalf("%s: %s %v, want false", r.name, h, tl.Annotations[h])
			}
		}
	}
}
