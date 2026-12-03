# After-action review

Written from the records: `build/ledger.jsonl` (L-ids), `build/gaps.md` (G-ids), `build/seams.jsonl`, `build/nodes/*.md`, `build/prefabs.jsonl`, and CI runs on `ccr-cd23abe1-3j2vc0`. Counts come from `build/scripts/aar_counts.py` at the v0.0.5 release commit.

## Counts

- At v0.0.5, from `build/scripts/aar_counts.py` (gap closures from the `Closed (` lines of `build/gaps.md`):
  - **Nodes:** 17.
  - **Ledger:** 317 entries (L0001–L0317); 76 since v0.0.4 (L0242–L0317): n.proof 20, n.loop 15, n.recall 8, n.ops 6, n.feeds 5, n.assemble 5, n.store 4, n.app 4, n.models 3, n.underlay 3, n.api 2, n.browser 1.
  - **Gaps:** 222 opened (G001–G222), 27 since v0.0.4 (G196–G222). 49 closed: G027, G030, G033, G035, G036, G045, G046, G047, G052, G072, G073, G075, G076, G080, G086, G092, G093, G107, G108, G109, G110, G113, G114, G115, G116, G118, G120, G121, G122, G123, G124, G125, G142, G150, G151, G154, G155, G160, G162, G163, G164, G167, G172, G177, G179, G183, G190, G192, G202.
    - Closed since v0.0.4 (14): G086, G124, G142, G150, G155, G162, G164, G172, G177, G179, G183, G190, G192, G202. G092, counted closed at v0.0.4 for its cover half, closed its lamp half with G183.
    - In part: G148 and G180 (`Closed in part`). Narrowed: G195.
  - **Seams:** 42 driven, 0 pending; none new since v0.0.4. 15 rows' drivers changed since c763c21 (diff of `build/seams.jsonl`).
  - **Demons:** 411 killed, 0 pending (302 at v0.0.4); check.py's NO_DEMON_YET is still empty. 37 demon patches in `tests/demons`, each named by a workflow's install row (TestEveryDemonInstalled, L0307, L0310).
  - **Prefabs:** 38 rows, 30 probed. New since v0.0.4: libgm against the fake Google Messages and S3Blobs against MinIO, each a probed row split from its first-run row (L0263, L0265, G203). The 8 unprobed are first-run rows: the model provider APIs, texts on the owner's account, Omi over BLE, universal_ble, the phone's plugins, Claude Code on the box, GitHub's forms and the owner's bucket.
  - **Tests:** 327 Go test functions under `tests/` (270 at v0.0.4), from the script; 31 Flutter test files under `app/test` (28 at c763c21) and 4 emulator integration tests in `app/integration_test`, by file count; the 20 acceptance scenarios each run twice per architecture.
  - **Plan:** `check.py build/` clean, 8 warnings, all BLOCKED first-run prefabs.
- **Scenarios:** server run 47031998770 on 4f018ff and app run 47028965058 on 6b0a7e0 (the same app and server code), released as v0.0.5; identical on amd64 and arm64, both runs agreeing.
  - Pass: A01–A14, A16–A18, A20, Manifest, NonVacuity, VersionIsCommitUnderTest.
  - Fail: A15, on both architectures: its check opened the store from the test process, which CI's user cannot (L0348). This review first listed it as passing (L0350).
  - Blocked: A19 (no live key in CI).
  - The install path passes on Debian 12 and Debian 13 arm64 (pi jobs), red on both at 6b0a7e0 (server run 47028965015, L0317).
- **TP tests:** TP-T1…T17 pass (memory run 47028965050 on 6b0a7e0, both architectures; the memory code is unchanged to 4f018ff).
  - TP-T17: over a synthetic year, 0 re-tells and 0 repeats of a struck step in 185 calls, against 68 and 70 in 255 calls under a plain recent window of the same B (2 and 0 at v0.0.4).
  - TP-T16: flat in all four stages. Medians on the million-turn store against the thousand-turn store's, arm64: assemble 9.8 against 11.0 ms, index 16.4 against 15.6 (the young store's largest 68.8), cover 27.6 against 46.4, event 356 against 520; amd64: 12.9 against 15.7, 29.6 against 34.5, 45.7 against 85.8, 685 against 1,192.

## Rediscovery rate

- 2 rediscoveries in the 83 entries since v0.0.1:
  - L0113 (a box image's apt proxy port baked from an earlier session) repeats L0099.
  - L0109 (serve.sh waiting a fixed 10 s) repeats the fixed-sleep class of L0090.
- 1 wrong diagnosis: L0131 put the emulator's lost tap on a shared Omi simulator. L0134 found the cause: taps were dropped while the link was still being set up. The shared simulator was real but not the cause; the next run failed on a fresh simulator. It is the same pattern as L0031/L0048 before v0.0.1.
- Merges produced surprises no single branch could show:
  - L0115: every call became a job once the seam story and jobs met.
  - L0116: the sign-in view was heard as a hand-back.
  - L0122: two branches each took the next migration number, twice.
  - L0132: a demon patch drifted under the ops merge.
- Since v0.0.2 (L0135–L0208):
  - Unread parameters and unwritten values, the same class four times: TP-06's controller (L0136), Params.LoopHeld (L0188), Params.Deadband (L0192), outcomes kind 'redo' (L0187).
  - Two records of one fact after a merge: the bands' Lines and DeepLines (L0193), and the Omi's facts in the setup skill and the omi skill (L0163).
  - Fixtures drifting from what the server sends: the omi event's model (L0167, L0171), the class of n.app D12.
  - A test that waits on time instead of a signal, again: TestTextsRefreshKept (round 5, on wf/r5-texts) and TestWaitingInboundIsNoArrival's cleanup (L0208).
  - CI-only steps failing on their first run: the pi jobs' dry run (L0161); the emulator's ANR dialog (L0206).
- Since v0.0.3 (L0209–L0241):
  - A01 read /var for the first time once its walk passed /swapfile (D20), and host writers turned single runs red three times: apt's configured hooks (L0238), a system timer's stamp and Ubuntu Pro's apt root (L0239), snapd's state (L0241). Listing each writer after a red cost a CI cycle each; L0241 derives the package state from dpkg instead (G195 for what is left).
  - A test of a bound that could not see the failure it guards, twice: the cover's span held from one side only (L0229) and TestThreadFlat's page bound with 1,600 pages of slack (L0219).
  - A behaviour change in one node emptied another's fixture again: replies closing questions left the seam day with none open (L0240), the class of L0167 and L0171.
  - A test waiting on time instead of a signal, fixed at its root: the texts restart tests wait for the fake to report no listener (L0214).
- Since v0.0.4 (L0242–L0317): 14 rediscoveries in 76 entries, counted where an earlier entry had already resolved the same cause: L0247, L0251, L0252, L0253, L0255, L0257, L0262, L0277, L0281, L0289, L0296, L0308, L0310, L0317.
  - A kill test a mutant or a demon survives, the largest class (14 entries): L0253, L0256, L0258, L0266, L0272, L0281, L0283, L0290, L0302, L0304, L0310, L0313, L0314, L0315.
    - L0281 (the wake's three-lines rule held from the one-line side; a two-line mutant passed) repeats L0229's cause.
    - L0253 (a page bound of 1,201 that could not see a 502-page walk) repeats L0219's cause.
    - L0266: n.ops D39 added nothing on a CI runner, and its earlier red was another writer's.
  - A clause part no test reached: the usual gap's statistic and Loop.Run (L0275), a redundant guard (L0278), tools changed between seal and replay (L0299), the day start's boundary (L0300), five parts of the decoy clause (L0303).
  - Full scans on a per-pass or per-reply path, TP-08's class (L0218): a stop window counting every owner message (L0246), GET /v1/open scanning drafts despite drafts_waiting (L0247), a mail landing planned on heard(source, tick) (L0252), the keep tool's instr over every owner message (L0277), MIN and MAX in one SELECT (L0282), the clock's pass (L0248, G196).
    - L0247 and L0252 repeat L0218's cause (the planner passing over the intended index); L0277 repeats L0246's.
  - A check matching a word anywhere instead of in its field, the class of L0165 and L0174: 'pending' anywhere in a demon (L0251), a patch name anywhere in the workflows (L0310), assertion ids read only with an underscore (L0309), kill-test pseudo-paths accepted by token (L0305).
  - A check that holds without the positive it presupposes, four times in three rounds: the Go sites (L0261), the A06 app-half checks "as A01's and A02's had" (L0262), and A01, A02, A17 and A20 after the audit (L0308). The fix for A01 then read its positive through pgrep, which the Debian boxes do not carry, and the same boxes had been listing an unfinished install's processes through a missing ps (L0317, n.proof D45).
  - The server gaining a state its consumer never named: the released draft state the app showed as waiting (L0257), the class of L0167, L0171 and L0240; a superseded draft that sent no event (L0313, G202).
  - A fix to the held-loop release breaking a neighbouring case, three times: G190's remedy as worded bringing D48 back (L0242), a short approval closing an older question (L0244), redlines deferred with the reply (L0245).
  - Better-looking deviations from a settled spec, twice in two rounds: AG-02's counting replaced by one token per byte, then the listing's limit taken as the least with a learned one (L0274; G207, G208 hold the better approach).
  - A test synced on something other than the event it checks, the class of L0214: a mark two read-backs could set, hidden by a 3 s pause (L0255); D19's sync point lost when the read-back moved beside the stream (L0254).
  - The lit report brought back without its call, twice: TP-T17's repeats (L0292) and the review of 70867a0 on an echoed report (L0289).
  - A pinned download without retries: the browser bundle's Node fetch (L0296) after every release-asset download was given retries (L0160, G127).
  - Migration numbers across branches, the class of L0122: a `SELECT 1` placeholder held for a branch that never came (L0297); a rollback test that assumed its migration was the newest (L0250).
  - A01 red on a writer no rule allowed, the class of L0238–L0241: deb-systemd-helper's unit records, written when install's apt step put back gnupg's packages that A01's own Setup had taken off (L0288).
  - 1 wrong diagnosis: L0249 compared an as-run TP-T17 against an older CI run and inferred a cause for counts the base already held, the pattern of L0131.

## Predictions named before implementation

- L0012 (deadband-bounded ink buckets) was built as planned to keep ink independent of history (L0001). It failed at scale: a bucket per use when d varied, so cost grew with history (L0117). Ink is now a sum of exponentials on 89 fixed rates.
- The v0.0.1 review ranked "TP-T16 and TP-T17 untested (G036)" fourth by damage still possible. Building them found a real defect: nothing ever wrote the covering zero point, so old facts were darkened by any common word (L0120, TestCuePinsOld).
- From the v0.0.4 ranking, built or measured since:
  - **The lamp's reach (G183), ranked third.** The prediction held: TP-T16 went red on the event stage on arm64, a shift of 83 to 98 ms with index and cover flat (memory run 46966722786, G183's Measured line). The span reach and the shielded turn replaced the cap of 64; G183 closed on memory run 47011796571 with the million-turn store's medians at or below the young store's in all four stages (L0295). TP-T17 went from 2 re-tells to 0 and 0 repeats in 185 calls on both arches (L0291). The work opened G217, G218, G222 and found a hang that TP-T16's deep past reached and no other test did, though any turn after a restart would (L0267).
  - **Every loop pass reading every answered owner message (G177), ranked fourth.** Built and closed: an idle pass reads 23 pages at 1K and 24 at 1M messages, from 3,151,426 at 1M (G177's Closed line). Building it found two more reads of the same kind: the stop window (L0246) and the keep tool, 32,520 pages at 1M (L0277, G177 amended, G213). The clock's pass is the read it did not reach: 14.0 s an idle pass after three years of 20 daily habits (L0248, G196).
  - **A late approval drafting the call anew (G190), ranked fifth.** Built and closed: the release reads the owner's reply first (L0243). The remedy as the gap worded it would have brought D48 back (L0242), and the first build closed an older question on a short approval and deferred redlines (L0244, L0245, both found by the review).
  - **A01 red on a host writer (G195), ranked sixth.** Still open. A01 went red again on the Debian 13 pi box, on deb-systemd-helper's records after install put back what A01's Setup took off (L0288, server run 47011796363); n.ops D39 could not show on a runner until Setup took off what only hostPackage kept (L0266).
  - Nothing has been built or measured since on the real Omi and phone, texts on a real account, or the tailnet's control plane: their prefab rows are still unprobed first-run rows (check.py's 8 BLOCKED warnings; owner checklist `box.tailnet`).
- Gaps' one-sentence better approaches built since: G086's kept request record (L0280, L0298) and G202's superseded event (L0313, L0314).

## Non-events recovered

- **Caught by building the long tests:**
  - L0117–L0120: ink cost growing with history, reads scanning the history, a statement per reached fragment, the unwritten zero point.
  - L0121: a demon that TP-T17's comparison over a redundant system could not see; TestCuePinsOld kills it.
- **Caught only in CI:**
  - L0133: Texts pairing was saved before the emoji cleared, seen on arm64 only.
  - L0134: a tap was lost during the Omi link's setup, seen on the emulator only.
  - L0131: the skeleton test, newly live, met the device seam.
- **Caught at the seam:**
  - L0104–L0108: the app and server disagreed in more than 30 places once fixtures were checked against the real server.
  - L0130: the seam's server carried no firmware package.
- **Caught by merging:** L0115, L0116, L0122, L0132.
- **Caught by the phase-boundary audit** (32 findings: 13 violations, 18 suspect, 1 clean):
  - TP-06's budget controller is unbuilt (G093).
  - Struck wording never reaches the spotlight.
  - first_red is unrecorded.
  - The MCP versions clause has no kill test.
  - A14's draft check can hold on an earlier draft.
  - A15 holds on an empty budget table.
  - About a dozen clauses have no demon.
  - Ten groups of dependencies have no prefab row.
  - These are being fixed now on five branches (wf/budget, wf/recall2, wf/proof, wf/demons, wf/prefabs) and are not in v0.0.2.
- Since v0.0.4:
  - **Caught only in CI:**
    - L0267: TP-T16 hung past 65 min on both runners (memory run 47000473030); a turn outside the store's cache was read under an open cursor. A server restarted on a real store would have stopped at its first lit line.
    - G183: the event stage went red on arm64 (memory run 46966722786).
    - L0288: A01 red on the Debian 13 pi box with no demon (server run 47011796363).
    - L0266: n.ops D39 green in demons run 47000472853; the demon could show only on a box without poppler's dependencies.
    - L0296: a connection reset in the browser bundle's Node download (server run 47018488870).
    - L0317: both pi jobs red on 6b0a7e0 with every Ubuntu shard green (server run 47028965015); the box without procps is the only place the holder check's dependence showed.
  - **Caught by a verifier or adversarial pass over an agent's work:**
    - The review: L0244, L0245, L0246, L0247; L0289, L0290 (six mutants of the lit exchange) and L0294 on 70867a0.
    - The adversarial review of feeds: three claimed properties passed with their mutants installed (L0256).
    - The reviewer's mutants M3 a, b, c on the app's draft-state reader (L0258).
    - The verifier's m4b on store copies (L0302) and m3c on the room beside owner's words (L0304).
    - Mutants surviving every suite until a test was rewritten: L0281, L0283, L0314, L0315.
  - **Caught by merging:**
    - L0316: the names check refused n.app D20's kill test in the merged plan.
  - **Caught by reading the records and the code:**
    - L0297: migration 14 a placeholder for a branch that never came; every store would have recorded it as run.
    - L0312: first_red.py's merge in 5c6ce31 replaced a local record with an earlier sighting of the same key, which the builder's report did not mention (correct under keep-the-earliest).
  - **Caught by the phase-boundary audit of 2f31dde** (30 findings: 2 violations, 13 suspect, 15 clean):
    - Violation: n.loop's TP-07 closing clause listed only the reply and the release, while drafting superseded a waiting draft a third way. The clause now names the re-draft, and the superseded draft sends its event (G202 closed, L0313, L0314).
    - Violation: `first_red.jsonl` line 133, A15/spend_per_model, was a hand-renamed record. It is now an add from server run 47018488870 job 143957712940 (G205 amended).
    - 22 kill_test lines named pseudo-paths, and three clauses named tests that do not exist under those names: 29 lines across 7 nodes rewritten, and check.py fails any name that does not exist (L0305).
    - Per-check positives missing in A01 uninstall_ends_every_process, A02 code_works_once, A17 page_byte_identical and A20 deployed / rolled_back_on_failed_start (L0308; n.ops D60, n.proof D41, D42).
    - 83 of 128 sites showed only undriven reds (L0306); 65 sites still hold undriven reds alone (G220).
    - Three demons were installed by no workflow (L0307); their install rows' CI reds came on 6b0a7e0 (G221, demons run 47028965034).
    - Demon reds claimed but not recorded at their sites: n.ops D29 and n.proof D8 re-run at their own sites (their negative_check lines; commit 5c6ce31).
    - 4 record-only suspects fixed in two node files, a doc comment and a workflow: n.loop standing waits on heard words too (n.loop.md guarantee), n.grammar's endings are the same word (n.grammar.md guarantee), CoreTools names entry (server/loop/coretools.go), memory.yml runs on server/budget (memory.yml paths).
  - **Caught by the audit of 6b0a7e0** (24 findings: 1 violation, 8 suspect, 15 clean; `check.py` clean, 410 demons none pending, 42 of 42 seams driven at that commit):
    - Violation: n.underlay's MR-2 (split one landing into two, the same loops lit) cannot hold beside the three-line wake; no test drives it.
    - TP-07's learned failure signals are unbuilt: a tool result settles by its exit code alone, so a grep that finds nothing writes a redline.
    - A20's deployed and rolled_back_on_failed_start read the helper's own status; the good candidate is the running artifact byte for byte.
    - n.store D4's red was read off a goroutine dump; n.app_device D9's names no runner.
    - TP-02's step order (sheet written and indexed before the model reads) differs from the code's (sealed once after the call, then indexed) with no gap; reach's walk past other-kind holders has none either.
    - Two wordings: n.firmware's "nothing else depends on this node" beside the Omi skill it holds; the phone plugins' prefab row not citing its checklist items.
    - These are being fixed on three branches (wf/r8-signals, wf/r8-deploy, wf/r8-underlay) and are not in v0.0.5.
  - **Caught by a new structural check:**
    - check.py's kill-test names check (n.proof D38): 29 pseudo-path lines (L0305), then n.app D20's quoted Dart names the same day (L0316); its own looseness was caught by test_check.py (L0309).
    - TestEveryDemonInstalled: n.loop D19, n.firmware D12 and n.proof D31 installed by no workflow (L0307); then its own match anywhere (L0310).
    - first_red keyed by (assertion, stamp, undriven): 63 sites now hold a driven red (L0306).
    - check_workflows: two steps sharing the id `models`, which would have kept every probe in probes.yml from running (L0264).
    - check_prefab_probes: rows 7 and 33 named probes that did not exist, and the S3 probe exited 0 whatever MinIO answered (L0263).
    - TestNoCallUnderOpenRows, a source scan, found the latestCopy site and no other (L0267); TestEveryMigrationChangesTheSchema refuses another placeholder (L0297).

## What held

- **Structure over behaviour,** where it was built in:
  - The server reads only the fields API.md names (n.api D7).
  - Every endpoint API.md names is one the app calls (test_app_to_api_test).
  - fixtures.dart is checked against the real server's shapes.
  - The Omi firmware is offered and counted installed only by the active image's hash (L0125).
  - Every demon still applies at every commit (L0132).
- **The release path.** v0.0.2's request was committed with only release files on top of a green commit, so the release's workflow files equal the branch head's. That avoids the refusal that stopped the first v0.0.2 publish.
- **The contract checker** stayed clean at every commit (`check.py`: 0 violations, 8 warnings, all deferred prefab probes).
- **Omi's own release path** built the firmware package on its first run: version stamp, CV1 simulator gate, build in the digest-pinned Zephyr image, packaging (firmware run 46643021005).
- Since v0.0.4:
  - **The plan's books.** At 2f31dde the audit parsed 379 demon blocks with none pending and found 42 of 42 seams driven; now 410 demons are killed and 0 pending, and check.py is clean with 8 warnings, all BLOCKED first-run prefabs. It refused one merged plan, on n.app D20's kill-test names, before the records commit that fixed them (L0316).
  - **Classes turned into structure:**
    - The app's draft states are read from server/'s own source, both ways, so an unnamed state fails a host test (L0257, L0258).
    - Store.Snapshot is the one way the store is copied, owner-only from its first byte (L0284, n.store D12, n.ops D40).
    - Nothing under server/ calls the store under an open cursor (L0267, n.store D15); every migration changes the schema (L0297, n.store D16).
    - GET /v1/open answers 500 on a failed projection query, never an empty list (L0276, G198 amended).
  - **Memory under the long tests:** TP-T16 flat in all four stages and TP-T17 at 0 re-tells and 0 repeats on both arches, with the lamp's reach rebuilt (L0291, L0295, G183).
  - **Settled stays settled:** AG-02's counting and listing rules were put back as the spec says, with the better approach left in gaps (L0274, G207, G208); TP-06's per-model rows were read over the 32K restart sentence and recorded (L0287, G214).
  - **Flatness, where a page-count test holds it:** idle pass 23 and 24 pages at 1K and 1M (G177), stop window 82 and 83 (L0246), drafting 2,928 and 2,932 (G180), mail landing 20 to 32 pages (G162), feed reads 15 to 21 (G179).

## What to change, ranked by damage still possible

1. **The real Omi, the real phone and the owner's tailnet.**
   - Pairing, the button, live and stored audio, and the firmware update are proven against the simulator and the emulator only; the APK has not run on a phone (G044). First-run checklist items 1–13 (`tests/probes/omi/first_run_checklist.md`) are the only check on hardware.
   - What Omi's app does differently is unverified on hardware: the update on the app's one link (G096), the address type on Android 14+ (G060), the wake lock during sync (G061), a muted Omi (G137), recovery mode (G138).
   - The tailnet is driven in CI against tailscale.com's test control server on loopback (TestTailnetPath, L0075); the owner's control plane is first-run only (owner checklist `box.tailnet`, Omi checklist `omi.away`).
2. **Texts on a real Google account.** libgm is driven against a fake at its HTTP boundary; the live account is first-run checklist only (`tests/probes/texts/first_run_checklist.md`). What the fake assumes about redelivery and token retirement is unverified (G174, G176), and missed texts wait up to 2 h 55 min after a failed read-back (G199) or while another browser holds the session (G175).
3. **The clock's pass is not flat (G196).** It runs before every reply and every idle pass: 1.59 s after a year of 20 daily habits, 14.0 s after three (L0248). TP-T16 and TP-T17 build no long step history, so no test sees it.
4. **The box itself.** Running under the Pi 5's 16K pages (G074) and the tools sandbox on the owner's OS (G007, G071) are first-run only. The grammar holds every symbol in memory, 43 MB at a year of mail (G161), and ink state is about 2.1 KB a label (G095).
5. **Parts of TP-07 and TP-01 unbuilt.** The owner's next message approves nothing (G149); an open redline's reading is covered like any other line (G184); lineage is not built (G185); the owner cannot dismiss a loop (G148).
6. **Reading the owner's replies.** A short reply whose shared phrase leads it can close the newest loop instead of the one it answers (G212); the usual gap's fit can only fall, so a slower owner is never followed (G197); an order from before the last fold can no longer be kept (G213).
7. **A local model behind a listing.** A runtime that serves less than its listing fails or cuts every turn past its real window (G207); a cache-hit usage report may teach a false low limit (G211); stand-ins wait until the owner picks a model (G090).
8. **The lit exchange's walk and count.** Finding a lit line's newest whole copy walks its same-length holders, bounded by the median word, not the span (G217); 8 lit lines per beam is a number no source gives (G218); two of its guards have no demon (G222).
9. **The first update to v0.0.5 waits for the owner.** A program from v0.0.4 or earlier prints no request lines, so Prepare counts them as differing and the update waits for approval (G216); a store from v0.0.1–v0.0.4 whose mail server rebuilds INBOX and moves dates lands that older mail again (G200).
10. **A01 can still go red on a host writer** outside what dpkg and the helper records cover (G195, L0288).

## Caveats

- A19 (live model key) is blocked; the live key goes on the Pi through the app, and `PLEBIAN_LIVE_KEY` is for CI's A19.
- The app's emulator tests and the Android build run only in CI. The APK has not run on a phone (G044).
- The stand-in model has no default (G090). Until the owner picks one for the Stand-in role, stand-ins wait unwritten.
- The firmware package was built from 5c3ee52, and the release rebuilds it at da2fe01. If the release's rebuild fails, v0.0.2 ships without the package and the app shows no firmware card.
- The install rows added on 2026-12-03 went red in CI on 6b0a7e0 as they must (demons run 47028965034: n.loop D19, n.ops D60, n.proof D41 twice, D42; app run 47028965058: n.firmware D12; probes run 47028965025: s3demon); G221 stays open until those reds are in the records.
- TP-T16 and TP-T17 run in CI's memory workflow only. Their deep past writes only the grammar and use tables (G178), and the year replays with no sleep pass (G094) against a synthetic year (G002).
- Unverified on real hardware: the Pi's 16K pages (G074), the sandbox on the owner's OS (G007, G071), and every Omi behaviour the first-run checklists hold (G096, G060, G061, G137, G138).
