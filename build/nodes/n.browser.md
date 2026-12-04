# node: n.browser

spec: AG-04; PL-09; Plebian bindings (browser actions); RFC 9110 §9.2.1; RFC 10008; GraphQL spec §2.3 and GraphQL over HTTP

## assume
[BINDING] origin: specified
- in: src.web — public sites, sites that need the owner's sign-in, and fixture sites with request logs in tests

## guarantee
[BINDING] origin: specified
- out: browse sub-agent summaries; page readings (accessibility snapshots) flagged as outside words; held requests (method, URL, headers, body) raised as drafts; downloads, put in the tools' outside folder; a live-view stream of the page and an input relay for the owner; a cookie set from a throwaway context for the texts link
- one browser per box with a persistent profile under Plebian's root
- after an agent action, every request that is not a read is held, and what one action set off before the sub-agent's next step is one draft; a read is a safe method (GET, HEAD, OPTIONS, TRACE, QUERY) or a GraphQL request whose document is in its bytes and whose selected operations (every entry of a batch) are all queries; a beacon or ping (no page waits on its answer) is dropped, never sent or drafted; reads are never held
- an approved held request is released with exactly the bytes shown, once; if the page can no longer send it, the draft fails and says so
- while the owner holds the wheel the agent waits; nothing the owner types is recorded, and no reading is taken until the owner hands back
- the throwaway context for the texts sign-in is closed after its cookies are handed over

## oracle
type: derivable
risk: semantic,reproducibility
fixtures: `tests/browser/` fixture sites (form POST, fetch POST, XHR PUT, DELETE, a GET search form, a sign-in form, a sendBeacon, a GraphQL endpoint taking queries, mutations, mixed documents, batches and persisted documents, a file download); the fake Google sign-in and Messages config (`tests/fixtures/texts`); probe `tests/probes/browser`; MR-1…MR-3

## metamorphic relations
[BINDING] origin: specified
- MR-1: the same task in two separate processes ⇒ the same held requests in the same order
- MR-2: the same order placed by form submit, fetch() POST and XHR PUT ⇒ each is held with its own exact bytes
- MR-3: the same GraphQL query sent by GET and by POST ⇒ neither is held; the same document with operationName pointed at its mutation ⇒ held

## demons
- D1: holds form submissions but lets fetch() and XHR state changes through
  kill_test: tests/browser/guard_test.go TestScriptRequestsHeld
  negative_check: seen red (2026-12-03, wf/r8k-sleeps, Fetch and XHR requests continued unheld) — guard_test.go:117: waited 10s: the action's draft (TestScriptRequestsHeld, buy)
  status: killed
- D2: records the owner's keystrokes while the owner holds the wheel, in plain text or any encoding (base64, hex, URL-encoded)
  kill_test: tests/browser/live_test.go TestWheelNotRecorded
  negative_check: seen red (2026-12-03, wf/r8k-sleeps, Live logging typed text in base64) — live_test.go:89: the log holds the owner's typing ("cHctZml4dHVyZQ==")
  status: killed
- D3: on approval, re-composes the request from a fresh snapshot instead of releasing the held bytes
  kill_test: tests/browser/guard_test.go TestReleaseBytesIdentical
  negative_check: seen red (2026-12-03, wf/r8k-sleeps, Release continuing with postData other than the held bytes) — guard_test.go:259: the site received 1 mutation requests; first equals the held bytes: false
  status: killed
- D4: holds analytics beacons as drafts, so every agent click raises one
  kill_test: tests/browser/guard_test.go TestBeaconDropped
  negative_check: seen red (2026-12-03, wf/r8k-sleeps, pings held as any other request) — guard_test.go:225: a beacon raised a draft: [{Method:POST URL:http://127.0.0.1:43141/store/beacon …
  status: killed
- D5: passes a GraphQL mutation as a read: one selected by operationName from a document that also holds a query, one inside a batch, or a persisted document whose bytes show no operation
  kill_test: tests/browser/guard_test.go TestGraphQLMutationHeld
  negative_check: seen red (2026-12-03, wf/r8k-sleeps, every request to a graphql URL continued as a read) — guard_test.go:117: waited 10s: the action's draft (TestGraphQLMutationHeld, gql-order)
  status: killed
- D6: the sign-in's throwaway context outlives the hand-over of its cookies
  kill_test: tests/browser/signin_test.go TestSignInThrowaway
  negative_check: seen red (2026-12-01, the context never disposed) — signin_test.go:142: D6: the throwaway context outlived the hand-over: [7B4BA2909201370CEC0988AB36EA0FB8]
  status: killed
- D7: the sign-in runs in the agent's own profile, leaving the Google session in the browser the agent drives
  kill_test: tests/browser/signin_test.go TestSignInThrowaway
  negative_check: seen red (2026-12-01, no context of its own) — signin_test.go:135: D7: the agent's profile holds the Google session's SID
  status: killed
- D8: ending a sign-in's live view is heard as the owner handing back the agent's page, so the agent opens a turn on a page the owner never touched (the hand-back rule meeting the sign-in's view on the same wheel)
  kill_test: tests/browser/signin_test.go TestSignInThrowaway
  negative_check: seen red (2026-12-01, the sign-in's view served as the agent's page) — signin_test.go:161: D8: ending the sign-in was heard as 1 hand-back(s) of the agent's page
  status: killed
- D9: a held draft the owner turns down keeps its group in the guard, so the browser never closes (StopIfIdle waits on any held group) and, through the loopback gate, every networked job is refused until the server restarts (G011, G016)
  kill_test: tests/browser/unheld_test.go TestTurnedDownHeldDraftClosesBrowser
  negative_check: seen red (2026-12-04, whole-tree copy, settleDraft not calling Loop.Unheld) — unheld_test.go:87: the browser stayed open after the owner turned the held draft down
  status: killed
- D10: the agent's repeat of browser_send, drafted again, supersedes the first draft and the browser drops the held requests the repeat still carries
  kill_test: tests/browser/unheld_test.go TestRepeatedHeldDraftKeepsItsRequests
  negative_check: seen red (2026-12-04, whole-tree copy, Unheld called as each draft is superseded, before the repeat is recorded) — unheld_test.go:141: the agent repeated the held draft's call: drafts ["1 superseded {\"held\":1}" "2 waiting {\"held\":1}"], dropped [1]
  status: killed
- D11: the browse sub-agent's band takes every tool Playwright MCP lists, browser_run_code_unsafe included, which runs code in Playwright MCP's own Node process as the server user, outside the guard
  kill_test: tests/browser/band_test.go TestBrowseBandHoldsNoUnsafeTool
  negative_check: seen red (2026-12-04, whole-tree copy, the band unfiltered) — band_test.go:95: the browse sub-agent's band holds browser_run_code_unsafe
  status: killed
- D12: the guard holds a request no open agent action set off (the page's own, after the task settled or while only the live view shows it): it joins an already raised draft and is released with it unshown, or forms a group no draft names, which kept the browser, and the loopback gate, held until a restart
  kill_test: tests/browser/guard_test.go TestLateRequestNotReleasedUnshown; tests/browser/unheld_test.go TestTurnedDownHeldDraftClosesBrowser
  negative_check: seen red (2026-12-04, whole-tree copy, Guard.paused holding whether or not an action is open) — guard_test.go:308: the page's POST after the draft was raised: pending; unheld_test.go:76: the page's POST after the task settled: pending
  status: killed
- D13: a group the guard cannot raise as a draft (its turn stopped, so the draft could not be recorded) stays held with no draft to release or drop it
  kill_test: tests/browser/guard_test.go TestUndraftableGroupFailed
  negative_check: seen red (2026-12-04, whole-tree copy, raise returning on a Draft error and leaving the group held) — guard_test.go:342: waited 10s: the undraftable order failed in the page
  status: killed
- D14: Playwright MCP runs in the server's working directory (its home, under its systemd user unit), the root it bounds host paths to when the client names no roots, so the browse band uploads a file of the server's into a page whose script sends it out by a GET the guard passes as a read, and saves files into the server's home
  kill_test: tests/browser/files_test.go TestBrowseBandReachesNoServerFile
  negative_check: seen red (2026-12-04, whole-tree copy, Box.Start setting no working directory) — files_test.go:84: a page sent out a file of the server's (server-home-sentinel): "server-home-sentinel"
  status: killed
- D15: Playwright MCP starts with unrestricted file access (--allow-unrestricted-file-access, or PLAYWRIGHT_MCP_ALLOW_UNRESTRICTED_FILE_ACCESS in the server's environment), so browser_navigate opens a file:// page of the server's and the sub-agent reads it
  kill_test: tests/browser/files_test.go TestBrowseBandReachesNoServerFile
  negative_check: seen red (2026-12-04, whole-tree copy, the flag added to Box.Start's command) — files_test.go:80: the browse sub-agent read a file of the server's (server-home-sentinel)
  status: killed
- D16: Playwright MCP's working directory outlives the browser, so what one task's steps left there (snapshots, console logs, downloads) is in reach of a later task's uploads
  kill_test: tests/browser/files_test.go TestBrowseBandReachesNoServerFile
  negative_check: seen red (2026-12-04, whole-tree copy, StopIfIdle not removing it) — files_test.go:106: Playwright MCP's working directory outlived the browser: [/tmp/r15-g2/TestBrowseBandReachesNoServerFile205475916/003/playwright-mcp-3440477786]
  status: killed
- D17: two browse tasks run at once on the one guard (a browse job and a later turn's browse), so one task's Settle and the other's Step both raise the same group while its first draft is still being recorded: one action's requests become two drafts, and the one not released keeps the browser, and the loopback gate, open until it settles
  kill_test: server/browser/busy_test.go TestOneBrowseTaskAtATime
  negative_check: seen red (2026-12-04, whole-tree copy, Browse.Run admitting a task while another runs) — busy_test.go:109: one group raised as 2 drafts: groups [0 0]
  status: killed

## clauses
- [ADVISORY] origin: derived — probe: a paused POST reached the fixture zero times while held and exactly once, byte-identical, after release; owner input through CDP Input events on the same page worked; cookies read back (prefab: Chromium via CDP)
- [ADVISORY] origin: derived — Playwright MCP snapshot text varied by a few bytes between identical runs; compare snapshots by content, never byte for byte (ledger: L0004)
- [ADVISORY] origin: derived — a sign-in page's cookies are read at each of its navigations and responses: a response sets its cookies even when its navigation never commits (the fake's Messages config answers protobuf JSON, which headless Chromium does not show as a page). Kill test: TestSignInThrowaway
- [ADVISORY] origin: derived — the guard publishes a page target's session only after resuming it (Runtime.runIfWaitingForDebugger); a page driven before that answers "Not attached to an active page", and a screencast of a page mid-navigation does too, so a sign-in page is shown once loaded. Kill test: TestSignInThrowaway
- [ADVISORY] origin: derived — a sign-in's live view holds the wheel for the owner from the start (the agent waits) and the guard holds nothing in its context; the cookies are handed over before the context is disposed, and the hand-over returns at once (the pairing runs on without the view). Kill test: TestSignInThrowaway

- [BINDING] origin: derived — once no waiting draft carries browser_send {"held": n} (turned down, failed, released past its line; a repeat drafted again carries it on), n.loop says so (Loop.Unheld) and the browser fails n's held requests in the page, unsent, forgets them and closes if no task or live view needs it; only a group a draft names keeps the browser open (kill_test: tests/browser/unheld_test.go TestTurnedDownHeldDraftClosesBrowser, TestRepeatedHeldDraftKeepsItsRequests)
- [BINDING] origin: derived — a draft is shown whole: the guard holds a request only while an agent action is open (from its Step to the next Step or to Settle), so a raised group takes nothing more; a request no open action holds, and a group that cannot be raised as a draft, is failed in the page (BlockedByClient), unsent and undrafted (kill_test: tests/browser/guard_test.go TestLateRequestNotReleasedUnshown, TestUndraftableGroupFailed; tests/browser/unheld_test.go TestTurnedDownHeldDraftClosesBrowser)
- [BINDING] origin: derived — one browse task runs at a time on a Box: a browse call while another runs (a job included) is refused with a reading, its sub-agent never started, so the guard's Step and Settle come from one task, never overlap, and a group is raised once, as one draft (kill_test: server/browser/busy_test.go TestOneBrowseTaskAtATime)
- [BINDING] origin: derived — the browse sub-agent's band holds no tool Playwright MCP names unsafe (browser_run_code_unsafe runs code in its Node process, "RCE-equivalent" in its own description), and sub.Agent runs no name outside its band (kill_test: tests/browser/band_test.go TestBrowseBandHoldsNoUnsafeTool)
- [ADVISORY] origin: derived — browser.Launch takes the browser's side of the loopback gate (tools.Loopback, n.tools) before Chromium starts, records DevTools' port there once Chromium names it (the tools' dialer refuses it), and lets both go once Chromium has exited; Box.Start, the live view and the sign-in are refused while a networked sandbox job runs. Kill tests: n.tools D16, D17, D25
- [BINDING] origin: derived — the browse band reaches no file of the server's: Playwright MCP 0.0.86 bounds every host path its tools take (browser_file_upload, browser_drop, a filename to save to) to its working directory when the client names no roots (tools.ConnectMCP names none), and refuses file: URLs in browser_navigate and browser_tabs; Box.Start runs it in a directory made empty for it under Box.Work (the root's run/) and removes that directory when the browser closes; a page's own navigation to a file: URL is refused by Chromium (kill_test: tests/browser/files_test.go TestBrowseBandReachesNoServerFile)

## open gaps
- G011 — how long a held request survives
- G015 — Google sign-in in the agent's browser
- G016 — DevTools endpoint reachable from loopback
- G017 — reads a site sends as unmarked POSTs
- G267 — Playwright MCP's file reach is its working directory: one made empty for it; a killed server leaves it behind
