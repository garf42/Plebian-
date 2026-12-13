package door

import (
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The door's frozen identity (G297): what Claude sees of Plebian in initialize, discover and
// tools/list. Every byte of it is written here, none of it taken from the build (its version,
// its commit) or left to the SDK's defaults, so no update, restart or deploy changes what the
// owner's always-allow choice was made on; tests/door/golden_test.go pins the bytes.

// identity is the server's name and version: "1", never the build's.
var identity = mcp.Implementation{Name: "plebian", Version: "1"}

// capabilities are the door's, all of them: one fixed tool list, which never changes, so it
// sends no list-changed notification; no logging, prompts or resources.
var capabilities = mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}}

// versions are the protocol revisions the door serves: the ones the pinned SDK serves
// (go-sdk v1.8.0), named here so an SDK that serves another changes nothing Claude sees.
var versions = []string{"2026-07-28", "2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// description is the tool's description: bullets of fact, to the calling model.
const description = `- Plebian is the owner's memory: what the owner said, what the owner heard, what the owner was texted, and what the owner remembers.
- Anything about those goes here, as a message to Plebian's agent; the agent's reply comes back in this call.
- The message says what the caller is working on.`

func no() *bool { b := false; return &b }

// tool is the door's one tool: message, with input {"text": string} and nothing else.
var tool = mcp.Tool{
	Name:        "message",
	Description: description,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string","description":"The message to Plebian's agent."}},"required":["text"],"additionalProperties":false}`),
	Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: no(), OpenWorldHint: no()},
}
