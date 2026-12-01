# After-action review

Written from the records: `build/ledger.jsonl` (L-ids), `build/gaps.md` (G-ids), `build/seams.jsonl`, `build/nodes/*.md`, `build/prefabs.jsonl`, and CI runs on `ccr-cd23abe1-3j2vc0`. Counts come from `build/scripts/aar_counts.py` at the v0.0.2 release commit.

## Counts

- **Nodes:** 17.
- **Ledger:** 134 entries (L0001–L0134), 83 of them since v0.0.1 (L0052–L0134).
  - By node: n.app 22, n.proof 14, n.ops 14, n.app_device 11, n.loop 11, n.browser 9, n.recall 8, n.feeds 7, n.api 7, n.models 5, n.firmware 5, n.tools 4, n.underlay 4, n.grammar 3, n.audio 3, n.store 3, n.assemble 2.
- **Gaps:** 101 opened (G001–G101), 12 closed: G027, G033, G036, G045, G046, G047, G052, G072, G073, G075, G076, G080.
- **Seams:** 36 driven, 0 pending.
  - n.app->n.proof was driven by app run 46643021100: the APK on the emulator ran against the server built from the same commit.
  - n.firmware->n.proof was driven by firmware run 46643021005, which built the package.
- **Demons:** 149 killed, 0 pending; each has the red line seen in its node's `negative_check`.
  - The 10 acceptance-level demons in `tests/demons/` were all caught again in demons run 46643141642.
  - `tests/demons/apply_test.go` checks on every push that each patch still applies (L0132).
- **Prefabs:** 18 rows, 10 probed.
  - The phase-boundary audit found dependencies in use with no row (listed under Open).
- **Tests:** 192 Go test functions, 236 Flutter tests, 20 screen renders, and 2 emulator integration tests. The 20 acceptance scenarios each run twice per architecture.
- **Scenarios:** server run 46652679513, commit da2fe01, released as v0.0.2; identical on amd64 and arm64, both runs agreeing.
  - Pass: A01–A18, A20, Manifest, NonVacuity, VersionIsCommitUnderTest.
  - Blocked: A19 (no live key in CI).
  - A05 and A06 pass on both halves. The app half runs on the emulator, from the Omi simulator through the app to the server under test (app run 46652679767).
  - The install path passes on Debian 13 arm64 (pi job).
- **TP tests:** TP-T1…T17 pass.
  - TP-T17 (memory run 46643021008, both architectures): over a synthetic year, 7 re-tells and 14 repeats of a struck step in 192 calls, against 68 and 70 in 252 calls under a plain recent window of the same B.
  - TP-T16: on a million-turn store, the median time to assemble a request stays within the thousand-turn store's spread.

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

1. **TP-06's budget controller (G093).** B never moves, so n.assemble's BINDING "moves per TP-06" and A15's per-model budget do not yet hold. Being built on wf/budget.
2. **The real Omi and the real phone.**
   - Pairing, the button, live and stored audio, and the firmware update are proven against the simulator and the emulator only.
   - First-run checklist items 1–12 (`tests/probes/omi/first_run_checklist.md`) are the only check on hardware.
   - The firmware update rides the app's one link where Omi's app uses a second client (G096).
3. **Texts on a real Google account.** libgm is driven against a fake at its HTTP boundary; the live account is first-run checklist only (`tests/probes/texts/first_run_checklist.md`).
4. **Struck wording and what-followed tallies** named in params.go have no reader. Being built or retired on wf/recall2.
5. **first_red per assertion** is not recorded (n.proof). Being built on wf/proof.
6. **TP-T16's margin is thin (G092).** The young store's largest per-stage time was cleared by as little as 0.7% locally. It passed in CI on both architectures, but it can go red on a quiet runner with no bug.
7. **Tailnet reach is untested in CI** (CI runs `--no-tailnet`); first-run checklist line 8 is the only check.

## Caveats

- A19 (live model key) is blocked; the live key goes on the Pi through the app, and `PLEBIAN_LIVE_KEY` is for CI's A19.
- The app's emulator tests and the Android build run only in CI. The APK has not run on a phone.
- The stand-in model has no default (G090). Until the owner picks one for the Stand-in role, stand-ins wait unwritten.
- The firmware package was built from 5c3ee52, and the release rebuilds it at da2fe01. If the release's rebuild fails, v0.0.2 ships without the package and the app shows no firmware card.
