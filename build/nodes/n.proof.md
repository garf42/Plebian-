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
- D13: a red seen with one predicate stands for another written later under the same assertion id (the record keyed by id alone: A14 drafted_with_outside_words and A15 budget_per_model kept their old predicates' reds, L0159)
  kill_test: tests/acceptance/test_first_red.py
  negative_check: seen red (2026-12-01, local python3, first_red.missing comparing ids only) — "test_first_red.py: a red stamped for another predicate stands for words_heard's"
  status: killed
- D14: the stamp a RESULT line carries differs from the one first_red.py computes for the same site, so no red the harness prints ever counts
  kill_test: tests/acceptance TestCheckStamps (tests/demons/n.proof-D14.patch)
  negative_check: seen red (2026-12-01, local go test, the patch on 14b7a56: stamp.go keeping spaces, tabs and line breaks) — stamp_test.go:42: 116 sites stamped here, 116 by first_red.py; first difference: a03_openai_reply e63b6e8aab15 here, a03_openai_reply 3db05e88c261 there
  status: killed
- D15: a clause names a kill test that no demon of its node ever turned red, and the plan passes (round 3's audit found four such by hand: L0146, L0155)
  kill_test: build/scripts/check.py check_clause_kill_tests (python3 build/scripts/check.py build/)
  negative_check: seen red (2026-12-01, build session) — before n.proof D16: "FAIL n.proof/clauses: kill test A01 reinstall_serves is named by no demon of n.proof seen red"; with check.py's NO_DEMON_YET emptied, the eight misses it lists, one line each (n.api TestModelSwitchReplayedFirst, …, n.tools tests/tools/test_main_band_excludes_browser_defs)
  status: killed
- D16: a step an assertion reports runs on the test's own TB, so its failure ends the scenario as a harness fatal and the assertion never shows it as its red line
  kill_test: tests/acceptance TestAttempt (tests/demons/n.proof-D16.patch)
  negative_check: seen red (2026-12-01, local go test, the patch on 14b7a56) — attempt_test.go:11: install: refused (--- FAIL: TestAttempt)
  status: killed
- D17: the S3 fixture checks the access key id a request names, not its signature, so a client signing wrongly passes (G116: server/store/s3.go's signing had met no verifying server)
  kill_test: tests/fixtures/s3 TestSignedRequests (tests/demons/n.proof-D17.patch)
  negative_check: seen red (2026-12-01, local go test, the patch on 14b7a56) — s3_test.go:84: another secret: 200 OggS fixture audio bytes, want SignatureDoesNotMatch; another path: 404 NoSuchKey, want SignatureDoesNotMatch
  status: killed
- D18: the S3 fixture encodes the path twice, as SigV4 does for services other than S3, so it refuses what S3 takes
  kill_test: tests/fixtures/s3 TestSigV4Suite (tests/demons/n.proof-D18.patch)
  negative_check: seen red (2026-12-01, local go test, the patch on 14b7a56) — sigv4_test.go:79: get-utf8: signature 697b34846207a3f72246f99d74ae1ee4fe54f44bb06730c58a0d339eb079596d, AWS's 8318018e0b0f223aa2bbf98705b62bb787dc9c0e678f255a891fd03141be5d85; get-space-unnormalized likewise
  status: killed

- D19: a first-run checklist item carries no id, so nothing ties it to a step the owner is asked and its outcome has no name to be recorded under
  kill_test: tests/ops/setup_test.go TestSetupAsksEveryFirstRunItem
  negative_check: seen red (2026-12-01, go test ./tests/ops on the host, `texts.burst` taken off item 6 of tests/probes/texts/first_run_checklist.md; seen again with the test as it now stands) — setup_test.go:84: tests/probes/texts/first_run_checklist.md item 6 carries no id: "Several texts in a few seconds (a group chat burst): all lan"
  status: killed
- D20: a file among A01's churn (/swapfile) returns fs.SkipDir, which skips the rest of its directory: on a box with /swapfile at its root the snapshot read nothing from /sys onwards, /usr and /var among them, and A01 passed whatever install wrote there
  kill_test: tests/acceptance TestTreeReadsPastSkippedFile
  negative_check: seen red (2026-12-02, go test ./tests/acceptance locally, tree returning fs.SkipDir for a skipped file as snapshot did at 3d7b51e) — tree_test.go:24: a skipped file hid what follows it in its directory: /tmp/TestTreeReadsPastSkippedFile…/001/usr/bin/plebian not read (read 1 paths)
  status: killed
- D21: the Omi simulator's release package holds a 107-byte image, so the app's update against it is one upload request with no two-byte CBOR length and no offset past 65,535, and a codec that misorders those lengths passes the seam (n.firmware D12 stayed green with it)
  kill_test: tests/fixtures/omi TestPackageImageIsReleaseSize
  negative_check: seen red (2026-12-02, go test ./tests/fixtures/omi locally, Package writing the image it wrote at 3d7b51e; seen again with the test holding the release's size apart from ImageBytes) — smp_test.go:185: the package's image is 107 bytes (want 264724), an MCUboot image of 3.0.24: true; with ImageBytes lowered to 4096 instead — smp_test.go:167: ImageBytes is 4096, the release's image 264724 bytes
  status: killed
- D22: A01 allows the files of every package dpkg shows installed after install and not before, so an install that adds a package the box does not lack for what Plebian runs (recommends, an extra program) writes outside its root and A01 passes
  kill_test: tests/acceptance TestAddedKeepsToWhatTheBoxLacks
  negative_check: seen red (2026-12-02, go test ./tests/acceptance locally on the host, Ubuntu 24.04; added() counting every changed package whatever apt resolves for hostPackage) — added_test.go:23: a package apt does not resolve for what the box lacks counted as install's: /usr/bin/dpkg allowed true; beyond []; added [bash dpkg]. The install side, with the predicate as it now stands: A01 on plebian-sysd:22.04 (iproute2 its only addition) with install asking apt for recommends too (an unnumbered n.ops demon, server/ops/host.go aptInstall without --no-install-recommends) — writes_only_root_accounts_linger and uninstall_restores red on poppler-data's files (/etc/ghostscript/…, /usr/share/poppler/…), "beyond what the box lacks: [poppler-data]"
  status: killed
- D23: A01 allows nothing apt's own configured hooks write, so on a box whose apt runs a hook with every dpkg run (GitHub's Ubuntu runners: update-notifier-common's 99update-notifier) the install of a package the box lacks writes outside its root and A01 goes red with no demon (CI run 46846796528: /var/lib/update-notifier/dpkg-run-stamp, updates-available on both runners); or allows a hook's paths when install added nothing and apt never ran; or reads the hook commands but not the files they run (updates-available is named only in /usr/lib/update-notifier/update-motd-updates-available)
  kill_test: tests/acceptance TestAddedRunsWithAptsHooks
  negative_check: seen red (2026-12-02, go test ./tests/acceptance locally on the host, a hook configured through APT_CONFIG) — aptHooks returning nil: added_test.go:59: install added [bash], so apt ran its hooks, yet /var/lib/plebian-a01-hook/stamp, which a hook writes, is not allowed; the hooks appended with nothing added: added_test.go:63: install added nothing, so apt never ran, yet a hook's path is allowed; the files the hooks run not read: added_test.go:59: install added [bash], so apt ran its hooks, yet /var/lib/plebian-a01-hook/written, which a hook writes, is not allowed
  status: killed
- D24: A01 compares the state directories of the packages already on the box, which their own daemons and timers write whatever install does, so a host daemon's write in the two minutes A01 runs turns it red with no demon (CI run 46871309925: snapd's /var/lib/snapd/state.json); or leaves out every directory under /var/lib, so install keeping state outside its root goes unseen; or leaves out systemd's, so a linger flag uninstall leaves goes unseen
  kill_test: tests/acceptance TestPackageStateIsNotInstalls
  negative_check: seen red (2026-12-02, the acceptance test binary run as nobody on the host, the unowned directory made in a temporary directory; first as root under /var/lib) — every directory left out: added_test.go:82: [/tmp/TestPackageStateIsNotInstalls3799735703/001/plebian-a01-unowned], which no package owns, is left out of A01's comparison: install could keep state there unseen; systemd's left out too: added_test.go:99: /var/lib/systemd is left out of A01's comparison: a linger flag uninstall leaves would go unseen; packageState returning nothing: added_test.go:105: /var/lib/PackageKit, which dpkg says an installed package owns, is compared: its daemons' writes turn A01 red
  status: killed

- D25: a scenario's prohibition is gated on what the drive left (A01's on a snapshot taken and an uninstall run, A02's in loops over the endpoints probed, A06's on two rows), so its undriven run never evaluates it and an empty store could satisfy it unseen (CI run 46877214347: 11 of 116 sites printed no undriven RESULT line, the harness's own version_is_commit among them)
  kill_test: tests/acceptance TestNonVacuity (tests/demons/n.proof-D25.patch)
  negative_check: seen red (2026-12-02, plebian-sysd:22.04 box, release artifact built on 2c6f499 with the patch, TestNonVacuity/A02) — scenarios.go:77: A02: [wrong_token_reads_nothing@eb443158a172] never evaluated on an empty store: each must hold only with the positive it presupposes, not be skipped without it; without the patch the same box passes TestNonVacuity/A01, A02, A06 with every one of their sites red undriven
  status: killed
- D26: the app pairs with the server under test but never links the Omi it holds, and the A05/A06 app halves pass
  kill_test: app/test/app_device/fixture_seam_test.dart (host); app/integration_test/device_seam_test.dart (emulator, CI) (tests/demons/n.proof-D26.patch)
  negative_check: seen red (2026-12-02, flutter test on the host against tests/seams/serve.sh, the patch on 84788aa) — eight RESULT lines red in one run: A05 app_subscribes_button "the app never subscribed to the button", app_tap_heard "the Omi simulator answered the double-tap with {heard: false}", app_tap_written, app_one_tap "0 taps written for one double-tap", app_tap_from_omi "the newest tap came by null", app_buzzes_100ms; A06 app_stored_audio_lands, app_stored_file_deleted; seen again (2026-12-03, the same, the patch on 63fb82b, A06's prohibitions conjoined with their positives, D35): all 13 red; app.yml's app job installs it after the suite
  status: killed
- D27: the Omi simulator keeps the phone it holds when it is moved out of range, so A06's app half runs in range and its out-of-range prohibitions hold for nothing
  kill_test: app/test/app_device/fixture_seam_test.dart (tests/demons/n.proof-D27.patch)
  negative_check: seen red (2026-12-02, flutter test on the host, the fixtures CLI built with the patch on 84788aa) — six RESULT lines red: A06 app_unlinked_out_of_range "the app still holds the Omi out of range", app_tap_unheard_out_of_range "out of range, the Omi simulator answered the double-tap with {heard: true}", app_omi_records_to_storage, app_stored_audio_lands, app_no_tap_out_of_range "1 taps written for a double-tap out of range", app_no_buzz_out_of_range "1 haptics written for a double-tap out of range"; seen again (2026-12-03, the same, the patch on 63fb82b): seven A06 lines red, app_stored_file_deleted among them ("the Omi stored no file to delete: … write_seq: 0"); app.yml's app job installs it after the suite
  status: killed
- D28: a first_red record entered by hand counts as its site's red (A15/budget_per_model@16012e9d66fb: no undriven field, citing a box; the CI line of the same demon, run 46679433102, carries no stamp, so first_red.py fetch reads nothing from it)
  kill_test: tests/acceptance/test_first_red.py
  negative_check: seen red (2026-12-02, local python3, first_red.load counting every row) — "test_first_red.py: a record entered by hand counts: loaded [('A05/words_heard', '2689367b205c'), ('A09/who_and_when_in_view', '2689367b205c')]"; with the rule in, the record as found: check.py "first_red.jsonl holds a record first_red.py did not write: A15/budget_per_model@16012e9d66fb with fields ['assertion', 'at', 'stamp', 'where', 'why']"
  status: killed
- D29: a prefab row's probe names a test no file defines or a path not in the repository, so the row stands on a probe nobody can run
  kill_test: build/scripts/check.py check_prefab_probes (python3 build/scripts/check.py build/)
  negative_check: seen red (2026-12-02, build session, prefabs.jsonl as at 4347602) — "FAIL prefab model provider APIs (Anthropic Messages, OpenAI-compatible): its probe names tests/probes/models/test_live_listing, which is not in the repository"; "FAIL prefab fixture-side libraries: github.com/emersion/go-smtp v0.26.0 : its probe names TestPutGetWithKey, which no _test.go file defines"
  status: killed
- D30: an app-half predicate changes and seam_stamps.dart is not rewritten, so its RESULT lines carry another predicate's stamp
  kill_test: build/scripts/check.py check_first_red (python3 build/scripts/check.py build/)
  negative_check: seen red (2026-12-02, build session, app_one_tap's predicate written >= without first_red.py dart) — "FAIL seam_stamps.dart is not what first_red.py dart writes from seam_scenario.dart: the app halves' RESULT lines would carry stamps of other predicates"; "FAIL assertion A05/app_one_tap@e27ca6fc5aa4 has no first_red for its predicate"
  status: killed

- D31: the S3 probe exits 0 whatever MinIO answers (only a hard error from a call ended it), so probes.yml's s3 step stays green while the refusals and read-backs its prefab row records go wrong
  kill_test: tests/probes/s3 (tests/demons/n.proof-D31.patch)
  negative_check: seen red (2026-12-03, the probe built with the patch on 1dc4c75, CGO_ENABLED=0, run twice in fresh Debian 12 containers against MinIO v0.0.0-20260212201848-7aac2a2c5b7c: the patch signs "another secret" with the right one and "another region" with MinIO's own, as a MinIO that took both would answer) — both runs: "PROBE another secret: <nil>", "PROBE another region: <nil>", "PROBE failed: another secret was not answered 403; another region was not answered 400", exit 1; without the patch both runs exit 0 on the row's outcomes, same cd08955868fa6ef5; seen red again (2026-12-03, the probe built with the patch on wf/r7f-proof, run on the host against the same MinIO build) — "PROBE another secret: <nil>", "PROBE another region: <nil>", "PROBE failed: another secret was not answered 403; another region was not answered 400", exit 1; without it exit 0, same cd08955868fa6ef5; probes.yml's in-use job installs it after the s3 step (step s3demon, which fails unless the probe exits 1 on a PROBE failed line), not yet seen red there
  status: killed
- D32: a workflow job repeats a step id, or reads a steps.<id> it does not define before the reading step, so GitHub refuses the workflow or its Results step reads an outcome that is always empty (63fdb93's probes.yml: two steps with id models in in-use, none of the job's probes ran)
  kill_test: build/scripts/check.py check_workflows (python3 build/scripts/check.py build/)
  negative_check: seen red (2026-12-03, build session, check.py on .github/workflows/probes.yml as at 63fdb93) — "FAIL workflow probes.yml job in-use: step id models at line 178 repeats line 121's"; the file as it now stands with the provider step's id renamed: "line 193 reads steps.provider, which no step of the job defines" (and line 194); the speech-models cache check reading steps.speech, a later step: "line 127 reads steps.speech, a step at or after its own"
  status: killed
- D33: an app-half check() with no stamp in seam_stamps.dart (one written through an alias, which first_red.py cannot see) prints a RESULT line with an empty stamp, which counts for nothing, and passes
  kill_test: app/test/app_device/seam_checks_test.dart (tests/demons/n.proof-D33.patch)
  negative_check: seen red (2026-12-03, flutter test on the host, the patch on 63fb82b) — seam_checks_test.dart:16: Actual: [] Which: has length of <0>, "a check first_red.py cannot see held and was not failed"
  status: killed
- D34: Undriven and TestSitesReachEveryAssertion key a c.Check site by its predicate's stamp, so a gated helper site whose predicate reads like another site's (plain ok: A06 true_wall_time, A05 words_heard, A19 exchange_completed share 2689367b205c) is taken for it and goes unrequired
  kill_test: tests/acceptance TestSitesKeyedBySite; tests/acceptance TestSitesReachEveryAssertion (tests/demons/n.proof-D34.patch)
  negative_check: seen red (2026-12-03, go test ./tests/acceptance -run TestSites on the host, the patch on 5ed10f3: Sites and C.Seen keyed by stamp again) — sites_test.go:60: "two sites alike in id and predicate, at x.go:5:5 and x.go:11:4; Sites holds map[2689367b205c:{own 2689367b205c}]"; sites_test.go:43: "sites no scenario's Assert reaches, so TestNonVacuity would not require them: [helper failing_call_ran_twice@1699b95773e7 a04_a15_a16_test.go:85:4 …]"
  status: killed
- D35: an A06 app-half prohibition (unlinked, unheard tap, records to storage, no tap, no buzz out of range) holds without the app ever having held the Omi, and the deleted-file check holds with nothing stored, so with the Omi never linked those six checks pass (the review's D26 re-run at 63fdb93: five passed; the D27 log there: app_stored_file_deleted passed with write_seq 0, read_seq 0)
  kill_test: app/test/app_device/fixture_seam_test.dart (host, with n.proof D26 installed)
  negative_check: seen red (2026-12-03, flutter test on the host against tests/seams/serve.sh, tests/demons/n.proof-D26.patch on 63fb82b, 3 min 41 s) — all 13 RESULT lines red, the six conjoined ones among them: app_unlinked_out_of_range "the app never held the Omi in range", app_tap_unheard_out_of_range "out of range (the app held the Omi and lost it: false), the Omi simulator answered the double-tap with {heard: false}", app_omi_records_to_storage, app_stored_file_deleted "the Omi kept the stored file after the server answered its hash", app_no_tap_out_of_range "0 taps written for a double-tap out of range (the app held the Omi and lost it: false)", app_no_buzz_out_of_range; recorded with first_red.py add. With n.proof D27 installed (the fixtures CLI built with its patch): seven A06 RESULT lines red in one run (A05 all pass): app_unlinked_out_of_range "the app still holds the Omi out of range", app_tap_unheard_out_of_range "... answered the double-tap with {heard: true}", app_omi_records_to_storage, app_stored_audio_lands, app_stored_file_deleted "the Omi stored no file to delete: {... write_seq: 0}", app_no_tap_out_of_range "1 taps written for a double-tap out of range (the app held the Omi and lost it: false)", app_no_buzz_out_of_range "1 haptics written ..."
  status: killed
- D36: A01's Setup takes off hostPackage alone, so on a box that kept its dependencies (a CI runner: libpoppler118 and poppler-data stay) apt has no recommends to weigh, and an install that asks for recommends adds nothing and passes (CI demons run 47000472853: n.ops D39 green)
  kill_test: tests/acceptance A01 writes_only_root_accounts_linger, uninstall_restores (tests/demons/n.proof-D36.patch)
  negative_check: seen red (2026-12-03, plebian-sysd:22.04 with poppler-utils and its recommends on it, the release artifact built on 70867a0, the patch in the test) — writes_only_root_accounts_linger@c37e475804f2: "root there while serving true; install wrote outside its root: [] (packages it added: [poppler-utils]; beyond what the box lacks: []; its recommends offered: [])"; uninstall_restores@9fac78031b87: "its recommends offered: []"; without the patch the same box passes A01 with 24 packages taken off and put back, and a bare box passes with 29
  status: killed
- D37: A01 allows nothing deb-systemd-helper records for a unit a lacking package's script enables, so on a box where install's apt step puts back a package with a unit of its own (Debian 13: poppler-utils brings gnupg's packages, whose postinsts enable their user sockets) A01 goes red with nothing of Plebian's written outside its root (CI run 47011796363, pi (trixie): six .dsh-also files under /var/lib/systemd/deb-systemd-user-helper-enabled, on both prohibitions); or allows the helper's record of any unit once a script calls it, or a record under its directories when no script calls the helper, so a unit install itself enabled through it goes unseen
  kill_test: tests/acceptance TestAddedUnitRecords
  negative_check: seen red (2026-12-03, go test ./tests/acceptance locally on the host, dirmngr's postinst lines standing in) — the rule absent: added_test.go:79: a script of an added package hands dirmngr.socket to deb-systemd-helper, yet its record /var/lib/systemd/deb-systemd-user-helper-enabled/dirmngr.socket.dsh-also is not allowed; the unit not asked for: added_test.go:85: /var/lib/systemd/deb-systemd-user-helper-enabled/plebian.service.dsh-also is allowed, which is no record of a unit a script of an added package hands the helper; the helper not asked for: added_test.go:89: no script of an added package calls deb-systemd-helper, yet a record under its state directory is allowed
  status: killed
- D38: a kill_test names a test or path that does not exist (the TP nodes' tests/store/test_rebuild_hash and 28 others like it named pseudo-paths that only mapped by convention to Go funcs, so a renamed or deleted test went unseen and check.py stayed clean)
  kill_test: build/scripts/check.py check_kill_test_names (python3 build/scripts/check.py build/)
  negative_check: seen red (2026-12-03, build session, kill_test lines edited to names that do not exist) — "FAIL n.store/D1: its kill_test names TestRebuildHashes, which tests/store/store_test.go does not define"; "FAIL n.store/D3: its kill_test names tests/store/test_kill9_durable, which is not in the repository"; "FAIL n.proof/D7: its kill_test names tests/demons/n.proof-D7x.patch, which is not in the repository"; "FAIL n.proof/D8: its kill_test names A06 true_wall_times, which no assertion of tests/acceptance or the app halves is"; "FAIL n.proof/D33: its kill_test names \"a check nobody wrote\", which no file under app/ holds"; on the plan as found, after the pseudo-paths were rewritten: "FAIL n.firmware/D7: its kill_test names \"install runs Omi's update …\", which no file under app/ holds"
  status: killed
- D39: the record keeps one red per (assertion, stamp), so a demon's driven red of a prohibition is dropped wherever its undriven red came first, and first_red shows that prohibition red only through its positive conjunct (83 of 128 sites held undriven reds alone at 2f31dde)
  kill_test: tests/acceptance/test_first_red.py
  negative_check: seen red (2026-12-03, local python3, first_red.merge keying every red as undriven) — "test_first_red.py: a driven red is not kept beside the undriven one: [('A05/words_heard', '2689367b205c', True)]"
  status: killed
- D40: a demon's patch in tests/demons is installed by no workflow, so it is seen red only where someone ran it by hand, and a change to the code it attacks or to its kill test goes on unseen (n.loop D19, n.firmware D12, n.proof D31 at 2f31dde)
  kill_test: tests/demons/apply_test.go TestEveryDemonInstalled
  negative_check: seen red (2026-12-03, go test ./tests/demons on the host, the three workflows as at cf1a887) — apply_test.go:37: n.firmware-D12.patch is installed by no workflow under .github/workflows; the same for n.loop-D19.patch, n.proof-D26.patch, n.proof-D31.patch, n.proof-D33.patch (app.yml then named D26 and D33 only through "n.proof-$1", which the test cannot read: it now names each patch whole)
  status: killed

## clauses
- [BINDING] origin: derived — synthetic speech fixtures are generated with espeak-ng at test time (two distinct voices); the sherpa-onnx 2.0.3 pip wheel's Piper voices failed with no espeak frontend (ledger: L0005) (kill_test: tests/fixtures/speech/speech_test.go TestSpeechFixtureDeterministic)
- [BINDING] origin: derived — every c.Check site in tests/acceptance, and every check() site in the app's A05/A06 halves (app/test/support/seam_scenario.dart), has a first_red in tests/acceptance/first_red.jsonl for its predicate as written: the earliest RESULT line that showed it red, read from CI's job logs (first_red.py fetch <run>: the acceptance, pi, demon and app jobs) or a local run's log (first_red.py add), kept one per (assertion, stamp, undriven), so a red the drive produced (a demon, the run that broke it) stands beside the scenario's undriven red, which for a prohibition is its positive conjunct's (D39; first_red.py undriven-only lists the sites whose only reds are undriven), keyed by the stamp the line carries (the hash of the call's predicate: for Go from the sources compiled into the test binary, stamp.go; for the app halves from seam_stamps.dart, which first_red.py dart writes and check.py holds to the sources, D30; first_red.py computes the same from the sources); a line with no stamp counts for nothing, and so does a record with other fields than merge writes (D28: only a record's shape is checked, so a hand-entered record that carries exactly merge's fields still counts; nothing ties a record to a log that was read); an app-half check() with no stamp in seam_stamps.dart fails the host test, so a site first_red.py cannot see (through an alias) never runs unrecorded (D33); a site outside every scenario's block is satisfied by its id and stamp red in any scenario; build/scripts/check.py fails while one has none, so an assertion is added, or its predicate changed, together with the run that saw it red (kill_test: tests/acceptance/test_first_red.py; tests/acceptance TestCheckStamps; build/scripts/check.py check_first_red; app/test/app_device/seam_checks_test.dart)
- [BINDING] origin: derived — the A05/A06 app halves pair with the server under test (tests/seams/serve.sh: on the host for app/test, a second one at 10.0.2.2 for the emulator) and assert what the app did on that server's own projections: GET /v1/taps, the day page's talk rows, GET /v1/firmware; each A05/A06 assertion is a check() that prints its RESULT line and keeps a red without stopping; each A06 prohibition holds only with the positive it presupposes (the app held the Omi in range and then saw it go; the Omi stored a file before one is deleted, D35); the host test's timeout, 300 s, is the sum of its polls' windows (six of 30 s, the heard row's 90 s) and one 30 s window more for the work between them (G119), so one run shows every red; app.yml's app job installs D26, D27 and D33 in turn after the suite and fails unless each kill test goes red (kill_test: app/test/app_device/fixture_seam_test.dart; app/integration_test/device_seam_test.dart)
- [ADVISORY] origin: derived — a step an assertion reports (A01's second and unfinished-uninstall installs, read by reinstall_serves and install_after_unfinished_uninstall) runs under Attempt, so its failure is that assertion's red line, not a harness fatal (kill_test: tests/acceptance TestAttempt)
- [BINDING] origin: derived — every test a node's clauses name as a kill test is named by one of that node's demons seen red; check.py's NO_DEMON_YET lists a miss only as a demon owed, and lists none (the seven on record when the rule came in have their demons: n.api D10, D11, n.firmware D11, D12, n.loop D45, n.recall D28; n.tools' clause names the test its D4 saw red) (kill_test: build/scripts/check.py check_clause_kill_tests)
- [BINDING] origin: derived — the S3 fixture verifies AWS Signature Version 4 as S3 does: it computes AWS's own signature for every case of AWS's suite whose canonical form S3 shares (the path encoded once, not normalized), and refuses a request signed with another secret or key, another path, a body other than the one hashed, a date outside 15 minutes, or no x-amz-content-sha256 (kill_test: tests/fixtures/s3 TestSigV4Suite, TestSignedRequests)
- [BINDING] origin: derived — every dependency in use (the server's and the fixtures' direct Go requirements, the app's dependencies) has a prefabs.jsonl row naming its module path at the version in use, probed through Plebian's own code at the boundary it calls it, twice per arch where it is arch-specific (tests/probes, probes.yml in-use job) (kill_test: build/scripts/check.py check_prefab_coverage)
- [BINDING] origin: derived — every Go test and repository path a prefabs.jsonl row's probe names exists (a test ending in * names any test it begins); what the build can probe of a prefab whose precondition only first run meets is a row of its own (libgm against the fake Google Messages; S3Blobs against MinIO, an S3 server the build did not write, built from the Go module proxy at its pin, tests/probes/s3 in probes.yml's in-use job), so a result never stands on a row whose precondition is unmet; a probe exits 1 unless every outcome its row records holds (tests/probes/s3, as tests/probes/imap), and the s3 step fails unless both runs end on one same hash (kill_test: build/scripts/check.py check_prefab_probes; tests/probes/s3)
- [BINDING] origin: derived — each prohibition in a scenario's Assert holds only together with the positive it presupposes (A01's on the root, the accounts and the canary seen while the server served and an uninstall that ran; A02's on every guarded endpoint probed, with no token and with a token no device holds; A06's on two rows), and its undriven run (TestNonVacuity) fails while any c.Check site the Assert reaches (Sites: its own calls and those of the helpers it hands its *C to by name) goes unevaluated; sites are keyed by place (SiteKey, file:line:column of Check), never by predicate, so two that read alike are two (D34), and the box-free TestSitesReachEveryAssertion fails while a site first_red.py finds is reached by no Assert (a helper called through a value) (kill_test: tests/acceptance TestNonVacuity; tests/acceptance TestSitesKeyedBySite; tests/acceptance TestSitesReachEveryAssertion)
- [BINDING] origin: derived — A01 compares the box before install, while it serves and after uninstall, path by path, outside the root, the accounts and their linger flags, and the system packages the box lacks for what Plebian runs: those apt resolves, before install and on its refreshed index, for hostPackage asked for as install asks (--no-install-recommends), that dpkg shows installed after install at a version it did not show before; any other package install puts on or changes is beyond, its paths not allowed (D22). A01's Setup takes off hostPackage and what only it kept on the box (of its dependencies and what they recommend, those apt would remove with it), so apt has recommends to weigh on a box that had hostPackage as on a bare one, and the two package prohibitions hold only while apt, asked with recommends, offers a package beyond what the box lacks (D36). A lacking package's path is one dpkg -L lists for it, also where its directory resolves (merged /usr); a link resolving to one; /etc/ld.so.cache when its triggers or scripts call ldconfig, /var/lib/ucf when they call ucf; deb-systemd-helper's record of a unit (under its four state directories: <unit>.dsh-also, <target>.wants/<unit>, the masked <unit>) when one of its scripts hands the helper that unit (gnupg's user sockets on Debian 13, D37); a path its preinst, postinst or triggers name (fontconfig-config's /usr/local/share/fonts); once install added any of them, a path the box's apt hooks name (apt-config dump: DPkg::Pre-Invoke, Post-Invoke, Pre-Install-Pkgs, APT::Update::Pre-Invoke, Post-Invoke, Post-Invoke-Success) or a file they run by its absolute path names, since apt runs them with every dpkg run (Ubuntu's update-notifier: /var/lib/update-notifier/dpkg-run-stamp and updates-available, D23); it counts only while it is there, since uninstall leaves the packages. Trees any running host changes, apt's and dpkg's own state (/var/lib/dpkg, /var/lib/apt), and the state directories of the packages already on the box (each /var/lib/<name> dpkg says an installed package owns, but systemd's, through which install sets the linger flags: D24) are not compared, each skipped path alone, never the rest of its directory (D20). The run logs what was added and what the scripts and links rules let through (G167; on plebian-sysd:22.04 with iproute2 added, green with 29 packages added, ld.so.cache, /usr/local/share/fonts and /var/lib/ucf/{hashfile,registry} let through by those rules, and with poppler-utils alone added, nothing let through) (kill_test: tests/acceptance TestTreeReadsPastSkippedFile; tests/acceptance TestAddedKeepsToWhatTheBoxLacks; tests/acceptance TestAddedRunsWithAptsHooks; tests/acceptance TestPackageStateIsNotInstalls; tests/acceptance TestAddedUnitRecords; tests/acceptance A01 writes_only_root_accounts_linger, uninstall_restores)
- [BINDING] origin: derived — the Omi simulator's release package (fixture firmware, tests/seams/serve.sh) holds one image of Omi's own release size at the pin, 264,724 bytes (omi.signed.bin in Omi_CV1_OTA_v3.0.24.zip), so the app's update against it moves what an update of the real Omi moves; the test holds that size apart from ImageBytes, past 65,535 bytes; the seam asserts the whole image went up (kill_test: tests/fixtures/omi TestPackageImageIsReleaseSize)
- [BINDING] origin: derived — what only real hardware or the owner's accounts can prove is a numbered first-run checklist item under tests/probes/<part>/ with an id unique across them (`<area>.<name>`), never a CI assertion; the setup skill asks it and records its outcome on the box (kill_test: tests/ops/setup_test.go TestSetupAsksEveryFirstRunItem)
- [BINDING] origin: derived — in every job of every workflow under .github/workflows no two steps share an id, and every steps.<id> the job reads (a run, if, with or env, or the job's outputs) is a step of that job, and, read from a step, one before it; build/scripts/check.py fails otherwise, without a box, so a workflow GitHub would refuse, or a Results step reading an outcome that is always empty, never reaches CI (63fdb93's probes.yml: two steps with id models, D32) (kill_test: build/scripts/check.py check_workflows)
- [BINDING] origin: derived — every test and path a kill_test names, in a demon or a clause of any node, exists: a Go Test* func in the _test.go file or package directory the line names before it (else in any _test.go), a quoted test name in a file under app/, an assertion id of the scenario it follows (tests/acceptance or the app halves), a repository path, a demon's patch under tests/demons among them; build/scripts/check.py fails otherwise, as it does for a prefab's probe (D29), so a kill test names the file and Go name it runs, never a path that maps to one by convention (D38) (kill_test: build/scripts/check.py check_kill_test_names)
- [BINDING] origin: derived — every patch in tests/demons is named whole by a workflow under .github/workflows that installs it and fails unless its kill test goes red: demons.yml for the acceptance-level ones and those whose kill test is a module's Go test (a row's dir:) or firmware/build.sh, app.yml's app job for n.proof D26, D27, D33 and n.firmware D12, probes.yml's in-use job for n.proof D31 (D40) (kill_test: tests/demons/apply_test.go TestEveryDemonInstalled)

## open gaps
- G002 — Remembers on a real year-long thread
