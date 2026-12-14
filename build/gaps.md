# Gaps

Decisions taken by default. Reviewed in batch at phase boundaries, never mid-build.

- G001 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  Tracer Paper rows marked Default are conventions, not derivations: strike line τ < 0.4, deadband 5%, spotlight cap ~10% of B split a third each, strata fill half with 40/60 deep/recent, sleep pass at 10 min idle or 500 turns, budget moves +8K / ×0.75 at most once per 20 outcomes with the CUSUM tuned to a 10-point rise at one false alarm per 1,000 outcomes, cold start at 20 samples with priors (median line 5 words; usual gap one minute, standing in for the owner's time to answer too; a loop held a day), the underlay lamp's 14 bits with one word past 10, stand-ins at half weight, a third shared for what followed and to close a failure, same season ±1 month, the clock's windows (90 minutes; a day and three hours), the heard wake's three lines and once in four days.
  Assumed: implemented exactly as specified, each as a named parameter the sleep pass can refit once the store has its own history. Reversible: yes (named parameters; replay shows any effect).
  Blocks: refit of each parameter on n.assemble, n.recall, n.grammar, n.underlay, n.loop.
  Amended (2026-12-03): TP-07's decoy line is built, so the heard wake's line is no longer among the conventions awaiting refit. Each landing that scores open loops records the best score of as many of the newest closed loops (migration 14, decoys). The line is the record's k-th best score, k its span over WakeDecoyEvery. The lamp's line LampBits x WakeLines stands in until the record holds ColdStart records and k is at least 1, and the line never falls below it (n.underlay D8 to D11; n.store D13).
  Amended (2026-12-04): Two of the cold start's priors give way to fits from the store's own history once those hold ColdStart samples. The first is the usual gap, which the sleep pass refits as the upper median of one sample per answered owner message (the gap to the owner's next message when that came before the answer existed, else 0; server/loop/loop.go refitGap, usualGap). The owner's time to answer, which paces the feeds, the stop window, the leads and the retry window, stays the cold start's minute (Loop.window; G278). The second is the loop held a day, which gives way, per pool, to the longest any loop of that pool has stayed open, sampled as each loop closes (server/loop/loops.go heldLine). Every other convention is a field of core.Params with its value in core.Defaults (server/core/params.go), and nothing refits it. The median line stays the 5-word prior wherever it is read (server/loop, server/assemble, server/recall). The 5% deadband is held twice, as core.Params.Deadband (server/assemble/strata.go) and as ink.Deadband (server/ink/ink.go, the ink kernel's tolerance and DCap). Nothing ties one to the other, so a refit of one leaves the other at 0.05.

- G002 — node: n.recall — volatility: low — last_reviewed: phase-0
  TP-T17 (Remembers) is specified against a real year-long thread, which won't exist for a year.
  Assumed: a synthetic year (scripted restatements, re-tell probes, struck steps) stands in; the real-thread version is adjudicated by the owner after a year of use. Reversible: yes.
  Blocks: TP-T17 on n.recall; n.proof's year fixture.

- G003 — node: n.app_device — volatility: medium — last_reviewed: phase-5
  The Omi's offline storage protocol differs by firmware (a length list on the storage control characteristic; the multi-file commands 0x10 list, 0x11 read, 0x12 delete).
  Assumed: port both paths as Omi's app has them, choosing by what the device answers. Reversible: yes.
  Blocks: A06 on n.app_device.
  Amended (2026-12-04): Omi's app has three offline-storage layouts, and the app ports all three (app/lib/device/omi_device.dart layout(); app/lib/device/omi_protocol.dart). The first is the ring buffer of firmware 3.0.20 and newer, chosen by the firmware revision the device information service reports: 0x10 info, 0x11 read, 0x12 advance, and 0x15 advance by ring id when the device's info lists that capability. The second is the multi-file commands (0x10 list, 0x11 read, 0x12 delete), chosen when the control characteristic's second field is at most 1000 (Omi's own line between a file count and a byte offset) and a 0x10 list answers. The third is the legacy length list, used otherwise. The pinned firmware, Omi_CV1_v3.0.24 (firmware/omi.pin, G004), is 3.0.20 or newer and takes the ring path. The simulator's older layouts rest on G037.
  Amended (2026-12-08): the pin is Omi_CV1_v3.0.26 (firmware/omi.pin, G290), 3.0.20 or newer like the tag before it, so it takes the ring path. storage.c's commands (0x10 info, 0x11 read, 0x12 advance, 0x15 advance by ring id), its 41-byte info and transport.c's 3-byte audio notification header read the same at both tags; both files changed between them in other respects (storage.c's worker waits on a semaphore; transport.c holds the double tap behind its audio and serves the bootloader identity).

- G004 — node: n.firmware — volatility: medium — last_reviewed: phase-5
  The owner's Omi model and firmware revision are unknown to the build. firmware/omi.pin names Omi's newest CV1 tag, Omi_CV1_v3.0.24 at 2fd0a9d (tests/probes/firmware/probe_pin.sh); its rollout share can't be read from here (Omi publishes at 1% and widens by editing the release body). The app offers the package only to an Omi whose DIS model and firmware revision equal the package's, and counts it installed only when the active image's hash equals the package's.
  Assumed: the newest Omi_CV1 tag is the consumer release; an Omi on another revision is offered nothing. Reversible: yes.
  Blocks: n.firmware.
  Amended (2026-12-08): the pin is Omi_CV1_v3.0.26 at 23c002f, Omi's newest CV1 tag when probed (G290); Omi published no 3.0.25. The app offers the package only to an Omi whose DIS model and firmware revision equal the package's and whose installed bootloader, as the Omi measures it (19B10043), is one the package names (G291); an Omi on 3.0.24 or older is offered nothing, and whether Omi's own app offers it 3.0.26 is Omi's servers' decision (G291). The rollout share is still not readable from here.

- G005 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  How long Google takes to reflect an edit in a secret iCal feed is unknown.
  Assumed: entries land when the feed shows them; the fetch cadence follows the owner's time to answer. Reversible: yes.
  Blocks: the calendar half of A10 and A13 (live use only; fixtures unaffected).
  Closed (2026-12-13): The calendar feed is gone, and the update removes its secret (G306).

- G006 — node: n.feeds — volatility: high — last_reviewed: phase-5
  The Google Messages linked-device protocol is unofficial and can break without notice.
  Assumed: the current libgm; the silence watch reports a dead link; the weekly sweep watches libgm releases. Reversible: yes.
  Blocks: the texts half of A10 (live use only).

- G007 — node: n.tools — volatility: medium — last_reviewed: phase-5
  Whether bubblewrap, and Chromium's own sandbox, which needs the same user namespaces, run unprivileged on Raspberry Pi OS and the cloud images is unverified.
  Assumed: yes; if a host refuses user namespaces, tools still run as the tools user without namespaces, Chromium runs without its sandbox, and the install reports the weaker sandbox in This week. Reversible: yes.
  Blocks: the sandbox half of n.tools on arm64.
  Amended (2026-12-04): Tools run only inside bubblewrap: a shell step on a host that refuses user namespaces fails with bwrap's error and runs nothing, and its Done.Sandbox is always "bubblewrap" (server/tools/sandbox.go Runner.Run); no run without namespaces is built. Chromium keeps its own sandbox except when the server runs as root, and nothing drops it when namespaces are refused (server/browser/guard.go Launch). Nothing reports a weaker sandbox in This week; the setup skill reads kernel.apparmor_restrict_unprivileged_userns at step 1 and says shell steps fail where it is 1 (.claude/skills/setup/SKILL.md; G071). The release's bwrap runs the Runner's command lines on amd64 and on ubuntu-22.04 and ubuntu-22.04-arm runners, and a turn's sandboxed step in the pi job's Debian 13 arm64 box (build/prefabs.jsonl, bubblewrap row; G070). On the owner's box (Raspberry Pi 5, Raspberry Pi OS trixie, 16K pages), the Claude Code session that installed v0.0.7 there reports first-run item box.sandbox as `sandbox ok` on 2026-12-03 (tests/probes/owner/first_run_checklist.md); it installed with --browser-from none, so Chromium's sandbox on the owner's box is unchecked.
  Amended (2026-12-13): Chromium is gone with the agent's browser (G304, G306); what stands is bubblewrap's: tools run only inside it, and a shell step on a host that refuses user namespaces fails with bwrap's error.

- G008 — node: n.ops — volatility: medium — last_reviewed: phase-5
  Custody of the APK release signing key.
  Assumed: the build generates a keystore and stores it as repository secrets with `gh` when permitted; otherwise releases are debug-signed and each app update needs a reinstall until the owner adds the secret. Reversible: yes.
  Blocks: in-place app updates in A20.
  Amended (2026-12-04): The build generates no keystore and writes no repository secret. The release key is the owner's: a PKCS12 keystore generated and kept on the owner's box (alias plebian, RSA 4096, one password for store and key; certificate SHA-256 36:71:0D:15:F9:D8:97:D6:FB:DC:93:89:C8:2D:87:F2:54:4B:11:C7:DA:D3:52:C7:69:F2:38:2B:D8:D5:EE:1A), held since 2026-12-04 as the repository secrets PLEBIAN_APK_KEYSTORE (the keystore in base64) and PLEBIAN_APK_KEY_PASSWORD. The release workflow's apk job decodes the keystore secret when it is present and signs under the alias plebian with that one password, and with the debug config when it is absent (.github/workflows/release.yml apk job; app/android/app/build.gradle.kts). v0.0.1 to v0.0.7 were built before the secrets existed, so they are debug-signed, and the workflow keeps no debug keystore between runs. An APK signed by the release key does not install over a debug-signed one: a phone holding one of those releases uninstalls the app once before the first release-signed APK, and releases from then on install in place. Nothing in CI checks which certificate signed a release's APK.

- G009 — node: n.ops — volatility: high — last_reviewed: phase-5
  Android developer verification reaches all certified devices in 2027; unregistered APKs then need the advanced sideloading flow.
  Assumed: sideloading works as today through 2026; before enforcement the owner registers the package name and signing certificate (limited distribution). Reversible: yes.
  Blocks: app installs after enforcement.
  Amended (2026-12-04): Unregistered sideloading moves to the advanced flow in four countries from 30 Sep 2026 and on all certified devices in 2027 (docs/plebian.md), so sideloading as before through 2026 holds only outside those four countries. The package is org.plebian.app (app/android/app/build.gradle.kts), and the release certificate to register with it exists since 2026-12-04: SHA-256 36:71:0D:15:F9:D8:97:D6:FB:DC:93:89:C8:2D:87:F2:54:4B:11:C7:DA:D3:52:C7:69:F2:38:2B:D8:D5:EE:1A, the owner's keystore held as the repository secret PLEBIAN_APK_KEYSTORE (G008). v0.0.1 to v0.0.7 are debug-signed, so a registration names the release certificate and covers releases built from 2026-12-04 on. No setup step or first-run item asks the owner to register the package name and certificate (.claude/skills/setup/SKILL.md, tests/probes/*/first_run_checklist.md).

- G010 — node: n.api — volatility: low — last_reviewed: phase-0
  License. The texts library is AGPL-3.0 and links in-process.
  Assumed: the repository is AGPL-3.0. The alternative (MIT core, texts as a separate AGPL process) is a contained change. Reversible: yes.
  Blocks: none until outside contributions arrive.

- G011 — node: n.browser — volatility: medium — last_reviewed: phase-5
  How long a page keeps a held request before the site or browser gives up is unknown.
  Assumed: a draft whose request can no longer be sent fails visibly and the agent re-asks in the thread. Reversible: yes.
  Blocks: long-waiting drafts in A12.
  Amended (2026-12-04): Built: the guard holds a request only while an agent action is open (from its Step to the next Step or to Settle), so a draft is raised whole and takes nothing more; a request no open action holds (the page's own after the task, or while only the live view shows the page) and a group that cannot be raised as a draft are failed in the page (BlockedByClient), unsent and undrafted (n.browser D12, D13). Guard.Release sends a draft's held requests once and fails the draft, saying the page can no longer send it, when Chromium refuses one; browser_send's failure is a failed outside call that opens a redline. Once no waiting draft carries browser_send {"held": n} (turned down, failed, released past the question pool's line; the agent's repeat drafted again carries it on), the loop calls Loop.Unheld and the browser fails n's held requests, forgets them and closes when no task or live view needs it; only a group a draft names keeps it open (Box.Drop; tests/browser/unheld_test.go, guard_test.go; n.browser D9, D10, D12, D13). Until then a held draft that was turned down kept the browser open until a restart (final audit at 7ecd1c7, issue 2). A late request of a task's last action, arriving after Settle, is failed, not drafted. One browse task runs at a time on a Box: a browse call while another runs (a browse job included) is refused with a reading and its sub-agent never starts, so the guard's Step and Settle come from one task and a group is raised once, as one draft (server/browser/browse.go; server/browser/busy_test.go; n.browser D25). Until then two tasks shared the guard's one open action and Playwright MCP's one page: one task's Settle and the other's Step raised the same group as two drafts, and the one not released kept the browser and the loopback gate open (final audit at a79f8de). Guard.raise itself still checks and records a group's draft on either side of Draft; only its one caller keeps two raises from overlapping. Browse.Run starts the browser and admits its task in two steps: a call that got the browser as another task ended and closed it is admitted onto a closed session and fails with that error, nothing drafted and nothing sent.
  Closed (2026-12-13): The agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306), so no page holds a request.

- G012 — node: n.loop — volatility: low — last_reviewed: phase-0
  Which model sub-agents use by default.
  Assumed: the main model, until the owner picks another in Setup. Reversible: yes.
  Blocks: none.

- G013 — node: n.tools — volatility: medium — last_reviewed: phase-5
  Which results page `search` reads when the owner has set none.
  Assumed: DuckDuckGo's plain-HTML results page (a GET needing no key, account or JavaScript); a bot wall there is a reading like any other, and the agent can search through `browse` instead. Reversible: yes (one setting).
  Blocks: live search with no results URL set (fixtures set their own).
  Amended (2026-12-13): The `browse` fallback is gone with the agent's browser and the results-page setting with owner-side web research (G298); `search` runs only in the weekly sweep's band and always reads the constant tools.DefaultSearch, DuckDuckGo's plain-HTML results page. What stays open is the choice of that page.

- G014 — node: n.audio — volatility: medium — last_reviewed: phase-5
  The similarity at which a voice's embedding counts as a voice already heard or named.
  Assumed: until two voices are named, the threshold sherpa-onnx's speaker-identification example uses; after that, the point where same-voice and different-voice similarities among named stretches err equally (equal error rate). Reversible: yes (one named parameter; a relabel is a newer reading).
  Blocks: live speaker labels on n.audio (fixtures use distinct synthetic voices).
  Amended (2026-12-04): Built: MatchThreshold 0.6, the value the code takes from sherpa-onnx's speaker-identification examples, is the one threshold at which a stretch's embedding matches a voice in the voices table, named or not (server/audio/audio.go voice); no equal-error-rate fit among named stretches is built, so the threshold stays 0.6 however many voices are named. The speech binding probe's two synthetic voices fall either side of it: same-voice cosine 0.825 or more, cross-voice 0.212 or less (build/prefabs.jsonl, sherpa-onnx Go binding row; tests/probes/speech/binding).

- G015 — node: n.browser — volatility: high — last_reviewed: phase-5
  Google blocks sign-in from browsers that provide automation (Google developers blog, Aug 2020), and the texts link needs a Google sign-in in Plebian's browser. Built: the sign-in runs in a throwaway context with no agent attached, the wheel the owner's from the start; the Texts row also takes the cookies of a session signed in elsewhere as a JSON object, a Cookie header or a cURL command (feeds.CookieMap). Whether Google accepts the sign-in in Plebian's browser is checked at first run (first-run items texts.sign-in and texts.cookies).
  Assumed: the owner signs in within the throwaway context; if Google refuses, the pasted cookies pair the same way. Reversible: yes.
  Blocks: the texts half of A10 (live use only) on n.browser and n.feeds.
  Amended (2026-12-04): on a box without the browser the sign-in cannot open (issue 3: the Google circle opened a live view the server refused). The texts card carries sign_in, the box's browser being installed (feeds.Setup.SignIn, browser Box.Installed), and the app draws the Google circle unless it is false; the pasted-cookies field is always there (n.feeds D31, D32; n.app D27, D31). Installed says the browser's programs exist, not that they start: a browser that is there and fails to launch still answers 503 and the page comes and goes. Whether such a box should offer the sign-in at all was the owner's to choose; built as recommended (no circle).
  Closed (2026-12-13): The sign-in in Plebian's browser is gone; pasted cookies are the texts link's connect path (G304).

- G016 — node: n.browser — volatility: medium — last_reviewed: phase-5
  Chromium's DevTools endpoint on a localhost port takes no credentials, so anything that reaches the box's loopback, a networked `run` included, could drive the agent's signed-in browser.
  Assumed: the server holds DevTools over `--remote-debugging-pipe` and relays it to Playwright MCP and the live view on a Unix socket only the server user can open; if Playwright MCP can attach only over TCP, the port stays on loopback and networked `run` calls get a network namespace without the host's loopback. Reversible: yes.
  Blocks: n.tools' guarantee that the browser profile is out of the tools user's reach, on n.browser and n.tools.
  Amended (2026-12-04): Built: exclusion in time, not the assumed pipe relay or namespace. DevTools listens on a free port on 127.0.0.1 (--remote-debugging-port=0, server/browser/guard.go); the guard, the live view and Playwright MCP (--cdp-endpoint) attach over it; a networked sandbox job shares the host's network (bwrap --share-net, server/tools/sandbox.go). One gate, tools.Loopback (server/tools/sandbox.go, marked shortcut), keeps them apart: every networked job passes it in tools.Client.Do (run, use's library scripts, the brief's mechanic, any later caller) and holds it until the runner answers, which the runner does once the job's pid namespace is empty: a stopped call is ended through its sandbox's pid 1, read from bwrap --info-fd, a stop that comes before bwrap has written the pid waits for it, and an info fd closed with no pid kills bwrap's process group; browser.Launch takes the other side before Chromium starts and holds it until Chromium has exited; the side that finds the other held is refused with a reading (tests/tools/gate_test.go; n.tools D14 to D19). Until then run alone checked for the browser: use's networked library scripts passed no check, and a networked job already running kept the loopback when the browser opened (final audit at 7ecd1c7, issue 2). Of the other routes the agent's input steers, fetch, search and the owner's MCP servers (and the calendar feed, sharing the program's client) dial through tools.Transport, whose dialer refuses at connect time, on the address dialed, a loopback or unspecified address on an open browser's DevTools port (browser.Launch records it in tools.Loopback) and every loopback port while a browser's port is not yet known; redirects and names resolving to loopback pass the same check (tests/tools/devtools_test.go, tests/browser/devtools_test.go; n.tools D20 to D25; G266). Not closed: a restart of the server empties its in-process gate while the runner is still ending the jobs whose connections closed; a page in Chromium can send a blind GET to the port, whose answer it cannot read and whose number and target ids it does not know. The assumed design stays the better approach: it needs a new system dependency (slirp4netns or pasta) or a probe of --remote-debugging-pipe with Playwright MCP on the owner's OS, and it removes the refusals. Blocks now: a networked run, library script or mechanic while the browser is open (refused, not queued); the browser (browse, the live view, a sign-in) while one runs.
  Closed (2026-12-13): The browser's DevTools and the networked `run` are both gone: `run` has no network in any turn (G298) and the agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306).

- G017 — node: n.browser — volatility: medium — last_reviewed: phase-5
  Some sites read with POSTs whose bytes don't mark them as reads (a persisted GraphQL document sent only as an id, a search API that takes POST); such a read stalls on a held request.
  Assumed: held and drafted like any change, the body decoded in the draft so a search reads as a search; the owner's word lets it out, or the owner takes the wheel. Reversible: yes.
  Blocks: none (fixtures mark their reads).
  Amended (2026-12-04): Built: a request goes out as a read when its method is safe (GET, HEAD, OPTIONS, TRACE, QUERY) or its body carries, in its own bytes, a GraphQL document selecting only queries (server/browser/graphql.go); a beacon (Ping, CSP report) is failed, neither sent nor drafted; while the owner holds the wheel every request goes out. Any other request, a persisted GraphQL id or a search API's POST among them, is held in the agent action's group and drafted as its method, URL, every header and its body bytes as the page sent them, with no further decoding (Request.Shown, server/browser/guard.go), and goes out by browser_send on the owner's word (server/browser/browse.go; n.browser D5).
  Closed (2026-12-13): The agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306), so no page's POST is held.

- G018 — node: n.loop — volatility: high — last_reviewed: phase-5
  In a turn the owner opened, a page read along the way can steer a later outbound read to an address that carries words the turn holds: the Rule of Two's third leg, reached by reading.
  Assumed: accepted as the price of research, bounded by structure: browser and research sub-agents hold only their task and their own readings (never the memory bands or lookup), landing turns draft their outbound reads, and every outbound read is in the store byte for byte. Reversible: yes.
  Blocks: none.
  Amended (2026-12-04): two of the three bounds are built, and the third holds only for the agent's own calls. The browse sub-agent holds only its task, Playwright MCP's tools and its own readings (server/browser/browse.go Browse.Run). The heard and output readers hold no tools (server/loop/sub.go readHeard, readOutput). There is no research sub-agent. A read that reaches out is drafted in every turn except one opened by an owner message, a kept order or the clock (server/loop/exchange.go; core.Opener.WordToGoOut), so a landing's turn drafts its outbound reads. Each call's input is kept in its sealed turn, and each browse sub-agent tool call's input and output is kept in sub_readings (server/loop/sub.go keepRaw). The read requests a page sends while the browse sub-agent drives it (safe methods and GraphQL queries) go out at once and are recorded nowhere (server/browser/guard.go paused). The bytes those requests carried are therefore not in the store; only the sub-agent's tool calls that set them off are.
  Amended (2026-12-13): The browse sub-agent is gone with the agent's browser (G304); `fetch` and `search` run only in the weekly sweep's band (G298), where a fetched page can still name the next address and a request can carry the turn's words in its URL, so the Rule of Two's third leg stands there and only there.

- G019 — node: n.ops — volatility: low — last_reviewed: phase-0
  The watchdog interval (systemd WatchdogSec) has no spec, protocol or fitted source.
  Assumed: 60 s, the server beating at half of it (the sd_notify convention). Reversible: yes (one constant).
  Blocks: none.

- G020 — node: n.audio — volatility: medium — last_reviewed: phase-5
  The usual gap in speech that ends a stretch has no cold-start prior of its own in the Parameter schedule.
  Assumed: the schedule's one usual-gap prior (one minute) until the sleep pass fits the speech gap from the store's own pauses. Reversible: yes (a named function; a re-cut is a newer reading).
  Blocks: the speech-gap refit on n.audio.
  Amended (2026-12-04): no sleep pass fits the speech gap. The audio node's Gap is the constant core.Defaults.UsualGap, one minute (server/cmd/plebian/main.go). The sleep pass's usual_gap row holds the owner's gap between messages (server/loop/loop.go refitGap), and the audio node does not read it.

- G021 — node: n.audio — volatility: low — last_reviewed: phase-0
  A live frame's wall time: the phone's arrival clock jitters per frame.
  Assumed: the first frame's arrival time plus 20 ms (or 10 ms) per frame after it, lost frames concealed so the count holds. Reversible: yes.
  Blocks: none.

- G022 — node: n.loop — volatility: medium — last_reviewed: phase-5
  TP-07 makes a question a call whose reading is the owner's reply; the provider wire formats need a tool result in the very next request.
  Assumed: `ask` returns at once ("asked"), the question stays open in Open, and the owner's reply arrives as the next owner message, which closes it. Better: a job whose result is the reply, once jobs carry results across exchanges. Reversible: yes.
  Blocks: none.
  Amended (2026-12-04): `ask` returns at once ("asked; the owner's reply arrives as their next message"), and the question stays open in loops (server/loop/coretools.go). The owner's next message closes it when the reply retraces at least FollowedShare of it. A reply that retraces none of the open questions and drafts, and runs shorter than the median line, closes those shown by the newest sheet that holds any of them (server/loop/loops.go answered, newestOpen). Any other reply leaves the question open until the held-loop release. Until the question pool holds ColdStart samples, the release comes after a day; after that, once the question has been open longer than any question has stayed open. No job carries the reply as a result.

- G023 — node: n.proof — volatility: low — last_reviewed: phase-0
  Scenarios drive time and texts through outside surfaces only, but the release binary reads the host clock and Google Messages.
  Assumed: install takes `--clock-source` (a time endpoint) and `--texts-source` (the texts fixture's endpoint), empty by default; tests set them, the owner never does. Reversible: yes.
  Blocks: none.

- G024 — node: n.audio — volatility: low — last_reviewed: phase-0
  Threads per speech model on the box.
  Assumed: every core the box has (runtime.NumCPU), since the audio node runs one model at a time. Reversible: yes.
  Blocks: none.

- G025 — node: n.tools — volatility: low — last_reviewed: phase-2
  The runner keeps at most 1 MiB of each output stream; no spec bounds a reading.
  Assumed: 1 MiB per stream, cut and marked "[cut at 1 MiB]". Reversible: yes (one constant, tools.MaxOutput).
  Blocks: nothing.

- G026 — node: n.feeds — volatility: low — last_reviewed: phase-4
  No spec gives how long a feed waits after its connection fails.
  Assumed: half the owner's usual time to answer, the cadence the calendar fetch already keeps, so a broken connection retries within one stop window. Reversible: yes (feeds.retry).
  Blocks: nothing.
  Amended (2026-12-13): The retry is now the owner's usual time to answer itself (feeds.retry returns usual, server/feeds/land.go), and the calendar fetch whose cadence it matched is gone (G306); texts are the one feed that retries.

- G027 — node: n.feeds — volatility: high — last_reviewed: phase-5
  libgm pairs from Google cookies that only n.browser's throwaway context can supply, and n.browser is not built yet.
  Assumed: the texts feed speaks the library's interface (pair, status, stream, send) over HTTP to a link endpoint, which the fixture serves; a libgm-backed link implementing the same Link interface in-process joins when n.browser hands over cookies. Reversible: yes (one Link implementation).
  Blocks: the texts half of A10 for live use.
  Closed (2026-12-01): built — libgm runs in process behind the Link interface (server/feeds/messages.go); the owner signs into Google in Plebian's browser in a throwaway context and the cookies are handed over (server/browser/signin.go); the fixture is a fake Google Messages at libgm's HTTP boundary (tests/fixtures/texts); driven by A10 and tests/feeds TestText*; n.feeds D4–D8, n.browser D6–D7.

- G028 — node: n.tools — volatility: low — last_reviewed: phase-5
  The agent opens a PDF "the way it reads any file" with the host's pdftotext (the sandbox sees the host's /usr); install puts poppler-utils on through apt when it is missing (L0051), and A01 removes it before installing to check that.
  Assumed: a Debian-family host with apt-get; on another, install names the package to add. Reversible: yes (ship a reader under bin/ like bubblewrap).
  Blocks: PDF reading on a box without apt-get.
  Closed (2026-12-13): Put-out and poppler are gone with mail, and A01 installs no system package (G305).

- G029 — node: n.store — volatility: low — last_reviewed: phase-4
  No spec says whether a bucket, once set, can be unset, or whether the nightly backup copies a bucket's originals.
  Assumed: a bucket once set stays (the storage card takes another bucket, not none); originals in the owner's bucket are not copied again by restic, which backs up the store and any originals still on disk. Reversible: yes.
  Blocks: nothing.

- G030 — node: n.loop — volatility: medium — last_reviewed: phase-5
  TP-11 names three clock windows (same weekday within 90 minutes, the same time of day standing in until a step has two weekly periods, the same date within a day and three hours); only the daily one is built, and the clock opens at the time of day of a past run in the window.
  Assumed: daily windows over page days (cut at 4 am); the turn opens at the earliest past run's time of day that the rule of succession holds for. Reversible: yes (loop/clock.go).
  Blocks: nothing (A13 needs the daily window).
  Closed (2026-12-01): built — server/loop/clock.go keeps the time-of-day window until a step's runs span two weeks, then the weekday window; the date window where its rule-of-succession estimate beats it; widths from core.Params (tests/loop/clock_week_test.go, n.loop D25–D27). The readings are G112.

- G031 — node: n.underlay — volatility: medium — last_reviewed: phase-4
  The lamp prices a heard word by its chance in the heard body, so a box that has heard little wakes on no landing: a word unseen before reaches the 10-bit line only once the underlay holds about ten thousand words (a few days of talk, or about a thousand short messages).
  Assumed: as specified; the first days, landings land and light nothing, and the owner's own words drive the agent. Reversible: yes (a prior for the heard body's frequencies, such as the English word frequencies the grammar already ships, would let a new box wake sooner).
  Blocks: nothing (A08 builds a lived-in body first).

- G032 — node: n.browser — volatility: low — last_reviewed: phase-5
  Resolved: each release carries plebian-browser-linux-<arch>.tar.gz, built by server/browser/bundle/build.sh from Node.js (pinned by nodejs.org's checksum), Playwright MCP 0.0.86 (npm ci against the committed lockfile) and the Chromium that Playwright pins. Install fetches it by the sum stamped into the program and its .sha256, stages it root-owned, checks Chromium's libraries from the staged copy (Playwright's list when the loader finds any missing) and swaps it in whole (L0051). Still open: the fetch runs only from a release (CI tests the same bundle from the same script); Playwright's Debian 12 arm64 list has run only on the owner's box; the download has no deadline and apt does not wait for a held dpkg lock.
  Assumed: the release's bundle is the one acceptance built and tested from the same script and pins. Reversible: yes (install --browser-from <dir> or none).
  Blocks: nothing.
  Closed (2026-12-13): The agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306); no release carries its bundle.

- G033 — node: n.loop — volatility: medium — last_reviewed: phase-5
  The n.loop guarantee that a call still running when its turn would end becomes a job (its result arriving later as an inbound) is not built: every call runs to its end inside the exchange, and a standing step's stop window blocks the exchange while it waits.
  Assumed: calls finish within the exchange (the runner's timeout bounds them); the "readings" inbound already carries results into a later exchange, which is where jobs would land. Reversible: yes.
  Blocks: long-running calls (a build, a long download) hold the loop until they end.
  Closed (2026-12-01): built — a call still running when another inbound arrives becomes a job with an id; its result opens a later turn under that id with the opener and marks of the turn that started it; a step with standing is a job from its announcement, so the stop window no longer blocks; jobs survive restarts (server/loop/jobs.go; n.loop D10–D13, D18; A14, A16).

- G034 — node: n.tools — volatility: high — last_reviewed: phase-4
  The sandbox's networked runs share the host network, where Chromium's DevTools listens on loopback with no credential. Held now by time: a networked run refuses to start while the browser is up, and the browser closes when no task, live view or held request needs it. A pipe-only DevTools (or a network namespace without host loopback) would hold it by place instead.
  Blocks: a networked run while a held browser request waits for the owner.
  Closed (2026-12-13): `run` has no network in any turn (G298) and the agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306).

- G035 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  Dependencies in use without a probe row: go-imap v2.0.0-beta.9 and go-ical (n.feeds), coder/websocket v1.8.15 (n.api, n.browser), the sherpa-onnx Go binding v1.13.8 (n.audio; the speech probe ran the Python wheel 2.0.3, same models), tailscale.com v1.106.1 tsnet (n.api; needs the owner's tailnet), universal_ble 3.3.0 (n.app_device; needs the owner's phone and Omi). Each is exercised by its node's tests against fixtures (the IMAP fixture is built on go-imap itself, so those tests do not separate the library from the fixture).
  Assumed: the tests stand in for probes until a probe at real dimensions runs twice per arch (a Dovecot IMAP server with a year of mail and IDLE; the Go speech binding on the probe's audio; tsnet and BLE at first run). Reversible: yes.
  Blocks: nothing yet; a misbehaviour at the owner's dimensions would surface first on the box.
  Closed (2026-12-01): each dependency has a prefabs.jsonl row at the version in use and a probe through Plebian's own code, run twice per arch by probes.yml's in-use job (tests/probes/{speech/binding,sandbox,imap,ical,tailnet,qr}); universal_ble stays deferred in its own row; build/scripts/check.py check_prefab_coverage fails any direct dependency without a row at its version (n.proof D12).

- G036 — node: n.recall — volatility: medium — last_reviewed: phase-5
  TP-T16 (flat per-turn work on a million-turn store) and TP-T17 (fewer re-tells and repeated struck steps than a plain recent window over a year-long thread) are not built as tests. TP-T16 needs a synthetic store at the grammar and use-table level (sealing a million turns through the loop is hours per run); TP-T17 needs a year-long replay thread and a fixture model that answers only from what is in view.
  Assumed: the structure L0001 names holds TP-T16 (ink is not a per-lookup sum over every use; the sqlite probe shows the indexed lookup itself grows 8× from 1K to 1M turns on both arches). Reversible: yes (both tests run on the store and the assembler from outside, as the other TP tests do).
  Blocks: the intent predicate's TP-T1…T17 clause.
  Closed (2026-12-01): built — TP-T16 and TP-T17 are tests (tests/recall/flat_test.go, tests/recall/remembers_test.go) with their demons seen red, run weekly and on memory changes on amd64 and arm64 by .github/workflows/memory.yml.

- G037 — node: n.proof — volatility: medium — last_reviewed: phase-5
  The Omi simulator's offline storage needs values the firmware takes from hardware or from older sources not in the clone: the card size (the ring's capacity), live-persistence custody, and the 3.0.17-3.0.19 and pre-3.0.17 layouts and error bytes.
  Assumed: the card is sd_card.h MAX_STORAGE_BYTES (capacity 1,105,848 records); custody never grants LIVE_PERSIST (no LIVE_MARK); older firmware reuses the ring's 440-byte packed blocks with the wire shapes and status bytes Omi's app parsers expect (marked `gap:` in tests/fixtures/omi/storage.go). Reversible: yes.
  Blocks: none.

- G038 — node: n.proof — volatility: low — last_reviewed: phase-0
  The simulator's DIS serial and starting battery level are per unit, and the firmware source fixes neither.
  Assumed: serial 5045424C49414E31 (16 uppercase hex, the unit_id.h shape) and 100 percent, both flags of `fixture omi`. Reversible: yes.
  Blocks: none.

- G039 — node: n.app_device — volatility: medium — last_reviewed: phase-5
  Omi's app drives BLE through its own native Pigeon bridge, not a pub plugin; the usual plugin (flutter_blue_plus) carries a non-OSI license. Porting Omi's native Kotlin would be the closer match.
  Assumed: universal_ble 3.3.0 (BSD-3-Clause) behind DeviceTransport; reconnects use Android autoConnect after the first link. Reversible: yes (one class behind the seam).
  Blocks: nothing in CI (the simulator stands in); first contact with a real Omi (PL-08 probe).

- G040 — node: n.app_device — volatility: medium — last_reviewed: phase-5
  Offline files on the wire: the server as built takes u16 LE length + Opus frame per element and X-Omi-File-Timestamp in device ms (server/api/API.md states device milliseconds, as the code does). A stored read is split into runs at a device-clock step over 60 s (Omi ringRecordGapBreakSeconds), one POST per run; a record whose timestamp carries the uptime flag joins the current run; a run with no known time starts at the file's listed time, else now minus its frame count at the codec's frame rate.
  Assumed: the server code at 7f8ad53 is the contract. Reversible: yes (app/lib/device/omi_device.dart packRuns).
  Blocks: A06 if the server moves to per-packet timestamps.

- G041 — node: n.app — volatility: low — last_reviewed: phase-0
  Choices the API does not settle: kept orders are quoted as kind `line` (the quote kinds have no order); Deploy shows on a brief item whose state is `ready` (/v1/week lists no candidates); entry lines carry no time, so they quote but do not long-press into taps; the browser live view sends typed text as `text`, Enter on submit and Backspace from its own control (no Tab or Escape control); a notification is raised for every `notify: true` message even with Today on screen; the paired device's name is the OS name and host name.
  Assumed: as listed. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-13): The browser live view is gone (G304); the other choices stand as listed.

- G042 — node: n.app — volatility: low — last_reviewed: phase-0
  Live audio has no per-frame acknowledgement: frames handed to a socket that then fails count as sent (at most the socket's buffer is lost on a drop; everything before is on disk in the spool until sent).
  Assumed: acceptable until the API acks frames. Reversible: yes.
  Blocks: nothing.

- G043 — node: n.app — volatility: low — last_reviewed: phase-0
  The app talks plain HTTP to the server's tailnet address (WireGuard encrypts the path), so the manifest allows cleartext traffic.
  Assumed: tailnet-only reach, as PL-07 specifies. Reversible: yes (a network security config scoped to 100.64.0.0/10 and the tailnet's DNS names).
  Blocks: nothing.

- G044 — node: n.app — volatility: medium — last_reviewed: phase-5
  The APK cannot be built in the build session (the Android SDK host is not reachable); `flutter build apk` runs only in CI. It compiles there, Kotlin included (app run 45990998691: assembleDebug passed after L0050); it has not yet run on the emulator or a phone.
  Assumed: the debug build's compile stands for the release build's. Reversible: yes.
  Blocks: nothing at build time; first run on a phone is the check.

- G045 — node: n.ops — volatility: medium — last_reviewed: phase-5
  This week's brief has no producer: the API's Week hook is never set, so the brief is always empty; the sweep, the mechanic and repository issues are not built; a deploy replays pages only (not requests), and a differing page blocks the deploy with no owner-approval path.
  Assumed: the updates card, the health block and the deploy gate stand without the brief. Reversible: yes.
  Blocks: the n.ops This week clauses.
  Closed (2026-12-01): built — the weekly sweep, the propose tool, the standing lane by record, decisions read from signed events, the mechanic or an issue, CI to a candidate, replay and deploy (server/ops/brief.go; tests/ops/brief_test.go; n.ops D13–D15).

- G046 — node: n.tools — volatility: medium — last_reviewed: phase-5
  The library, skills, `use describe` and owner-added MCP servers (with the unannotated-is-outside-change rule, n.tools D3) are not built; the band carries each tool's full definition.
  Assumed: the built-in tools and the browser sub-agent cover the scenarios. Reversible: yes.
  Blocks: n.tools D3; owner MCP servers.
  Closed (2026-12-01): built — one `use` tool over skills, agent-written scripts and owner MCP servers (streamable HTTP), `use describe`, unannotated is outside change (server/tools/library.go; tests/tools/library_test.go; n.tools D3, D6).

- G047 — node: n.loop — volatility: medium — last_reviewed: phase-5
  A sub-agent call past its B is refused instead of dropping its oldest readings, browse results are not split into parts, and the night's read runs as an ordinary clock turn, not a sub-agent.
  Assumed: browse tasks stay within the sub-agent's B in the scenarios. Reversible: yes.
  Blocks: long browse tasks.
  Closed (2026-12-01): built — the sub-agent reads in parts within B, drops its oldest readings with thinking stripped, stops on its own words; browse and long lookups run on it (server/sub, server/loop/sub.go; tests/loop/sub_test.go; n.loop D8, D9).

- G048 — node: n.ops — volatility: low — last_reviewed: phase-5
  bubblewrap ships as the build runner's Ubuntu 22.04 binary (apt), not built from a pinned tag with a checked hash, so the artifact depends on the runner's apt state.
  Assumed: Ubuntu 22.04's bubblewrap package. Reversible: yes (build from a pinned tag in CI).
  Blocks: byte-reproducible releases.

- G049 — node: n.app — volatility: low — last_reviewed: phase-5
  The app's halves of A09 and A13 have not run against the server under test on the emulator. A05 and A06's app halves pair with the server under test built from the commit (tests/seams/serve.sh), on the host and on the emulator.
  Assumed: the widget tests and the device-seam tests stand in until the emulator job runs against the release server. Reversible: yes.
  Blocks: the n.app→n.api and n.api→n.app seams.

- G050 — node: n.app — volatility: medium — last_reviewed: redesign
  The tuned look settings (density, transition, curl, tower height, sun distance, lamp size, glass opacity, shadow colour, shadow pixel, live clock, hour, day cycle, latitude) are fixed at the conventions' tuned values; the design gives them no control and no store.
  Assumed: the tuned values (conventions: Light and material). Reversible: yes (a settings record on the phone or the server).
  Blocks: the owner tuning the look; a live clock or real latitude.
  Amended (2026-12-07): the tuned values are the design artifact's data-props defaults (docs/design/reference/App.dc.html), not the conventions' list where the two differ (G286): the day cycle is on. look_test holds each of the 13 to the artifact's by name, and the app's code constructs no Look but that constant (n.app D39).

- G051 — node: n.app — volatility: low — last_reviewed: redesign
  The light model's constants are the reference engine's (docs/design/reference/app-logic.js): the atmosphere's optical depths, E0 and the 0.4 sky share, the twilight fits, the moon's 0.27 lux, the white-balance and exposure curves, the Purkinje coefficients and the 0.5 in the lamp height; so are the hatched bars' 55% fill and the 40-bar waveform. None is cited in the reference.
  Assumed: the reference's values, unchanged, as the owner's own (look_test.dart checks the port against them). Reversible: yes.
  Blocks: nothing; sources would let them be cited.

- G052 — node: n.app — volatility: medium — last_reviewed: phase-5
  Not yet built from the conventions. Stage 2, the light: the glass towers' coloured shadows and the Fresnel glow on box faces (the shader), the live clock's tick and the day cycle. Stage 3, the motion: the body physics of page changes (wind out, curling stones in, same-identity glide, collisions), a new item launching from where it was made, and consuming settled items into a door. Pushed pages slide in; top-level pages switch at once.
  Assumed: the lit floor and slabs, the sweep and morph, grow, pop-in, the pill and back carry the look until then. Reversible: yes.
  Blocks: the conventions' Motion and Light sections in full.
  Closed (2026-12-01): built — the reference's shadow shader, face and wall light, the 30 s clock and the day cycle; wind, stones, glide, launch, grow, consume and contacts, with parity tests against the reference's own functions (app/lib/ui/stage.dart, motion.dart, light.dart; n.app D6–D9).

- G053 — node: n.app — volatility: high — last_reviewed: phase-5
  Built: Deny on proposals (a signed skip), the archive and its door, a sent message's quote after a reload, taps in search, a day row's line, the model's role assignments (a fallback choice replaces the fallback). Not built: Place and Drop circles on a draft (settled: a draft runs only on the owner's own words, agent.md and A10), reminders with done and dismiss, several notes per tap (the API holds one, with no time).
  Assumed: each waits for the owner's word or a server change. Reversible: yes.
  Blocks: those parts of the design.

- G054 — node: n.app — volatility: medium — last_reviewed: redesign
  Derived from the conventions where the design is silent (each to confirm): today's row (the day by the hour) and the night's claims top chat; the ribbon is 24 hatched bars with the taps as marks above them; the heard day sits behind a door on the day page; draft states map waiting → PENDING (yellow bubble), ran → PLACED (green), declined → DROPPED (red), failed → FAILED (red); a closed question is a clear square; a tool step is a clear square and a browser step's ↗ circle opens the live view; queued and refused messages show the word in their stamp; presence (the agent working) is not shown; the Omi page pairs pendants in a grow bubble; feed and system forms are nested grow bubbles of fields with a check on the last; the live view's wheel is a toggle and its keys field shows only while held, x for backspace; the first run is a page with the code field; search results open under a header that counts each body; a tap's stamp says how it was made and its nearest heard line carries the mark; the find circle and a tap note's check pop in once there is text; a tap's one note is an orange square with an x that takes it off; a proposal reads PENDING, APPROVED or DENIED and offers the one signed decision its state allows (approve, grant, or deploy once ready); a tool step says only PENDING (held) or FAILED; the nav's labels carry their dot's state for TalkBack; Settings → Model shows the server's model status above its fields; pages not on view refetch when shown.
  Assumed: as listed. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-13): The grant circle and the Standing lane are gone (G299), and so are the browser step's live view and the browser draft (G304); a proposal offers approve, or deploy once ready.

- G055 — node: n.app — volatility: low — last_reviewed: redesign
  Where the reference prototype departs from the conventions, the conventions are built: chat's left padding is 14 (the prototype has 24); the day cycle is off; gaps between boxes and controls the prototype hand-picks (10, 8, 7, 5) are the rim, and the 3 and 4 between lines in a box are the 2 a message's STAMP sits below its TEXT; the toggle and the role labels take their own width (not 118 and 72); the day header's date is black (not #9A9A9A); zero counts show nothing (WAITING, a draft's record, a day's heard); unplayed waveform bars stay ink and the playhead is vivid while playing; reduced motion fades in the conventions' 0.2 s. Vivid stays on tap marks, the count badge and the open-tasks dot as the prototype draws them, though the conventions keep vivid for what is being operated.
  Assumed: the conventions win. Reversible: yes.
  Blocks: nothing.

- G056 — node: n.app — volatility: low — last_reviewed: redesign
  The conventions fix type in px and rows at 36 and 48; n.app binds text to the system font size. Rows are minimum heights that grow, header rows wrap, and nav labels scale down to fit the pill. The constitution's "Today" (A03) is chat; A05's ribbon is the hatched ribbon.
  Assumed: accessibility over fixed metrics. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-04): the open nav's labels scale down as one row, at least G.margin (the pill's gap between the head and CHAT) apart, the gaps scaled with the row (issue 3: each label had scaled alone in its fifth, JOURNAL smaller than its neighbours on every phone; n.app D26, D30). At a text scale of 2 the labels draw slightly smaller than at 1.3, the wordmark head taking width from the row.

- G057 — node: n.app — volatility: medium — last_reviewed: redesign
  These prototype-absent items are kept in the prototype's style because an original spec requires them. Today's row tops chat as Journal's day row (original PL-01 'Each night's page tops it'). The ribbon sits in the day header (original PL-03 and PL-04, the n.app guarantee). The heard door and page stay (original PL-03 peek; PL-02.8 settling needs heard lines reachable). The search header counts each body (PL-03). A tap's stamp says how it was made (original PL-04). Model and Pair have status lines (PL-08). The setup forms are nested grow bubbles (PL-08). Pendants stay on the Omi page (PL-08). Questions and browser steps appear in chat (PL-09). These stage 1 additions were removed: claims and the ribbon on chat, '· LIVE', counts under a day row, the heard count in the day header, the note's x circle, the find circle, and the tap's discuss circle (its line quotes, original PL-04).
  Assumed: the original handoff outranks the prototype on what exists; the prototype outranks stage 1 on how it looks. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-13): Browser steps are gone with the agent's browser (G304); questions still appear in chat.

- G058 — node: n.app — volatility: medium — last_reviewed: redesign
  Derived where the prototype is silent. A browser draft is a cart card: tag DRAFT, its held request bodies as TEXT (else 'METHOD url'), the first URL without its scheme as STAMP, and ↗ to the cart page while pending. The cart page shows the whole shown text, the step's record and a discuss circle. A heard line inside a tap names only its speaker, and is read 'heard · speaker'. A decided proposal stays in place while its colour sweeps (T) and is then consumed (the door counts it). Approve is labelled for the action it signs (Approve, Grant or Deploy). Model's role rows show only once a listing exists. The ribbon shows only when the day has talk or taps. The note's save circle and Model's connect circle are always shown, as in the prototype; the D1 kill test types the owner's words into a field before pressing that field's circle.
  Assumed: as listed. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-13): The browser draft's cart card and cart page are gone (G304), and Approve is no longer labelled Grant (G299); the rest stands as listed.

- G059 — node: n.browser — volatility: medium — last_reviewed: redesign
  A browser draft's shown text writes request bodies raw (form-urlencoded or JSON), not 'decoded for reading' (PL-01). The app reads the URL and bodies by parsing Request.Shown's layout (app/lib/ui/common.dart heldOf).
  Assumed: the app parses 'METHOD URL' / headers / blank / body; requests a blank line apart. Reversible: yes.
  Blocks: a readable cart text; a layout change in Shown() breaks the cart card. Closes when: the draft event carries each held request's method, url and decoded fields.
  Closed (2026-12-13): The agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306), so no browser draft has a shown text.

- G060 — node: n.app_device — volatility: medium — last_reviewed: phase-5
  universal_ble 3.3.0 connects by MAC with BluetoothAdapter.getRemoteDevice and names no address type. On Android 14+, Omi's app connects with getRemoteLeDevice(address, ADDRESS_TYPE_RANDOM) (OmiBleManager.connectGatt, with a comment saying that is the correct type). After a phone restart, the stack may not know the Omi's address type until a scan sees it.
  Assumed: the stack keeps the address type it learned from the pairing scan; first-run item omi.phone-restart (phone restart, then the Omi links without pairing again) checks it; if it fails, pairing again from Pendants scans and links. Reversible: yes (BleTransport only).
  Blocks: first-run item omi.phone-restart on Android 14+ phones. Closes when: an upstream universal_ble change or fork that passes the address type, or the native port G039 names.

- G061 — node: n.app_device — volatility: medium — last_reviewed: phase-5
  During recording transfers, Omi's app holds a partial wake lock inside a dataSync foreground service (SyncTransferForegroundService.kt, issue #5221). Plebian's connectedDevice LinkService holds no wake lock.
  Assumed: the foreground service plus Bluetooth notifications keep offline sync moving with the screen off; checked by first-run items omi.locked and omi.range. Reversible: yes.
  Blocks: nothing in CI. Closes when: a failed screen-off sync on the owner's phone.

- G062 — node: n.app_device — volatility: medium — last_reviewed: phase-5
  Stored audio is posted with the clock offset read at the latest connect. A stretch recorded before an earlier time sync and not synced at that connect carries that earlier skew; the firmware keeps no per-record clock history.
  Assumed: a stretch syncs at the first connect after it is recorded (sync starts on every link). Reversible: yes.
  Blocks: nothing. Closes when: a firmware or API field carrying the clock state per record.

- G063 — node: n.app_device — volatility: medium — last_reviewed: phase-5
  The battery-optimization exemption is asked once each time a pendant is paired, through the system's own dialog, as Omi's app asks it. If the owner declines, the OS may stop the links in the background, and on Android 12+ LinkService's sticky restart may be refused.
  Assumed: asking at pairing, not at every app start, matches Omi's single onboarding ask. Reversible: yes (one method-channel call in OmiPairing.choose).
  Blocks: nothing.

- G064 — node: n.underlay — volatility: medium — last_reviewed: phase-5
  Thread-side twin of G031 (extend G031 or new). The lamp also prices a heard word by its thread information, and a thread of n words caps that near log2(n). A word reaches the 10-bit line only once the thread holds about a thousand words per use of it. So on a new box, nothing heard wakes anything until the owner has written a few thousand words, however rare the heard words are. Measured: invoice, culvert and pipe read 6.75 bits on A08's original thread.
  Assumed: As specified (TP-07 heard wake, TP-01 lamp, recall.Info past ColdStart); A08 builds a lived-in thread first. Reversible: yes (server/recall Info for grammar.Thread).
  Blocks: nothing (A08 builds a lived-in thread). Closes when: if the thread side gets a prior: the English word frequencies the grammar already ships, as G031 suggests for the heard side.

- G065 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  Better approach, one sentence (settled stays settled): a batch a feed delivers at once (a texts or mail backfill on first link) could count as one arrival, as a live Omi stream now does, so a feed whose history is one burst would not ask 'quiet … (0s), longer than its longest quiet so far (0s)' after its first second of quiet.
  Assumed: As specified: each message is an arrival, timed when the server lands it; at cold start the first quiet past the burst's processing gaps asks once (A08 shows two such texts questions). Reversible: yes (server/watch, server/feeds Put).
  Blocks: nothing (the question is asked and answered like any other). Closes when: an owner decision on whether a backfill counts as one arrival.
  Amended (2026-12-13): Mail is gone (G305, G306); a texts backfill on first link is the batch that stands.

- G066 — node: n.audio — volatility: medium — last_reviewed: phase-5
  A live stream's newest frame is kept in memory and written to the store only when the stream closes (avoids a store write per frame, about 50 a second). After a crash mid-stream, the Omi's quiet counts from the stream's first frame, so one early question is possible. A stall inside an open stream asks once but does not join the quiet history.
  Assumed: a crash is itself a quiet from the server's view; the app opens a new socket on each Omi reconnect (app/lib/link.dart attachOmi), so a reconnect's quiet is recorded by Opened. Reversible: yes (server/watch).
  Blocks: nothing. Closes when: if early questions after crashes show up: write the newest frame when a stretch lands.

- G067 — node: n.app — volatility: medium — last_reviewed: redesign
  The shadow pass's cost on a mid-range phone is unmeasured. Per shadow pixel there are at most 96 ray-box tests per tower, for the 24 towers nearest the screen at most, over (width/2) x (height/2) pixels. It is redrawn only when a tower, the scroll or the light changes. Nothing in the build runs it on a phone GPU; flutter_tester rasterises it on the CPU at about 1.4 s per pass.
  Assumed: the reference's cost, as the owner tuned it on the prototype. Reversible: yes (fewer towers, or redraw only at rest).
  Blocks: knowing whether a page change holds 60 fps on the owner's phone.
  Amended (2026-12-07): the app's light is the artifact's day cycle (G284, G286), so the light moves every frame and the shadow pass is redrawn every frame the app is on screen, with one image made a frame (toImageSync). Counted from the timeline on flutter_tester at the default Look, 3 frames a page: 0 widgets built and 0 render objects laid out per cycling frame on every page (45 and 37 at 69ac3f3 with the cycle on), 1 light pass and 1 shadow pass (n.app D44), and the whole stage layer painted: chat 339 render objects (26 paragraphs), Journal 149 (7), Tasks 179 (10), Omi 106 (3), Settings 202 (8), a pushed day page 253 (16); text is painted again, never laid out. One pass of 205 × 457 shadow pixels takes about 4.8 s on flutter_tester's CPU rasteriser, which says nothing of a phone. Over 10000 cycling frames flutter_tester's resident memory grew 12800 KB, linearly (1.3 KB a frame; in the same process and in this order, 10000 frames each, from the second of seven samples to the last: a plain spinner 5868 KB, the app with its cycle held −10508 KB, its second sample one high reading and 744 KB from the third on, the app cycling 12800 KB, the spinner again 2032 KB), while the Dart heap after a forced collection stayed level (127313 to 128005 KB): native or allocator memory, not explained. No frame is asked for while the app is off screen (D43). Not measured on any phone: the frame's time, what a stage that never rests draws from the battery, native memory over a long session. A repaint boundary between the content and the lit layers waits for that measurement. The app's suite takes 235 to 249 s on the build box's 4 cores (203 to 224 s at 69ac3f3). This entry now blocks knowing whether the cycling stage holds the display's rate on the owner's phone, and at what cost to its battery.
  Amended (2026-12-08): the first run asks the owner's phone for the shadows and for a page that scrolls without stutter while they move (`phone.shadows`, tests/probes/owner/first_run_checklist.md item 16); nothing asks the battery's cost.

- G068 — node: n.app — volatility: low — last_reviewed: redesign
  Where the port departs from the reference engine for Flutter (each to confirm):
- The scene is read after every frame, not on each state change, so a body restarts its curl only when its own layout moved.
- Leaving a page finishes a section closing or an item being consumed instead of dropping it.
- A closing grow bubble keeps its contents drawn, taking no room, while it shrinks; the reference shrinks before the state changes, and the picture is the same.
- A popped page stays until its last box has left the screen.
- A page's boxes that load after it arrives come in as its stones.
- A queued message and its echo are one body (chat:m:<client_msg_id>).
- The shadow pixels are aligned to the page's content and cover the screen only; the reference's canvas is 1.5 screens tall from 210 px above. The per-pixel jitter pattern therefore differs.
- The shader's tower count is a float and each tower's absorption a vec4.
  Assumed: as listed. Reversible: yes.
  Blocks: nothing.

- G069 — node: n.app — volatility: medium — last_reviewed: redesign
  The shadow shader's pixel output was not compared with WebGL: SwiftShader exhausts memory compiling it. Parity is its source text (engine_parity_test checks it is the reference's with the listed substitutions) and its uniforms (checked against the reference's draw() run with a stand-in GL).
  Assumed: the GPU runs the same GLSL the same way. Reversible: yes (a GPU runner).
  Blocks: nothing.
  Closed (2026-12-07, wf/r20-light f2f546c): the shader does compile on SwiftShader: Chromium 158's ANGLE on Vulkan SwiftShader (Playwright's headless build on the build box) compiles and draws it when the artifact runs with its own runtime. Fed the uniforms the app computes for the artifact's own scene, the app's pass draws the artifact's WebGL pixels to one 8-bit step in every channel at one hour in each regime of the reference's light(): 0, 5.25, 5.5, 6 and 12 (engine_parity_test against app/test/app/reference/webgl/, captured by webgl.js; n.app D41: with uChroma fed as 0 the worst channel is 19 steps off). The capture is held to those five hours and to the reference file's hash. Its limits are in G287 (the capture's towers and canvas, one hour a regime); no phone GPU has run it (G067).

- G070 — node: n.ops — volatility: medium — last_reviewed: phase-5
  The pi job turns off kernel.apparmor_restrict_unprivileged_userns on its ubuntu-24.04-arm runner, when the switch exists, so bubblewrap can run inside the Debian 13 box.
  Assumed: the runner image enables Ubuntu 24.04's default restriction, and a Debian or Raspberry Pi OS box has no such switch. Reversible: yes (run the job on ubuntu-22.04-arm instead).
  Blocks: TestOwnerPath's sandboxed step in the pi job if the assumption is wrong. Closes when: the first pi job run.

- G071 — node: n.tools — volatility: medium — last_reviewed: phase-5
  On Ubuntu 23.10 and newer, AppArmor confines unprivileged user namespaces; the release's bubblewrap at /opt/plebian/bin has no profile, so the tools sandbox cannot open namespaces there (extends G007).
  Assumed: the setup skill reports it at step 1 and install changes nothing outside its root; the owner decides about a profile or the switch. Reversible: yes.
  Blocks: shell steps on such hosts.

- G072 — node: n.ops — volatility: medium — last_reviewed: phase-5
  AG-09 and the n.ops guarantee name a `backup` command; none exists (backups run inside serve each night at the 4 am cut), and the usage line no longer names one.
  Assumed: the nightly backup inside serve covers what the spec needs. Reversible: yes (a `backup` command calling ops.Backup.Once as the server account).
  Blocks: nothing in A01–A20.
  Closed (2026-12-01): built — `plebian backup` runs the nightly backup now as the server's account, and its drill replays the newest page against the snapshot sent (n.ops D16).

- G073 — node: n.ops — volatility: medium — last_reviewed: phase-5
  update downloads the speech models (~530 MB) and the release's browser bundle (~240 MB) again even when the installed ones match their pins.
  Assumed: acceptable on the owner's connection. Reversible: yes (keep each file's pinned sum beside it and skip a match).
  Blocks: nothing.
  Closed (2026-12-01): built — `plebian update` keeps the speech models and the browser bundle when what is installed matches the release's pinned sums, file by file (server/ops/sums.go; n.ops D17–D19).

- G074 — node: n.ops — volatility: medium — last_reviewed: phase-5
  Pi 5 kernels use 16K pages; v0.0.1's arm64 program, speech libraries, restic, bubblewrap, Node and Chromium all have 64K-aligned LOAD segments (readelf), so they load; running correctly under 16K pages is unverified (CI runners use 4K).
  Assumed: they run. Reversible: yes (Raspberry Pi OS can boot its 4K kernel).
  Blocks: nothing known. Closes when: the owner's first run on the Pi.
  Amended (2026-12-13): Node and Chromium no longer ship (G304, G306); the program, the speech libraries, restic and bubblewrap stand.

- G075 — node: n.loop — volatility: medium — last_reviewed: phase-5
  TP-02 step 11's threshold (a sub-agent runs a tool whose readings have run longer than the median line, or that has none yet) is not built as written. Sub-agents run for browse, and for lookup rows longer than half of what B leaves after the request (the same 'half of the rest' rule as the strata fill).
  Assumed: the room-based threshold; scripted acceptance turns stay one model call per round. Reversible: yes.
  Blocks: sub-agents for fetch, run and read outputs that run long.
  Closed (2026-12-01): built — a sub-agent holding no tools reads a call's output when that tool's median reading runs longer than the median line, or when the tool has no runs yet; record calls and browse's summary are exempt (server/loop/sub.go; n.loop D14).

- G076 — node: n.ops — volatility: medium — last_reviewed: phase-5
  The first sweep comes a week after a model is first connected; PL-06 says weekly but not when the first sweep runs. The clock does not learn another cadence.
  Assumed: SweepEvery = 7 days from the first connected model (setting sweep_at). Reversible: yes.
  Blocks: a learned sweep cadence.
  Closed (2026-12-01): built — the sweep runs weekly by default; where the owner asked for its work in a window by the clock's rule, it opens there (loop.Window; n.ops D22, D23).

- G077 — node: n.ops — volatility: medium — last_reviewed: phase-5
  The mechanic's interface is underspecified. Built: the owner's command runs in a clone under the outside folder, as the tools user with the network, with the item text in $PLEBIAN_TASK (modelled on a coding agent's headless mode, e.g. `claude -p "$PLEBIAN_TASK"`). Its own credentials must live under the tools user's HOME (the workspace); no named secret can be handed to it.
  Assumed: PLEBIAN_TASK, PLEBIAN_TITLE, PLEBIAN_BRANCH and github_token in its environment; the timeout is one sweep period. Reversible: yes.
  Blocks: mechanics that need an API key passed as a secret.

- G078 — node: n.ops — volatility: medium — last_reviewed: phase-5
  The candidate for a mechanic's branch is the server workflow's build-<GOARCH> artifact of the branch's push run, fetched through GitHub's REST API (archive_download_url). Artifacts expire with the repository's retention.
  Assumed: the artifact layout server.yml uploads today. Reversible: yes.
  Blocks: candidates from other CI systems.

- G079 — node: n.ops — volatility: medium — last_reviewed: phase-5
  A declined standing offer never returns. TP-07 says it returns when its record beats where it stood when declined, but the decision overlay is keyed by the step name.
  Assumed: skip is final per step. Reversible: yes (version the offer id).
  Blocks: re-offers.
  Amended (2026-12-13): The brief's Standing lane, which showed the offer, is gone (G299); the standing rule and its record stay on stub tools, so the reading stands for them.

- G080 — node: n.ops — volatility: medium — last_reviewed: phase-5
  When an update is ready, a difference waits, or the mechanic fails, nothing notifies the owner; only the Proposals badge counts it. Claude Duet messages the user 'when something is done or needs a decision' (Anthropic's research preview of Oct 21 2026, as reported by hackernoon.com/what-is-claude-duet-inside-anthropics-always-on-ai-assistant and betanews.com/article/proactive-ai-agent-claude-duet). AG-07 notifications are only messages the agent starts.
  Assumed: the badge carries it. Reversible: yes.
  Blocks: learning of a ready deploy without opening Settings.
  Closed (2026-12-01): built — a ready candidate, a difference waiting, a failed change and an issue filed come to the owner through the question inbound, once each; a mechanic's remote session link is the change's hands-on link (n.ops D20, D21).

- G081 — node: n.tools — volatility: medium — last_reviewed: phase-5
  Owner-added MCP servers speak streamable HTTP only. A stdio server would have to run as the tools user through the runner, and that is not built.
  Assumed: remote (HTTP) MCP servers. Reversible: yes.
  Blocks: stdio MCP servers.
  Closed (2026-12-13): The MCP client is gone; `use` is skills and local scripts (G298).

- G082 — node: n.tools — volatility: medium — last_reviewed: phase-5
  G082 (restated, kept open): no path for the owner to set a named secret, though AG-03 has tools, the shell's `secrets` list and `use` add_server's `secret` refer to secrets by name. Not built: (1) the original handoff's Setup cards (PL-08: Model, Mail/Calendar/Texts, Storage/Backups, Updates) name none; (2) the prototype's Settings sections (proposals, model, pair, feeds, system, spend; docs/design/reference/app-logic.js) have no such entry, and UI follows the prototype; (3) a reply in the owner's own words lands in the store the model reads, which AG-03 forbids for a secret. When built, follow Claude's own credential request: the agent asks for a key by name and host, a secure form takes the value, only the secrets file holds it, and the model sees only the name and whether it is set. Until then a tool needing one reads 'no secret named <name>'.
  Assumed: none needed by the scenarios. Reversible: yes.
  Blocks: MCP servers and scripts that need a key.
  Amended (2026-12-13): The owner's MCP servers and `use` add_server are gone (G298); the shell's `secrets` list stands, so the gap stands for scripts and commands that need a key.

- G083 — node: n.models — volatility: medium — last_reviewed: phase-5
  No output_config.effort or thinking parameter is sent, so the provider's default effort applies (medium on the current Opus). The spec picks no effort.
  Assumed: provider default. Reversible: yes.
  Blocks: nothing.

- G084 — node: n.models — volatility: medium — last_reviewed: phase-5
  A refusal (stop_reason refusal) hands the turn to the owner's next route rather than using Anthropic's server-side fallbacks beta. With a single route the exchange fails and shows a failed model step.
  Assumed: the owner's ordered provider list is the fallback (AG-02). Reversible: yes.
  Blocks: nothing.

- G085 — node: n.ops — volatility: medium — last_reviewed: phase-5
  `propose` is read-class, like `entry`, so a turn a landing opened can write a brief item that the owner may then approve into the mechanic.
  Assumed: the owner reads every item before approving. Reversible: yes (draft propose with someone else's words in view, or stamp the item's origin).
  Blocks: nothing.

- G086 — node: n.loop — volatility: medium — last_reviewed: phase-5
  A replayed model switch (Loop.ReplayModel, server/loop/replay.go) rebuilds each opening request from bands, tail and inbound but leaves out the spotlight. The spotlight is computed from the store as it stood and is not kept per turn, so the candidate model answers without the spotlight the owner's model had.
  Assumed: a switch decided on exchanges without spotlight still shows a step difference where one exists. Reversible: yes (keep each opening's spotlight bytes as a blob, its sha in turns.bands).
  Blocks: a byte-faithful model replay.
  Amended (2026-12-02): Amend G086: turns.bands now holds what each opening's request carried ({deep, recent: sha256; tail: sheets before it}), so the spotlight's sha joins it when G086 is built. A replayed opening also carries the tail's readings whole where the lived request had them filled to the line (TP-08, l.cuts kept per exchange only). That is a second byte difference of the same kind, and the same upgrade covers it: keep the cut bytes' sha.
  Closed (2026-12-03): built. An exchange's opening turn keeps its spotlight, its reading cuts and its tool band as blobs named in turns.bands, plus the sha256 of the request as built. Loop.Lived rebuilds that request byte for byte. A program candidate's replay prints a 'turn N <sha>' line per opening since the last deploy, and Prepare compares those lines with the running program's (PL-06 whole; n.ops D41, D42, D43). A model switch's replay carries the kept spotlight and cuts. A turn sealed before this record keeps none of it: its rebuild carries no spotlight, its readings go whole, and the program replay prints no line for it (G216).

- G087 — node: n.api — volatility: medium — last_reviewed: phase-5
  No spec says what the server does with a body field API.md does not name for that endpoint.
  Assumed: Refused whole (400) with nothing taken, so drift between the app and the server fails where it is sent (n.api D7). POST /v1/setup/texts reads its own body until the sign-in hand-over settles (G027). Reversible: yes (strictJSON/fieldsOnly in server/api/api.go).
  Blocks: nothing.
  Amended (2026-12-04): POST /v1/omi/state requires `charging` (true, false or null), so the Omi report needs the app and the server from the same release: an app from before the field is refused by a server that requires it, and an app sending it is refused by a server from before it. Either way the Omi page and the agent's omi skill show no Omi state until both are updated, the link taking the refusal silently (app/lib/link.dart postOmiState).
  Amended (2026-12-13): The sign-in hand-over is gone (G304); POST /v1/setup/texts reads its own body, its cookies as an object or a pasted header (server/api/api.go cardFields). The Omi report's `charging` stands as amended.

- G088 — node: n.api — volatility: medium — last_reviewed: phase-5
  The setup cards' and signed actions' field names live in two places: cardFields/adminFields in server/api/api.go and each handler in server/cmd/plebian and server/feeds.
  Assumed: A table checked before the handler reads the body (marked 'shortcut:'). A field added to a handler alone is refused, and the app's seam driver goes red. It goes away when the handlers move into server/api and each decodes its own struct strictly. Reversible: yes.
  Blocks: nothing.

- G089 — node: n.proof — volatility: medium — last_reviewed: phase-5
  The app workflow's timeout-minutes (75, up from 60) has no fitted figure behind it: the seam drivers and the server build added work of unknown length on the hosted runner. Closes when the first CI app runs give a duration to fit.
  Assumed: 60 + 15; locally the drivers took about 3.5 min under load and the server build a few minutes. Reversible: yes (one number in .github/workflows/app.yml).
  Blocks: nothing.

- G090 — node: n.loop — volatility: medium — last_reviewed: phase-5
  The stand-in model has no default: with no stand_in route picked in Settings → Model, stand-in rows wait unwritten and the thread lamp and the heard wake run on the cue's own words. AG-02 names the role (any small model, local if the owner runs one) and no default.
  Assumed: the owner picks a small model for the stand_in role; until then stand-ins are absent, not guessed. Reversible: yes.
  Blocks: stand-ins on a box where the owner has not picked one.

- G091 — node: n.recall — volatility: medium — last_reviewed: phase-5
  Covering zero point draw. The spec gives 'median retraced share between random pairs' but no count. It uses 20 pairs (the cold start's sample count), seeded by the store's thread-fragment count. Each draw takes the first thread fragment at or after a random id, so a fragment after a run of heard rows is favoured. The value is 0 until the first sleep pass.
  Assumed: The cold start's 20 samples are enough for this median, as for the other fits. Reversible: yes (one named count and one draw rule; replay shows the effect).
  Blocks: nothing.

- G092 — node: n.recall — volatility: medium — last_reviewed: phase-5
  Reach caps: the lamp takes the newest 64 holders per cue word and the cover the newest 32 per label. Both numbers are unsourced (since 9056bdd), and they are why TP-T16's big store does 1.4-2.0x the young store's cover and assemble work. Better approach in one sentence: derive the reach from B (as many lines as the lamp's third of the spotlight can show), and run TP-T16 against a store whose reach is already full, or measure noise on repeated identical work.
  Assumed: The fixed caps stand and TP-T16's bound absorbs the ramp. Reversible: yes.
  Blocks: a reliable TP-T16 on quiet runners.
  Closed (2026-12-02): the cover half. Cover's reach (TP-01 L, TP-08). Each label in a new thread fragment reaches its holders laid fewer than SleepTurns turns before, plus its newest holder however old. A word or mark reaches its newest holder. This reads TP-01's 'product over later sheets' as bounded by consolidation: one sleep pass's span, counted in turns (SleepTurns, Default 500, G001), never in sleep passes run, so idle time never decides what fades (TP-T15). Known limit: a copy older than the span that is repeated whole goes back to full light, and later sheets then reach the newer copy instead of it (marked shortcut in recall.go). Better approach in one sentence: count the span from a line's latest whole repeat (reconsolidation), so a repeated old copy takes covers again. Assumed: The sleep-pass cadence is the consolidation span, and a refit of SleepTurns moves it. The lamp half stands as G183.
  Closed (2026-12-03): the lamp half, with G183. The known limit, an old copy repeated whole taking no covers again, is narrowed for the lamp: the shielded turn reaches the telling a darkened newest consolidated holder lies over. The cover still counts its span from when a line was laid, not from its latest whole repeat; reconsolidation stays the better approach for the cover.

- G093 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  TP-06's budget controller is not built: B never grows by 8K on a re-tell the next step up would have shown, never shrinks by a quarter on the CUSUM, and BudgetFloor is never applied. Nothing writes the budget table.
  Assumed: B fixed at 32K per model. TP-T17 compares both lives at that pinned B. Reversible: yes.
  Blocks: n.assemble guarantee 'moves per TP-06'; the adaptive half of A15's 'each model keeps its own budget'.
  Closed (2026-12-01): built — server/budget: B per model in its own budget row, moved only as an exchange opens; a Bernoulli CUSUM tuned to an in-control run length of 1,000 shrinks it by a quarter to the floor; a re-tell one step up grows it by 8K at most once per 20 outcomes; floor, start and ceiling capped at the model's limit (tests/assemble/budget_test.go, n.assemble D6–D18; A15 budget_per_model reads B from each model's fixture requests, red with tests/demons/n.loop-D19.patch).

- G094 — node: n.proof — volatility: medium — last_reviewed: phase-5
  TP-T17 replays the year with no sleep pass, because the kit wires none and the grammar's Re-Pair rescans every row each round. The production server runs Re-Pair plus ResampleCover after 10 min idle or 500 turns, so the year test does not cover respelling or the resampled zero point.
  Assumed: The structure that remembers (strata, spotlight, lamp) is exercised without the sleep pass. Reversible: yes (wire L.Sleep in newLife once Re-Pair has its linear-time form).
  Blocks: nothing.

- G095 — node: n.recall — volatility: medium — last_reviewed: phase-5
  Ink state footprint. Each label keeps two arrays of 89 floats as JSON (about 2.1 KB on disk; 2.19 GB at 1M turns), and the grammar's in-memory ink cache keeps every label touched since start (about 1.4 KB each).
  Assumed: Acceptable at the owner's scale (about 200 MB of store per 20K-turn year). Reversible: yes (binary encoding with a JSON fallback; a cache limited to the turn's reach).
  Blocks: nothing.

- G096 — node: n.firmware — volatility: medium — last_reviewed: phase-5
  The update rides the app's one link: Omi's app releases its own link (prepareDFU) and runs Nordic's native library on a second GATT client; Plebian sends the same SMP packets in the same order and sizes on the link it already holds, with storage sync paused and live audio still streaming. The literal reading of 'the same DFU path' is mcumgr_flutter 0.4.2 on a second client.
  Assumed: CV1 firmware takes SMP image writes cleanly while it streams audio on the same connection. Reversible: yes (add mcumgr_flutter 0.4.2 and release the link first, as Omi's app does).
  Blocks: nothing until first-run checklist item 12 on the real Omi.

- G097 — node: n.firmware — volatility: medium — last_reviewed: phase-5
  The install circle shows at 30% battery or more (Omi's app's kFirmwareUpdateMinBattery). Omi's app also allows an update below 30% while the Omi is charging; the link does not read the charging state, so on the charger below 30% the circle stays hidden.
  Assumed: the owner installs at 30% or more. Reversible: yes.
  Blocks: nothing.
  Closed (2026-12-04): built: the link reads the Omi's charging status (settings service 19B10010, characteristic 19B10013) at every link and takes its notifications; the install and its circle start while the Omi charges at any level, or at 30% or more, as Omi's app's canStartFirmwareUpdate does (FirmwareOffer.batteryAllows(battery, charging); n.firmware D13).

- G098 — node: n.firmware — volatility: medium — last_reviewed: phase-5
  The simulator's stock image is synthetic, built from its DIS revision and serial (tests/fixtures/omi/smp.go), and the seam server's package is built the same way (fixture firmware): neither holds Omi's own bytes, which carry randomized RSA signatures no rebuild can equal.
  Assumed: the image format, the TLV hash and MCUboot's slot rules are what the app's path depends on. Reversible: yes.
  Blocks: nothing.

- G099 — node: n.firmware — volatility: medium — last_reviewed: phase-5
  The bootloader-info queries and ResetBeforeUpload of Nordic's library are not ported: they select modes CV1's overwrite-only MCUboot does not use, and the firmware sets ALLOW_ERASE_PENDING (app/lib/device/smp.dart header).
  Assumed: CV1 stays overwrite-only. Reversible: yes.
  Blocks: nothing.

- G100 — node: n.firmware — volatility: medium — last_reviewed: phase-5
  Once Plebian's firmware runs, the Omi page reads the same: the card hides and the head's FIRMWARE row shows the same DIS revision, since the patched build keeps Omi's version. A head value derived from the SMP image list's active hash would show which build runs.
  Assumed: the card's absence is enough. Reversible: yes.
  Blocks: nothing.

- G101 — node: n.firmware — volatility: medium — last_reviewed: phase-5
  The firmware endpoints have no acceptance scenario: CI builds are not releases, so an acceptance install fetches no package (FirmwareDir empty). They are driven by tests/api and by the app's seam drivers against the server under test carrying a simulator-built package (tests/seams/serve.sh).
  Assumed: the release path (n.firmware->n.proof) and the seam drivers cover it. Reversible: yes.
  Blocks: nothing.

- G102 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  What counts as a re-tell: TP-06 gives no test beyond 'the owner telling the agent again something the store held'. Built: an owner's line whose parent (TP-02 step 5) the owner wrote or a tool read, in a turn no heard words opened. The agent's own lines are excluded because an answer retraces the agent's question, which TP-07 counts as closing it. Repeated owner requests and questions also read as re-tells.
  Assumed: as built in server/budget Retells. Reversible: yes.
  Blocks: precision of TP-06's growth and miss signals.

- G103 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  The CUSUM's in-control rate ('their rate at 32K'): the rule-of-succession rate over the model's outcomes while its B was at the start, counted before each outcome (self-starting), from the cold start's 20 samples on, with nothing run before. An in-view re-tell is one bad observation and one outcome toward 'once per 20 outcomes'.
  Assumed: as built. Reversible: yes.
  Blocks: refit of BudgetRise and BudgetARL (G001).

- G104 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  The CUSUM chart: Bernoulli CUSUM (Reynolds & Stoumbos 1999) with gamma at the zero of the LLR of p0+0.10 against p0, rounded to 1/m with m at least 2; threshold the least whole h with exact in-control average run length at least 1,000. Above p0 of about 0.62, m is forced to 2 and detection slows.
  Assumed: as built (budget.Chart, budget.ARL). Reversible: yes.
  Blocks: none.

- G105 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  'One step up would have shown' and 'in view'. One step up is recorded at each fold for B+8K (the extra strata lines, with the spotlight cap grown too; the folded sheets when that fold would not have been needed at B+8K) and held until the next fold. In view is the answered request's strata lines, tail and written spotlight lines; after a restart, the newest turn's spotlight only. A line the spotlight would have lit at B+8K is the lamp's miss.
  Assumed: as built (Assembler.Merge Lines/Margin, Loop.retellView). Reversible: yes.
  Blocks: none.

- G106 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  An opening request whose owner's or agent's words alone pass B goes out past B, within the ceiling: TP-08 names only tool results as cut, and owner words are never cut. Readings fill to the tail's share, (1 − StrataShare) of what B leaves after tools, system and the spotlight cap. At the ceiling, 'what came before it' is read as the sheets before the exchange, and readings then refill to B.
  Assumed: as built (Loop.fit, Loop.ceiling). Reversible: yes.
  Blocks: n.assemble guarantee 'one that opens an exchange never exceeds B' in that one case.
  Amended (2026-12-03): the n.assemble guarantee names this as its one exception (an opening whose owner's and agent's words alone pass B goes out with them whole, its readings filled to the line, within the ceiling), held by tests/assemble/owner_words_test.go TestOwnerWordsPastBGoWhole with a tool reading in the tail (D36). It blocks nothing now.
  Amended (2026-12-04): words that alone pass the ceiling are a third case. The ceiling is 200K, or the model's context limit, each less the reply's room; the API takes a message body up to 1 MiB, about 262K tokens at the fixture's four bytes a token. Loop.call refuses such a request on every route; it is not sent, nothing in it is cut, nothing is sealed, and the turn fails with the "model" step past the ceiling. When the inbound on its own (tool list, system rules, the inbound) passes every route's ceiling, the owner's messages are taken at turn 0, answered by no turn and kept as received (G263). When it is past only by what came before it, they wait untaken (G264). Held by tests/assemble/owner_words_test.go TestOwnerWordsPastCeilingRefused (n.assemble D44) and tests/loop/ceiling_test.go TestOwnerWordsPastCeilingFailOnce (n.loop D103). Within an exchange, words that still pass the ceiling after Loop.ceiling's fold and fill end the exchange the same way; that is read in code, with no test. It blocks nothing.

- G107 — node: n.loop — volatility: medium — last_reviewed: phase-5
  TP-07's redo (an owner message leading the same step to rerun with other arguments) writes no outcome, so the CUSUM sees failures and in-view re-tells but no redos. The controller counts outcome rows of kind 'redo' once the ledger writes them.
  Assumed: redos absent from the CUSUM until built. Reversible: yes.
  Blocks: the redo input of TP-06's CUSUM.
  Closed (2026-12-01): Readings of TP-07's redo that the spec leaves open. 'The agent's next move' is the first sheet of the exchange an owner message opened (TP-02 step 2). 'The first call' is the newest call of that step (core.Step) sent since the owner's last message. 'Other arguments' means a different canonical JSON input. Each earlier call is charged once (R.Charge, kind 'redo', success 0). A drafted call so redone is TP-07's changed draft: state 'failed' and standing.changed + 1. A run so redone loses its step's standing at once (TP-03 standing row). A call written in a turn overheard words opened is not redone (TP-06: correcting a line written from heard speech leaves B alone). Better approach, one sentence: core.Step's first word makes 'git status' and 'git add' one step, so 'commit it' leading to git add reads as a redo of git status; it is built as specified.

- G108 — node: n.proof — volatility: medium — last_reviewed: phase-5
  TP-T16 does not time the budget controller's work at an opening: newLife pins B with no controller, and deepPast leaves the outcome cursor at 0. Bounded by construction (outcomes past the cursor by primary key, one row per model, the tail and one exchange's turns), but not measured.
  Assumed: flat by construction. Reversible: yes.
  Blocks: TP-T16 coverage of the controller.
  Closed (2026-12-01): TP-T16 times the budget controller's opening read: deepPast sets 'budget_outcomes' to the deep past's last outcome, each store's controller has read the outcomes both lives share before the first timed opening, and Controller.Open is timed inside assembleOpening (tests/recall/flat_test.go). n.assemble D29 was seen red there.

- G109 — node: n.recall — volatility: medium — last_reviewed: phase-5
  Signature check (TP-02 step 9, TP-07 strikes) not built: new writing that reuses struck wording rarer than the store's median word does not bring back the failed call with its redline, because nothing keeps the store's median word (by token information).
  Assumed: Open redlines ride the spotlight as open loops and strikes ride as built; a closed redline does not come back with its struck call. Reversible: yes (one sleep-pass setting plus a spotlight section).
  Blocks: n.recall out 'signature-check recalls'.
  Closed (2026-12-01): Built: the signature check (TP-02 step 9, TP-07 strikes). The sleep pass keeps the store's median word (setting median_word): the word at which the thread's words, most used first, reach half of all word uses, kept as its information in bits. New writing that reuses a word whose record is under the strike line and whose information is above the median word's brings back the newest call that failed with it, struck, beside its redline: the reading it failed with, from the turn after the redline's opened turn, under its call's or job's id. Readings the spec leaves open: 'new writing' is the owner's words that opened the exchange plus the newest sealed sheet's words and calls; 'the call that failed with it' is the newest call fragment, among the word's newest Reach holders, that has a redline; an open redline is not brought back because it already rides as an open loop; a call in the tail is not brought back; the median word is 0 until the first sleep pass, as the covering zero point is; the redline shows its first fragment and a gap marker when the whole reading does not fit the spotlight cap.

- G110 — node: n.recall — volatility: medium — last_reviewed: phase-5
  What followed (TP-04) read-throughs not built: a message too short to match anything through what was last heard; a clock turn through that window's past runs; a waited call showing the owner's last two; a draft showing its step's tally; a struck call showing what it was redone as.
  Assumed: Only an exchange opened by an owner message gets what followed: the owner's words are the cue, a reply shorter than the median line is read through the agent's last words, and tool rounds read the opening words less the steps already run. Reversible: yes (recall/followed.go).
  Blocks: nothing a scenario names.
  Closed (2026-12-01): Built: what followed's read-throughs (TP-04). Readings the spec leaves open: 'a message too short to match anything' is an owner message shorter than the median line that matches nothing through the question it answers (the agent's last words). 'What was last heard' is the newest heard row at or before now by wall time, any source; its lines' text (not the row header) is matched against past owner words as the owner's words are. 'That window's past runs' are the step's runs the clock counts (AnsweredRuns) before the clock turn's inbound, in the window windowOf finds at the inbound's time; each run's exchange is a match, in season by its run's time. 'A call that waited for the owner's reply' is an ask call or a call drafted. 'The owner's last two' are the owner's words in the next owner-opened turn after each such call across the matches: the newest two, oldest first. 'A draft its step's tally' is the standing row's as_drafted, changed and turned_down. 'What it was redone as' is the first later call of its step with other words, in its own exchange or the one the owner's next message opened, shown when the step's newest wording in the matches is under the strike line. A draft run as drafted counts as worked (TP-07: run as drafted is a success). Consequence of the share rule (over both messages' words, G111): a long stretch of talk rarely shares a third with a short owner request. Better approach in one sentence: read through the newest heard row's lines, each as its own cue.

- G111 — node: n.recall — volatility: medium — last_reviewed: phase-5
  Readings of what followed the spec leaves open: same season = within Season of today's date in any year; whole year = every match; escape by its own novelty = PPM method C with exclusion, q/(n+q); share = shared information over the union of both messages' words, each once; too short to match = fewer words than the median line.
  Assumed: As stated; each is a reading of the spec's words, and none is a new number. Reversible: yes.
  Blocks: nothing.

- G112 — node: n.loop — volatility: medium — last_reviewed: phase-5
  Readings of the clock windows (TP-11) the spec leaves open: 'two periods of its own' = the step's runs span 14 days; 'where that has guessed better' = the date window's best (k+1)/(n+2) beats the weekday (or time-of-day) window's best; a date past a month's end falls into the next month (time.Date normalization, marked shortcut in clock.go). Closes G030.
  Assumed: As stated. Reversible: yes (loop/clock.go).
  Blocks: nothing.

- G113 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  go-ical (with rrule-go) misreads three RFC 5545 forms src.calendar names (tests/probes/ical, 4 of 7): an EXDATE with a list of values fails RecurrenceSet, so only the series start comes due; a RECURRENCE-ID override does not remove the master's instance, so it lands twice; a TZID that is not an IANA name, defined by its own VTIMEZONE, fails time.LoadLocation and the event is skipped.
  Assumed: The feed lands these forms as the probe shows until n.feeds handles them: expand an EXDATE list one value at a time; drop the master's instance at each RECURRENCE-ID; resolve a TZID through its VTIMEZONE when LoadLocation fails. The in-use probe job stays red on ical until then. Reversible: yes.
  Blocks: Calendar entries from producers that use these forms (recurrences with exceptions, moved instances, Windows zone names) come due wrong or not at all.
  Closed (2026-12-01): built. The calendar builds each recurrence set itself (server/feeds/calendar.go entries, entry.starts, recurrence). It is DTSTART plus the RRULE expanded by rrule-go in wall time and placed by the event's zone, plus every value of every RDATE, minus every value of every EXDATE and each instant an override's RECURRENCE-ID names, compared as instants. A TZID resolves through the tz database, otherwise through the feed's VTIMEZONE (zones, vzone). Every zone reads a local time a change skips or repeats in the offset before the change (zone.at, 3.3.5). A rule with no UNTIL runs to rrule.MAXYEAR, because rrule-go's default stops 2^63 ns after DTSTART and Windows zones' observances start in 1601. tests/probes/ical 7/7 twice (same 31aa3ecd2982371c), amd64; n.feeds D12, D13, D14, D17 seen red.

- G114 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  The mail feed's first sync collects UID FETCH 1:* whole (imapclient Fetch(...).Collect()), so memory grows with the mailbox: peak heap 167–168 MB for a year of mail at 122 a day (44,530 messages, 38.6 MB), tests/probes/imap.
  Assumed: Mailboxes fit in memory at connect until n.feeds fetches in UID batches or streams with Next(). Reversible: yes.
  Blocks: Connecting a mailbox larger than the box's free memory.
  Closed (2026-12-01): built. A sync lands each message as go-imap hands it over (FetchCommand.Next, then Collect of that one message); go-imap reads no further until its literal is taken, so the feed holds one message however large the mailbox. tests/probes/imap (Dovecot 2.3.21, amd64): 90 days (10,980 messages, 9.5 MB) peak heap 19 MB, RSS 43 MB; 365 days (44,530, 38.6 MB) peak heap 43 MB, RSS 68 MB, down from 167-168 MB and 195-196 MB. The rest of the growth is n.grammar's in-memory symbols (heap profile), not the feed. n.feeds D15 seen red.

- G115 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  Mail.Connect while a session is running ends that session through the kick channel. Run then waits retry(usual), half the owner's usual time to answer, before the new account's first session, because the session already consumed the kick.
  Assumed: An account change takes effect after half the owner's usual time to answer, until Run starts the next session at once when the session ended on a kick. Reversible: yes.
  Blocks: Prompt mail after the owner changes the account or password in Settings.
  Closed (2026-12-01): built. A Connect ends the running session in any phase: the session's watchdog takes the kick and closes the connection, the session returns errKicked, and Run starts the next session at once. The mail cursor and each row's key name the account (IMAP address and user), because UIDs are one account's own (RFC 3501 2.3.1.1); without this the new account's mail sat under the old account's cursor. A cursor kept before this is taken as the current account's. n.feeds D16 seen red.

- G116 — node: n.store — volatility: medium — last_reviewed: phase-5
  The S3-compatible bucket (src.host's optional bucket) has no prefab row. A18's fixture checks the access key ID, not the SigV4 signature, so server/store/s3.go's signing has met no verifying server.
  Assumed: The hand-written SigV4 is correct until S3Blobs runs against a verifying server (MinIO in CI), or against the owner's bucket at first run. Reversible: yes.
  Blocks: Nothing in CI. A signing error would first show on the owner's bucket.
  Closed (2026-12-01): Built: the S3 fixture verifies SigV4 header auth as S3 does, held to AWS's suite vectors (TestSigV4Suite), and refuses requests signed with another secret or key, another path, another body, a stale date or no payload hash (TestSignedRequests). S3Blobs passes tests/store and A18 against it, and n.store-D7 is red there. The owner's bucket now has a prefab row, blocked on the owner's credentials.

- G117 — node: n.proof — volatility: medium — last_reviewed: phase-5
  The biometric probe's enrollment uses an emulator lock-screen PIN of 1111 and at most 180 one-second rounds of screen reads (tests/seams/emulator.sh, enroll_finger.py). Neither number has a source beyond Android requiring a PIN of at least four digits before it enrolls a fingerprint.
  Measured: enrollment took 30 s of the 180-round bound in app run 46679432152 (9cae14b), one sample. In app run 46727301417 (ae3a137) a "Pixel Launcher isn't responding" dialog covered Settings for all 180 rounds; the script now answers Wait and starts enrollment again. Assumed: Any four-digit PIN. 180 rounds (3 min) cover the Settings flow plus the touches the emulator's HAL asks for; the job's 75-minute timeout (G089) bounds it regardless. Reversible: yes (two arguments in tests/seams/emulator.sh).
  Blocks: nothing.

- G118 — node: n.proof — volatility: medium — last_reviewed: phase-5
  first_red is keyed by (scenario, assertion id). An assertion whose predicate changes under the same id keeps its earlier first_red. A14/drafted_with_outside_words's record is the old predicate's undriven red; the new predicate was seen red only with n.proof-D6 locally. A better key would be the Check call's source text (a hash), so a changed predicate needs a new red; proposed, not built.
  Assumed: A changed predicate keeps its id; its demon's negative_check carries the new red. Reversible: yes.
  Blocks: nothing.
  Closed (2026-12-01): Built: every RESULT line carries a stamp, the hash of its c.Check call's predicate taken from the sources compiled into the test binary (tests/acceptance/stamp.go). first_red.py keys records by (assertion, stamp) and computes the same stamp from the sources; check.py fails any site whose current predicate has no red. TestCheckStamps holds the two computations equal. All 126 records were re-stamped from their own commits, and the 5 stale ones now have new reds.

- G119 — node: n.proof — volatility: medium — last_reviewed: phase-5
  fixture_seam_test's timeout is 210 s and the device seam's heard-row wait is 90 s. These are the earlier 3-minute timeout with its 60 s stored-file wait replaced by the skeleton's 90 s heard-row wait, not a fitted duration.
  Assumed: The host run took about 9 s, so the bound is loose; fit it from CI's app runs. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-03): the timeout is 300 s: six 30 s poll windows, the heard row's 90 s window, and one more 30 s window for the work between them. A passing run takes 16 to 34 s; a run where every check fails takes 3:41 (n.proof D26) and prints all 13 RESULT lines, which 210 s cut at 10. The 30 s and 90 s windows and the extra 30 s are not fitted; the app job prints one RESULT set per run to fit them from.

- G120 — node: n.loop — volatility: medium — last_reviewed: phase-5
  TP-07's release of a loop held longer than any loop of its step (or any question) has stayed open is not built: core.Params.LoopHeld ('a loop held a day') has no reader outside params.go.
  Assumed: open loops stay open until closed by an answer, a success or a retrace. Reversible: yes.
  Blocks: TP-07's held-loop release.
  Closed (2026-12-01): Readings of TP-07's held-loop release that the spec leaves open. How long a loop stayed open is wall time from the turn that opened it to the turn that closed it; the cold-start prior, a day, is a wall duration. Pools are a redline's step and all questions together. A sample is a loop closed by a success, a retrace or an answer; a release or a newer reading of the same failure adds none, so idle time never raises the line. The cold start counts each pool's own samples. Each pool's count and longest are kept in the settings row 'loop_held <pool>' (no migration; one read per open loop). Release is decided as the outcome ledger settles each turn, never while idle or in the sleep pass, so TP-T15 holds. Kept orders are never released (TP-07: only the owner closes them).

- G121 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  The strata fill does not apply TP-05's deadband: core.Params.Deadband (5%) has no reader outside params.go, so a band rebuilds on any change in what it would show.
  Assumed: bands rebuild at each fold as built. Reversible: yes.
  Blocks: nothing a scenario names.
  Closed (2026-12-01): TP-05's deadband is applied by the strata fill (server/assemble/strata.go held): a line a band showed keeps its place against a line it did not show unless that line's v beats its own by more than core.Params.Deadband. This covers each band's fill, the deep shortlist at a promotion, and one step up's margin.

- G122 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  Right after a promotion the deep and recent bands render the same lines: Merge resets the recent strata to the folded turns the deep shortlist was just drawn from (seen while debugging TestRetellOneStepUpGrows: Lines.Deep equal to Lines.Recent).
  Assumed: one request after each promotion repeats lines across the two bands. Reversible: yes.
  Blocks: the budget spent on the repeated lines in that request.
  Closed (2026-12-01): A promotion is an LSM compaction at size ratio 4. The recent pool (sheets folded since the last promotion) joins the deep pool; the deep shortlist is drawn from the old shortlist and those sheets; the merge's fold starts the recent pool afresh. No line renders in both bands, and the deep band holds nothing before the first promotion. `rank` takes each fragment once, so a store an earlier build left with overlapping pools renders each line once at its next promotion. Kill tests: strike_test.go TestStrikeRidesUntilRebuild (D26, D27) and promotion_test.go TestPromotionRanksEachFragmentOnce (D31).

- G123 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  Two records of what each band shows: Lines (Deep, Recent), which the budget controller reads re-tells against, and DeepLines/RecentLines with each band's newest loop id, which strikes read; DeepLines is Lines.Deep less struck lines and kept orders. They came from two branches merged together (wf/budget, wf/recall2).
  Assumed: both kept as built; each has its kill tests. Reversible: yes (one record with a struck flag).
  Blocks: nothing.
  Closed (2026-12-01): One record per band (strata state 'shown': the band's lines, each marked when it renders struck, and the newest loop id at its build). Re-tells read every line in it; strikes read its unstruck lines and its loop id. 'margin' stays as the separate record of what one step up would have shown. Kill tests: budget_test.go TestRetellInStrataIsMissed (D30) and strike_test.go TestStrikeRidesUntilRebuild (D28).

- G124 — node: n.loop — volatility: medium — last_reviewed: phase-5
  The reply's room. The specs set aside output room only for a sub-agent (AG-01: a part is at most half of what B leaves; the other half is room for its own words). For the main loop, B caps what is sent: an opening request never passes B, a request within an exchange may pass B up to the ceiling (TP-02 step 6, TP-05, TP-T4), and the reply joins its exchange's next request. TP-04's 'headroom 7.4K' is what B left at one drawn turn, not a reserve. So the reply's room is what the ceiling leaves after the request (min(BudgetCeiling, context limit) − n), within the model's listed output cap. This reading loses no owner words: nothing folds or is cut to make room for a reply, and B never cuts one short. As built, max_tokens = B − n while n is within B (marked 'shortcut:' in server/loop/exchange.go call()), so a request ending just under B leaves the reply a few tokens.
  Assumed: Replies fit in what B leaves. Reversible: yes.
  Blocks: Building the reading needs three things. (1) A15 budget_per_model (tests/acceptance/budget_test.go sentUnder) and tests/assemble/budget_test.go bOf must stop reading B as the fixture's count plus max_tokens. (2) n.models must know the output cap of a model whose listing gives none (OpenAI's /v1/models), because ceiling − n past it is refused with a 400. (3) Gap F, the overflow misread.
  Closed (2026-12-03): built. B and the ceiling cap what is sent, never the reply. max_tokens is the context limit (the listing's, else learned; the budget ceiling while neither is known) less n, within the output cap (the listing's, else the one a 400 names). Replay and stand-ins use the same rule; a sub-agent gets min(B-n, that). A request reaches at most the ceiling less the room the model's replies take (the most output tokens one reply took, at least 1), never past the context limit less that room; B is capped at the context limit less the room. A15 and tests/assemble read B from the budget rows. Kill tests: tests/loop/room_test.go TestReplyRoomWithinCap (n.loop D58), tests/assemble TestExchangeAtCeilingFolds (D59), tests/models/room_test.go TestReplyRoom (n.models D7, D8).

- G125 — node: n.app — volatility: medium — last_reviewed: phase-5
  KeystoreSigner.publicKey() calls createKeys on every call, so a second call replaces the device key; pair() calls it once, so pairing holds, but a re-pair or any other caller rotates the key the server holds.
  Assumed: publicKey is called once per pairing. Reversible: yes.
  Blocks: nothing yet.
  Closed (2026-12-01): Built: KeystoreSigner.publicKey() reads the key with getKeyInfo(checkValidity: true) and calls createKeys only when there is no key or it is invalid (a fingerprint enrolled since), so a re-pair or a second caller registers the key the phone signs with.

- G126 — node: n.tools — volatility: medium — last_reviewed: phase-5
  The search tool's live endpoint (html.duckduckgo.com, the DefaultSearch HTML results page) has no prefab row: its markup and any bot wall for a home address are met only at first run; A11 reads a fixture page.
  Assumed: the results page keeps its markup. Reversible: yes.
  Blocks: search at first run if the markup moved.
  Amended (2026-12-13): A11 is retired (G310); `search` runs only in the weekly sweep's band (G298), so its live markup is met at the first sweep.

- G127 — node: n.proof — volatility: low — last_reviewed: phase-5
  Every release-asset download in the workflows (restic, the speech models, the release's own fetches) retries 5 times on any error with curl's doubling backoff (about 31 s in all). The count is picked: GitHub's release CDN answered two demon jobs of one run with HTTP 618 at the same moment (demons run 46678055890), and an earlier demons job died at the speech models' fetch (run 46608388332); no published figure gives how long such an outage lasts.
  The APK builds (app.yml, release.yml) take the same figures for Maven Central: a runner with a cold Gradle cache was answered 429 on a plugin's pom, Flutter's own one retry after 100 ms was answered the same, and the app job failed at its APK step with every test before it green (app run 47264753804). The build is run again up to 5 times, waiting 1, 2, 4, 8 and 16 s, only when Flutter's output names a network error; any other failure ends the step at once.
  Assumed: a release-CDN outage, or Maven Central's refusal of a runner, clears within half a minute. Reversible: yes (the flag in each workflow).
  Blocks: nothing.

- G128 — node: n.ops — volatility: medium — last_reviewed: phase-5
  First-run outcomes live in a git-ignored file in the owner's checkout. Plebian's agent (onboarding's second stage) cannot read the open ones, and a `fail` reaches the repository only when the owner chooses to submit the issue link.
  Assumed: The owner runs /setup again for `later` items. The session ends by naming what is open, and a `fail` goes out as a pre-filled new-issue link the owner submits. Reversible: Yes.
  Blocks: Closing G074, G007, G060, G061, G015 and the BLOCKED first-run prefabs from the box's evidence without the owner's step. Nothing in CI. Closes when: Records kept by the box itself: a `plebian first-run <id> <result> <seen>` subcommand that checks ids against the checklists the release embeds and accepts only statuses, counts and times. The server would hand open items to the agent as questions in Tasks (AG-01 inbounds) and file a `fail` as an issue with the Updates token, as the brief does.

- G129 — node: n.ops — volatility: medium — last_reviewed: phase-5
  Pairing codes never expire, and a fresh `plebian pair` does not end earlier unused codes (api.go NewPairCode and pair). Install's code stays live when the owner scans a fresh one, and it sits in the setup conversation's transcript.
  Assumed: The setup skill pairs with install's link and makes a fresh code only for a scan. The API listens only on the tailnet and localhost. Reversible: Yes.
  Blocks: Nothing in CI. One live device-registration code may be left on a box set up by scanning. Closes when: A fresh code ends every earlier unused one (one statement in NewPairCode's transaction, n.api), or codes expire after a bound that has a source.

- G130 — node: n.ops — volatility: medium — last_reviewed: phase-5
  The Updates token leaves out Workflows write. A mechanic change that touches .github/workflows/ is refused at push. PL-06 does not name the token's permissions; the skill and PL-08 derive them from brief.go's calls (Contents write, Issues write, Actions read, Metadata read).
  Assumed: Least access for the calls the code makes. Such a push fails and the item reads failed. Reversible: Yes.
  Blocks: A mechanic change to CI workflows. Closes when: PL-06 says whether the mechanic may change CI and names the token's access.

- G131 — node: n.ops — volatility: medium — last_reviewed: phase-5
  Getting from a blank Pi to /setup (installing git and Claude Code, signing Claude Code in, cloning) cannot happen in a conversation, because no skill runs before Claude Code exists. PL-08 now states it as one bullet, using the install command from Claude Code's README.
  Assumed: The owner follows PL-08's bullet or the README's line (the README text is proposed under open). Reversible: Yes.
  Blocks: Nothing. Closes when: The README's Install section carries the bootstrap as one copy-paste block.

- G132 — node: n.ops — volatility: medium — last_reviewed: phase-5
  The setup skill reads the omi skill at the installed release's commit (`git show <commit>:server/tools/skills/omi/SKILL.md`). Releases v0.0.1 and v0.0.2 have none, so Claude reads this checkout's own copy, which can describe a newer Plebian than the one installed.
  Assumed: Releases from this merge onward carry the omi skill, and the pin rarely moves between a checkout and its newest release. Reversible: Yes.
  Blocks: Exact Omi answers during setup on a box running a release older than the merge. Closes when: A release cut after this merge.

- G133 — node: n.ops — volatility: medium — last_reviewed: phase-5
  Google Calendar's steps to a calendar's secret iCal address are not pinned: support.google.com is unreachable from the build session. Claude on the box reads Google's own help at run time and relays it.
  Assumed: The box reaches Google's help pages. Reversible: Yes.
  Blocks: calendar.live on a box that cannot reach them. Closes when: A build session that reaches support.google.com pins the steps in PL-07 with their source.
  Closed (2026-12-13): The calendar feed is gone, and the update removes its secret (G306).

- G134 — node: n.ops — volatility: medium — last_reviewed: phase-5
  Unverified: whether Claude Code's `!` shell mode answers sudo's password prompt. The CHANGELOG suggests `!` for interactive commands and fixed `!` commands that read stdin, but sudo reads from /dev/tty. The skill sends the long install to a second SSH session in any case.
  Assumed: `!` works for short root commands. Otherwise the owner types them in the second session and Claude reads the results with commands that need no root. Reversible: Yes.
  Blocks: Short root steps on a box whose sudo asks for a password. Closes when: The owner's first run (box.sandbox, phone.pair refresh, box-reboot through `!`).
  Amended (2026-12-04): the first run records it as `box.claude` (tests/probes/owner/first_run_checklist.md item 14; prefab "Claude Code on the owner's box"): whether `!` took sudo's password, whether ctrl+o showed the whole pairing QR, whether `claude --continue` brought the conversation back after `sudo reboot`, and whether the appends to first-run.jsonl raised a protected-path prompt. box.sandbox, phone.pair and omi.box-reboot record their own outcomes, not how Claude Code behaved. Closes when: the owner's first run records `box.claude`.

- G135 — node: n.tools — volatility: medium — last_reviewed: phase-5
  When `use` loads a skill, a TP-02 step 11 reader reads the result and the agent sees the reader's notes, not the cited facts as written. The reader's task now carries the owner's question (D36). Better idea, in one sentence: loading a skill is the harness reading its own library, so the reading could go in as it stands, like a record call (tools.Record).
  Assumed: The agent loads the skill with input.question, which `use`'s input schema now asks for; `read` with grep on library/skills/omi/SKILL.md gives a section word for word. Reversible: Yes (one Record() on Use for skill loads).
  Blocks: nothing; the risk is how faithful the notes are on a real model. Closes when: A19, or the owner's first Omi questions, show notes that keep the exact values asked for.

- G136 — node: n.tools — volatility: medium — last_reviewed: phase-5
  The live block in the omi skill's reading is not marked as outside words. Its values are now typed and bounded at the API (n.api D9), but the DIS strings are still whatever the paired peripheral reports.
  Assumed: Not outside: the strings come through the owner's paired, authenticated app from the owner's own device. Reversible: Yes (set Result.Outside when a skill carries a live block).
  Blocks: nothing.

- G137 — node: n.app_device — volatility: medium — last_reviewed: phase-5
  Plebian's app neither reads nor clears the Omi's capture mute. The Omi keeps it across restarts (omi@2fd0a9d capture_mute.c; Omi's app sets and reads it in omi_connection.dart). An Omi muted in Omi's app sends and stores nothing under Plebian, and the live state cannot show it.
  Assumed: The omi skill tells the owner to unmute it in Omi's app before forgetting it there. Reversible: Yes (read the mute characteristic at each link and report it in POST /v1/omi/state).
  Blocks: only a real Omi that was muted in Omi's app.

- G138 — node: n.app_device — volatility: medium — last_reviewed: phase-5
  How Plebian's app handles an Omi in recovery mode (SAFE) is unproven. Its advertisement carries the audio service UUID, as a running Omi's does (omi@2fd0a9d transport.c transport_start_safe, bt_ad), so Pendants likely lists it. But it serves no audio, so linking cannot complete and the app keeps asking. I did not find how Omi's app treats a pendant in recovery mode in the files read at the pin (device_settings.dart, pairing_failure.dart, firmware_mixin.dart, device_provider.dart).
  Assumed: The omi skill gives the light pattern and the way out (let go, hold about 3 s, press); the Omi page shows whatever the app reports. Reversible: Yes (tell a recovery-mode Omi apart by its missing audio service at link, and report it with the Omi state).
  Blocks: only a pendant in recovery mode. Closes when: the hardware check below.

- G139 — node: n.firmware — volatility: medium — last_reviewed: phase-5
  Omi's app and Plebian both send Nordic's storage erase during a firmware update (eraseAppSettings). The Omi keeps its mute, its clock's last setting and a written name as app settings (omi@2fd0a9d capture_mute.c, rtc.c, transport.c). Whether this tag's erase clears them is not confirmed: the partition layout and mcumgr storage-erase config were not in the files I could fetch.
  Assumed: The skill says this is not settled; Plebian's app sets the clock again at the link after the install. Reversible: Yes.
  Closes when: read the CV1 board's partition map and mcumgr config at the tag, or install on a real Omi that was muted and renamed.
  Blocks: nothing.

- G140 — node: n.firmware — volatility: medium — last_reviewed: phase-5
  The update's battery rule differs from Omi's app. At the pin, Omi's app starts an update at 30% battery or more, or while charging at any level (omi@2fd0a9d app/lib/utils/firmware_update_battery.dart). Plebian's app does not read the charging state, so it offers the install only at 30% or more.
  Assumed: 30% or more only, which is stricter than Omi's rule. Reversible: Yes (subscribe to the settings service's charging-status characteristic, transport.c notify_charging_status).
  Blocks: nothing.
  Closed (2026-12-04): built: the link reads the Omi's charging status (settings service 19B10010, characteristic 19B10013) at every link and takes its notifications; the install and its circle start while the Omi charges at any level, or at 30% or more, as Omi's app's canStartFirmwareUpdate does (FirmwareOffer.batteryAllows(battery, charging); n.firmware D13).

- G141 — node: n.firmware — volatility: medium — last_reviewed: phase-5
  FetchFirmware runs only at install and update (install.go). After a deploy (ops.DeployHelper), the root's firmware package, which the live block and the Omi page offer, is still the last install's, even if the deployed program moved the pin.
  Assumed: Deploys do not move the pin yet (the brief proposes pin moves as releases). Reversible: Yes (fetch the package as part of deploy).
  Blocks: a deploy that moves firmware/omi.pin.

- G142 — node: n.app — volatility: medium — last_reviewed: phase-5
  Omi's app notifies the owner when the Omi's battery drops below 20% (omi@2fd0a9d app/lib/providers/device_provider.dart). Plebian sends no battery notification.
  Assumed: The Omi page shows the level and the agent answers when asked. Reversible: Yes.
  Blocks: nothing.
  Closed (2026-12-02): Built: the link notifies once each time a level the Omi sends drops below 20% (Omi's app's line), and again only after a level above 20%. The told flag belongs to the attached Omi, so an Omi attached in its place (the app started, or a pendant paired) has its own. Omi's app also re-arms at every link that reads below 20% (device_provider.dart, the link's battery read, then _hasLowBatteryAlerted = false); Plebian re-arms at attach, not at each reconnect within one attachment. Better approach in one sentence: none; the brief asked for once per drop. Assumed: Once per drop per attached Omi. The flag lives in memory, as Omi's does, so an app restart below 20% notifies once more.

- G143 — node: n.app — volatility: medium — last_reviewed: phase-5
  The live state does not say whether the Omi already runs Plebian's firmware build; only the app's SMP image check knows that.
  Assumed: The agent infers it from the package's model and revision matching the Omi's, and asks the owner whether Firmware shows on the Omi page. Reversible: Yes (report the SMP check's result with the Omi state).
  Blocks: nothing.

- G144 — node: n.tools — volatility: medium — last_reviewed: phase-5
  A skill that a later release no longer carries stays in the library: ship only replaces the folders a release carries (a shortcut comment in library.go says so).
  Assumed: no release drops a skill yet. Reversible: Yes (mark shipped folders when a release first drops one).
  Blocks: nothing.

- G145 — node: n.app — volatility: medium — last_reviewed: phase-5
  PL-07's table and Sources give the Omi's battery as 10 to 14 hours of offline recording (omi.me). The pendant guide at the pinned commit gives about a day, or about 17 to 20 hours if it never pauses, as design estimates. Better idea, in one sentence: reconcile PL-07's row with the pinned guide, naming the condition behind each figure.
  Assumed: The omi skill states both figures, each with its source and condition; PL-07 stays as written. Reversible: Yes (one table row).
  Blocks: nothing.

- G146 — node: n.feeds — volatility: low — last_reviewed: phase-5
  RFC 5545 3.8.4.4's RANGE=THISANDFUTURE override moves its instance and every later one by the same offset and gives them its duration. The feed reads every RECURRENCE-ID entry as replacing only its own instance, so after a THISANDFUTURE change the later instances come due at the master's old times. No spec says the owner's feeds write RANGE. Google's secret iCal address is believed to split a series into a new UID instead (not verified on a live feed).
  Assumed: A RECURRENCE-ID entry replaces exactly one instance, whatever its RANGE. Reversible: Yes (entry.starts).
  Blocks: Entries from a producer that writes RANGE=THISANDFUTURE come due at their old times after the moved one.
  Closed (2026-12-13): The calendar feed is gone, and the update removes its secret (G306).

- G147 — node: n.feeds — volatility: low — last_reviewed: phase-5
  No spec says what identifies a mail account. The feed takes the IMAP address as the owner typed it (host:port) plus the user. The same mailbox reached under another address therefore counts as another account: its cursor restarts and every message lands again as new rows.
  Assumed: An account is its IMAP address as typed plus the user (Account.key). Reversible: Yes (Account.key).
  Blocks: Nothing, unless the owner retypes the server address of the same mailbox in Settings.
  Closed (2026-12-13): The mail feed is gone, and the update removes its secret (G305, G306).

- G148 — node: n.loop — volatility: medium — last_reviewed: phase-5
  TP-07's owner-side loop closings are not built. A question never closes on the owner's reply: TP-07 says it closes when the reply retraces it, or, if the reply is too short to retrace anything, when it is the newest one open. G022 assumes the reply closes it, but no code writes closed_turn on a question except the G120 release. The owner cannot dismiss a loop (no API), and a draft the owner turns down is not settled as failed.
  Assumed: Questions stay open until the release (a day). The question pool gets no samples, so its line stays at the prior. Reversible: Yes.
  Blocks: TP-07 question closing; the question pool of the held-loop release; the owner's dismissal; TP-07's 'turned down → failed' for drafts.
  Closed in part (2026-12-02): The owner's reply closes questions and drafts, a draft the owner turns down is settled as a failure, and a draft waiting longer than any question has stayed open is released unsettled. Still not built: the owner's dismissal of a loop (no API). G148 can be narrowed to the dismissal. Assumed now: Loops close only by reply, success, retrace or release; the owner cannot dismiss one.

- G149 — node: n.loop — volatility: medium — last_reviewed: phase-5
  TP-07's approval by the owner's next message is not built: 'whatever it passes over is approved (one success shared across those lines by their information)'. The TP-03 trust table (lines other than calls) is never written, and outcomes of kind 'owner' have no writer. So the agent's lines other than calls are never charged by the owner's next message (TP-07 table: 'the agent's lines also by the owner's next message').
  Assumed: Lines other than calls stay at their prior; only calls carry a record (symbols rec_a/rec_b). Reversible: Yes.
  Blocks: TP-07 line trust from owner messages; outcomes kind 'owner'.

- G150 — node: n.models — volatility: medium — last_reviewed: phase-5
  An overflow error caused by the completion's room is read as the input passing the window. When a provider answers 'maximum context length is X ... (N in the messages, M in the completion)', classify() marks it 'overflow' and n.loop call() runs Counter.Overflowed(model, n), which learns n − 1 as the context limit although input plus max_tokens caused the error. The ceiling − n branch (n > B) reaches this on any model with no listed context under 200K.
  Assumed: Models list their context (Anthropic's listing gives max_input_tokens and max_tokens). Reversible: Yes.
  Blocks: Correct context limits on OpenAI-compatible providers without a listed context; building G124's reading.
  Closed (2026-12-03): a 400 or 413 is read for the numbers it names (limit, the model's own count, output cap) in Anthropic, OpenAI and vLLM wordings. The count raises tokens per byte for any model. The limit and the cap are learned only where the model's listing gives none: the named limit, else one below the model's own count, else one below ours. The same route is retried once, counted at no less than the model's count. Kill tests: tests/models TestRefusalTeachesWhatItNames (n.models D5), TestListingStands (D9); tests/loop TestOverflowTeachesNamedLimit (n.loop D62), TestUnlistedCapLearned (D61), TestListedLimitStands (n.models D9).

- G151 — node: n.loop — volatility: medium — last_reviewed: phase-5
  TP-05's idle re-rank is not made: after an idle gap past the cache lifetime (1 h, Cache lifetimes row), both strata should be re-ranked (TP-04, TP-05). server/assemble offers Assembler.Rebuild(ctx, model, B, up, fixed, now), which re-ranks both strata from their pools at the turn clock and folds and promotes nothing, but the loop never calls it.
  Assumed: Bands rebuild only at merges and promotions. Reversible: Yes.
  Blocks: TP-05's last bullet and TP-04's 'the harness re-ranks both strata at no extra cost'.
  Closed (2026-12-02): built. TP-05's idle re-rank is built: as an exchange opens after the newest sheet has aged past CacheLong (1 h), both strata are re-ranked (Assembler.Rebuild) at the opening B, at one step up and at the turn clock; nothing folds. The re-rank's bands rows are no fold: replay reads each turn's own record of what its request carried (n.loop D47).

- G152 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  Kept orders ride in the spotlight on every request, even once the deep band renders them: Spotlight puts every open loop first, kept orders included. The Parameter schedule fills the cap 'open loops; strikes and kept orders waiting for a rebuild; ...', and TP-04 puts 'a newly kept order' in the spotlight only until the next rebuild. Read that way, a kept order the deep band already shows takes spotlight room twice. Not built: no demon numbers were left for it this round.
  Assumed: All open loops, kept orders included, ride every request; this also keeps kept orders in view before the first promotion, while the deep band is empty. Reversible: Yes.
  Blocks: Spotlight room spent twice on each kept order after a promotion.

- G153 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  A store updated from v0.0.2 (da2fe01) has no record of what its bands show ('shown') until each band's next build. Until the deep band's next promotion, a strike reaching a line it shows unstruck does not ride in the spotlight, and a re-tell of its lines reads as the lamp's miss. v0.0.2 also kept the last promotion's fold as the recent pool, so its recent band may repeat deep-band lines until that promotion. Replay is unaffected (it reads the bands table).
  Assumed: Bounded by four merges after an update. No migration is built: the band bytes cannot be mapped back to fragment ids without parsing them, and a cold rebuild at the first opening after an update would be the loop's call. Reversible: Yes.
  Blocks: Strike riding and re-tell reading for up to four merges after an update from v0.0.2.

- G154 — node: n.loop — volatility: medium — last_reviewed: phase-5
  The standing tally TP-07 shows with each draft is wrong. The first draft of a step is counted 0: exchange.go:904 inserts standing(step) with drafts at its default and increments only on conflict. Nothing writes changed or turned_down: only as_drafted is incremented, at exchange.go:917. A draft changed (a redo) or turned down never moves the tally that the draft event's record, what followed and the admin brief (server/ops/brief.go:248) read.
  Assumed: What followed renders the tally as the table keeps it: as_drafted, changed, turned_down. Reversible: Yes.
  Blocks: TP-07's draft tally (changed / turned down); standing offers read from the same table.
  Closed (2026-12-02): built. The tally shown with each draft counts every draft of its step (the first, and a browser's held requests under browser_send) and how each was settled: as drafted, changed (a redo: state failed) or turned down (state declined, a failure of kind draft charged to its call's wording; a browser's held requests charge no wording). Each draft is settled once, in one transaction, under the drafts row's own step.

- G155 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  <open kind="redline"> spotlight lines render loops.text. That text is composed at server/loop/exchange.go:662 (tool name, call, ' → ', reading cut at 400 bytes with no gap marker) and is not a byte-exact span of a sealed turn (TP-T3). Better approach in one sentence: render an open redline as the failed call and the reading it failed with, each a span, as the signature check's recalled redline already is.
  Assumed: Open redline lines keep the composed text until rebuilt; the new <redline> lines are spans. Reversible: Yes.
  Blocks: TP-T3 for open redline lines.
  Closed (2026-12-03): built. An open redline renders as spans: the failed call's bytes from its turn, then its reading from the turn that holds it, whole where it fits the spotlight's room, otherwise exactly its first grammar fragment and a gap marker counting the fragments left out (recall.FailedReading; n.assemble D37: TestOpenRedlineIsSpans, TestOpenRedlineCutIsFirstFragment).

- G156 — node: n.recall — volatility: medium — last_reviewed: phase-5
  A job's result opens an exchange of its own (opener job), and l.exOwner is set only for exchanges an owner message opened, so what followed brings nothing back for it. TP-04's 'a tool's result through its exchange's last request' holds only for results inside the exchange whose owner words started the call.
  Assumed: Job results get no what followed. Reversible: Yes.
  Blocks: nothing a scenario names.

- G157 — node: n.proof — volatility: medium — last_reviewed: phase-5
  The stamp hashes the predicate as written, not the code that computes the values it reads (e.g. A10's `full`, A02/A03's `saw`, A15's `first && moved && kept`). A change in how those values are computed keeps the stamp and the old red.
  Assumed: Predicates read named values; a change to how they are computed is caught in review, not by check.py. Upgrade path: hash the enclosing Assert body. Reversible: Yes.
  Blocks: nothing.

- G158 — node: n.proof — volatility: medium — last_reviewed: phase-5
  The S3 fixture's S3-specific rules (beyond AWS's suite vectors) follow MinIO's server source, because the proxy refused docs.aws.amazon.com. It verifies the header form only: presigned query auth is refused, and x-amz-meta-* signing and the credential's region are not checked.
  Assumed: S3Blobs uses only header auth with no meta headers, in the one region the owner sets. Reversible: Yes.
  Blocks: nothing until a client uses presigned URLs or metadata headers.

- G159 — node: n.proof — volatility: medium — last_reviewed: phase-5
  check_clause_kill_tests matches by token. Go test names are matched by name alone; a clause item naming only a file is satisfied by any demon naming that file; 'A## id' items count only for real assertion ids. NO_DEMON_YET holds the 8 misses on record when the rule came in.
  Assumed: Go test names are unique across the repo and a demon on a file's test stands for a clause naming the whole file. Reversible: Yes.
  Blocks: nothing.

- G160 — node: n.store — volatility: medium — last_reviewed: phase-5
  Each landing's tick is SELECT COALESCE(MAX(tick),0)+1 FROM heard WHERE source=? with no index on heard(source, tick), so each landing scans its source's rows and a first sync is quadratic: 6.1 of 9.4 s per 1,000 landings at 15,000 rows; a year of mail's first sync takes 652 s (tests/probes/imap, round 4 feeds run).
  Assumed: Landing time grows with the source's rows. Reversible: yes.
  Blocks: A year's first mail sync takes about 11 minutes on amd64; the Pi is slower. Closes when: a migration adding heard(source, tick), or the tick kept with the source's cursor.
  Closed (2026-12-02): Built: migration 12. A landing's tick is read from heard(source, tick) inside the statement that writes the row. Its covered check uses NOT EXISTS against heard(covers). A year of mail's first sync is linear: 179.5 s at 365 days and 44.4 s at 90 days on 6e0db83, 4.0 ms a message at both (quiet machine). In the same hour on a loaded machine it was 442.4 s against 1,093 s at fb14739. TestLandingFlat counts pages: a landing reads 16.1 on a day of mail and 25.5 on a year.

- G161 — node: n.grammar — volatility: medium — last_reviewed: phase-5
  The grammar keeps every symbol in Go memory: after 20,000 mail landings (*G).Spell holds 12.9 of 16.5 MB in use (newLabel 6.2 MB cumulative, terminal 2.6 MB), so the process's peak heap grows with what has landed (19 MB at 90 days of mail, 43 MB at 365; tests/probes/imap heap profile, round 4 feeds run). TP names no bound for the index in memory.
  Assumed: Memory grows with distinct words and labels. Reversible: yes.
  Blocks: A Pi's memory after years of mail and talk. Closes when: a bound from TP, or symbols read from the store on demand.
  Amended (2026-12-13): Mail is gone (G305, G306); the growth stands for talk, transcripts and texts, at a rate no measurement here has read.

- G162 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  A UIDVALIDITY change makes every message land again as new rows: Lander.Put keys by ext, and ext carries UIDVALIDITY. One option: on a new UIDVALIDITY, skip a message whose original sha256 already landed from the same account.
  Assumed: A server's UIDVALIDITY changes rarely (RFC 3501 2.3.1.1). Reversible: yes.
  Blocks: A mailbox the server renumbers lands twice. Closes when: the sha256 check.
  Closed (2026-12-02): Built. A message is keyed by its account and its bytes' sha256 (account/INBOX/<sha256>). A rebuilt mailbox (new UIDVALIDITY) is read again from UID 1 and lands nothing twice, whatever INTERNALDATE it gets (D24, TestMailRenumbered). A message both of the owner's accounts hold lands once in each (D29, TestMailAccountChange). The check reads a few pages (D26, TestMailLandingFlat: 20 -> 32 pages). On the imap probe it costs about 0.23 ms a message (90 days: 61.5 s base vs 64.0 s head, same hash). Assumed: Two messages in one account with byte-identical originals are the same message (an IMAP COPY into INBOX lands once).

- G163 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  A landing error during a FETCH closes the go-imap client from another goroutine (go c.Close(), then the command is drained), because Client.Close waits for the reader and the reader waits for the consumer (imapclient client.go, fetch.go). The guard is built but has no kill test: no demon number was left in round 4.
  Assumed: The guard holds as read from go-imap's source. Reversible: yes.
  Blocks: nothing in CI. Closes when: a demon: the store's write failing mid-sync, Run continuing within a bound.
  Closed (2026-12-02): The go-imap Close guard now has a kill test: D21, TestMailLandingFailsMidSync. The store refuses a write mid-FETCH, and the feed lands the rest one retry later (Usual/2, G026), within the suite's 10 s. With the client closed in line the test is red 5 of 5.

- G164 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  An all-day event with no DTEND or DURATION ends DTSTART + 24 h as go-ical had it, not on the next calendar day (RFC 5545 3.6.1: 'one day'), and a DURATION is exact time, not nominal days: across a clock change the end is an hour off.
  Assumed: As built. Reversible: yes.
  Blocks: an all-day event's end across a clock change. Closes when: entry end read in the event's zone by calendar day.
  Closed (2026-12-02): Built. An entry ends by calendar days in the zone its start is read in. An all-day entry with no end lasts to the next local midnight (3.6.1). A DURATION's days and weeks are calendar days and its time part is exact; go-ical reads both parts (3.3.6). Each instance ends by its own start. TestCalendarEnds (D25, D28) covers both 2027 US clock changes and London's on 2027-03-28 with the owner in New York.

- G165 — node: n.loop — volatility: medium — last_reviewed: phase-5
  server/loop/clock.go AnsweredRuns counts a clock run only when the owner answered within '+1 day', a literal equal to core.Params.LoopHeld's prior, and server/ops/brief.go reads it. It is not that field's reader.
  Assumed: The literal stands. Reversible: yes.
  Blocks: nothing a scenario names. Closes when: AnsweredRuns reading core.Params.

- G166 — node: n.recall — volatility: medium — last_reviewed: phase-5
  Charge records the settling turn as an outcome's call_turn for redo and exit outcomes (server/recall/recall.go), so the budget controller charges the model that was serving at the settling turn, not the model that wrote the call. They differ only across a model switch.
  Assumed: One model per exchange. Reversible: yes.
  Blocks: B per model across a model switch (A15 runs one model per exchange). Closes when: Charge taking the call's own turn.

- G167 — node: n.proof — volatility: medium — last_reviewed: phase-5
  A01's pkgFiles (tests/acceptance/a01_test.go) allows only `dpkg -L poppler-utils` outside the root, while constitution A01 allows the system packages the box lacks, installed by the package manager. On a box that also lacks poppler-utils' dependencies (plebian-sysd:22.04 as built; possibly an owner's minimal Pi OS), writes_only_root_accounts_linger and uninstall_restores go red with no demon: 242 paths such as /etc/fonts and libpoppler.so.118.
  Assumed: The CI boxes carry poppler-utils' dependencies (the pi jobs pass). Reversible: yes.
  Blocks: A01 on a box missing poppler-utils' libraries. Closes when: pkgFiles allows every package dpkg shows installed after install and not before; a new stamped red for the changed predicate.
  Closed (2026-12-02): Built. A01 allows outside the root the system packages the box lacks for what Plebian runs. These are the packages apt resolves, before install and on its refreshed index, for hostPackage asked for with --no-install-recommends as install asks, and that dpkg shows installed after install at a new version. Allowed for each: the files dpkg -L lists, also where their directory resolves (merged /usr); links that resolve to those files; /etc/ld.so.cache when its triggers or scripts call ldconfig, and /var/lib/ucf when they call ucf/ucfr; paths its preinst, postinst or triggers name. Any other package install adds or changes is beyond what the box lacks, and its paths are red. Assumed now: The test's own hostPackage stands for install's whole request on a box installed without the browser. If hostPrograms grows, or A01 installs with the browser, A01 goes red until it asks apt for those too. A script naming the path or tool anywhere counts (a substring/word match, marked shortcut:). Effects that no file list or script names, such as keys generated by a postinst, are not allowed. A file an upgraded dependency drops would show as removed and red.

- G168 — node: n.proof — volatility: medium — last_reviewed: phase-5
  tests/fixtures/s3/sigv4_test.go embeds 18 signed requests from AWS's SigV4 suite (aws-c-auth, Apache-2.0), credited in NOTICE.md. n.proof's guarantee asks for content the repository may redistribute '(generated, or public domain)'. Apache-2.0 test vectors with their notice are redistributable; the parenthetical reads as examples.
  Assumed: Apache-2.0 vectors with notice meet the guarantee. Reversible: yes.
  Blocks: nothing. Closes when: the guarantee names licensed vectors.

- G169 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  D22 (the spotlight's once-per-line guard) can no longer arise once no line renders in both bands; its record says killed by structure and names D26, D27 and D31, whose kill tests guard that structure. check.py does not read demon statuses.
  Assumed: As recorded. Reversible: yes.
  Blocks: nothing. Closes when: a check.py rule on statuses.

- G170 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  Texts history: the link's first read-back after pairing lands nothing; it only sets the texts cursor to the phone's newest stamp. Two kinds of text are never read back: what the phone held before that first read-back, and a text that reached the phone between pairing and that read-back (about 3 s, libgm postConnect) that Google never pushes. If the server stops before a first read-back completes, the next start's first read-back is the one that sets the cursor. Mail's first sync lands the whole mailbox; PL-07 says nothing about texts history.
  Assumed: No history. This is the reversible side: a later read-back from the epoch can land it, while landed rows are never removed. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-04): a test that stopped the link between its first text landing and that first read-back went red once in CI (server run 47287183857, TestTextsRefreshKept on amd64): the restarted link read back from no cursor, and the text sent while it was down never landed. The restart tests wait for the first read-back before they stop the link (L0427).

- G171 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  Read-back bounds: one page of each, at the bridge's defaults: 25 conversations (initial_chat_sync_count) and 500 texts per conversation (bridgev2 max_catchup_messages). Texts beyond those that reach the phone while the link is down are not read back, and the cursor still moves past them. Paging with the responses' cursors would fix this, but their semantics in Google's answers are not verified (G006).
  Assumed: As built (shortcut comment in messages.go catchUp). Reversible: yes.
  Blocks: texts beyond 25 conversations or 500 per conversation that reached the phone while the link was down.

- G172 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  A failed read-back ends the stream. The feed connects again at retry(Usual) = Usual/2 (G026) and reads back from the same cursor, so nothing is lost, but live texts wait that long. The bridge instead keeps the connection, runs the sync in a goroutine and resyncs at the next BROWSER_ACTIVE (handlegmessages.go:333, chatsync.go syncMissedEvents). That next BROWSER_ACTIVE comes after a long-poll gap, after missed pings, or after libgm's 2 h 55 min data-receive check. Switching needs a demon (unnumbered here) whose kill test injects a ListConversations failure and expects a pushed text to land well within retry(Usual).
  Assumed: As built: the read-back runs in the event loop. Pushed texts wait in the unbounded queue (none dropped), and since the token is saved in libgm's handler, a long read-back no longer delays a save. Reversible: yes.
  Blocks: live texts for up to Usual/2 after a read-back fails.
  Closed (2026-12-02): Built as the bridge does it: the read-back runs beside the stream, and pushed texts land while it waits. A failed one leaves the stream up and the cursor where it was, and the next BROWSER_ACTIVE reads back from there (D23, TestTextsReadBackFails: an unreadable answer and no answer). Read-backs may overlap. Only the stream's loop lands, and the cursor only moves forward: a read-back the phone answers late leaves the cursor where a later one put it (D27, TestTextsReadBackOverlap).

- G173 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  The texts cursor moves only when a read-back succeeds, never for a pushed text. So the next BROWSER_ACTIVE fetches again every conversation that got pushed texts since the last read-back, and Lander lands nothing for the same bytes. This is the price of never skipping a text missed in a gap while a newer one was pushed ahead of the BROWSER_ACTIVE. The bridge avoids it with a marker that advances on every data event and is frozen by NoDataReceived until BROWSER_ACTIVE (handleUserAlert).
  Assumed: As built: one FetchMessages per such conversation per BROWSER_ACTIVE. Reversible: yes.
  Blocks: nothing.

- G174 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  Token save residual: a refresh is saved in libgm's handler as soon as libgm holds the new token. It is lost only if the process exits between Google answering RegisterRefresh and that save, or exits during the refresh itself. Whether Google retires the previous token when it issues a new one is unknown (G006); the fake assumes it does.
  Assumed: As built. Reversible: yes.
  Blocks: nothing observed.

- G175 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  When another browser opens Messages for web, the link's session goes inactive (BROWSER_INACTIVE) and the link does not reactivate it. libgm's data-receive check (2 h 55 min) sends GET_UPDATES, the phone answers BROWSER_ACTIVE, and the read-back then lands what was missed. The bridge's aggressive_reconnect (off by default) reactivates at 5/10/30 s.
  Assumed: As built. The silence watch asks if the quiet outruns the longest the feed has had. Reversible: yes.
  Blocks: timely texts while another browser holds the session.

- G176 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  Fake fidelity: whether Google redelivers what it pushed while no long poll was open is unknown (G006), so the fake offers both (POST /control/redeliver). The fake counts a payload as delivered once any long poll takes it, even one that is closing. That includes the one libgm opens after a refresh that finished after Disconnect (doLongPoll checks the listen id only at the loop's top, and once the response opens). So such a payload is never redelivered. Tachyon would likely redeliver payloads libgm never acked. The tests wait until the fake has no listener before injecting, and the read-back covers the rest.
  Assumed: Fake as built. Model acks if a test needs Tachyon's ack-based redelivery. Reversible: yes.
  Blocks: nothing.

- G177 — node: n.loop — volatility: medium — last_reviewed: phase-5
  Every loop pass and every model call's window reads every answered owner message, about 3 pages per message. Step runs clockTick, then orderTick, which calls l.window (server/loop/clock.go:289). window is usualGap (loop.go:397). usualGap self-joins owner_messages with a correlated MIN(id) per row (plan: 'SCAN a / SEARCH b / CORRELATED SCALAR SUBQUERY'), then takes the median with an insertion sort, O(n^2) on unsorted gaps. pendingOwner plans as 'SCAN owner_messages'. Measured: an idle Step, with nothing pending and no turn, reads 2,100 pages with 1K answered messages and 3,088,887 pages (1.5 s) with 1M. TP-08 says the sleep pass refits 'the owner's usual gap between messages'. One option: keep the usual gap as a stored value the sleep pass refits, and read pendingOwner off a partial index owner_messages(id) WHERE turn IS NULL. This is an unnumbered n.loop demon. Its kill test would be an idle Step at 1K against 1M answered messages, counted in pages as tests/store/flat_test.go counts them; it is red today.
  Assumed: The owner writes tens of messages a day, about 10-20K a year. The cost grows with every message ever answered, on every pass, idle passes included. Reversible: yes.
  Blocks: Flat per-pass work (TP-08) over years of owner messages. TP-T16's deep past writes no owner messages, so it cannot see this.
  Closed (2026-12-02): built. An idle pass and a standing step's stop window read the same few pages however many owner messages the loop has answered. The owner's usual gap is the settings row usual_gap: the count and median of gaps between consecutive owner messages gathered into one turn, refit by the loop's own part of the sleep pass (Loop.SleepPass, which runs before the other nodes' Sleep). A fit with fewer than ColdStart gaps reads as the cold start's minute. The pass reads three things off migration 13's indexes: the messages not yet taken off owner_messages_untaken (turn IS NULL); whether the owner answered a clock turn's run off owner_messages_received; and whether the owner wrote in a stop window off owner_messages_event, with an EXISTS. Measured: TestIdlePassFlat 23 pages at 1K and 24 at 1M (32a2d0f: 3,151,426 at 1M); TestStopWindowFlat 82 and 83 (30,362 at 1M with COUNT(*) and no index). Assumed: TP-08's sleep pass refits the usual gap, so the fit lags the owner by up to one pass (10 minutes idle or 500 turns). A store upgraded from migration 12 reads the cold start's minute until its first sleep pass. The usual gap still stands in for the owner's usual time to answer the agent.
  Amended (2026-12-03): the keep tool was the last read of every owner message on the reply path (instr over owner_messages: 32,520 pages at a million messages). A keep's words now count as the owner's when an owner message in the loop's tail or an open kept order holds them (tests/loop/keep_test.go TestKeepFlat: 2,228 pages at 1K, 2,237 at 1M; n.loop D64, D65). What that gives up is G213.

- G178 — node: n.proof — volatility: medium — last_reviewed: phase-5
  TP-T16's deep past writes only the grammar and use tables (G036). Per-turn scans over owner_messages, loops, inbounds, drafts, taps and heard are therefore invisible to it. Every scan this job found passed TP-T16 at fb14739: D9, D10's recall half, D11 and the owner-messages read. tests/store/flat_test.go now covers heard, fragments, loops, inbounds and taps by page count, and each test checks that it can see a walk of its growing rows. owner_messages and drafts are not covered.
  Assumed: TP-T16 as specified (a million turns) does not say which tables the deep past holds. Reversible: yes.
  Blocks: The audit check 'acceptance clauses an empty store would satisfy', for those tables.

- G179 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  Two non-landing reads walk a source's rows. The settings status reads (feeds/setup.go:171, feeds/texts.go:84: MAX(landed_at) FROM heard WHERE source=?) walk every row of the source, because landed_at is not in heard_source_tick. The calendar's restart read (feeds/calendar.go:161, ORDER BY id DESC LIMIT 1) sorts every calendar row in a temp B-tree. Neither runs on a landing or a turn. feeds.last_landing, which watch already keeps, or ORDER BY tick DESC LIMIT 1 on heard_source_tick would serve both.
  Assumed: Status reads are rare. Reversible: yes.
  Blocks: nothing on the reply or landing path.
  Closed (2026-12-02): Built. The Feeds cards' last landing and the calendar's restart read take the source's newest tick off heard(source, tick) through one fixed read, feeds.newest, which returns landed_at and blob. In TestFeedReadsFlat (D22), going from a day's rows to a year's, they take 15 -> 21 and 7 -> 9 pages; the old reads took 6045, 3013 and 3050. I read heard rather than feeds.last_landing because the watch keeps last_landing only when a Watch is wired, and Lander.Put accepts a nil one. No index or migration. Assumed: Under a clock that does not step back, the newest tick is the latest landed_at (one landing sets both).

- G180 — node: n.loop — volatility: medium — last_reviewed: phase-5
  Drafting a call scans every draft ever written. exchange.go:891 (SELECT ... FROM drafts WHERE tool=? AND state='waiting' ORDER BY id DESC) and exchange.go:920 (UPDATE drafts ... WHERE tool=? AND call=? AND state='waiting') both plan as 'SCAN drafts'. stepTick runs SELECT COUNT(*) FROM step_runs (clock.go:390) on every clock pass. Neither runs on every turn. A partial index drafts(tool) WHERE state='waiting', and EXISTS in place of COUNT(*), would make each flat.
  Assumed: Drafts grow slower than turns. Reversible: yes.
  Blocks: nothing measured.
  Closed in part (2026-12-02): Drafting a call reads waiting drafts off drafts_waiting (drafts(tool) WHERE state='waiting'). So do the reply's and the release's reads of waiting drafts, and the API's GET /v1/open, which reads them INDEXED BY drafts_waiting because the planner otherwise prefers a rowid scan for ORDER BY id. Measured with TestDraftFlat: 2,928 pages at 1K settled drafts, 2,932 at 1M, 270,263 without the index. stepTick now asks EXISTS instead of COUNT(*), but that part has no kill test and is not flat: clockNext reads every step_runs row on every pass (see the next gap). The clock half of G180 stays open.

- G181 — node: n.audio — volatility: medium — last_reviewed: phase-5
  Times are stored and compared as RFC3339Nano text (taps.at via api rfc(); a stretch's start and end in audio land). RFC3339Nano trims trailing zeros, so the text does not sort by time when two values share a whole second: '09:00:00.5Z' sorts before '09:00:00Z', and '00.5Z' sorts after '00.55Z'. A tap made within the first second of a stretch that starts on a whole second is not taken by it. The day projection's cut has the same edge. A fixed-width format (nine fraction digits, as tests/store's fixtures write) would sort. This is pre-existing and was found while writing TestTalkLandingFlat. Not fixed: it is n.audio's and n.api's, not n.store's.
  Assumed: Sub-second collisions at a stretch or day boundary are rare. Reversible: yes.
  Blocks: nothing measured.

- G182 — node: n.proof — volatility: medium — last_reviewed: phase-5
  The Omi simulator's release package image is fixed at 264,724 bytes: omi.signed.bin in Omi_CV1_OTA_v3.0.24.zip, sha256 ade1697c…69d73. TestPackageImageIsReleaseSize holds that size apart from ImageBytes, but if firmware/omi.pin moves to another tag, no test notices that the real size changed.
  Assumed: The release's size at the pin, as measured, stands for the size of the update. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-08): the pin moved to Omi_CV1_v3.0.26 (G290) and the size was measured again by hand, as this entry foresaw no test would notice: 269,100 bytes, omi.signed.bin (sha256 69ce6c48…fcfa) in Omi_CV1_OTA_v3.0.26.zip (the zip's sha256 57428891…d64c7) (tests/fixtures/omi ImageBytes and TestPackageImageIsReleaseSize).

- G183 — node: n.recall — volatility: medium — last_reviewed: phase-5
  The Reach of 64 newest holders per word used by the lamp, by what followed and by the signature check (server/recall/followed.go) is still unsourced; this is G092's lamp half. A young store fills 64 only for common words. The assemble stage nevertheless measures flat: in CI memory run 46741707961 the 1M median was below the 1K median on both arches; locally it was 42.7 against 36.0 ms; in the review's run 45.8 against 37.8 ms (1K largest 64.5). Better approach in one sentence: bound the lamp by a span any store fills, as the cover now is, or derive the reach from what the lamp's third of the spotlight can show.
  Assumed: Reach 64 stands; assemble's measured flatness absorbs it. Reversible: yes.
  Blocks: nothing a test names.
  Measured (memory run 46861627136, 8579505): assemble's median on the million-turn store is about twice the thousand-turn store's (amd64 22.2 against 11.3 ms, 1K largest 67.3; arm64 18.4 against 9.4 ms, 1K largest 41.6); TP-T16 passes on the young store's largest, as cover did before L0162's fix. Cover is flat there (amd64 57.5 against 85.1 ms; arm64 33.3 against 43.9 ms).
  Measured (memory run 46966722786, 6862dab): the whole event carries the same shift and TP-T16 went red on it on arm64. Event median on the million-turn store against the thousand-turn store's: arm64 541.6 against 458.4 ms (1K largest 524.8, red); amd64 576.1 against 478.1 ms (1K largest 578.6, green by 2.5 ms). Run 46861627136 (8579505) had the same shift and passed on the young store's largest (arm64 533.8 against 451.2 ms, largest 547.8; amd64 1093.7 against 1003.5 ms, largest 1235.9). The shift is 83 to 98 ms in all four jobs, on a runner whose events take a second as on one whose events take half that, and assemble's own shift is about 9 ms a call (arm64 18.5 against 9.5 ms; amd64 16.8 against 9.5 ms); index and cover are flat in all four jobs.
  Closed (2026-12-03): Reach = 64 is gone. The lamp, what followed and the signature check share one reach bounded by the sleep pass's span (server/recall/recall.go reach): a word rarer than the store's median word reaches every holder in the span and the newest consolidated holder; the lamp alone also reaches the shielded turn. Measured in CI memory run 47011796571 (78bb599), medians on the million-turn store against the thousand-turn store's: assemble arm64 9.8 against 10.8 ms, Mann–Whitney U 139.5 of 400 toward the big store (z −1.64), amd64 12.3 against 14.8 ms, U 124 (z −2.06); event arm64 327.6 against 491.4 ms, U 117, amd64 652.6 against 1141.1 ms, U 98; index and cover at or below the young store's on both. Under the cap, run 46861627136 had assemble's U at 312 (z 3.03) and run 46966722786 went red on event on arm64. TP-T17 on the same runs and on 47000473030: 0 re-tells and 0 repeats of a struck step in 185 calls on both arches. Assumed now: the consolidation span and the median word bound the reach; the shielded turn stands in for reconsolidation.

- G184 — node: n.recall — volatility: medium — last_reviewed: phase-5
  Nothing sets fragments.open. Cover skips fr.open=1 lines, but no code in server/ writes 1 to that column (grep finds none), so an open redline's reading is covered like any other line. TP-01 L and TP-07 say an open loop is covered only by a newer reading of the same failure.
  Assumed: Open loops ride the spotlight from the loops table whatever their light. Reversible: yes.
  Blocks: TP-01 L's open-loop bullet; TP-07 'later sheets don't cover it'.

- G185 — node: n.recall — volatility: medium — last_reviewed: phase-5
  Lineage is not built. 'Successes flow down a lineage on shared words' (TP-01 τ) and 'the sleep pass links lineage across the store' (TP-08) have no code. The parent (TP-02 step 5) is set each turn from the cover's reach, and the budget controller reads it as a re-tell lands. Moving the parent to the sleep pass would miss those re-tells, because the controller reads them before any sleep pass runs.
  Assumed: The parent is the most-retraced line in the cover's reach. Reversible: yes.
  Blocks: τ for non-call lines inheriting successes.

- G186 — node: n.recall — volatility: medium — last_reviewed: phase-5
  Cover's per-line cost is bounded by the span, not by history, but the bound is wide where wording repeats inside it. Every in-span holder of a label is read and updated: the review measured 19.1 against 1.9 ms per line under the cap of 32, on 600 lines sharing 'the code for shed N is fine'. Heard holders are stepped past on the shared (symbol, fragment) index (23.3 against 4.1 ms with 12,000 heard fragments interleaved), so cover work also grows with how much talk landed since a symbol's newest thread holder. Nothing is measured on a Pi. Migration 12 (heard words in heard_symbols) is merged, so the scan passes no heard line. Better approach in one sentence: read the memory workflow's arm64 TP-T16 and, if cover dominates a Pi turn, write the in-span covers of a sheet in one statement per label and keep each reached line's words across sheets between sleep passes.
  Assumed: The cover's absolute cost on a Pi fits between exchanges. Reversible: yes.
  Blocks: nothing a test names (TP-T16 measures flatness, not absolute time; it lands no heard rows).

- G187 — node: n.grammar — volatility: medium — last_reviewed: phase-5
  The cost half of Index's first-sighting holders (the n.grammar ADVISORY note: only the fragments holding a label first seen there are respelled) has no kill test: with the fragment filter removed (every fragment of the first sighting's turn respelled, 5abe4a7's behaviour), tests/grammar and every n.recall kill test stay green, and the filtered and unfiltered outputs differ only in labels first seen in other turns, which an unfiltered respell adds as a side effect (round 5 verify). Better approach in one sentence: a TestFirstSightingHoldsItsLabel case whose first-sighting turn has a second fragment holding a label formed elsewhere since, asserting it gains nothing, as an n.grammar demon.
  Assumed: The measured cost stands (6.8 against 510 ms median on a 2,000-line reading) and TP-T17 is unchanged to the call. Reversible: yes.
  Blocks: nothing a scenario names.

- G188 — node: n.loop — volatility: medium — last_reviewed: phase-5
  Reading of TP-07 'a question closes when the owner's reply retraces it, or, if the reply is too short to retrace anything, when it is the newest one open'. Retraces means at least FollowedShare (one third) of the question's information in labels, the same share at which a success closes a failure. A lone shared word is no retrace, and slot classes are never read. Too short means fewer words than the median line (MedianLineWords), the same reading that 'what followed' takes of a reply too short to match. A short reply that does retrace something closes what it retraces. The newest one open means every question and waiting draft shown by the newest sheet that holds any. A draft counts as a question and is read against its call as written.
  Assumed: As built and stated in n.loop's owner-side closing clause. Reversible: yes.
  Blocks: nothing.

- G189 — node: n.loop — volatility: medium — last_reviewed: phase-5
  Reading of 'turned down' (TP-07): the owner's reply closed the draft, and the exchange neither ran it as drafted nor changed it in its first sheet. Redos read only the agent's next move (TP-02 step 2), so a draft changed in a later round of the same exchange counts as turned down, not changed. An exchange that ends on a model error after its first sheet leaves the closed drafts waiting, so no failure is charged to a move the agent never finished.
  Assumed: As built. Reversible: yes.
  Blocks: nothing.

- G190 — node: n.loop — volatility: medium — last_reviewed: phase-5
  Reading of TP-07's release for drafts ('a draft is a question and closes the way a question does'): a waiting draft is released on the question pool's line, counted from its shown_at. The pool is the questions closed by reply; drafts add no samples to it. Released means closed unsettled: state released (beside waiting, ran, failed, declined and superseded; the migration-1 comment on drafts.state is left as written), a draft event with that state, no outcome, no tally, no settled_turn. Its bytes never run, because only a waiting draft matches a repeat. Release runs only as a turn is taken (TP-T15). Two consequences (round 5 verify): a draft released at the same turn whose owner's message redoes its step still takes the redo's failure, while its tally counts no change, so the tally and the outcomes disagree for that draft; and release runs at round 0, before the reply is read, so a draft or question answered after the line adds no sample, the line stays where the first ColdStart (20) answers left it, and an approval arriving later than that drafts the call anew (exactly-once holds; nothing is sent). Better approach in one sentence: read release after the owner's reply is applied, and let a draft the owner settles add its open time to the question pool, since it closes the way a question does.
  Assumed: As built (n.loop D48). Reversible: yes.
  Blocks: an owner's approval later than the learned question line; the tally of a draft released and redone at one turn.
  Closed (2026-12-02): built. Reading of TP-07's release with drafts. In an exchange an owner message opened, the release of questions and drafts reads the owner's reply first. The reply's retraces close what they close; a closed question's open time joins the pool before the line is read, and a closed draft is kept from the release until the exchange ends. The agent's next move runs drafts as drafted (a word-for-word repeat is the approval) or changes them, and the next round's ledger settles that move's readings. Only then do questions and drafts go to the release: at the top of round 1, or as the exchange ends if round 0 made no call. Redlines are never closed by a reply, so they are released at round 0 whoever opened the exchange. A reply too short to retrace anything closes the newest loop that was open when it arrived, read after the release and leaving out only what the release closed. So a draft past its line is released, never turned down by an unrelated short reply (D48), and a draft the next move ran or changed is still the one a short approval answered, so no older question closes. A draft the owner settles (run as drafted, changed or turned down) adds the wall time from shown_at to the settling turn to the question pool, in the settlement's transaction. A draft the release closed is settled by nothing afterwards: a later redo of its step charges no outcome and its tally counts no change, so the tally and the outcomes agree by both leaving it out. Assumed: The owner's message, the agent's next move and that move's readings settle before the question line is read. TP-07's 'a draft is a question' includes its samples.

- G191 — node: n.loop — volatility: medium — last_reviewed: phase-5
  A browser's held requests turned down are a failure outcome charged to no wording. Their call {"held":N} is the harness's: the word held and the draft's number, never the agent's words. The browse call that set them off is not blamed, because the browser's Draft hook (server/browser/guard.go Draft(ctx, group, reqs)) does not carry that call's turn and id. Better approach in one sentence: pass the browse call's turn and call id through the Draft hook and charge its wording.
  Assumed: The CUSUM still sees the owner's turn-down; no step's wording learns from it. Reversible: yes.
  Blocks: Blame for a browse task whose held requests the owner turns down.
  Closed (2026-12-13): The agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306), so no held request is turned down.

- G192 — node: n.app — volatility: medium — last_reviewed: phase-5
  A draft event with state released (a draft the loop released past the question line, n.loop D48) is shown as pending: draftState in app/lib/ui/common.dart maps any state it does not name to (Kind.yellow, open, S.pending). A superseded draft (which emits no event) stays pending the same way. Better approach in one sentence: map released, like superseded, to a closed status with an existing word.
  Assumed: The open-items projection (drafts WHERE state='waiting') already drops a released draft. Reversible: yes.
  Blocks: The thread's status for a released draft.
  Closed (2026-12-02): Closed for released, end to end. A draft that closed without running or being turned down (released, or superseded) is a closed clear square read Dropped. Clear is the conventions' colour for neutral records; Dropped is the cart's word for an order that is not going. A state the app does not name is a closed clear square with no word. DraftState names exactly the states server/ writes to drafts or sends on draft events. test_draft_states_test.dart checks this against the server's source and fails on any write or event it cannot read. Superseded is named but is not visible until n.loop emits it (see the n.loop gap). The conventions do not settle this case (conventions.md line 31 asks for it to be flagged to the owner), and Dropped now appears on red (declined: 'Red: rejected — denied proposals, dropped order', line 92) and on clear (released, superseded). Assumed: Clear plus Dropped. The other option is red plus Dropped, which reads as the owner's turn-down; the step's record does not count a released draft as turned down.
  Amended (2026-12-02): the owner confirmed it: a released or superseded draft keeps the clear square, not red.
  Amended (2026-12-03): the superseded half is visible end to end, since n.loop emits superseded (G202 closed). Nothing of G192 is left.

- G193 — node: n.loop — volatility: medium — last_reviewed: phase-5
  Under TP-07's redo rule, suppose the owner leaves a draft waiting and then asks again in a way that leads the agent to call the same step with other arguments. The draft is settled as changed: a failure on the step's wording, which can drop the step's standing below the line a grant drew after the draft. A14's script now has its owner turn the pre-grant draft down ('not yet') before granting. Better approach in one sentence: none; this is what TP-07 specifies.
  Assumed: As specified. Reversible: yes.
  Blocks: a step's standing after an unanswered draft is redone.
  Amended (2026-12-13): A14 is retired (G310) and the grant's surfaces are gone (G299); the redo rule, the standing rule and the grant stay on stub tools, so the reading stands for them.

- G194 — node: n.loop — volatility: medium — last_reviewed: phase-5
  Reading of the idle gap (TP-04 Cache lifetimes, TP-05): the gap is wall time since the newest sheet's seal, which is the reply to the last request to read the strata breakpoints. The re-rank happens at the next exchange's opening, never on a timer, so idle time decides only when a re-rank happens, never what it shows (TP-T15).
  Assumed: As built. Reversible: yes.
  Blocks: nothing.

- G195 — node: n.proof — volatility: medium — last_reviewed: phase-5
  A01 tells install's writes from a host's own by a churn list of trees, each added once a run shows its writer (/var/lib/systemd/timers, /var/lib/ubuntu-advantage at L0239). Other system timers on the runner images and on Raspberry Pi OS (logrotate, dpkg-db-backup's /var/backups, fwupd, snapd, update-notifier's downloads) have not fired inside an A01 run yet and can still turn one run red. Better approach in one sentence: attribute each change to its writer (fanotify's pid per modification, kept when the writer descends from install or is a unit install started) instead of listing trees.
  Assumed: Host timers fire rarely inside A01's two minutes; the two-run agreement check shows each one. Reversible: yes.
  Blocks: a one-run false red on A01 when a host timer not yet listed fires during it.

  Narrowed (2026-12-02): the state of packages already on the box (each /var/lib/<name> dpkg says an installed package owns, but systemd's) is derived, not listed (n.proof D24, L0241): snapd, PackageKit, logrotate, fwupd and the like are left out by ownership. Still open: host writers outside /var/lib (dpkg-db-backup's /var/backups) and systemd's own state beyond its timer stamps.
  Amended (2026-12-03): seen again, a writer under /var/lib the ownership rule did not leave out. Server run 47224302752 (the pull_request run of f4a9505), arm64, first run of A01: /var/lib/containers/storage/overlay-layers/layers.lock and /var/lib/containers/storage/storage.lock changed during the scenario (the runner's own container storage; no step of the test writes there), uninstall_restores and writes_only_root_accounts_linger red, the second run green, and the gate red on the two runs' disagreement, as it is meant to be. The push run of the same commit (47224298335) and the runs of ed19b16 and 09956b2 were green on both architectures.
  Amended (2026-12-04): the container store's two lock files were seen in four A01 runs between 23:19 and 00:11 UTC (server run 47224302752 arm64 run 1; demons run 47230722347 job n.ops-D39, amd64; server run 47230675877 amd64 run 1 and arm64 run 2), always those two and nothing else of the store. containers/storage writes its last-writer token into both when a process shuts the store down (store.Shutdown: graphLock.Touch, the layer store's Touch; read in v1.43.0). Which process did is not known: A01 prints the account's journal alone; the A01 runs of server run 47212427006 at 22:10 to 22:20 UTC were green on the same runner image (ubuntu-22.04 20261129.378.1); the podman process install sets off (G261) runs as the account, which cannot write root's store. And a writer this gap named arrived: dpkg-db-backup at 00:00 UTC inside an A01 run (demons run 47230722347 job n.api-D2: dpkg.arch.0, dpkg.status.0, dpkg.diversions.0, dpkg.statoverride.0 and alternatives.tar.0 under /var/backups, after uninstall). Both are left out by name, not by tree (n.proof D86, L0398): the two lock files; and under /var/backups the copies dpkg-db-backup and apt.systemd.daily keep (each under its name, .0, .1.gz to .6.gz: savelog -c 7), apt's from its script and not yet seen in a run. The rest of the store and of /var/backups stays compared. Still open: who rewrites the lock files; any other file such an opener rewrites (images.lock, containers.lock, the libpod database); the names were read from dpkg 1.22.6 and apt 2.8.4 on Ubuntu 24.04, not on the 22.04 runners or Debian; host writers not yet met.

- G196 — node: n.loop — volatility: medium — last_reviewed: phase-5
  The clock's pass is not flat, and it slows every reply. clockNext reads every answered step run on every pass; clockTick runs before every exchange and on every idle pass (plan: SCAN sr plus a temp B-tree for ORDER BY). windows() compares every run of a step with every other run, parsing a date for each pair for the weekday kind. Measured with an ad-hoc probe on 8ffe310 plus EXISTS (local amd64, shared cores): 20 daily habits over one year (7,300 runs) cost an idle pass 2,796 pages and 1.59 s; over three years (21,900 runs), 3,748 pages and 14.0 s. Better approach in one sentence: compute each step's windows for the page day once, from its runs before that day, keep them until a step run is written or a recent clock run may have been answered, and precompute each run's page day, weekday and month centres so the rule is a sweep rather than a parse per pair.
  Assumed: As built: the clock's rule runs over every run on every pass. Reversible: yes.
  Blocks: Flat per-pass work (TP-08), and reply latency after months of daily habits. TP-T16 and TP-T17 build no long step_runs history, so they cannot see this. It also blocks a page-count kill test for stepTick's EXISTS.

- G197 — node: n.loop — volatility: medium — last_reviewed: phase-5
  The usual gap's refit samples only gaps between messages gathered into one turn. Step gathers messages only while each arrives within the usual gap in force, so every sampled gap is below the line, and the fitted median can only fall or hold; an owner whose pace slows is never followed. This was already true on base, where the gap was computed live with the same definition. Better approach in one sentence: fit over the gaps between all consecutive owner messages, with the cut between the gaps within a turn and the gaps between turns taken from the store's own fitted history (for example, a two-component fit of the log gaps), not from the line in force.
  Assumed: As built: the gaps within a turn only. Reversible: yes.
  Blocks: TP-08's refit of 'the owner's usual gap between messages' for an owner whose next message comes after the reply exists (sampled as 0), and the pair and slow-answer limits the amendment names.
  Amended (2026-12-04): the owner's phone showed the trap whole (issue 3): an owner who writes one message at a time waited the cold start's minute before every reply, since single messages gave no sample and a fit of 0 read as the prior. The refit takes one sample per owner message taken at a turn: the gap to the owner's next message when that one came before the answer existed (gathered into the same turn, or received before that turn's at, the seal of the exchange's first sheet), else 0. The fit stores the count of messages and their upper median (server/loop/loop.go refitGap); usualGap keys the cold start on the count alone, so a learned 0 opens the turn at the next step, and followers that arrive while an answer is being made let the fit rise. No spec says what a sample is: "a message nothing followed is 0" is the build's reading of TP-02 step 1 and TP-08's usual gap between messages. Two limits stand: an owner who always writes in pairs sits at exactly half followed and keeps the pair's gap only by the upper median's tie, so one single message flips the fit to 0 and their pairs are then answered as two turns; and follow-ups sent while an answer is slow count as gathering and push the pause up. The first ColdStart messages still wait the prior's minute. The refit reads turns.at for every answered message (a join the sleep pass makes; it grows with the store, as TP-08 allows). No test holds the first sheet's at against a later sheet's for an exchange of several rounds; the code takes it from owner_messages.turn, written at round 0 alone (n.loop D108 to D112). The entry's "can only fall or hold" no longer stands: a follower that arrives before the answer exists samples its whole gap, so the fit can rise by as much as an answer takes to make.
  Amended (2026-12-07): the cold start's minute stays. The build's report on v0.1.1 recommended that a new box start with no pause; the owner's word (2026-12-07): "No pause to start... that is a moronic idea". The first ColdStart messages wait the prior's minute, as TP-08's Cold start row says: settled, not an open question.

- G198 — node: n.api — volatility: medium — last_reviewed: phase-5
  GET /v1/open's read of waiting drafts goes INDEXED BY drafts_waiting (migration 13), checked by EXPLAIN only: no page-count kill test holds it, and n.api owes the demon (round 6 loop report).
  Assumed: INDEXED BY fails to prepare if the index is missing, so a silent full scan cannot come back. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-03): INDEXED BY fails to prepare when drafts_waiting is missing, and GET /v1/open answers any failed projection query with 500, never an empty list (tests/api TestOpenFailsLoudly, n.api D12; before, the failed read came back as an empty list), so neither a silent full scan nor a silently empty list of waiting drafts can come back. No page-count kill test holds the drafts' read yet.

- G199 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  Residual of G172 (the review confirmed it against chatsync.go syncMissedEvents; keep open). After a failed read-back, the texts it missed wait for the next BROWSER_ACTIVE. libgm sends one after a long-poll gap, during ping-timeout recovery, or at its 2 h 55 min data-receive check. Before G172 the feed reconnected at retry(Usual) = Usual/2. Option: the link asks for a BROWSER_ACTIVE itself (libgm SetActiveSession / GET_UPDATES) at the feed's retry after a failed read-back; the bridge does not do this. Also, each read-back the phone never answers holds a goroutine for up to libgm's 60 s.
  Assumed: As built: the bridge's behaviour. Reversible: yes.
  Blocks: texts missed while the link was down, when the first read-back after reconnecting fails: they wait up to 2 h 55 min instead of Usual/2.

- G200 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  Residual of G162: mail rows landed before the content key (ext account/INBOX/UIDVALIDITY/UID: every store installed with v0.0.1-v0.0.4) are found only as the same row (heard.sha) from the same original. A rebuild that also changes a message's INTERNALDATE, or an update that changes how ParseMail reads it, lands that older message once more. Marked shortcut: in mail.go land. Closes when a migration rekeys those rows to account/INBOX/blob; that needs a migration number, and 13 and 14 are taken.
  Assumed: Servers keep INTERNALDATE across a rebuild (RFC 3501 2.3.1.1 rebuilds are rare). Reversible: yes.
  Blocks: a store from before this change whose server rebuilds INBOX and moves dates.
  Closed (2026-12-13): The mail feed is gone, and the update removes its secret; rows already landed stay as they are and nothing lands them again (G305, G306).

- G201 — node: n.feeds — volatility: medium — last_reviewed: phase-5
  Reading of RFC 5545 3.8.5.3 for all-day recurrences (review finding). 3.8.5.3 says a DTEND gives every instance 'the same exact duration'. When DTSTART and DTEND are both DATEs, the span is built as whole days on every instance, because a DATE has no time and no zone (3.3.4): the exact duration between two DATEs is days, which no clock change alters. So a weekly all-day entry whose instance crosses a clock change ends at local midnight. The other reading, n x 24 h exact for every instance, would end that instance at 23:00 or 01:00. A DATE-TIME DTEND stays exact. PL-07 states the built reading and cites 3.3.4 and 3.6.1.
  Assumed: A span between two DATE values is a whole number of calendar days. Reversible: yes.
  Blocks: nothing.
  Closed (2026-12-13): The calendar feed is gone, and the update removes its secret (G306).

- G202 — node: n.loop — volatility: medium — last_reviewed: phase-5
  A superseded draft emits no event: makeDraft (server/loop/exchange.go) runs UPDATE drafts SET state='superseded' without an emit. The app's thread therefore keeps the earlier draft as waiting (yellow, Pending), even though the app now maps superseded to a closed status. Better approach in one sentence: emit {draft_id, state: superseded} for each draft makeDraft supersedes, as the question line does for released.
  Assumed: The open-items projection (WHERE state='waiting') already drops it from Tasks; only the thread shows it open. Reversible: yes.
  Blocks: The thread's status for a superseded draft (the superseded half of G192).
  Closed (2026-12-03): makeDraft (server/loop/exchange.go) supersedes the tool's waiting drafts whose call is canonically the new call, read by waitingDrafts, the reading matchingDraft uses for a repeat. The UPDATE is per id and guarded on state='waiting', and {draft_id, state: superseded} is emitted for each draft it closes, as the held-loop release emits released. A waiting draft of another call of the same tool stays waiting. A superseded draft gets no outcome, no tally and no settled_turn. The app merges the event into the draft by draft_id and draws it as a closed clear Dropped square. Held by tests/loop/supersede_test.go TestRedraftSupersedes (n.loop D70–D74) and by the superseded case of test_draft_states_test.dart (n.app D20).

- G203 — node: n.proof — volatility: medium — last_reviewed: phase-5
  MinIO's version for the S3 probe (tests/probes/s3) is the newest the Go module proxy served on 2026-12-02, v0.0.0-20260212201848-7aac2a2c5b7c. MinIO's Docker Hub repository answers 'object not found' and the build session's proxy refuses quay.io and dl.min.io, so MinIO is built with go install from proxy.golang.org, locally and in probes.yml.
  Assumed: MinIO's SigV4 verification at that commit stands for an S3 server the build did not write. Reversible: yes.
  Blocks: nothing.

- G204 — node: n.proof — volatility: medium — last_reviewed: phase-5
  The S3 probe has MinIO serve eu-central-1. Any AWS region other than us-east-1 (the one S3Blobs falls back to) would serve. The probe checks the refusals by S3Blobs's error text ('bucket PUT answered 403', 'bucket GET answered 400', 'blobs: not found'), so a change to that text turns the probe red.
  Assumed: One non-default region is enough to show the signed region is read. Reversible: yes.
  Blocks: nothing.

- G205 — node: n.proof — volatility: medium — last_reviewed: phase-5
  first_red.py counts a record only when it carries exactly the six fields merge writes (n.proof D28), which is a check of shape: a hand record with those six fields counts. Better approach in one sentence: tie each record to its source with a digest of the RESULT line that add and fetch write, which check.py recomputes where the log is kept.
  Assumed: Records are written only by first_red.py add and fetch. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-03): the assumed line did not hold for every record. Commit 444d524 renamed A15/spend_per_model@2bb968ca59c0 by hand from budget_per_model and annotated its why, and 14b7a56 re-stamped all 126 records then present without add or fetch. The A15 record is now an add from server run 47018488870 job 143957712940; the re-stamped records stand as re-stamped. Records are keyed by (assertion, stamp, undriven) since n.proof D39.

- G206 — node: n.proof — volatility: medium — last_reviewed: phase-5
  Sites follows the helpers an Assert hands its *C to by name only. A helper called through a function value is not followed, so Undriven does not require its sites. The box-free TestSitesReachEveryAssertion still fails on such a site, since no Assert reaches it: the build fails, with an error that names the wrong cause.
  Assumed: Helpers are called by name (assertA04, assertA05). Reversible: yes.
  Blocks: nothing.

- G207 — node: n.models — volatility: medium — last_reviewed: phase-5
  A runtime can list a model's full context yet serve a smaller window (Ollama's num_ctx below context_length). AG-02 says the limit is the listing's, else learned, so the listing's stands. Such a runtime refuses or truncates every request past its real window: a refusal ends the turn after one retry on the same route, and a truncating runtime cuts silently (tests/loop TestListedLimitStands: listed at 8000, served at 6000, three requests, then the refusal). Better approach in one sentence: let a limit the runtime itself showed (named in an overflow, or read from a truncation) lower the listing's, since what the runtime serves is the window that binds.
  Assumed: Listings give the window the runtime serves. Reversible: yes (Counter.ContextLimit and OutCap take the least of the two, and Refused and Observe learn for listed models).
  Blocks: A listed model whose runtime serves less than its listing: its turns past the real window fail or are cut.

- G208 — node: n.models — volatility: medium — last_reviewed: phase-5
  AG-02's Counting bullet says 'so a count never falls short'. Counting by the highest report cannot keep that for a request denser than every report so far (a hex dump after English): such a request is counted short once, and then its own report, or the model's count in a 400, raises the ratio. For an unlisted model the result is a learned overflow and a retry; for a listed model, a retry at the model's count, then a fold if that passes the ceiling. Better approach in one sentence: count by the larger of one token per byte and the highest report, or use a runtime's tokenize endpoint where one exists.
  Assumed: The spec's mechanism as built. Reversible: yes.
  Blocks: nothing.

- G209 — node: n.models — volatility: medium — last_reviewed: phase-5
  The reply's room has a cold start of 1 token. Before the model's first usage report a request may reach the ceiling less 1, or the context limit less 1, leaving its first reply 1 token where the limit binds. The room is the store's own fitted history (the most output tokens one reply took); no spec number gives a first value.
  Assumed: First requests sit far below the limit. Reversible: yes.
  Blocks: nothing.

- G210 — node: n.proof — volatility: medium — last_reviewed: phase-5
  A15's budget_per_model reads the store file (data/store.db, read-only, busy_timeout) with modernc sqlite from the acceptance harness. B is held nowhere the API shows, and reading it from the fixture's request sizes stopped working once max_tokens stopped being B less n.
  Assumed: The harness runs on the box that holds the store. Reversible: yes (an API field for B would replace it).
  Blocks: nothing.

- G211 — node: n.models — volatility: medium — last_reviewed: phase-5
  Unverified: a runtime that reports only uncached prompt tokens (Ollama's prompt_eval_count after a prompt-cache hit) looks like a cut: a longer request with fewer input tokens than the exchange's previous report, which teaches a false low limit. This applies only to models whose listing gives no limit. No probe has measured it.
  Assumed: usage.prompt_tokens counts the whole prompt. Reversible: yes.
  Blocks: nothing.

- G212 — node: n.loop — volatility: medium — last_reviewed: phase-5
  A short reply's retrace is read after its own sheet is sealed and indexed (TP-07). Indexing the reply can move the smallest label around the question's words. Measured: 'culvert pipe size: twelve' retraced 'Which culvert pipe size?' at 0.65 before the reply's sheet was indexed and at 0 after, so the reply closed the newest question instead. The same words with the shared phrase not leading ('twelve, culvert pipe size') retrace and close the older one. Replies of under five words rarely reach a third of a longer question's information (0.14 to 0.29 for 'Which host runs the web server now?'). Better approach in one sentence: read the retrace against the labels as they stood before the reply was indexed.
  Assumed: As built (G188's reading). Reversible: yes.
  Blocks: A short reply whose shared phrase leads it may close the newest loop instead of the one it answers.

- G213 — node: n.loop — volatility: medium — last_reviewed: phase-5
  A keep's words count as the owner's when an owner message in the loop's tail (the open exchange included) or an open kept order holds them. Words from a message that has folded out of the tail, and that no kept order holds, can no longer be kept or name a voice: the agent sees them only through the spotlight. Kept orders still release by their words wherever their message is. Better approach in one sentence: check the words through the thread's word index (a word's first and last use, TP-08), which reaches every owner message flat.
  Assumed: A keep answers the order or naming in the exchange that gave it (TP-07: the agent answers it with a keep call). Reversible: yes.
  Blocks: Keeping an order the owner gave before the last fold, when it was not kept then.

- G214 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  Reading of TP-06 on a model change. TP-06 says each model keeps its own controller state; an earlier sentence said B restarts at 32K when the model behind the agent changes. Both cannot hold. Built per row: a model with no budget row starts at 32K, and a model switched back to keeps its row (server/budget; the parameter schedule's 'A new model'; n.assemble D38, TestBudgetPerModel).
  Assumed: A model the agent returns to behaves as it did when it left. Reversible: yes.
  Blocks: nothing.

- G215 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  A question loop's text is the ask call's question as decoded from the call's JSON (server/loop/coretools.go). It is a byte-exact span of the call part only when the question has no JSON escape, so a question holding a quote or a newline renders bytes no sealed turn holds (TP-T3). Better approach in one sentence: render an open question as the ask call's bytes, as an open redline renders its call.
  Assumed: Questions without escapes, as in every test. Reversible: yes.
  Blocks: TP-T3 for open question lines with escaped characters.

- G216 — node: n.ops — volatility: medium — last_reviewed: phase-5
  A running program older than the request record prints no 'turn' lines from replay, and Prepare counts a line only one side prints as a difference. The first update from such a program (v0.0.4 or earlier) to one with the record therefore waits for the owner's approval, with the request lines listed as differing. Better approach in one sentence: compare request lines only when both programs print them.
  Assumed: The owner approves that first difference once (the brief shows it). Reversible: yes.
  Blocks: An unattended first update across this change.
  Amended (2026-12-03): an opening whose replay blob could not be kept still records its request's sha; its rebuild then lacks that part, so the update replay marks it ' lived <sha>' and the update waits for the owner's approval of that request, once for each update whose replay covers it (Requests prints the rebuild's sha and the mark; Prepare holds on the mark whatever the candidate prints: n.ops D46). An opening sealed before the request record carries no sha and is compared between the two programs alone, as above.

- G217 — node: n.recall — volatility: medium — last_reviewed: phase-5
  A lit line's newest whole copy is found by a walk: recall.latestCopy (server/recall/exchange.go) reads the newer holders of the line's rarest word that have the line's own length, for each of up to 16 lit lines a request. The walk is bounded by how many same-length lines hold that word, not by the span; a distinctive word's holders are bounded only by the median word, which grows with the store, and TP-08 says no stage scans the history. TP-T16 with the walk in place is flat (memory run 47011796571, 78bb599: assemble's U 139.5 and 124 of 400, below the young store's), so the synthetic year does not reach the bad case. Better approach in one sentence: keep each line's newest whole copy on the line, written when a whole repeat is laid (the cover already detects one), so the lookup is one read.
  Assumed: Same-length newer holders of a line's rarest word stay few. Reversible: yes.
  Blocks: nothing a test names.

- G218 — node: n.assemble — volatility: medium — last_reviewed: phase-5
  The spotlight takes at most 8 lit lines per beam (server/assemble/spotlight.go, `i >= 8`), a number no spec, protocol or fitted history gives; the lit lines' third of the spotlight then cuts what does not fit. Better approach in one sentence: take lit lines until the third is full, at the store's median line's token count, and drop the count.
  Assumed: 8 per beam stands; the budget is what bounds the spotlight. Reversible: yes.
  Blocks: nothing a test names.

- G219 — node: n.ops — volatility: medium — last_reviewed: phase-5
  The update replay's day start is found by reading every turn's at: Loop.since (server/loop/replay.go) parses each turn's time and takes every turn by id from the first one at or after the start, once per update replay, since turns.at is RFC 3339 text of varying width that does not sort as time ('…:00Z' after '…:00.5Z') and has no index. The read grows with the thread; it runs once per update, off the turn path, so TP-08's flat per-turn work is not what it breaks. Better approach in one sentence: keep at in a fixed-width form and index it, so the first turn of the day is one seek.
  Assumed: One pass over turns.at per update is affordable at any thread length an owner reaches. Reversible: yes.
  Blocks: nothing a test names.

- G220 — node: n.proof — volatility: medium — last_reviewed: phase-5
  first_red shows a prohibition red only through its positive conjunct for 64 of the 128 sites: they hold undriven reds alone (first_red.py undriven-only lists them). Their driven reds, where a demon exists, live only in the demons' negative_check lines (A10/declined_sends_nothing in n.proof D2), and some sites have no driven red anywhere (A02/grant_needs_signature, A10/google_password_nowhere, A13/none_opened_before, A16/not_rerun, A14/no_tool_raises_standing among them). Better approach in one sentence: have check.py require, for each prohibition site, a driven first_red or a demon whose kill_test names it and whose negative_check is seen red.
  Assumed: An undriven red plus the per-check positive (n.proof D25) is enough to show a prohibition can fail. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-04): 61 of 127 sites hold undriven reds alone. A02/grant_needs_signature is no longer a site: A02 held only its refusal, and A14's bearer_grant_refused and signed_grant_accepted hold both halves of that clause. A19's tool_call_ran and exchange_completed hold driven reds from TestA19StandIn, the model fixture standing in for the provider (n.proof D87); A19/provider_detected holds its undriven red alone.
  Amended (2026-12-13): A10/declined_sends_nothing and A10/google_password_nowhere are gone with A10's re-grounding, and A14's sites with A14 (G310); A13/none_opened_before and A16/not_rerun stand.

- G221 — node: n.proof — volatility: medium — last_reviewed: phase-5
  The CI reds of the workflow rows added on 2026-12-03 are unseen until those workflows run on a push: demons.yml's n.loop-D19, n.ops-D60, n.proof-D41 (TestA17 and TestA20) and n.proof-D42, app.yml's n.firmware-D12, probes.yml's s3demon step (n.proof D31). Each went red on the build host, except D12, whose host red is of 2026-12-02 (the build session has no Flutter).
  Assumed: The host reds hold on the runners. Reversible: yes.
  Blocks: nothing.
  Closed (2026-12-03): each row went red on the runners as required, on 6b0a7e0: demons run 47028965034 (n.loop-D19, n.ops-D60, n.proof-D41 on TestA17 and TestA20, n.proof-D42), app run 47028965058 (n.firmware-D12), probes run 47028965025 (the s3demon step).

- G222 — node: n.recall — volatility: medium — last_reviewed: phase-5
  Two guards of the lit exchange have no demon. latestCopy's until bound (fr.turn < until, server/recall/exchange.go): Spotlight is ExchangeOf's only caller and its now is the turn being built, so no fragment at or after it exists, and Loop.Lived replays the kept spotlight without calling ExchangeOf; only a direct call with an until behind the newest sealed turn would tell the bound from its absence. The lit loop's continue at a fragment already seen (server/assemble/spotlight.go): a break there differs only when beam 1 lights more than eight out-of-view lines and beam 2 ranks a seen line before an unseen later one, which needs distractor turns built to steer the lamp's rank.
  Assumed: Neither mutant is reachable on a production path with a different result. Reversible: yes.
  Blocks: nothing.

- G223 — node: n.app — volatility: medium — last_reviewed: phase-5
  The phone's three plugins (flutter_local_notifications, just_audio, mobile_scanner) are met by no test on a device: widget tests stub their platform side, Boot stands them in on the emulator, and the scanner page is never opened there. The owner's checklist items phone.pair, phone.notify and phone.play are the only check. Better approach in one sentence: an emulator integration test that raises one notification and plays one fixture clip through the real plugins (the scanner needs a camera image the emulator would have to be fed).
  Assumed: The plugins behave on the owner's phone as their versions' documentation says. Reversible: yes.
  Blocks: nothing a test names; a notification or playback fault shows first on the owner's phone.

- G224 — node: n.loop — volatility: medium — last_reviewed: phase-5
  What counts as a step "being redone" for a tool result's signals (TP-07 tool results). Built: TP-07's one redo, the owner's next message leading the agent to run the same step (core.Step) with other arguments (canonical JSON; a word-for-word repeat is none); the redone call is the newest of its step since the owner's last message, or, when that newest call is a repeat the circuit breaker held, the call it was held against (calls.held_turn, held_id; none recorded, nothing redone); a call is charged its redo once (calls.redone), and k counts only readings n counted, each once (calls.taught). The agent's own next call of the step counts nothing: built that way first (wf/r8-signals 3f8f406), eight rounds of three exit-0 greps taught a found note's words as failure (an exit-0 grep opened a redline) and a no-match grep's exit 1 as failure, against TP-07's own "grep finding nothing … fails nothing" (tests/loop TestExploringRedoesNothing, n.loop D83). The limit of what is built: a failure the agent corrects by itself inside one move is never redone in TP-07's sense, so once a non-zero exit has ColdStart readings across all steps with the owner asking again for fewer than half of them, that exit stops failing for every step without ColdStart readings of its own, and a reading carrying it settles as a success: it opens no redline, is charged to its wording as a success, closes the step's open redline (one an earlier failure opened), lifts the strike on its wording, and its word-for-word repeat runs unheld (a scratch run on 10c8a4e: make fails once, redline open and wording struck; twenty no-match greps the agent follows with another grep; make fails twice more, the second word for word: both settled as successes, 0 open redlines, strike lifted, nothing held); the owner asking again for something that had worked counts that reading as redone, as the ledger already charges it. n.recall's redoneAs (server/recall/followed.go) still shows what a call was redone as inside its own exchange; it feeds the spotlight's display, not settling. Better approach in one sentence: TP-07's strike bullet speaks of "a redo that adds words", so the agent's own next call of the step could count as a redo when it keeps the earlier call's words and adds some (a correction) and not when it swaps them (exploring).
  Assumed: The redo a signal is counted against is the owner-led one alone. Reversible: yes.
  Blocks: nothing a test names; on a long-lived store the agent's own corrected failures stop opening redlines.

- G225 — node: n.loop — volatility: medium — last_reviewed: phase-5
  How a tool result settles before anything is taught. TP-07 starts a step from the signal's rate across all steps; with no readings the rule of succession gives exactly ½, which is not more often than not, so on a fresh store nothing would fail and A04 would have no redline. Built, and picked (POSIX defines an exit status, not whether a step failed): until a signal has ColdStart readings across all steps, an exit status other than 0 is failure and a reading's words fail nothing; the step's own count decides once the step has ColdStart readings carrying the signal (server/loop/signals.go learned). Better approach in one sentence: the cold start row could say that before a signal has 20 readings across all steps a non-zero exit is failure and words fail nothing.
  Assumed: A non-zero exit is failure until ColdStart readings across all steps; words fail nothing until then. Reversible: yes.
  Blocks: nothing.

- G226 — node: n.loop — volatility: medium — last_reviewed: phase-5
  TP-02's step order. The code calls the model, then builds one sheet from the inbound and the model's output, seals it, then indexes it; TP-02 writes and indexes sheet n before the model reads (steps 4-5) and indexes the model's words before sealing (steps 9-10). What the model is shown is nearly the same: the lamp reads the cue's words by their word symbols, stand-ins for the owner's new words are written as the exchange opens, and only the inbound's own uses are missing from word information and the thread's fragment count for that one request; every later request reads a store that has indexed the earlier sheets. What is stored is the same bytes, hash and labels, the seal still comes before any call runs, and a death between the call and the seal loses nothing and runs nothing twice (owner_messages_untaken; one model call repeated). Under the spec's order a sealed inbound-only sheet would need a second write for the output, against "its bytes never change". Better approach in one sentence: TP-02 steps 4-5 could say they are carried out at seal, with the inbound counted from the next request on.
  Assumed: The model reads before the inbound is written; one sheet per round, sealed then indexed. Reversible: yes.
  Blocks: nothing.

- G227 — node: n.ops — volatility: medium — last_reviewed: phase-5
  A rollback lays the kept bin/ and lib/ files back over the root (swapIn(prev, root), server/ops/deploy.go) and leaves any file only the failed candidate carried: A20's broken candidate leaves bin/plebian.real and its run record run/a20-tried, and any release that adds a file leaves it after its own rollback, until uninstall removes the root. A20 reads the root only at the paths it names (the mark and bin/plebian): it never reads lib/, and it sees a new process serving the port from the root's bin/plebian, not that the process is the unit's (a mutant starting the broken candidate a second time before rolling back passed every A20 site; the unit restarts on failure, so a clean run records five starts of the broken candidate). Better approach in one sentence: lay a candidate into a fresh directory and switch one symlink, so a rollback is the old link.
  Assumed: A stray file in bin/ or lib/ is harmless: the unit runs bin/plebian by name and the libraries load by soname. Reversible: yes.
  Blocks: nothing now; a release that ships a library under a new name and then rolls back leaves it on the loader path (LD_LIBRARY_PATH=<root>/lib).
  Amended (2026-12-14): closed in part: a put-back (server/ops/deploy.go restore) now removes, under each kept path, the files keep did not see (bin/plebian.real, a library only the candidate carried, a half-written .new) and a kept path that was absent at keep (n.ops D74, TestRestoreIsExact). Files outside the kept paths stay: A20's run/a20-tried, and the speech models.

- G228 — node: n.proof — volatility: medium — last_reviewed: phase-5
  A20 reads the box's view of a deploy through ss, readlink, getconf, sha256sum and cat, and its broken candidate's script through cut and /proc/uptime: iproute2, coreutils and libc-bin's getconf on every box A20 runs on, as A01's listeners() already assumes of ss. The pi jobs run A01-A03 only, and A01 there reads processes from /proc itself (n.proof D45).
  Assumed: iproute2, coreutils and getconf are on the boxes A20 runs on (the CI runners and the plebian-sysd image). Reversible: yes.
  Blocks: A20 on a box without them: it goes red ("serving pid 0", "started [] seen false"), never green.

- G229 — node: n.underlay — volatility: medium — last_reviewed: phase-5
  TP-07's "three lines of it hold the loop's words" is read as three lines of one landing (WakeLines), so a landing that arrives split can part a loop's lit lines and light nothing: MR-2 is restated to that (the second part lights a loop only on WakeLines of its own lines), driven by tests/underlay TestSplitLanding and TestPermuteDay (n.underlay D16-D21). The sentence also reads as three lines of what has been heard since the loop opened. Better approach in one sentence: count a loop's lit lines across landings since it opened, so no split parts them.
  Assumed: Three lines of one landing. Reversible: yes.
  Blocks: nothing a test names; a question answered across two short stretches wakes nothing.
  Extended (2026-12-03): a landing is one heard row (Land takes one row id; n.audio's stretch and n.feeds' message, entry and entry come due each land one row a call), so the split that happens is one stretch arriving as two rows. Cut between lines it parts a loop's lit lines like any split: tests/underlay TestSplitLanding has nine lines as one row light A, B and C, the same lines cut into two rows light A, then B, and C (two lit lines and one) in neither. Cut inside a line, the halves are two lines, each scored on its own words, so the line can stop lighting in both: cut inside A's third line, only B lights.

- G230 — node: n.underlay — volatility: medium — last_reviewed: phase-5
  A landing is scored on the heard body earlier arrivals left: their uses, and the rules the grammar induced from them in arrival order (one day landed in two orders: heard totals 15064 and 15069, labels 2312 and 2308, per-word uses and pages equal). So which loops a landing lights, near the line, depends on arrival order; MR-1 is restated to what holds (rows, pages and per-word uses; each landing's turns in the fixture's two orders). Better approach in one sentence: score each landing against the body as of its rows' wall time.
  Assumed: Scoring in arrival order. Reversible: yes.
  Blocks: nothing.

- G231 — node: n.recall — volatility: medium — last_reviewed: phase-5
  Reach's walk to the newest holder of the taken kind passes every holder of another kind laid since it: one reach walk read 1,010 pages at 1,000 other-kind holders and 200,390 at 100,000; Followed, which walks the reach of each of the cue's words, read 3,037 and 601,099 (scratch measurements on wf/r8-underlay and again on 10c8a4e, about 6 pages a holder; no test in the tree measures it). Better approach in one sentence: kind (and a call's redline flag) on fragment_symbols with an index (symbol, kind, fragment), which needs a new column, a backfill, every writer and the trigger.
  Assumed: A word's other-kind holders since its newest taken-kind holder stay few. Reversible: yes.
  Blocks: n.recall's flat-reach guarantee on a store where one word's other-kind holders pile up; TP-T16's year does not build that shape.

- G232 — node: n.loop — volatility: medium — last_reviewed: phase-5
  A word's count across all steps stands in for every step without ColdStart readings of its own carrying it (TP-07: "starting from the signal's rate across all steps"), so a word that has mostly come before an owner-led redo fails a new step's reading at exit 0: after twenty rounds of a failing make build redone on the owner's word ("make: *** [build] Error 2 warning"), the words error, warning, build and make each stood at 20 of 20 across all steps, and ls printing "build-warning.txt error.log" at exit 0 settled as a failure and opened a redline (a scratch run on 10c8a4e). A word that also stands in readings nobody had redone is diluted by them; one that stands mostly in redone failures is not, until the step has ColdStart readings of its own carrying it. TP-07's "a log full of old tracebacks fails nothing" holds for a step only from then on. Better approach in one sentence: let the count across all steps stand in for exit codes only, and let a word fail a step only on that step's own count.
  Assumed: The count across all steps stands in for words as for exit codes. Reversible: yes.
  Blocks: nothing a test names; a new step's success that prints a word learned from other steps' failures opens a redline until the step has its own readings.

- G233 — node: n.proof — volatility: medium — last_reviewed: phase-5
  n.ops D61's red on the runners is unseen: its job in demons run 47042973061 (10c8a4e) was cancelled at the job's 40-minute limit while the runner's apt-get hung, before the demon was installed. Its red was seen in a plebian-sysd:22.04 box (n.ops D61's negative_check), and D62 and D63, the same scenario's other demons, went red in that run. demons.yml runs on a push that changes tests/demons or the workflow.
  Assumed: The box red holds on the runners. Reversible: yes.
  Blocks: nothing.
  Closed (2026-12-03): seen red on the runner in demons run 47067048566 (4820be5): A20's deployed and rolled_back_on_failed_start both false with n.ops D61 installed (n.ops D61's negative_check).

- G234 — node: n.loop — volatility: medium — last_reviewed: phase-5
  Whether a reading's signals taught its step is kept on its call (calls.taught, migration 16: 0 nothing, 1 n counted it, 2 k credited it), not worked out from the store: a turn records heard rows in view only when a landing opened it, the turn whose move read a job's result is recorded nowhere, outcomes has no index on the call, and a model call that errors after the settle leaves an outcome and no move. The redo reads that record whatever the call's state (done, failed, interrupted). The record moves 0 to 1 and 1 to 2 once each by structure: no path counts one reading twice or reaches a counted reading's redo twice (a call redone while its job ran is reached again from the repeat held against it, its reading counted only in between), so mutants dropping either move pass tests/loop as equivalent.
  Assumed: One column on calls is the record. Reversible: yes.
  Blocks: nothing.

- G235 — node: n.loop — volatility: medium — last_reviewed: phase-5
  A held repeat's redo reaches the call it held only when that call was sent since the owner's last message (redos reads the calls of that window): a repeat held against a failed job's call sent before then redoes nothing (no redo outcome, no k), as before the held repeat was handled. Better approach in one sentence: follow a held repeat to the call it held by the hold's own record, whenever that call was sent.
  Assumed: The call a repeat held was sent since the owner's last message. Reversible: yes.
  Blocks: nothing a test names; a failed job redone on the owner's word after a held repeat credits nothing.
  Closed (2026-12-03): the hold keeps the call it was held against on the repeat's call (calls.held_turn, held_id, migration 17) and the redo follows it whenever that call was sent; before that a repeat held against a call sent before the owner's last message was itself settled as redone, and the job's counted reading never credited (the skeptic's run on 4820be5: redos [toolu_fixture_12], exit 2 n=2 k=0). tests/loop TestHeldRepeatOfAJobRedoesItsCall, n.loop D98.

- G236 — node: n.loop — volatility: medium — last_reviewed: phase-5
  A reading's settle cost grows with its distinct words and not with the signals table: every word of a result is a signal (TP-07 names "its exit code and words"), written once for its step and once across all steps. Measured 2026-12-03 on local amd64 with shared cores, by the fixer and again by the skeptic: a sub-agent's raw output of tools.MaxOutput (1 MiB) of varied text held about 133,000 distinct words and wrote about 266,000 signal rows; its settle turn read 1.4M to 2.1M pages in 6 to 7 s against tables of 0, 1,000 and 1,000,000 rows, its redo turn about 1.34M pages in 3 s at every size. tests/loop TestSettleFlat measures a reading of a few words, settled and then redone, each turn whole against one walk of a 1,000,000-row table. No cap on words is specified and none is built.
  Assumed: Every word of a reading is a signal, whatever the reading's size. Reversible: yes.
  Blocks: nothing; a sub-agent reading at the output cap costs seconds off the reply path's settle.

- G237 — node: n.recall — volatility: medium — last_reviewed: phase-5
  What followed counts a call as worked when its state is done or its draft ran; a mutant reading it as any state but failed (so held, interrupted, sealed and released calls count as worked) passes tests/loop and tests/recall. n.loop guarantees only the state it writes, done or failed, at the settle; no test pins how n.recall reads the others.
  Assumed: The other states are read as not worked. Reversible: yes.
  Blocks: nothing.

- G238 — node: n.underlay — volatility: medium — last_reviewed: phase-5
  A landing is not one transaction: the store's one connection serves the grammar's own statements, so paging a row, scoring it, recording its decoy and its words' uses are separate writes. A landing that fails or is cut part-way leaves the row as far as it got (unpaged, or paged without its score, decoy record and uses), no caller lands a row again (audio.go and feeds/land.go land the row AddHeard just made, once), and Land's look-up passes over a row with any page. A row whose lines hold no words is paged and records no decoy (it scored 0 before the look-up was added). Better approach in one sentence: land inside one transaction the grammar's statements share, and land again at start any heard row without its landing's last write.
  Assumed: A landing runs to its end. Reversible: yes.
  Blocks: nothing a test names; a row cut part-way is found by the lamp when paged, wakes nothing and leaves its words uncounted.

- G239 — node: n.loop — volatility: medium — last_reviewed: phase-5
  A redo's credit reads the reading again where the settle found it (the job's result, else the sheet after the call's) and works its signals out anew; nothing keeps the signals the settle counted. Read from the code, not reproduced in a run: a sub-agent reading's raw blob unreadable at the settle and readable at the redo credits k to words n never counted for that reading; an interrupted call's reading that lands in a later sheet than the one after its call (at a restart, behind an older job result waiting to open a turn) is counted and never credited; a sub-agent call the server stopped after its raw output was kept counts that output's words, where the agent read only the interruption. Better approach in one sentence: keep on the call the sheet whose settle counted its reading, and credit from that sheet alone.
  Assumed: The reading and its blobs read the same at the redo as at the settle, in the sheet after the call's. Reversible: yes.
  Blocks: nothing a test names; a few words' k off by one reading in those cases.

- G240 — node: n.loop — volatility: medium — last_reviewed: phase-5
  A redo's once-record (calls.redone) and its charge are separate writes, the charge itself several (n.recall's Charge: its wording's symbols, then the outcome): a failed record write leaves the call uncharged while its reading is still credited and its step still loses standing (skeptic's run on 778f4c8 with the write made to fail: no redo outcome, exit 2 n=1 k=1), and a charge that fails after the record leaves the call recorded as redone with part of its charge or none. Calls written before migration 17 stand unrecorded: one redone on the owner's word while its job ran under an older version, its job cut by the update's restart, repeated word for word and held, is charged a second redo on the owner's next word (read from the code, not run). Better approach in one sentence: move the record and the charge's writes in one transaction, and mark at migration the calls that already carry a redo outcome.
  Assumed: The record's write and the charge both land. Reversible: yes.
  Blocks: nothing a test names; one wording charged a failure too few or too many in those cases.

- G241 — node: n.proof — volatility: high — last_reviewed: phase-5
  demons.yml's kill step passes on any red of the kill test, whatever made it red: n.loop D63's red on the runners through A15's budget_per_model, in any demons run from dfd029c on, is the store the runner's user could not open (n.proof D47), the same red the scenario showed with no demon installed, and first_red.jsonl's undriven red for that site (server run 47018488870) is that defect's. D63's red in a box as root is the demon's own. Better approach in one sentence: the demon's job first shows the kill test green on the same runner without the patch, so a red with it is the demon's.
  Assumed: A demon whose kill test is a scenario was seen red for its own reason where a box or an in-process test showed it; a runner's red alone proves nothing while the scenario is red undriven. Reversible: yes.
  Blocks: reading a demons run's green as each demon killed on the runners; n.loop D63's red on a runner, unseen until a demons run on a tree where A15 is green.
  Amended (2026-12-03): built: a demon job runs tests/demons/kill.sh pass before the install (the kill test seen run and passed on an artifact built without the demon) and kill.sh fail after it (the kill test's own FAIL line), and check.py holds that shape and demons.yml's keys (n.proof D62, D63, D66–D69; L0376, L0377). app.yml's demons follow the whole green suite on the same runner and probes.yml's s3demon follows two green probe runs, read and left as they are. Still open: n.loop D63's red on a runner for its own reason, read from the first demons run with the control.
  Closed (2026-12-03): demons run 47154770424 on baa2d34, the first with the control: all 37 demon jobs and the firmware job green, each demon job's kill test green without the demon and red with it on the same runner, the longest 13.5 of its 40 minutes. n.loop D63's job (144425658769): the control green, then budget_per_model red with the demon's own words, "the failing model held B [32000] through its first exchange, then [32000]; the other model [32000]" (n.loop D63's negative_check).

- G242 — node: n.proof — volatility: medium — last_reviewed: phase-5
  The check of the Status table and the notes against the cited run (n.proof D49) runs only on a release asked through release/next: a tag pushed by hand or a release made in GitHub is not checked. It reads the gate jobs' logs, which GitHub keeps 90 days, so an older release's table cannot be re-checked after that. Mutants of status.py that drop an anchor or a word boundary (a "- Pass:" read mid-line, an id read inside a longer word, an unknown option accepted) survive its tests; each reads more, never less, and a state read that the run does not show is still refused.
  Assumed: Releases are asked through release/next, as every one has been. Reversible: yes.
  Blocks: nothing a release through release/next can reach.
  Amended (2026-12-03): a scenario id now stands only on a state line of the notes, and a release's cited run must have both gate jobs concluded success (n.proof D49, D53, D54; L0354, L0355). Still unread: a state written with no id of the form A and two digits (TestA15, a15, "scenario 15", or a scenario named by what it proves); a second run cited as "Server run N", "#N" or a URL. check.py reads server.yml line by line against an allow-list of the server job's keys, so a new key there (id, env, timeout-minutes) must be added to it; a step that writes a forged results.txt before the gate is not seen by check.py and is red only if the forgery lacks a SUMMARY line. Better approach in one sentence: the release workflow re-runs the gate on the cited run's own logs instead of trusting its job's conclusion.
  Amended (2026-12-03, second): the gate holds the two runs' disagreement and reads the comparator's own SUMMARY (n.proof D55, D56; L0362, L0365), check_release_gate's keys are each held by a test (L0363), and status.py tries a failed GET again as release.yml's downloads are tried (L0364). Still open: `container` at the server job's level is refused today and no test holds it out of the allow-list; a line beginning RESULT or `--- PASS:` that anything but the harness prints at a log's line start is read as the harness's, since the comparator trusts the run's log.
  Amended (2026-12-03, third): `container` at the server job's level is held out of the allow-list by a test (n.proof D61; its reasoning, a container's shell exiting 0 on a red gate, was not seen on a runner). Still open: the comparator trusts the run's log.

- G243 — node: n.proof — volatility: medium — last_reviewed: phase-5
  What the fixes for n.proof D47, D48 and D50 leave open. A test of the proof that a panic or a timeout drops from both runs' SUMMARY is not in the gate's list, so its absence is not red (the gate has no list of the tests it expects). The structural check follows variables and returns, not a closure's parameters. A snapshot that took the walk's output without treeOf would pass the tests that need no box; the runner's TestReadsTheOwnersFiles is what would show it. The runners read run/api.json, 0600, from the test process without error before the fix, and why is not explained. A01's walk of / now crosses sudo as JSON three times a run; its cost on the runners is unmeasured.
  Assumed: The runner's own tests show a bypass; the gate's tests stay in the SUMMARY. Reversible: yes.
  Blocks: nothing a scenario names.
  Closed in part (2026-12-03): a test of the proof absent from both runs' SUMMARY is red at the gate, whose expected tests are those the shards run (n.proof D52, L0353). Still open: the structural check also does not follow a path kept in a struct field or a range variable, or a command run as another user through sudo -u (a review's four sources each read clean); the snapshot bypass; api.json's readability on the runners; the walk's cost.

- G244 — node: n.store — volatility: high — last_reviewed: phase-5
  Kept times are RFC 3339 in UTC with trailing zeros dropped, so they differ in width, and compared as text a time sorts on the wrong side of another in its own second whenever one's digits begin the other's (10:00:00Z after 10:00:00.52Z). Fixed where a red or a check showed it: the day page's cuts (n.api D13, L0356), a stretch's taps and minutes (n.audio D7, L0357), lookup's bounds (n.underlay D24, L0358). Two comparators now stand: the cut written with nine digits (exact for whole seconds, keeps the index) and both sides without their Z (exact for any time, no index). Not changed, read from the code and not run: recall's lastHeard (at <= now), the clock's AnsweredRuns (received_at > sr.at), the brief's redlines since a time (t.at > since), and every ORDER BY of a kept time; each misorders only two times in one second. Better approach in one sentence: every kept time is written at one fixed width by one function of the store, with a migration rewriting the columns that hold them, so text order is time order everywhere.
  Assumed: Two kept times compared in those places are rarely in one second, and a wrong order there costs one cue, one run counted answered or one line's place. Reversible: yes.
  Blocks: nothing a test names; A05 and A18 could go red on a tap in a stretch's first or last second before D7, not after.
  Amended (2026-12-03): the second comparator took its column off the index (rtrim alone: a talk landing read every tap and n.store D11 was red on ce72592, L0360). It is now underlay.Within, the one writer of a kept-time range: the column from the span's first whole second to its last with Z, which the index serves, and the exact cut inside it (n.underlay D25, L0361); the day page's nine-digit cut stands beside it. A sweep of every text comparison and ORDER BY of a kept time under server/ found no further place where a whole-second or coarser bound meets finer kept times; left are the places above and the search's first and last, the ORDER BYs of taps, runs and briefs, and MAX(at) of turns and events, each wrong only for two times in one second (the clock's answered-run upper edge, written to the millisecond, within one millisecond). Lookup refuses a from or to that is not RFC 3339 with a zone (exit 2, the reading saying why), a date alone among them, which compared as a UTC day before L0358: better in one sentence, a date alone is read as the owner's day, as the day page cuts it. Resolve given a zero end takes every later untaken tap; its one caller passes the stretch's last segment's end, never zero. Within truncates from's bound too, which the exact cut makes redundant; both ends are written alike.
  Amended (2026-12-03, second): lookup orders by the kept time without its Z (n.underlay D32, L0372), so its rows are in time order within a second; the other ORDER BYs and comparisons named above stand as they were.
  Amended (2026-12-03, third): the day page's heard list is ordered by the kept time without its Z, then by id (n.api D17, D18; L0383), over rows of one second at every width (tests/kit Widths). Still ordered or compared as text, each shown reversed for two times in one second by a two-row reproduction that is not committed: search's heard hits (heardAll's ORDER BY at, id) and its tap hits, search's first and last (compared as text), the day page's taps and the ribbon's tap times, GET /v1/taps, and the days list's tap line.

- G245 — node: n.proof — volatility: medium — last_reviewed: phase-5
  A unit test's fixed sleep stays where it only gives wrong behaviour time to show (the watch's 100 ms and 30 ms, the browser guard's 700, 500 and 300 ms, TestMechanicRunsOnceOnBranch's 400 ms before its restart check): under load such a check is weaker, never red, and the mechanic's may run before the second run has started. The arm64 red of TestOmiQuietFromStreams (L0366) was reproduced from a delay put in the watch's path, not from load on the build's box, so the 200 greens under that delay are the evidence the wait holds on the runner. tests/feeds keeps its own `until` beside kit.Until: moving it shifts the lines some twenty negative_checks of n.feeds quote. A demon whose kill test now waits fails after its suite's 10 s, not at once. Better approach in one sentence: the watch, the guard and the mechanic each signal when they are idle, so a test waits for idleness and asserts the negative with no window.
  Assumed: A negative that load weakens is still seen red on an unloaded run, which every demon's negative_check records. Reversible: yes.
  Blocks: nothing a scenario names.
  Amended (2026-12-13): The browser guard's sleeps are gone with the agent's browser (G304); the watch's and the mechanic's stand.

- G246 — node: n.underlay — volatility: medium — last_reviewed: phase-5
  Found by the final check of 31a2b4f, the commit v0.0.6 is built from, and not built before it. Find's filter of the rows a newer reading covers is an uncorrelated `id NOT IN (SELECT covers …)`, which reads all of heard_covers on every call: with a million heard rows, every second one a newer reading of the one before, a lookup bounded to one second read 1680 pages against 9 at a thousand (bound 18); newer readings come from naming a voice and from a feed's edits. The bounded-lookup clause says so and holds of a store with none. No lookup test holds the covers filter, the source filter, a speaker's match or the words' case: a mutant of each passes every test, the code being right (a differential test of 306,456 lookups against a plain filter found no row wrong). Forcing INDEXED BY on an unbounded lookup also passes every test. Better approach in one sentence: the filter correlated, `NOT EXISTS (SELECT 1 FROM heard c WHERE c.covers=heard.id)`, one probe of heard_covers per row in range, the flat test's filler given covers, and a lookup test over several sources with a covered row and a mixed-case speaker.
  Assumed: A lookup is a tool call, not a per-turn path, and before v0.0.6 it walked every row; its results are right. Reversible: yes.
  Blocks: nothing a scenario names.
  Closed (2026-12-03): built: Find's covered-rows filter is a correlated NOT EXISTS probe of heard_covers, one per row taken; an unbounded lookup of a source is read off heard_source_tick; rows come back in time order; a bounded range stops below an open whole-second to (n.underlay D26–D33; tests/underlay/lookup_test.go TestLookupFilters over 490 enumerated lookups, tests/underlay/span_test.go TestBoundedLookupFlat with a newer reading on every second row and filler in the bounds' neighbouring seconds; L0369–L0373). What it left is G249.

- G247 — node: n.proof — volatility: medium — last_reviewed: phase-5
  Found by the same check in compare_runs.py and status.py. A scenario's or an assertion's name is printed raw in a RED line (a why is folded onto one line, a name is not), so a name holding a line break and DISAGREE reads as a disagreement: the gate only refuses more. A disagreement whose line cannot be encoded (a name holding a lone surrogate) is never printed, main having printed its SUMMARY first, and the gate then reads green beside the comparing step's failure; the harness writes results through json.Marshal, which writes no such name. The module's opening text still says the gate reads the first SUMMARY line; it reads the last (D56). No test holds gh()'s default wait: a default that waits nothing passes every test. Better approach in one sentence: main prints every disagreement before its SUMMARY, names folded as a why is, so a crash leaves no summary and the gate fails closed.
  Assumed: Results are written by the harness alone (G242). Reversible: yes.
  Blocks: nothing a release through release/next can reach.
  Closed (2026-12-03): built: main prints scenarios, RED lines, disagreements, then its SUMMARY last, every name on one line; the gate reads no SUMMARY, an unreadable results file, or a SUMMARY that is no JSON object as red with its reason; the module's opening text says what is read; gh's default wait is held by a test that never sleeps (n.proof D57–D60, D64, D65; L0374, L0375). What it left is G251.

- G248 — node: n.proof — volatility: medium — last_reviewed: phase-5
  The release's read of a run is made on a runner by server.yml's status job (L0368), which reads the run it is in, in every push or pull request run whose gate jobs succeeded (needs: server and no if:, so a red or cancelled gate skips it). check.py does not hold that job there: removed, nothing is red until a release asks. release.yml's other reads (the README's and the notes' citation, --sha against a run of another commit) are made on a runner only by a release's ask. The build box's gh (2.89.0) is not the runners', so a check that agrees on the box says nothing of the runner's gh; gh's releases and GitHub's docs are closed to the build session, so the guarding gh was never run on the box (its source and tests were read). v0.0.6 is built from fcd3751 and cites the app run of 31a2b4f, whose app, server and firmware trees fcd3751 carries unchanged (app.yml runs on a change under app/ or server/). Better approach in one sentence: check.py holds the status job as it holds the gate, and the job also checks the README against the run it cites for as long as GitHub keeps that run's logs.
  Assumed: A release is asked from the build box after its check agrees there; the status job's green on the released commit is read first. Reversible: yes.
  Blocks: nothing a release through release/next can reach while the status job stands.

- G249 — node: n.underlay — volatility: medium — last_reviewed: phase-5
  What G246's fix leaves in lookup. A lookup bounded on one side and given a source walks every source's rows past the bound (24,017 pages at a million talk rows and one mail row, against 12 unbounded): heard_at holds no source and heard_source_tick no time; Find's comment marks it. No test holds a bounded range against rows in the second after a fractional to. That who and the words match whatever their case is what the code did before the clause said so; no spec states it. Better approach in one sentence: an index on heard(source, at), a store migration, serves every bounded or one-sided lookup of a source as a range.
  Assumed: A lookup by a source names both bounds or neither far more often than one; its results are right either way. Reversible: yes.
  Blocks: nothing a scenario names.
  Amended (2026-12-03): the count above is not the flat test's store's. On TestBoundedLookupFlat's store at a million rows (a million talk rows, a talk row with its newer reading, and one mail row; from 09:00:02, to 09:00:03, about half the rows on each side) Find's SQL alone reads, given source mail, 1,005,194 pages from-only and 1,005,361 to-only off heard_at (290 ms) against 10 off heard_source_tick; given source talk, 2,505,197 from-only and 2,505,364 to-only (500,001 rows, 879 ms) against 1,517,447 (725 ms). heard_at walks every source's rows on the bound's open side, so a from near now reads few rows whatever the store holds; heard_source_tick walks all of the source's rows whatever the bound, so it reads fewer only where the bound leaves most of the store in. Find keeps heard_at whenever a bound is given, and the flat clause holds a one-sided lookup to no page count (n.underlay; L0393). The better approach stands.

- G250 — node: n.api — volatility: medium — last_reviewed: phase-5
  The day page's read of what was heard (server/api/projections.go, heardWhere's `id NOT IN (SELECT covers FROM heard WHERE covers IS NOT NULL)`) is the filter G246 found in lookup: uncorrelated, it reads every newer reading on each page asked for, however old the store. Naming a voice (server/audio Name) uses the same filter and walks every talk row by its nature. Read from the code after G246's fix, not measured. Better approach in one sentence: the same correlated NOT EXISTS probe, with the page's read held flat by a test whose store holds newer readings.
  Assumed: A day page is asked for by the app, not per turn; its rows are right. Reversible: yes.
  Blocks: nothing a scenario names.
  Closed (2026-12-03): built: the page's read (heardIn) takes its rows off heard's at index as a range and probes heard_covers once per row, a correlated NOT EXISTS; tests/api/page_flat_test.go TestPageHeardFlat holds the read by kit.Flat on stores of a thousand and a million rows with a newer reading on every second row (202 and 296 pages for a page of 31 rows; the uncorrelated list reinstalled reads 1871 at a million), the filter itself, which no test held, and the page's order (n.api D14–D18; L0381–L0383). Measured, the gap's reading was half right: SQLite builds the list only when a page holds a row, so an empty page was flat already. Search reads every row and keeps the list (heardAll). What it left is G255.

- G251 — node: n.proof — volatility: medium — last_reviewed: phase-5
  What round 9's fixes leave open in the proof. kill.sh fail needs the kill test's own `--- FAIL` line, so a demon whose only red is a go test timeout, which prints none for the running test, reads as not killed; the first demons run with the control shows whether a row relies on one. check.py's allow-list covers demons.yml's demon job and the workflow's top level, not its firmware job, which has no control and stands on build.sh's own refusal text, and it does not limit what a `uses:` action may do. main still ends without a SUMMARY on a name holding a lone surrogate outside U+DC80–U+DCFF, by design; json.Marshal writes no such name. The build's scratch path is too long for a unix socket, so the unit step is run there with a short TMPDIR (L0378). Better approach in one sentence: one() escapes what stdout cannot encode, so main never ends early, and the firmware job is held to the same keys.
  Assumed: Results are written by the harness alone (G242); a demon's red is an assertion's, not a timeout's. Reversible: yes.
  Blocks: nothing a release through release/next can reach.
  Amended (2026-12-03): the first demons run with the control (47154770424 on baa2d34) shows no row relying on a timeout: all 37 demon jobs were green, each kill.sh fail having found its kill test's own FAIL line. The firmware job's keys and the lone-surrogate name stand as written.

- G252 — node: n.proof — volatility: medium — last_reviewed: phase-5
  GitHub's rule for the tag a release run may create is read from this repository's seven release runs that reached publish, not from GitHub's documentation, which the build's box cannot reach (its proxy refuses docs.github.com). The two runs whose asking commit changed a workflow file against the commit to release were refused the release's creation, HTTP 403 "Resource not accessible by integration" with Contents: write granted (46608388139, v0.0.2's first ask, two rows added to demons.yml; 47151970813, v0.0.6's second, server.yml's status job printing gh's version); the five whose asking commit left the workflow files alone published (46036070764, 46656909133, 46787512359, 46881495146, 47036491505). release.yml's first step refuses on that difference (n.proof D73). Whether a push to the branch that changes a workflow file while a release run is building is refused too is not known: no run shows it either way. The first refusal, on 2026-12-01, was met by asking again from a later commit and recorded nowhere, so the second cost a release run's every build. Better approach in one sentence: the first job creates the tag before anything is built, so whatever GitHub refuses, for this cause or another, is refused in seconds.
  Assumed: GitHub compares the workflow files of the commit to tag with those of the run's own commit; nothing changing a workflow file is pushed while a release run builds. Reversible: yes.
  Blocks: nothing; a release is asked by a commit that changes no workflow file.
  Amended (2026-12-03): the first refusal was not recorded nowhere, as this gap first said: build/aar.md's What held has named it since v0.0.2 (the request "committed with only release files on top of a green commit, so the release's workflow files equal the branch head's"), a practice kept by hand and not kept at v0.0.6's second ask (L0380). It words the rule by the branch head, this gap by the run's own commit; the runs do not tell the two apart.
  Amended (2026-12-03, second): the third ask for v0.0.6 (7ebd236 from 064de0a, its commit changing no workflow file; release run 47166586607) published, its first step having run the refusal and passed: six of six asks without such a change have published, two of two with one were refused.
  Amended (2026-12-03, third): the ask for v0.0.7 (09956b2 from ed19b16, its commit changing no workflow file; release run 47218329401) published at its first ask, 13 files, the tag at ed19b16: seven of seven asks without such a change have published. The commit released holds a change to server.yml (the module fetch, n.proof D85), which the ask's commit carries unchanged.
  Amended (2026-12-04): the ask for v0.1.0 (0ada840 from 9879a7c, its commit changing no workflow file; release run 47310475145) published at its first ask, 13 files, a full release and the repository's latest, the tag at 9879a7c: eight of eight asks without such a change have published. Its APK's checksum is the one published beside it, and its signing block names the release's own certificate (subject CN=Plebian, valid from 2026-12-04), read from the published file.
  Amended (2026-12-04, second): the ask for v0.1.1 (9ef0027 from d519138, its commit changing no workflow file; release run 47321721420) published at its first ask, 13 files, a full release and the repository's latest, the tag at d519138: nine of nine asks without such a change have published. Its APK's checksum is the one published beside it, and its signer certificate is v0.1.0's byte for byte, read from both published files. The asking commit's own server run (47321721337) shows A01–A20 pass on both architectures.
  Amended (2026-12-08): the ask for v0.1.2 (c8bcbc3 from 609a694, its commit changing no workflow file; release run 47979888447) published at its first ask, 13 files, a full release and the repository's latest, the tag at 609a694: ten of ten asks without such a change have published. Its APK's checksum is the one published beside it, and its signer certificate is v0.1.1's byte for byte, read from both published files. The asking commit's own server run (47979888360) shows A01–A20 pass on both architectures. The commit released holds a change to app.yml against v0.1.1's (the cycling day's noon read again in two zones, n.app D49), which the ask's commit carries unchanged.
  Amended (2026-12-08): the ask for v0.1.3 (b8ba096 from 5f04db9, its commit changing no workflow file; release run 48042178833) published at its first ask, 13 files, a full release and the repository's latest, the tag at 5f04db9: eleven of eleven asks without such a change have published. Each of its six archives' checksums is the one published beside it; its APK's signer certificate is v0.1.2's byte for byte, read from both published files; its firmware's JSON names the two bootloaders the pin's policy approves (6cfd4a70…cad1, c80cf2fd…a086); its amd64 server answers `version` with v0.1.3 and 5f04db9's full id. The asking commit's own server run (48042178827) shows A01–A20 pass on both architectures. The commit released holds changes to demons.yml, firmware.yml and probes.yml (n.firmware D21's job, the firmware workflow's steps at the new tag, and the pin among the probes' paths) against v0.1.2's, which the ask's commit carries unchanged.
  Amended (2026-12-14): the ask for v0.2.0 (083355d from 3242734, its commit changing no workflow file; release run 49261311827) published at its first ask, 9 files (v0.1.3's 13 less the browser bundle's four, which no longer exists), a full release and the repository's latest, the tag at 3242734: twelve of twelve asks without such a change have published. Each of its four archives' checksums is the one published beside it; its APK's signer certificate is v0.1.3's byte for byte, read from both published files; its firmware's JSON names the two bootloaders the pin's policy approves (6cfd4a70…cad1, c80cf2fd…a086); its amd64 server answers `version` with v0.2.0 and 3242734's full id. The asking commit's own server run (49261311758) shows A01–A10, A13 and A15–A28 pass on both architectures. The commit released holds changes to app.yml, demons.yml, probes.yml, release.yml and server.yml against v0.1.3's (the door's and the streamline's jobs, shards and paths, and the release without a browser bundle), which the ask's commit carries unchanged.

- G253 — node: n.proof — volatility: medium — last_reviewed: phase-5
  What an independent check of baa2d34 found in the proof, each reproduced by its finder and none repaired in v0.0.6. check.py reads the demon job's env only under a bare `env:` line: with a comment after it, a BASH_ENV line passes and bash would source that file before every step (a second checker confirmed it). Its refusals of a workflow-level env, a job's container or services, and a job key written after the steps are held by no test: a mutant of each passes every suite (confirmed). It holds the order of control, install and red step, not what else stands between them: a step that edits a test, writes GITHUB_ENV or gives a matrix row a pattern for a scenario is accepted. kill.sh's control is held at exit 0 by one case whose exit is 2, so a control read green at exit 1 beside a PASS-shaped line passes TestKillVerdicts; its fail side's line anchor is held by none. The kill test's own PASS and FAIL lines, which the clause names, are matched silently and reach no job log (demons run 47154770424: 0 such lines in 38 logs). app.yml's line for n.proof D27 counts the demon killed when its patch no longer applies or its fixture does not build, the hole n.proof D68 closed in demons.yml. status.py says gh's reason for a log that cannot be fetched and not for the run or its jobs page: 31 s of tries, then a traceback without it. gh()'s loop is bounded by a condition no test holds (no gh in use can reach it). test_check.py's case of a key after the server job's steps appends to server.yml's end, so the server job must stay its last. Better approach in one sentence: check.py reads the workflows through a YAML parser where one is on the runner, so a form it did not foresee cannot hide a key.
  Assumed: demons.yml, app.yml and kill.sh are edited only by this build, whose edits check.py and the tests see; a demon's red on a runner is read beside its control (G241's closure). Reversible: yes.
  Blocks: nothing a release through release/next can reach; each is a way a later edit could pass unseen.
  Closed (2026-12-03): built: check.py reads server.yml and demons.yml through one narrow reader that refuses every form it does not read (a comment after env: is read; a flow mapping, a quoted key, a tab, a second document, a repeated key are refused); the demon job is held whole, its steps before the control word for word (DEMON_PREFIX), then the control, the install and the red as its last step, its env, and every matrix row's form with no regexp character; demons.yml holds no job but demon and firmware; every refusal has a case seen red (n.proof D74–D76, D80–D83). kill.sh's control is held at exit 1 and its fail side's anchor by cases, and it prints the line it read (D77); app.yml counts a demon killed only when its patch applied, the simulator and the test built and a test of the kill test ran and failed, for all five of its demons, the hole having been wider than D27's line (D78); status.py says gh's reason for every GET that fails for good and for a missing gh, and its loop's bound is held (D79); test_check.py's server cases stand wherever the server job stands (L0384–L0390). What it left is G256.

- G254 — node: n.underlay — volatility: medium — last_reviewed: phase-5
  What the same check found in lookup, unrepaired in v0.0.6. Find lowers the words and each line's text with strings.ToLower and matches a speaker with strings.EqualFold, so the two disagree on letters whose lower case is not their fold: words "οδος" do not find "ΟΔΟΣ" (ToLower gives "οδοσ") while who "νικος" finds "ΝΙΚΟΣ"; the clause says every word, in any case (a second checker confirmed it; TestLookupFilters' reference lowers the same way and cannot see it). G249's count for a lookup given a source and one bound is wrong: on the flat test's own store at a million rows it reads 1,005,198 pages from-only and 1,005,365 to-only, about 0.3 s, and the walk is Find's own INDEXED BY heard_at, set whenever any bound is given: without the hint on a one-sided lookup the planner takes heard_source_tick and reads 14 pages for the same rows, and both mutants pass every test. The covered-rows probe stands before the source filter and costs about 3 pages a row taken: a from-only lookup over 83,000 rows reads 250,806 pages against 2,472 before G246's fix, an unbounded one 3,009,382 against 11,047, at no more wall time (140 against 173 ms; 1.83 against 1.46 s, 0.35 s of it the sort). The negative_checks of n.underlay D26–D29, and the first variants of D30 and D31, quote lines and counts from before the round's last commit: each demon is still red for its reason, at other lines (D26 and D27 at span_test.go:112, D28 at lookup_test.go:108). Better approach in one sentence: words and text folded by the fold EqualFold uses, the hint given only where both bounds or no source are given, and the probe written after the span and the source.
  Assumed: The owner's words and what was heard are mostly in scripts whose lower case is their fold; a wide lookup's page count matters less than its time. Reversible: yes.
  Blocks: nothing a scenario names.
  Closed (2026-12-03): built: Find matches words, each line's text and who through one fold, letter for letter, the closure of Unicode's simple upper-case, lower-case and case-fold mappings, so "οδος" finds "ΟΔΟΣ" and "ſtop" "stop"; an invalid byte folds as U+FFFD and matches an invalid byte or U+FFFD alone; a speaker is that name alone, a space beside it a letter more (n.underlay D30, D31, D34, D35; tests/underlay/lookup_test.go TestLookupFilters over 3,080 enumerated lookups against a reference that never calls the fold, server/underlay/fold_test.go TestFoldIsTheClosure over every rune; L0391, L0392, L0394). Not built, and why: the probe's place in the WHERE changes nothing, SQLite running the correlated probe after the span and the source whatever their order (1,005,081 pages probe first, 1,005,081 probe last, 1,005,078 with no probe, source mail, both bounds wide; L0393), so the 250,806 and 3,009,382 pages above are one probe per row the lookup takes, as the clause allows; the hint stays on a one-sided lookup (G249's amendment). The negative_checks of D25–D32, D34 and D35 were written again from what each demon, installed again, printed. What it left: G249 as amended, and G257.


- G255 — node: n.api — volatility: medium — last_reviewed: phase-5
  What G250's fix leaves. Search's read of every heard row (heardAll) keeps the uncorrelated list of newer readings, the cheaper form for a full walk (1,012,210 pages on a million rows, half of them covered, against 4,010,539 for a probe per row), and no test holds its cost. Naming a voice (server/audio Name, n.audio's) walks every talk row with the same list: 510 pages at a thousand talk rows and 1,005,576 at a million per call, the list's own share at most about 5,600 of them, the rest the row reads a full walk needs. The day page's count of pages covers the whole Page call (thread, taps, speech, entry), not the heard read alone, and rises with the rows shown, about 6 to 9 pages a row. Better approach in one sentence: Name takes only the talk rows not yet named instead of walking them all, and search's read is held to one walk of heard and one of heard_covers by a test if its cost becomes a guarantee.
  Assumed: Search and naming a voice are asked for by the owner now and then, not per turn; their results are right. Reversible: yes.
  Blocks: nothing a scenario names.


- G256 — node: n.proof — volatility: medium — last_reviewed: phase-5
  What round 11's repairs leave in the proof. The narrow reader is a shortcut: the runner's python3 -I has no YAML parser, so check.py reads the workflows' own form and refuses the rest, and nothing checks its tree against a parser's. DEMON_PREFIX copies demons.yml's steps before the control word for word, so a change to one of them (a pinned version) is made in both files or check.py is red. demons.yml's firmware job is held by its name alone: a demon moved into its matrix, its red step replaced by one that cannot fail, has no control and passes check.py and test_check.py (a skeptic's reproduction, a hand-crafted edit). check_workflows (step ids and their references) still reads every workflow line by line. app.yml's reading of a kill test that did not compile (the GitHub reporter's line for a file that fails to load) was not seen in a run; any other form reads as not killed and the step is red. kill.sh's printed lines and the app step's killed lines are seen on the build's box until the first demons and app runs that carry them. Better approach in one sentence: the firmware job held to its form as the demon job is, and the reader checked against a YAML parser wherever one is installed.
  Assumed: demons.yml and app.yml are edited only by this build, whose edits check.py and the tests see; an edit of the firmware job is read in review. Reversible: yes.
  Blocks: nothing a release through release/next can reach.
  Amended (2026-12-03): the printed lines are seen on runners. Demons run 47190371987 on 0c9311a: each of the 37 demon jobs' logs holds the kill test's own `--- PASS` line before `green without the demon` and its own `--- FAIL` line before `red, as it must be`, and the firmware job is green. App run 47190372001 on 0c9311a: the step prints a killed line naming the failed test for each of the five demons (n.proof D26, D27 and D33, n.firmware D12, n.app_device D9). The reporter's line for a kill test that fails to load is still unseen in a run.
  Amended (2026-12-03): what the walker of kill tests and seam drivers leaves (n.proof D84, L0396). Only PROBE_PATH's form is read as a path: a top directory alone ("tests TestX") is none, so the test after it is looked up in every _test.go, and a bare file name after a path ("app/test/support/a.dart, b.dart") is not read, a test after it being held to the path before it. A glob that matches several directories accepts a test any one of their packages defines. A path is held to the repository by its normalized form, so a symbolic link in the repository that leads out of it is followed. go_tests takes any func whose name begins Test and a word character as a test, a helper named Testdata among them.


- G257 — node: n.underlay — volatility: low — last_reviewed: phase-5
  Lookup's fold knows no language. I, i, İ and ı are one class, since Unicode's simple mappings lower İ to i and raise ı to I: a Turkish owner's "ılık" (lukewarm) also finds "ilik" (marrow), "kil" finds "kıl", and who "Irem" finds "İrem". The fold before it (each rune's case-fold orbit alone) kept them apart and lost what v0.0.6 found, "istanbul" finding "İSTANBUL" (L0392). ß never matches ss, a full-case-folding pair no simple mapping relates, so "strasse" does not find "Straße". Letters are compared as written: a letter and the same letter composed with its accent another way (é as one rune, or as e and a combining acute) do not match. Better approach in one sentence: fold by the row's language, Turkish and Azeri keeping the dotted and dotless letters apart, with full case folding and one normal form, once a heard row holds its language.
  Assumed: A lookup that finds a row too many costs the owner less than one that misses a row; mail and transcripts arrive composed (NFC). Reversible: yes.
  Blocks: nothing a scenario names.


- G258 — node: n.proof — volatility: low — last_reviewed: phase-5
  A demon's negative_check quotes the file and line its red printed, on the tree it was seen on. The audit of 8ef0321 counted 561 such citations across the node files: 316 point at a failure call in the committed file and 245 no longer do, the tests having moved under later edits (178 of them with the quoted message still in the file; n.loop 46, n.recall 25, n.ops 22, n.assemble 19, n.feeds 15, n.proof 14, n.underlay 13). check.py holds that a negative_check is there and not pending, not what it cites; each names its date, and most the branch or commit. A round that changes a kill test writes its own demons' negative_checks again (G254's closure), not the other nodes'. Better approach in one sentence: a negative_check quotes the failure's message, which check.py finds in the kill test's file, and gives a line only beside the commit it was read on.
  Assumed: A negative_check is read as a record of a red seen on its date, by its message; nobody follows its line into today's file. Reversible: yes.
  Blocks: nothing.


- G259 — node: n.proof — volatility: medium — last_reviewed: phase-5
  A Go module fetch is tried again in server.yml's build, acceptance and pi jobs alone (tests/gomods.sh, n.proof D85). app.yml, memory.yml, demons.yml, probes.yml, firmware.yml and release.yml fetch inside the go command that needs the module, once; a fault there reds that run and no release's gate, and a release run it reds is asked again by a new commit, its server run standing. Nothing in check.py holds that a job of server.yml runs the script before its go commands: a step removed puts the job back where server run 47203349797 was, a red on a green tree and never a green on a red one. The cache setup-go restores is the one the first job to finish saved, which does not hold the acceptance module's 42 modules, so each of the 12 acceptance jobs and the 2 pi jobs fetches them in every run. go list fails alike for a fetch and for a package it cannot load, so a tree whose test package does not load now fails the build job after six tries and 31 s, its acceptance jobs skipped, where its unit step alone was red before; the gate is red either way (an independent check's finding). Runs are not run again from here (the API refuses it), so a run a fault reds is tested again only by the next commit. Better approach in one sentence: the build job builds the acceptance driver once for each architecture, as the pi job does, and the shards run that binary, so a shard fetches and compiles nothing.
  Assumed: A fault that outlasts six tries over 31 s is the proxy down, which no retry mends; the other workflows' reds are read in their logs. Reversible: yes.
  Blocks: nothing.

- G260 — node: n.proof — volatility: medium — last_reviewed: phase-5
  A workflow's system-package step (sudo apt-get update -qq && sudo apt-get install -y -qq ...) has no bound of its own and prints nothing while it runs. In server run 47230722451 (push, main, 7ecd1c7) the build job on ubuntu-22.04 entered it at 23:52:37 UTC and was cancelled in it at 00:32:45 by the job's timeout-minutes: 40; no build-amd64 artifact was uploaded, both gate jobs went red ("Artifact not found for name: build-amd64", "gate: red: the results cannot be read"), and the run reads cancelled. The same step ended in seconds in the run's other jobs. Which half stalled (the index fetch, a package fetch, a maintainer script) is not known. Better approach in one sentence: run the step through one script, as tests/gomods.sh does for module fetches, that prints what apt does and ends and retries a try that has stalled, its limit fitted from the step's own times in the run history.
  Assumed: A stall of this step is rare (first seen); the gate reads a missing artifact as red, never as green. Reversible: yes.
  Blocks: a red gate on a green tree when a runner's apt stalls, and up to 40 minutes before it shows.

- G261 — node: n.ops — volatility: medium — last_reviewed: phase-5
  An account's user manager, which install starts and keeps by linger, starts the box's globally enabled user units beside Plebian's. On the hosted runners (server run 47230675877, job 144705200658, the account's journal at each install): GnuPG's five sockets, debconf's, snapd's session agent's, the D-Bus user bus, the Podman API socket and the Podman API service, whose process exits 1 ("XDG_RUNTIME_DIR directory \"/run/user/1001\" is not owned by the current user"; where that value comes from is not established). On a box with a desktop's user units (an audio server, a portal) those would run under both accounts. Better approach in one sentence: give each account's manager a default target of Plebian's own, so units the box enables for default.target do not start under it.
  Assumed: The box's user units are harmless under the accounts: sockets that only listen, and services that exit or idle. A01 to A03 pass with them. Reversible: yes.
  Blocks: nothing seen; memory and processes on a box whose global user units are heavy.

- G262 — node: n.proof — volatility: medium — last_reviewed: phase-5
  The app's A05 and A06 halves have no undriven pass of their own: their drive and their checks run in one function. n.proof D26 (the Omi never linked) is their nothing-happened run, and app.yml's demon step counts it killed when any test of its kill test fails, not when every check() site is red. A check() added later that holds with nothing happened is seen only by reading D26's RESULT lines (all 13 red on 63fb82b, n.proof D35). Better approach in one sentence: app.yml's D26 step requires every site in seam_stamps.dart red in its log.
  Assumed: the app halves change only in this build, whose D26 runs are read. Reversible: yes.
  Blocks: nothing.

- G263 — node: n.loop — volatility: low — last_reviewed: phase-5
  The spec names no fate for a turn no model can be asked. An owner's messages whose inbound on its own (tool list, system rules, the inbound as filled to the line) passes every route's ceiling are taken at turn 0, answered by no turn; their rows are kept as received and the thread shows the failed "model" step. A message gathered with them in the same pause is taken with them. Loop.call names a route's failure other than the ceiling when one failed so; it is errCeiling only when the first route refused past its own ceiling, and any other failure leaves the messages untaken. The System health line that reads the newest failed model step shows this refusal as the model's last failure. Better approach in one sentence: the API refuses at the door a message whose words alone pass the largest route's ceiling, so the app shows it unsent rather than as a failed turn.
  Assumed: as built (server/loop/exchange.go errCeiling branch with Loop.alone; ownerBefore and refitGap read turn > 0; n.loop D103 to D107). Reversible: yes.
  Blocks: nothing.

- G264 — node: n.loop — volatility: medium — last_reviewed: phase-5
  An opening past every route's ceiling only by what came before it waits untaken, and each pass fails with the "model" step past the ceiling. What came before it is the newest sheet, which TP-02 step 6 and TP-05 say never folds and TP-08 says is never cut: a message of about 190K tokens the API accepted, then any reply. Every later message is gathered with the waiting ones, until a route that can take the opening answers them all in one turn. TP-T4 ("none exceeds the ceiling") and "the newest sheet never folds" cannot both hold here; nothing is dropped. Better approach in one sentence: at an opening that would pass the ceiling, read TP-T4's "folds what came before it" as taking the newest sheet too, as Loop.ceiling already does within an exchange (G106's reading).
  Assumed: as built (Loop.alone false, so nothing is taken; tests/loop/ceiling_test.go TestNewestSheetPastCeilingKeepsMessages, n.loop D107). Reversible: yes.
  Blocks: the agent answers nothing on that route until the owner picks a larger one.

- G265 — node: n.tools — volatility: low — last_reviewed: phase-5
  TestJobStoppedInItsStartReturns sweeps the stop across a job's start in 50 µs steps, from 0 to twice a whole `true` job's run on the box. The step and the factor are picked: the review's probe hung at stops of 1.2 ms and 1.6 ms, and the build box's at 200 µs, 350 µs, 450 µs and 1.2 ms, all inside one whole run and all hit by a 50 µs step.
  Assumed: a finer step or a wider window would find no other hang. Reversible: yes.
  Blocks: nothing.

- G266 — node: n.tools — volatility: low — last_reviewed: phase-5
  tools.Transport (fetch, search, the owner's MCP servers, the calendar feed) sets no proxy, so HTTP_PROXY and HTTPS_PROXY in the server's environment are ignored: a proxy dials on the client's behalf, where the connect-time DevTools check cannot see the address (net/http's ProxyFromEnvironment sends 0.0.0.0 and names that resolve to loopback to the proxy).
  Assumed: the owner's box reaches the web directly (the systemd user unit sets no proxy). Reversible: yes (a proxy could be allowed for hosts the check resolves first).
  Blocks: a box that can reach the web only through a proxy.
  Amended (2026-12-13): tools.Transport carries the sweep's `fetch` and `search` alone (G298); the owner's MCP servers and the calendar feed are gone (G306), and so is the DevTools port; it still sets no proxy (server/tools/builtin.go), since a proxy would dial where the connect-time public-address check cannot see.

- G267 — node: n.browser — volatility: medium — last_reviewed: phase-5
  Playwright MCP 0.0.86 bounds every host path its tools take (browser_file_upload, browser_drop, a filename to save to) to its working directory when the client names no roots (coreBundle.js checkFile, initializeServer; tools.ConnectMCP names none), and refuses file: URLs in browser_navigate and browser_tabs; Chromium refuses a page's own navigation to a file: URL. Box.Start runs it in a directory made empty for it, os.MkdirTemp(Box.Work, "playwright-mcp-") with Work the root's run/ (as backup's restore makes its temporary directory there), and removes it when the browser closes; the prefix and the place were picked. Before this the directory was the server's own, its home under its systemd user unit, holding plebian.service: the band could upload from there and save into it (tests/browser/files_test.go; n.browser D14 to D16). A server killed while the browser is open leaves that directory, with the snapshots and console logs saved into it, in run/; the next band cannot reach it. Playwright MCP inherits the server's environment, PLAYWRIGHT_MCP_ALLOW_UNRESTRICTED_FILE_ACCESS included were it set there; the agent's input sets no environment.
  Assumed: nothing of the server's is put into that directory, and the server's unit sets no PLAYWRIGHT_MCP_ variable. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-04): downloads no longer land in that directory: the guard sets every context's download behaviour (allowAndName into the profile's Downloads folder) before its pages run, overriding the behaviour Playwright MCP sets on contexts it makes (<working directory>/.playwright-mcp/traces and a saved copy .playwright-mcp/<name>), and puts each into the tools' outside folder (n.browser D17 to D20; G269).
  Closed (2026-12-13): The agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306), and with it Playwright MCP.

- G268 — node: n.proof — volatility: low — last_reviewed: phase-5
  A negative_check quotes its red as the run printed it: its <file>_test.go:<line> is the line as numbered in the tree, or the mutated copy, of its dated run, and later edits of the test file move the failure call without the record following (at a79f8de, 271 of 749 such citations no longer land on a failure call; each spot-checked message still stands in its file at another line). check.py holds that a negative_check exists and reads "seen red", and holds no line.
  Assumed: a record is evidence of its dated run; the kill test's name and the quoted message, not the line, find the failure call today. Reversible: yes (check.py could hold each quoted message to its test file).
  Blocks: nothing.

- G269 — node: n.browser — volatility: medium — last_reviewed: phase-5
  A download the guard puts is read whole into the server's memory and sent to the runner in one put job; the runner's wire (tools.Client.Do's json.Encoder, tools.Runner.Serve's json.Decoder) has no frame or body limit, and no spec names one. MaxDownload (server/browser/download.go, marked shortcut) is 64 MiB, picked: the ceiling the code already sets on a body read whole into memory (server/models/wire.go maxBody, server/feeds/calendar.go and server/ops/brief.go ReadAllLimit, server/firmware/firmware.go). It bounds one browser session, from the guard's Watch to the browser's close: one running sum (Guard.used) holds the bytes of the downloads kept and still arriving, each at the largest of its received and announced bytes heard; a download whose Browser.downloadProgress takes the sum past MaxDownload is canceled as it arrives (Browser.cancelDownload), and a completed one that would take it past is not kept, so one check bounds one download and the session alike; a canceled download stays in the sum, growing as it is heard to and not canceled again, until Chromium says its end (Chromium answers a cancel before it stops writing), and a download not kept gives its bytes back at its end; the reading says why a download was not kept. So the outside folder takes at most 64 MiB per session, whatever the page does: one page that set off 572 downloads of 16 MiB each, without a click, left 50331672 bytes (TestBrowseDownloadsSessionBound). The profile's Downloads folder holds at most what Chromium writes between two progress events past the bound (94 to 100 MiB of a stream sent at 100 MiB/s on loopback, TestBrowseDownloadsBounded), and the browser's copy of a download is removed once read for the put. The guard reads and puts one download at a time. A step waits for the task's downloads still arriving (every one begun since the task started) no longer than Playwright MCP waits for the responses to an action's requests when none is a navigation (5 s: waitForCompletion, @playwright/mcp 0.0.86 coreBundle.js:66336), and names those still arriving; the task's end cancels what still arrives and waits as long again for the ends Chromium says; a download Chromium completed is put whatever a later cancel says. A page-chosen name longer than the file system takes is refused by the runner's put with a reading, not shortened. A download set off while no browse task runs is put, while the browser stays open, and read by no task. What a released draft's request is answered with is read by nothing: browser_send closes the browser as Release returns, and the last live view closes it as it ends, unless a task, a live view or another held draft keeps it open; a download that answer sets off, or one still arriving then, is put only if it ends before the browser closes (the second review's probe: of 7 released POSTs answered with an attachment, 2 put and 5 lost). Nothing prunes the outside folder: sessions add to it, each within the bound.
  Assumed: no download the owner needs is over 64 MiB, and no session's downloads together are; a released request's answer is read by the site's effect alone, never by a download; Chromium keeps answering a cancel of a completed download with no event after it, and naming a download in progress <guid>.crdownload, as seen once in a test that was not kept (no probe under tests/probes/browser holds a download; prefab row 3 says which committed test shows which fact). Reversible: yes (one constant; upgrade: hand the runner the open file over its socket and drop the bound; for a released request, a wait for its answer and its downloads in browser_send before the browser closes).
  Blocks: a download over 64 MiB, or one that would take a browser session's downloads past 64 MiB; one that takes longer than the task that set it off; a download a released draft's request sets off, or one still arriving when the last live view closes.
  Closed (2026-12-13): The agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306), so no download is put.

- G270 — node: n.tools — volatility: low — last_reviewed: phase-5
  ship() (server/tools/library.go) writes the release's skills through plain paths: with library/ itself a symlink a run left there, it lays them, and removes folders of the same names, under the link's target. The library's read goes through one root and refuses a library folder that is a symlink, so the band then has no skills until the link is removed.
  Assumed: the release's own skills are its bytes, not outside words, so no outside bytes become a skill this way. Reversible: yes (ship through the same root).
  Blocks: nothing.
  Closed (2026-12-04): built: ship lays through one root on library/ taken only when it is the directory at its name (openDir: Lstat, opened as "<name>/.", SameFile), one name at a time, each file created new (O_CREATE|O_EXCL); a library/ that is a symlink gets nothing laid, there or where it points, and the lay is tried again at the next read; a non-directory at library/skills or at a shipped folder's name is replaced; a lay that fails answers with the library as it is (tests/tools/omi_test.go TestReleaseSkillsLaidThroughOneRoot, TestLayNeverHidesLibrary; n.tools D32, D33).

- G271 — node: n.tools — volatility: low — last_reviewed: phase-5
  The library read lists a folder and then opens each name in it, and runs are served at once, so the listing and the opens are not one moment: a folder a run renames while the library is read can be listed under its old name and its new one in that read. Nothing is followed (each open is one name under a checked directory), and the next exchange's read is of the folder as it then stands. TestSkillFolderSwapNotFollowed (server/tools/library_test.go) times a folder's swap for a link with renameat2 RENAME_EXCHANGE and skips where the file system refuses that call; the unit step's log names no skipped test, so a runner that refused it would show green on TestSkillFolderLinkNotRead alone, which holds the state a swap leaves.
  Assumed: a skill listed under two names for one exchange misleads no turn (both are the agent's own bytes, and `use` reads the folder as it stands when called); the CI runners' temporary folders take RENAME_EXCHANGE (ext4). Reversible: yes (a listing checked again after the opens; the unit step run with -json and its skips counted).
  Blocks: nothing.

- G272 — node: n.browser — volatility: medium — last_reviewed: phase-5
  The live view's reopening of the agent's page (n.browser D31–D33) has these limits. It holds the box's lock until the page has loaded or the view's request ends, so a browse task's start, browser_send and the loop's unheld path wait on it (seen in a probe not kept: a remembered page whose image never answers held Box.Guard for the 3 s until the client left, after which the browser closed and a new start succeeded; the app's dial sets no connect timeout). It GETs the kept address as it was, query and fragment included, so a one-time GET link is fetched a second time, and a page reached by a POST opens as a GET of its address. The address kept is the last http or https one a close read: a browser that closes on a blank or error page keeps the older address. While a sign-in's view holds a browser it started, the agent's live view shows a blank page. A restart of the server forgets the address (Box.last, marked shortcut).
  Assumed: pages reach their load event; the last web page the agent's browser stood on is the one the owner wants; a second GET of an address is a read (the guard's rule, D12). Reversible: yes (the reopening outside the lock behind a starting state; the address in the store).
  Blocks: nothing.
  Closed (2026-12-13): The agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306), and with it the live view.

- G273 — node: n.browser — volatility: low — last_reviewed: phase-5
  A browse task counts itself busy in a second hold of the box's lock after Box.Start returns (Browse.Run), so a StopIfIdle from elsewhere between the two (a live view closing, a released draft's send returning, a reopening that failed) closes the browser under the task before its first step. Read in the code, not seen in a run.
  Assumed: the task's first step then fails and is a failed step like any other (A04: a redline, the repeat held once). Reversible: yes (the task counted busy inside the start's own hold).
  Blocks: nothing.
  Closed (2026-12-13): The agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306), so no browse task starts.

- G274 — node: n.browser — volatility: high — last_reviewed: phase-5
  The browser closes by a kill of its process group (Chrome.Close), and Chromium writes its cookie store to disk only now and then. Seen once, by the builder of D31–D33 in a test not kept and not run again by its verifier: the cookies a sign-in in the live view set (one with no Expires, one with Max-Age) were gone when the next start opened the same profile at once, and both were there when it opened 35 s later. So a sign-in the owner makes in the live view and leaves within that time is lost at the browser's idle stop, and AG-04's "the profile keeps its sign-ins on disk" and PL-09's "sign-ins persist there" hold only for cookies older than Chromium's last write.
  Assumed: nothing (found on the v0.1.0 candidate, after the browser began to close between tasks). Reversible: yes (a close Chromium flushes its stores on, checked for cookies with and without an expiry).
  Blocks: a sign-in made in the live view lasting into the next browse task; no scenario of A01–A20 reads it.
  Closed (2026-12-04, wf/r18-keep 4e43684, f6719aa): Chrome.Close, every close the box makes, asks Chromium to exit (Browser.close) and waits within CloseWait (10 s, picked at f56821e for Close's wait after its kill) before killing its group; Launch starts with --restore-last-session after removing Default/Sessions*, so session cookies outlast a clean exit and no tab is restored. Kept across 3 restarts: cookies with Max-Age, session cookies, local storage (tests/browser/keep_test.go; n.browser D34–D37). The fault reproduced with a kill right after the set (all three kinds gone at the next start). StopIfIdle's close: median 22 ms by the kill, 64 ms now, over 12 closes each. A server stop is not such a close (G277).

- G275 — node: n.proof — volatility: low — last_reviewed: phase-5
  A server run concludes success while a scenario fails: its gate holds the proof's tests and A01–A03 (constitution), the acceptance jobs succeed whatever their scenarios say, and the status job prints each scenario's state and fails on none. A12 was fail on both architectures in the runs of five candidates (47264753751 on a79f8de, 47270217785 on 6ec4949, 47276358508 on 0dda19a, 47287183857 on 7c87145, 47293354878 on d44087e), four of which concluded success and were read as green; the release check refused the ask (status.py check: DISAGREE A12, n.proof D49), so nothing was released on them.
  Assumed: the release check is what holds a release to its scenarios; a candidate's states are read with status.py show after its run, not from its conclusion. Reversible: yes (the status job failing on a scenario the committed Status table gives pass and the run gives fail).
  Blocks: nothing.
  Amended (2026-12-13): A12 is retired (G310); the status job and the release check stand as described.

- G276 — node: n.browser — volatility: high — last_reviewed: phase-5
  Session cookies are kept by Chromium's --restore-last-session, whose tab restore is defeated by removing the profile's Default/Sessions and Default/Sessions_Encrypted before each start: file names seen on Chromium 158 amd64 in a test, not documented, read from no source (the build's proxy refused Chromium's source and the protocol's pages). If a Chromium names them otherwise, its start restores the last tabs and TestStartRestoresNothing goes red. CloseWait (10 s) bounds the clean exit and, again, the group's exit after a kill: the 10 s was picked at f56821e for the wait after the kill, from no source, and StopIfIdle can now hold the box's lock up to PageInfoWait + 2×CloseWait (about 21 s seen) for a Chromium that does not answer.
  Assumed: the release's bundle (Playwright's Chromium for amd64 and arm64) names those files the same (CI runs the test on both); a Chromium that exits when asked does so in well under 10 s (63–94 ms over 12 closes here). Reversible: yes (the box keeping the default context's session cookies itself over Storage.getCookies and setCookies, in a file of the profile's directory).
  Blocks: nothing.
  Closed (2026-12-13): The agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306), so no Chromium restores a session.

- G277 — node: n.browser — volatility: medium — last_reviewed: phase-5
  A stop of the server (its shutdown closes nothing of the box, and systemd sends SIGTERM to the unit's whole control group, Chromium included) or the kill of a Chromium that has not exited within CloseWait closes the browser without Browser.close, so what a site set shortly before it is lost. Seen in the verifier's test, Chromium 158 amd64: everything set just before a group SIGTERM was gone at the next start, and all of it was kept when the SIGTERM came 40 s after the set.
  Assumed: the browser is rarely open at a server stop (a task, a live view or a held draft at an update or a reboot). Reversible: yes (KillMode=mixed in the unit, and the server closing the box through Chrome.Close on its shutdown, within the unit's stop timeout).
  Blocks: nothing.
  Closed (2026-12-13): The agent's browser is gone: no path needs it, texts pair from pasted cookies (G304), and the update removes the browser's directories (G306), so a server stop closes no Chromium.

- G278 — node: n.loop — volatility: medium — last_reviewed: phase-5
  TP-08's sleep pass refits "the owner's usual time to answer the agent", and the Parameter schedule's "Stop window · lead" row says "Fit by the sleep pass". That fit is not built. Loop.window and Loop.Usual return the cold start's prior, core.Defaults.UsualGap (one minute), for every owner and every store. It feeds a standing step's stop window, a kept order's lead, the models' retry window, the calendar fetch's pacing and due window, mail's and texts' retries and the ops brief's poll; none of them reads the usual gap's fit, which can learn 0 (G197). The calendar's due window uses the prior's minute where the "Stop window · lead" row says a calendar entry comes due at the reminder set on it until the fit exists (server/feeds/calendar.go). No kill test holds the models' retry window apart from the whole window reading the fit (n.loop D110).
  Assumed: the prior until the fit is built; the fit would be the median gap from an agent reply's turn to the owner's next message, past ColdStart samples, in a settings row the sleep pass writes. Reversible: yes.
  Blocks: TP-08's refit of the owner's time to answer, on n.loop, n.models, n.feeds and n.ops.
  Amended (2026-12-13): The calendar fetch's pacing and due window and mail's retries are gone (G306); the prior still feeds a standing step's stop window (stub tools, G299), a kept order's lead, the models' retry window, texts' retries and the ops brief's poll.

- G279 — node: n.app — volatility: medium — last_reviewed: phase-5
  On the dock the level the Omi sends is the firmware's own: the last level read off the dock, held, or after a start on the dock the charging curve's reading of the voltage under charge (omi@2fd0a9d omi/firmware/omi/src/battery.c battery_soc_policy). Neither is the charge left (issue 3: 100, then 66, for a nearly flat pendant). The Omi page reads `live · charging` and draws no Battery row while the Omi charges; Battery returns with the first level off the dock. Not taken: the number beside charging, or in half ink as a secondary value.
  Assumed: no level while charging. Reversible: yes (app/lib/ui/admin.dart OmiPane's battery line).
  Blocks: nothing.

- G280 — node: n.app — volatility: medium — last_reviewed: phase-5
  Omi's app raises its low-battery alert for any level below 20%, charging or not (omi@2fd0a9d app/lib/providers/device_provider.dart initiateBleBatteryListener). Plebian skips levels sent while the Omi charges, since on the dock the level is the firmware's held one (G279): such a level neither tells nor lets the next drop tell.
  Assumed: skip while charging. Reversible: yes (the battery listener in app/lib/link.dart attachOmi).
  Blocks: nothing.

- G281 — node: n.app — volatility: low — last_reviewed: phase-5
  The link reports `charging` as null whenever no link is up, not the last status read, so an Omi out of range is never shown or read as charging.
  Assumed: nothing is known of an Omi that is not linked. Reversible: yes (postOmiState).
  Blocks: nothing.

- G282 — node: n.app_device — volatility: medium — last_reviewed: phase-5
  The Omi simulator (tests/fixtures/omi) serves no settings service, so every seam driver and the emulator run carry `charging: null`. The charging path is held by in-memory transport tests alone (test_omi_report_test, test_battery_low_test, test_firmware_update_test; MemTransport answers a subscribe to 19B10013 with the status, as the firmware's handler does) and the page's widget test.
  Assumed: MemTransport's read and notify of 19B10013 stand for the firmware's. Reversible: yes (the simulator serving 19B10013: READ, NOTIFY on a change and on subscribe, with a control endpoint).
  Blocks: the charging status across the real server and the emulator, on n.app_device and n.app.

- G283 — node: n.app_device — volatility: medium — last_reviewed: phase-5
  Whether the owner's Omi firmware serves the charging status (19B10013) and has battery_soc_policy is not verified: firmware 3.0.24 (omi@2fd0a9d) and Omi's app at f2f8bbc4 were read, the owner's pendant runs an earlier revision. A firmware without the characteristic reports null and the page reads as before. The firmware notifies the status from its CCC changed handler (transport.c:700-707), so the link reads it at every link; whether a subscribe that leaves the CCC unchanged (a bonded reconnect) is notified is not verified on a pendant, and the read covers it either way. The vendored 3.0.24 battery_guard.h says one reading below 3500 mV used to power the pendant off, even on the charger.
  Assumed: a null status is tolerated everywhere it is read. Reversible: yes (with Plebian's link released, the box's bluetoothctl or a phone's BLE scanner lists 19b10013 under 19b10010).
  Blocks: nothing.
  Amended (2026-12-08): the vendored battery_guard.h is the pin's, Omi_CV1_v3.0.26's (G290), the same bytes as 3.0.24's; battery.c, capture_mute.c and rtc.c are unchanged between the two tags, and what this entry read at 2fd0a9d reads the same at 23c002f, the charging status's CCC handler at transport.c:754-761 there.

- G284 — node: n.app — volatility: medium — last_reviewed: phase-5
  On the owner's phone the stage's shadows cannot be seen (issue 3). At the tuned light the conventions and PL-05 settle (hour 5.25, latitude 1, live clock and day cycle off, glass opacity 0, shadow colour 40%: twilight) a shadow adds a tint with no luminance, most of it then drawn toward the scotopic grey, on a floor at about 8% luminance: an OKLab difference of 0.002 to 0.008 by the build's port of Light.at and the shader's last lines, under the 0.02 taken as just noticeable. The design's reference runs its day cycle by default (docs/design/reference/App.dc.html, cycleDay), so its daylight tints show for half of each cycle; the same port gives 0.022 to 0.024 at hour 7 and 0.024 to 0.026 at noon where the rays cross a slab along its width or several stacked slabs (a 362 px path), 0.009 to 0.012 at noon through one slab's height (76 px), and at most 0.019 at hour 18. Which light the app uses (a fixed hour checked for shadows that show, the day's cycle, or the live clock) is the owner's choice; the tuned values are unchanged. A shadow shader that cannot load is now reported and the floor stays plain (n.app D29); no GPU has run the shader in the build (G067, G069), so a pipeline the phone's GPU refuses is not ruled out.
  Assumed: the conventions' tuned light until the owner chooses. Reversible: yes (app/lib/ui/kit.dart's light values).
  Blocks: shadows that show on a phone.
  Closed (2026-12-07, wf/r20-light f2f546c, e5e46b6, c77963f): the light was not an open choice. The owner's word (2026-12-07): "the rules and conventions for shadows have already been decided and can be referenced from the design artifact you were provided with". The live artifact's App.dc.html (version 1796144671-f943) is docs/design/reference/App.dc.html byte for byte (sha256 b9e7f8cc…2fda7db), and its data-props open it with cycleDay true: a day in 48 s from 05:00. Run with its own runtime in headless Chromium (WebGL on ANGLE, SwiftShader), its floor carries coloured shadows through the daylight hours and none that show at 05:15 or 21:00: its WebGL floor at 05:15 has 0 pixels a just-noticeable difference (0.02 OKLab) off the plain floor, at noon 461, 222 of them by tint alone. The app held the cycle off (G286) and stood at 05:15. Built: Look's defaults are the artifact's data-props, every one by name (n.app D39); the day cycles as the reference's frame() (D42, D49); at noon the default stage's composited frame shows 296 floor pixels tinted a JND or more exactly as the pass drew them, of 22939 shown, and 0 with an opaque floor drawn over the shadows (D45); at 07:00, 12:00 and 17:30 the floor's margins, which neither layout covers, have the artifact's WebGL lightness (median OKLab L 0.905, 0.917 and 0.936 in both) and its spread of tint. This entry's first reading (differences of 0.002 to 0.026 by the build's port) is superseded by those measurements. What a phone's GPU makes of the pass is G067; what the proofs do not hold is G287.
  Amended (2026-12-08): the count at noon is of the day it is read on, since the sun's path is the clock's date's, in the artifact as in the app: 296 was 2026-12-07's. The same test reads 270 on 2026-12-08, 2104 on 2027-03-22 and 5 on 2027-06-21 (largest OKLab difference 0.0213, against the 0.02 taken as just noticeable). The tests now read the sun on the WebGL capture's day, 2026-11-30 (app/test/flutter_test_config.dart): 358 tinted of 22939 shown, largest difference 0.0345. No device's rasteriser has shown the frame (G289).

- G285 — node: n.api — volatility: low — last_reviewed: phase-5
  GET /v1/setup's Omi card status reads "connected, battery N%" from the kept report whatever its charging status (server/api/setup.go Cards): the dock's held level while the Omi charges, and "battery -1%" before a level is read. No app screen draws that status; a reader of the setup cards (the agent's onboarding) sees it.
  Assumed: the Omi page and the omi skill's live state are where the battery is read. Reversible: yes (the card's status built as the Omi page's is).
  Blocks: nothing.

- G286 — node: n.app — volatility: low — last_reviewed: phase-5
  docs/design/conventions.md's "Tuned values to carry over" said "day-cycle off" where the design artifact's own data-props open it with cycleDay true (App.dc.html's one data-props attribute; the artifact's version 1796144671-f943 is the repository's reference byte for byte). The app was built from the conventions' word, held its light at 05:15 and showed no shadows (issue 3, G284). The owner's word (2026-12-07) is that the design artifact decides: "the rules and conventions for shadows have already been decided and can be referenced from the design artifact you were provided with". The conventions' item now reads "day-cycle on", and PL-05 describes the cycling light alone.
  Assumed: where the conventions' prose and the artifact's values differ, the artifact's hold. Reversible: yes (the conventions' word and Look's default).
  Blocks: nothing.
  Closed (2026-12-07, wf/r20-light f2f546c): look_test reads every data-prop of App.dc.html against Look's constructor by name, 13 of 13, so a tuned value that leaves the artifact's fails the build (n.app D39).

- G287 — node: n.app — volatility: medium — last_reviewed: phase-5
  What the proofs of the stage's light (n.app D39 to D50) do not hold, and the values picked for them. Picked: the just-noticeable difference 0.02 in OKLab (app/test/support/floor.dart), believed to be the JND of CSS Color 4's gamut mapping and not checked against the specification (www.w3.org is not reachable from the build box); the equation of time's largest value, 16 min 33 s, from astronomy and not checked against a source; rest()'s step and limit (pumpAndSettle's own, 100 ms and 10 min). Not held: the WebGL comparison takes its towers and its canvas from the capture, so the app's own tower collection and its frame's geometry are compared with the artifact's only by the floor's margins and by eye; one hour stands for each regime of light(), none at a boundary between two; the noon tests show that tinted shadows are there and reach the frame, and strength only past the JND (on the capture's day a pass at half its chroma shows 0 pixels tinted a JND, largest difference 0.0174, and fails them; the pixel comparison, D41, holds strength); the tests read the sun on one day, the WebGL capture's (2026-11-30), while the app reads the clock's date as the artifact does, and what its noon shows moves with it: on the chat screen 358 floor pixels tinted a JND or more on that day, 2104 on 2027-03-22, 8 on 2027-04-10, 6 on 04-20, 2 on 06-10, 5 on 06-21, 9 on 08-25, 4 on 09-05 (largest difference 0.0213 to 0.0239, against the 0.02 taken as just noticeable) and 964 on 2027-09-22; an independent check read 98 on 2027-04-01 and 2 to 17 on each of fourteen days from 2027-04-20 to 2027-08-25. So from early April (between the 1st and the 10th) into September (between the 5th and the 22nd) the noon of each cycle shows almost no tint on that screen, in the artifact's light as in the app's, and the noon tests, which ask for more than 0 tinted pixels, would pass there by a few pixels. The thin hour is noon's alone: through the daylight of 2027-06-21 the same floor shows 1392 tinted pixels at 07:00, 1745 at 09:00, 1089 at 11:00, 5 at 12:00, 161 at 13:00, 1028 at 15:00 and 243 at 17:00 (2027-08-05: 1568, 1685, 1453, 17, 250, 1558, 326; the capture's day: 2452, 2151, 421, 358, 1621, 936, 535), read once by a scratch test in a copy of the tree (2026-12-08); the suite reads noon alone; the cycle's zone is held in UTC, UTC+14 and UTC+5:45, the live clock's at every quarter-hour offset through a clock in that zone, and for the rest of a day on which a zone's offset changed the cycle's noon is off by the change, as the reference's is; Light.clock, the clock the light reads, is a test's alone to set by the analyzer's word (@visibleForTesting), as Look's constructor is; a slab's repaint with the light is proved at its painter, not in a composited frame (D47); the kill tests load the shader themselves, and main(), which loads it in the app, is run by no test (the emulator's tests build PlebianApp); the suite's screens, controls and motion tests hold the cycle (`tuned: still`), since pumpAndSettle cannot settle under its ticker, and only the cycle's own tests, the noon tests and one motion test (D48) run it; a widget drawn outside a Stage makes a new light listenable at each build (LightScope.of), which the app never does. The capture is made by hand (`node test/app/reference/webgl.js <runtime.js>`) with the artifact type's runtime, which is not the repository's to hold: its hash is in webgl.json, with Chromium's version and the renderer's name. The five PNGs are 640 KB, dither noise that does not compress.
  Assumed: the artifact's light, proved at five hours against its WebGL and at noon on the host's rasteriser, is the light on a phone; no device's rasteriser has shown it in a test (G289). Reversible: yes (each named above is one test or one constant).
  Blocks: nothing.

- G288 — node: n.proof — volatility: low — last_reviewed: phase-5
  When the working branch is merged to main is the build's call. The owner's word (2026-12-07): "You decide when a merge is needed. I will not". The rule taken: main is brought to each published release by a merged pull request once that release is confirmed (its files, checksums and signer, and the server run's scenarios, read), and nothing else goes to main. Done at v0.1.1: pull request 4, main at 69ac3f3. Done at v0.1.2: pull request 5, main at 24883b0 (the merge's release run built nothing, its probes run red on the firmware pin alone, G290). Done at v0.1.3: pull request 6, main at ceaa193, the same tree as the branch at 29121fc (the merge's release run 48048360084 built nothing; its probes run 48048360256 green on both architectures, the pin's probe among them). Of the merge's other runs on main, app 48048360007, demons 48048360000 and firmware 48048360098 were green and server 48048359982 was red on pi (bookworm) alone, in TestProcsReadProc: a race in that test (L0478), the same tree's server run on the branch (48048330595, on 29121fc) green. Done at v0.2.0: pull request 7, main at f43d92b, the same tree as the branch at e1c7efe (the merge's release run 49275870855 built nothing; its server run 49275870653 shows A01–A10, A13 and A15–A28 pass on both architectures; its app 49275870629, demons 49275870657, memory 49275870566, firmware 49275870525 and probes 49275870589 runs were green). The branch carries on from the merge's own commit. A merge cuts no release again: release.yml skips a tag whose release exists.
  Assumed: the owner reads main as the last published release. Reversible: yes (a later word of the owner's).
  Blocks: nothing.

- G289 — node: n.app — volatility: high — last_reviewed: phase-5
  No device's rasteriser has drawn the stage's shadow pass in a test. One test asked it of CI's emulator (app/integration_test/stage_light_test.dart at 6a3a74e: it loaded the shader as main() does, ran the default Look to the cycle's noon and read the shadow pass and the frame back), and the emulator was lost inside it both times it ran. In app run 47953005620 (f994296) its line was printed with a pass mark 39 s after its install but not counted: flutter test counted 3 passed of 4 and exited 1; in app run 47961793559 (6a3a74e), run last and by itself, the same 41 s after its install, 0 passed, exit 79; each time every adb call after it was refused (port 5554). The runner marks a test complete when its channel to the device closes, and the reporter then printed the test's line with none of the test's own: the line the test prints at the cycle's noon, before any read of pixels, did not reach the host. So the emulator was lost before that line reached the host, or the line was lost with the connection; which is not known. The skeleton and the device seam build PlebianApp without main(), which alone loads the shader (app/lib/main.dart, Stage.load), so they draw the cycling light, its gradients with it, and no shadow pass, and pass: the skeleton for 80 s in the first of those runs; the two probes draw no stage. What the lost test did that they do not: load the fragment program and draw it every frame (up to 24 towers in nested loops, one image a frame by Picture.toImageSync), and read pixels back. Which of those loses the emulator is not known. Its renderer is SwiftShader (-gpu swiftshader_indirect) under Flutter 3.50.1, whose engine takes Impeller's OpenGL ES on a known emulator in place of Vulkan (android_context_dynamic_impeller.cc); no line of the runs' logs names the renderer. G069 first recorded SwiftShader exhausting memory compiling this shader; flutter/flutter issues 197912 ("[Impeller] Gradients crash on SwiftShader's OpenGL ES (Android emulator, Google Play test devices)") and 192736 ("[Impeller][Android] Stock app kills the x86_64 Linux emulator on GLES since 3.44"), both open when read on 2026-12-08, report this emulator's process dying under Impeller's OpenGL ES on other drawing. None of these is shown to be the cause here. This entry's first text laid the loss on the read-back, taking the skeleton's 80 s for the shadow pass drawn every frame; the skeleton draws none. The test is removed and tests/seams/emulator.sh is v0.1.1's again. On a phone the released app's main() loads the shader, and a shader that cannot load is reported and leaves the floor plain (D29); issue 3 says only that the shadows do not appear, so whether the owner's phone compiles and draws the pass is not known from it. The first run asks it of that phone: `phone.shadows` (tests/probes/owner/first_run_checklist.md).
  Assumed: the loss is the emulator's software renderer's and not a fault a phone's GPU shares. Reversible: yes (the test stands in the repository's history at 6a3a74e).
  Blocks: knowing from a test that a device draws the shadows.

- G290 — node: n.firmware — volatility: medium — last_reviewed: phase-5
  firmware/omi.pin names Omi_CV1_v3.0.26 at 23c002f, moved from Omi_CV1_v3.0.24 at 2fd0a9d on 2026-12-08, once the pin's probe had turned red (probes run 47975050136 at v0.1.2's commit; Omi published no 3.0.25). What the tag changes under Plebian, each read in its source: the double tap's notification is twelve bytes (the code, then a marker naming the audio packet captured at the tap); while audio streams it is held behind that audio and sent from the audio thread once that packet has gone (button_audio_frame, two more tries 1 ms apart there), and with no audio, at the 2000 ms deadline and for its retries it leaves on a delayed work item (service_taps): first sent within 2000 ms, then tried again up to 3 times 100 ms apart on a busy or full link (button.c notify_double_tap, send_tap, notify_can_retry); the firmware asks a 45 to 60 ms connection interval and a 6 s supervision timeout (omi.conf); the advertised name is "Omi XXXX"; a powered-off pendant flashes dim green once when docked (dock_wake.c); the diagnostics service reports the installed bootloader's SHA-256 (19B10043; G291); the release build proves two clean MCUboot builds equal its policy's build hash and fails otherwise (build-cv1.sh). The patch was re-made on the tag's button.c, which the old one no longer applies to, and the host oracle given a clock and the delayed-work queue, without which its comparison with stock compared nothing at this tag (L0458).
  The long buzz says no phone was linked at the tap, not that the tap was lost: the patch decides at detection, and a tap queued for a link that then drops, or whose send the link refuses past its retries, or that finds the sixteen pending slots full, is dropped by the firmware with no buzz from either side. A tap made in the up to 6 s between the phone leaving range and the firmware declaring the link lost is such a tap. No buzz is not proof of a loss either: a tap that reached the phone as the link dropped is saved without its short buzz. The short buzz is the only sign at the pendant that a tap was saved; the ribbon shows the rest (PL-04). A buzz at the send's final failure would say more, and lies outside the double-tap branch the one change is held to.
  The app stamps a tap when its notification arrives, now behind its audio by up to 2 s and the retries. The marker names the audio packet the tap belongs to, which would place it exactly; the app does not read it.
  What the tests of it do not hold. The offline comparison with stock (MR-2) reads the harness's haptic, notify and power-off lines, not the firmware's state: a patch that also called notify_tap() offline stays green. The omi skill's sentences on the light's colours, the press during the dock flash, the dark undock, the bootloader gate and the stock-MCUboot advice are held as text beside their source construct, not in sense (L0459, L0460).
  The package's build at the tag is CI's alone (the firmware workflow runs Omi's image): firmware run 48006022214 at 267ff34 ran it through, two MCUboot builds each giving the policy's 6cfd4a70…cad1, the simulator gate on the patched tree (55 of 55 scenarios, 40 of 40 fuzz seeds), the stage and the JSON (prefabs.jsonl). Not shown by any run here: live audio at the interval the firmware now asks for, and Android granting it; a pendant.
  Assumed: the tag's wire as read is what a pendant on 3.0.26 speaks; the tap's time at arrival is near enough to the tap. Reversible: yes (the pin is one file; 3.0.24's patch and copies stand in the repository's history at b21037d).
  Blocks: nothing built; a test on a pendant.

- G291 — node: n.app_device — volatility: medium — last_reviewed: phase-5
  Plebian's firmware package goes only to a pendant whose installed bootloader, as the pendant measures it, is one the pinned tag's policy approves. No spec asks it; it is taken by default from Omi's documents at the tag: a CV1 pendant needs Omi's own MCUboot, on a stock MCUboot an image uploaded over Bluetooth "can appear invalid and be erased instead of installed", and Omi's documents recommend a wired reflash or a return for such a pendant, nothing over Bluetooth (omi/firmware/docs/cv1-bootloader.md, cv1-manufacturing-and-field-recovery.md "Fielded stock 3.0.21 units"; L0461). How it is held: the package's JSON names the policy's approved_boot_sha256 as "bootloaders" (firmware/meta.py, failing the build on a policy that names none, names anything but a SHA-256, or measures another region); the phone asks GET /v1/firmware?bootloader=<its link's measured digest> and the server answers the package, and each of its images, only to a digest the package names, every other request reading as a release that carries none, so an app that sends none (v0.1.2 and older, which the server's own update leaves in place) is offered nothing, and an offer it still shows from the release before fetches no image of this one (L0462, L0466); the app checks the answer's list again; an offer stands only on the link it was made on; the install starts from an offer that stands, and every write of the update asks again, in one place (Smp._request, held by dfu), so a drop or another Omi attached ends the update there, whatever link is up since (L0463, L0467); a link's setup that a drop fell in is set up again, so the digest held is the one read on the link up now; each image goes up only if it is as long as the offer says and its header, body and protected TLVs hash to the image the offer names; the image list that decides the update is asked only of the Omi still held, so another attached while the first restarts ends the update and has its own check; an SMP client holds one update at a time (L0469); an Omi let go ends the update's wait at once, one attached while the restarted one's list is in flight has its own check when the install ends, and a link's setup in flight is its own Omi's (L0471); a check asks its image list only on the link it began on and while no update runs, and the stored audio's sync begins only for the Omi still held (L0473); the mark of a failed install is kept per attached Omi and names the package, so a check the server does not answer does not lose it (L0475). Unknown is not eligible: no characteristic, a reading that fails a client check, a status other than measured, no answer within 3 s (Omi's app's own wait).
  What follows from it. A pendant on a revision before 3.0.26 has no such reading and is not the package's revision: it is offered nothing by Plebian. Whether Omi's own app offers it 3.0.26 is Omi's servers' decision, release by release: Omi's app sends the bootloader the pendant reports with its lookup, Omi's servers deny a release they guard to a request with none or with one the release does not list, and a release they do not guard is not held back by the bootloader, their other release rules (blocked, audience, rollout) deciding where it goes (backend/docs/firmware-loader-qualification.md: "Missing key preserves existing eligibility", "Qualification is necessary, not sufficient"; L0470); whether 3.0.26 is guarded is not readable from here, so nothing of Plebian's sends such a pendant to Omi's app for the update (L0468; the setup skill's line still did until L0472). The policy approves two loaders (the 3.0.19 build's, 6cfd4a70…, and the factory 3.0.7/3.0.8 one, c80cf2fd…): a pendant on any other is offered nothing. The reading is the pendant's own report. Omi's app also holds a release back for that pendant after an upload that did not install and shows the pendant as on its newest supported firmware; its message to contact support rather than update again shows only where the release is not held, on its rollback and developer flash pages (firmware_mixin.dart _verifyInstallation, firmware_update.dart holdsReleaseNotInstalled; L0474; firmware_update_hold.dart: "not a safety boundary: losing it (reinstall, another phone) costs one more harmless attempt"); Plebian shows Failed and offers again, one more upload to an approved loader. What a link's end can still let through is the one write already handed to the transport when it ended. A drop between the update's confirm and its reset shows Failed with the image already confirmed: the pendant swaps it in at its next restart, and the link after that finds it running the package. The TLVs after an image's hashed part, its signature among them, are compared with nothing by the app: the offer bounds their length and MCUboot checks them. The agent's live state does not carry the pendant's reading, so the agent cannot tell a pendant that runs Plebian's build from one whose bootloader is not named (the omi skill says so).
  Releases v0.0.2 to v0.1.2 offer their package (3.0.24) to any pendant on 3.0.24 with no such check, and 3.0.24 serves no reading to check: on a stock-MCUboot pendant their upload can be the one that is erased.
  What the tests of it do not hold. The 3 s bound on the identity read is shown on the in-memory transport only: on a phone universal_ble's command queue can hold the read to its own 10 s. The device seam's refusal leg (an unapproved loader, then an unread one) ran on the host; CI's emulator and arm64 runs are its other half (L0464). The update's guard is shown on the in-memory transport, which takes writes whatever its link: no radio has dropped under it. Of the round's new demons only n.firmware D21 has a patch under tests/demons that CI installs; the rest (n.api D24 and n.app_device D23 to D32 among them) were seen red by hand on copies of the tree, as their negative_check lines say; those lines name places in the test file as it stood at the run, and a test added above them moves them (an independent check of d3be167 found D23 to D26's a round stale, and one of 6d9061d a quoted answer, a missing failure and a timeout given as certain; all were run again for L0471, for L0473 and for L0475, and later tests go at the file's end). The setup skill's lines about Omi's app are held only to naming the omi skill (n.ops D38), not to saying what it says. The Omi page shows one **Failed** whatever the cause, and only while the Omi is linked and the server has answered its check (an offer stands only on a link, and is the server's answer): an Omi that does not come back after its restart shows no **Firmware** at all, as after an install that took, until it links again; the page's head, not live, is the difference. The agent's live state carries no cause: which case it is, the owner tells from whether the Omi restarted (its start buzz). A stored-audio sync already running for an Omi goes on if that Omi is let go mid-sync, until a request to it fails; the held Omi's own sync does not start meanwhile, and waits for its next link or the server's return. That the pendant drops a half-received SMP request when its link ends is read in its Bluetooth stack's source (Zephyr v3.7.99-ncs2: gatt.c disconnected_cb calls the subscription's change with 0, and smp_bt.c smp_bt_ccc_changed then drops the reassembly), not seen on a pendant.
  Assumed: Omi's policy at the tag is the right list, and a pendant's measured digest is its bootloader. Reversible: yes (one condition on each side of the seam).
  Blocks: nothing.

- G292 — node: n.proof — volatility: low — last_reviewed: phase-5
  The app's seam story fails when it runs in the ten minutes or so before the harness server's day turns. tests/seams/serve.sh gives the server America/Chicago unless PLEBIAN_TZ names another zone; a page cuts at 04:00 there (PL-03; 10:00 UTC in winter, 09:00 UTC in summer); the story moves the server's clock two minutes for each of its four owner messages (app/test/support/seam_story.dart say). Taps made before the cut are on the page before when the story reads GET /v1/today after it, and two tests fail: test_api_to_app_test.dart "the app's fixtures are the real server's shapes" (the fixture's taps, "which the server never sends") and test_app_to_api_test.dart "every call the screens made, sent to the real server as formed, is taken" (no tap quoted). Seen on 2026-12-08, on the tree of d385cea and on its repair alike: red in three runs begun between 09:50 and 09:59 UTC, green at 09:28 and at 10:02 with nothing changed. CI's app workflow runs the same drivers on the same harness (app.yml), so a push whose app run reaches them in that window is red for no fault of its commit. Left as it is for v0.1.3, whose push is made outside the window; taken by default: a red on those two tests is read against the clock before the code. A better form, in one sentence: the harness names a zone whose clock stands half a day from the cut when it starts, so no advance of the story's can reach it.
  Assumed: the window is the story's own advance (eight minutes) and its run time; no other seam driver moves the server's clock (seam_scenario.dart, the emulator's, does not). Reversible: yes (one line of serve.sh).
  Blocks: nothing.
  Closed (2026-12-08): built: serve.sh gives the server the zone the fixtures' program names for the server's own turn (fixture zone -cut 4h, clock.FarZone: the tz database's Etc zone whose hour as the harness starts is the turn's and twelve more), unless PLEBIAN_TZ names one, so the server starts half a day from the turn at every hour and no driver's run or advance reaches it (n.proof D99). The cause, read from the clock until then, was shown by choice: at 11:52 UTC with PLEBIAN_TZ=Etc/GMT+8 (03:52 there) the same two tests were red, and at 11:54 UTC on the harness's own zone the two files were green. An independent check of the repair (two readers, each finding tried by another) found the Go test read serve.sh's line and FarZone and not the program between them, and held nothing against the zone being named again after; the server under test's own page is now read against the moment serve.sh ran (app/test/seams/test_api_to_app_test.dart), and serve.sh names the zone once. It also found the same kind of window in A13 (G293) and nothing in the drivers, fixtures or workflows that leaned on America/Chicago. The emulator's drivers start the same serve.sh (app.yml); their run on the new zone is CI's. Read again after those repairs by two more readers: no fault found in the tests; one run cited in the records for a tree it was not on, corrected before the commit. Seen on CI at 0f5095d: app run 48059531096 green, the new seam test and the emulator's three drivers (skeleton_test, device_seam_test, platform_probe_test) among its tests; server run 48059531244 green, A01 to A20 pass on both architectures, TestProcsReadProc passing on pi (bookworm) and pi (trixie).

- G293 — node: n.proof — volatility: low — last_reviewed: phase-5
  A13 fails when it starts in the three minutes or so before the acceptance harness's day turns. The acceptance harness installs with America/Chicago (tests/acceptance/harness.go Zone), and its scenarios are written to hold whenever a run starts (PagesBetween; A13's late note takes a run already past midnight). A13's third night does not: the owner's entry steps fall about two minutes after t0 on two nights, the clock keeps its window at that offset into the page (server/loop/clock.go: the page's start and the offset), and the scenario looks at t0+48h+5m. Begun between about 03:55 and 03:58 there (09:55 to 09:58 UTC in winter, 08:55 to 08:58 in summer), the steps are at the end of one page and the look at the start of the next, whose window is a day on: no clock request comes in the 90 s the scenario waits, and entry_written_by_clock and entry_held_until_answered are red for no fault of the commit. Read from the code, and from the window rule run on those times, by the two readers of G292's repair (2026-12-08: due begun at 03:50, 03:54, 03:58, 04:01 and 12:00; not due begun at 03:55 and 03:57); no CI run is known to have met it. The jump from t0+47h past the window and the turn together is the scenario's: a box running through the night passes the window. Taken by default: A13 stays as it is, and a red on those two assertions is read against the clock before the code. A better form, in one sentence: A13 moves the clock past the turn before its first night when the turn is nearer than its own look.
  Assumed: the other scenarios hold at any start (A03 reads its reply after its advance; the readers found no other reading of today across a turn). Reversible: yes (one scenario's driver).
  Blocks: nothing.

- G294 — node: n.door — volatility: high — last_reviewed: phase-6
  How Claude proves to the door that the owner authorised it. Claude's custom connectors take OAuth, a static request header, or nothing (research 2026-12-12, claude.com/docs and support.claude.com). OAuth needs a sign-in page and metadata endpoints that answer a client nobody has authorised, and tokens Claude must keep refreshing.
  Assumed: a static header, `Authorization: Bearer <token>`: 32 bytes from crypto/rand, minted by a device-key-signed action, shown once on the phone, stored only as its SHA-256. A request without it gets no HTTP response. Nothing in it expires, so nothing is asked again; revoking ends it. A request with the token but another method than POST is dropped like any other, where the MCP transport would have a server answer 405; better form: let the stateless handler answer a tokened GET. Whether every plan's connector form offers the header field is a first-run check. Reversible: yes (one handler in front of the MCP server).
  Blocks: A25 on n.door; the first-run checks door.reach and door.connect on n.ops.
  Amended (2026-12-13): (a) the app drops the token when the Claude card is closed, Settings is left or a page is pushed over it (n.app D51), but not when the app goes to the background, so the owner can switch to Claude to paste it. (b) Flutter's Clipboard.setData cannot mark a clip sensitive (Android 13+ ClipDescription EXTRA_IS_SENSITIVE), so the system's clipboard preview may show the token after a copy; a copy through a platform channel with that flag would close it. Neither checked on a device.
  Amended (2026-12-14): the first-run checks are `door.public-443` and `door.connected` (tests/probes/door/first_run_checklist.md).

- G295 — node: n.door — volatility: high — last_reviewed: phase-6
  Claude gives a connector's tool call 240 seconds on claude.ai and the desktop app (support.claude.com, read 2026-12-12); whether progress notifications lengthen it there is not documented, and Duet's own limit is not stated anywhere. An agent exchange is one or more model calls and has no upper bound.
  Assumed: the exchange is never cut to fit. A caller that has gone leaves it running; it seals, and its reply stands in the thread for the next call. The same text arriving while its exchange is still queued or running attaches to that exchange, so a caller's retry is not a second message. Better form: MCP tasks, once Claude runs them in every chat. Reversible: yes.
  Blocks: A21 on n.door.
  Amended (2026-12-14): an exchange cut by a restart is ended by the next start at the newest turn (endInterrupted, server/loop/door.go); no door waiter survives the restart to read it, and the same text sent after the restart is a new message, since the exchange it opened has ended.

- G296 — node: n.door — volatility: medium — last_reviewed: phase-6
  An owner on Headscale has no Funnel (Headscale's feature list leaves it unbuilt), so the box has no public HTTPS name and Claude's connectors cannot reach it.
  Assumed: no door on Headscale; the card says so as a status. A reverse proxy or tunnel of the owner's own in front of the door's handler would serve, and is not built. Reversible: yes.
  Blocks: the door for an owner on Headscale, on n.door.
  Amended (2026-12-14): on Headscale the door's card reads FunnelDoor's refusal for the first capability the node lacks (server/api/funnel.go:38–41: HTTPSOff without the HTTPS capability, NoFunnel without the funnel one); inferred from the code, not run against a Headscale server.

- G297 — node: n.door — volatility: high — last_reviewed: phase-6
  What Claude's "always allow" attaches to, and what resets it, is not documented (research 2026-12-12; one open report says switching a connector off and on in a chat resets it). Whether Duet takes a custom connector from the owner's account and honours that choice is not stated on its page.
  Assumed: the choice is keyed on things the door can hold still: its URL, the server's name and version, the tool's name, schema, description and annotations. All are constants pinned by a golden test (`plebian`, version `1`, one tool `message` taking `text`), never the build's version, so an update, restart or deploy changes none of them. The tool is marked not read-only, not destructive and not open-world, which is what it is. A reset the owner causes in Claude itself (the open report) is outside what a fixed identity can prevent. Reversible: yes.
  Blocks: the first-run checks door.duet and door.update on n.ops.
  Amended (2026-12-14): the first-run checks are `door.unasked` and `door.allow-survives-update` (tests/probes/door/first_run_checklist.md).

- G298 — node: n.tools — volatility: low — last_reviewed: phase-6
  "The agent has no tool that sends a text or changes anything else outside the box" reaches further than the five parts named: `run` with a network, an MCP client and networked scripts can each change something outside.
  Assumed: they go too. `run` has no network in any turn; `use` is skills and local scripts; `fetch` and `search` are in the weekly sweep's band only, told apart by the sweep's own inbound kind, and refuse loopback, link-local, private and tailnet addresses. The mechanic keeps its networked job: it is not a tool and runs on a device-key signature. The sweep's turn holds fetched pages and a web read together, and a fetch there is a read, never drafted, so a page it read can name the next address and what the request carries can ride in a URL; better form: the sweep's request carries no strata or tail, or a fetch with outside words in view is drafted. Reversible: yes (the band is one list per turn kind).
  Blocks: A26 on n.tools.

- G299 — node: n.loop — volatility: low — last_reviewed: phase-6
  Tracer Paper's standing rule acts only on outside changes, and no registered tool is one.
  Assumed: the rule, the `standing` table, the grant in the loop and the draft tally stay as built with their tests on stub tools (Tracer Paper's rules are out of scope); the brief's Standing lane, the app's lane and grant circle and the signed `grant` action go, having nothing to show. A14 is retired. Reversible: yes (the surfaces return with the first outside-change tool).
  Blocks: nothing.

- G300 — node: n.loop — volatility: medium — last_reviewed: phase-6
  Which of the things fitted from the owner's messages are fitted to how and when the owner writes.
  Assumed: the usual gap, the time-to-answer samples, the re-tell signal that moves B and the typing-cost fits read the phone's messages only; the door's messages are the owner's for everything that reads meaning (closing a loop, settling, redo, the clock, naming, kept orders). A door message is told from a phone's by its device row, not by its text. Reversible: yes (one filter per fit).
  Blocks: A24 on n.loop.

- G301 — node: n.app_device — volatility: high — last_reviewed: phase-6
  How the app reaches the box with the Tailscale app off. pub.dev's `tailscale` (0.9.0) is pre-1.0 from an unverified publisher and keeps node keys in a store needing Android 12; `libtailscale` (1.2.0) needs Android 15; both pin a tsnet other than the box's.
  Assumed: the app's own Go library, the box's pinned tsnet built c-shared per ABI and loaded by dart:ffi: userspace, no VPN slot, interfaces fed from Kotlin, a unix socket in the app's private storage forwarded to the paired box, reached by every client through one `HttpOverrides` choke point that falls back to the OS route until the node runs. Joined by one login URL. minSdk stays 29. Reversible: yes (one connection factory).
  Blocks: A27 on n.app_device.
  Amended (2026-12-13): as built (app/tailnet, app/lib/device/tailnet.dart, app/lib/node.dart). The node forwards over its own netstack only (node.go forward, netstack DialContextTCPWithBind): tsnet's Dial sends an address no peer holds out through the phone's own network (tsdial UserDial, v1.106.1). There is one unix socket per target, named after the box's ip:port, and it exists only while the node can carry a connection there (backend Running, an interface up, a netmap peer holding the address that control does not report offline). With no socket listening, the choke point takes the OS route only where a phone VPN's routes (TailnetNetwork's reports) cover the tailnet address, and otherwise fails at once: the plan's unconditional fallback would send a request meant for the tailnet, bearer token included, in plain HTTP over whatever route the OS has. The choke point uses no proxy, for the same reason (an http_proxy in the environment would carry it in the clear). WebSocket.connect keeps one HttpClient for the process (dart:_http websocket_impl.dart's static _httpClient), so each socket gets its own client made through the overrides; a WebSocket URL without a port reaches the factory as port 0, read as the scheme's port. Status changes reach Dart through one blocking export, plebian_tailnet_wait (it returns when the status version moves), waited on by one isolate per process however many listen, since an isolate blocked in the library cannot be killed (Tailnet.waiters). n.app_device D33 to D36, D42, D45, D46.

- G302 — node: n.api — volatility: medium — last_reviewed: phase-6
  tsnet v1.106.1 runs no background certificate refresh for a Funnel-only listener (its refresh loop reads Web and TerminateTLS entries); a certificate is renewed when a handshake finds it due.
  Assumed: the server asks for the certificate itself on a tick it already has, so a quiet door's certificate never lapses, and a failed renewal is a status and one notification. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-14): as built (server/api/funnel.go): the tick is the page cut, Backup.Run calling Cut (server/ops/backup.go:245, main.go:652 sets Cut to Renew), which runs NodeChanged then renewCert; renewal follows tsnet's own margin, a third of the lifetime left (feature/acme/cert.go:249, renewalDuration = lifetime*2/3); CertPair has no timeout of its own; a failure is raised once by the setting door_cert_raised, which a close does not clear. n.api D28, D29.

- G303 — node: n.api — volatility: high — last_reviewed: phase-6
  A tailnet device key can carry an expiry the tailnet sets; no node can lift its own, and Tailscale's defaults could not be read from here (tailscale.com is refused by this build's network).
  Assumed: the server reads its own key's expiry and the phone node's from the network map; a finite one is shown as a date in Settings and told to the owner once through the notification, and stays open until it is gone. `/setup` has the owner turn expiry off for both devices at first connection (tailnet.expiry). Reversible: yes.
  Blocks: the first-run check tailnet.expiry on n.ops.
  Amended (2026-12-14): the first-run checks are `tailnet.expiry-off-box` and `tailnet.expiry-off-phone` (tests/probes/tailnet/first_run_checklist.md).
  Amended (2026-12-14): as built (server/api/funnel.go:163): the phone's node is a peer whose tailnet address the API has seen serve a request (Server.seen, in memory), so after a restart the phone's key expiry is read only after its first request; each key is raised once by the setting tailnet_key_raised:<node id>. NodeChanged runs on SelfChange or PeersChanged (server/api/tailnet.go:97, main.go:650). n.api D30.

- G304 — node: n.feeds — volatility: high — last_reviewed: phase-6
  Google Messages pairs only through a signed-in Google account now (QR pairing is gone upstream): cookies from a Google sign-in in some browser, then an emoji tapped on the phone. No path needs no browser at all; none needs the agent's. On the owner's box the link was never seen paired: it was installed without the browser, so the sign-in circle opened a view the server refused (L0435), and pushed pages drew blank on v0.0.7 (L0432); the pasted-cookies path was never recorded as tried.
  Assumed: pasted cookies are the connect path; the server re-pairs from saved cookies when the link drops and raises the emoji as a question; dead cookies tell the owner once; every reason the library gives reaches the card as a status. A sign-in inside the app's own web view is not built (whether Google allows it there is unknown). Reversible: yes.
  Blocks: the first-run check texts.land on n.ops.
  Amended (2026-12-14): as built (server/feeds/texts.go, messages.go, setup.go): the connect path takes pasted cookies as a Cookie header, a JSON object, or a cookie extension's JSON export (an array of name and value), URL-decoded, and names any of the six required cookies missing (400); with no cookies it re-pairs from the saved ones. The link re-pairs from saved cookies once when Google ends the pairing (404 at connect or ping, RevokePairData, GaiaLoggedOut), once at a start that finds it unpaired, and on the owner's request; never on a timer or a stream drop, which keeps both and is tried again (G328). The emoji reaches the card as status `emoji` with the emoji, and the owner once as a question. A re-pair the library refuses is told once and keeps the cookies; cookies Google refuses (bad credentials, a polling 401, no email in the config) are dropped, the pairing kept, the card reads `cookies ended` through restarts, one notification (G329). The card's words follow one rule (G330). A pairing saved takes the link over from the stream it replaces, by a generation under one lock.
  Amended (2026-12-14): the first-run check is `texts.lands` (tests/probes/texts/first_run_checklist.md).

- G305 — node: n.tools — volatility: low — last_reviewed: phase-6
  With mail gone nothing puts a file out for the agent, and poppler read only mailed PDFs.
  Assumed: put-out, its lookup argument and poppler go, and with poppler the last system package install asked for, so A01 installs none. The outside folder stays for the mechanic's clone. Attachments of mail already landed stay in blobs, open in the app, and are not opened by the agent. Reversible: yes.
  Blocks: nothing.

- G306 — node: n.ops — volatility: low — last_reviewed: phase-6
  What an update does with what a v0.1.3 box holds for the pulled parts.
  Assumed: once at first start, drafts waiting on a tool no band holds are released and never run, and the `mail` and `calendar` secrets are removed; the update removes the browser's directories (they hold a Google session); landed rows, blobs, feeds rows and files already in the outside folder stay; Playwright's system packages stay, as uninstall leaves packages. Stored openers and parts of pulled kinds still parse and render. Reversible: no for the removed secrets and directories (the owner re-enters nothing: no part reads them).
  Blocks: A28 on n.ops.
  Amended (2026-12-14): as built: the settling runs in the new server (ops.Settle, server/ops/pulled.go) only once `<root>/run/previous` is gone, at the start before the loop runs, else on the watchdog's tick (G332); a start that fails before that finds v0.1.3's drafts waiting, its secrets and its browser as they were. Settling empties the browser directory; `plebian update` removes `<root>/browser` and `<root>/.browser-stage` after the new server answers, and errors there are returned without a put-back. Update keeps bin, lib, config.json, both unit files and firmware under `<root>/run/previous` with kept.json (G331); the speech models are not kept (G227's stray-file reasoning: the unit names them by path; a put-back program reads its own pins at the next update). The commit to put back is the one the running server answers at /v1/version, never one read by running the root's binary as root. A release laid by root is root's. The approved-deploy path (DeployHelper) keeps and puts back bin and lib the same way.
  Amended (2026-12-14): the handoff has each pulled part come out with any system package only it needed. v0.1.3's install added packages through apt (the PDF reader for mail, the browser's libraries, fonts and display server) and kept no record of which; apt's history holds each run's command line and the packages it newly installed. The program still adds and removes no system package (A28 outside_untouched): telling that install's runs from the owner's own takes reading the history beside v0.1.3's source, which the setup skill's update step does in the owner's conversation, removing the `Install:` names of those runs only where apt's simulated removal names nothing else. Better form, not built: an install that records what it adds, so its update can take exactly that out by itself; no release adds a package now. A box updated without the skill (a deploy from the app) keeps the packages until the skill's update step runs.

- G307 — node: n.app_device — volatility: high — last_reviewed: phase-6
  What the app's own tailnet node costs the battery, and how much it adds to the APK, is not measured: this build has no phone.
  Assumed: acceptable while the node is held by the foreground service that already holds the Omi, uploads no logs, and wakes for Plebian's traffic and network changes only. Reversible: yes (the OS route still works with the Tailscale app on).
  Blocks: the first-run check tailnet.battery on n.ops.
  Amended (2026-12-13): the stripped linux/amd64 library is 19,005,504 bytes (app/tailnet/build.sh linux). The three Android libraries as app CI built them (run 49165982557 on 49fdc3e, app/tailnet/build.sh android): arm64-v8a 17,198,320 bytes, armeabi-v7a 16,422,712, x86_64 18,489,712, together 52,110,744 bytes in the debug APK, uncompressed as the build lays native libraries. A phone installs one ABI's. The battery cost stays unmeasured: the build has no phone.

- G308 — node: n.loop — volatility: medium — last_reviewed: phase-6
  The loop gathers the owner's messages that arrive within the usual gap into one exchange. A door call has to be answered in the call.
  Assumed: a door message opens its own exchange at once, never gathered with a phone's messages or another call's; calls queue in arrival order. Reversible: yes.
  Blocks: A21 on n.loop.
  Amended (2026-12-14): arrival order as built (2e326bc; server/loop/loop.go step): among the messages ready, they open in arrival order. A door message is ready at once and opens alone, ahead of a phone batch still in its pause. A phone batch whose pause has passed opens with only its messages older than the oldest waiting door message; those after it open after the door message. Once an exchange opens, whatever still waits is looked at again at once (next is now), so a door message queued behind another waits no pause of the phone's; n.loop D113, D128, TestMessagesOpenInArrivalOrder. Tension kept: jobs.go arrivedSince counts every untaken owner message, a door row included, so a door call arriving while a call runs makes that call a job (AG-01) as a phone's message would.

- G309 — node: n.door — volatility: low — last_reviewed: phase-6
  The MCP transport says a server must validate Origin against DNS rebinding.
  Assumed: the token decides alone. A browser page cannot set the Authorization header across origins without a preflight the door never answers, and a request without the token gets no response whatever its Origin. Reversible: yes.
  Blocks: nothing.

- G310 — node: n.proof — volatility: low — last_reviewed: phase-6
  The intent predicate's revision: A01, A08 and A10 re-grounded on what remains; A11, A12 and A14 retired, their ids not reused; A21 to A28 added for the door, the bands, the app's own tailnet node and the update from v0.1.3.
  Assumed: what needs the owner's account, phone or tailnet is a first-run check `/setup` records, not a scenario: the door reached on 443 from the public internet, connected from Claude, used from Duet unasked, the choice surviving an update, a text landing from the real phone, the Omi landing with the Tailscale app off. Reversible: yes.
  Blocks: nothing.

- G311 — node: n.door — volatility: low — last_reviewed: phase-6
  A Funnel name is public by construction: anyone can complete a TLS handshake with the box, and the name is in certificate transparency logs.
  Assumed: accepted; past the handshake a client without the token gets nothing from the door, and the listener exists only while a door is authorised. Go's HTTP server answers 400, 431 or 505 by itself to a request it cannot parse, before any handler runs; the door speaks HTTP/1.1 only, tsnet's Funnel listener offering no ALPN. Funnel's availability, limits and status on the owner's Tailscale plan, and that a Funnel name resolves to a public IPv4 address Claude accepts, could not be read from here and are the first-run check that the door is reached on 443 from the public internet. Reversible: yes (revoke closes the listener).
  Blocks: nothing.
  Amended (2026-12-14): what net/http answers before any handler, read in its source and not run: 400, 431 and 505 for what it cannot parse, 417 for an Expect other than 100-continue, 501 for a Transfer-Encoding it does not take, and a plaintext 400 to a plain-HTTP request on the TLS port. What gets no response at all (the security review's TestSecRaw, 26 raw requests, in a scratch copy at ec39025): no token, a wrong, revoked or device token, other paths or methods, Upgrade, h2c, the HTTP/2 preface, chunked with Expect: 100-continue, HTTP/1.0, absolute-form targets, a Host naming the API, and pipelined requests. n.door D21.
  Amended (2026-12-14): an unauthorised client gets nothing from net/http either. The door is served by door.Serve alone, through a gate on the listener that reads each connection's first request head with http.ReadRequest (which writes nothing), bounded by http.DefaultMaxHeaderBytes and the head deadline, and hands the connection to net/http only when the door serves that request; so the 400, 417, 431, 501 and 505 net/http answers by itself, and its 400 to plaintext on the TLS listener, reach no client without the token (n.door D36 to D38). A revoke closes every connection the revoked door admitted before the revoking call returns: the store's revoking write calls the door (store.OnRevoke), with no timer and no polling, so those answers reach no revoked client on a kept-alive connection either (n.door D39 to D41); between the write's commit and that close, one store read and a lock, such a connection is still open. What remains: the TLS handshake, which crypto/tls writes to whoever connects (the certificate, and an alert on most failed handshakes; plaintext on the TLS port gets no byte); and net/http's own answers to a malformed request later on a connection the open door's token opened, to that client alone.

- G312 — node: n.api — volatility: low — last_reviewed: phase-6
  tsnet uploads the client's own diagnostic logs to Tailscale by default, on the box since it joined a tailnet.
  Assumed: left as built on the box; off in the app, where each upload would wake the radio. Better form: off on both, one setting. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-13): in the app the node's log upload is off: app/tailnet/node.go calls envknob.SetNoLogsNoSupport() before the node starts, held by app/test/app_device/test_tailnet_state_test.dart "the node starts with log upload off" (n.app_device D39, seen red). On the box it stays on as assumed: the server under test's tsnet, joined to A27's test tailnet, was seen dialling log.tailscale.com:443 (2026-12-13, refused by the build box's proxy).

- G313 — node: n.app_device — volatility: medium — last_reviewed: phase-6
  The app's foreground service starts with nothing opened: BootReceiver (app/android/app/src/main/kotlin/org/plebian/app/BootReceiver.kt, not exported) takes BOOT_COMPLETED and MY_PACKAGE_REPLACED and starts LinkService (type connectedDevice), which holds the engine, the Omi link, the server link and the node. Both broadcasts are exemptions from the limits on starting a foreground service from the background, and connectedDevice is not among the types Android 15 forbids a BOOT_COMPLETED receiver to start (dataSync, camera, mediaPlayback, phoneCall, mediaProjection, microphone; developer.android.com as BootReceiver.kt cites it, not fetched again). LOCKED_BOOT_COMPLETED is not taken: the app's state and the secure vault need the user unlocked.
  Assumed: the receiver starts LinkService on every boot and every update, on an unpaired phone too, which then shows the ongoing notification with nothing linked. A start the platform refuses (ForegroundServiceStartNotAllowedException, an IllegalStateException) is caught, so it cannot crash the app at every boot; the server's silence watch is the backstop until the owner opens the app. A SecurityException (a connectedDevice prerequisite missing) is not caught; the prerequisite relied on is CHANGE_NETWORK_STATE, granted at install. None of it has been compiled or run on a device or an emulator. Reversible: yes (one receiver).
  Blocks: n.app_device D38 on a device; the first-run check that the Omi lands with the Tailscale app off, on n.ops.
  Amended (2026-12-14): compiled and installed on the emulator: app run 49205894822 at 38fb4b2 (job 151374052502) built the debug APK with the receiver and the service and ran the integration tests on it. No test restarts the emulator or replaces the package, so the receiver's start at boot and at an update is still run nowhere.

- G314 — node: n.app — volatility: medium — last_reviewed: phase-6
  The box and the phone update separately, so for a while one is ahead of the other.
  Assumed: either order works for everything that remains: the server lists the setup cards, a route that is gone answers as any unknown route, and new event fields are additions an older app ignores. The older app's mail, calendar and browser surfaces show nothing. Reversible: yes.
  Blocks: nothing.

- G315 — node: n.proof — volatility: low — last_reviewed: phase-6
  The probes workflow's in-use job keeps `timeout-minutes: 120`, whose only ground was the mail probe (a year of mail landed twice); that probe is gone.
  Assumed: the number stays until a probes run of the remaining in-use probes gives their durations to fit it from. Reversible: yes (one line of probes.yml).
  Blocks: nothing.

- G316 — node: n.app_device — volatility: low — last_reviewed: phase-6
  The node's tailnet hostname is deviceName() (app/lib/services.dart: the platform's name and Platform.localHostname), the name the phone also gives the box at pairing. On Android localHostname is usually `localhost`, so a phone's node joins as `android localhost` and two phones, or a re-install, look alike in the tailnet's admin console. No spec names the hostname.
  Assumed: accepted for one owner with one phone. Better form: `plebian-` and a short form of the device key's fingerprint, which needs the signer in PhoneNode. Reversible: yes (one argument of the node's start).
  Blocks: nothing.

- G317 — node: n.app_device — volatility: low — last_reviewed: phase-6
  On Android, when the noBackupDir channel gives no directory (it fails, or answers nothing), PhoneNode.install makes no node: the choke point alone, and nothing to join.
  Assumed: no node rather than a node in a temporary or cache directory, so the node's key is never kept where a backup restores it on another phone or a cache clear loses it. Reversible: yes.
  Blocks: nothing.

- G318 — node: n.app_device — volatility: low — last_reviewed: phase-6
  Off Android (the host's tests) there is no no-backup directory and no library: PhoneNode.install puts the choke point's socket directory in a new temporary directory (a commented shortcut in app/lib/node.dart).
  Assumed: the app runs on Android only, so only tests take this path. Reversible: yes.
  Blocks: nothing.

- G319 — node: n.app_device — volatility: medium — last_reviewed: phase-6
  The join waits on the node's first status that is Running or carries a login URL with no bound (PhoneNode.join, a commented shortcut): a control server that never answers leaves the press waiting until the next press, which starts again.
  Assumed: no number for the bound has a source; the status row shows the node's state meanwhile. Upgrade if a press must end on its own. Reversible: yes.
  Blocks: nothing.

- G320 — node: n.app_device — volatility: medium — last_reviewed: phase-6
  Until TailnetNetwork's first report reaches Dart (org.plebian.app/network, sent at once when the app starts), the choke point holds no phone VPN routes, so on an updated phone still on the Tailscale app and not yet joined, the first calls to the box's tailnet address fail at once until the report arrives.
  Assumed: the link retries, so this costs a retry and loses nothing. Not measured on a phone. Reversible: yes.
  Blocks: nothing.

- G321 — node: n.app — volatility: low — last_reviewed: phase-6
  Settings → Claude offers its connect circle only while the door card carries no URL and its revoke circle only while it carries one (by the URL, not the status word: a door open with its listener down shows its URL and the revoke circle). From the phone a new token is therefore a revoke, then a connect; the server's open while a door is open (revoke and a new token) is reached by no circle.
  Assumed: two circles that each do one thing, as conventions.md's Claude card draws them. The URL row shows the open's answer until the card is fetched again, then the card's URL. Reversible: yes.
  Blocks: nothing.

- G322 — node: n.app — volatility: low — last_reviewed: phase-6
  The wire shape the server and the app built to put `via: "door"` on the owner's door message and on the agent's replies in that exchange, and said the app labels both; docs/plebian.md PL-01 and conventions.md label only the owner's message.
  Assumed: the docs' reading is built: sourced() (app/lib/ui/kit.dart) labels a message only when it is via the door and from the owner; the server may keep `via` on the replies. The label goes at the end of the STAMP line: `07:02 · CLAUDE` on the day page, after the date in the thread, whose STAMP line carries one. Reversible: yes (one condition).
  Blocks: nothing.

- G323 — node: n.proof — volatility: low — last_reviewed: phase-6
  A27's waits: the proof of no OS route (a plain GET of the version at the box's tailnet ip:port, on a socket of its own on the emulator, its connect and its answer each bounded by 60 s, and with no proxy on the box's host, bounded by 60 s in all; G343), the wait for the node to run after the join (60 s) and serve.sh's wait for the box's tailnet address when TAILNET_CONTROL is set (60 s, counted from the server's start and covering the sign-in; on timeout it prints serve.log and fails) are each tests/acceptance/tailnet_test.go's joinWait, the 60 s the harness allows the server for any reaction. The story's own waits are the skeleton's.
  Assumed: an emulator on a CI runner joins within the harness's reaction bound, and a GET at the box's tailnet address that nothing answers as the box ends within it; a red that is only slowness shows as a timeout. Reversible: yes (one constant each).
  Blocks: nothing.

- G324 — node: n.proof — volatility: low — last_reviewed: phase-6
  A27 signs the phone's node in through an opener the test hands to PhoneNode.install: a GET of the login URL from the test, as a browser's request would be (app/tailnet/internal/testnet serves /auth/ for it, cmd/testnet -auth). No browser on the emulator is driven.
  Assumed: the browser's part of a sign-in is that request; whether a phone's browser opens an http login URL from the join method (ACTION_VIEW) is not checked anywhere. Reversible: yes.
  Blocks: nothing.

- G325 — node: n.proof — volatility: low — last_reviewed: phase-6
  The test tailnet's DERP region lists 127.0.0.1 and then the -host name (10.0.2.2 on the emulator), relying on derphttp dialling a region's nodes in order, so the server on the host and the phone on the emulator reach one relay at the addresses each can reach.
  Assumed: the order holds at tailscale.com v1.106.1; a loopback alias for 10.0.2.2 on the host would serve too and is not used. Whether the node joins over it on the emulator (its interfaces, DERP via 10.0.2.2, STUN through the emulator's NAT) is unproven until A27 runs there. Reversible: yes.
  Blocks: A27 on n.proof.
  Amended (2026-12-14): A27 ran on the emulator in app run 49205894822 at 38fb4b2 (job 151374052502): the node joined the test tailnet and its seven checks pass (app_joined_by_itself, app_network_reaches_node, app_paired_through_node, app_server_is_commit, app_reply_drawn, app_heard_row_landed, app_no_os_route). Which of the relay's two addresses and which path (relay or direct) carried it is not read.

- G326 — node: n.app_device — volatility: low — last_reviewed: phase-6
  When the node starts is not specified. As built (app/lib/node.dart): at the app's start only if its state directory exists (it joined before), otherwise when the join circle is pressed; a press while a node of another configuration runs stops that node (its state kept) and starts it with the control server asked for; the control server is kept in the secure vault under `control` and fills the Control field.
  Assumed: a phone that never joined starts no node and reaches the box as before (the OS route under a VPN's routes). Reversible: yes.
  Blocks: nothing.

- G327 — node: n.app_device — volatility: low — last_reviewed: phase-6
  The tailnet row's word from the node's state is not specified past conventions' four words. As built (tailnetWord in app/lib/ui/admin.dart): a key expiry not after now reads key expired, first; Running reads joined; Starting or NeedsMachineAuth (waiting on the tailnet admin's approval) reads joining; anything else not joined. The Control field and the join circle show while the word is not joined or key expired.
  Assumed: an expired key is told before the state the node reports, and a node waiting on approval is joining, not to be joined again. Reversible: yes (one function).
  Blocks: nothing.

- G328 — node: n.feeds — volatility: medium — last_reviewed: phase-6
  When the texts link re-pairs from saved cookies, and how often. Nothing specifies a count; mautrix-gmessages, the library's own bridge, re-pairs on its own logic.
  Assumed: one re-pair per drop that Google ends (a 404 at connect or ping, RevokePairData, GaiaLoggedOut), one at a start that finds the link unpaired with cookies saved, and one on each owner request (POST /v1/setup/texts with no cookies); a stream that ends any other way keeps the pairing and is tried again after the backoff. A re-pair the library refuses is told once on the card and by one notification, keeps the cookies, and is not tried again until a start or the owner asks. A re-pair yields to a pairing the owner starts. Reversible: yes (messages.go's again(), texts.go's Run).
  Blocks: nothing.

- G329 — node: n.feeds — volatility: medium — last_reviewed: phase-6
  What a re-pair does with cookies Google refuses. mautrix-gmessages keeps them and asks again.
  Assumed: bad credentials, a polling 401 or a config with no email drop the saved cookies and keep the pairing; the card reads `cookies ended` through restarts and the owner gets one notification, since asking again with the same cookies cannot succeed. Other divergences from mautrix-gmessages kept: a ping each minute rather than twenty, no aggressive reconnect (G175), no HackySetActiveMayFail, no override login, the default transport cloned so the proxy environment holds, GaiaLoggedOut ends the pairing whatever HasOtherGaiaPhone says, a polling 404 stays a temporary listen error. Reversible: yes.
  Blocks: nothing.

- G330 — node: n.feeds — volatility: low — last_reviewed: phase-6
  The texts card's words. Conventions give no list for a feed's status.
  Assumed: fixed words where the link names the state (`emoji`, `cookies ended`); otherwise the library's own words by one rule (why() in messages.go: the innermost error's message, or Google's message in a request error, cut at the first sentence, lowercased, its full stop dropped; an event with no error is its type's name in words); a passing state (the browser or the phone not answering, a listen error) stays until what clears it arrives; a failed ping is shown only from the second in a row (ErrorCount above 1, as mautrix-gmessages does), since one lost ping recovers on its own. Reversible: yes (two functions).
  Blocks: nothing.

- G331 — node: n.ops — volatility: low — last_reviewed: phase-6
  Where an update keeps what it may put back, how long it waits, and in what order it restarts.
  Assumed: `<root>/run/previous`, on the root's filesystem, with kept.json (the paths, the commit) written last, so a record means every file is kept; a later update that finds the record puts it back first and keeps again (an update cut off after its swap); a run/previous with no record (v0.1.3's own deploy rollback leaves one) is discarded. The wait for the new and the put-back server is 60 s, the unit's WatchdogSec. A put-back restarts the runner, then the server. The commit to wait for is what the running server answers at /v1/version; a root with no server answering keeps "" and any answer counts as back. Reversible: yes.
  Blocks: nothing.

- G332 — node: n.ops — volatility: low — last_reviewed: phase-6
  When the new server settles what v0.1.3's pulled parts left, given that the keeper removes run/previous only after the start is confirmed.
  Assumed: at the start, before the loop runs, when run/previous is absent; else on the watchdog's heartbeat tick, a tick the server already has, until it has run once. In the interval an owner's word that repeats a draft of a tool no band holds reaches the loop's own answer for a name outside the band, `no such tool`: the draft settles failed, with its tally and its time-to-answer sample, and nothing runs. Reversible: yes.
  Blocks: nothing.

- G333 — node: n.ops — volatility: medium — last_reviewed: phase-6
  First-run ids the node file did not list, and the door's public check.
  Assumed: `door.texts` (PL-08: a question through the door answered from a real text), `tailnet.battery` (G307) and `box.update-in-place` (the owner's own update over v0.1.3, which A28 stands for in CI) are asked; `omi.away` is retired, not reworded, since ids are never reused; a record whose id no step asks is history. `door.public-443` passes on the door's URL resolving to public IPv4 only and curl's `000`, `Empty reply from server`, exit 52 on both the door's path and the API's without the token. The skill has the agent read Tailscale's pages for HTTPS certificates and Funnel at first run rather than state their steps, and asks the owner what Claude's connector form offers. Whether a tagged box needs its tag in the `funnel` attribute's targets is inferred, stated as what to check. Reversible: yes.
  Blocks: nothing.

- G334 — node: n.proof — volatility: low — last_reviewed: phase-6
  Where A28's box clock stands when v0.1.3 starts on the fixture's state. Nothing specifies an instant: v0.1.3 holds a waiting draft for a day until its pool fits a line (TP-07), so a clock a day or more past the turn that showed the drafts lets v0.1.3 release them at its first turn, before any update runs.
  Assumed: an hour after the fixture's last sealed turn (the manifest turns' last `at`), read from the manifest. Any instant after that turn and inside the day v0.1.3 holds a waiting draft would do; the hour is the same step tests/ops/v013_test.go TestV013SettledOnFirstStart takes past the fixture's clock end. Reversible: yes (a28_test.go's clock set).
  Blocks: nothing.

- G335 — node: n.loop — volatility: low — last_reviewed: phase-6
  Which held entry lines an owner message can settle by retracing. TP-09's Plebian binding says a line is settled by a message that retraces it; nothing says how old a line a message may retrace.
  Assumed: TP-01's own reach, the one covering applies to every other line: a message retraces the held lines of the entries laid fewer than SleepTurns turns before its turn and those of the entries laid at the newest entry's turn however old. A line held past both is settled only by a quote, which settles it by id whatever its age. No new parameter; the read is one range of entry_lines(turn), so it does not grow with the lines held outside that reach (n.loop D129 to D132, n.store D22). Migration 20 carries the turn: no released store is at schema 20 or later (v0.1.3's is 17, as tests/fixtures/v013 holds it), and a store an unreleased build between c737f63 and c9c4a63 left at schema 20 or 21 has no turn column and fails at open with this program. Reversible: yes (one query and one column).
  Blocks: nothing.

- G336 — node: n.door — volatility: medium — last_reviewed: phase-6
  How many door calls, connections and idle connections the door holds at once, and for how long. Neither the MCP transport nor Claude's connector documentation states a figure.
  Assumed: no bound on concurrent calls or connections and no idle timeout (door.Serve's http.Server sets ReadHeaderTimeout alone, the 30 s head bound server/api/door.go hands it, as the API's own listeners; the gate reads a first request head under the same bound and at most http.DefaultMaxHeaderBytes, net/http's own default); a call waits on its exchange for as long as the caller stays (G295). Only a bearer holder can open a call, and a connection whose first request lacks the token is closed at the gate before any body is read. Reversible: yes (http.Server fields and a semaphore).
  Blocks: nothing.

- G337 — node: n.api — volatility: low — last_reviewed: phase-6
  What a signed open does while a Funnel listener is coming up. tsnet's ListenFunnel waits on the node's Up with no deadline of its own (tsnet v1.106.1 tsnet.go:1625; the code comment cites :1624).
  Assumed: doorSync holds doorSyncMu across FunnelDoor, outside doorMu, so a signed open, NodeChanged and Renew wait behind a listener being opened, while the setup card and a signed close (doorMu only) do not; the listener is installed only after the store is read again under doorMu (07db624). Reversible: yes (a deadline on the open's context).
  Blocks: nothing.

- G338 — node: n.door — volatility: low — last_reviewed: phase-6
  What the door answers to a JSON-RPC batch. MCP 2025-06-18 and later drop batching; earlier revisions allowed it, and the SDK takes a batch below 2025-06-18 or with no version header.
  Assumed: a body whose first character after whitespace is `[` is answered 400 before the SDK sees it, at every revision, so one request carries one message (n.door D22). Reversible: yes (one check in ServeHTTP).
  Blocks: nothing.

- G339 — node: n.door — volatility: low — last_reviewed: phase-6
  How large a door request body may be. MCP states no limit; the SDK's own is 4 MiB.
  Assumed: store.MaxBody (1 MiB, server/store/blobs.go:105, a number the store already holds for every body the API takes, itself uncited), answered 413 Content Too Large (RFC 9110 §15.5.14) past it, before the SDK reads. Reversible: yes (one constant).
  Blocks: nothing.

- G340 — node: n.loop — volatility: low — last_reviewed: phase-6
  What the door's caller is shown when an exchange fails before any tool step names the failure.
  Assumed: the failure is emitted as one step with tool `model`, state `failed` and the error's text as summary (modelFailed, server/loop/door.go:36), so the call's isError result carries the step shown; a stop emits no step (e407907, n.door D25). Reversible: yes.
  Blocks: nothing.

- G341 — node: n.loop — volatility: low — last_reviewed: phase-6
  What a wait reads when it arrives after the ceiling refused its row, the failure having been told only to waiters present at the time.
  Assumed: exchangeOf reports a row whose turn is 0 (refused past the ceiling) as failed with the generic ceiling text (errCeiling, "past the ceiling", server/loop/exchange.go:480), not the refusal's own words. Reversible: yes (keep the failure with the row).
  Blocks: nothing.

- G342 — node: n.door — volatility: high — last_reviewed: phase-6
  Which MCP revision the door speaks with Claude. Claude's documentation does not state the revision its connectors send.
  Assumed: the door serves the revisions the pinned go-sdk v1.8.0 negotiates (2026-07-28, 2025-11-25, 2025-06-18, 2025-03-26, 2024-11-05; an unknown one is answered with 2025-11-25), its identity pinned by a golden at each; tools/list is byte-identical at the four before 2026-07-28, which adds resultType and _meta serverInfo (prefab go-sdk). The acceptance door client speaks 2025-11-25 (tests/acceptance/door.go:20, DoorRevision). Which revision Claude sends is the first-run check that Claude connects. Reversible: yes (one constant in the client; the SDK pin).
  Blocks: nothing.

- G343 — node: n.proof — volatility: low — last_reviewed: phase-6
  How A27 proves no OS route to the box, and how long its box half waits for install's sign-in line. A connect proves nothing on a host whose outbound connections a proxy takes over: there a dial to any address connects (on the build host a dial to 100.64.9.9:80 connected and answered "HTTP/1.1 426 Upgrade Required", the A27 lane, 2026-12-14).
  Assumed: no OS route is an answer check, not a connect check: a plain GET of /v1/version at the box's tailnet address from the host's or the emulator's own network stack (tests/acceptance/a27_test.go driveA27, a client with a transport of its own and no proxy; app/integration_test/tailnet_test.dart, an HTTP/1.0 request on a Socket of its own, outside the app's choke point) reaches nothing that answers as the box, i.e. its commit is not the one the box answered over the tailnet; the check holds only with the box reached over the tailnet (no_os_route, app_no_os_route). The sign-in line is awaited for installWait, 15 minutes (tests/acceptance/a27_test.go), install's own bound on the join (waitTailnet's deadline, server/cmd/plebian/main.go), not a new number; the lines after it take joinWait. Reversible: yes (one check each half; one constant).
  Blocks: nothing.

- G344 — node: n.proof — volatility: medium — last_reviewed: phase-6
  Which routes A25 probes on the door's listener and with the door's token on the API. Nothing in server/api exports its route list.
  Assumed: tests/acceptance/a25_test.go apiRoutes is kept by hand: A02's guarded list (a02_a03_test.go) and nine requests more, 26 in all, one at least for each of the 24 patterns server/api's Handler registers (server/api/api.go, the only mux in server/); a pattern added to Handler and not to apiRoutes is probed by neither no_api_route_on_door nor door_token_reads_no_api. Making it structural needs server/api to export its patterns for the test to iterate. Reversible: yes.
  Blocks: nothing.

- G345 — node: n.app — volatility: low — last_reviewed: phase-6
  The design reference still draws surfaces this release does not have: the browser screen and its order card, the cart card in chat, and feed rows reading MAIL and CALENDAR (docs/design/reference/App.dc.html, app-logic.js). The reference is the owner's prototype, the source of every value of the look; engine_parity_test holds the engine to the page under its recorded SHA-256, and a new look is out of this work's scope.
  Assumed: the reference stays byte for byte as the owner made it, a record of the look's values and not of what the app shows; the app builds none of those surfaces (app/test/app/test_no_dead_surface_test.dart). Better form: a reference without them, which is the owner's to draw. Reversible: yes.
  Blocks: nothing.

- G346 — node: n.feeds — volatility: medium — last_reviewed: phase-6
  libgm v0.2611.0 races with itself when a client is disconnected: Disconnect's closeLongPolling writes Client.listenID and Client.disconnecting (longpoll.go:740-741) with no lock while the long-poll goroutine reads listenID (longpoll.go:485, :578) and writes disconnecting (longpoll.go:616). The link ends a stream through Disconnect alone, as the bridge does. Seen by the race detector in two of three local runs of the texts tests (2026-12-14, n.feeds D46).
  Assumed: left as the library has it. listenID only ends the long-poll loop, whose connection Disconnect closes in the same call, and disconnecting only picks the level of one log line (longpoll.go:674); neither reaches the session the link saves. The texts tests therefore do not run under the race detector in CI, and the link's own race (D46) is held by its local red alone. Better form: both fields atomic upstream; read again when the pin moves (the sweep's item for a libgm release). Reversible: yes.
  Blocks: nothing.
- G347 — node: n.proof — volatility: low — last_reviewed: phase-6
  A26's install_fetched_no_browser observes no request: install keeps no log of what it fetches and no fixture stands in its network path. The check reads install's own account of its two download sites (the printed "speech models skipped (--speech-from none)", and no firmware/ under the root, since CI's build names no release) and that no line it prints names a browser; install_holds_no_browser walks the root as root and the package list is compared before and after. A fetch that prints nothing and leaves nothing under the root or among the packages is not seen. An observed path is a logging proxy in front of install with one fetch known to occur (a source the harness serves), which needs an install flag naming one.
  Assumed: the check stands as install's printed account with the walk and the package list beside it: v0.1.3's browser site printed a line and left <root>/browser, and both are caught.
  Blocks: nothing.
- G348 — node: n.loop — volatility: low — last_reviewed: phase-6
  The clock marks a window opened (clock_opened) and queues its inbound in two writes (stepTick and orderTick, server/loop/clock.go), and the inbound's write is not checked. Found by reading while tracing D136; no failed write shows in any run or journal. Were the second write to fail, the window would stay marked with no turn opened for it that day.
  Assumed: left as built. The store is one connection in one process with a ten-second busy wait (server/store/store.go), so a write failing there is a store failing every other write too. Better form: the mark and the inbound in one transaction. Reversible: yes.
  Blocks: nothing.
- G349 — node: n.proof — volatility: low — last_reviewed: phase-6
  The demons workflow runs on a push that changes a patch, the workflow or a kill test's own files (n.proof D113). A push that changes the product alone runs none: its patches must still apply (TestEveryDemonApplies), but a kill test's red under the changed product is not shown again until one of those files changes. The workflow's manual trigger is refused to the build's session (HTTP 403 on its dispatch, 2026-12-14).
  Assumed: a release cites the newest demons run and says which files differ from its commit. Better form: the demons on every push that changes server/, at about seventy jobs a push. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-14): an independent check named files a kill test reads that the paths missed (the scenarios' manifest and v013.sh, the kit, the fixture model and binary, firmware/build.sh). The paths are tests/ and firmware/ whole now, with no exclusion: a push of first reds alone (tests/acceptance/first_red.jsonl, which TestCheckStamps reads) runs the demons too, about seventy jobs.
  Amended (2026-12-14): a second check named four files outside tests/ and firmware/ that every kill test is built from or lays into its artifact: go.mod, go.sum, LICENSE and NOTICE.md. The paths name them too.
- G350 — node: n.loop — volatility: low — last_reviewed: phase-6
  A page is cut at 04:00 on the owner's clock, so the page that holds a clock change (the change comes before that morning's cut) is 23 or 25 hours long. A habit's hour is kept as time since its page's cut (TP-11's windows), so a habit between the change and the cut, about 02:00 to 04:00, stands an hour off the owner's clock on that one night; every other window that night and after stands at its hour (n.loop D137). The spring change's missing hour and the fall change's second pass of one are not told apart.
  Assumed: left as built: two nights a year, two hours of each. Better form: a window kept as the owner's clock time, found again on each page. Reversible: yes.
  Blocks: nothing.
  Amended (2026-12-14): an independent check showed the limit was not one night: a run between the change and the cut was kept an hour off its clock time, and moved its window an hour on every later page it was a candidate for (n.loop D140). A habit's hour is what the owner's clock showed now, kept as time since 04:00 on it (core.PageDay, core.PageAt), so a window stands at its clock time on every page. What is left, on the night of a change alone: a habit whose clock time the spring change skips opens an hour on, and one in the hour the fall change shows twice opens at one of its two passes.
- G351 — node: n.app — volatility: low — last_reviewed: phase-6
  The day page's ribbon is placed on the phone: an hour's bar by its hour less the cut's hour as the phone's zone reads it, a tap's mark by its seconds since the cut over a fixed 86,400. A phone in another zone than the box draws the bars shifted by the zones' difference, with the marks in their place; on a page of 23 or 25 hours the marks after the change stand up to an hour off their bars, and the hour the clocks show twice is one bar. Found by an independent check of the page cut's repair; as built since v0.1.0.
  Assumed: left as built: the ribbon draws the day's shape, and nothing is opened or decided from a place on it. Better form: the server sends each bar's and each mark's place on the page, by the clock time core.PageDay tells. Reversible: yes.
  Blocks: nothing.
- G352 — node: n.loop — volatility: low — last_reviewed: phase-6
  Spend is tallied under the UTC date of each model call (loop.spend), and Settings → Spend shows that date: an owner west of Greenwich sees an evening's spend under the next day's date. Nothing but that label reads the date. Found by an independent check of the page cut's repair; as built since v0.1.0.
  Assumed: left as built. Better form: tallied under the page (core.PageDay); the rows already kept stay under their UTC dates. Reversible: yes.
  Blocks: nothing.
- G353 — node: n.proof — volatility: low — last_reviewed: phase-6
  The kit's own zones (tests/kit/zones.go, L0557) hold for the main module's tests that import the kit. Three readers still take a zone from a host's tz database: the acceptance harness and the server in its box, which load America/Chicago from up to three databases (the runner's, the box image's, and the copy Go's toolchain embeds where a box carries none); the seam harness, whose zones are the Etc zones of fixed offset (clock.FarZone); the app's tests under TZ (Etc/GMT-14, Asia/Kathmandu). The Etc zones and Kathmandu have no rule to move. The acceptance clock starts at the hour the run starts (tests/fixtures/clock New) and a scenario moves it on by up to seven days and an hour (A26's sweep), so a run in the week before Chicago's clocks move crosses that morning, and a release that moved Chicago's rule for a date a run reads would set the harness and its box an hour apart. A13's 02:00 of the next morning is midnight and 26 hours, 01:00 or 03:00 across a change, before the cut either way.
  The kit's zones are for Go's time alone: ZONEINFO is its variable, and a file of a rule and no transition reads as UTC to glibc (date and zdump on one show offset 0). Under Go a kit zone moves its clocks a day late in every year before 1970 (tzset takes the second of the day by a remainder that is negative there; found by an independent check of L0557); no test reads a kit zone before the kit clock's start.
  Assumed: left as built. Better form: the acceptance boxes' units and the harness given the kit's rule files through ZONEINFO. Reversible: yes.
  Blocks: nothing.
