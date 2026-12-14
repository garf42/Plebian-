# Server API v1

The app's only surface on the server. JSON over HTTP; one WebSocket for events, one for live audio.

## Listener

- Tailnet address (tsnet) and `127.0.0.1:<free port>`; nothing else.
- The port in use: `<root>/run/api.json` → `{"addr": "127.0.0.1:PORT", "tailnet": "host.tailnet.ts.net:PORT" | "", "door": "<door url>" | ""}`; `door` while the door's listener is up.
- The door (n.door): a listener of its own, serving only the door's MCP handler, never an API route; up while an unrevoked door exists, from start and from `open`, down on `close`. HTTP/1.1 only.
  - Tailnet off: `http://127.0.0.1:<free port>/mcp`, plain HTTP/1.1.
  - Tailnet on: once the box's tsnet node is up, `ListenFunnel("tcp", ":443", FunnelOnly())` on it (Funnel's public 443; no tailnet peer reaches it; TLS ends in the server with the certificate tsnet gets from Let's Encrypt); URL `https://<the node's first certificate domain>/mcp`. The tailnet's `:80` and localhost serve the API alone.
  - A node that cannot have it: the door card's status (below), read from the node's status by the checks tsnet's `ListenFunnel` runs; the server keeps serving. A refused door is tried again when control changes the node (the IPN bus's `SelfChange`), on `open`, and at the night's page cut.
  - Certificate: asked for when the listener opens and at each night's page cut (4 am), renewed in that call once a third of its lifetime is left; a failure is the card's `certificate failed` and one question code raises, cleared when a renewal passes.
  - Tailnet keys: the box's node key expiry and each paired phone's node's (the peer a paired device's requests come from), read when the node comes up, when control changes the node or a peer, and at the page cut; each finite expiry is one question code raises, held until that expiry is gone.
- The door's handler: `POST /mcp`, `Authorization: Bearer <door token>` (the scheme in any case, RFC 9110 §11.1), the token's SHA-256 matched to the unrevoked door on every request before the body is read; anything else gets no HTTP response, the connection closed. An authorised request carries one JSON-RPC message: a batch (a JSON array) → `400`; a body past 1 MiB, the API's own bound → `413`. A revoked door's call writes no owner message. MCP Streamable HTTP, stateless; server `{"name": "plebian", "version": "1"}`; one tool `message` with input `{"text"}`, answered with the agent's messages of the exchange in order, or `isError` with the failed step as `"<tool> <state>: <summary>"`; one progress notification per step when the call carries a progress token.
- Door and device tokens do not cross: a door token on the API → `401`; a device token on the door → no response.

## Auth

- `GET /v1/version` — `{"commit": "<sha>", "version": "<tag or dev>"}`; no auth; reads nothing from the store.
- `POST /v1/pair` — `{"code": "<pairing code>", "public_key": "<base64 SPKI DER, ECDSA P-256>", "name": "<device name>"}` → `{"device_id": "...", "token": "..."}`. A code works once.
- Every other endpoint: `Authorization: Bearer <token>`. Missing or unknown token → `401`, empty body, nothing read or written.
- Signed admin actions: header `X-Plebian-Signature: <base64 ASN.1 ECDSA-SHA256 over the exact request body>`, body carries `"nonce"` (unique per device) and `"at"` (RFC 3339). A bearer token alone → `403`.

## Bodies

- A JSON body names only the fields given here for its endpoint; a body naming any other field → `400`, nothing taken. `POST /v1/setup/texts` reads its own body (its cookies, an object or a pasted header).

## Owner

- `POST /v1/messages` — `{"client_msg_id": "...", "text": "...", "sent_at": "<RFC 3339>", "quote": Quote | null}` → `{"id": "..."}`. Idempotent on `(device_id, client_msg_id)`. A quote naming no known kind and id, or carrying other fields → `400`, nothing stored.
- `GET /v1/thread?before=<event id>&limit=<n>` — `{"events": [Event...]}`, oldest first.
- `GET /v1/days?before=<YYYY-MM-DD>&limit=<n>` — `{"days": [{"date", "heard", "taps", "messages", "open", "line"}]}`, newest first. `line`: the first line of the day's entry, else the title of its first titled tap, else `""`.
- `GET /v1/days/{YYYY-MM-DD}` — `Page`.
- `GET /v1/today` — the current `Page` (day cut at 4 am in the owner's time zone).
- `GET /v1/taps?before=<id>&limit=<n>` — `{"taps": [Tap...]}`, newest first. `GET /v1/taps/{id}` — `Tap` with `"stretch": HeardRow`.
- `POST /v1/taps` — `{"at": "<RFC 3339>", "how": "omi|app", "line": {"kind": "heard|event", "id": "..."} | null}` → `Tap`.
- `PATCH /v1/taps/{id}` — `{"note": "..."}` → `Tap`.
- `GET /v1/open` — `{"questions": [Item], "drafts": [Item], "orders": [Item]}`.
- `GET /v1/search?q=<text>` — `{"thread": {"count", "first", "last", "hits": [Hit]}, "heard": {"count", "first", "last", "hits": [Hit]}, "taps": {"count", "first", "last", "hits": [Hit]}}`. Taps match on their title or note; a tap hit's `text` is its title (its note when untitled), its `who` how it was made. With no hits, `first` and `last` are `""`.
- `GET /v1/blobs/{sha256}` — the original bytes (audio as Ogg Opus; messages as received); supports `Range`.

## Events

- `GET /v1/events?after=<event id>` — WebSocket. Server → app text frames, one `Event` each, in order. Backlog after `after` first, then live.
- `Event`: `{"id", "at", "type", ...}`; `id` and `at` are the event's own (on a `heard` or `tap` event too: when it was written, not the row's or the tap's); `type` is one of:
  - `message` — `{"from": "owner|agent", "text", "notify": bool, "client_msg_id"?, "quote"?: Quote}`; `notify` true for every message the agent starts (not a reply); an owner message carries the `client_msg_id` and the quote it was sent with. `"via": "door"` on a message the owner sent through the door and on the agent's messages in the exchange it opened (a door reply's `notify` is false); absent on everything else. The same body is a thread row and a day page row.
  - `draft` — `{"draft_id", "step", "shown": "<exact bytes as UTF-8, decoded for reading>", "record": {"as_drafted", "changed", "turned_down"}, "state": "waiting|ran|failed|declined|released|superseded"}`; a draft that changes state after it is shown sends `{"draft_id", "state"}` alone (`released`: past the question line; `superseded`: the agent drafted the same call again while it waited), and the app merges it into the draft by `draft_id`.
  - `question` — `{"question_id", "text", "state": "open|closed"}`.
  - `step` — `{"tool", "summary", "state": "running|done|failed|held|interrupted|announced"}`; each state is its own event; `announced`: a step with standing, before its stop window ends.
  - `heard` — `HeardRow` (a stretch, message or entry landed).
  - `tap` — `Tap`.
  - `entry` — no fields: the night's entry was written (its lines are on the page).
  - `speech` — `{"minute": "<RFC 3339 minute>", "seconds": n}` (live ribbon fill).
  - `omi` — `{"state": "live|syncing|out_of_range", "connected", "battery", "charging", "model", "firmware", "clock_offset_ms", "waiting_files"}`: each `POST /v1/omi/state` that differs from the kept report but for its time, and the state it means.
  - `presence` — `{"working": bool}`.
  - `decision` — `{"item", "state": "approved|skipped", "device"}`: the owner's signed word on a brief item. A store from v0.1.3 may also hold `granted`, on a step's name.

## Shapes

- `Page`: `{"date", "cut": "<RFC 3339 start>", "entry": [Line], "thread": [Event], "taps": [Tap], "heard": [HeardRow], "ribbon": {"hours": [{"hour": 0-23, "seconds": n}], "taps": ["<RFC 3339>"]}}`.
- `Line`: `{"id", "text", "tap"?: "<tap id>", "held": bool, "heard_by": "speaker"|null}` — `held` true until the owner settles it: a message quoting the line, or a message whose words retrace the line by the question rule, from the phone or the door; `tap` the tap the line reports (the line is that tap's title).
- `HeardRow`: `{"id", "source": "talk|mail|text|calendar", "at", "end", "lines": [{"speaker", "text", "at"}], "settled": bool, "blob": "<sha256>"}`.
- `Tap`: `{"id", "at", "how": "omi|app", "title": "...", "note": "...", "stretch_id": "..."|null}`.
- `Item`: `{"id", "kind": "question|draft|order", "text", "at", "shown"?}`.
- `Hit`: `{"id", "kind", "text", "at", "who", "day"}`; `day` is the page the hit is on (PL-03, the owner's zone).
- `Quote`: `{"kind": "heard|draft|question|tap|line", "id", "who"?, "when"?, "text"?, "tone"?: "clear|orange|blue|green|yellow|red"}` — the item answered, and as the owner saw it: who said it, when, its words, its colour.

## Omi audio

- `GET /v1/audio/live?codec=<20|21>&offset_ms=<device clock offset>` — WebSocket. App → server binary frames, one Opus frame each: `u16 LE packet number`, `i64 LE arrival unix ms`, payload. Server → app text frames `{"speech": {"minute", "seconds"}}`.
- `POST /v1/audio/files` — one stored offline file, as the Opus frames the app's port of Omi's storage sync read out of it, in order: body = repeated `u16 LE length` + frame. Headers `X-Omi-File-Index`, `X-Omi-File-Timestamp` (device unix milliseconds of the first frame), `X-Omi-Clock-Offset-Ms` (wall = device + offset), `X-Omi-Codec`. → `{"sha256": "<sha256 of the body>"}` only once the body is durable in the blob store; the app deletes the file from the Omi only when this answer equals the sha256 it computed over the body it sent.
- `POST /v1/omi/state` — `{"connected": bool, "battery": n, "charging": bool|null, "model": "<DIS model number>", "firmware": "<DIS firmware revision>", "clock_offset_ms": n, "waiting_files": n}`, every field required: `battery` an integer from -1 (none read yet) to 100 (the Battery Service's level), `charging` the Omi's charging status (its settings service's characteristic) or null when none is known (a firmware without it, or no link), `waiting_files` 0 or more, `model` and `firmware` at most 512 characters (a GATT value's 512 octets); any other body is refused whole (400). The server keeps the last one, with the state it means and when it came, as the Omi's live state the agent's `omi` skill reads beside the firmware package (`GET /v1/firmware`'s body); a report equal to the kept one moves only its time and emits no `omi` event. → the kept state: the report with `"state"` and `"at"` (when it came).

## Omi firmware

- `GET /v1/firmware?bootloader=<64 lowercase hex>` — the Omi firmware package the release carries (n.firmware), for a pendant whose measured installed-bootloader SHA-256 (the digest in the 44 bytes the Omi reports on 19B10043, status 1) is `bootloader`, as Omi's app sends `bootloader_sha256` with its firmware lookup (Omi_CV1_v3.0.26 `app/lib/backend/http/api/device.dart`): `{"tag": "Omi_CV1_v<ver>", "model": "<DIS model number>", "firmware": "<DIS firmware revision>", "bootloaders": ["<64 lowercase hex>", …], "images": [{"image": n, "version", "hash": "<hex SHA-256 TLV>", "size"}]}`.
  - 200 only when the release carries a package and `bootloader` is one of its `bootloaders`.
  - Every other request (no `bootloader`, a malformed one, one the package does not name, a package naming none) and a release carrying no package (CI could not build it, or the build is not a release) get one answer, byte for byte: 404, `text/plain`, a body of one newline. An app that sends no digest is offered no package.
  - `model` and `firmware` are the device the package is for; `bootloaders` are the installed-bootloader SHA-256s it may go to (the package's JSON's, from the Omi tag's `cv1-bootloader-policy.json` `approved_boot_sha256`, in its order); `hash` is what the Omi's SMP image list reports for a slot holding that image.
  - On a CV1 with a stock MCUboot an image uploaded over Bluetooth can be erased instead of installed, with no repair over Bluetooth.
- `GET /v1/firmware/images/{n}?bootloader=<64 lowercase hex>` — image `n`'s bytes (MCUboot-signed, as Omi's OTA zip holds them), to a request naming a bootloader the package names; every other request reads as a release carrying no package, as above.
- The omi skill's live state carries the package as `firmware_package` (the 200 body above, `bootloaders` `[]` when the JSON names none), whatever any pendant's bootloader.

## This week and Setup

- `GET /v1/week` — `{"brief": [{"id", "lane": "breakage|security|ideas", "text", "replay": "...", "state", "link"?}], "health": {"feeds": [{"feed", "last_landing"}], "model": {"last_answer", "last_failure"}, "backup", "restore_drill", "disk": {"free_bytes", "written_last_7_days", "days_left"?}}, "spend": [{"model", "day", "in", "out", "cached"}]}`. `feeds` lists the feeds that land (`omi`, `texts`). `backup` and `restore_drill` are statuses with their time (`""` before the first); `days_left` at the last week's rate, absent before anything was written. `state`: `proposed` or `ready` (to deploy) while it waits on the owner; `approved`, `skipped` or `deployed` once decided. Each item reads the owner's last decision on it; decided items stay in the brief. Ids: `c<n>` a change the sweep proposed (approve sends it to the mechanic or an issue; its `replay` follows it: issue, branch, CI), `d<n>` a candidate whose pages differ (approve accepts that difference), `u<n>` a candidate ready to deploy. A change that names a model (`propose` with `model`) is replayed on the owner's exchanges instead of built; its `u<n>` or `d<n>` reads "Switch main to …" or "Steps differ under …". `link`: an approved change's hands-on link (its issue, or its mechanic's remote session).
- `GET /v1/setup` — `{"cards": [{"id": "server|pair|model|omi|texts|storage|backups|updates|door", "status": "...", "required": bool}]}`. The door card: `required` false; `status` `not connected` (no unrevoked door), `connected` (listener up; the card also carries `"url"`), `certificate failed` (listener up, its certificate's last renewal failed; `"url"` too), or the listener's refusal: `no tailnet` (tailnet off, or its node not up or not running), `https off` (no `https` node attribute or no certificate domain), `no funnel` (no `funnel` node attribute; a control server without Funnel), `port refused` (443 not among the node's Funnel ports), `funnel refused` (any other refusal); never the token. The pair card carries `"box_key_expires": "<RFC 3339>"` while the box's tailnet node key has a finite expiry. The texts card carries `"emoji"` while its status is `emoji`. The model card also carries `"roles": {"main"?, "sub"?, "stand_in"?, "fallback"?}` (each role's model id) and `"models": [{"provider_id", "id", "context"}]` (every connected endpoint's listing).
- `POST /v1/setup/model` — `{"base_url": "..."|"", "api_key": "..."|""}` → `{"provider_id", "format": "anthropic|openai", "models": [{"id", "context", "max_out"}]}`. `POST /v1/setup/model/select` — `{"provider_id", "model", "role": "main|sub|stand_in|fallback"}`; there is one fallback, and choosing it again replaces it.
- `POST /v1/setup/texts` — `{"cookies": {"SID": "…", …} | [{"name", "value", …}] | "<a Cookie header, a cURL command or either JSON form>"}`: a Google session signed in elsewhere → `{"emoji": "..."}`, the emoji to tap on the phone; a pairing saved takes the link over from the one it replaces. With no `cookies` (`{}`, or `{"cookies": ""}` as the app's row sends with its field empty): a re-pair from the saved cookies and phone → `{"emoji"}`. Cookies missing any of SID, HSID, OSID, SSID, APISID, SAPISID, or none saved for a re-pair → `400` naming them (`missing cookies: …`); values are URL-decoded. A pairing the link refuses before the emoji → `400` with the card's words for the reason. The card's status (`GET /v1/setup`) follows the link: `not connected`, `emoji`, `connected`, `last landing <time>`, `cookies ended`, or the link's own reason, lower-case and cut at its first sentence. Each change is a `setup` event `{"id": "texts", "status", "emoji"?}`, a re-pair from the saved cookies included.
- `POST /v1/setup/storage` — `{"bucket": {"endpoint", "bucket", "key", "secret", "region"} | null}`.
- `POST /v1/setup/backups` — `{"second_disk": "/path"|"", "offsite": "<restic repository>"|""}` → `{"key": "..."}` shown once.
- `POST /v1/setup/updates` — `{"github_token", "mechanic": "<command>"|""}` → `{"ok", "status"}`; a token the repository refuses → `502`, the earlier token kept. The mechanic command reads the item's text from `PLEBIAN_TASK`.
- A card not given above: a `POST` to `/v1/setup/<card>` → `404` (`404 page not found`), the answer of any unknown route, with or without the server's setup hooks; nothing read.
- Signed: `POST /v1/admin/door` `{"door": "open"|"close", "nonce", "at"}`: `open` revokes any earlier door, keeps the new token's SHA-256 only, brings the listener up → `{"url": "<door url>"|"", "token": "<43-char URL-safe base64>"}`, the token shown once; `close` revokes the door and takes the listener down → `{}`. Any other `door` value → `400`. Nothing reached through the door reaches approve, skip, deploy or the door's open and close.
- Signed: `POST /v1/admin/approve` `{"item", "nonce", "at"}`; `POST /v1/admin/skip` `{"item", "nonce", "at"}`; `POST /v1/admin/deploy` `{"item": "u<n>"} | {"candidate"}` with `"nonce", "at"`: a ready item, or a candidate tarball (absolute path or https URL, its `.sha256` beside it). The deploy replays again and goes only when every page matches, or the pages that differ are the difference the owner approved for that item; otherwise it is blocked and the difference waits in the brief as a `d<n>` item. A ready model switch is not replayed again: it makes its model the main one; a model is never deployed as a `candidate`. A deploy naming an item that is not ready, both an item and a candidate, or neither → `400`. Approve and skip each record a `decision` event on the item, data only, read by what acts on the brief.
