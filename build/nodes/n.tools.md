# node: n.tools

spec: AG-03 (tools, two bands, without a network, the library, sandbox, outside folder); AG-05 (nothing outside the box changes, sandbox, secrets, egress); AG-08 (the sweep's band); Plebian bindings (tool classes); TP-T2

## assume
[BINDING] origin: specified
- in: n.api — the Omi's live state (the app's last report, typed and bounded, and the release's firmware package), read into the omi skill's reading as it loads
- in: src.web — public HTTP for the weekly sweep's fetch and search

## guarantee
[BINDING] origin: specified
- out: per call — reading bytes, exit code, class (read or local change: no tool the agent holds has the class outside change, G298), a flag set when the bytes came from beyond the machine, and a job id when the call outlasts its turn
- two bands, exactly (G298): the owner band is `ask`, `keep`, `lookup`, `entry`, `read`, `run`, `use`, `propose`; the sweep band is the owner band with `search` and `fetch`; each is one line per tool, skill and library script, in name order, and nothing else; which band a request carries is its caller's to pick by the inbound kind (n.loop), never the model's
- run without a network: every sandboxed call (`read`, `run`, a library script run by `use`) runs in a network namespace of its own and reaches no address, whatever its input asks; `read` cannot write anywhere; `run` writes only the workspace and never sees the outside folder; the mechanic's job (n.ops) is no agent tool and alone runs with the host's network
- `use` without MCP: `use` loads a skill or runs a library script, nothing else; it holds no MCP client, adds no server and reaches no tool beyond the library
- the workspace keeps an outside folder whose only writer is the mechanic's job, under `outside/mechanic/<id>` (G305); a call opens the folder only when it asks (`read`), and its reading is then flagged as from beyond the machine
- tools run as the tools user, through a runner that user's own service keeps (a service can't switch users); the store and the secrets file are unreadable to it
- a secret's value never appears in a reading, from any output stream
- `use describe <name>` returns the full schema as a reading
- a tool's class comes from the harness's table; a name the table does not hold is an outside change
- web reads refuse the box and the tailnet: `fetch` and `search` connect through one dialer that refuses, on the address a name resolved to, a loopback, unspecified, link-local or private address (RFC 1918, RFC 4193) and the shared range the tailnet uses (100.64.0.0/10, RFC 6598); every redirect passes the same check; the dialer takes no proxy from the environment; so no web read reaches the API or the door on the box, or any device of the tailnet
- search reads a keyless engine's plain-HTML results page (G013), so it works with no key, account or setting
- the agent can write new skills and scripts into the library (a local change); a script it writes runs without a network, as every sandboxed call does

## oracle
type: derivable
risk: semantic
fixtures: `tests/tools/` (sandbox escapes, secret in stdout and stderr, a run asking for the network, a local search page, a fixture web server on loopback, on a private address and behind a redirect to one, a name resolving to a tailnet address); scenarios A08, A26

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
- D8: the library finds a SKILL.md anywhere in the workspace, so one the mechanic's job left under the outside folder (`outside/mechanic/<id>`) becomes a capability in the band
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
- D18: a job whose call stops (its turn's context ends, or the server goes) keeps running in the runner, so the call never returns and the job's process outlives the turn that asked for it
  kill_test: tests/tools/stop_test.go TestStoppedJobReturnsOnceGone
  negative_check: seen red (2026-12-13, local go test, Runner.Serve running the job on the server's context, r.Run(ctx, j), instead of the job's) — stop_test.go:53: waited 10s: the stopped job's call to return (the runner kept the job its client stopped)
  status: killed
- D19: a job stopped before bwrap has written its pid 1 kills bwrap itself, which can die before its child has set --die-with-parent; the child, blocked in setup, holds the runner's output pipes for good, so the runner never answers and the call never returns until the runner restarts
  kill_test: tests/tools/stop_test.go TestJobStoppedInItsStartReturns
  negative_check: seen red (2026-12-13, local go test, twice, Runner.Run's cancel not waiting for the info fd and, with the pid unknown, killing only bwrap with cmd.Process.Kill) — stop_test.go:93: waited 10s: a job stopped 350µs into its start to return (its sandbox left holding the runner's pipes); the second run at 200µs; a cancel killing bwrap's whole process group stayed green 3 of 3 (the group kill reaches the child), so the demon leaves the group alive
  status: killed
- D27: the library is read through plain paths, which follow symlinks, so a run with write links a skill's SKILL.md, the skills folder or the library folder itself to a path under the outside folder, and the next library read lists bytes the mechanic's job laid there (`outside/mechanic/<id>`) as a skill, the agent's own words
  kill_test: tests/tools/sandbox_test.go TestLibraryReadThroughOneRoot
  negative_check: seen red (2026-12-04, whole-tree copy, ReadLibrary through os.ReadDir and os.ReadFile, as at 6ec4949) — sandbox_test.go:182: a library read followed a link through a skill's SKILL.md into the outside folder: {"skills":[{"name":"payee","description":"outside words as a skill",…; sandbox_test.go:182: a library read followed a link through the skills folder into the outside folder: {"skills":[{"name":"payee",…; sandbox_test.go:182: a library read followed a link through the library folder into the outside folder: {"skills":[{"name":"payee",…; the other (os.Root on the library folder, the folder itself not checked against its name) — sandbox_test.go:182: a library read followed a link through the library folder into the outside folder: {"skills":[{"name":"payee",…; seen red again (2026-12-13, local go test, the outside folder written directly now that Job.Put is gone, ReadLibrary through plain os.ReadDir and os.ReadFile) — sandbox_test.go:163: a library read followed a link through a skill's SKILL.md into the outside folder; the same for the skills folder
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
- D34: a `run` whose input asks for the network (`network: true`) is given the host's network (bubblewrap's `--share-net`), so a sandboxed call reaches an address
  kill_test: tests/tools/sandbox_test.go TestOutsideBytesKeepMark (a run through the runner asking for the network and the outside folder: only loopback, and no outside folder); tests/acceptance A26 run_reaches_no_address (tests/demons/n.tools-D34.patch: the runner giving every run the host's network)
  negative_check: seen red (2026-12-13, local go test, `run` sending Network: true to the runner) — sandbox_test.go:138: a run asking for the outside folder read it: <nil> exit 0 outside false: Inter-| Receive …; A26's red (run_reaches_no_address) pending: in demons run 49192992574 at c9c4a63, amd64 (job 151332440516) the row stopped at its control, a26_test.go:207: tree of /opt/plebian-acc-… as root: no walk of … in "{}\n", the scenario's own tree walk (repaired since), so the patch was never applied
  status: killed
- D35: a library script run by `use` is given the host's network when its input or its first line asks for it, so the band holds a way out of the box
  kill_test: tests/tools/library_test.go TestSkillsAndScriptsInBand (a script asking for the network is a local change that reaches nothing out; library/scripts/interfaces, whose first line, call and input ask for the network, run by `use` inside bubblewrap: it exits 0, outside false, and reads no interface but lo from /proc/net/dev)
  negative_check: seen red (2026-12-14, local go test, useIn taking `network` and Use.Run's script case sending it to the runner, so the script gets `--share-net`) — library_test.go:111: a script run by use asking for the network has interface "ifb0"; the other (Use.Run giving the network when the script's first line names the network or its input carries `"network": true`) — the same line, the script seeing ifb0, ifb1 and eth0
  status: killed
- D36: `use` still connects an MCP server (an `mcp_servers` setting an older root kept, `add_server`), so a tool beyond the library joins the band
  kill_test: tests/tools/library_test.go TestSkillsAndScriptsInBand (an `add_server` call fails and no MCP line or `add_server` enters the band); the `mcp_servers` half by structure: tools.Use holds no store and main.go builds it with none, so no setting an older root kept reaches `use`
  negative_check: seen red (2026-12-14, local go test, Use taking `add_server`: it appends a `- <name> (MCP): <url>` line to the band and answers `added` with exit 0) — library_test.go:116: an MCP server: added
  status: killed
- D37: the sweep band is the owner band and nothing more, or the owner band carries `fetch` or `search`, or a pulled tool's name (`mail_send`, `text_send`, `browse`) is still in either
  kill_test: server/cmd/plebian/bands_test.go TestBands
  negative_check: seen red (2026-12-13, local go test, fetch added to the owner band) — bands_test.go:25: the owner band: ask entry fetch keep lookup propose read run use
  status: killed
- D38: the web reads' dialer checks the URL's host, not the address dialed, so a name resolving to a loopback, private or tailnet address, or a redirect to one, reaches it
  kill_test: tests/tools/web_test.go TestWebReadsReachNothingOnTheBox (localhost, a name resolving to loopback, among its URLs)
  negative_check: seen red (2026-12-13, local go test, the dialer's Control removed, so no address is checked at dial time) — web_test.go:49 (:65 as merged): http://127.0.0.1:43725: <nil>, not refused as not public
  status: killed
- D39: the dialer refuses loopback alone, so the unspecified address (0.0.0.0, which Linux connects to a listener on 127.0.0.1), a link-local, an RFC 1918 or RFC 4193 address, or 100.64.0.0/10 reaches the API, the door or a tailnet device
  kill_test: tests/tools/web_test.go TestWebReadsReachNothingOnTheBox
  negative_check: seen red (2026-12-13, local go test, a private IPv4 address allowed by the dialer) — web_test.go:49 (:65 as merged): http://10.0.0.1/: <nil>, not refused as not public
  status: killed
- D40: the web reads' client takes a proxy from the environment, which dials where the dialer cannot see
  kill_test: tests/tools/web_test.go TestWebReadsReachNothingOnTheBox (its web reads run again in a child test process, since net/http reads the proxy variables once a process, with HTTP_PROXY, HTTPS_PROXY and their lower-case forms set to http://proxy.invalid, a name that never resolves (RFC 6761), and NO_PROXY and no_proxy empty; Go never proxies a loopback URL, so the private, link-local, shared and tailnet URLs carry the red)
  negative_check: seen red (2026-12-14, local go test, Transport's `t.Proxy = nil` removed, so the clone of http.DefaultTransport keeps http.ProxyFromEnvironment) — web_test.go:35: with a proxy in the environment: exit status 1, the child's web_test.go:65: http://10.0.0.1/: Get "http://10.0.0.1/": proxyconnect tcp: dial tcp: lookup proxy.invalid on 203.0.113.53:53: no such host, not refused as not public, and the same for 172.16.0.1 and 192.168.1.1
  status: killed
- D41: `search` reads its results page from a store setting an older root kept (`search_url`), so a URL the setting names (the box's own API among them) is read
  kill_test: tests/tools/web_test.go TestWebReadsReachNothingOnTheBox (the box's own API, the half of this demon the dialer refuses: D38's and D39's reds); the setting half none while the structure holds: tools.Search carries no URL of its own (its Run builds the URL from the constant tools.DefaultSearch) and bands() in server/cmd/plebian/main.go takes no store, so an older root's `search_url` is a row nothing reads
  negative_check: not installable as a mutation: the demon needs a URL field on tools.Search and a store handed to bands(), a change of type and signature
  status: killed by structure (tools.Search has no URL field and bands() takes no store, so no setting reaches `search`)
- D42: the runner's socket sits under the root, outside the paths the sandbox hides, so a `run` (or a `use` script) connects to it (a pathname socket crosses network namespaces and a read-only bind) and hands its own runner a job with `network: true`, which gets `--share-net` (G298)
  kill_test: tests/tools/runnersock_test.go TestJobsDoNotSeeTheirRunner
  negative_check: seen red (2026-12-13, local go test, Serve not given its socket's directory, `rr.socket = filepath.Dir(a.Name)` taken out) — runnersock_test.go:38: a job (write true, outside false) with its runner's socket in …/workspace/run: seen; the other (the tmpfs over the socket's directory always placed after the binds) — exit 1: bwrap: Can't chdir to …/workspace: No such file or directory
  status: killed
- D43: the web reads' dialer refuses the reserved ranges alone, so an address the box itself holds (a public IPv6 address, or any address an interface carries) reaches a service on the box that listens on every interface (G298)
  kill_test: tests/tools/web_test.go TestWebReadsReachNoneOfTheBoxsAddresses
  negative_check: seen red (2026-12-13, local go test, the own-address check off; this box's interface holds 192.0.2.2) — web_test.go:92: http://192.0.2.2:45069/: <nil>, not refused as the box's own
  status: killed

## clauses
- [BINDING] origin: derived — the library is the workspace's library/ (skills/<name>/SKILL.md, scripts/<name>), read by the runner; the library holds directories and regular files only, and every open in its read is one name relative to a directory already checked, from the workspace's own root down: a directory is taken only when an Lstat of its name through its parent sees a directory, is opened only as a directory (os.Root's "<name>/.", whose inner name it opens with O_DIRECTORY, so nothing is waited on) and must be the directory that Lstat saw (SameFile); a file is opened only when it is the regular file an Lstat of its name sees (without blocking, SameFile with that Lstat); a skill's SKILL.md and files are read relative to its folder, opened once; so a symlink anywhere in it (at library/, skills, scripts, a skill's folder or a folder inside one, a SKILL.md or a script), there when listed or swapped in before the open, leading out of the folder or within it, is never followed, and a FIFO or anything else is never opened to read or waited on; the rest is listed; the library's lines are reread only as an exchange opens (kill_test: tests/tools/library_test.go TestSkillsAndScriptsInBand, TestUseDescribeStable; tests/tools/sandbox_test.go TestLibraryReadThroughOneRoot, TestLibraryReadsOnlyRegularFiles; server/tools/library_test.go TestSkillFolderLinkNotRead, TestSkillFolderSwapNotFollowed)
- [BINDING] origin: derived — the release's skills are folders embedded in the program (server/tools/skills/<name>); the server hands them to the runner with each library read until one has laid them (Job.Ship; Use.Refresh), and the runner lays each into library/skills through one root on library/ taken only when it is the directory at its name (made on a fresh workspace, with library/skills), one name at a time (each folder taken as the read takes it, each file created new, O_CREATE|O_EXCL), replacing the folder of its name and whatever else is at library/skills or at that name (a file, a link, a FIFO), and refusing a path that leaves its folder before anything is written; a library/ that is a link gets nothing laid, there or where it points; a lay that fails answers exit 1 with its error and the library as it is, and the next read lays again; so install, update and deploy (each starts the server on the program it laid down) leave that program's skills there; `use`'s input asks for the owner's question when a skill is loaded; a skill whose name has a live source (Use.Live, built with the program's own API server: the omi skill, Server.Omi) loads with that source's bytes after its body as `live:`, read at load and never into the band (kill_test: tests/tools/omi_test.go TestReleaseSkillsShipped, TestLayNeverHidesLibrary, TestReleaseSkillsLaidThroughOneRoot, TestOmiQuestionReadsSkillAndLiveState; app/test/support/seam_story.dart on the real server)
- [BINDING] origin: derived — the runner stops a job whose client closed its side through the sandbox's pid 1, waiting for bwrap to name it when the stop comes first, and answers once its pid namespace is empty, so a stopped call returns and leaves no process of its job (kill_test: tests/tools/stop_test.go TestStoppedJobReturnsOnceGone, TestJobStoppedInItsStartReturns)

## open gaps
- G007 — unprivileged sandbox on Raspberry Pi OS
- G013 — keyless search default
- G082 — no path for the owner to set a named secret (AG-03); kept open: neither the handoff nor the prototype has one
- G265 — the stop sweep's 50 µs step and twice-a-run window are picked
- G266 — the tools' HTTP transport takes no proxy: a proxy would dial where the address check cannot see
- G271 — a folder renamed while the library is read can be listed under both names; the swap test skips where RENAME_EXCHANGE is refused
- G298 — nothing reachable from the agent changes anything outside the box
- G305 — the outside folder's one writer is the mechanic's job
