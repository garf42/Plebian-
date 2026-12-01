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
- D12: a dependency in use has no prefab row, or its row names another version than the one in use (the speech row probed the pip wheel sherpa-onnx 2.0.3 while the server links the Go binding v1.13.8; tailscale.com, go-imap, go-ical, coder/websocket had no row)
  kill_test: build/scripts/check.py check_prefab_coverage (python3 build/scripts/check.py build/)
  negative_check: seen red (2026-12-01, build session) — the coder/websocket row removed from build/prefabs.jsonl: "FAIL prefab: github.com/coder/websocket v1.8.15 (go.mod) is in use but no prefabs.jsonl row names it at that version"; the same line with the row's version written v1.8.14; and before the go-sasl and cbor rows named their module paths, two such lines
  status: killed

## clauses
- [BINDING] origin: derived — synthetic speech fixtures are generated with espeak-ng at test time (two distinct voices); the sherpa-onnx 2.0.3 pip wheel's Piper voices failed with no espeak frontend (ledger: L0005) (kill_test: tests/fixtures/test_speech_fixture_deterministic)
- [BINDING] origin: derived — every dependency in use (the server's and the fixtures' direct Go requirements, the app's dependencies) has a prefabs.jsonl row naming its module path at the version in use, probed through Plebian's own code at the boundary it calls it, twice per arch where it is arch-specific (tests/probes, probes.yml in-use job) (kill_test: build/scripts/check.py check_prefab_coverage)

## open gaps
- G002 — Remembers on a real year-long thread
