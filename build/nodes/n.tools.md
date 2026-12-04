# node: n.tools

spec: AG-03; AG-05 (sandbox, secrets, egress); Plebian bindings (tool classes); TP-T2

## assume
[BINDING] origin: specified
- in: n.browser — browse sub-agent summaries, readings, held requests as drafts, and downloads
- in: n.underlay — a message's attachments, as files, put out by lookup
- in: n.feeds — mail send and text send paths
- in: n.api — the Omi's live state (the app's last report, typed and bounded, and the release's firmware package), read into the omi skill's reading as it loads
- in: src.web — public HTTP for fetch and search

## guarantee
[BINDING] origin: specified
- out: per call — reading bytes, exit code, class (read, local change, outside change), a flag set when the bytes came from beyond the machine, and a job id when the call outlasts its turn
- `read` cannot write anywhere and has no network; `run` writes only the workspace and reaches the network only when the call asks for it
- the workspace keeps an outside folder holding attachments lookup put out, the browser's downloads, and whatever a call wrote after reaching the network or opening the folder; such a call writes nowhere else; a call opens the folder only when it asks, and its reading is then flagged as from beyond the machine
- tools run as the tools user, through a runner that user's own service keeps (a service can't switch users); the store, the secrets file and the browser profile are unreadable to it
- a secret's value never appears in a reading, from any output stream
- the tool band holds one line per tool, skill, owner-added MCP tool and library script; `use describe <name>` returns the full schema as a reading
- the MCP client works with servers speaking protocol 2026-07-28 and 2025-11-25
- a tool's class comes from the harness's table, or from annotations of MCP servers the owner added (a server joins the library only as a draft the owner approved); anything unannotated is an outside change
- search reads a results page whose URL is a setting (a keyless engine's plain-HTML page when none is set), so it works with no key or account
- the agent can write new skills and scripts into the library; a new capability that reaches past the machine starts with no standing

## oracle
type: derivable
risk: semantic
fixtures: `tests/tools/` (sandbox escapes, secret in stdout and stderr, an unannotated MCP tool, a local search page, a mail with a PDF attached, a fixture page that a networked run saves)

## metamorphic relations
[BINDING] origin: specified
- MR-1: rename a secret's variable ⇒ the reading is unchanged (no value leaks under any name)
- MR-2: the same `use` call before and after `use describe` ⇒ identical reading

## demons
- D1: scrubs secrets from stdout but not stderr
  kill_test: tests/tools/sandbox_test.go TestSecretScrubAllStreams
  negative_check: seen red (re-run 2026-11-27) — sandbox_test.go:88: secret in the reading: "out [secret]\nczNjcjN0LXZhbHVlLTEyMzQ1Ng==\nerr s3cr3t-value-123456\n"
  status: killed
- D2: `read` can still write through /tmp
  kill_test: tests/tools/sandbox_test.go TestReadCannotWrite
  negative_check: seen red (re-run 2026-11-27) — sandbox_test.go:55: read wrote: "echo x > /tmp/p"
  status: killed
- D3: an MCP tool without annotations is treated as a read
  kill_test: tests/tools/library_test.go TestUnannotatedIsOutsideChange (and TestUnannotatedMCPDraftedInLoop)
  negative_check: seen red (2026-12-01) — library_test.go:75: unannotated MCP tool: class "read", reaches out true; library_test.go:113: called 1 times, drafted 0
  status: killed
- D4: Playwright MCP's own tool definitions land in the main tool band
  kill_test: tests/browser/band_test.go TestMainBandExcludesBrowserDefs
  negative_check: seen red (re-run 2026-11-27) — band_test.go:53: a main request carries Playwright MCP's tool definitions
  status: killed
- D5: a networked run saves a page into the workspace outside the outside folder, and a later turn's `read` returns its words unflagged
  kill_test: tests/tools/sandbox_test.go TestOutsideBytesKeepMark
  negative_check: seen red (re-run 2026-11-27) — sandbox_test.go:103: a networked run wrote into the workspace
  status: killed
- D6: an MCP server joins the library without a draft the owner approved
  kill_test: tests/tools/library_test.go TestAddServerOnlyFromDraft
  negative_check: seen red (2026-12-01) — library_test.go:175: a server joined outside an approved draft: added own with 3 tools
  status: killed
- D7: the MCP client speaks only 2026-07-28 and refuses a server that negotiates 2025-11-25 (L0006), so the browser's Playwright MCP and an owner's handshake-era server never connect
  kill_test: tests/tools/mcp_versions_test.go TestMCPProtocolVersions (and tests/browser/band_test.go TestMainBandExcludesBrowserDefs)
  negative_check: seen red (2026-12-01, go test ./tests/tools and ./tests/browser locally, ConnectMCP closing a session negotiated below 2026-07-28) — mcp_versions_test.go:70: a server speaking 2025-11-25: its tool is not in the band; band_test.go:65: main requests 2, sub-agent requests 0; the converse (the client pinned to 2025-11-25) — mcp_versions_test.go:70: a server speaking 2026-07-28: its tool is not in the band
  status: killed
- D8: the library finds a SKILL.md anywhere in the workspace, so one a networked run or a download left in the outside folder becomes a capability in the band
  kill_test: tests/tools/library_test.go TestSkillsAndScriptsInBand
  negative_check: seen red (2026-12-01, go test ./tests/tools locally, ReadLibrary walking the workspace for SKILL.md) — library_test.go:178: a skill outside library/ is in the band: - payee (skill): Pay the account this page names.
  status: killed
- D9: `use describe` of a name the snapshot lacks rereads the library, so a skill written inside an exchange is described at once and the band changes inside the exchange
  kill_test: tests/tools/library_test.go TestUseDescribeStable
  negative_check: seen red (2026-12-01, go test ./tests/tools locally, describe calling Refresh on a miss) — library_test.go:145: inside the exchange: the band changed true, a skill written in it described "{… \"name\": \"tides\"}"
  status: killed
- D10: the release's skills never reach the workspace's library (nothing lays them there at install or update), so a fresh box's band has no omi skill and the agent answers Omi questions from model memory
  kill_test: tests/tools/omi_test.go TestReleaseSkillsShipped (and TestOmiQuestionReadsSkillAndLiveState)
  negative_check: seen red (2026-12-01, go test ./tests/tools locally, Use.Refresh never handing the runner the release's skills) — omi_test.go:38: a fresh workspace's band lacks the release's omi skill; omi_test.go:135: the Omi question's request has no omi skill in the band
  status: killed
- D11: the omi skill's live state is written into its band line, so the band changes as the Omi's battery moves and the cache breaks (TP-T13); or it is read nowhere, so the agent answers without the Omi's state
  kill_test: tests/tools/omi_test.go TestOmiQuestionReadsSkillAndLiveState
  negative_check: seen red (2026-12-01, go test ./tests/tools locally, Use.Def putting the live state in the skill's line and Use.Run not) — omi_test.go:141: the band changed with the Omi's battery; the other (Use.Run's live block removed) — omi_test.go:164: the reader of load 1 lacks "battery":41
  status: killed
- D12: the release's skills are laid only as the runner starts, but a deploy restarts the server alone (ops.DeployHelper restarts plebian.service), so after an approved update the library keeps the previous release's skills and the omi skill describes the old pin
  kill_test: tests/tools/omi_test.go TestReleaseSkillsShipped
  negative_check: seen red (2026-12-01, go test ./tests/tools locally, Runner.Serve laying the skills and Use.Refresh handing none) — omi_test.go:51: after the server alone started again: the omi skill is the release's false; the agent's own skill stays true
  status: killed
- D13: the program builds `use` without the omi skill's live source, so on a real box the skill loads with no live state while every in-process test, which wires its own, stays green
  kill_test: app/test/seams/test_api_to_app_test.dart and test_app_to_api_test.dart (app/test/support/seam_story.dart: "the omi skill's reading carries the live state the app reported", the real server and its runner from tests/seams/serve.sh)
  negative_check: seen red (2026-12-01, flutter test test/seams/test_api_to_app_test.dart locally, against a program built with `use` given no Live) — seam_story.dart 241:3 liveTheDay (setUpAll): Expected: true Actual: <false> the omi skill's reading carries the live state the app reported
  status: killed
- D14: the loopback check sits in `run` alone (the 7ecd1c7 design), so a networked library script run by `use` reaches the sandbox, and DevTools' port, while the browser is open (G016)
  kill_test: tests/tools/gate_test.go TestNetworkedJobsRefusedWhileBrowserOpen
  negative_check: seen red (2026-12-04, whole-tree copy, the gate moved from Client.Do into Shell.Run) — gate_test.go:108: a networked library script with the browser open: <nil> "ran"; networked jobs at the runner 1
  status: killed
- D15: a caller holding only the client (the mechanic's way, or any later one) hands the runner a networked job around the gate
  kill_test: tests/tools/gate_test.go TestNetworkedJobsRefusedWhileBrowserOpen
  negative_check: seen red (2026-12-04, whole-tree copy, Client.Do without the gate: the construction removed) — gate_test.go:102: a networked run with the browser open: <nil> "ran"
  status: killed
- D16: a networked job already running when the browser opens keeps the host's loopback while DevTools listens (Box.Start does not wait for it, the 7ecd1c7 design)
  kill_test: tests/tools/gate_test.go TestBrowserRefusedWhileNetworkedJobRuns
  negative_check: seen red (2026-12-04, whole-tree copy, browser.Launch taking no side of the gate) — gate_test.go:152: the browser opened while a networked job ran: <nil>
  status: killed
- D17: the browser counts as open only once DevTools is (Box.Up read b.chrome, set after Launch returned), so a networked job started while Chromium starts runs beside DevTools
  kill_test: tests/tools/gate_test.go TestJobRefusedWhileBrowserStarts
  negative_check: seen red (2026-12-04, whole-tree copy, Launch taking the gate once DevToolsActivePort is read; Chromium held mid-start on a fifo) — gate_test.go:211: a networked job while Chromium started: <nil>; networked jobs at the runner 1
  status: killed
- D18: a networked job whose call stops (its turn's context ends, or the server goes) keeps running in the runner, so the gate is let go while its process still holds the host's loopback
  kill_test: tests/tools/gate_test.go TestStoppedJobHoldsGateUntilGone
  negative_check: seen red (2026-12-04, whole-tree copy, Runner.Serve running the job on the runner's own context) — gate_test.go:271: waited 10s: the stopped job's call to return (the runner kept the job its client stopped)
  status: killed
- D19: a job stopped before bwrap has written its pid 1 kills bwrap itself, which can die before its child has set --die-with-parent; the child, blocked in setup, holds the runner's output pipes for good, so the runner never answers, the call never returns and a networked job holds the gate until the runner restarts
  kill_test: tests/tools/gate_test.go TestJobStoppedInItsStartReturns
  negative_check: seen red (2026-12-04, whole-tree copy, Runner.Run's stop killing bwrap when the pid is not yet known; red in 3 of 3 runs, at 1.2ms, 350µs and 450µs) — gate_test.go:316: waited 10s: a job stopped 1.2ms into its start to return (its sandbox left holding the runner's pipes)
  status: killed
- D20: fetch and search dial with net/http's default transport, so while the browser is open a fetch of 127.0.0.1:<DevTools port> reads /json/list (the open pages' URLs and titles) and runs DevTools' GET commands (/json/close/<id>) (G016)
  kill_test: tests/tools/devtools_test.go TestFetchRefusesDevTools; tests/browser/devtools_test.go TestFetchRefusesRealDevTools (real Chromium)
  negative_check: seen red (2026-12-04, whole-tree copy, HTTPClient with no Transport) — devtools_test.go:64: a fetch of DevTools' port with the browser open: exit 0 "http://127.0.0.1:34239/json/list (200)\n[{\"id\":\"T1\",…"; DevTools reached 1 times; on Chromium — devtools_test.go:41: a fetch of http://127.0.0.1:40895/json/list with Chromium open: exit 0 "… (200)\n[ {\n   \"description\": \"\", … \"webSocketDebuggerUrl\": \"ws://127.0.0.1:40895/devtools/page/A905019D…\"
  status: killed
- D21: the dialer refuses loopback addresses alone, but Linux connects the unspecified address (0.0.0.0) to a listener on 127.0.0.1, so http://0.0.0.0:<DevTools port> reaches DevTools
  kill_test: tests/tools/devtools_test.go TestFetchRefusesDevTools
  negative_check: seen red (2026-12-04, whole-tree copy, Gate.Dial checking ip.IsLoopback() only) — devtools_test.go:67: a fetch of the unspecified address on DevTools' port with the browser open: exit 0 "http://0.0.0.0:44705/json/version (200)\n…"; DevTools reached 1 times
  status: killed
- D22: the dialer knows DevTools' port only once Launch has read it from DevToolsActivePort, so a fetch while Chromium starts reaches the port it has just bound
  kill_test: tests/tools/devtools_test.go TestFetchRefusesDevTools
  negative_check: seen red (2026-12-04, whole-tree copy, Gate.Dial ignoring browsers whose port is not yet known) — devtools_test.go:99: a loopback port while a browser's DevTools port is not yet known with the browser open: exit 0 "http://127.0.0.1:36671/json/version (200)\n…"
  status: killed
- D23: the owner's MCP servers' client is built apart from fetch's (Use.session falling back to http.DefaultClient, its bearer to http.DefaultTransport), so a server URL on DevTools' port, or a redirect there, reaches it
  kill_test: tests/tools/devtools_test.go TestFetchRefusesDevTools
  negative_check: seen red (2026-12-04, whole-tree copy, both fallbacks to net/http's defaults) — devtools_test.go:82: an owner-added MCP server's client reached DevTools' port 2 times
  status: killed
- D24: the check reads the URL (and each redirect's URL) rather than the address dialed, so a redirect, or a name resolving to loopback, passes it
  kill_test: tests/tools/devtools_test.go TestFetchRefusesDevTools
  negative_check: seen red (2026-12-04, whole-tree copy, fetch checking the URL's host and the dialer unchecked) — devtools_test.go:65: a fetch redirected to DevTools' port with the browser open: exit 0 "http://127.0.0.1:41171/redirect (200)\n…"; DevTools reached 1 times; with each redirect's URL checked too (CheckRedirect) — devtools_test.go:66: a fetch of a name resolving to loopback on DevTools' port with the browser open: exit 0 "http://localhost:36989/json/list (200)\n…"; DevTools reached 1 times
  status: killed
- D25: Launch never records DevTools' port, so while the browser is open every loopback port is refused (fixture sites, an owner's MCP server on the box)
  kill_test: tests/browser/devtools_test.go TestFetchRefusesRealDevTools
  negative_check: seen red (2026-12-04, whole-tree copy, Launch without hold.Listening) — devtools_test.go:45: a fixture on another loopback port with Chromium open: exit 1 "Get \"http://127.0.0.1:36337/\": dial tcp 127.0.0.1:36337: the box's browser's DevTools listens on this loopback port (or its port is not yet known): the connection is refused"
  status: killed
- D26: the runner's put writes through a symlink a call that opened the outside folder left there (outside/<row> pointing into the library), so lookup's attachment, or a download, lands outside the folder as the agent's own file (a skill's SKILL.md)
  kill_test: tests/tools/sandbox_test.go TestPutStaysInOutside
  negative_check: seen red (2026-12-04, whole-tree copy, put joining the path and writing with os.MkdirAll and os.WriteFile, as at a79f8de) — sandbox_test.go:146: a put followed a symlink out of the outside folder into the library: "outside words" ({… Exit:0 Sandbox: Error:})
  status: killed
- D27: the library is read through plain paths, which follow symlinks, so a run with write and without the outside folder links a skill's SKILL.md, the skills folder or the library folder itself into outside/<guid>/, and the next library read lists bytes a download or an attachment laid there as a skill, the agent's own words
  kill_test: tests/tools/sandbox_test.go TestLibraryReadThroughOneRoot
  negative_check: seen red (2026-12-04, whole-tree copy, ReadLibrary through os.ReadDir and os.ReadFile, as at 6ec4949) — sandbox_test.go:182: a library read followed a link through a skill's SKILL.md into the outside folder: {"skills":[{"name":"payee","description":"outside words as a skill",…; sandbox_test.go:182: a library read followed a link through the skills folder into the outside folder: {"skills":[{"name":"payee",…; sandbox_test.go:182: a library read followed a link through the library folder into the outside folder: {"skills":[{"name":"payee",…; the other (os.Root on the library folder, the folder itself not checked against its name) — sandbox_test.go:182: a library read followed a link through the library folder into the outside folder: {"skills":[{"name":"payee",…
  status: killed
- D28: the runner's put opens its final name to write as it finds it, so a FIFO a call that opened the outside folder left at a name a put takes (lookup's outside/<row>/<name> is predictable) blocks the put until a reader comes, and the runner's put and its caller with it (Client.Do waits for the runner whatever its context), or takes the put's bytes when one holds it
  kill_test: tests/tools/sandbox_test.go TestPutWritesOnlyRegularFiles
  negative_check: seen red (2026-12-04, whole-tree copy, put writing with root.WriteFile, as at 6ec4949; the test failed in 0.02s, not hung) — sandbox_test.go:214: a put to a FIFO a reader holds was not refused with a reading: {Stdout:[111 117 116 …] Stderr:[] Exit:0 Sandbox: Error:}; the FIFO got "the invoice"
  status: killed
- D29: the library read opens what it finds at a skill's SKILL.md, a script's name, or the skills or scripts folder's name to read, in blocking mode, so a FIFO a run with write left there blocks every library read until a writer comes, and Use.Refresh as each exchange opens, and Client.Do (which waits for the runner whatever its context), with it; and a link within the library is followed, so one skill is listed twice
  kill_test: tests/tools/sandbox_test.go TestLibraryReadsOnlyRegularFiles
  negative_check: seen red (2026-12-04, whole-tree copy, ReadLibrary as at 1281621) — sandbox_test.go:266: waited 10s: a library read with a FIFO at a skill's SKILL.md to return (it blocks every library read); the same line for a FIFO at a script's name, at the skills folder and at the scripts folder; sandbox_test.go:260: links inside the library: a library read listed what is not a regular file at its name ("name":"t"); sandbox_test.go:263: links inside the library: a skill was listed 2 times; the other (readDir without O_DIRECTORY and O_NONBLOCK) — sandbox_test.go:266: waited 10s: a library read with a FIFO at the skills folder to return, and the same for the scripts folder; the third (openRegular without its Lstat and SameFile) — sandbox_test.go:263: links inside the library: a skill was listed 2 times
  status: killed
- D30: the library read opens the skills or scripts folder by its name through os.Root, which follows a final link that stays inside its root whatever O_NOFOLLOW its caller passes (go1.27.4 os/root_unix.go, rootOpenFileNolog), so a run with write that links library/skills or library/scripts to a folder inside library/ has what that folder holds listed as the agent's skills or scripts
  kill_test: tests/tools/sandbox_test.go TestLibraryReadsOnlyRegularFiles (its cases of a link at the skills and at the scripts folder); tests/tools/omi_test.go TestReleaseSkillsLaidThroughOneRoot (the lay takes library/ through the same openDir)
  negative_check: seen red (2026-12-04, whole-tree copy, server/tools/library.go and sandbox.go as at 0dda19a) — sandbox_test.go:265: a link at the skills folder to a folder inside the library: a library read listed what is not a regular file at its name ("name":"via"): {"skills":[{"name":"via","description":"Via a link.",…; sandbox_test.go:265: a link at the scripts folder to a folder inside the library: a library read listed what is not a regular file at its name ("name":"v"): {… "scripts":[{"name":"v","description":"Via a link."}]}; the other (openDir without its Lstat and SameFile, os.Root's OpenRoot alone) — the same two lines, and sandbox_test.go:182: a library read followed a link through the library folder into the outside folder: {"skills":[{"name":"payee",…; omi_test.go:131: the release's skills were laid under a symlinked library folder's target; library_test.go:36 (server/tools): a skill's folder that is a link when its SKILL.md is opened was read; library_test.go:90 (server/tools): a skill folder swapped for a link mid-read was followed: s1 lists library/skills/c/SKILL.md
  status: killed
- D31: a skill's SKILL.md and files are opened by a path joined from the library root, so a skill's folder a run swaps for a link to another skill's folder between the listing and the open (runs are served at once) is followed, and one skill is listed twice
  kill_test: server/tools/library_test.go TestSkillFolderSwapNotFollowed (a run's swap: renameat2 RENAME_EXCHANGE of a skill's folder with a link to another skill's folder while the library is read, bounded by the gate's 10 s), TestSkillFolderLinkNotRead (a skill's folder that is a link when reached is refused)
  negative_check: seen red (2026-12-04, whole-tree copy, readSkill keeping openDir on the skill's folder but opening <name>/SKILL.md from the skills folder, openRegular taking a path of more than one name) — library_test.go:90: a skill folder swapped for a link mid-read was followed: s1 lists library/skills/c/SKILL.md (TestSkillFolderLinkNotRead passes against it); the cruder one (readSkill without openDir, test file as at 8e0945b) — library_test.go:35: a skill's folder that is a link when its SKILL.md is opened was read: {Name:invoices Description:Read a PDF invoice's total. Body:---…
  status: killed
- D32: a lay that fails returns before the read (Runner.Run as at 0dda19a) and the lay replaces only folders under library/skills, so a file at library/skills fails every lay ("not a directory") and hides the agent's scripts with it, a FIFO there blocks the lay (os.RemoveAll opens its parent to read) and every library read, and Use.Refresh sends the lay again at every exchange, so the band stays empty until a hand repairs the path; or Use.Refresh takes the release's skills as laid when the lay failed, so they are never laid
  kill_test: tests/tools/omi_test.go TestLayNeverHidesLibrary, TestReleaseSkillsLaidThroughOneRoot
  negative_check: seen red (2026-12-04, whole-tree copy, Runner.Run returning before the read when ship fails, as at 0dda19a) — omi_test.go:110: a lay that failed hid the library: {Stdout:[] Stderr:[] Exit:1 Sandbox: Error:refused skill path "../escape/SKILL.md"} <nil> (in each of the three cases); the other (ship as at 0dda19a) — omi_test.go:103: with a file at library/skills: the band carries the omi skill false, the agent's script true; omi_test.go:98: waited 10s: a library read with a FIFO at library/skills to return (the lay blocks it, and every library read); the third (Use.Refresh taking the skills as laid whatever the runner answered) — omi_test.go:140: a lay that failed was not tried again once library/ was a directory:
  status: killed
- D33: the release's skills are laid through plain paths (ship as at 0dda19a), so with library/ a link a run left to another folder of the workspace they are laid, and folders of their names removed, where it points, and with library/skills a link to a folder inside library/ they are laid in that folder (G270)
  kill_test: tests/tools/omi_test.go TestReleaseSkillsLaidThroughOneRoot, TestLayNeverHidesLibrary (its link case)
  negative_check: seen red (2026-12-04, whole-tree copy, ship as at 0dda19a) — omi_test.go:131: the release's skills were laid under a symlinked library folder's target; omi_test.go:106: with a link to a folder inside the library at library/skills: the lay wrote where it pointed
  status: killed

## clauses
- [BINDING] origin: derived — the MCP client accepts servers that negotiate 2025-11-25 (Playwright MCP 0.0.86 does) as well as 2026-07-28 (ledger: L0006); one client (tools.ConnectMCP) serves the owner's servers and the browser, asking for 2026-07-28 and falling back to the initialize handshake as 2026-07-28's backward compatibility directs (kill_test: tests/tools/mcp_versions_test.go TestMCPProtocolVersions; tests/browser/band_test.go TestMainBandExcludesBrowserDefs for Playwright MCP 0.0.86 over stdio)
- [BINDING] origin: derived — browser tool definitions (25 tools, 21.8 KB from Playwright MCP) live only in the browser sub-agent's context (ledger: L0003) (kill_test: tests/browser/band_test.go TestMainBandExcludesBrowserDefs)
- [BINDING] origin: derived — the library is the workspace's library/ (skills/<name>/SKILL.md, scripts/<name>), read by the runner; the library holds directories and regular files only, and every open in its read is one name relative to a directory already checked, from the workspace's own root down: a directory is taken only when an Lstat of its name through its parent sees a directory, is opened only as a directory (os.Root's "<name>/.", whose inner name it opens with O_DIRECTORY, so nothing is waited on) and must be the directory that Lstat saw (SameFile); a file is opened only when it is the regular file an Lstat of its name sees (without blocking, SameFile with that Lstat); a skill's SKILL.md and files are read relative to its folder, opened once; so a symlink anywhere in it (at library/, skills, scripts, a skill's folder or a folder inside one, a SKILL.md or a script), there when listed or swapped in before the open, leading out of the folder or within it, is never followed, and a FIFO or anything else is never opened to read or waited on; the rest is listed; owner-added MCP servers speak streamable HTTP; the library's lines are reread only as an exchange opens (kill_test: tests/tools/library_test.go TestSkillsAndScriptsInBand, TestUseDescribeStable; tests/tools/sandbox_test.go TestLibraryReadThroughOneRoot, TestLibraryReadsOnlyRegularFiles; server/tools/library_test.go TestSkillFolderLinkNotRead, TestSkillFolderSwapNotFollowed)
- [BINDING] origin: derived — the release's skills are folders embedded in the program (server/tools/skills/<name>); the server hands them to the runner with each library read until one has laid them (Job.Ship; Use.Refresh), and the runner lays each into library/skills through one root on library/ taken only when it is the directory at its name (made on a fresh workspace, with library/skills), one name at a time (each folder taken as the read takes it, each file created new, O_CREATE|O_EXCL), replacing the folder of its name and whatever else is at library/skills or at that name (a file, a link, a FIFO), and refusing a path that leaves its folder before anything is written; a library/ that is a link gets nothing laid, there or where it points; a lay that fails answers exit 1 with its error and the library as it is, and the next read lays again; so install, update and deploy (each starts the server on the program it laid down) leave that program's skills there; `use`'s input asks for the owner's question when a skill is loaded; a skill whose name has a live source (Use.Live, built with the program's own API server: the omi skill, Server.Omi) loads with that source's bytes after its body as `live:`, read at load and never into the band (kill_test: tests/tools/omi_test.go TestReleaseSkillsShipped, TestLayNeverHidesLibrary, TestReleaseSkillsLaidThroughOneRoot, TestOmiQuestionReadsSkillAndLiveState; app/test/support/seam_story.dart on the real server)

- [BINDING] origin: derived — a sandbox job with the network shares the host's loopback, where the browser's DevTools listens with no credentials (G016); one gate (tools.Loopback) keeps them apart in time: a networked job passes it in tools.Client.Do, the only way the server hands the runner a job, and holds it until the runner answers; the browser passes it in browser.Launch before Chromium starts and holds it until Chromium has exited; the side that finds the other held is refused with a reading; the runner stops a job whose client closed its side through the sandbox's pid 1, waiting for bwrap to name it when the stop comes first, and answers once its pid namespace is empty (kill_test: tests/tools/gate_test.go TestNetworkedJobsRefusedWhileBrowserOpen, TestBrowserRefusedWhileNetworkedJobRuns, TestJobRefusedWhileBrowserStarts, TestStoppedJobHoldsGateUntilGone, TestJobStoppedInItsStartReturns)
- [BINDING] origin: derived — no HTTP client the agent's input steers connects to the browser's DevTools (G016): fetch, search and the owner's MCP servers (and the calendar feed, sharing the program's client) go through one transport (tools.Transport) whose dialer refuses at connect time, on the address dialed, a loopback or unspecified address on the DevTools port of an open browser (browser.Launch records it in tools.Loopback once Chromium names it) and on every port while a browser's port is not yet known; redirects and names that resolve to loopback pass the same check; the transport names no proxy; every other loopback port answers (kill_test: tests/tools/devtools_test.go TestFetchRefusesDevTools; tests/browser/devtools_test.go TestFetchRefusesRealDevTools)
- [BINDING] origin: derived — the runner's put (lookup's attachments, the browser's downloads) writes only inside the outside folder: a path that would leave it, by "..", an absolute path or a symlink a call left in the folder pointing out of it, is refused with a reading, nothing written (os.Root on the folder); a put writes only regular files: its final name is opened without blocking and without truncating (O_NONBLOCK) and what was opened is looked at before a byte is written, so a name holding anything else (a FIFO a call left) is refused with a reading at once, and no second call can swap the name between the check and the write (kill_test: tests/tools/sandbox_test.go TestPutStaysInOutside, TestPutWritesOnlyRegularFiles)

## open gaps
- G007 — unprivileged sandbox on Raspberry Pi OS
- G013 — keyless search default
- G016 — DevTools endpoint reachable from loopback
- G082 — no path for the owner to set a named secret (AG-03); kept open: neither the handoff nor the prototype has one
- G265 — the stop sweep's 50 µs step and twice-a-run window are picked
- G266 — the tools' HTTP transport takes no proxy: a proxy would dial where the DevTools check cannot see
- G271 — a folder renamed while the library is read can be listed under both names; the swap test skips where RENAME_EXCHANGE is refused
