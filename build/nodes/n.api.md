# node: n.api

spec: PL-01 … PL-08, PL-10 (what each screen reads and writes); AG-05 (owner channel, device-key only, ingress, egress); AG-06 (health); AG-09 (pairing, listener, version skew); AG-10 (the door's listener, its signed action, its card, its certificate, tailnet keys)

## assume
[BINDING] origin: specified
- in: n.loop — thread events, drafts, questions, owner-facing messages, notifications
- in: n.store — read access for projections: day pages, journal, taps, open items, search with per-body counts
- in: n.app — owner messages, audio frames and offline files, taps and notes, signed admin actions (approve, skip, deploy, the door's open and close)
- in: n.audio — speech seconds per minute as audio arrives; each offline file's sha256 once it is durable in the blob store
- in: n.door — `door.Serve`, the only way the door is served on a listener (its gate and its handler); the door's status and URL for its card; the token minted on `open`, answered once
- in: n.feeds — the texts card (its status, its emoji while the status is `emoji`) and the answer to `POST /v1/setup/texts` (an emoji, or the reason it refused)

## guarantee
[BINDING] origin: specified
- out: an authenticated API and event stream for the app; the phone's owner messages delivered to n.loop, each with its device; audio and taps delivered to n.audio; admin actions verified against the device key before they reach anything; to n.door, a listener and the head bound (30 s, the API's own) for `door.Serve`, and the door's open and close once verified
- the API listens only on its own tailnet address (Tailscale's embedded library, state under the root; HTTP's 80) and a free localhost port; until the tailnet sign-in completes (and in CI) it serves on localhost alone
- the door's listener is Funnel's public 443 on the same tsnet (`ListenFunnel("tcp", ":443", FunnelOnly())`), serving the door through `door.Serve` (its gate and its handler) and nothing else, with the API's head bound (30 s) as the gate's deadline and the server's `ReadHeaderTimeout`: that handler is not the API's mux and shares no route with it; it exists only while an unrevoked door exists, opened on `open` and at start when one exists, closed on `close`; with the tailnet off it is a free localhost port, plain HTTP, the same gate and handler; its URL `https://<the node's first certificate domain>/mcp` is written to `run/api.json` beside the API's; a tailnet that refuses Funnel (`HTTPS must be enabled`, `"funnel" node attribute not set`) puts its reason on the door's card as a status and changes nothing else; a Headscale tailnet has no Funnel and so no door (G296)
- an unpaired client receives nothing and changes nothing, but for two acts: reading the version endpoint (the commit and version the server was built from, nothing of the store) and redeeming a one-time pairing code that is still good, which registers its device key and returns its token (A02); a code is good once
- admin actions (approve, skip, deploy, the door's open and close) require a signature from a paired device's key over the body; a bearer token alone is refused; the door's act is named in its body, `POST /v1/admin/door` `{"door": "open" | "close", "nonce", "at"}`; `open` answers `{url, token}` once; a door's token authenticates on no route of the API
- `GET /v1/setup` lists the cards the server has: the door's card carries its status and URL, never its token; no card for mail, calendar, search or the browser; a route the server lacks (a setup card's or a page's an older app calls) answers as any unknown route does; new event fields are additive (G314)
- `POST /v1/setup/texts` takes the owner's pasted cookies (a Cookie header, a cURL command, a JSON object or a cookie extension's export) and answers the emoji to tap; with no cookies (none named, or an empty string, as the app's field sends) it re-pairs from the saved ones; cookies missing a required one, or none saved for a re-pair, answer 400 naming them; a pairing the link refuses before the emoji answers 400 with the card's words for the reason; the texts card in `GET /v1/setup` carries n.feeds's status, and the emoji only while that status is `emoji`; each change is a `setup` event carrying what the card carries
- the `message` event and the thread and day-page rows of a door message carry `via: "door"`
- the door's certificate: the server asks tsnet for the Funnel name's certificate pair itself (`LocalClient.CertPair`) on a tick it already keeps, since a Funnel-only listener gets no background renewal at the pinned version; a renewal that fails is a status on the door's card and one notification (G302)
- tailnet keys: the server reads its own node's key expiry and the paired phone node's from the netmap; a finite expiry is shown as a date in Settings and raised once through the notification, and stays open until the expiry is gone (G303)
- the week's health lists each feed that lands (the Omi, texts) with its last landing; a feed's row left by an older store whose feed lands nothing is not listed
- projections are pure functions of the store: replaying them on a copy gives identical bytes; pages cut at 4 am in the owner's time zone
- a version endpoint reports the commit the server was built from
- the event stream carries notifications for every message the agent starts, and the ribbon's live speech minutes
- each offline file is acknowledged to the app with its sha256 only once it is durable in the blob store
- the release's Omi firmware package, its `bootloaders` included, and each of its images are answered only to a request naming a bootloader digest the package names; every other request reads as a release carrying none; the live state's firmware_package carries the package's bootloaders, an empty list for none (G291)

## oracle
type: relational
risk: semantic
fixtures: `tests/api/`; scenarios A02, A03, A21, A25, A26, A28

## metamorphic relations
[BINDING] origin: specified
- MR-1: project the same store twice, in separate processes ⇒ byte-identical pages
- MR-2: change the owner's time zone ⇒ only page cut points move

## demons
- D1: an admin action (approve, skip, deploy) is taken with a bearer token alone, or with a signature from a key no paired device holds
  kill_test: tests/api/admin_sig_test.go TestAdminRequiresSignature
  negative_check: seen red (2026-12-13, local go test, the signature check skipped) — admin_sig_test.go:68: a deploy signed by another key answered 200 and ran [deploy]
  status: killed
- D2: listens on every interface
  kill_test: tests/acceptance A01 (tests/demons/n.api-D2.patch)
  negative_check: seen red (2026-11-27, demons run 45982484950) — listens_localhost_only: listens on *:44049
  status: killed
- D3: a projection reads the wall clock, so replay differs
  kill_test: tests/api/projection_test.go TestPageReadsNoClock
  negative_check: seen red (re-run 2026-11-27) — projection_test.go:31: the page changed with the clock:
  status: killed
- D4: acknowledges an offline file on receipt, before it is durable, so the Omi deletes audio the server can still lose
  kill_test: tests/audio/ack_test.go TestFileAckOnlyWhenDurable
  negative_check: seen red (re-run 2026-11-27) — ack_test.go:63: durable: 200 "535012a99a3f0c312834a9be65e2f968658a259059d589212995b540ac589a5e" kept false
  status: killed
- D5: answers a tap without the stretch it was made in (the stretch looked up by a time range compared as text, which misses a start kept to the nanosecond)
  kill_test: tests/api/app_data_test.go TestTapCarriesItsStretch; app/test/seams/test_api_to_app_test.dart (the app's fixtures against the server's own answers)
  negative_check: seen red (2026-12-01, go test, the lookup by time range as it stood before the fix) — app_data_test.go:277: the tap answered 200 without its stretch 1: map[at:2026-11-15T19:09:02Z how:omi id:1 note: stretch_id:1 title:]
  status: killed
- D6: takes a deploy it cannot act on and drops it later, where the owner never looks (the ready item named as a candidate, an item that is not ready, both at once)
  kill_test: app/test/seams/test_app_to_api_test.dart ("a deploy that names no ready item is refused when it is sent")
  negative_check: seen red (2026-12-01, flutter test against the server under test, the deploy hook checking only that something was named) — Expected: throws <Instance of 'ApiError'> with `status`: <400> / Actual: <Instance of 'Future<dynamic>'>; deploy {candidate: u1}
  status: killed
- D7: reads a body leniently, so a field renamed or added on one side of the seam is dropped without a word and the rest taken
  kill_test: tests/api/app_data_test.go TestBodyNamingAnUnreadFieldIsRefused
  negative_check: seen red (2026-12-01, go test, unknown fields allowed in every body) — app_data_test.go:293: 0: POST /v1/messages with a field the server does not read answered 200 … 15: POST /v1/setup/updates …; app_data_test.go:300: refused bodies were taken: reached [omi grant deploy model model/select mail calendar storage backups updates], 6 events, 2 taps
  status: killed
- D8: the app's report of the Omi is refused when it names the Omi's model, or kept without the state it means and when it came, so the agent's live state cannot say which Omi or as of when
  kill_test: tests/api/omi_test.go TestOmiLiveState
  negative_check: seen red (2026-12-01, go test ./tests/api locally, POST /v1/omi/state's fields without "model") — omi_test.go:51: the Omi's report with its model: 400, kept <nil>; the other (audio.Node.OmiState keeping the body as posted) — omi_test.go:51: the Omi's report with its model: 200, kept &{State: Model:Omi CV 1 Firmware:3.0.24 At: Battery:41 WaitingFiles:2}
  status: killed
- D9: the Omi's report is checked for its field names only, so a value of any type or length (a string from whatever Bluetooth peripheral was paired, a battery of 101) is kept and replayed into the agent's context through the omi skill's live block
  kill_test: tests/api/omi_test.go TestOmiStateRefusesBadValues
  negative_check: seen red (2026-12-01, go test ./tests/api locally, POST /v1/omi/state checking field names only) — omi_test.go:91: 0 … 9: a report the Omi could not have sent answered 200 (a string battery, 101, -2, 41.5, a number for the model, a 513-character model, -1 waiting, "yes" for connected, no model, a 513-character firmware); omi_test.go:95: a refused report was kept
  status: killed
- D10: a main chosen in Settings → Model or switched from the brief is put ahead of the routes there are, not in the main's place, so the old main becomes the fallback ahead of the owner's own
  kill_test: tests/ops/brief_test.go TestModelSwitchReplayedFirst
  negative_check: seen red (2026-12-02, go test ./tests/ops locally on 3d7b51e with SelectModel, SetRole's main case putting the route before the others; seen again with the test running api.ModelSwitcher, main.go's own switch) — brief_test.go:640: after switching main to m2 the routes are "p1 m2, p1 m1, p2 f", want main m2 and the fallback kept; the loop woken 1 times; tests/api TestModelCardNamesRolesAndListing stayed green with it. The same test is red with ModelSwitcher asking for role fallback ("p1 m1, p1 m2") and with it not waking the loop ("woken 0 times")
  status: killed
- D11: the server reads the brief into its own item shape (id, lane, text, replay, state), so a field n.ops adds to an item (an approved change's hands-on `link`) never reaches the app
  kill_test: tests/api/app_data_test.go TestBriefDecisionsAreSigned
  negative_check: seen red (2026-12-02, go test ./tests/api locally on 3d7b51e, the week handler deleting every item key but those five) — app_data_test.go:213: the approved change's hands-on link did not reach the app: map[id:b1 lane:breakage state:approved text:x]
  status: killed
- D12: GET /v1/open answers a failed projection query with an empty list, so with the drafts' index gone (the read names it, G198) every draft waiting for the owner's word drops out of the open items and nothing reports it
  kill_test: tests/api/app_data_test.go TestOpenFailsLoudly
  negative_check: seen red (2026-12-03, go test ./tests/api locally on 6803473, open()'s items returning an empty list on a query error, as before) — app_data_test.go:359: with the drafts' index gone the open items answered 200 map[drafts:[] orders:[] questions:[]], want 500
  status: killed
- D13: a page's cut is compared with kept times as text written as RFC3339Nano writes it ("…T10:00:00Z"), which sorts after every time in its own second ("…T10:00:00.52Z", trailing zeros dropped), so what was made in a page's first second shows on the page before (A09 red on arm64, server run 47093546755 on 9a0662a: its stretch began at the 4 am cut, the scenario read the cut's page alone for three minutes and saw no heard row, while lookup, which reads no page, found it)
  kill_test: tests/api/projection_test.go TestPageHoldsItsFirstSecond
  negative_check: seen red (2026-12-03, go test ./tests/api locally on 9a0662a, the page's bounds written by rfc() as before) — projection_test.go:42: page 2026-12-02 holds 1 heard rows and 1 taps made at 2026-12-03T10:00:00.52Z (its cut 2026-12-02T10:00:00Z), want 0; projection_test.go:42: page 2026-12-03 holds 0 heard rows and 0 taps made at 2026-12-03T10:00:00.52Z (its cut 2026-12-03T10:00:00Z), want 1
  status: killed
- D14: a day page leaves out the rows newer readings cover by reading every newer reading (id NOT IN an uncorrelated list of covers), so a page with any heard row on it walks heard_covers whole, however old the store
  kill_test: tests/api/page_flat_test.go TestPageHeardFlat
  negative_check: seen red (2026-12-03, go test -overlay ./tests/api locally on the tree that holds D18's tie, heardIn's filter the uncorrelated list of covers) — page_flat_test.go:97: the day page read 1871.0 pages at 1000000, past 282.0 (141.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D15: a day page shows a heard row beside the newer reading that covers it, so a voice named or a feed's edit shows twice
  kill_test: tests/api/page_flat_test.go TestPageHeardFlat
  negative_check: seen red (2026-12-03, go test -overlay ./tests/api locally on the tree that holds D18's tie, heardIn's filter dropped; with it dropped the whole unit step was green on 97446fa, no other test holding it) — page_flat_test.go:94: at 1000 rows the page of 2026-12-02 shows heard rows [1005 1006 1009 … 1030 1003 1004 1007 … 1031 1008 1011 … 1032 1001 1002], want [1005 1006 1009 … 1030 1004 1007 … 1031 1008 1011 … 1032 1001 1002] (in time order, ties in id order, the talk row 1001 before the mail 1002; the talk row 1003 is covered by its newer reading 1004)
  status: killed
- D16: a day page orders what was heard by something other than its time (newest first, or by id, which puts a mail that landed late or a newer reading by when it landed), and the app draws the page's heard rows in the order the server gives them
  kill_test: tests/api/page_flat_test.go TestPageHeardFlat
  negative_check: seen red (2026-12-03, go test -overlay ./tests/api locally on the tree that holds D18's tie, heardIn's ORDER BY rtrim(at,'Z') DESC, id; and again with ORDER BY id; each form of it passed every test on 97446fa) — page_flat_test.go:94: at 1000 rows the page of 2026-12-02 shows heard rows [1001 1002 1032 1029 … 1008 1031 1028 … 1010 1004 1007 1030 1027 … 1006 1005], want [1005 1006 1009 … 1030 1004 1007 … 1031 1008 1011 … 1032 1001 1002] (in time order, ties in id order, the talk row 1001 before the mail 1002; the talk row 1003 is covered by its newer reading 1004); with ORDER BY id, the same line showing [1001 1002 1004 1005 1006 … 1032]
  status: killed
- D17: a day page orders what was heard by its kept time as text (ORDER BY at, id), and kept times are UTC RFC 3339 with trailing zeros dropped, so they differ in width and a whole second ("…T09:00:02Z") shows after the times of its own second ("…T09:00:02.5Z"): a mail's time is a whole second and a talk row's is not, so the two meet in ordinary use
  kill_test: tests/api/page_flat_test.go TestPageHeardFlat
  negative_check: seen red (2026-12-03, go test -overlay ./tests/api locally on the tree that holds D18's tie, heardIn's ORDER BY at, id, the page test's rows of kit.Widths in one second) — page_flat_test.go:94: at 1000 rows the page of 2026-12-02 shows heard rows [1030 1027 1024 … 1006 1031 1028 … 1010 1004 1007 1032 1029 … 1008 1005 1001 1002], want [1005 1006 1009 … 1030 1004 1007 … 1031 1008 1011 … 1032 1001 1002] (in time order, ties in id order, the talk row 1001 before the mail 1002; the talk row 1003 is covered by its newer reading 1004)
  status: killed
- D18: a day page breaks a tie of kept times by another column than id (source, end_at or landed_at), so of a talk row and the mail heard after it at the same time, the mail shows first ('mail' sorts before 'talk') or the one that ended or landed first does
  kill_test: tests/api/page_flat_test.go TestPageHeardFlat
  negative_check: seen red (2026-12-03, go test -overlay ./tests/api locally, heardIn's ORDER BY rtrim(at,'Z'), source; the same line with end_at and with landed_at; each passed every test on 1cd3bd6) — page_flat_test.go:94: at 1000 rows the page of 2026-12-02 shows heard rows [1005 1006 1009 … 1029 1032 1002 1001], want [1005 1006 1009 … 1029 1032 1001 1002] (in time order, ties in id order, the talk row 1001 before the mail 1002; the talk row 1003 is covered by its newer reading 1004)
  status: killed
- D19: the Omi's report takes its charging status as a bare optional bool, so a report that leaves the field out is taken as if it said null, and "every field required" no longer holds; or takes it unchecked, so a string or a number is kept and replayed into the agent's context
  kill_test: tests/api/omi_test.go TestOmiStateRefusesBadValues
  negative_check: seen red (2026-12-04, go test ./tests/api on a whole-tree copy) — the field a *bool: omi_test.go:142: 12: a report the Omi could not have sent answered 200: {"connected":true,"battery":41,"model":"Omi CV 1",…} (no charging); omi_test.go:146: a refused report was kept; with neither the presence nor the type check: omi_test.go:142: 10: … "charging":"yes" … answered 200; 11: … "charging":1 … answered 200; 12: (no charging) answered 200
  status: killed
- D20: POST /v1/omi/state answers {"ok":true}, not the state the server keeps, so with no event for an unchanged report an app started afresh has no Omi state
  kill_test: tests/api/omi_test.go TestOmiStateUnchangedWritesNoRow; app/test/app_device/test_omi_report_test.dart (n.app D34)
  negative_check: seen red (2026-12-04, go test ./tests/api on a whole-tree copy, the handler writing {"ok":true}) — omi_test.go:96: an unchanged report answered map[ok:true], want the kept state as of 2026-11-27T15:00:20Z
  status: killed
- D21: GET /v1/firmware (and the live state's firmware_package, the same packageJSON) drops or empties the bootloaders the package's JSON names, or serves null or no key for a package naming none, so the app's comparison offers the package to no pendant, or reads a body that is not the seam's
  kill_test: tests/api/firmware_test.go TestFirmwareServedAsTheReleaseCarries, TestFirmwareNamingNoBootloaderServesEmptyList; tests/api/omi_test.go TestOmiLiveState
  negative_check: seen red (2026-12-08, TMPDIR=/tmp/gt TZ=UTC go test -count=1 ./tests/api/... ./server/firmware/... on whole-tree copies) — packageJSON without the key: firmware_test.go:152: GET /v1/firmware serves bootloaders []; the package names ["2a5e4a34…5603" "cbe8f5f0…1ce3"]: {"firmware":"3.0.24","images":[…],"model":"Omi CV 1","tag":"Omi_CV1_v3.0.24"}; firmware_test.go:176: GET /v1/firmware of a package naming no bootloader: 200 {"firmware":"3.0.24",…} (no key); omi_test.go:54: the live state's firmware_package names bootloaders []; the package names [...]; packageJSON serving []string{}: firmware_test.go:152 and omi_test.go:54 as above, the body {"bootloaders":[],…}; packageJSON serving p.Bootloaders as it is: firmware_test.go:176: … 200 {"bootloaders":null,…}; firmware.Meta's tag json:"bootloader": firmware_test.go:152, omi_test.go:54, and server/firmware firmware_test.go:120: bootloaders []; the JSON names [...]
  status: killed
- D22: GET /v1/firmware serves the package to a request naming no bootloader the package names (an app built before the gate, which sends no digest, after the server updated by itself; a pendant on a stock or unread loader; a malformed digest), or answers it otherwise than a release carrying no package, so an older app offers an image a stock MCUboot can erase instead of install, or tells an unapproved pendant from no package
  kill_test: tests/api/firmware_test.go TestFirmwareOfferedOnlyToANamedBootloader, TestFirmwareNamingNoBootloaderServesEmptyList
  negative_check: seen red (2026-12-08, TMPDIR=/tmp/gt TZ=UTC go test -count=1 -p 2 -run 'Firmware|Release|Omi' ./tests/api/) — the handler's offer test `slices.Contains(p.Bootloaders, boot) || true`: "firmware_test.go:223: no parameter (an older app): GET /v1/firmware answered 200 \"application/json\" {\"bootloaders\":[\"2a5e4a34…5603\",\"cbe8f5f0…1ce3\"],…}, want the no-package answer 404 \"text/plain; charset=utf-8\" \"\\n\"", the same for the empty, unnamed, uppercase, short, long, spaced, all-zero and bootloader_sha256 requests; "firmware_test.go:253: GET /v1/firmware of a package naming no bootloader: 200 {\"bootloaders\":[],…}"; a package held back answered 404 with the body "not offered": "firmware_test.go:223: no parameter (an older app): GET /v1/firmware answered 404 \"text/plain; charset=utf-8\" not offered, want the no-package answer 404 \"text/plain; charset=utf-8\" \"\\n\"" and the rest alike; green unmutated
  status: killed
- D23: a release whose JSON names a bootloader that is not a SHA-256 in 64 lowercase hex is taken, or leaves the package an earlier release laid in place, so the server offers a package whose bootloader list it could not read
  kill_test: tests/api/firmware_test.go TestReleaseWithMalformedBootloadersServesNone, TestReleaseWithoutPackageServesNone
  negative_check: seen red (2026-12-08, TMPDIR=/tmp/gt TZ=UTC go test -count=1 -p 2 -run 'Malformed|ReleaseWithout' ./tests/api/) — server/firmware's sha256Hex taking A-F: "firmware_test.go:308: a release naming a malformed bootloader fetched its package"; ops.FetchFirmware not removing the firmware directory first: "firmware_test.go:311: after a release naming a malformed bootloader GET /v1/firmware answered 200 {\"bootloaders\":[\"2a5e4a34…5603\",\"cbe8f5f0…1ce3\"],…}" and "firmware_test.go:278: a release without the package offers one: 200 {…}"; green unmutated
  status: killed
- D24: GET /v1/firmware/images/{n} serves an image to a request naming no bootloader the package names, so an app built before the gate, still showing an offer the release before made it, fetches the next release's images with no digest once the server has updated under it, and uploads them to a pendant nobody checked
  kill_test: tests/api/firmware_test.go TestFirmwareOfferedOnlyToANamedBootloader, TestFirmwareServedAsTheReleaseCarries
  negative_check: seen red (2026-12-08, TMPDIR=/tmp/gt TZ=UTC go test -count=1 -p 2 -run 'Firmware|Release' ./tests/api/, in a copy of the tracked tree) — firmwareImage passing `func(*firmware.Package) bool { return true }` in named(r)'s place: "firmware_test.go:227: no parameter (an older app): GET /v1/firmware/images/0 answered 200 \"application/octet-stream\" 75 bytes, want the no-package answer 404 \"text/plain; charset=utf-8\" \"\\n\"", the same for the empty, unnamed, uppercase, short, long, spaced, all-zero and bootloader_sha256 requests (nine), TestFirmwareOfferedOnlyToANamedBootloader alone; firmwareImage refusing every request (`return false` there): TestFirmwareServedAsTheReleaseCarries alone, "firmware_test.go:191: image 0 for 2a5e4a34…5603: 404, 1 bytes"; green unmutated
  status: killed
- D25: the door's open or close is taken with a bearer token alone, or a signed body of another action (an approve's) posted to `/v1/admin/door` opens the door, since the signature covers the body and the act is read from the path
  kill_test: tests/api/door_test.go TestDoorActionSigned
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, the door's act taken before the signature check) — door_test.go:201 (as merged): open with a bearer token alone: 200; the other (the act defaulting to open from the path, and the door's fields admitting `item`) — door_test.go:221 (as merged): an approve's signed body opened the door; a first demon reading the act from an X-Door header after the signature check survived the test and was not this row's demon (ledger)
  status: killed
- D26: the Funnel listener is handed the API's handler (srv.Handler()), so every /v1 route answers on the public internet to a device's token
  kill_test: tests/api/door_test.go TestDoorListenerServesOnlyTheDoor; tests/api/funnel_test.go TestFunnelRefusalWords (the Funnel listener)
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, the listener's Handler a mux with /mcp to the door and / to the API's handler) — door_test.go:284 (as merged): GET /v1/version answered on the door's listener: "HTTP/1.1 200 OK…"; on the Funnel path (2026-12-14, a copy at ec39025, the Funnel listener handed a mux with the API) — funnel_test.go:251 (:261 as merged): an API route answered on the Funnel listener: "HTTP/1.1 200 OK…"
  status: killed
- D27: the Funnel listener opens at every start, whether or not an unrevoked door exists, or stays open after `close`
  kill_test: tests/api/door_test.go TestDoorListenerOnlyWhileOpen; tests/api/funnel_test.go TestDoorListenerFollowsTheStore (a close while the Funnel listener is being opened)
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, close leaving the listener) — door_test.go:310 (as merged): after close: listener urls [http://127.0.0.1:42707/mcp], card map[id:door required:false status:not connected]; the other (StartDoor always opening) — door_test.go:297 (as merged): with no door: listener urls [http://127.0.0.1:33221/mcp], card map[…status:not connected]; the third (2026-12-14, a copy at 07db624, the listener installed without reading the store again: the install check `a.door.hs != nil` alone) — funnel_test.go:346 (as merged): a listener came up with no door open: urls told [https://plebian.example.ts.net/mcp]; the security review first saw the race on the tree before 07db624 (a copy at ec39025, TestSecOpenCloseRace, 300 signed opens beside 300 closes, not committed): with 5 ms put between the store's change and the listener's, 214 of 300 left a listener up with no door and 36 of 300 a door open with no listener; 0 of 300 without the added delay
  status: killed
- D28: the door's certificate is left to tsnet's background renewal, which a Funnel-only listener does not get at the pinned version, so the door stops answering when the certificate lapses
  kill_test: tests/api/door_test.go TestDoorCertRenewedOnTick
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at ec39025, Renew no longer calling renewCert) — door_test.go:384 (as merged): the tick renewed 0 times (asks [0s 720h0m0s]), leaving 539h59m59.999976293s of 2160h0m0s; the other (the tick asking only at minValidity 0) — the same line: the tick renewed 0 times (asks [0s 0s 0s 0s])
  status: killed
- D29: a failed renewal notifies the owner at every tick, or never
  kill_test: tests/api/door_test.go TestDoorCertFailureToldOnce; tests/api/tailnet_test.go TestFunnelOnTestControl (the card's word against tsnet's own ACME path pointed at a directory that refuses)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at ec39025, raised at every tick: the raised check dropped) — door_test.go:421 (as merged): three failing ticks: card map[… status:certificate failed …], questions [… three]; the other (a renewal failure never told) — the same line, questions []; the third (the raise held in the Server's memory, not the store) — door_test.go:441 (as merged): a restart told the same failure again: ["the door's certificate for plebian.example.ts.net failed to renew: acme: authorization failed"]; the fourth (the failure not on the card) — door_test.go:421: card map[… status:connected …]; and on test control — tailnet_test.go:104 (as merged): not within 1m0s: the door's card reads certificate failed
  status: killed
- D30: a finite key expiry, the box's or the phone's, is raised at every pass, never, or closed while the expiry is still there
  kill_test: tests/api/keys_test.go TestKeyExpiryRaisedOnce
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at ec39025, raised at every pass) — keys_test.go:49 (as merged): after passes with both expiries there: questions [… 13 questions]; the other (never raised) — keys_test.go:38 (as merged): before any device request: questions []; the third (closed while the expiry is still there) — keys_test.go:49: … 7 questions; the fourth (the phone's node not identified: the device's address not kept) — keys_test.go:49: questions ["the box's tailnet key expires at …"]; the fifth (every peer taken for the phone) — keys_test.go:38: questions [box, phone, phone]; the sixth (the raise kept in memory) — keys_test.go:56 (as merged): a restart raised them again: [box…, phone…]
  status: killed
- D31: the door's card carries the token, so any device's token reads the door's
  kill_test: tests/api/door_test.go TestDoorCardNeverCarriesToken
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 4889c46, the card carrying the token kept on open) — door_test.go:335 (as merged): GET /v1/setup carries the door's token: {"cards":[{"id":"door",…,"token":"…"}]}
  status: killed
- D32: `GET /v1/setup` lists a search card, or a mail or calendar card from the secrets an older root keeps
  kill_test: tests/api/app_data_test.go TestSetupListsNoPulledCard (v0.1.3's leftovers: its secret names and a `search_url` setting; ModelSetup.Cards and feeds.Setup.Cards joined as main.go joins them, so a card added in main.go's own SetupCards composition alone is not reached)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree, ModelSetup.Cards adding a search card from the kept `search_url` setting) — app_data_test.go:414: GET /v1/setup lists the pulled search card: map[id:search required:false status:https://search.example/?q=]; the other (ModelSetup.Cards adding a mail card, `connected` when the `mail` secret is set) — app_data_test.go:414: GET /v1/setup lists the pulled mail card: map[id:mail required:false status:connected]
  status: killed
- D33: the week's health lists every row of the feeds table, so a box updated from an older release shows mail and calendar with a last landing that never moves
  kill_test: tests/api/app_data_test.go TestHealthListsLandingFeedsOnly (GET /v1/week over feeds rows written in v0.1.3's columns)
  negative_check: seen red (2026-12-14, local go test, health() without its watch.Landing filter) — app_data_test.go:436: the week's health lists feeds ["calendar 2026-12-01T15:00:00Z" "mail 2026-12-01T15:02:00Z" "omi 2026-12-01T15:03:00Z" "texts 2026-12-01T15:02:00Z"], want the landing feeds ["omi 2026-12-01T15:03:00Z" "texts 2026-12-01T15:02:00Z"]
  status: killed
- D34: a route an older app still calls (a pulled setup card's, the browser's live view) answers otherwise than an unknown route (a 500, a 503, a body the older app reads as a card)
  kill_test: tests/api/app_data_test.go TestPulledRoutesAnswerAsUnknown (POST /v1/setup/mail, calendar and search and GET /v1/browser/live, each against the answer of a route the server never had, with and without the server's setup hooks); the structure: cardFields lists the server's cards, and POST /v1/setup/{card...} answers any other card with http.NotFound before the setup hook is read
  negative_check: seen red (2026-12-14, local go test, server/api/api.go as at 2b29420: POST /v1/setup/{card...} handing every card to Hooks.Setup, or 501 with no hook) — app_data_test.go:466: no setup hook: POST /v1/setup/mail answered 501 "\n", an unknown route 404 "404 page not found\n" (calendar and search the same, with and without the server's setup hooks); the other (a GET /v1/browser/live route answering 503) — app_data_test.go:466: the server's setup hooks: GET /v1/browser/live answered 503 "\n", an unknown route 404 "404 page not found\n"
  status: killed
- D35: a door message's `message` event, thread row or day-page row carries no `via`, so the app cannot label it
  kill_test: tests/api/door_test.go TestDoorMessagesCarryVia
  negative_check: seen red (2026-12-13, local go test in a copy of the tree, lines as at a30fb67, via removed from the agent's door replies) — door_test.go:55 (:72 as merged): thread: [{owner the pump is back on } {agent Noted. } {owner what did I say about the pump door} {agent Noted. }], want [… {agent Noted. door}]; the other (via removed from the door's owner message, store.OwnerMessage) — the same line: want [… {owner what did I say about the pump door} …]
  status: killed
- D36: a token's hash this release reads is not the one v0.1.3's pairing stored (a keyed or prefixed hash), so the phone and the Omi v0.1.3 paired read nothing after the update (A28)
  kill_test: tests/ops/v013_test.go TestV013SettledOnFirstStart (v0.1.3's device token reads the thread on v0.1.3's store); tests/acceptance A28 token_reads, omi_lands_after_update, cue_lights_mail_row (tests/demons/n.api-D36.patch: tokenHash over a prefix and the token)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree, tests/demons/n.api-D36.patch applied) — v013_test.go:297: the device's token reads the thread: 401; A28's red (demons run 49192992574 at c9c4a63, amd64, job 151332440665; control `--- PASS: TestA28 (197.33s)`) — omi_test.go:67: audio live: failed to WebSocket dial: expected handshake response status code 101 but got 401; `--- FAIL: TestA28 (237.34s)`: the Omi's socket with v0.1.3's token is refused and the scenario stops there, before its assertions print
  status: killed
- D37: the door's listener is opened (FunnelDoor, tsnet's ListenFunnel) under the lock the setup card, a close and a node change take, so a ListenFunnel waiting on the node's Up (tsnet.go:1624, no deadline) holds every setup card and the door's close
  kill_test: tests/api/funnel_test.go TestDoorListenerFollowsTheStore
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at 07db624, server/api/door.go and funnel.go as at ec39025, doorUp holding doorMu across ListenFunnel) — funnel_test.go:326 (as merged): the setup card waited on a listener being opened
  status: killed
- D38: the door card's refusal word is read from ListenFunnel's error text, or a refused door is never tried again, so the card misnames what the owner must change, or the door stays shut after the owner turns HTTPS or Funnel on
  kill_test: tests/api/funnel_test.go TestFunnelRefusalWords; tests/api/tailnet_test.go TestFunnelOnTestControl
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at ec39025, the https node cap not checked) — funnel_test.go:225 (:235 as merged): open on a refusing tailnet answered 200 map[token:… url:https://plebian.example.ts.net/mcp]; the other (a port refusal mapped to funnel refused) — funnel_test.go:228 (:238 as merged): the door's card reads map[… status:funnel refused], want "port refused"; the third (FunnelOnly dropped from ListenFunnel) — funnel_test.go:243 (:253 as merged): after control granted it: card map[… status:funnel refused], urls []; the fourth (no certificate domain mapped to funnel refused) — funnel_test.go:228: the door's card reads map[… status:funnel refused], want "https off"; the fifth (the IPN bus watch stopping at Running, as before ec39025) — tailnet_test.go:153 (as merged): not within 1m0s: the door comes up once control grants Funnel again
  status: killed
- D39: the page a moment is on is told by taking four fixed hours off it, so for the hour after the cut on a spring change's morning, and the hour before it on a fall change's, DayOf names a page whose range does not hold the moment: today's page, the heard days and the brief's first day are a page off for that hour
  kill_test: tests/api/day_test.go TestDayOfIsThePageThatHoldsTheMoment (tests/demons/n.api-D39.patch: DayOf as the moment less DayCut)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree with tests/demons/n.api-D39.patch; DayOf as 302d29d has it is the same line) — day_test.go:37: America/Chicago: 2027-03-14 04:00 CDT is put on page 2027-03-13, which runs 2027-03-13 04:00 CST to 2027-03-14 04:00 CDT
  status: killed
- D40: a search hit carries no page, or its calendar date with no cut, so the app, which holds no cut of its own, opens the day after for a hit landed before 4 am
  kill_test: tests/api/day_test.go TestSearchHitNamesItsPage (tests/demons/n.api-D40.patch: a hit's day as its calendar date in the owner's zone)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree with tests/demons/n.api-D40.patch) — day_test.go:78: the hit at 2026-11-15T09:30:00Z is on page 2026-11-15, want 2026-11-14
  status: killed
- D41: DayRange reads a page's date in the owner's zone, where a date whose midnight a clock change skips reads as the day before, so in a zone whose clocks move at midnight the page asked for by that date is the page before it: the day's page and today's show the wrong rows, and a replay hashes one page twice
  kill_test: tests/api/day_test.go TestDayOfIsThePageThatHoldsTheMoment (tests/demons/n.api-D41.patch: DayRange's date parsed in the owner's zone)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree with tests/demons/n.api-D41.patch; DayRange as v0.1.3 and 7e31c56 have it reads the same) — day_test.go:37: America/Santiago: 2027-09-05 04:00 -03 is put on page 2027-09-05, which runs 2027-09-04 04:00 -04 to 2027-09-05 04:00 -03
  status: killed

## clauses
- [ADVISORY] origin: derived — Settings → Model's role choice and a deployed model switch from the brief (n.ops) are one call, api.SelectModel (ModelRoute, then SetRole): main takes the main route's place and the fallback stays; the brief's switch is api.ModelSwitcher (SelectModel with role main, then the loop's wake), which main.go hands the brief as it is and the test runs (D10); GET /v1/week passes each brief item through whole with the owner's last decision as its state, `link` (an approved change's hands-on link, which the archive opens with the open circle, n.ops D27) among its fields (D11) (kill_test: tests/ops/brief_test.go TestModelSwitchReplayedFirst; tests/api/app_data_test.go TestBriefDecisionsAreSigned)
- [BINDING] origin: derived — every body is read exactly as API.md names it: a body naming a field its endpoint does not read is refused whole (400) before anything is taken (D7) kill_test: tests/api/app_data_test.go TestBodyNamingAnUnreadFieldIsRefused
- [BINDING] origin: derived — a deploy names exactly one of a ready brief item or a candidate (an absolute path or an https URL), checked while the owner's signed request is open; one the server cannot act on is refused (400), never taken and dropped (D6) kill_test: app/test/seams/test_app_to_api_test.dart
- [BINDING] origin: derived — a tap's stretch is found by its id, never by comparing times as text (D5) kill_test: tests/api/app_data_test.go TestTapCarriesItsStretch
- [BINDING] origin: derived — POST /v1/omi/state is read as API.md types it, every field required: battery -1 to 100 (the Battery Service's level, Zephyr refusing more), charging true, false or null and present (json.RawMessage, D19), waiting_files 0 or more, the DIS model and firmware strings at most 512 characters (a GATT value's 512 octets, Bluetooth Core Vol 3 Part F 3.2.9); anything else is refused whole and keeps nothing (D9) (kill_test: tests/api/omi_test.go TestOmiStateRefusesBadValues)
- [BINDING] origin: derived — the server keeps the app's last Omi report (POST /v1/omi/state, with the Omi's DIS model) with the state it means and when it came, and answers each POST with that kept state (D20); Server.Omi gives it beside GET /v1/firmware's body (one shape, packageJSON) as the omi skill's live state, each null when there is none (kill_test: tests/api/omi_test.go TestOmiLiveState)
- [BINDING] origin: derived — GET /v1/firmware's body, and so the live state's firmware_package, carries "bootloaders": the package's JSON's list (firmware.Meta.Bootloaders, each a SHA-256 in 64 lowercase hex characters, a JSON naming anything else no package), every one in its order, and [] for a JSON naming none, never null or absent (D21) (kill_test: tests/api/firmware_test.go TestFirmwareServedAsTheReleaseCarries, TestFirmwareNamingNoBootloaderServesEmptyList; tests/api/omi_test.go TestOmiLiveState)
- [BINDING] origin: derived — GET /v1/firmware?bootloader=<digest> answers 200 with that body only when the release carries a package and the digest is one of its bootloaders (as Omi's app sends bootloader_sha256 with its lookup, Omi_CV1_v3.0.26 app/lib/backend/http/api/device.dart latestFirmwareVersionUri); every other request (no parameter, as an app built before the gate sends, a malformed digest, one the package does not name, a package naming none) gets the answer of a release carrying no package, byte for byte, from the one place that writes it (firmwarePackage), so the server, which updates by itself while the app is installed by hand, offers a package to no app that does not check the pendant's bootloader (D22); GET /v1/firmware/images/{n}?bootloader=<digest> passes the same gate (named), so an offer an earlier release made an app built before the gate fetches no image of this one (D24); the live state's firmware_package does not depend on the digest; a release whose JSON names a malformed bootloader carries no package, whatever an earlier one laid (D23) (kill_test: tests/api/firmware_test.go TestFirmwareOfferedOnlyToANamedBootloader, TestReleaseWithMalformedBootloadersServesNone, TestReleaseWithoutPackageServesNone)
- [BINDING] origin: derived — GET /v1/open is the open questions, the drafts waiting for the owner's word (read off drafts_waiting by name) and the kept orders, or 500 when any of those reads fails: never an empty list in a failure's place (D12) (kill_test: tests/api/app_data_test.go TestOpenFailsLoudly)
- [BINDING] origin: derived — a page holds what was made from its cut, its first second included: the cut is compared with kept times as text written with all nine of RFC3339Nano's digits (bound()), which sorts before every time of its second and after the second before (D13) kill_test: tests/api/projection_test.go TestPageHoldsItsFirstSecond
- [BINDING] origin: derived — a day page shows each heard row by its newest reading alone (a row a newer reading covers is not on it, the newer reading is), in the order of their times, not of their ids (D16), for kept times of every width, ties in id order, whatever their sources, ends and landed times: ordered by the kept time without its Z, never by it as text, then by id (D17, D18); and its read grows no faster than the log of the rows, newer readings among them, the store holds (kit.Flat): its rows come off heard's at index as a range, each probing heard_covers once, and only the page's own rows are sorted (D14, D15); search, which reads every row, lists the covered rows once instead (kill_test: tests/api/page_flat_test.go TestPageHeardFlat)
- [BINDING] origin: derived — the door's listener follows the store: doorSync, run from start, the signed open, NodeChanged and Renew, brings it up while a door is open and down while none is; the node call that opens it (FunnelDoor) runs outside doorMu, one at a time under doorSyncMu, and the listener is installed only after the store is read again under doorMu (one opened for a door closed meanwhile is closed unused); close revokes the door and takes the listener down in one hold of doorMu; the setup card and a close never wait on a listener being opened, a signed open can (G337) (D27, D37) (kill_test: tests/api/funnel_test.go TestDoorListenerFollowsTheStore; tests/api/door_test.go TestDoorListenerOnlyWhileOpen)
- [BINDING] origin: derived — the door card's refusal word is read from the node's status by the checks tsnet v1.106.1's ListenFunnel runs, never from an error's text: not running `no tailnet`, no `https` node cap `https off`, no `funnel` node cap `no funnel` (a Headscale tailnet, G296), 443 outside the funnel ports `port refused`, no certificate domain `https off`, anything else ListenFunnel refuses `funnel refused`; a refused open still answers 200 with url ""; a door open but refused is tried again on the IPN bus's SelfChange or PeersChanged, on open and at the night's page cut (D38) (kill_test: tests/api/funnel_test.go TestFunnelRefusalWords; tests/api/tailnet_test.go TestFunnelOnTestControl)
- [BINDING] origin: derived — G302: the door's certificate pair is asked for when the Funnel listener opens and at the night's page cut (4 am, the backup loop's own tick, ops.Backup.Cut calling Server.Renew whether or not backups are set): CertPair with no minimum, then CertPair with a third of the certificate's lifetime as its minimum validity, tsnet's own renewal point by expiry (feature/acme/cert.go:249), so a renewal that is due runs in the call and its failure is seen; a failure puts `certificate failed` on the card with the URL kept and raises one question, kept in the setting door_cert_raised across restarts, cleared by a renewal that passes (D28, D29) (kill_test: tests/api/door_test.go TestDoorCertRenewedOnTick, TestDoorCertFailureToldOnce)
- [BINDING] origin: derived — G303: the box's own node key expiry and the phone node's are read from the node's status when the node comes up, on the IPN bus's SelfChange or PeersChanged, and at the night's page cut; the phone's node is the tailnet peer whose address a paired device's authenticated requests last came from; each finite expiry is raised once, kept in the setting tailnet_key_raised:<stable node id> across restarts, and cleared only once that node shows no expiry (D30) (kill_test: tests/api/keys_test.go TestKeyExpiryRaisedOnce)
- [BINDING] origin: derived — PL-03: DayOf(t) is the page whose DayRange holds t, for every minute of a morning the zone's clocks moved, in the small hours or at midnight; both read core's one cut, and a page's date is counted in UTC (D39, D41) (kill_test: tests/api/day_test.go TestDayOfIsThePageThatHoldsTheMoment)
- [BINDING] origin: derived — PL-03: every hit of `GET /v1/search` carries `day`, the page it is on by core's one cut in the owner's zone; the app opens the day as named (D40; n.app D59) (kill_test: tests/api/day_test.go TestSearchHitNamesItsPage)

## open gaps
- G010 — license choice
- G244 — kept times differ in width; compared as text they misorder within a second
- G255 — search's read and naming a voice walk every row with the list of newer readings; no test holds their cost
- G285 — the setup cards' Omi status reads the kept level whatever the charging status
- G294 — the door's auth form: a static bearer header, no OAuth
- G296 — Headscale has no Funnel, so no door
- G302 — a Funnel-only listener gets no background certificate renewal at the pinned version
- G303 — tailnet key expiry for the box and the phone
- G337 — a signed open of the door can wait behind a Funnel listener still coming up
- G311 — public exposure that remains: the TLS handshake and the node's name in certificate transparency logs
- G312 — tsnet's client diagnostics, as tsnet sends them by default
- G314 — version skew between app and server
