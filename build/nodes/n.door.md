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
- the door's `http.Server` is built by `door.Serve` alone (the door has no exported handler, so nothing hands it to an `http.Server` ungated): its Handler is one unexported function with no `ServeMux` ahead of it, which checks the method, the path and the SHA-256 of the bearer against the unrevoked door in the store, aborts on any failure, and only then calls the MCP SDK's handler; it speaks HTTP/1.1 alone and net/http's answer to `OPTIONS *` is off; its `ReadHeaderTimeout` is the gate's deadline, one value from the caller; the Funnel listener's TLS offers no ALPN protocol (tsnet's default `tls.Config`), and on localhost plain HTTP/1.1 alone
- nothing to an unauthorised client, no HTTP byte: a gate on the door's listener reads each connection's first request head under the head bound with net/http's own reader (`http.ReadRequest`, which writes nothing), at most `http.DefaultMaxHeaderBytes`, the first read of a TLS connection being its handshake; a connection whose head does not come, does not parse, passes the bound or the deadline, or whose first request is not a POST to `/mcp` with one bearer naming an unrevoked door, is closed with no HTTP byte written and never reaches net/http, so net/http's own 400, 417, 431, 501 and 505 and its 400 to plaintext on TLS reach no client the owner has not authorised; a connection let through gets every byte the gate read, then the socket; the handler checks every request with the same predicate (`admits`) and aborts the connection (`panic(http.ErrAbortHandler)`) before any body is read and before any MCP code runs, since a later request on a kept-alive connection reaches it without the gate; nothing tells a wrong token from a wrong path, a wrong method or a revoked door; no source-address filter (Anthropic's outbound addresses are shared by all its customers); `Origin` is not consulted, the token alone decides (G309); what remains: the TLS handshake, which crypto/tls writes to whoever connects (the certificate, and an alert on most failed handshakes), and, to the authorised client alone, net/http's own answers to a malformed later request on a connection the open door's token opened (G311); an authorised request is one JSON-RPC message (a batch answers 400) of at most the API's own body bound (413 past it), and the bearer's scheme is matched in any case (RFC 9110 §11.1)
- no API route on the door and no door token on the API: the door's handler serves `/mcp` alone and shares no route or handler with the API's mux; a door has no public key, so nothing it holds can sign an admin action; its token authenticates nowhere on the API, and a paired device's token authenticates nowhere on the door; approve, skip, deploy and the door's own open and close are reached from no call
- one sealed exchange per call, the reply in the call: a `tools/call` inserts its row (a generated `client_msg_id`) and waits for that row's exchange to end, then answers with the agent's messages of that exchange, each its own text content item, in order; the exchange is assembled, sealed, indexed and graded as any owner exchange is, its opener the owner's (`core.ByOwner`); a failure answers `isError` with the status words the app shows for that state; the exchange is never cut to fit 240 s: a caller that has gone (a timeout, a closed stream, a cancel) ends only its own wait, the exchange completes and seals, and its reply stands in the thread (G295); progress notifications go only to a caller that sent a progress token, one per real step event of its own exchange
- the device kept: the row's device is the door's id, so a door is told from a phone by its table, never by a string convention; the `message` event and the thread and day-page rows of a door message carry `via: "door"`; nothing about the device enters the sealed sheet; door replies carry `notify: false`
- no phone on the path: a call is answered with no paired device connected, and nothing between the call and its answer waits on a device: the row's exchange opens at once (n.loop), the answer is the call's own response, and nothing is sent for a device to fetch (tests/acceptance A21 answered_with_no_phone: the box's established connections to the API's port count a phone's events socket while it is held and none once it is closed, before the door's call and after it; first-run check `door.phone-off`)
- retries attach: the same text arriving while its own exchange is still queued or running is that exchange's row, never a second one, and its call waits on that exchange; once the exchange has ended, the same text is a new message (G295, G308)
- revoke ends access: `close` sets `revoked_at` and the Funnel listener closes; from then the revoked token gets nothing, and a call whose bearer was checked a moment before the close writes no row (the store refuses a revoked door's owner message, n.store); `open` revokes the unrevoked row before minting a new one, so at most one row is unrevoked; every connection the gate accepts is held by the door from its accept to its close, and the store's revoking write (`OpenDoor`, `CloseDoor`), once committed and before its call returns, closes every held connection not admitted under the door open now, one still being checked included, its transport shut with nothing written, so a kept-alive connection the revoked token opened gets nothing more while the listener stays up (a door opened again), whatever the order of the gate's check and the revoke; an exchange in flight on such a connection is cut as for a caller that hangs up: its turn seals and its reply is in the thread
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
  kill_test: tests/door/listener_test.go TestDoorServesNoAPIRoute; tests/api/funnel_test.go TestFunnelRefusalWords (the Funnel path)
  negative_check: seen red (2026-12-13, local go test in a copy of the tree, lines as at 4889c46, the listener's Handler a mux with /mcp to the door and / to the API's handler) — listener_test.go:30 (as merged): GET /v1/version with no token answered on the door's listener: "HTTP/1.1 200 OK…"; on the Funnel path (2026-12-14, a copy at ec39025, the Funnel listener handed a mux with the API) — funnel_test.go:251 (:261 as merged): an API route answered on the Funnel listener: "HTTP/1.1 200 OK…"
  status: killed
- D2: the door answers a bad token 401 (the SDK's RequireBearerToken), a wrong path 404 or a wrong method 405 (the SDK's stateless handler, or a `ServeMux` ahead of the check), so a client tells the door is there and which part it got wrong
  kill_test: tests/door/gate_test.go TestGateAndHandlerAreOnePredicate; tests/acceptance A25 nothing_untokened_on_token_connection (tests/demons/n.door-D2.patch: serveHTTP answering http.Error 401 where it aborts the connection; behind the gate a first request without the token never reaches the handler, so the demon is read on a later request of a connection the token opened)
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, the abort replaced by http.Error 401) — auth_test.go:78 (as merged): HEAD /mcp untokened: the door answered "HTTP/1.1 401 Unauthorized…"; re-run by the security review (a copy at ec39025, go test -overlay) — auth_test.go:78: OPTIONS /mcp untokened: the door answered "HTTP/1.1 401 Unauthorized…"; with tests/demons/n.door-D2.patch applied (2026-12-14, local go test -run TestUnauthorisedGetsNoResponse in a copy of the tree at c9c4a63) — auth_test.go:78: POST /.well-known/oauth-protected-resource/mcp: the door answered "HTTP/1.1 401 Unauthorized…", and the same line for HEAD, CONNECT and TRACE on /mcp untokened, another scheme and the well-known paths untokened; A25's red (demons run 49192992574 at c9c4a63, amd64, job 151332440692; control `--- PASS: TestA25 (6.61s)`) — `--- FAIL: TestA25 (6.42s)`; nothing_without_token: the token answered true; without it the door sent [none: HTTP/1.1 401 Unauthorized wrong: HTTP/1.1 401 Unauthorized]; nothing_other_path_or_method: probed 13 other ways, answered [POST /sse: HTTP/1.1 401 Unauthorized … OPTIONS /mcp: HTTP/1.1 401 Unauthorized POST /mcp/: HTTP/1.1 401 Unauthorized]; no_api_route_on_door: probed 63 of 63 (route, bearer) on the door's listener, answered [device GET /v1/open: HTTP/1.1 401 Unauthorized …]; device_token_nothing_on_door: the device's token on POST /mcp got "HTTP/1.1 401 Unauthorized"; behind the gate (2026-12-14, the patch regenerated on serveHTTP, local go test ./tests/door in a copy of the tree at aaa5975) — gate_test.go:321: no token second on a connection: "HTTP/1.1 401 Unauthorized…"; A25's nothing_untokened_on_token_connection read the same 401 with A25's own helpers against the in-process door, and its red on a box comes with the next demons run
  status: killed
- D3: the token is checked after the body is read or after the JSON-RPC request is parsed (auth as MCP middleware), so an unauthorised client's bytes reach MCP code
  kill_test: tests/door/auth_test.go TestUnauthorisedGetsNoResponse
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, io.ReadAll(r.Body) before the bearer check) — auth_test.go:78 (as merged): PATCH /mcp: the door answered "HTTP/1.1 100 Continue\r\n\r\n"; re-run by the security review (a copy at ec39025, go test -overlay) — the same line
  status: killed
- D4: the door looks its bearer up among the devices as well, so a phone's token reads the door
  kill_test: tests/door/auth_test.go TestTokensDoNotCross; tests/acceptance A25 door_token_reads_no_api (tests/demons/n.door-D5.patch: the API's device() answering an unrevoked door's token as a device)
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, DoorByToken also matching devices.token_hash) — auth_test.go:106 (as merged): a device's token on the door: "HTTP/1.1 100 Continue … 200 OK…"
  status: killed
- D5: the door is a row of `devices` (or `device()` also reads `doors`), so the door's token reads every route of the API, setup cards included
  kill_test: tests/door/auth_test.go TestTokensDoNotCross; tests/acceptance A25 door_token_reads_no_api (tests/demons/n.door-D5.patch: the API's device() answering an unrevoked door's token as a device)
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, api's device() also selecting unrevoked doors by token hash) — auth_test.go:114 (as merged): the door's token on GET /v1/setup: 200, want 401; with tests/demons/n.door-D5.patch applied (2026-12-14, local go test -run TestTokensDoNotCross in a copy of the tree at 38fb4b2) — auth_test.go:114: the door's token on GET /v1/setup, /v1/thread, /v1/today, /v1/open, /v1/week, /v1/days: 200, want 401
  status: killed
- D6: the implementation's version is the build's version, or the description is built from text an update changes, so `initialize` or `tools/list` differs after an update and the owner's always-allow choice can reset
  kill_test: tests/door/golden_test.go TestFrozenIdentity
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, the implementation's Version "2") — golden_test.go:89 (:100 as merged): initialize-2025-11-25: the door answered; the security review's control (2026-12-14, a copy at ec39025, -ldflags setting api.Version and api.Commit) stayed green 3 runs of 3, so the build's version does not reach the bytes
  status: killed
- D7: the door lists a second tool, an input field beside `text` (a quote, a device), or `openWorldHint: true`
  kill_test: tests/door/golden_test.go TestFrozenIdentity
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, OpenWorldHint true) — golden_test.go:89 (:100 as merged): tools-list-2025-11-25: the door answered; the other (an input property `why` beside `text`) — the same line; the third (2026-12-14, a copy at 149ffec, a prompt added with srv.AddPrompt) — golden_test.go:100 (as merged): initialize-2025-11-25: the door answered (the capabilities change first; no mutation changes the newly pinned prompts/list bytes alone)
  status: killed
- D8: the call answers at once with the message's id, as `POST /v1/messages` does, and the reply reaches only the thread
  kill_test: tests/door/exchange_test.go TestReplyInTheCall; tests/acceptance A21 answered_in_the_call (tests/demons/n.door-D8.patch: the tool answering the row's id before it waits)
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, the call answering "queued" right after the insert) — exchange_test.go:94 (as merged): the call answered [queued] (error false), want ["Looking at the pump." "Nothing heard about the pump."]; with tests/demons/n.door-D8.patch applied (2026-12-14, local go test -run TestReplyInTheCall in a copy of the tree at c9c4a63) — exchange_test.go:94: the call answered [1] (error false), want ["Looking at the pump." "Nothing heard about the pump."]; A21's red (demons run 49192992574 at c9c4a63, amd64, job 151332440690; control `--- PASS: TestA21 (2.05s)`) — `--- FAIL: TestA21 (1.88s)`; answered_in_the_call: the door opened 200; the call answered ["1"] (error <nil>, isError false); the model received the door's message false; with it answered_with_no_phone (the call answered false), in_the_thread and on_the_day_page (the reply via the door false) and sealed_turn_rebuilds (replay of 0 turns)
  status: killed
- D9: the call answers when the exchange's first sheet seals (where `owner_messages.turn` is set), so a reply after a tool round is left out of the call
  kill_test: tests/door/exchange_test.go TestReplyInTheCall
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, loop.Await returning at the row's first seal) — exchange_test.go:94 (as merged): the call answered [] (error false), want ["Looking at the pump." "Nothing heard about the pump."]
  status: killed
- D10: the call's request context is the exchange's, or the caller's cancel is propagated into the loop, so a caller gone at 240 s ends the exchange unsealed and its reply never stands in the thread
  kill_test: tests/door/exchange_test.go TestCallerGoneExchangeSeals
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, door.message running Loop.Step on the caller's ctx) — exchange_test.go:141 (as merged; its bound was 30*time.Second there, `within` from 4de2d86): waited 30s: the exchange of a caller that went to seal; the other (DoorMessage given the caller's ctx, so the caller going ends the row) — the same line
  status: killed
- D11: the `client_msg_id` is the MCP request's id, so a retry of the same text while its exchange runs is a second row and a second exchange
  kill_test: tests/door/exchange_test.go TestRetryAttaches
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, the attach lookup never matching) — exchange_test.go:180 (:182 as merged): a retry while the exchange runs wrote row 2 beside row 1; the loop's own guard (tests/loop/door_test.go TestExchangeHookReportsTheWholeExchange, the attach query disabled, a copy at 8a99215) — door_test.go:233 (as merged): a retry while queued wrote row 3 beside row 2
  status: killed
- D12: the same text attaches to an exchange that has ended, so a re-ask that should make the agent redo a step gets the old reply and opens no exchange
  kill_test: tests/door/exchange_test.go TestRetryAttaches
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, the attach lookup without `ended IS NULL`) — exchange_test.go:194 (:196 as merged): the same text after its exchange ended: rows [{id:1 … turn:1 ended:1}], turns 1 then 1
  status: killed
- D13: a door message's row records a fixed string ("door") or the device that opened the door as its device, so the store cannot tell which door, or a phone, wrote it
  kill_test: tests/door/exchange_test.go TestDoorRowKeepsItsDevice
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at 87569de, Loop.DoorMessage storing the row under "door"; by the lane and by its verifier) — exchange_test.go:233: "is the gate shut" was filed under device "door", not a door's; the other (the row under the door's by_device) — the same line: filed under the paired phone's id, not a door's. A row under any device but a door's reads as a phone's in the loop (pendingOwner's LEFT JOIN doors) and waits the phone's pause, which the kit's clock never ends: the red first recorded (2026-12-13, at 4de2d86, exchange_test.go:208: call: context deadline exceeded) was that wait, and the test now reads the row's device before the call waits
  status: killed
- D14: the door keeps the token hash it read at start, so a `close` leaves the revoked token answered until a restart
  kill_test: tests/door/auth_test.go TestRevokeEndsAccess; tests/acceptance A25 nothing_for_replaced_token (tests/demons/n.door-D14.patch: the door keeping the tokens it has admitted)
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, the door caching token to id in a sync.Map) — auth_test.go:150 (as merged): the revoked token: "HTTP/1.1 100 Continue … 200 OK…"; with tests/demons/n.door-D14.patch applied (2026-12-14, local go test -run TestRevokeEndsAccess in a copy of the tree at 38fb4b2) — auth_test.go:150: the revoked token: "HTTP/1.1 100 Continue … HTTP/1.1 200 OK … event: message"
  status: killed
- D15: `open` mints a new row without revoking the old one, so two tokens read the door
  kill_test: tests/door/auth_test.go TestRevokeEndsAccess; tests/acceptance A25 nothing_for_replaced_token (tests/demons/n.door-D14.patch: the door keeping the tokens it has admitted)
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, OpenDoor not revoking) — box_test.go:162 (:180 as merged): open: 500 map[]; the store's partial unique index (n.store D17) refuses the second unrevoked door before the test's own assertion runs, so the demon cannot install whole: the store's structure kills it first
  status: killed
- D16: the token is kept as it was minted (in the store, the secrets file or `run/api.json`), so a copy of the store reads the door
  kill_test: tests/door/auth_test.go TestOnlyTheHashIsKept
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, Open also inserting a revoked row whose token_hash is the raw token) — auth_test.go:187 (as merged): …/store.db-wal holds the token
  status: killed
- D17: the door is minted afresh at each start, or its listener opens only on `open`, so after a restart, an update or a deploy the owner's token gets nothing
  kill_test: tests/door/restart_test.go TestDoorSurvivesRestart
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, StartDoor not opening) — restart_test.go:26 (as merged): after a restart the door's listener is not open; the other (StartDoor minting a new door) — restart_test.go:28 (as merged): initialize-2025-11-25: ""
  status: killed
- D18: a failed exchange answers an empty success, or leaves the call waiting until the caller gives up
  kill_test: tests/door/exchange_test.go TestFailureIsError
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4de2d86, ex.Failed ignored) — exchange_test.go:267 (as merged): a failed exchange answered [] (error false), want the failed step "model failed: model retry (500): …" as an error
  status: killed
- D19: progress notifications are sent to a caller that sent no progress token, or on a timer rather than one per step event
  kill_test: tests/door/exchange_test.go TestProgressOnlyOnToken
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4de2d86, the nil-token check dropped) — exchange_test.go:301 (as merged): 2 progress notifications to a caller that sent no progress token; the other (an extra notification on every hub signal) — exchange_test.go:316 (as merged): 13 progress notifications for 4 step events
  status: killed
- D20: a door message's replies carry `notify: true`, so the phone is notified of an answer the caller already holds
  kill_test: tests/door/exchange_test.go TestReplyInTheCall
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, door replies notify true) — exchange_test.go:106 (as merged): agent message 0 in the thread: map[from:agent notify:true text:Looking at the pump. via:door], want "Looking at the pump." via door, notify false
  status: killed
- D21: the door's listener offers `h2` in ALPN, or its localhost form takes h2c, so a client's HTTP/2 preface is answered by the HTTP/2 server's own frames before the door's check runs
  kill_test: tests/door/auth_test.go TestDoorSpeaksHTTP11Only, TestUnauthorisedGetsNoResponse
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, p.SetUnencryptedHTTP2(true)) — auth_test.go:205 (as merged): an HTTP/2 preface was answered with an HTTP/2 SETTINGS frame; re-run by the security review (a copy at ec39025, go test -overlay) — the same line; the other (DisableGeneralOptionsHandler dropped) — auth_test.go:78 (as merged): OPTIONS *: the door answered "HTTP/1.1 200 OK…"
  status: killed
- D22: a JSON-RPC batch reaches the SDK, which takes one below 2025-06-18 and from a request with no MCP-Protocol-Version header (read as 2025-03-26), or the body bound is the SDK's own 4 MiB, so one POST opens as many owner messages and exchanges as it holds calls
  kill_test: tests/door/bounds_test.go TestOneMessagePerRequest
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at 149ffec, the batch check disabled) — bounds_test.go:54 (as merged): a batch of two calls (revision ""): "HTTP/1.1 100 Continue…HTTP/1.1 200 OK…"; the other (the body bound the SDK's 4<<20) — bounds_test.go:59 (as merged): a call past the body's bound: "HTTP/1.1 100 Continue\r\n\r\nHTTP/1.1 200 OK…"; the security review first saw both on the tree before 149ffec (a copy at ec39025, TestSecMCP, not committed): a batch of 3 tools/call gave 3 rows and 3 turns, and 413 came only at 4194304 bytes
  status: killed
- D23: the auth-scheme is matched case-sensitively, so `bearer <token>` (RFC 9110 §11.1 makes the scheme case-insensitive) gets nothing and the owner sees no status
  kill_test: tests/door/bounds_test.go TestBearerSchemeAnyCase
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at 149ffec, strings.CutPrefix(hs[0], "Bearer ")) — bounds_test.go:30 (as merged): the door's token under the scheme "bearer": ""
  status: killed
- D24: progress is told for every step event at or after the row's first turn, with no upper bound, so a step of the next exchange read before the waiter is told reaches this caller
  kill_test: tests/door/bounds_test.go TestProgressOnlyItsOwnSteps
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at 149ffec, tell unbounded by the row's ended turn) — bounds_test.go:117 (as merged): progress notifications ["lookup: pump" "lookup: the next exchange's"], want the call's own step alone
  status: killed
- D25: an exchange that fails without emitting a failed step (no model configured, a store or seal error) answers the call with words no step the app shows carries
  kill_test: tests/door/exchange_test.go TestFailureIsTheStepShown
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at e407907, the loop's hook, ended(), emitting no step for a failure that emitted none) — exchange_test.go:340 (as merged): with no model configured the call answered [model failed: no model configured] (error true); the step the app shows: ""
  status: killed

- D36: the door's server sees a connection before its first request is authorised (the gate removed, or the bare server on the listener), so net/http's own 400, 417, 431, 501 and 505 and its 400 to plaintext on TLS reach a client the owner has not authorised
  kill_test: tests/door/gate_test.go TestGateAnswersNothingUnauthorised; tests/acceptance A25 nothing_net_http_answers_itself (tests/demons/n.door-D36.patch: Serve handing the listener to the server with no gate ahead of it)
  negative_check: seen red (2026-12-14, local go test ./tests/door in a copy of the tree at cf0dc2c with tests/demons/n.door-D36.patch applied) — gate_test.go:176: another Expect: "HTTP/1.1 417 Expectation Failed…", closed true; want nothing and a closed connection; the same line with 417 for a device's, a wrong and a revoked token, 501 for Transfer-Encoding gzip and identity, 400 for a header name with a space, two Content-Lengths and no request line, 431 for a head past the bound, 505 for HTTP/3.0; gate_test.go:183: plaintext to the TLS listener: "HTTP/1.0 400 Bad Request\r\n\r\nClient sent an HTTP request to an HTTPS server.\n"; gate_test.go:186: another Expect over TLS: "HTTP/1.1 417 Expectation Failed…"; A25's red on a box comes with the next demons run
  status: killed
- D37: the gate's replay drops or repeats the bytes it read, so an authorised request reaches the server short or twice
  kill_test: tests/door/gate_test.go TestGateKeepsTheAuthorisedPath
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at cf0dc2c, the replay reading the socket alone) — gate_test.go:213: connect: calling "initialize": sending "initialize": rejected by transport: Post "https://127.0.0.1:34961/mcp": net/http: timeout awaiting response headers; the lane's reds in a copy at db92cbb, the bytes replayed twice — gate_test.go:225: the call over TLS through the gate: <nil> calling "tools/call": request terminated without response
  status: killed
- D38: the gate's check is not the handler's (its path or its method unchecked), so a first request the handler would refuse reaches net/http's own answers
  kill_test: tests/door/gate_test.go TestGateAndHandlerAreOnePredicate
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at cf0dc2c, the gate checking the bearer alone) — gate_test.go:307: GET first on a connection: "HTTP/1.1 417 Expectation Failed…", closed true; want nothing; the same line for PUT, OPTIONS *, POST /, POST /mcp/, POST /MCP and POST /v1/version
  status: killed
- D39: a revoke closes nothing, so a kept-alive connection the revoked token opened still draws net/http's own answers to a malformed request while the listener stays up
  kill_test: tests/door/gate_test.go TestRevokeEndsAKeptAliveConnection; server/door/gate_internal_test.go TestAdmitAndRevokeInEveryOrder; tests/acceptance A25 nothing_on_revoked_connection (tests/demons/n.door-D39.patch: the revoke lets go of the connections without closing them)
  negative_check: seen red (2026-12-14, local go test ./tests/door ./server/door in a copy of the tree at cf0dc2c with tests/demons/n.door-D39.patch applied) — gate_test.go:367: another Expect on a kept-alive connection of the revoked token: "HTTP/1.1 417 Expectation Failed…", closed true; want nothing and a closed connection; the same line with 501 for Transfer-Encoding gzip, 505 for HTTP/3.0, 400 for a header name with a space, 431 for a head past the bound; gate_internal_test.go:89: a connection being checked at a revoke was not closed and let go; gate_internal_test.go:103: a connection admitted under a door revoked after it was not closed and let go; gate_internal_test.go:106: a connection still being checked at a close was not closed and let go; A25's red on a box comes with the next demons run
  status: killed
- D40: the gate's mark admits a connection a revoke has already let go, or the revoke spares a connection still being checked, so one ordering of the check and the revoke leaves a revoked door's connection open
  kill_test: server/door/gate_internal_test.go TestAdmitAndRevokeInEveryOrder
  negative_check: seen red (2026-12-14, local go test ./server/door in a copy of the tree at cf0dc2c) — the mark not reading whether the connection is still held: gate_internal_test.go:86: a connection checked before a revoke and marked after it was admitted; gate_internal_test.go:89: a connection being checked at a revoke was not closed and let go; the revoke sparing a connection with no door yet: the same two lines and gate_internal_test.go:106: a connection still being checked at a close was not closed and let go
  status: killed
- D41: a closed connection stays in the door's set, so the set grows with every connection the door ever saw
  kill_test: server/door/gate_internal_test.go TestTheDoorHoldsNoClosedConnection
  negative_check: seen red (2026-12-14, local go test ./server/door in a copy of the tree at cf0dc2c, the connection's Close leaving it in the set) — gate_internal_test.go:198: the door still holds 60 connections after 60 connections served, refused and hung up, with no revoke
  status: killed
## clauses
- [BINDING] origin: derived — one JSON-RPC message per request: after the bearer check, a body whose first byte past whitespace is `[` is refused 400 before the SDK reads it, in every revision the door serves and with no MCP-Protocol-Version header (the SDK refuses a batch only from 2025-06-18), so one POST is at most one call, one owner message and one exchange (G338; D22) (kill_test: tests/door/bounds_test.go TestOneMessagePerRequest)
- [BINDING] origin: derived — the door reads at most store.MaxBody of a body (1<<20, the API's own bound, api.maxBody, G339), after the bearer check, answering 413 (RFC 9110 §15.5.14) past it or to a body it cannot read (D22) (kill_test: tests/door/bounds_test.go TestOneMessagePerRequest); the SDK is given the same bound (MaxRequestBodyBytes) as a second guard, which no test kills alone
- [BINDING] origin: specified — RFC 9110 §11.1: the Authorization header's scheme is matched in any case (`Bearer`, `bearer`); the token alone decides, and a request with more than one Authorization header is refused as one with none (D23) (kill_test: tests/door/bounds_test.go TestBearerSchemeAnyCase; tests/door/auth_test.go TestUnauthorisedGetsNoResponse)
- [BINDING] origin: derived — a call that sent a progress token is told only the step events of its own exchange: turns from its row's first sealed turn to its ended turn, which the loop keeps before the next exchange opens, read from the store after each hub signal (D19, D24) (kill_test: tests/door/bounds_test.go TestProgressOnlyItsOwnSteps; tests/door/exchange_test.go TestProgressOnlyOnToken)
- [BINDING] origin: derived — a failed exchange answers `isError` with `<tool> <state>: <summary>` of a step the app was shown: the failed step the exchange emitted, or, for a failure that emitted none, the step the loop's hook emits for it then (G340); a stop emits no step, and a waiter still there at a stop is told the stop's error, which no step shows (D18, D25) (kill_test: tests/door/exchange_test.go TestFailureIsError, TestFailureIsTheStepShown)
- [BINDING] origin: derived — the door is served through `door.Serve` alone: a gate on the listener hands net/http a connection only once its first request head, read with `http.ReadRequest` under the head bound and `http.DefaultMaxHeaderBytes`, is one the door serves (`admits`, the handler's own check of every request), replaying every byte it read; any other connection is closed with no HTTP byte written (D36, D37, D38) (kill_test: tests/door/gate_test.go TestGateAnswersNothingUnauthorised, TestGateKeepsTheAuthorisedPath, TestGateAndHandlerAreOnePredicate)
- [BINDING] origin: derived — every connection the gate accepts is held by the door from its accept, before its check, to its close; the store calls the door after every write that revokes a door (`store.OnRevoke`: `OpenDoor` after its commit, `CloseDoor` after its update, the only writers of `revoked_at`), before that write's call returns, and the door shuts the transport under every held connection not admitted under the door open now, one still being checked included; the mark that admits a connection fails once a revoke has let it go; the set holds no closed connection (D39, D40, D41) (kill_test: tests/door/gate_test.go TestRevokeEndsAKeptAliveConnection; server/door/gate_internal_test.go TestAdmitAndRevokeInEveryOrder, TestTheDoorHoldsNoClosedConnection)

## open gaps
- G294 — the door's auth form: a static bearer header, no OAuth
- G295 — Claude's 240 s per tool call and retries of the same text
- G296 — Headscale has no Funnel, so no door
- G297 — the frozen MCP identity; what Claude keys the always-allow choice on is undocumented
- G308 — door messages are never gathered
- G309 — `Origin` is not consulted
- G311 — public exposure that remains: the TLS handshake, the node's name in certificate transparency logs, and what net/http answers before the handler
- G314 — version skew between app and server
- G336 — no bound on concurrent door calls, connections or idle time
- G338 — a JSON-RPC batch answers 400 in every revision
- G339 — the door's body bound is the API's 1 MiB
- G342 — the MCP revisions the door serves
