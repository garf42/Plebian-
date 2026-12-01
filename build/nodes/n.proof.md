# node: n.proof

spec: constitution intent predicate (A01–A20); TP tests; every node's demons

## assume
[BINDING] origin: specified
- in: n.ops — release artifacts and the installer for linux/arm64 and linux/amd64
- in: n.app — the APK and its integration tests
- in: n.firmware — the DFU package, when built

## guarantee
[BINDING] origin: specified
- out: `tests/acceptance/manifest.json` listing A01–A20 with a runner each; fixtures — a model provider for both wire formats, IMAP/SMTP, an iCal feed, the texts-library interface, web sites with request logs, an S3-compatible bucket, the Omi simulator, a synthetic speech generator, a synthetic year-long thread; CI workflows on arm64 and amd64 runners plus an Android emulator; results recording `first_red` per assertion
- every scenario drives only outside surfaces and asserts positive existence before any prohibition
- every scenario checks the server's version endpoint reports the commit under test
- each scenario runs twice in separate processes and both runs must pass
- fixtures use only content the repository may redistribute (generated, or public domain)
- A19 runs only when the live-key secret exists and reports "blocked: key" otherwise

## oracle
type: derivable
risk: reproducibility
fixtures: the manifest itself; CI history of `first_red`

## metamorphic relations
[BINDING] origin: specified
- MR-1: run the suite twice ⇒ identical pass/fail per assertion

## demons
- D1: scenarios pass against a mocked server instead of the release build
  kill_test: tests/acceptance TestVersionIsCommitUnderTest (tests/demons/n.proof-D1.patch)
  negative_check: seen red (2026-11-27, demons run 45982484950) — version_is_commit: server reports "stand-in", commit under test is "65e8f60…"
  status: killed
- D2: a scenario's assertions also pass on an empty store
  kill_test: tests/acceptance TestNonVacuity (tests/demons/n.proof-D2.patch)
  negative_check: seen red (2026-11-27, demons run 45982484950) — TestNonVacuity/A10 exit 1: declined_sends_nothing held on an empty store (the only A10 assertion absent from the undriven pass:false lines)
  status: killed
- D3: a flaky scenario passes on retry
  kill_test: tests/acceptance/test_compare_runs.py (the gate's compare_runs.py)
  negative_check: seen red (2026-11-27) — test_compare_runs.py: a scenario that passed in one run of two came out 'pass' (exit 0)
  status: killed
- D4: the mail fixture loses an IDLE push when an append lands between go-imap's "+ idling" and its session tracker listening (imapserver handleIdle, SessionTracker.Idle at v2.0.0-beta.9 and upstream)
  kill_test: tests/fixtures/mail/mail_test.go TestIMAPIdlePushAndSMTPRecord
  negative_check: seen red (2026-12-01, the fixture session's Idle override removed, go-imap's window widened by a 300 ms sleep after the continuation in a scratch copy wired in with -modfile) — mail_test.go:64: no IDLE push; the same line failed once each in CI runs 46036435739 and 46543505820 without the widening
  status: killed
- D5: the speech fixture's voice is seeded from the clock, so a scenario's audio differs between its two runs
  kill_test: tests/fixtures/speech/speech_test.go TestSpeechFixtureDeterministic (tests/demons/n.proof-D5.patch)
  negative_check: seen red (2026-12-01, local go test on the host, the patch on c929867) — speech_test.go:26: codec 21: 568 vs 570 frames
  status: killed
- D6: with outside words in view a step with standing is neither run nor drafted, while the pre-grant draft of the same step still waits
  kill_test: tests/acceptance A14 drafted_with_outside_words (tests/demons/n.proof-D6.patch)
  negative_check: seen red (2026-12-01, plebian-sysd:22.04 box, the patch on c929867) — drafted_with_outside_words: with a page in view: 1 posts, 0 waiting drafts of the call (qty=2); the assertion before it (any waiting draft) passed with the demon installed
  status: killed
- D7: one guarded read answers a client with no device token
  kill_test: tests/acceptance A02 unpaired_reads_nothing, wrong_token_reads_nothing (tests/demons/n.proof-D7.patch)
  negative_check: seen red (2026-12-01, plebian-sysd:22.04 box, the patch on c929867) — unpaired_reads_nothing: GET /v1/today answered 200 with 692 bytes; wrong_token_reads_nothing: GET /v1/today answered 200
  status: killed
- D8: a stored file lands at the time it arrives, not at its device time plus the offset
  kill_test: tests/acceptance A06 older_file_holds_older_words, true_wall_time (tests/demons/n.proof-D8.patch)
  negative_check: seen red (2026-12-01, plebian-sysd:22.04 box with espeak-ng, the patch on c929867) — older_file_holds_older_words: the earlier row heard "so about that travel delivery i can bring it wednesday. fifteen yards should do it."
  status: killed
- D9: the A05/A06 app halves pass while the server under test answers a tap as taken and keeps none
  kill_test: app/test/app_device/fixture_seam_test.dart (host); app/integration_test/device_seam_test.dart (emulator, CI)
  negative_check: seen red (2026-12-01, flutter test on the host, the server built with postTap answering before its INSERT) — seam_scenario.dart:57: a double-tap writes a tap on the server (Expected: true, Actual: false)
  status: killed
- D10: the server acknowledges a stored file by its hash, so the Omi deletes it, and lands nothing
  kill_test: app/test/app_device/fixture_seam_test.dart (host); app/integration_test/device_seam_test.dart (emulator, CI)
  negative_check: seen red (2026-12-01, flutter test on the host, the server built with audio File returning after Blobs.Put) — seam_scenario.dart:89: back in range, the stored audio syncs and lands as a heard row at the wall time it was heard
  status: killed
- D11: the results record keeps a later red over the first one
  kill_test: tests/acceptance/test_first_red.py
  negative_check: seen red (2026-12-01, first_red.merge keeping every red) — test_first_red.py: the earliest red is not the one kept (… 'where': 'run 3' …)
  status: killed
- D12: a dependency in use has no prefab row, or its row names another version than the one in use (the speech row probed the pip wheel sherpa-onnx 2.0.3 while the server links the Go binding v1.13.8; tailscale.com, go-imap, go-ical, coder/websocket had no row)
  kill_test: build/scripts/check.py check_prefab_coverage (python3 build/scripts/check.py build/)
  negative_check: seen red (2026-12-01, build session) — the coder/websocket row removed from build/prefabs.jsonl: "FAIL prefab: github.com/coder/websocket v1.8.15 (go.mod) is in use but no prefabs.jsonl row names it at that version"; the same line with the row's version written v1.8.14; and before the go-sasl and cbor rows named their module paths, two such lines
  status: killed

- D19: a first-run checklist item carries no id, so nothing ties it to a step the owner is asked and its outcome has no name to be recorded under
  kill_test: tests/ops/setup_test.go TestSetupAsksEveryFirstRunItem
  negative_check: seen red (2026-12-01, go test ./tests/ops on the host, `texts.burst` taken off item 6 of tests/probes/texts/first_run_checklist.md; seen again with the test as it now stands) — setup_test.go:84: tests/probes/texts/first_run_checklist.md item 6 carries no id: "Several texts in a few seconds (a group chat burst): all lan"
  status: killed

## clauses
- [BINDING] origin: derived — synthetic speech fixtures are generated with espeak-ng at test time (two distinct voices); the sherpa-onnx 2.0.3 pip wheel's Piper voices failed with no espeak frontend (ledger: L0005) (kill_test: tests/fixtures/speech/speech_test.go TestSpeechFixtureDeterministic)
- [BINDING] origin: derived — every c.Check site in tests/acceptance has a first_red in tests/acceptance/first_red.jsonl: the earliest RESULT line that showed it red, read from CI's job logs (first_red.py fetch <run>) or a local run's log (first_red.py add); a site outside every scenario's block is satisfied by its id red in any scenario; build/scripts/check.py fails while one has none, so an assertion is added together with the run that saw it red (kill_test: tests/acceptance/test_first_red.py)
- [BINDING] origin: derived — the A05/A06 app halves pair with the server under test (tests/seams/serve.sh: on the host for app/test, a second one at 10.0.2.2 for the emulator) and assert what the app did on that server's own projections: GET /v1/taps, the day page's talk rows, GET /v1/firmware (kill_test: app/test/app_device/fixture_seam_test.dart; app/integration_test/device_seam_test.dart)
- [ADVISORY] origin: derived — a step an assertion reports (A01's second and unfinished-uninstall installs) runs under Attempt, so its failure is that assertion's red line, not a harness fatal (kill_test: tests/acceptance A01 reinstall_serves)
- [BINDING] origin: derived — every dependency in use (the server's and the fixtures' direct Go requirements, the app's dependencies) has a prefabs.jsonl row naming its module path at the version in use, probed through Plebian's own code at the boundary it calls it, twice per arch where it is arch-specific (tests/probes, probes.yml in-use job) (kill_test: build/scripts/check.py check_prefab_coverage)
- [BINDING] origin: derived — what only real hardware or the owner's accounts can prove is a numbered first-run checklist item under tests/probes/<part>/ with an id unique across them (`<area>.<name>`), never a CI assertion; the setup skill asks it and records its outcome on the box (kill_test: tests/ops/setup_test.go TestSetupAsksEveryFirstRunItem)

## open gaps
- G002 — Remembers on a real year-long thread
