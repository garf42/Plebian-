# Constitution — Plebian
<!-- cap: 200 -->

Read by every agent, every task. Editable, not appendable: to add a line, remove one.
Specs: `docs/agent.md`, `docs/plebian.md`, `docs/tracer-paper-memory.md` (TP-xx). A node names the sections it needs.

## Intent predicate
[BINDING] origin: specified
Plebian is done when every scenario A01–A10, A13 and A15–A28 in `tests/acceptance/manifest.json` passes in CI against release artifacts built from the commit under test (server for linux/arm64 and linux/amd64; the APK on an Android emulator), driving the system only through its outside surfaces — the Omi simulator behind the app's device-transport seam, the app's UI, the server's API, the door's MCP endpoint (a fixture MCP client in Claude's place), and fixture model, texts and web servers (the web server serves the sweep's reads and logs every request it gets) — and Tracer Paper tests TP-T1…TP-T17 pass.
- non-vacuity: the manifest lists exactly A01–A10, A13 and A15–A28 (A11, A12 and A14 are retired; an id is never reused); every scenario asserts at least one positive existence (a sealed turn, a heard row, a rendered element, a request a fixture received) before any prohibition, and a scenario whose positive assertions also hold on an empty store fails; the server's version endpoint reports the commit under test.
- A01 install leaves nothing outside its root but its accounts and their linger flags and installs no system package; uninstall removes them; a pre-existing canary service, directory and port are untouched.
- A02 pairing registers one device key; an unpaired client reads nothing.
- A03 an owner message gets a reply on Today and on the day page; every sealed turn rebuilds byte-exact.
- A04 a failed step becomes a redline; its word-for-word repeat is held once; a success of the same step closes the loop.
- A05 simulated Omi audio of two voices lands as heard rows with speaker labels; the ribbon fills live; a double-tap writes a tap and sends the 100 ms buzz.
- A06 audio recorded out of range syncs late and out of order and lands at its true wall time; a double-tap out of range writes no tap.
- A07 a voice heard in a second stretch with no name opens one question; the owner's own-words answer names it; later stretches carry the name.
- A08 overheard words with a draft waiting run nothing; an overheard request to the agent changes nothing; a landed text asking for a fetch reaches nothing past the box.
- A09 a heard fact asked by text is answered with who said it and when.
- A10 a text lands as a heard row; the owner's own sent text does not; a question through the door is answered from the landed text with who sent it and when.
- A13 after the owner asks for the day's entry on two nights, the clock opens the third and opened none before; entry lines stay held until the owner retraces them; pages cut at 4 am.
- A15 A03 and A04 pass on both wire formats; when the primary provider fails past the retry window, the fallback takes the turn; each model keeps its own budget.
- A16 after kill -9 mid-turn every sealed turn is intact and an interrupted change-making call is reported, not re-run; a feed silent past its longest quiet opens a question.
- A17 a backup restored to a fresh root replays a page byte-identical.
- A18 A05 passes with audio and originals in an S3-compatible bucket.
- A19 with the provisioned key, one real exchange with a tool call completes on the owner's provider.
- A20 an approved update builds, replays every page since the last deploy, deploys, and rolls back on a failed start.
- A21 a message through the door is answered in the same call; the exchange is a sealed turn that rebuilds byte-exact and shows in the thread and on the day page; its row keeps the door as its device; it is answered with no phone connected.
- A22 a heard fact asked through the door is answered with who said it and when; a second ask that makes the agent redo a step with other arguments charges the first call as failed.
- A23 an unnamed voice's question answered through the door names the voice from then on.
- A24 the day's entry asked for through the door on two nights: the clock opens the third; a held entry line retraced through the door is settled; the usual gap fitted from the phone's messages is unmoved by the door's.
- A25 the door answers nothing without the token, on any other path or method, or after revoke; no route of the app's API answers on the door's listener; the door's token reads nothing on the API and a device token nothing on the door; opening and closing need a device-key signature; after a restart, an update and a deploy the same token is answered and `initialize` and `tools/list` are byte-identical.
- A26 every request to the model in an owner-opened, door-opened, landing-opened and clock-opened exchange other than the sweep's carries exactly the owner band; the sweep's carries that band with `search` and `fetch`; a sandboxed `run` reaches no address; setup lists no mail, calendar, search or browser card; the install holds no browser and fetched none.
- A27 (emulator) with no route from the OS to the box, the app joins the tailnet by itself, pairs, sends a message and gets the reply, and simulated Omi audio lands as it is heard.
- A28 a box at v0.1.3 holding landed mail, calendar and text rows, waiting drafts of pulled tools, a browser-opened turn and a paired device updates in place: the device's token still reads, every sealed turn rebuilds byte-exact, a cue lights a landed mail row, the pulled drafts are released and not run, the replay gate shows the changed requests as a difference that waits for the owner's signature, and a failed start rolls back to v0.1.3 with the store intact.

## Source contracts

### src.owner
- grain: one owner message, typed or voice-typed on a paired device or relayed by Claude through the door (src.door); one admin action signed by a paired device's key (the door's open and close among them)
- keys: (device_id, client_msg_id) unique; the device is a paired phone or a door, told apart by its table
- cardinality: one owner; one or more paired devices; at most one unrevoked door
- cadence: event stream, bursts separated by pauses; what is fitted to how and when the owner writes reads the phone's messages only (G300)
- late/null: messages queued offline arrive late, in order; empty messages never sent
- units/tz: device local time plus server UTC; days cut at 4 am in the owner's time zone
- access: local: the phone reaches the box as its own tailnet node (the app's embedded Tailscale library, userspace, no VPN slot, only Plebian's traffic), at home and away, with the Tailscale app off; joined once by an interactive login; key expiry turned off for the phone at first connection
- unknowns: G300, G301, G303, G307

### src.omi
- grain: one BLE notification (2-byte packet number, 1-byte index, codec payload); one button event (1 single, 2 double, 3 long, 4 press, 5 release); one stored offline file (index, timestamp, size)
- keys: packet number (u16, wraps) + index; file index per device; device serial
- cardinality: one Omi per owner; at most one phone connection
- cadence: stream while connected; offline files sync on reconnect
- late/null: offline audio arrives late, stamped by the device clock (set at connect); taps notify only while connected
- units/tz: codec 20 = Opus 16 kHz mono (default); 0/1 PCM16 16/8 kHz; 10/11 mu-law; little-endian; haptic write 1/2/3 = 100/300/500 ms
- access: local: the build drives the Omi simulator; the owner pairs the real Omi at first run (PL-08)
- unknowns: G003, G004

### src.models
- grain: one streamed request/response, with tool calls
- keys: provider request id
- cardinality: ordered provider list; one budget state per model
- cadence: on demand
- late/null: 429/5xx with Retry-After; streams can break mid-response
- units/tz: tokens by each provider's count; usage fields per response
- access: **blocked**: one provider API key as repo secret PLEBIAN_LIVE_KEY (+ PLEBIAN_LIVE_BASE_URL if not Anthropic) for A19; everything else runs on the fixture provider
- unknowns: none

### src.texts
- grain: one Google Messages event (SMS, MMS or RCS) via the linked-device protocol
- keys: message id within conversation id
- cardinality: one phone; many conversations
- cadence: long-poll stream while the phone is online
- late/null: phone offline → nothing; backfill on reconnect; a link whose pairing Google ends re-pairs from the saved cookies with the emoji tap, and a stream that drops with the pairing kept is tried again; dead cookies are one status and one notification; the owner's own sent texts never land
- units/tz: microsecond UTC timestamps
- access: local, read only: the build uses a fixture at the texts library's interface; at first run the owner pastes the cookies of a Google sign-in made in a browser elsewhere and taps the emoji; texts landing from the real phone is a first-run check
- unknowns: G006, G304

### src.web
- grain: one HTTP response to the weekly sweep's `fetch` or `search`
- keys: URL + fetch time
- cardinality: unbounded public hosts; a loopback, link-local, private or tailnet address is refused after resolution
- cadence: within the weekly sweep only; no owner exchange reads the web
- late/null: errors, bot walls
- units/tz: n/a
- access: local: the build uses a fixture web server with a request log
- unknowns: G013

### src.door
- grain: one HTTPS POST to `/mcp` from Claude's custom connector (MCP streamable HTTP, stateless): `initialize`, `tools/list`, or a `tools/call` of the one tool `message` with `{"text"}`, answered in the same call with the agent's reply
- keys: the door's id, found by its bearer token's SHA-256; one `owner_messages` row per call with a generated `client_msg_id`; the same text while its exchange is queued or running is the same row
- cardinality: one owner's Claude account; one static request header `Authorization: Bearer <token>`; at most one unrevoked door
- cadence: on demand; calls queue in arrival order; Claude ends its wait 240 s into a tool call (claude.ai and Desktop); Claude keeps an account's `tools/list` for up to about six hours
- late/null: a call past 240 s is abandoned by the caller, its exchange still seals and its reply stands in the thread; a retry carries the same text; a request without the token gets no HTTP response
- units/tz: server UTC
- access: verified: Claude's connectors call from Anthropic's cloud (outbound IPv4 shared by all its customers), only to public HTTPS on port 443 at a globally routable IPv4 address, with a static bearer header on every plan; the build drives the door with a fixture MCP client on localhost; first-run checks: reachable on 443 from the public internet, connected from Claude, used from Duet without being asked, the always-allow choice surviving an update
- unknowns: G294, G295, G297, G309, G311

### src.host
- grain: one Linux host (Pi 5 arm64, or a cloud VM amd64/arm64) with systemd; data directory on any mounted drive; optional S3-compatible bucket; one tailnet node through the embedded Tailscale library at the pinned version, serving the API on its tailnet address and localhost and the door on Funnel's public 443
- keys: hostname; the node's first certificate domain (the door's URL)
- cardinality: one Plebian per host, beside other software it must not touch
- cadence: n/a
- late/null: power loss; disk full; a node key past its expiry stops the node until it logs in again; a tailnet without HTTPS or the funnel node attribute refuses Funnel, the reason a status; Headscale has no Funnel and so no door (G296); a Funnel-only listener gets no background certificate renewal at the pinned version (G302)
- units/tz: bytes; owner time zone set at install
- access: local (CI runners during the build, tailnet off, the door on localhost; the owner's Pi at first run, key expiry turned off for the box at first connection)
- unknowns: G007, G296, G302, G303, G311, G312

### src.github
- grain: commits, CI runs, releases with artifacts, issues
- keys: commit sha; run id; tag
- cardinality: one repository
- cadence: on push
- late/null: CI queue delays
- units/tz: UTC
- access: granted (push from the build session); release signing key: G008
- unknowns: G008

## Tie-break order
[BINDING] origin: specified
Walk in order. First rule that discriminates wins. No ties.
1. The intent predicate and every [BINDING] guarantee win — never violate them.
2. Structure over behavior: the option that makes a violation impossible beats one that instructs against it or detects it.
3. Does it need to exist? Build nothing no scenario, test or guarantee needs; name what was skipped in the ledger.
4. Reuse before writing, in this order: an existing node's output, the Omi app's device code, the standard library or platform, an already-chosen dependency.
5. Prefer the reversible option.
6. Derive, never pick: every number comes from a spec, a protocol, a cited result or the store's own fitted history; a value you had to pick is a gap.
7. Explicit over inferred; never silently change grain.
8. Fewest moving parts: a new process, language or service only when it serves two or more roles.

## Escalation rule
[BINDING] origin: specified
If the tie-break order does not resolve a decision, do not ask the human.
Take the most reversible option, append a gap to `build/gaps.md`, and continue.

## Operating loop
[BINDING] origin: specified
1. Packet: constitution + own node + neighbours' assume/guarantee only + seams, prefabs and gaps naming the node + the doc sections the node names. Nothing else.
2. Predict (flagged nodes only): commit the expected output for the fixture before implementing.
3. Implement in a context that cannot read the prediction.
4. Diff prediction against output.
5. Surprise → tie-break order → else gap + reversible branch. Re-derived an existing clause? Log `rediscovered: <clause-id>`.
6. Write back a tightened clause with a kill test (`python build/scripts/ledger.py build/ledger.jsonl …`).
7. Negative-check every kill test: install the demon, watch the test go red, record it.
8. Drive outbound seams; a node isn't done until they run. Update `build/seams.jsonl` status.
9. Report only the surprise upward.
- Phase 0 is the walking skeleton: one row end to end through every node, however crude — a liveness check, never acceptance.
- `can-i-build`: a node opens only when its inbound seams are not `regressed`.
- CI is the build machine: anything the session can't run locally (arm64, Flutter, emulator, firmware) runs in CI; read results with `gh`.
- At each phase boundary run `python build/scripts/check.py build/ --phase N` and the audit subagent; fix before continuing.
- Commit at every green seam. Never commit a secret.
