# After-action review

Written from the records: `build/ledger.jsonl` (L-ids), `build/gaps.md` (G-ids), `build/seams.jsonl`, `build/nodes/*.md`, `build/prefabs.jsonl`, and CI runs on `ccr-cd23abe1-3j2vc0`. Counts come from `build/scripts/aar_counts.py` at the v0.1.2 release commit.

## Counts

- At v0.1.0, from `build/scripts/aar_counts.py` (gap closures from the `Closed (` lines of `build/gaps.md`):
  - **Nodes:** 17.
  - **Ledger:** 457 entries (L0001–L0457); 60 since v0.0.7 (L0398–L0457): n.app 24, n.browser 12, n.tools 10, n.proof 5, n.loop 3, n.feeds 2, n.ops 1, n.assemble 1, n.api 1, n.audio 1. 28 since v0.1.0 (L0430–L0457); 17 since v0.1.1 (L0441–L0457), all n.app's.
  - **Gaps:** 289 opened (G001–G289), 30 since v0.0.7 (G260–G289), 14 since v0.1.0 (G276–G289), 4 since v0.1.1 (G286–G289). 65 closed, seven since v0.0.7 (G270, G274 and G286, each opened and closed within a round; G097 and G140 by issue 3's work; G069 and G284 by the light's): G027, G030, G033, G035, G036, G045, G046, G047, G052, G069, G072, G073, G075, G076, G080, G086, G092, G093, G097, G107, G108, G109, G110, G113, G114, G115, G116, G118, G120, G121, G122, G123, G124, G125, G140, G142, G150, G151, G154, G155, G160, G162, G163, G164, G167, G172, G177, G179, G183, G190, G192, G202, G221, G233, G235, G241, G246, G247, G250, G253, G254, G270, G274, G284, G286.
    - Opened since v0.0.7: G260 (a workflow's package step has no bound of its own), G261 (an account's manager starts the box's user units), G262 (the app's A05 and A06 halves have no undriven pass), G263 (a turn no model can be asked), G264 (an opening past every ceiling by what came before it), G265 (the stop sweep's picked step), G266 (the tools' transport takes no proxy), G267 (Playwright MCP's working directory), G268 (a negative_check's file:line is its dated run's), G269 (the downloads' bound, and a released request's answer unread), G270 (the release's skills laid through plain paths; closed), G271 (a folder renamed while the library is read is listed under both names), G272 (the live view's reopening holds the box's lock while the page loads and GETs the kept address again), G273 (a browse task is counted busy after its start returns), G274 (the browser closes by a kill, before Chromium has written its cookies), G275 (a server run concludes success with a scenario failing), G276 (session cookies kept by a restore switch whose tab restore is undone by removing two files Chromium names; the close's picked 10 s), G277 (a stop of the server is not a clean close of the browser), G278 (the owner's time to answer is the cold start's minute until 20 messages are answered), G279 (no battery level drawn while the Omi charges), G280 (a low level sent while it charges raises no notification), G281 (the charging status is null with no link up), G282 (the simulator serves no charging status), G283 (whether the owner's firmware serves it is unverified), G284 (shadows cannot be seen at the app's light on a phone), G285 (the setup card's Omi status reads the kept level), G286 (the conventions' "day-cycle off" against the design artifact's cycleDay true; closed), G287 (what the proofs of the stage's light do not hold, and the values picked for them), G288 (merges to main are the build's call), G289 (no device's rasteriser has drawn the shadow pass in a test).
    - Amended since v0.0.7 (32): G016 (built as exclusion in time, not the assumed relay or namespace), G011 (one browse task at a time), G106 (the ceiling and the owner's words), G127 (the APK builds' retries), G195 (A01's host writers), G220 (its count), G252 (v0.0.7, v0.1.0 and v0.1.1 published at their first asks), G259, four by issue 3's work (G015, G056, G087, G197), three by the light's (G050, G067, G284), and seventeen reviewed at phase 5 with their assumptions restated: G001, G003, G005, G006, G007, G008, G009, G013, G014, G017, G018, G020, G022, G037, G039, G040, G134.
  - **Seams:** 43 driven, 0 pending; one new since v0.0.7, n.loop->n.browser (L0405). n.browser->n.tools crosses the DevTools port, Playwright MCP's directory, the loopback gate and the downloads, and names twelve driver tests more (L0404, L0407, L0408, L0412–L0422); n.tools->n.loop names two more, the band read when a lay fails (L0425); n.app->n.api names two more, the live view through the box (L0428), and four edges' crossings carry the Omi's charging status and its report's answer (n.app_device->n.app, n.app->n.api, n.api->n.tools, n.api->n.app; L0437–L0440).
  - **Demons:** 606 killed, 0 pending (510 at v0.0.7, 563 at v0.1.0, 594 at v0.1.1); 96 new since v0.0.7: n.browser 28 (D9–D28, D30–D37), n.app 27 (D24–D50), n.tools 20 (D14–D33), n.loop 10 (D103–D112), n.proof 3 (D86–D88), n.api 2 (D19, D20), n.feeds 2 (D31, D32), n.assemble 1 (D44), n.app_device 1 (D10), n.audio 1 (D8), n.firmware 1 (D13). 42 demon patches in `tests/demons`, as at v0.0.7.
  - **Prefabs:** 40 rows, 33 probed (39 rows, 31 probed at v0.0.7): the model provider APIs are probed by A19 on the live provider, and golang.org/x/sys, a test's dependency since L0424, by that test. The 7 unprobed are first-run rows: texts on the owner's account, Omi over BLE, universal_ble, the phone's plugins, Claude Code on the box, GitHub's forms and the owner's bucket.
  - **Tests:** 399 Go test functions under `tests/` (361 at v0.0.7, 391 at v0.1.0), from the script; 34 Flutter test files under `app/test` and 4 emulator integration tests in `app/integration_test`, by file count; the 20 acceptance scenarios each run twice per architecture.
  - **Plan:** `check.py build/` clean, 7 warnings, all BLOCKED first-run prefabs.
- **Scenarios:** server run 47975050142 (push) on 609a694, released as v0.1.2, and app run 47975050222 on the same commit; each scenario's state read from the gate jobs' SUMMARY on both architectures by `tests/acceptance/status.py`.
  - Pass: A01–A20, each in two runs on amd64 and arm64; the tests of the proof in those runs; the install path on Debian 12 and Debian 13 arm64 (pi jobs).
  - A19 on the live provider (the repository's key), with the predicate rewritten in L0400: green in server runs 47264753751 on a79f8de, 47270217785 on 6ec4949, 47276358508 on 0dda19a, 47293354878 on d44087e, 47304922735 on 9879a7c, 47316084921 on d519138 and 47975050142, both runs on both architectures; the predicate is held against a stand-in provider in five cases (TestA19StandIn, n.proof D87, D88).
  - Demons run 47262684849 on 5897b24: 38 of 38 jobs green (37 demon jobs and the firmware job); no file under `tests/demons` and not demons.yml differs between 5897b24 and 609a694. Probes run 47975050136 on 609a694 (the owner's first-run checklist, under probes.yml's paths, gained an item): sqlite, restic, speech, browser and mcp green on both architectures; the firmware probe red on both, Omi having released CV1 firmware 3.0.26 while `firmware/omi.pin` names 3.0.24. The run before it, 47287183898 on 7c87145, was green.
  - At v0.1.1: server run 47316084921 on d519138, app run 47316084876 on the same commit; the same states.
  - At v0.1.0: server run 47304922735 on 9879a7c, app run 47304922788 on the same commit; the same states.
  - At v0.0.7: server run 47212427006 on ed19b16, app run 47198404142 on 9f34222; A19 blocked (no live key), the rest as here.
  - At v0.0.6: server run 47159668085 on 064de0a, app run 47154770541 on baa2d34; the same states.
  - At v0.0.5: server run 47031998770 on 4f018ff, app run 47028965058 on 6b0a7e0. A15 failed on both architectures and was listed as passing (L0348, L0350); the rest as here.
  - At v0.0.3: server run 46782758851 on 3d7b51e shows A14 failing on both architectures; it was listed as passing (L0350).
- **TP tests:** TP-T1…T17 pass; TP-T16 and TP-T17 in memory run 47316085026 on d519138, both architectures (issue 3's fitted pause changed the loop, under memory.yml's paths). No file under memory.yml's paths differs between d519138 and 609a694.
  - TP-T17: 0 re-tells and 0 repeats of a struck step in 185 calls over 20,169 turns, against 68 and 70 in 255 calls over 20,307 turns under a plain recent window of the same B, the same on amd64 and arm64.
  - TP-T16: flat in all four stages on both architectures. Medians at 1K against 1M turns, arm64: assemble 10.5 against 9.1 ms, index 14.7 against 16.5 ms, cover 40.0 against 26.0 ms, event 493 against 341 ms; amd64: 14.8 against 12.3, 34.9 against 32.4, 81.5 against 44.9, 1,215 against 679.
  - At v0.0.7 (memory run 47127351359 on 31a2b4f): the same counts for TP-T17; TP-T16 flat in all four stages.
  - At v0.0.5 (memory run 47028965050 on 6b0a7e0): TP-T17 at 0 re-tells and 0 repeats of a struck step in 185 calls, against 68 and 70 in 255 calls under a plain recent window of the same B; TP-T16 flat in all four stages (G183's Closed line, L0295).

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
  - A test that waits on time instead of a signal, again: TestTextsRefreshKept (round 5, on wf/r5-texts) and TestWaitingInboundIsNoArrival's cleanup (L0208). TestTextsRefreshKept a third time, on the wrong signal: it stopped the link on the first text's landing, some milliseconds before the cursor it relied on was set (L0427; its first two reds are L0209's).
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
- Since v0.0.5 (L0318–L0347): 7 rediscoveries in 30 entries, counted where an earlier entry had already resolved the same cause: L0323, L0327, L0328, L0337, L0342, L0344, L0346.
  - A check that holds without the positive it presupposes, a fifth time: A20's deployed and rolled_back_on_failed_start, given their positives in L0308, still held with no swap and no restart, because both read the updates card the helper writes (L0323). The first fix then held with the broken candidate never started (L0324).
  - A wake line of 0 leaving every underlay test green, seen twice before it was read as a defect: L0281 and n.underlay D7's note of 2026-12-02 both record it; L0328 found that a line of 0 lit every open loop.
  - A flat test that could not see a walk, the class of L0219 and L0253: TestSettleFlat divided pages by 133,000 words, so a walk once a turn passed (L0337). The same shape from the other side: TestHoldersFlat measured a lay it asserted nothing about, so a cover that returned at once read flat and passed (L0346).
  - Full scans on a per-turn path, TP-08's class (L0218, L0246): jobs read with no index by call, 13,643 pages against 4,046 for a settle turn (L0342); a job's number from a count of the jobs, 8,521 pages at 1,000,000 jobs against 3,173 at 1,000 (L0344).
  - Two branches taking one name at a merge, the class of L0122: A01's and A20's `proc` types in tests/acceptance (L0327).
  - A fix to the redo path missing a neighbouring case, five checks in a row, the pattern of L0242–L0245: the agent's own redo (L0321), readings never counted (L0333), a held repeat (L0334), an interrupted call (L0336), a held repeat of a job's call out of the window (L0341), one call charged two redos (L0343), and G240 after the last fix.
  - A kill test a mutant survives, again the largest class (5 entries): L0322 (four mutants of the signals rule), L0324 (the verifier's M4 passed all 6 A20 sites), L0330 (TestPermuteDay as first written), L0335 (three of fifteen signal mutants), L0338 (k taken as 1 in the cold start's span gate). G237 records one more left open.
  - A demon red claimed but not seen at a runner, the class the audit of 2f31dde found in n.ops D29 and n.proof D8: n.app_device D9 seen once by hand (L0326) and n.store D4 read off a stopped run (L0331).
  - 1 misread signal: D7's note that a line of 0 left every underlay test green was read as a weak test (L0328).
  - L0348–L0352 (after the first count above; 10 rediscoveries in L0318–L0352): L0348 and L0349 are the class of L0317 a second and third time, a scenario green in a box as root and red or blind on the runner for what the box has and the runner lacks (there procps, here the right to read); L0351 is the class of L0308 and L0323, a check that holds without the positive it presupposes, in the gate itself. L0350 and L0352 are new.
  - L0353–L0368 (16 more; 51 entries since v0.0.5), 9 rediscoveries:
    - L0353–L0355, L0362, L0363 and L0365: the proof's own checks failing open, the class of L0351, each found by an independent check of the fix before it.
    - L0359: an assertion holding with nothing found, the class of L0308 and L0323.
    - L0366: a unit test's pass resting on a fixed sleep, the class of L0090 and L0109 a third time, at six tests.
    - L0368: the class of L0317 a fourth time, green on the build's box and red on the runner for what the box lacks, here the runner's gh and not its user.
    - New: L0356–L0358, a kept time compared as text, one cause at three sites; L0360 and L0361, the fix for it taking a column off its index; L0364; L0367.
  - L0369–L0380 (12 more; 63 entries since v0.0.5), 6 rediscoveries:
    - L0371, L0375 and L0377: a kill test or a check a mutant survives, found by an independent check of the fix before it; the class of L0335, L0338 and L0363.
    - L0372 and L0373: a kept time compared as text, the cause of L0356–L0358 at a fourth and a fifth site, both in the fix for the third.
    - L0379: a release's ask changing a workflow file, refused at publish. The cause had been met at v0.0.2's first ask and stood in this file's What held as a practice kept by hand (L0380).
    - 1 wrong statement in the records: L0379 and G252 said the first refusal was recorded nowhere; L0380 corrects it.
    - New: L0369 and L0370 (what G246's text had wrong, and a plan held by the planner's choice alone), L0374, L0376, L0378 (a scratch path too long for a unix socket).
- Since v0.0.6 (L0381–L0397): 9 rediscoveries in 17 entries, counted where an earlier entry had already resolved the same cause: L0383, L0384, L0385, L0386, L0387, L0388, L0394, L0395, L0396.
  - A kept time compared as text, the cause of L0356–L0358, L0372 and L0373 at a sixth site: the day page's heard rows came out later first within a second (L0383). The fixes in lookup and at the page's cuts had not reached the page's ORDER BY; G244's third amendment names the lists still ordered as text.
  - A kill test or a check a mutant survives, found by an independent check of the fix before it, the class of L0335, L0363, L0371, L0375 and L0377: the page's order and its tie (L0383), the demon job's steps and a row's pattern (L0385), four of check.py's refusals (L0386), kill.sh's control at exit 1 (L0387), lookup's invalid bytes and a trimmed speaker (L0394), the walker of seam drivers, in its first form and in its repair (L0396).
  - A red counted as a demon's that was not its own, the class of L0266 and L0377: app.yml's step counted any non-zero flutter exit as a kill, for all five app demons (L0388).
  - A check matching a name anywhere and not in its place, the class of L0251, L0305 and L0310: check.py's line patterns over the workflows (L0384), and a seam's driver held only to a test defined somewhere (L0395).
  - 2 statements in the records that were not measured, the class of L0369 and L0380: G250 written from the code (L0381); G249's count from another store, and a confirmed finding of the check of baa2d34 refuted by measurement (L0393).
  - New: L0382 (the probe that made one reader flat costs a full walk four times the pages), L0389, L0390 (the build's own tools: an escape written as its character, and Python's bytecode cache running the previous mutant), L0391 (a test's reference lowering as the code did), L0392 (a repair that lost a match the release made and recorded the loss as a guarantee), L0397 (a fault of the module proxy emptied one shard's run, and the gate was red on a green tree).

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
- From the v0.0.5 ranking: none of its ten items was built or measured since. The 30 entries L0318–L0347 cite only G224, G229, G230, G231 and G234–G238, all opened in this round.
- Named before v0.0.5 and shipped anyway: a wake line of 0 left every underlay test green (L0281; n.underlay D7's negative_check of 2026-12-02). v0.0.5 lit a loop on `score >= line` alone (n.underlay D20's negative_check: "as 6b0a7e0 did"), so once most decoys lit nothing, any landing lit every open loop (L0328). Fixed for v0.0.6: a loop lights only on a score above 0 (L0328, n.underlay D20, a demons.yml row).
- From the audit of 6b0a7e0, built since:
  - **TP-07's learned failure signals.** Built (L0318–L0320, G225); five independent checks then found 11 more cases (L0321, L0322, L0333–L0337, L0341–L0344) and G240.
  - **A20 seen from the box.** Built (L0323–L0325, n.ops D61–D63); G227 and G228 record what A20 still does not read.
  - **n.underlay's MR-1 and MR-2.** Restated to what holds and driven (L0329, L0330, L0339; G229, G230); the work found the wake line of 0 (L0328) and a row landing twice (L0340).
  - Reach's walk past other-kind holders: left as built, 6.0M pages at 1M holders against 3K at 1K (L0332, G231).
- Gaps' one-sentence better approaches built since: G235's (follow a held repeat by the hold's own record), the next commit (L0341).
- Named at v0.0.6's tag as known and unfixed (its notes and this file's Caveats), built since:
  - Lookup's words across the two lower-case forms of a letter: built, one fold for words, text and who (G254 closed, L0391). The first fold built lost what v0.0.6 found for İ; the closure of the simple case mappings replaced it in the same round (L0392, G257 for its cost).
  - The day page reading every newer reading, and two rows of one second in reverse order: built (G250 closed, L0381, L0383). Measuring first showed the gap's text wrong in its particulars (L0381) and the remedy wrong for search (L0382, G255).
  - The proof's holes in G253: built (closed, L0384–L0389).
  - A lookup of a source with one bound: not built. The remedy the check proposed reads fewer pages only where the bound leaves most rows in (L0393, G249's amendment).
- From the v0.0.6 ranking: item 3's last-but-one bullet (check.py's reading of the workflows, kill.sh's control, app.yml's D27 line) is built; item 14 (kept times of differing width) has one more site fixed and its structural remedy unbuilt (G244).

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
- **Caught by a second session's audit** (the owner's box, at 7ecd1c7, issue 2; ten entries, L0399–L0408):
  - A19 could read red on a working exchange and green on none: its prompt held the string its checks looked for (L0400, L0401).
  - Two BINDING promises of n.assemble that cannot both hold, and one long message stopping the agent for good (L0402, L0403).
  - The loopback exclusion was one caller's check: library scripts passed none, and a job already running kept the loopback when the browser opened (L0404); a draft turned down kept the browser, and with it every networked job, until a restart (L0405).
  - Playwright MCP's own code-running tool in the band (L0406), the default transport reaching DevTools (L0407), and the server's own directory as Playwright MCP's (L0408).
- **Caught by the final audit at a79f8de** (L0409–L0411, L0414): a guarantee naming one of two acts, a test that passed with nothing written, 271 of 749 negative_check citations off their line (G268), and two browse tasks raising one group as two drafts.
- **Caught by review after repair** (L0412, L0413, L0415–L0421): the downloads work took three reviews and a verifier, each finding what the last repair left.
  - First: no code put a download anywhere; the put followed symlinks.
  - Second: events heard out of order lost a download; a page could hold a step and fill the disk with one download.
  - Third: a page could fill it with many (L0415); the library read followed links and the put waited on a FIFO (L0419, L0420).
  - The repair's verifier: a FIFO in the library hung every exchange (L0421).
- **Caught by CI on the candidate** (L0427): 7c87145 went red on amd64 in one unit test of the texts feed, whose code had not changed since the green 0dda19a (server run 47287183857). 60 plain runs under load passed here; the cause was found by tracing which path each text took, and the red reproduced at will with the first read-back held 300 ms. The test was repaired, not the feed: the limit it had stepped into is G170's. The candidate became d44087e and its acceptance run was made again.
- **Caught by the release check at the ask, not by the reading of the runs** (L0428, L0429): the ask on d44087e was refused before any commit (status.py check: A12 pass in the Status table, fail on both architectures in server run 47293354878).
  - A12 had been fail in the runs of five candidates since a79f8de, four of them concluding success and read as green: a run's gate holds the proof's tests and A01–A03, and its status job prints the states and fails on none (G275).
  - The cause was the repair of n.browser D12 at a79f8de. Until then a held group no draft named kept the browser open by accident; after it the browser closed as the sign-in's browse task ended, and the live view started a new one on a blank page. No test under tests/browser reached the live view through the box.
  - Repaired (n.browser D31–D33: the box keeps the address its browser closed on, and the live view opens it again before it is served), read by a second agent with six probes, limits in G272. The candidate became 9879a7c: A01–A20 pass on both architectures in server run 47304922735, read with status.py show.
  - Found beside it and not repaired in v0.1.0: a browse task counted busy after its start returns (G273), and the browser's close losing the cookies Chromium has not yet written, so a sign-in made in the live view is lost at the idle stop (G274).
- **Caught by a repair's builder, beside the fault it was sent for** (L0430): the browser's close, a kill of Chromium's group, lost what a site had just set (G274), in every release since the browser began to close when idle. It reproduced through the box at will. Repaired in v0.1.1 (n.browser D34–D37: the box asks Chromium to exit, and kills only one that does not); a clean exit alone still dropped session cookies, which a restore switch keeps. The verifier's blocker was the claim, not the code: a stop of the server is not such a close (G277).
- **Caught by the audit at 0dda19a** (five readers and a skeptic each, before the acceptance run; L0422–L0426):
  - A kill test that no longer killed: D20's test passed with the demon installed, the copy it looked for now removed by another repair (L0422); a seam driver that crossed nothing, and download facts resting on a test not kept (L0422).
  - The library read's O_NOFOLLOW refused nothing: os.Root resolves a link inside its root whatever the caller passes, so a link within the library was followed, against a BINDING clause (L0423, L0424).
  - A lay that failed hid the library at every exchange; the repair's builder found a FIFO there hung every read (L0425).
  - The repair's verifier: the new kill test handed the reader a link already refused a step earlier, and stayed green with the demon it named; a timed swap shows it red (L0424).
- **Caught on the owner's phone** (v0.0.7, issue 3; seven faults, none shown by a test): every pushed page drew blank, the tests' host having built another root than the app's; a sent message drawn twice; a minute's wait before every reply; shadows too faint to see; a sign-in circle that cannot open on a box without the browser; one nav label smaller than the rest; the Omi page on the dock. Fixed in v0.1.1 (L0431–L0439); what stays open after them is G278–G285. An integration review of the merged fixes found an eighth fault before the release: Omi reports in flight overtook each other, and a late answer of an Omi in range was kept as its state after it had gone out of range (L0440, n.app D38).
- **Caught by the owner, twice** (issue 3, then their word of 2026-12-07): the stage's shadows. The build read the fault as a light too dim to carry a tint and put the light to the owner as a choice (G284 as first written); the owner's answer was that the design artifact already decides. Run for the first time, the artifact showed the difference at once: its day cycles, and the conventions' tuned list said it did not (G286, L0441). No test and no audit had run the artifact: its shader was held by its source text and a stand-in GL, on a recorded belief that SwiftShader could not compile it, which was false (G069, L0442). Repaired in v0.1.2 (n.app D39–D50). The repair's independent checks found six of its own proofs passing with their fault installed (L0445–L0447), then more of them, and records stating what no run had shown (L0449–L0457). The one test that asked a device's rasteriser for the shadow pass lost CI's emulator both times it ran and was removed: no device has drawn the pass in a test (G289, L0453, L0456).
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
    - None of the nine is fixed in v0.0.5; all nine are closed for v0.0.6 (below).
  - **Caught by a new structural check:**
    - check.py's kill-test names check (n.proof D38): 29 pseudo-path lines (L0305), then n.app D20's quoted Dart names the same day (L0316); its own looseness was caught by test_check.py (L0309).
    - TestEveryDemonInstalled: n.loop D19, n.firmware D12 and n.proof D31 installed by no workflow (L0307); then its own match anywhere (L0310).
    - first_red keyed by (assertion, stamp, undriven): 63 sites now hold a driven red (L0306).
    - check_workflows: two steps sharing the id `models`, which would have kept every probe in probes.yml from running (L0264).
    - check_prefab_probes: rows 7 and 33 named probes that did not exist, and the S3 probe exited 0 whatever MinIO answered (L0263).
    - TestNoCallUnderOpenRows, a source scan, found the latestCopy site and no other (L0267); TestEveryMigrationChangesTheSchema refuses another placeholder (L0297).
- Since v0.0.5:
  - **Closing the audit of 6b0a7e0's nine findings:**
    - MR-2's violation: L0329, L0339 (G229, G230).
    - TP-07's signals: L0318–L0322 (G224, G225).
    - A20 read the helper's status: L0323–L0325 (n.ops D61–D63).
    - n.store D4: TestHoldersFlat, red in 19 s with the demon installed (L0331).
    - n.app_device D9: a patch app.yml installs on every app run, red on the runner in app run 47042973062 on 10c8a4e (L0326, its negative_check).
    - TP-02's step order: G226. Reach's walk: G231 (L0332).
    - The firmware guarantee's wording and the phone plugins' checklist items: records commit cb6fb87 (G223).
  - **Caught by an independent check of a fix, not by its author, CI or a test** (each fix track checked by a verifier or skeptic that had not written it):
    - Signals (n.loop), five checks, each finding a further real case:
      - On 3f8f406: the agent's own next call counted as a redo taught exploring greps' successes as failures (L0321, G224); four mutants survived the builder's tests (L0322).
      - On 10c8a4e: k credited for readings n never counted (L0333, G234); then, fixed before 4820be5: a held repeat hiding the failed call (L0334), three of fifteen mutants passing tests/loop (L0335), an interrupted call never credited (L0336), a flat test blind to a walk once a turn (L0337).
      - On 4820be5: a held repeat of a job's call sent before the owner's last message (L0341, G235 closed); jobs with no index by call (L0342).
      - On efefe77: one call charged two redos (L0343); a job's number from a count (L0344).
      - On 778f4c8: a failed once-record write leaves the call uncharged while its reading is credited (G240, left open).
      - The ledger names the checker and commit in L0321, L0333, L0341 and L0343; the place of L0334, L0336, L0337, L0342 and L0344 comes from the commit order (2baf56a–e0c3d35, efefe77, 778f4c8).
    - Deploy (n.ops, n.proof): the verifier's M4 passed every A20 site with the broken candidate never started (L0324, D62); its M3 went red only as a harness fatal after about 320 s, with no RESULT line (L0325, D63).
    - Underlay (n.underlay): the verifier's scratch test found the wake line of 0 lighting every open loop, shipped in v0.0.5 (L0328, D20); TestPermuteDay as first written kept one turn per landing (L0330, D21). The second round (47b749a, f98ea0e) found the cold start's span gate untested (L0338, D22), the split that happens untested (L0339) and a row landing twice (L0340, D23, G238).
  - **Caught only in CI:**
    - G233: a runner's apt-get hung and the job was cancelled at its 40-minute limit before n.ops D61 was installed (demons run 47042973061 on 10c8a4e); D62 and D63 went red in that run. D61's runner red came in demons run 47067048566 on 4820be5 (G233 closed).
  - **Caught by merging:**
    - L0327: A01's and A20's `proc` types in tests/acceptance; each branch built alone and the merge did not.
  - **Caught by reading the code:** G239 (a redo re-reads the reading and works its signals out anew; "read from the code, not reproduced in a run") and part of G240 (calls before migration 17 stand unrecorded).
  - **Caught by the audit of b8e0289** (run before the tag; 24 findings: 17 clean, 1 violation, 6 suspect; a skeptic kept 6 and refuted 1; `check.py` clean, 450 demons none pending, 42 of 42 seams driven at that commit). Nothing in what the server does:
    - Violation: seam n.store->n.grammar named TestSealVerify as its driver, a test no commit held; the edge is driven by TestRebuildHash. check.py now fails on a driver naming a Go test no file defines (L0345, n.proof D46).
    - TestHoldersFlat, n.store D4's kill test, asserted nothing about its measured lay: a cover that returned at once read 123 and 148 pages and passed (L0346).
    - n.underlay D18 named a kill test that cannot show it since a landing is one row, D19 cited a red from the code before that, and three comments named a landing's rows and a newest-first order of waiting readings (L0347).
    - Refuted: demon patches whose target file changed since the last demons run; the constitution asks for one red with the demon installed, and both patches still apply (tests/acceptance TestEveryDemonApplies).
    - These fixes are in v0.0.6: a test's assertion, three comments, check.py and records.
  - **Caught by no test, gate or audit: two releases published with a red scenario listed as passing.**
    - v0.0.5 listed A15 as passing and v0.0.3 listed A14; their server runs show each failing on both architectures (L0350). The run's conclusion is the gate on A01–A03, and the Status table, the notes and this review were written from the conclusion.
    - A15 was red on the runners in every server run from 433a850 on (L0348): its check opened the server account's store from the test process, and every green was in a box as root. The audit of b8e0289 returned no finding on it.
    - Recovered when the gate jobs' SUMMARY of server run 47076226106 was read line by line before the v0.0.6 tag; v0.0.6 was held.
    - What the same reading then found: A01's snapshot blind inside root-only directories on the runners (L0349); tests of the proof that could not fail the server job, and a subtest's line read as its parent's (L0351); TestSitesKeyedBySite run by no workflow but demons.yml (L0352).
    - Made structural: root-only reads cross sudo (n.proof D47, D48); the gate holds the tests of the proof (D50); check.py holds every acceptance test to a server.yml pattern (D51); release.yml refuses a release whose table or notes differ from the cited push run on the released commit (D49). `release/v0.0.3.md` and `release/v0.0.5.md` are corrected in the repository; the published release pages are not (Caveats).
    - Three rounds of independent checks on these fixes found, among others: the first structural test passed with the read moved behind a variable; a pull_request run, which tests the merge ref, was accepted as the released commit's; decodes that read no output as a result. Each is in D47–D51's negative checks.
  - **Caught by the two-run rule: a day page losing its first second.**
    - A09 was red in one of two arm64 runs of 9a0662a (server run 47093546755). The scenario's row fell in the first second after the day's 4 am cut, and the page's bound, compared as text with kept times of another width, put it on the day before (L0356).
    - The first diagnosis, a lost wake in landing, was wrong; the cause was found by reproducing the red at the run's own clock time.
    - The same comparison stood where a stretch takes its taps and minutes and where lookup takes its bounds (L0357, L0358). A09's who-and-when check had held with no heard line found (L0359).
    - Made structural: the page's cuts are written with nine digits (n.api D13); underlay.Within is the one writer of a kept-time range (n.audio D7, n.underlay D24, D25). What still compares kept times as text is listed in G244.
  - **Caught by CI's unit step and an independent recheck, not before the push: the fix for it.**
    - The first stretch fix wrapped the column in a function, so a talk landing read every tap: n.store D11's flat test was red on both architectures of ce72592 (server run 47107654526, L0360). Four packages had been run before the push, not the unit step.
    - The recheck and its skeptics then found: a bounded lookup with a source walking every row of that source (L0361); the two runs' disagreement failing the job through one step's exit alone (L0362); five mutants of check.py's allow-list no test held (L0363); a summary line a test's own words could forge (L0365); the silence watch never checked silent before the longest quiet (L0367).
    - One unit test went red once on the arm64 runner for two 30 ms sleeps (L0366); five more tests had the same shape.
  - **Caught by the release's own check failing closed, at the ask and not before: the check's read on a runner.**
    - The first ask for v0.0.6 was refused (release run 47136905388): on the runner status.py fetched neither gate job's log of the cited run and said only "no SUMMARY". It had agreed on the build's box minutes before; nothing was published.
    - The cause was read from a job made to drive the read on every push: red with gh's own reason on 281f87d (server run 47138753423), green on fcd3751 (server run 47145449806) once gh was given the flag it named (L0368).
    - No test, audit or skeptic had run the read with a runner's gh: the checks of status.py went at what it parses, and its fetch stood on a stand-in.
  - **Caught by an independent check of a fix, again** (round 9: each of the three fixes checked by two skeptics that had not written it):
    - Lookup: a speaker matched as a prefix, and a word spelled across two lines' join, passed every test (L0371); rows of one second came back in reverse time order under a docstring that said time order (L0372); a range read every row of an open to's own second (L0373).
    - The comparator and the gate: "SUMMARY printed last" was held by no test, and three kinds of unreadable results file ended the gate in a traceback (L0375).
    - The demons control: any non-zero exit read as the demon's red, a build failure included; five of check.py's refusals had no test (L0377).
  - **Caught at publish, after every build: a release's ask that changed a workflow file.**
    - v0.0.6's second ask (c999f33, from fcd3751) passed the status check and built the servers, the APK and the firmware; GitHub then refused the release's creation (release run 47151970813, publish job 144438964444: HTTP 403). Its asking commit carried one line of server.yml (L0379).
    - The same refusal had stopped v0.0.2's first ask (release run 46608388139), and this file had named the practice that avoids it under What held; nothing but a hand kept it (L0380).
    - For 39 minutes README.md on the branch said "released as v0.0.6" and its install lines named a tag that did not exist (c999f33 to 064de0a).
    - Made structural: release.yml's first step refuses such an ask before anything is built (n.proof D73, tests/acceptance/test_release_ask.py). What is read from seven runs and not from GitHub's documentation is G252.
  - **Caught by the check of baa2d34, running at the tag:** G253 (the proof) and G254 (lookup); of a second checker's four verdicts so far, three kept the finder's severity, one lowered it and none refuted.
- Since v0.0.6:
  - **Caught by an independent check of a fix** (round 11: each repair attacked by a skeptic that had not written it, and the repair of its findings attacked once more):
    - The day page: its order held by no test, then its tie (L0383, two skeptics in turn).
    - The demons' rule: what holding only the order of three steps left, then each repair held only for the case shown (L0385, two skeptics in turn).
    - The walker of seam drivers: six ways a driver naming nothing still read driven, then four more on the repair (L0396, two skeptics in turn).
    - Lookup: the first fold's loss of a match v0.0.6 made, found by running the released Find, copied word for word, beside the new one (L0392); four mutants on invalid bytes and a space beside a name (L0394).
  - **Caught by measuring before building:** G250's own account of the page's read (L0381); the probe's cost for a full walk (L0382); a confirmed finding on the probe's place in the WHERE, and the hint proposed for a one-sided lookup (L0393).
  - **Caught by two mutants printing one case:** the integrator's sweep of check.py had run the previous mutant from Python's bytecode cache (L0390). Run again with the cache off, 22 of 22 were red, each for its own case.
  - **Caught by the audit of 8ef0321** (four readers over the seven checks, each non-clean finding given to a skeptic): eight findings, all in the records or in comments and none in code or in what a test asserts; seven held and one was refuted (n.underlay D33's line). Seam drivers naming files that do not hold their tests, a crossing no seam named, two comments on when the status job runs, a citation of the wrong gap, and 245 of 561 negative_check lines moved (L0395, G258). check.py reads a driver as it reads a kill test now (n.proof D84, L0396).

## What held

- **Structure over behaviour,** where it was built in:
  - The server reads only the fields API.md names (n.api D7).
  - Every endpoint API.md names is one the app calls (test_app_to_api_test).
  - fixtures.dart is checked against the real server's shapes.
  - The Omi firmware is offered and counted installed only by the active image's hash (L0125).
  - Every demon still applies at every commit (L0132).
- **The release path.** v0.0.2's request was committed with only release files on top of a green commit, so the release's workflow files equal the branch head's. That avoids the refusal that stopped the first v0.0.2 publish. It held by hand through v0.0.5 and not at v0.0.6's second ask (L0379); release.yml refuses the difference now (n.proof D73).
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
- Since v0.0.5:
  - **The plan's books.** 491 demons killed and 0 pending, 42 of 42 seams driven, check.py clean with 8 warnings, all BLOCKED first-run prefabs.
  - **Independent checks.** Every one of the round's checks of a fix found a real case its author's tests passed (Non-events, above): 11 ledger entries and G240 on the signals track alone.
  - **Demons on the runners.** Demons run 47154770424 on baa2d34: 37 of 37 demon jobs green, each kill test green without its demon and red with it on the same runner, the longest job 13.5 of its 40 minutes (G241's Closed line); n.app_device D9 red in app run 47042973062 (its negative_check).
  - **Classes turned into structure:**
    - A reading's teaching is a record on its call, moved 0 to 1 to 2 once each (calls.taught, migration 16; L0333, G234); a call's redo charge is a record too (calls.redone, migration 17; L0343).
    - A held repeat carries the call it was held against (calls.held_turn, held_id, migration 17; L0341).
    - Land takes one row id and returns when the row has a page (L0339, L0340).
    - A20 reads the box: the pid serving the port, its start, /proc/<pid>/exe and the root's bin/ (L0323, L0324); its fetches after a rollback use Try, so a server that is not back reads red by name (L0325).
    - A demon's red stands beside its control: tests/demons/kill.sh on one runner, check.py holding the job's shape and keys (L0376, L0377).
    - The release's read of a run is made by a runner on every push (server.yml's status job, L0368), and its ask is refused when its commit changes a workflow file (n.proof D73, L0379).
    - A lookup's rows, order and pages are held by 490 enumerated lookups against a plain filter and a flat test whose store holds newer readings (L0369–L0373).
  - **Settled stays settled:** TP-02's step order (G226), the redo TP-07 names (G224) and the three lines of one landing (G229) were built as specified or restated, with the better approach left in a gap.
- Since v0.0.6:
  - **The plan's books.** 510 demons killed and 0 pending, 42 of 42 seams driven, check.py clean with 8 warnings, all BLOCKED first-run prefabs.
  - **The release path.** v0.0.6's third ask published with release.yml's refusal step run and passed (release run 47166586607; G252's second amendment: six of six asks without a workflow change published, two of two with one refused). v0.0.7 is asked the same way, by a commit that changes no workflow file. The first server run of the tree to release was red for a fault of the module proxy in one shard (run 47203349797 on 6132354); the gate refused it, and a job now fetches its modules first, a failed fetch tried again (n.proof D85, L0397, G259).
  - **Demons on the runners,** with the line each verdict read printed: demons run 47190371987, 37 of 37; app run 47190372001, five of five (G256's amendment).
  - **Classes turned into structure:**
    - check.py reads server.yml and demons.yml through one reader that refuses every form it does not read (n.proof D74, L0384), and holds the demon job whole: its steps before the control word for word, then the control, the install and the red (D75, D80–D83, L0385).
    - An app demon counts as killed only on the reporter's line for its own failed test; a patch that does not apply, a fixture that does not build and a test that does not load are named and red (D78, L0388).
    - status.py ends on gh's own reason (D79, L0389).
    - Lookup's fold is one function for words, text and who, held over every rune against a union of Unicode's four simple mappings (n.underlay D34, L0392).
    - The day page's heard rows are one ordered list held whole, over a second written at every width (n.api D16–D18, L0383).
    - A seam's driver and a kill test are read by one walker: every path in the repository, every test defined in what the path before it resolves to (n.proof D84, L0395, L0396).
  - **Settled stays settled:** G244's one fixed width and G249's index stay in their gaps as the better approach; the hint on a one-sided lookup was kept after measuring (L0393).
- Since v0.0.7:
  - **The plan's books.** 606 demons killed and 0 pending, 43 of 43 seams driven, check.py clean with 7 warnings, all BLOCKED first-run prefabs.
  - **A19 on the live provider.** Green in server runs 47264753751, 47270217785, 47276358508, 47293354878, 47304922735, 47316084921 and 47975050142, two runs on each architecture in each; the scenario's predicate was rewritten before those runs (L0400), so each green is of a check a stand-in provider shows red four ways (TestA19StandIn).
  - **Classes turned into structure:**
    - One gate, taken in the one place every networked job passes and by the one function that starts Chromium, keeps the browser and networked jobs apart in time; a refusal is a reading (n.tools D14–D19, L0404).
    - The tools' dialer refuses the DevTools port at connect time, on the address dialed, whatever name or redirect led there (n.tools D20–D25, L0407).
    - One browse task at a time, so one action's requests are one draft (n.browser D25, L0414).
    - One sum bounds a download and a session's downloads alike (n.browser D26, L0415).
    - The put goes through one root and writes regular files only; the library is read, and the release's skills laid, one name at a time under a directory checked against its name: no link is followed, there or swapped in, and nothing is waited on (n.tools D26–D33, L0413, L0419–L0421, L0423–L0426).
  - **Settled stays settled:** G016's assumed design (DevTools on a pipe, or a namespace without the host's loopback) stays in its gap as the better approach; the exclusion in time was built because it needs no new dependency. A released request's answer is not read, as before (G269), and Send, Release and the idle close were left as A12 proves them.

## What to change, ranked by damage still possible

1. **The real Omi, the real phone and the owner's tailnet.**
   - The APK ran on the owner's phone at v0.0.7 and seven faults were found that no test showed (issue 3); v0.1.0 carries them, their fixes built on branches. The tests' host built another root than the app's, so every pushed page passed its tests and drew blank on the phone.
   - The stage's light now moves every frame the app is on screen, and no phone has run it: its frame rate, its battery draw and its native memory over a long session are unmeasured (G067). No device's rasteriser has drawn the shadow pass in a test (G289); first-run item `phone.shadows` is the only check.
   - Pairing, the button, live and stored audio, and the firmware update are proven against the simulator and the emulator only (G044). First-run checklist items 1–13 (`tests/probes/omi/first_run_checklist.md`) are the only check on hardware.
   - What Omi's app does differently is unverified on hardware: the update on the app's one link (G096), the address type on Android 14+ (G060), the wake lock during sync (G061), a muted Omi (G137), recovery mode (G138).
   - The phone's three plugins meet no test on a device; checklist items phone.pair, phone.notify and phone.play are the only check (G223).
   - The tailnet is driven in CI against tailscale.com's test control server on loopback (TestTailnetPath, L0075); the owner's control plane is first-run only (owner checklist `box.tailnet`, Omi checklist `omi.away`).
2. **The browser beside the agent's own runs.**
   - A stop of the server while the browser is open closes it without the write a clean close makes: what a site set in the moments before is lost (G277). Session cookies are kept by a restore switch whose tab restore is undone by removing two files Chromium 158 names; a Chromium that names them otherwise restores the last tabs, and one test shows it, on both architectures in CI (G276).
   - The live view's reopening holds the box's lock while the page loads and GETs the kept address a second time (G272); a stop between a task's start and its count closes the browser under it (G273).
   - The gate refuses and does not queue: a networked run, library script or mechanic while the browser is open, and the browser while one runs (G016). A restart of the server empties the gate while the runner is still ending a job; a page can send a blind GET to the DevTools port.
   - What a released draft's request is answered with is read by nothing; a download it sets off is lost as the browser closes (G269: of 7 released POSTs answered with an attachment, 5 lost).
   - A browser session puts at most 64 MiB of downloads, a picked number; nothing prunes the outside folder (G269).
   - The tools' transport takes no proxy (G266); a folder renamed while the library is read is listed under both names for that exchange (G271).
   - The downloads work took three reviews, a verifier and an audit, each finding a case the last repair left (L0412–L0426); the last repair's verifier found none in the code and one in a kill test, and nothing shows another reader would find none.
3. **A message no model can take.** One past every route's ceiling is taken at turn 0 and answered by no turn (G263). An opening past every ceiling only by what came before it waits untaken with every later message, until a route that can take it answers them all (G264).
4. **Texts on a real Google account.** libgm is driven against a fake at its HTTP boundary; the live account is first-run checklist only (`tests/probes/texts/first_run_checklist.md`). What the fake assumes about redelivery and token retirement is unverified (G174, G176), and missed texts wait up to 2 h 55 min after a failed read-back (G199) or while another browser holds the session (G175).
5. **What the proof itself can miss.** Two releases went out with a red scenario read as green, and the fixes are a day old; every independent check of a fix so far has found another hole.
   - The Status check runs only on release/next and reads logs GitHub keeps 90 days (G242).
   - A run concludes success with a scenario failing: A12 was fail in four green runs before the release check refused the ask (G275, L0429).
   - Its read of a run was first made on a runner by a release's ask and failed there (L0368); a job drives it on every push now, and no check holds that job in place (G248).
   - A test of the proof dropped from both runs' SUMMARY is not missed; the structural check does not follow a closure's parameters (G243).
   - 61 of 127 assertion sites hold undriven reds alone (G220).
   - A unit test's negative windows are fixed sleeps, weaker under load; one arm64 red was reproduced only from an injected delay (G245).
   - The comparator trusts the run's log: a result line printed by anything but the harness is read as the harness's (G242).
   - check.py's reader of the workflows is no YAML parser, and nothing checks its tree against one; demons.yml's firmware job is held by its name alone; the reporter's line for a kill test that fails to load is unseen in a run (G256, G251).
   - A module fetch is tried again in server.yml alone, nothing holds the step in its jobs, and each shard still fetches and compiles (G259).
   - 271 of 749 file and line citations in the negative_checks no longer point at a failure call in the committed file; a citation is of its dated run (G258, G268).
   - GitHub's rule for the tag a release run may create is read from seven runs (G252).
6. **The clock's pass is not flat (G196).** It runs before every reply and every idle pass: 1.59 s after a year of 20 daily habits, 14.0 s after three (L0248). TP-T16 and TP-T17 build no long step history, so no test sees it.
7. **Learned failure signals on a long-lived store.** Every tool result now settles by what its step has learned.
   - The agent's own corrected failures are never redone in TP-07's sense, so an exit can stop failing for every step without readings of its own (G224).
   - A word learned from other steps' failures fails a new step's success at exit 0 (G232).
   - A redo works the reading's signals out anew (G239); the once-record and the charge are separate writes, and calls before migration 17 stand unrecorded (G240).
   - A reading at the output cap costs 6 to 7 s off the reply path's settle (G236).
   - The signals track took five checks, each finding a case the last fix missed (L0321, L0333, L0341, L0343, G240); nothing shows the sixth would find none.
8. **The box itself.** Running under the Pi 5's 16K pages (G074) and the tools sandbox on the owner's OS (G007, G071) are first-run only. The grammar holds every symbol in memory, 43 MB at a year of mail (G161), and ink state is about 2.1 KB a label (G095).
9. **Reach is not flat past other-kind holders (G231).** One reach walk read 200,390 pages at 100,000 other-kind holders; Followed, which walks the reach of each of the cue's words, 601,099. TP-T16's year does not build that shape (L0332).
10. **Parts of TP-07 and TP-01 unbuilt.** The owner's next message approves nothing (G149); an open redline's reading is covered like any other line (G184); lineage is not built (G185); the owner cannot dismiss a loop (G148).
11. **The heard wake.** A stretch cut into two rows can part a loop's lit lines and wake nothing (G229); which loops a landing lights near the line depends on arrival order (G230); a landing cut part-way leaves its row unscored and its words uncounted, and no caller lands it again (G238).
12. **Reading the owner's replies.** A short reply whose shared phrase leads it can close the newest loop instead of the one it answers (G212); the usual gap's fit can only fall, so a slower owner is never followed (G197); an order from before the last fold can no longer be kept (G213).
13. **A local model behind a listing.** A runtime that serves less than its listing fails or cuts every turn past its real window (G207); a cache-hit usage report may teach a false low limit (G211); stand-ins wait until the owner picks a model (G090).
14. **The lit exchange's walk and count.** Finding a lit line's newest whole copy walks its same-length holders, bounded by the median word, not the span (G217); 8 lit lines per beam is a number no source gives (G218); two of its guards have no demon (G222).
15. **Updates.** A rollback leaves files only the failed candidate carried, on the loader path for a library under a new name (G227); the first update from v0.0.4 or earlier waits for the owner (G216); a store from v0.0.1–v0.0.4 whose mail server rebuilds INBOX and moves dates lands that older mail again (G200).
16. **Kept times differ in width (G244).** One function writes a range over them, and lookup and the day page's heard rows are ordered by time (L0372, L0383); elsewhere text order is wrong for two times inside one second (recall's last heard, the clock's answered runs, the brief's since, search's hits and its first and last, taps and the ribbon). One fixed width written by one store function, with a migration, ends the class.
17. **A01 can still go red on a host writer** outside what dpkg and the helper records cover (G195, L0288).
18. **Lookup and search on a long-lived store, and in other languages.** A lookup of a source bounded on one side reads every source's rows past the bound: 2,505,364 pages for half a million talk rows past it (G249). Search reads every heard row, and naming a voice walks every talk row, with no test on their cost (G255). The fold knows no language: dotted and dotless i are one letter, ß never matches ss, and letters are compared as written (G257).

## Caveats

- A19 runs on the provider the repository's key names (`PLEBIAN_LIVE_KEY`, CI's alone; the owner's own key goes on the box through the app). It proves one exchange with one tool call on that provider's first listed model, twice per architecture per run.
- The app's emulator tests and the Android build run only in CI. On the owner's phone v0.0.7 showed seven faults (issue 3) that v0.1.0 carries.
- v0.1.0's APK is signed with the release's key (the repository's signing secrets), where v0.0.x were signed with the debug key: Android installs it only after the v0.0.x app is removed, and the app pairs again.
- The stand-in model has no default (G090). Until the owner picks one for the Stand-in role, stand-ins wait unwritten.
- The firmware package was built from 5c3ee52, and the release rebuilds it at da2fe01. If the release's rebuild fails, v0.0.2 ships without the package and the app shows no firmware card.
- The install rows added on 2026-12-03 went red in CI on 6b0a7e0 as they must (demons run 47028965034: n.loop D19, n.ops D60, n.proof D41 twice, D42; app run 47028965058: n.firmware D12; probes run 47028965025: s3demon); G221 closed on those runs.
- v0.0.6 is its third ask: the first was refused by the status check's read on a runner (L0368), the second at publish (L0379). It is built from 064de0a: its server run is on that commit, its app run on baa2d34 and its memory run on 31a2b4f, whose app, server, firmware and memory trees 064de0a carries unchanged (G248).
- The published release pages of v0.0.3 and v0.0.5 still list A14 and A15 as passing: GitHub refuses release edits from the build's session. `release/v0.0.3.md`, `release/v0.0.5.md` and v0.0.6's notes carry the correction.
- The check of baa2d34 was still running at v0.0.6's tag; its lookup, day-page and proof findings are fixed in v0.0.7 (G250, G253 and G254 closed) but for the one-sided lookup (G249) and G244's other lists. What it had found, v0.0.6 carries unfixed: a lookup's words do not match across the two lower-case forms of a letter ("οδος" against "ΟΔΟΣ"), a lookup of a source with one bound reads every heard row past it (G254); a day page with a heard row reads every newer reading in the store and can show two rows of one second in reverse order (G250, G244); and the proof's holes in G253. The lookup and page items are in the release's notes.
- TestOmiQuietFromStreams' red on the arm64 runner was not reproduced from load on the build's box; the waits that replace its sleeps were shown under an injected delay (L0366, G245).
- Every demon job's red beside its control is from demons run 47190371987 on 0c9311a; ed19b16 changes no file under tests/demons and not demons.yml since, and no demon's patch touches the files it does change under server/ (underlay/lookup.go, api/projections.go); every patch still applies (tests/demons TestEveryDemonApplies in the server run).
- v0.1.2 is built from 609a694: its server and app runs are on that commit; its probes run on that commit (47975050136) is red on the firmware probe alone, which holds the pin to Omi's newest CV1 release: Omi has released 3.0.26 and the package is built at 3.0.24, as v0.1.1's was; its memory run is on d519138 and its demons run on 5897b24, from which it differs in no file their workflows' paths name. Since v0.1.1 it changes the app's light and adds one first-run item to the setup skill (`phone.shadows`); the light was read by independent checks after each round of its repairs (L0445–L0457); no audit read the plan between the two releases. The server's code is v0.1.1's.
- v0.1.1 is built from d519138: its server, app and memory runs are on that commit; its probes run is on 7c87145 and its demons run on 5897b24, from which it differs in no file their workflows' paths name. Since v0.1.0 it carries issue 3's fixes, read by an integration review, and the browser's clean close, read by a verifier; no audit read the plan between the two releases.
- v0.1.0 is built from 9879a7c: its server and app runs are on that commit; its probes run is on 7c87145, from which it differs in no file probes.yml's paths name; its memory and demons runs are on 5897b24, from which it differs in no file memory.yml's paths or `tests/demons` name. Two audits read the plan before its acceptance run, at a79f8de and at 0dda19a; what the second found in the library read was repaired and that repair read by a verifier (L0422–L0426), and 9879a7c is 0dda19a with that repair, the test repair of L0427 and the live view's repair (L0428), each read by a second agent and none audited again.
- v0.0.7 is built from ed19b16: its server run is on that commit, its app run on 9f34222, from which it differs in no file app.yml's paths name, its memory run on 31a2b4f, whose memory trees it carries unchanged, and its demons run on 0c9311a.
- A20 reads the box through ss, readlink, getconf, sha256sum and cat; on a box without them it goes red, never green (G228). The pi jobs run A01–A03 only.
- Migrations 16 and 17 add calls.taught, calls.redone, calls.held_turn and held_id, and the index jobs_call (L0333, L0341–L0343); calls written before 17 carry no redo record (G240).
- TP-T16 and TP-T17 run in CI's memory workflow only. Their deep past writes only the grammar and use tables (G178), and the year replays with no sleep pass (G094) against a synthetic year (G002).
- Unverified on real hardware: the Pi's 16K pages (G074), the sandbox on the owner's OS (G007, G071), and every Omi behaviour the first-run checklists hold (G096, G060, G061, G137, G138).
