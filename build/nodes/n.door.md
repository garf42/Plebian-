# node: n.door

spec: AG-10 (the door: auth, listener, MCP, the exchange, whose words, fitted from the phone only); AG-01 (inbounds: a door message opens its exchange at once); AG-05 (the door's surface, device-key only, ingress); AG-07 (door replies raise no notification); PL-10 (Claude and the door); constitution src.door, src.owner, src.host

## assume
[BINDING] origin: specified
- in: src.door — HTTPS POSTs to `/mcp` from Claude's custom connector carrying one static header `Authorization: Bearer <token>`: `initialize`, `tools/list`, `tools/call` of `message`; the caller ends its wait 240 s into a tool call and may send the same text again
- in: n.api — a listener for the door's handler alone: Funnel's public 443 on the API's tsnet (`ListenFunnel("tcp", ":443", FunnelOnly())`) while an unrevoked door exists, a free localhost port with plain HTTP when the tailnet is off; the door's open and close, each verified against a paired device's key before it reaches the door; the URL `https://<the node's first certificate domain>/mcp`
- in: n.loop — the exchange hook: an owner message whose device is the door's id opens its exchange at once and alone, queued in arrival order behind whatever the loop is doing; the hook reports, for that row, the exchange it opened, the agent's messages of that exchange in order, and its end: done, or the failure the app shows (the model down past the retry window, refused past the ceiling)
- in: n.store — the table `doors(id, token_hash UNIQUE, made_at, by_device, revoked_at)`, rows never deleted; `owner_messages` with its device and `client_msg_id`, unique per device

## guarantee
[BINDING] origin: specified
- out: answers to `initialize`, `tools/list` and `tools/call` on `/mcp`; one `owner_messages` row per call, its device the door's id; the door's status and URL for the setup card, never its token
- one tool with the frozen identity (G297): implementation `{"name": "plebian", "version": "1"}`, never the build's version; one tool, `message`; input `{"text": string}` and nothing else; annotations `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false`; a frozen description stating, as bullets of fact to the calling model, that Plebian holds what the owner said, heard, was texted and remembers, that anything about those goes here, and that the message says what the caller is working on; the bytes of `initialize` and `tools/list` are pinned by a golden and are the same before and after an update, a restart and a deploy
- the door's `http.Server` Handler is one function, with no `ServeMux` ahead of it: it checks the method, the path and the SHA-256 of the bearer against the unrevoked door in the store, aborts on any failure, and only then calls the MCP SDK's handler; the listener's TLS offers no ALPN protocol (tsnet's Funnel listener's default `tls.Config`), so the door speaks HTTP/1.1 alone, and on localhost plain HTTP/1.1 alone
- nothing to an unauthorised client: a request with no token, a token whose SHA-256 is no unrevoked door's, any path but `/mcp`, or any method but POST gets no HTTP response at all: the handler aborts the connection (`panic(http.ErrAbortHandler)`) before any body is read and before any MCP code runs; nothing tells a wrong token from a wrong path, a wrong method or a revoked door; no source-address filter (Anthropic's outbound addresses are shared by all its customers); `Origin` is not consulted, the token alone decides (G309); what `net/http` answers before any handler runs (400 to a request line or header it cannot parse, 431 to headers past its limit, 505 to an HTTP version it does not take) and the TLS handshake are the exposure that remains (G311)
- no API route on the door and no door token on the API: the door's handler serves `/mcp` alone and shares no route or handler with the API's mux; a door has no public key, so nothing it holds can sign an admin action; its token authenticates nowhere on the API, and a paired device's token authenticates nowhere on the door; approve, skip, deploy and the door's own open and close are reached from no call
- one sealed exchange per call, the reply in the call: a `tools/call` inserts its row (a generated `client_msg_id`) and waits for that row's exchange to end, then answers with the agent's messages of that exchange, each its own text content item, in order; the exchange is assembled, sealed, indexed and graded as any owner exchange is, its opener the owner's (`core.ByOwner`); a failure answers `isError` with the status words the app shows for that state; the exchange is never cut to fit 240 s: a caller that has gone (a timeout, a closed stream, a cancel) ends only its own wait, the exchange completes and seals, and its reply stands in the thread (G295); progress notifications go only to a caller that sent a progress token, one per real step event
- the device kept: the row's device is the door's id, so a door is told from a phone by its table, never by a string convention; the `message` event and the thread and day-page rows of a door message carry `via: "door"`; nothing about the device enters the sealed sheet; door replies carry `notify: false`
- retries attach: the same text arriving while its own exchange is still queued or running is that exchange's row, never a second one, and its call waits on that exchange; once the exchange has ended, the same text is a new message (G295, G308)
- revoke ends access: `close` sets `revoked_at` and the Funnel listener closes; from then the revoked token gets nothing; `open` revokes the unrevoked row before minting a new one, so at most one row is unrevoked
- the token: 32 bytes from `crypto/rand`, URL-safe base64, returned once in the `open` answer; only its SHA-256 is kept, in the store alone
- identity and token survive restart, update and deploy: each request's bearer is hashed and looked up among the unrevoked doors in the store, never against a hash held from start; the listener opens at start when an unrevoked door exists; and the golden bytes hold; nothing on the box expires the authorisation

## oracle
type: derivable
risk: semantic
fixtures: `tests/door/` (a fixture MCP client in Claude's place over streamable HTTP; raw HTTP clients with no token, a wrong token, a revoked token, a device's token, other paths and methods; the golden bytes of `initialize` and `tools/list`; the fixture model scripting multi-round exchanges and failures); scenarios A21, A22, A23, A24, A25

## metamorphic relations
[BINDING] origin: specified
- MR-1: restart the server, update it or deploy a candidate between two `initialize` and `tools/list` pairs ⇒ byte-identical answers
- MR-2: change any one of token, path or method of an authorised request, or revoke the door ⇒ the same observable: no HTTP response
- MR-3: send the same text a second time while its exchange is queued or running ⇒ one `owner_messages` row, one exchange, both calls answered with the same messages
- MR-4: send a text through the door and the same text alone from the phone, each on its own copy of a store ⇒ sealed sheets identical but for the part's sent time and `client_msg_id`

## demons
- D1: the Funnel listener serves the API's mux, or the door's handler falls through to it, so `/v1/version` or `/v1/setup` answers on the public internet
  kill_test: tests/door/listener_test.go TestDoorServesNoAPIRoute
  negative_check: pending
  status: open
- D2: the door answers a bad token 401 (the SDK's RequireBearerToken), a wrong path 404 or a wrong method 405 (the SDK's stateless handler, or a `ServeMux` ahead of the check), so a client tells the door is there and which part it got wrong
  kill_test: tests/door/auth_test.go TestUnauthorisedGetsNoResponse
  negative_check: pending
  status: open
- D3: the token is checked after the body is read or after the JSON-RPC request is parsed (auth as MCP middleware), so an unauthorised client's bytes reach MCP code
  kill_test: tests/door/auth_test.go TestUnauthorisedGetsNoResponse
  negative_check: pending
  status: open
- D4: the door looks its bearer up among the devices as well, so a phone's token reads the door
  kill_test: tests/door/auth_test.go TestTokensDoNotCross
  negative_check: pending
  status: open
- D5: the door is a row of `devices` (or `device()` also reads `doors`), so the door's token reads every route of the API, setup cards included
  kill_test: tests/door/auth_test.go TestTokensDoNotCross
  negative_check: pending
  status: open
- D6: the implementation's version is the build's version, or the description is built from text an update changes, so `initialize` or `tools/list` differs after an update and the owner's always-allow choice can reset
  kill_test: tests/door/golden_test.go TestFrozenIdentity
  negative_check: pending
  status: open
- D7: the door lists a second tool, an input field beside `text` (a quote, a device), or `openWorldHint: true`
  kill_test: tests/door/golden_test.go TestFrozenIdentity
  negative_check: pending
  status: open
- D8: the call answers at once with the message's id, as `POST /v1/messages` does, and the reply reaches only the thread
  kill_test: tests/door/exchange_test.go TestReplyInTheCall
  negative_check: pending
  status: open
- D9: the call answers when the exchange's first sheet seals (where `owner_messages.turn` is set), so a reply after a tool round is left out of the call
  kill_test: tests/door/exchange_test.go TestReplyInTheCall
  negative_check: pending
  status: open
- D10: the call's request context is the exchange's, or the caller's cancel is propagated into the loop, so a caller gone at 240 s ends the exchange unsealed and its reply never stands in the thread
  kill_test: tests/door/exchange_test.go TestCallerGoneExchangeSeals
  negative_check: pending
  status: open
- D11: the `client_msg_id` is the MCP request's id, so a retry of the same text while its exchange runs is a second row and a second exchange
  kill_test: tests/door/exchange_test.go TestRetryAttaches
  negative_check: pending
  status: open
- D12: the same text attaches to an exchange that has ended, so a re-ask that should make the agent redo a step gets the old reply and opens no exchange
  kill_test: tests/door/exchange_test.go TestRetryAttaches
  negative_check: pending
  status: open
- D13: a door message's row records a fixed string ("door") or the device that opened the door as its device, so the store cannot tell which door, or a phone, wrote it
  kill_test: tests/door/exchange_test.go TestDoorRowKeepsItsDevice
  negative_check: pending
  status: open
- D14: the door keeps the token hash it read at start, so a `close` leaves the revoked token answered until a restart
  kill_test: tests/door/auth_test.go TestRevokeEndsAccess
  negative_check: pending
  status: open
- D15: `open` mints a new row without revoking the old one, so two tokens read the door
  kill_test: tests/door/auth_test.go TestRevokeEndsAccess
  negative_check: pending
  status: open
- D16: the token is kept as it was minted (in the store, the secrets file or `run/api.json`), so a copy of the store reads the door
  kill_test: tests/door/auth_test.go TestOnlyTheHashIsKept
  negative_check: pending
  status: open
- D17: the door is minted afresh at each start, or its listener opens only on `open`, so after a restart, an update or a deploy the owner's token gets nothing
  kill_test: tests/door/restart_test.go TestDoorSurvivesRestart
  negative_check: pending
  status: open
- D18: a failed exchange answers an empty success, or leaves the call waiting until the caller gives up
  kill_test: tests/door/exchange_test.go TestFailureIsError
  negative_check: pending
  status: open
- D19: progress notifications are sent to a caller that sent no progress token, or on a timer rather than one per step event
  kill_test: tests/door/exchange_test.go TestProgressOnlyOnToken
  negative_check: pending
  status: open
- D20: a door message's replies carry `notify: true`, so the phone is notified of an answer the caller already holds
  kill_test: tests/door/exchange_test.go TestReplyInTheCall
  negative_check: pending
  status: open
- D21: the door's listener offers `h2` in ALPN, or its localhost form takes h2c, so a client's HTTP/2 preface is answered by the HTTP/2 server's own frames before the door's check runs
  kill_test: tests/door/auth_test.go TestDoorSpeaksHTTP11Only
  negative_check: pending
  status: open

## open gaps
- G294 — the door's auth form: a static bearer header, no OAuth
- G295 — Claude's 240 s per tool call and retries of the same text
- G296 — Headscale has no Funnel, so no door
- G297 — the frozen MCP identity; what Claude keys the always-allow choice on is undocumented
- G308 — door messages are never gathered
- G309 — `Origin` is not consulted
- G311 — public exposure that remains: the TLS handshake and the node's name in certificate transparency logs
- G314 — version skew between app and server
