# node: n.browser

spec: AG-04; AG-03 (Outside folder); PL-09; Plebian bindings (browser actions); RFC 9110 §9.2.1; RFC 10008; GraphQL spec §2.3 and GraphQL over HTTP

## assume
[BINDING] origin: specified
- in: src.web — public sites, sites that need the owner's sign-in, and fixture sites with request logs in tests

## guarantee
[BINDING] origin: specified
- out: browse sub-agent summaries; page readings (accessibility snapshots) flagged as outside words; held requests (method, URL, headers, body) raised as drafts; downloads, put in the tools' outside folder; a live-view stream of the agent's page, across the browser's idle stop, and an input relay for the owner; a cookie set from a throwaway context for the texts link
- one browser per box with a persistent profile under Plebian's root, whose sign-ins (cookies with and without an expiry, local storage) outlast every close the box makes of the browser; a stop of the server while the browser is open, or the kill of a Chromium that does not exit when asked, may lose what a site set shortly before it
- after an agent action, every request that is not a read is held, and what one action set off before the sub-agent's next step is one draft; a read is a safe method (GET, HEAD, OPTIONS, TRACE, QUERY) or a GraphQL request whose document is in its bytes and whose selected operations (every entry of a batch) are all queries; a beacon or ping (no page waits on its answer) is dropped, never sent or drafted; reads are never held
- an approved held request is released with exactly the bytes shown, once; if the page can no longer send it, the draft fails and says so
- while the owner holds the wheel the agent waits; nothing the owner types is recorded, and no reading is taken until the owner hands back
- the throwaway context for the texts sign-in is closed after its cookies are handed over

## oracle
type: derivable
risk: semantic,reproducibility
fixtures: `tests/browser/` fixture sites (form POST, fetch POST, XHR PUT, DELETE, a GET search form, a sign-in form, a sendBeacon, a GraphQL endpoint taking queries, mutations, mixed documents, batches and persisted documents, a file download, and a statement whose download name the page picks: the invoice's own over other bytes, or one that tries to leave its folder); the fake Google sign-in and Messages config (`tests/fixtures/texts`); probe `tests/probes/browser`; MR-1…MR-3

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
- D17: downloads are left to Chromium and Playwright MCP: attached with noDefaults, Playwright MCP sets no download behaviour on the default context, so Chromium writes a download under the page's name into its own Downloads folder (the profile, HOME) and nothing reaches the outside folder or the step's reading
  kill_test: tests/browser/download_test.go TestBrowseDownloadsIntoOutside
  negative_check: seen red (2026-12-04, whole-tree copy, Guard.downloadBehavior setting nothing) — download_test.go:96: step 2's reading names no file in the outside folder for the invoice
  status: killed
- D18: a download is put under the name the page suggested alone (outside/<name>), so a later download the page names the same overwrites an earlier one's bytes
  kill_test: tests/browser/download_test.go TestBrowseDownloadsIntoOutside
  negative_check: seen red (2026-12-04, whole-tree copy, the put keyed by the suggested name without its guid folder) — download_test.go:104: the invoice at outside/INV-0042.pdf does not hold the downloaded bytes (<nil>)
  status: killed
- D19: the guard sets the download behaviour of the default context only, so in a context Playwright MCP makes (browser_tabs isolatedContext) Playwright's own behaviour holds: the download is written into Playwright MCP's working directory, where the band's uploads reach it, and never put
  kill_test: tests/browser/download_test.go TestBrowseDownloadsIntoOutside
  negative_check: seen red (2026-12-04, whole-tree copy, no setDownloadBehavior at a page's attach) — download_test.go:96: step 5's reading names no file in the outside folder for the statement under a name that tries to leave
  status: killed
- D20: the browser's own copy of a download outlives the browser (the guard's folder in the profile not removed at close)
  kill_test: tests/browser/download_test.go TestBrowseDownloadsBounded
  negative_check: seen red (2026-12-04, whole-tree copy of 0dda19a, StopIfIdle not removing the guard's Downloads folder) — download_test.go:262: the browser's download folder outlived it: []; TestBrowseDownloadsIntoOutside, where it was first seen red (download_test.go:123, a download's bytes remain outside the outside folder), passes with it since a download's copy is removed once read (D27): its walk finds no bytes in the folder left behind
  status: killed
- D21: a download's events, each handled on its own goroutine (cdp.go read), are heard out of order (its end, then the inProgress that preceded it, then its beginning) and the late inProgress overwrites the end, so the download is never put and every later step waits for it
  kill_test: server/browser/download_test.go TestDownloadEventsInAnyOrder
  negative_check: seen red (2026-12-04, whole-tree copy, every progress state recorded and a download taken only on completed or canceled, as at e49967f) — download_test.go:20: a completed download heard out of order is not said: state "inProgress", kept [], arriving ["downloading INV-0042.pdf: still arriving; a later step says where it is kept"]
  status: killed
- D22: a download is measured only once it ends, so one the page streams without end grows on the disk without bound
  kill_test: tests/browser/download_test.go TestBrowseDownloadsBounded
  negative_check: seen red (2026-12-04, whole-tree copy, no Browser.cancelDownload on a downloadProgress past maxDownload) — download_test.go:242: a download growing past the bound was not canceled as it arrived (sent 268435456 of 268435456, cut false)
  status: killed
- D23: a step waits for every download it set off for as long as its call lasts, so a page that sends a download slowly holds the step, the open browser and the loopback gate as long as it likes
  kill_test: tests/browser/download_test.go TestBrowseDownloadsBounded
  negative_check: seen red (2026-12-04, whole-tree copy, Downloaded's wait bounded by its call's context alone) — download_test.go:246: a step waited on a download still arriving instead of naming it (sent 300 bytes)
  status: killed
- D24: what became of a download set off while no browse task ran (the live view, a sign-in) is read by the next browse task's step as its own
  kill_test: tests/browser/download_test.go TestBrowseDownloadsBounded
  negative_check: seen red (2026-12-04, whole-tree copy, nothing forgotten as a browse task starts) — download_test.go:253: request 1 reads a download set off before the task as the task's
  status: killed
- D25: two browse tasks run at once on the one guard (a browse job and a later turn's browse), so one task's Settle and the other's Step both raise the same group while its first draft is still being recorded: one action's requests become two drafts, and the one not released keeps the browser, and the loopback gate, open until it settles
  kill_test: server/browser/busy_test.go TestOneBrowseTaskAtATime
  negative_check: seen red (2026-12-04, whole-tree copy, Browse.Run admitting a task while another runs) — busy_test.go:109: one group raised as 2 drafts: groups [0 0]
  status: killed
- D26: each download is bounded alone, so a page that sets off downloads without end (a few per load, then loads itself again), each under the bound, has every one put, and one browser session fills the outside folder, which nothing prunes
  kill_test: tests/browser/download_test.go TestBrowseDownloadsSessionBound
  negative_check: seen red (2026-12-04, whole-tree copy, Guard.count checking the download's own bytes alone, n > MaxDownload, as at 6ec4949) — download_test.go:367: one browser session put 117440536 bytes into the outside folder, past 67108864 (541 downloads set off, 7 kept)
  status: killed
- D27: the browser's copy of a download stays in the profile's Downloads folder until the browser closes, so while a live view or a long task holds the browser open every download is on disk twice
  kill_test: tests/browser/download_test.go TestBrowseDownloadsSessionBound
  negative_check: seen red (2026-12-04, whole-tree copy, keep not removing the copy it read) — download_test.go:339: a download said to be kept is still in the browser's download folder while the browser is open: [/tmp/dl3-w/b27/TestBrowseDownloadsSessionBound168295901/001/profile/Downloads/c1300c9e-5127-49b9-99bc-89854c52e0b8]
  status: killed
- D28: a cancel sent at the task's end wins over the end Chromium said: its why is read before the download's state, or it records the download canceled once Chromium answered (Chromium answers a cancel of a completed download with no event), so a download whose whole file is on disk is said canceled and not put
  kill_test: server/browser/download_test.go TestCompletedDownloadBeatsLateCancel
  negative_check: seen red (2026-12-04, whole-tree copy, keep reading why before the state, as at 6ec4949) — download_test.go:104: a download Chromium completed, heard while the cancel was in flight, was not put: ["download statement-g1.pdf was not kept: still arriving when the task ended; canceled"]; download_test.go:104: a download Chromium completed, heard after Chromium answered the cancel, was not put: ["download statement-g2.pdf was not kept: still arriving when the task ended; canceled"]; the other (cancel recording the download canceled once Chromium answered, as at 6ec4949) — download_test.go:104: a download Chromium completed, heard after Chromium answered the cancel, was not put: ["download statement-g2.pdf was not kept: still arriving when the task ended; canceled"]
  status: killed
- D30: a canceled download gives its bytes back as the cancel is sent, and its later progress is not counted, so a download Chromium writes on after answering the cancel (a cancel answered ok and not performed) arrives outside the session's sum and the next download is not canceled
  kill_test: server/browser/download_test.go TestCanceledDownloadCountsUntilItEnds
  negative_check: seen red (2026-12-04, whole-tree copy, download.go as at 1281621: cancel giving the bytes back, progressed skipping a download with a why) — download_test.go:133: a canceled download still heard arriving is not counted: the sum 1 (want 67108867), the next download canceled ""
  status: killed
- D31: the browser's idle stop loses the agent's page: a browse task ends, the browser closes, and the live view the owner opens from that step starts a new browser on a blank page, so the owner's keys reach no page and the sign-in never happens (A12 red since a79f8de, "signed in false, frames 1")
  kill_test: tests/browser/reopen_test.go TestLiveViewReopensAgentsPage
  negative_check: seen red (2026-12-04, d44087e's server/browser under the test, the fault itself) — reopen_test.go:154: waited 10s: the owner's sign-in in the live view to reach the store; seen red (2026-12-04, whole-tree copy, Box.Live starting the browser with reopen off) — reopen_test.go:154: waited 10s: the owner's sign-in in the live view to reach the store
  status: killed
- D32: the live view of a browser it starts is served while the agent's page is still loading again, so the owner's first keys, sent at once, land in no field
  kill_test: tests/browser/reopen_test.go TestLiveViewReopensAgentsPage
  negative_check: seen red (2026-12-04, whole-tree copy, Guard.reopen sending Page.navigate without waiting for the load, 3 runs of 3) — reopen_test.go:154: waited 10s: the owner's sign-in in the live view to reach the store
  status: killed
- D33: the live view loads the remembered page again on a browser that is already open (a task running, a draft holding it), so the agent's page as it stands is replaced and the site gets a request nobody asked for
  kill_test: tests/browser/reopen_test.go TestLiveViewOnOpenBrowserNotReloaded
  negative_check: seen red (2026-12-04, whole-tree copy, Box.start reopening whenever a page is remembered) — reopen_test.go:259: with the browser open, the live view loaded pages again: the first task's page 2 times in all, the store page 1 times in all
  status: killed
- D34: the browser closes by a kill of Chromium's group, before Chromium has written its cookie store and local storage, so what a sign-in in the live view set is gone at the next start (G274, the fault at 9879a7c)
  kill_test: tests/browser/keep_test.go TestSignInKeptAcrossClose, TestStorageKeptAcrossClose
  negative_check: seen red (2026-12-04, 9879a7c's guard.go and browse.go under the tests, the fault itself, the close at once after the sign-in) — keep_test.go:126: the browse task after the live view closed reached the account page without the sign-in's session: cookies on the account page's requests ["f57639d7759e166f9622647a767b7095" ""], the sign-in's "f57639d7759e166f9622647a767b7095"; keep_test.go:202: start 1 after the close: the read page's request "/keep/read " (want expiring=e1 and session=s1), its local storage read "local storage: null"; seen red (2026-12-04, whole-tree copy, Chrome.Close killing the group before asking Chromium to exit) — keep_test.go:126: the browse task after the live view closed reached the account page without the sign-in's session: cookies on the account page's requests ["6aae87df52223b82a3a01cfc974ba58a" ""], the sign-in's "6aae87df52223b82a3a01cfc974ba58a"; keep_test.go:202: start 1 after the close: the read page's request "/keep/read " (want expiring=e1 and session=s1), its local storage read "local storage: null"
  status: killed
- D35: the browser exits cleanly but starts without --restore-last-session, so Chromium drops the session cookies (no Expires, no Max-Age) at the next start, and a sign-in that sets only those (the fixture's, and many real ones) is lost at every close
  kill_test: tests/browser/keep_test.go TestSignInKeptAcrossClose, TestStorageKeptAcrossClose
  negative_check: seen red (2026-12-04, whole-tree copy, Launch without --restore-last-session) — keep_test.go:126: the browse task after the live view closed reached the account page without the sign-in's session: cookies on the account page's requests ["e15e23480bbe5eaeeb3c8a8cbe02e1db" ""], the sign-in's "e15e23480bbe5eaeeb3c8a8cbe02e1db"; keep_test.go:202: start 1 after the close: the read page's request "/keep/read expiring=e1" (want expiring=e1 and session=s1), its local storage read "local storage: l1"
  status: killed
- D36: a start keeps the last session's files, so --restore-last-session opens the last browser's tabs again: the sites they show hear the box unasked and the agent's tabs pile up start after start
  kill_test: tests/browser/keep_test.go TestStartRestoresNothing
  negative_check: seen red (2026-12-04, whole-tree copy, Launch not removing Default/Sessions*) — keep_test.go:258: start 1 after a close opened the pages ["http://127.0.0.1:40929/keep/read" "http://127.0.0.1:40929/keep/set" "about:blank"], not one blank page
  status: killed
- D37: the close waits for Chromium's own exit and never kills it, so a Chromium that does not answer outlives the close and holds the profile and the loopback gate
  kill_test: tests/browser/keep_test.go TestUnansweringChromeKilled
  negative_check: seen red (2026-12-04, whole-tree copy, Chrome.Close returning after the clean wait without the kill) — keep_test.go:318: the stopped Chromium (2489) still runs after the close: <nil>
  status: killed

## clauses
- [ADVISORY] origin: derived — probe: a paused POST reached the fixture zero times while held and exactly once, byte-identical, after release; owner input through CDP Input events on the same page worked; cookies read back (prefab: Chromium via CDP)
- [ADVISORY] origin: derived — Playwright MCP snapshot text varied by a few bytes between identical runs; compare snapshots by content, never byte for byte (ledger: L0004)
- [ADVISORY] origin: derived — a sign-in page's cookies are read at each of its navigations and responses: a response sets its cookies even when its navigation never commits (the fake's Messages config answers protobuf JSON, which headless Chromium does not show as a page). Kill test: TestSignInThrowaway
- [ADVISORY] origin: derived — the guard publishes a page target's session only after resuming it (Runtime.runIfWaitingForDebugger); a page driven before that answers "Not attached to an active page", and a screencast of a page mid-navigation does too, so a sign-in page is shown once loaded. Kill test: TestSignInThrowaway
- [ADVISORY] origin: derived — Playwright MCP 0.0.86 attaches over CDP with noDefaults (coreBundle.js createCDPBrowser), so it sets no download behaviour on the default context (acceptDownloads internal-browser-default, CRBrowserContext.initialize) and reports nothing of a download there; Chromium then writes it under the page's name into $HOME/Downloads, the profile (Launch sets HOME). In a context it makes (browser_tabs isolatedContext) it sets allowAndName into <working directory>/.playwright-mcp/traces and saves a copy as .playwright-mcp/<name> ("Downloaded file … to …"). The guard's setDownloadBehavior at each page's attach comes after Playwright's at the context's creation, so it holds (TestBrowseDownloadsIntoOutside, D19)
- [ADVISORY] origin: derived — a sign-in's live view holds the wheel for the owner from the start (the agent waits) and the guard holds nothing in its context; the cookies are handed over before the context is disposed, and the hand-over returns at once (the pairing runs on without the view). Kill test: TestSignInThrowaway

- [BINDING] origin: derived — once no waiting draft carries browser_send {"held": n} (turned down, failed, released past its line; a repeat drafted again carries it on), n.loop says so (Loop.Unheld) and the browser fails n's held requests in the page, unsent, forgets them and closes if no task or live view needs it; only a group a draft names keeps the browser open (kill_test: tests/browser/unheld_test.go TestTurnedDownHeldDraftClosesBrowser, TestRepeatedHeldDraftKeepsItsRequests)
- [BINDING] origin: derived — a draft is shown whole: the guard holds a request only while an agent action is open (from its Step to the next Step or to Settle), so a raised group takes nothing more; a request no open action holds, and a group that cannot be raised as a draft, is failed in the page (BlockedByClient), unsent and undrafted (kill_test: tests/browser/guard_test.go TestLateRequestNotReleasedUnshown, TestUndraftableGroupFailed; tests/browser/unheld_test.go TestTurnedDownHeldDraftClosesBrowser)
- [BINDING] origin: derived — one browse task runs at a time on a Box: a browse call while another runs (a job included) is refused with a reading, its sub-agent never started, so the guard's Step and Settle come from one task, never overlap, and a group is raised once, as one draft (kill_test: server/browser/busy_test.go TestOneBrowseTaskAtATime)
- [BINDING] origin: derived — the browse sub-agent's band holds no tool Playwright MCP names unsafe (browser_run_code_unsafe runs code in its Node process, "RCE-equivalent" in its own description), and sub.Agent runs no name outside its band (kill_test: tests/browser/band_test.go TestBrowseBandHoldsNoUnsafeTool)
- [ADVISORY] origin: derived — browser.Launch takes the browser's side of the loopback gate (tools.Loopback, n.tools) before Chromium starts, records DevTools' port there once Chromium names it (the tools' dialer refuses it), and lets both go once Chromium has exited; Box.Start, the live view and the sign-in are refused while a networked sandbox job runs. Kill tests: n.tools D16, D17, D25
- [BINDING] origin: derived — every file the browser downloads, in any context, is put into the tools' outside folder by the runner's put (tools.Job.Put through tools.Client.Do, as lookup's attachments), at outside/<guid>/<name>: the guard's own CDP session sets Browser.setDownloadBehavior (allowAndName into the profile's Downloads folder, events enabled) on the default context and on each page's context before the page runs, hears Browser.downloadWillBegin and downloadProgress, and puts each finished download in a folder named by Chromium's guid under the name Chromium suggested (a page's name made a plain file name by Chromium; the runner refuses a path that would leave the folder), so no name overwrites an earlier download; the step that set it off (or, while it still arrives, a later step) reads where it is, and the browse reading names every download of the task; the browser's copy is removed once it has been read for the put, kept or not, and what is left of a download (a cancel no context took) is removed with the folder when the browser closes, and that folder is emptied as it starts; without a runner, downloads are denied (kill_test: tests/browser/download_test.go TestBrowseDownloadsIntoOutside, TestBrowseDownloadsSessionBound)
- [BINDING] origin: derived — a page bounds neither the disk its downloads take nor how long a step waits for them: one browser session (from the guard's Watch to the browser's close) puts at most MaxDownload (64 MiB, G269) into the outside folder, whatever the page does, task or no task: one running sum holds the bytes of the downloads kept and still arriving (each at the largest of its received and announced bytes heard), a download whose downloadProgress takes the sum past MaxDownload is canceled as it arrives (Browser.cancelDownload) and a completed one that would is not kept, by one check that bounds one download and the session alike; a canceled download stays in the sum, growing as it is heard to and not canceled again, until Chromium says its end; a download not kept gives its bytes back at its end; the reading says why a download was not kept ("past the 67108864 bytes one browser session puts into the outside folder"); a step waits at most downloadWait for the task's downloads still arriving (every one begun since the task started, an earlier step's included), Playwright MCP's own wait for the responses to an action's requests when none is a navigation (waitForCompletion, 5e3 ms, coreBundle.js:66336; a navigation waits for load instead, 1e4 ms, :66323), and names one still arriving ("downloading <name>: still arriving"), said at a later step once kept; at the task's end, after Settle, what still arrives after the same wait is canceled and its end, which Chromium says (its canceled event; for a download already completed, its completed), is waited for at most downloadWait again, and the browse reading says what became of each; a download Chromium ended as completed, within the sum, is put whatever a cancel sent after it says; a download's events are heard in any order (each on its own goroutine) and only its first end counts; the guard reads and puts one download at a time; a download set off before a browse task (the live view, a sign-in) is put while the browser stays open but is not read as that task's; what a released draft's request is answered with is read by nothing: Send.Run closes the browser as Release returns unless a task, a live view or another held draft keeps it open, and the live view's close does the same, so a download that answer sets off, or one still arriving as the last live view closes, is put only if it ends before the browser closes, and is otherwise lost with its page (G269) (kill_test: tests/browser/download_test.go TestBrowseDownloadsBounded, TestBrowseDownloadsSessionBound; server/browser/download_test.go TestDownloadEventsInAnyOrder, TestCompletedDownloadBeatsLateCancel, TestCanceledDownloadCountsUntilItEnds)
- [BINDING] origin: derived — the live view shows the agent's page across the browser's idle stop: as the browser closes (StopIfIdle, every close) it reads the agent's page as the browser's target list names it (PageInfo: the guard lists only the agent's pages, never a sign-in's throwaway page) and keeps its address if it is http or https, in memory (a restart of the server forgets it); a live view of the agent's page that starts the browser anew opens that address on the browser's first tab and is served once it has loaded (Guard.load, as a sign-in page is shown), within the view request's own context; the navigation is a GET by the box, under the box's lock, so no browse task starts and no agent action is open while it loads, and what the page sets off that is not a read is failed in the page, unsent and undrafted; a live view of a browser already open shows the page as it stands, not loaded again; a sign-in's throwaway view and a browse task that starts the browser start on a blank page (kill_test: tests/browser/reopen_test.go TestLiveViewReopensAgentsPage, TestLiveViewOnOpenBrowserNotReloaded)
- [BINDING] origin: derived — the profile's sign-ins outlast every close the box makes: every close the box makes of the browser (StopIfIdle, and Box.Start's own failures) is Chrome.Close, which asks Chromium to exit (Browser.close over its DevTools endpoint), so Chromium writes its cookies and local storage into the profile first, and waits for that exit within CloseWait (10 s: the wait Close has had after its kill since f56821e, picked there from no source, now bounding the clean exit too; so StopIfIdle can hold the box's lock up to PageInfoWait + 2×CloseWait for a Chromium that does not answer); a Chromium that has not exited by then is killed with its group, losing what it had not written, and waited for within CloseWait again; the close returns once Chromium and every helper holding its stderr have exited, and only then is the loopback gate let go (Launch); Launch starts Chromium with --restore-last-session, which keeps the session cookies (no Expires, no Max-Age) of a clean exit, after removing the default profile's last-session files (Default/Sessions*), so a start opens one blank page, restores no tab and sends nothing until a page is opened; nothing of the profile's sign-ins is written by the box; a stop of the server (its shutdown closes nothing of the box, and systemd sends SIGTERM to the unit's whole control group, Chromium included) closes the browser without Browser.close, so what a site set shortly before it is lost (kill_test: tests/browser/keep_test.go TestSignInKeptAcrossClose, TestStorageKeptAcrossClose, TestStartRestoresNothing, TestUnansweringChromeKilled)
- [ADVISORY] origin: derived — seen on Chromium 158.0.8127.36 (Playwright's chromium-1243), amd64, on this box: a kill of the group at once after a sign-in keeps neither cookie kind nor local storage; SIGTERM to the browser process exits in about 20 ms and keeps nothing either, leaving the Singleton lock files; Browser.close exits in about 50 ms, removes the lock files, keeps cookies with Max-Age and local storage and drops session cookies at the next start; with --restore-last-session (or the pref session.restore_on_startup 1) it keeps session cookies too and restores the last tabs: removing Default/Sessions alone before the start still restored them, removing Default/Sessions and Default/Sessions_Encrypted left one blank page; a beforeunload handler, a request paused by Fetch (not sent) and a download still arriving each left Browser.close's exit as prompt; a start after a kill takes over the stale lock files. StopIfIdle's close over 12 closes took 19–27 ms (median 22 ms) by the kill and 52–81 ms (median 64 ms) by Browser.close; a SIGTERM to Chromium's process group (as systemd stops the unit) just after a page set a Max-Age cookie, a session cookie and local storage kept none of them at the next start, and the same SIGTERM 40 s after the set kept all three over 3 starts; a Chromium stopped by SIGSTOP made StopIfIdle take 21.2–21.4 s over 7 runs
- [BINDING] origin: derived — the browse band reaches no file of the server's: Playwright MCP 0.0.86 bounds every host path its tools take (browser_file_upload, browser_drop, a filename to save to) to its working directory when the client names no roots (tools.ConnectMCP names none), and refuses file: URLs in browser_navigate and browser_tabs; Box.Start runs it in a directory made empty for it under Box.Work (the root's run/) and removes that directory when the browser closes; a page's own navigation to a file: URL is refused by Chromium (kill_test: tests/browser/files_test.go TestBrowseBandReachesNoServerFile)

## open gaps
- G011 — how long a held request survives
- G015 — Google sign-in in the agent's browser
- G016 — DevTools endpoint reachable from loopback
- G017 — reads a site sends as unmarked POSTs
- G267 — Playwright MCP's file reach is its working directory: one made empty for it; a killed server leaves it behind
- G269 — a browser session's downloads are bounded at 64 MiB together (picked), canceled as they pass it; what a released draft's request is answered with is not read, so a download it sets off is lost as the browser closes
- G272 — the live view's reopening holds the box's lock while the page loads, GETs the kept address again (query and all), keeps the last http(s) address a close read, and is forgotten at a restart
- G273 — a browse task is counted busy after its start returns: a stop from elsewhere in between closes the browser under it
- G276 — session cookies are kept by a restore switch whose tab restore is undone by removing two session files Chromium 158 names; the close's 10 s is picked
- G277 — a stop of the server, or the kill of a Chromium that does not exit when asked, closes the browser without Browser.close: what a site set shortly before is lost
