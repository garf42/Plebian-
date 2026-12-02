# After-action review

Written from the records: `build/ledger.jsonl` (L-ids), `build/gaps.md` (G-ids), `build/seams.jsonl`, `build/nodes/*.md`, `build/prefabs.jsonl`, and CI runs on `ccr-cd23abe1-3j2vc0`. Counts come from `build/scripts/aar_counts.py` at the v0.0.2 release commit.

## Counts

- At v0.0.4 (commit c763c21), from `build/scripts/aar_counts.py`:
  - **Nodes:** 17.
  - **Ledger:** 241 entries (L0001–L0241); 33 since v0.0.3 (L0209–L0241).
  - **Gaps:** 195 opened (G001–G195), 35 closed and G148 in part: G027, G030, G033, G035, G036, G045, G046, G047, G052, G072, G073, G075, G076, G080, G092, G093, G107, G108, G109, G110, G113, G114, G115, G116, G118, G120, G121, G122, G123, G125, G151, G154, G160, G163, G167.
  - **Seams:** 42 driven, 0 pending; new since v0.0.3: n.store->n.underlay, n.store->n.loop, n.loop->n.ops.
  - **Demons:** 302 killed, 0 pending; check.py's NO_DEMON_YET is empty, so every clause's kill test is named by a demon of its own node seen red.
  - **Prefabs:** 36 rows, 28 probed; the 8 unprobed are first-run rows (the owner's phone, Omi, accounts, bucket, Claude Code on the box, GitHub's forms).
  - **Tests:** 270 Go test functions, 32 Flutter test files (242 tests on the host), 4 emulator integration tests; the 20 acceptance scenarios each run twice per architecture.
- **Scenarios:** server run 46877214347 on c763c21 and app run 46871309794 on 46b32d4 (the same app and server code), released as v0.0.4; identical on amd64 and arm64, both runs agreeing.
  - Pass: A01–A18, A20, Manifest, NonVacuity, VersionIsCommitUnderTest.
  - Blocked: A19 (no live key in CI).
  - The install path passes on Debian 12 and Debian 13 arm64 (pi jobs).
- **TP tests:** TP-T1…T17 pass (memory run 46861627136 on 8579505, both architectures; the memory code is unchanged to c763c21).
  - TP-T17: over a synthetic year, 2 re-tells and 0 repeats of a struck step in 185 calls, against 68 and 70 in 255 calls under a plain recent window of the same B (9 and 11 at v0.0.3).
  - TP-T16: cover is flat (arm64 median 33.3 ms on the million-turn store against 43.9 ms on the thousand-turn store; amd64 57.5 against 85.1). Assemble's median is about twice the young store's (arm64 18.4 against 9.4 ms) and passes on the young store's largest (G183).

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

## Predictions named before implementation

- L0012 (deadband-bounded ink buckets) was built as planned to keep ink independent of history (L0001). It failed at scale: a bucket per use when d varied, so cost grew with history (L0117). Ink is now a sum of exponentials on 89 fixed rates.
- The v0.0.1 review ranked "TP-T16 and TP-T17 untested (G036)" fourth by damage still possible. Building them found a real defect: nothing ever wrote the covering zero point, so old facts were darkened by any common word (L0120, TestCuePinsOld).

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

## What to change, ranked by damage still possible

1. **The real Omi and the real phone.**
   - Pairing, the button, live and stored audio, and the firmware update are proven against the simulator and the emulator only.
   - First-run checklist items 1–12 (`tests/probes/omi/first_run_checklist.md`) are the only check on hardware.
   - The firmware update rides the app's one link where Omi's app uses a second client (G096).
2. **Texts on a real Google account.** libgm is driven against a fake at its HTTP boundary; the live account is first-run checklist only (`tests/probes/texts/first_run_checklist.md`), and what the fake assumes about redelivery and token retirement is unverified (G174, G176).
3. **The lamp's reach (G183).** Assemble's median on a million-turn store is twice a young store's; TP-T16 passes on the young store's spread, as cover did before L0162's fix, and can go red on a quiet runner with no bug.
4. **Every loop pass reads every answered owner message (G177).** An idle pass reads 3,088,887 pages at a million messages; TP-T16's deep past writes none, so no test sees it.
5. **An approval later than the learned question line drafts the call anew (G190).** Nothing is sent twice, but the owner's late "yes" does not send.
6. **A01 can still go red on a host writer outside /var/lib (G195).**
7. **Tailnet reach is untested in CI** (CI runs `--no-tailnet`); first-run checklist line 8 is the only check.

## Caveats

- A19 (live model key) is blocked; the live key goes on the Pi through the app, and `PLEBIAN_LIVE_KEY` is for CI's A19.
- The app's emulator tests and the Android build run only in CI. The APK has not run on a phone.
- The stand-in model has no default (G090). Until the owner picks one for the Stand-in role, stand-ins wait unwritten.
- The firmware package was built from 5c3ee52, and the release rebuilds it at da2fe01. If the release's rebuild fails, v0.0.2 ships without the package and the app shows no firmware card.
