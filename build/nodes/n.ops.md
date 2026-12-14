# node: n.ops

spec: AG-02 (spend), AG-06 (watchdog, backups, health), AG-08, AG-09; PL-06 (proposals), PL-07 (where it runs, cloud option, isolation, Tailscale, Funnel for the door), PL-08 (setup); AG-10 (the door's port and its first-run checks)

## assume
[BINDING] origin: specified
- in: n.api — the server program and its version endpoint
- in: n.store — snapshot and restore of the store and the blob store; Store.Snapshot, the one way the store is copied, owner-only from its first byte; Store.Kept, the box's own blobs beside the originals, never the bucket
- in: n.loop — an exchange's opening request as the owner lived it (Loop.Lived, Loop.Requests, Loop.Opening, Loop.ReplayModel), rebuilt from each turn's record of what its request carried (turns.bands: the strata bands' shas, the tail's length; for an opening, its spotlight, its readings filled to the line and its tool band as blobs, and the request's sha)
- in: n.firmware — the release's omi skill (server/tools/skills/omi/SKILL.md), held to the pin: the setup skill's one source for what the Omi itself does
- in: src.host — a Debian/Ubuntu or Raspberry Pi OS host with systemd; the owner's Tailscale (or Headscale) tailnet, with Funnel where the owner turns on the door (a Headscale tailnet has none, G296); optionally an S3-compatible bucket
- in: n.api — the door's listener on tsnet's Funnel 443, opened by the server program while an unrevoked door exists
- in: n.door — the `door` setup card's status and URL
- in: src.github — tags, CI, releases, issues

## guarantee
[BINDING] origin: specified
- out: release artifacts for linux/arm64 and linux/amd64 with pinned checksums (bubblewrap built among them); one program with install, update, uninstall, serve, pair, backup, restore and replay; a user-level service per account (the server; the tools user's runner) with a watchdog; the Proposals pipeline (sweep task → brief items → owner approvals → mechanic run or repository issue → candidate → replay → deploy)
- install writes nothing outside its root except its two system accounts and their linger flags, and installs no system package; uninstall removes everything else install created; a pre-existing service, directory and port on the host are untouched (L0051)
- the server joins the owner's tailnet as its own device through Tailscale's embedded library (state under the root; install prints the sign-in link, Tailscale's or a Headscale's, or takes an auth key from a file wherever root reads it); a pairing link names the tailnet address, and none is made before the box has joined; the API listens only there and on localhost, and the door alone on tsnet's Funnel 443 while it is open (n.door); every port bound on the host is one found free, and the tailnet port is HTTP's 80 on tsnet's own stack (L0036)
- with a bucket configured, audio and originals live in the bucket and nothing else changes
- nightly backups (restic) go to a second disk and an offsite destination, encrypted with the owner's key; a restore into a fresh root replays a page byte-identical
- replay gates every update (PL-06): a program candidate rebuilds every page and request since the last deploy from the store, the running program and the candidate each from one snapshot of it (each page as served; each exchange's opening request as the owner lived it, its spotlight, readings filled to the line and tool band as kept with its opening turn; a request whose rebuild is not the one whose sha its opening kept differs from what the owner lived, whatever the candidate prints); a switch of the main model replays every exchange's opening request on the candidate model, rebuilt the same way with the tool band as it is now (AG-08); any difference blocks the deploy until the owner approves exactly that difference in Settings → Proposals; a failed start after deploy rolls back to the previous version
- update from a root v0.1.3 installed runs in place (A28): before laying anything, update keeps bin, lib, config.json, both unit files and firmware under `<root>/run/previous` with a record of the running server's commit, read from its /v1/version, written last; a later update that finds that record puts it back first; a failed start puts the kept files back exactly (files they did not hold removed) and restarts the runner, then the server, and waits up to 60 s (G331) for the kept commit to answer; once the new server answers with the new version, update removes `<root>/run/previous`, then `<root>/browser` and `<root>/.browser-stage`; the new server settles what v0.1.3's pulled parts left (their waiting drafts released, never run; the mail and calendar secrets removed; the browser directory emptied) once, and only once `<root>/run/previous` is gone, so a start that fails finds v0.1.3's drafts, secrets and browser as they were; no row of the store is deleted; files outside the root and the system packages v0.1.3 put on the box are left as they are (G306, G331, G332)
- the sweep runs on its own inbound kind `sweep`, whose band is the owner's band with `search` and `fetch`; no other inbound's band holds those two (A26)
- the setup skill asks the first-run checks CI cannot prove, each a numbered item with its id in a checklist under tests/probes/<part>/ (53 ids in five checklists: door, omi, owner, tailnet, texts), among them: `door.public-443` the door reached on 443 from the public internet, `door.connected` Claude connected to the door and calling `message`, `door.unasked` Duet using the door without being asked, `door.allow-survives-update` the always-allow choice still holding after an update, `door.phone-off` a message through the door answered with the phone off, `door.texts` a question through the door answered from a text landed from the real phone (tests/probes/door/); `texts.lands` a text from the owner's real phone landing (tests/probes/texts/); `omi.tailscale-off-home` and `omi.tailscale-off-away` the Omi's audio landing as it is heard with the Tailscale app off, at home and away (tests/probes/omi/); `tailnet.expiry-off-box` and `tailnet.expiry-off-phone` the box and the phone's app joined with key expiry off, `tailnet.battery` Android's battery share for Plebian over a day with the Omi and the app's node (tests/probes/tailnet/, G307); `box.update-in-place` the newest release's update over the owner's v0.1.3 root serving the new tag, or putting v0.1.3 back and serving, and `phone.update-in-place` the phone's app updated over v0.1.3 keeps the Omi landing with no re-pair (tests/probes/owner/); an id is never reused: `omi.away` is retired, and a record whose id no step asks is history, neither passed nor open; neither the skill nor a checklist names a pulled part (mail, calendar, the agent's browser, web search on the owner's behalf, text sending) (G297, G301, G303, G304, G333)
- the setup skill has the owner turn off key expiry once for the box and once for the phone's app node, at each one's first connection, since the server cannot turn it off itself (G303)
- the brief shows each feed's last landing, model reachability, spend per model per day, disk space and days left at the current rate, the last backup and the last restore drill
- release builds are reproducible from the tagged commit in public CI

## oracle
type: derivable
risk: reproducibility
fixtures: scenarios A01, A17, A18, A20; probe `tests/probes/backup`; TestOwnerPath; tests/ops (brief, backup, speech); the v0.1.3 root from n.proof's fixture, for A28; tests/loop clock_own_test.go and replay_model_test.go; tests/ops replay_requests_test.go

## metamorphic relations
[BINDING] origin: specified
- MR-1: install, uninstall, install again ⇒ the same files and ports as the first install
- MR-2: back up, restore elsewhere, back up again ⇒ identical snapshot contents

## demons
- D1: installs a system-level unit file outside the root
  kill_test: tests/acceptance A01 (tests/demons/n.ops-D1.patch)
  negative_check: seen red (2026-11-27, demons run 45982484950) — writes_only_root_accounts_linger: install wrote outside its root: [/etc/systemd/system/plebian.service]; the patch regenerated with the same statement at cb09f13 (install's release laying moved to swapIn), its red on the regenerated patch is the demons run's to record
  status: killed
- D2: backs up the store file without its write-ahead log, so a restore loses the last turns
  kill_test: tests/ops/backup_test.go TestRestoreHoldsEveryTurn (and tests/acceptance TestA17)
  negative_check: seen red (re-run 2026-11-27) — backup_test.go:92: the restored store holds 0 of 30 sealed turns
  status: killed
- D3: deploys without replaying
  kill_test: tests/acceptance A20 (tests/demons/n.ops-D3.patch)
  negative_check: seen red (2026-11-27, demons run 45982484950) — replayed_before_deploy: updates card "deployed 65e8f60… at 2026-11-27T10:30:19Z: replayed 0 pages identical"; again on the regenerated patch (2026-12-01, demons run 46643141642) — replayed_before_deploy: updates card "deployed ac41416… at 2026-12-01T12:12:00Z: replayed 0 pages identical"
  status: killed
- D5: hands out a pairing link naming the box's localhost address while the tailnet is on but not yet joined, a code the phone can never use
  kill_test: tests/ops/pair_test.go TestPairLinkReachesThePhone
  negative_check: seen red (2026-12-01) — pair_test.go:26: tailnet on, not joined: pairing named "127.0.0.1:40401"
  status: killed
- D6: an install over a running root leaves both services running the program they started as, so the same command does not update
  kill_test: tests/acceptance/owner_test.go TestOwnerPath (install again over the root: the server's MainPID changes and Today keeps the reply under the first pairing)
  negative_check: seen red (2026-12-01, artifact of b12895f in the plebian-sysd:22.04 container) — owner_test.go:124: install over the root left the server as it was (MainPID 2121, then 2121)
  status: killed
- D7: install needs the box's tzdata for `--tz`, so a box without it installs in no named zone
  kill_test: tests/acceptance TestA01, TestA02, TestA03 on a box without tzdata (the plebian-sysd:22.04 systemd container, Ubuntu 22.04 minimal)
  negative_check: seen red (2026-12-01, artifact of b12895f in that container) — harness.go:169: plebian: --tz: unknown time zone America/Chicago
  status: killed
- D8: takes the sign-in link from tsnet's log text, where only Tailscale's own URL carries "login" (or only https ones), so a Headscale's link, or any other control server's, is never shown and install waits with nothing to open
  kill_test: tests/acceptance/tailnet_test.go TestTailnetPath/sign-in_link (tailscale.com's test control server, http on loopback)
  negative_check: seen red (2026-12-01, artifact of aced775 in the plebian-sysd:22.04 container) — tailnet_test.go:77: no "^Sign this box into your tailnet: (\\S+)$" within 2m0s (the server's journal held "go to: http://127.0.0.1:45929/auth/…"); seen red again (2026-12-01, artifact of 3295c34, whose matcher also required "login") — tailnet_test.go:77, the same line missing, the journal holding "go to: http://127.0.0.1:40597/auth/dab38390afca1be88662"; green with the link read from the IPN bus (6a4a8ff)
  status: killed
- D9: leaves `--auth-key-file` where the owner put it, so the server's account cannot read a key only root (or the owner) can, and the box never joins
  kill_test: tests/acceptance/tailnet_test.go TestTailnetPath/auth_key (the key file in a 0700 root directory)
  negative_check: seen red (2026-12-01, artifact of aced775 in the plebian-sysd:22.04 container) — tailnet_test.go:77: no "^On your tailnet as (\\S+)$" within 2m0s (the server's journal: tsnet.Up: backend: invalid authkey)
  status: killed
- D10: the owner's path ends as set up while install printed that it could not put a part on the box (`speech models not installed:`), so the box reads as working without what it needs to hear
  kill_test: tests/acceptance/owner_test.go TestOwnerPath (install's output and update's name nothing they could not do; tests/demons/n.ops-D10.patch: FetchFile opening the speech model under the URL's release directory inside --speech-from, so install prints `speech models not installed:` and goes on; demons.yml runs it on ubuntu-22.04, whose control run shows whether it passes there; its green runs are server.yml's pi docker job's)
  negative_check: seen red (2026-12-14, demons run 49192992574 at c9c4a63, amd64, job 151332440582; control `--- PASS: TestOwnerPath (123.16s)`) — owner_test.go:45: install: speech models not installed: open /home/runner/work/_temp/speech/asr-models/sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8.tar.bz2: no such file or directory; owner_test.go:184: the update did not keep the speech models install laid down; `--- FAIL: TestOwnerPath (62.69s)`; the red on record before it (2026-12-01) was install's system-package step, which install does not have
  status: killed
- D11: update, or install over a root, resets the settings the first install was given to install's defaults (the box's zone for the owner's, the tailnet back on, Tailscale for the owner's Headscale)
  kill_test: tests/acceptance/owner_test.go TestOwnerPath (installed with --tz America/Chicago and the tailnet off; `update` with no settings flags; the root's config after it)
  negative_check: seen red (2026-12-01, the tree of 3295c34 with update dropping the stored zone, plebian-sysd:22.04 container) — owner_test.go:196: after the update the root's settings are zone "UTC", tailnet false; installed with America/Chicago, tailnet off
  status: killed
- D12: install leaves the release's bubblewrap out of the root, so on a box without the host's (Debian and Raspberry Pi OS do not install it) the tools runner cannot open a sandbox and every shell step fails
  kill_test: tests/acceptance/owner_test.go TestOwnerPath (the turn's read step prints a marker with the box's machine name, and a request to the model carries it)
  negative_check: seen red (2026-12-01, the tree of 3295c34 with install copying restic only, plebian-sysd:22.04 container without bubblewrap) — owner_test.go:164: no request to the model carried the sandboxed command's output "sandbox-x86_64"
  status: killed

- D13: deploys a candidate whose replayed pages differ with no approval of that difference
  kill_test: tests/ops/brief_test.go TestDifferenceNeedsApproval
  negative_check: seen red (2026-12-01) — brief_test.go:288: a candidate whose pages differ deployed without the owner's approval
  status: killed
- D14: records the owner's approval of a change and acts on nothing
  kill_test: tests/ops/brief_test.go TestApprovedChangeBecomesIssue
  negative_check: seen red (2026-12-01) — brief_test.go:148: issues filed: []
  status: killed
- D15: re-runs the mechanic after a restart cut it short
  kill_test: tests/ops/brief_test.go TestMechanicRunsOnceOnBranch
  negative_check: seen red (2026-12-01) — brief_test.go:219: the mechanic ran 2 times
  status: killed
- D16: the restore drill reports ok without replaying a page from the restored copy, so a backup that restores turns but not what the owner reads passes as proven (AG-06)
  kill_test: tests/ops/backup_test.go TestRestoreDrillReplaysPage (and A17 backup_command_drilled)
  negative_check: seen red (2026-12-01, the drill's page comparison skipped) — backup_test.go:134: the drill after a whole backup: "ok 2026-12-01T04:19:48Z: 3 turns: 0 heard"
  status: killed
- D17: update keeps a speech model by its pin alone, though a file it laid down is missing or changed since
  kill_test: tests/ops/speech_test.go TestSpeechKeptByPins
  negative_check: seen red (2026-12-01, the sums check reading the pin line only) — speech_test.go:58: an update over a changed and a missing model file: kept 2, <nil>; browser_test.go:105: a browser missing a file of its bundle was kept
  status: killed
- D18: update downloads the speech models again though what is installed matches their pins (G073)
  kill_test: tests/ops/speech_test.go TestSpeechKeptByPins (the second fetch from an empty directory)
  negative_check: seen red (2026-12-01, every model fetched whatever its sums) — speech_test.go:52: an update over models as their pins laid them down: kept 0, open …/model.tar.bz2: no such file or directory
  status: killed
- D20: a candidate becomes ready to deploy, or its difference waits, and the owner is told nothing (G080)
  kill_test: tests/ops/brief_test.go TestOwnerToldWhatWaits
  negative_check: seen red (2026-12-01, the ready and waiting statements removed) — brief_test.go:421: a candidate ready to deploy, told: [] (all: [])
  status: killed
- D21: an approved change fails in the mechanic or in CI and the owner is told nothing (G080)
  kill_test: tests/ops/brief_test.go TestOwnerToldWhatFailed
  negative_check: seen red (2026-12-01, the failure statements removed) — brief_test.go:453: the mechanic failed and the owner was told nothing: []
  status: killed
- D22: the sweep keeps its fixed week whatever the owner asks for (G076)
  kill_test: tests/ops/brief_test.go TestSweepLearnsCadence
  negative_check: seen red (2026-12-01, the learned window ignored) — brief_test.go:162: on the third morning, four days before the week is up: 0 sweeps
  status: killed
- D23: the loop's clock also opens a bare turn for the sweep's step, so a learned cadence sweeps twice, once without the sweep's inbound
  kill_test: tests/loop/clock_own_test.go TestClockLeavesOwnClockTools
  negative_check: seen red (2026-12-01, Loop.OwnClock not read) — clock_own_test.go:31: the loop's clock opened 1 turns for a tool whose clock is the sweep's
  status: killed
- D24: a switch of the main model is ready to deploy without the owner's exchanges replayed on it (AG-08)
  kill_test: tests/ops/brief_test.go TestModelSwitchReplayedFirst
  negative_check: seen red (2026-12-01, the replay skipped) — brief_test.go:596: replayed []; u1 {… Replay:replayed 0 exchanges, each the step lived State:ready …}
  status: killed
- D25: a model named directly in a signed deploy, with no replay behind it, deploys
  kill_test: tests/ops/brief_test.go TestModelSwitchReplayedFirst
  negative_check: seen red (2026-12-01, the guard on a direct model candidate removed) — brief_test.go:582: a model switch deployed a program abcdef0123456789
  status: killed
- D26: a replayed opening request drops the turns before it, so the candidate model answers out of the context the owner's model had
  kill_test: tests/loop/replay_model_test.go TestReplayModelShowsWhereItDiffers
  negative_check: seen red (2026-12-01, the tail left out of Loop.Opening) — replay_model_test.go:46: the replayed requests (2) do not carry each opening with the turns before it
  status: killed
- D27: an approved change keeps its hands-on link (its issue, or its mechanic's remote session) but the owner has no way to open it (PL-06)
  kill_test: tests/ops/brief_test.go TestMechanicSessionLink; app/test/app/test_hands_on_link_test.dart
  negative_check: seen red (2026-12-01, the archive's open circle removed) — test_hands_on_link_test.dart: Expected: exactly one matching candidate; Actual: Found 0 widgets with widget matching predicate
  status: killed
- D28: uninstall kills an account's processes by effective uid and deletes the account at once, so a process userdel counts (its real or saved uid the account's, or one still exiting) keeps the account, and the next install finds it (MR-1)
  kill_test: tests/acceptance A01 uninstall_ends_every_process (tests/demons/n.ops-D28.patch)
  negative_check: seen red (2026-12-01, the patch on 85853af, plebian-sysd:22.04 box) — a01_test.go:300: uninstall with a process run as the server's account: userdel: user plebian is currently used by process 5375; the next install: Plebian is installed at /opt/plebian-acc-… (the root kept for the account left); before the fix (506615c) the same run ended as A17 did: Unit file plebian.service does not exist; seen red in CI (2026-12-01, demons run 46643141642 on ac41416, job 142627257543, "red, as it must be (exit 1)") — the next install: plebian: Plebian is installed at /opt/plebian-acc-1796127185085352880: sudo …/bin/plebian update --root … updates it, sudo …/bin/plebian uninstall --root … removes it; seen red again with that install under Attempt (2026-12-01, plebian-sysd:22.04 box, the patch on c929867) — uninstall_ends_every_process: uninstall said "plebian: userdel plebian: exit status 8: userdel: user plebian is currently used by process 1344; … run uninstall again" and left [plebian]; seen red again with the check conjoined with its positive (2026-12-03, plebian-sysd:22.04 box, the release artifact built with the patch on wf/r7f-proof) — uninstall_ends_every_process@af257cb17b19: "with a process run as the server's account (real uid; seen running true) uninstall said \"plebian: userdel plebian: exit status 8: userdel: user plebian is currently used by process 1556; … run uninstall again\" and left [plebian]"
  status: killed
- D29: install over the accounts an unfinished uninstall left keeps them, their homes and running managers in the removed root, so the new root's units are never found and the services never start (MR-1)
  kill_test: tests/acceptance A01 install_after_unfinished_uninstall (tests/demons/n.ops-D29.patch)
  negative_check: seen red (2026-12-01, the patch on d264080, plebian-sysd:22.04 box) — harness.go:182: install over the removed root's accounts: systemctl --user enable --now plebian-runner.service: Failed to enable unit: Unit file plebian-runner.service does not exist; that red was a harness fatal before the site was evaluated; with the install under Attempt (n.proof D16) the site prints its own: seen red (2026-12-03, plebian-sysd:22.04 box, the release artifact built with the patch on wf/r7f-proof; 14 A01 sites green) — install_after_unfinished_uninstall@cc461b4edd5b: "over what an unfinished uninstall left: served false (… systemctl --user enable --now plebian-runner.service: exit status 1: Failed to enable unit: Unit file plebian-runner.service does not exist.), its processes still running [/opt/plebian-acc-…/bin/plebian runner /opt/plebian-acc-…/bin/plebian serve]"; the same line in CI demons run 47018488909 (job 143953931683)
  status: killed
- D33: the CI follower reads the first run the mechanic's branch lists, whatever its workflow, so another workflow's run decides the change (a failed app run fails it; a passing one offers a run with no release artifact)
  kill_test: tests/ops/brief_test.go TestBranchThroughCIToCandidate
  negative_check: seen red (2026-12-01, go test ./tests/ops locally, the server.yml filter in Brief.ci removed) — brief_test.go:319: while CI runs: map[c1:{… Replay:CI failure:  State:proposed …}]
  status: killed
- D34: the candidate is the run's first build artifact, whatever its architecture, so an arm64 box is offered the amd64 program (or the reverse)
  kill_test: tests/ops/brief_test.go TestBranchThroughCIToCandidate
  negative_check: seen red (2026-12-01, go test ./tests/ops locally, Brief.artifact taking any build-* artifact) — brief_test.go:330: candidate …/run/candidates/c1/plebian-linux-amd64.tar.gz: "arm64 release bytes"
  status: killed

- D30: uninstall deletes the accounts while their linger flags, user managers and processes stay (userdel --force), so the next install's accounts, given the freed uids, start nothing: their managers are the old ones, reading units from the removed root
  kill_test: tests/acceptance A01 reinstall_serves (tests/demons/n.ops-D30.patch)
  negative_check: seen red (2026-12-01, plebian-sysd:22.04 box, the patch on c929867) — reinstall_serves: an install after the uninstall did not serve: … plebian: runuser -u plebian-tools -- env XDG_RUNTIME_DIR=/run/user/999 systemctl --user enable --now plebian-runner.service: exit status 1: Failed to enable unit: Unit file plebian-runner.service does not exist
  status: killed

- D31: install stops the host's services named like an earlier install's (systemctl stop 'plebian-*'), a pre-existing one among them
  kill_test: tests/acceptance A01 canary_untouched_during, canary_untouched_after (tests/demons/n.ops-D31.patch)
  negative_check: seen red (2026-12-01, plebian-sysd:22.04 box, the patch on c929867) — canary_untouched_during: the canary service stopped answering on its port; canary_untouched_after: the canary stopped answering after uninstall
  status: killed

- D32: uninstall reports success and removes nothing
  kill_test: tests/acceptance A01 root_removed, accounts_removed (tests/demons/n.ops-D32.patch)
  negative_check: seen red (2026-12-01, plebian-sysd:22.04 box, the patch on c929867) — root_removed: the root is still there; accounts_removed: accounts left: [plebian plebian-tools]
  status: killed

- D35: the setup skill leaves a first-run item out, so the owner is never asked it on the box and its outcome is never recorded (the id still mentioned in passing elsewhere, its own step gone)
  kill_test: tests/ops/setup_test.go TestSetupAsksEveryFirstRunItem
  negative_check: seen red (2026-12-01, go test ./tests/ops on the host, the `omi.tap` step taken out of .claude/skills/setup/SKILL.md, its id left in the records example) — setup_test.go:68: tests/probes/omi/first_run_checklist.md item 4 (omi.tap): no step of the setup skill asks it; and, once an id had to open its own bullet (a mention anywhere in a step had passed this), seen red (2026-12-01, go test ./tests/ops on the host, the `box.pages` bullet of step 7 taken out, step 1's "`box.pages` in step 7 records…" left) — setup_test.go:94: tests/probes/owner/first_run_checklist.md item 1 (box.pages): no step of the setup skill asks it (no bullet opens with its id); and on the tree merged with wf/omi (the `omi.ask` bullet of step 6 taken out) — setup_test.go:94: tests/probes/omi/first_run_checklist.md item 13 (omi.ask): no step of the setup skill asks it (no bullet opens with its id); and, once ids carry digits, seen red (2026-12-13, local go test, the item id pattern reverted to letters and hyphens) — setup_test.go:84: tests/probes/door/first_run_checklist.md item 1 carries no id: "`door.public-443` With HTTPS certificates and the `funnel` n"
  status: killed
- D36: the setup skill sends the owner to a file of the repository (a checklist, the docs, the README) to work through alone instead of asking each item in the conversation (PL-08)
  kill_test: tests/ops/setup_test.go TestSetupAsksEveryFirstRunItem
  negative_check: seen red (2026-12-01, go test ./tests/ops on the host, the skill's earlier line "The real Omi, first run: `tests/probes/omi/first_run_checklist.md`." put back in step 7) — setup_test.go:36: the setup skill sends the owner to a checklist; it asks each item in conversation; and, once any file the owner is sent to read counted (checklist paths alone had), seen red (2026-12-01, go test ./tests/ops on the host, "- The rest of the Omi: the owner reads PL-08 step 5 in `docs/plebian.md` and the README and works through it." added before step 8) — setup_test.go:61: the setup skill sends the owner to a file: "the owner reads PL-08 step 5 in `docs/plebian.md`"
  status: killed
- D37: the setup skill asks each first-run item but writes its outcome nowhere a later session can read, or where Claude Code holds each write for a prompt (`.claude/`, a protected path), or where git would carry it into a commit
  kill_test: tests/ops/setup_test.go TestSetupRecordsEachOutcome
  negative_check: seen red (2026-12-01, go test ./tests/ops on the host, the Records section and every mention of the record file taken out of .claude/skills/setup/SKILL.md) — setup_test.go:116: the setup skill has no Records section: nothing says where an outcome is written; and (the record file named `.claude/first-run.jsonl` again) — setup_test.go:130: the record file .claude/first-run.jsonl is under .claude/, a path Claude Code protects: each write waits on a prompt
  status: killed
- D38: the setup skill states Omi facts of its own (how Omi's app lets go of the pendant, the button's gestures) that drift from the omi skill the agent answers from: the walkthrough sent the owner to **Unpair Device** and Android's Bluetooth list, which Omi's app at the pinned commit shows only for a Limitless pendant
  kill_test: tests/ops/setup_test.go TestSetupTakesOmiFactsFromTheOmiSkill
  negative_check: seen red (2026-12-01, go test ./tests/ops on the host, step 6's earlier "Before pairing" line put back: "in that app **Unpair Device**, then **Forget** the Omi under Android's Bluetooth settings") — setup_test.go:166: a line about Omi's own app does not take it from the omi skill: "- Before pairing: the Omi charged and on, Bluetooth on. The Omi holds one phone link at a time: if O"; and (the omi skill's **Pairing** named as **Unpairing**) — setup_test.go:179: the setup skill names the omi skill's **Unpairing**, which it does not have
  status: killed
- D41: the update replay's record of an opening keeps no spotlight, so a rebuilt request is not the one the owner lived
  kill_test: tests/ops/replay_requests_test.go TestRequestsRebuiltAsLived
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7c-contracts, carryingOpening without c.Spot) — replay_requests_test.go:94: turn 3's rebuilt request does not hash to the sha kept at seal; replay_requests_test.go:88: turn 5's opening request, rebuilt from the store, is not the request the owner lived (spotlight kept false, readings filled to the line kept true): rebuilt 17939 bytes, lived 18928 bytes; and with the spotlight kept but left out of the rebuild: replay_requests_test.go:88: turn 1's opening request, rebuilt from the store, is not the request the owner lived (spotlight kept true, readings filled to the line kept false)
  status: killed
- D42: Prepare compares pages only, so a candidate that rebuilds a request otherwise deploys as ready
  kill_test: tests/ops/replay_requests_test.go TestCandidateRequestDiffers
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7c-contracts, Prepare skipping `turn ` lines) — replay_requests_test.go:143: a candidate rebuilding turn 2's request as bbbb: 1 pages and requests the same, these differ []; want 3, ""
  status: killed
- D43: the record of an opening keeps no reading it filled to the line, so its rebuilt request carries the reading whole
  kill_test: tests/ops/replay_requests_test.go TestRequestsRebuiltAsLived
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7c-contracts, carryingOpening without c.Cuts) — replay_requests_test.go:88: turn 5's opening request, rebuilt from the store, is not the request the owner lived (spotlight kept true, readings filled to the line kept false): rebuilt 50922 bytes, lived 18928 bytes
  status: killed
- D44: Prepare sets the running program's lines against the candidate's and never the reverse, so a request (or page) only the candidate prints is no difference
  kill_test: tests/ops/replay_requests_test.go TestCandidateRequestDiffers
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7d-contracts, Prepare without its pass over the candidate's lines, the verifier's m1a) — replay_requests_test.go:235: the running program printing "turn 1 aaaa\\nturn 2 bbbb\\n", a candidate printing "turn 1 aaaa\\nturn 2 bbbb\\nturn 3 dddd\\n": 3 pages and requests the same, these differ []; want 3, "turn 3"
  status: killed
- D45: Prepare counts a line the running program prints and the candidate leaves out as the same, so a candidate that drops an opening is ready
  kill_test: tests/ops/replay_requests_test.go TestCandidateRequestDiffers
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7d-contracts, the verifier's m1b: `if bk, ok := b[k]; !ok || a[k] == bk`) — replay_requests_test.go:235: the running program printing "turn 1 aaaa\\nturn 2 bbbb\\n", a candidate printing "turn 1 aaaa\\n": 3 pages and requests the same, these differ []; want 2, "turn 2"
  status: killed
- D46: the replay compares the two programs' rebuilds and never what the owner lived (as at 815036d), so where the running program's rebuild is not the request the owner lived both agree and nothing waits; or Requests prints the sha kept at seal for the rebuild's, so both programs print the same line whatever they rebuild
  kill_test: tests/ops/replay_requests_test.go TestRequestsRebuiltAsLived, TestCandidateRequestDiffers; tests/acceptance A28 replay_gate_difference_waits (tests/demons/n.ops-D46.patch: Requests printing the sha kept at seal in place of the rebuild's where they differ)
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7d-contracts) — Requests printing the kept sha (the verifier's m1c): replay_requests_test.go:136 (:137 as merged): turn 5 rebuilt with a tool band it did not carry prints "turn 5 50043e17…58de"; want its rebuild's sha, then "lived 50043e17…58de"; Requests without the mark: replay_requests_test.go:136 (:137 as merged): turn 5 … prints "turn 5 9f4fa880…8064"; want its rebuild's sha, then "lived 50043e17…58de"; Prepare reading the mark as any other line: replay_requests_test.go:235: the running program printing "turn 1 aaaa\\nturn 2 bbbb lived eeee\\n", a candidate printing the same: 3 pages and requests the same, these differ []; want 2, "turn 2"; with tests/demons/n.ops-D46.patch applied (2026-12-14, local go test in a copy of the tree) — replay_requests_test.go:137: turn 5 rebuilt with a tool band it did not carry prints "turn 5 9e7dd418…74d6"; want its rebuild's sha, then "lived 9e7dd418…74d6"; each of the 11 openings in v0.1.3's fixture store keeps a request sha that differs from this commit's rebuild (a probe of Loop.Requests on the fixture's store, 2026-12-14), so under the patch the candidate prints the kept sha on every line; A28's red (demons run 49192992574 at c9c4a63, amd64, job 151332440500; control `--- PASS: TestA28 (186.28s)`) — `--- FAIL: TestA28 (313.09s)`, its failing line not on record: the job's log holds no red RESULT line and no `_test.go` line, the two kinds kill.sh printed, so the scenario stopped at a fatal in another file before its assertions printed (replay_gate_difference_waits unread); kill.sh prints every `.go:N:` line from the run after it
  status: killed
- D47: Lived rebuilds an opening with the tool band as it is now, not the band its opening kept
  kill_test: tests/ops/replay_requests_test.go TestRequestsRebuiltAsLived
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7d-contracts, the verifier's m1d, a tool registered after the exchanges) — replay_requests_test.go:94: turn 1's opening request, rebuilt from the store, is not the request the owner lived (spotlight kept true, readings filled to the line kept false); replay_requests_test.go:100: turn 1's rebuilt request does not hash to the sha kept at seal (and turns 2, 3, 5)
  status: killed
- D48: Requests picks the turns since the day's start by comparing turns.at as text (as at 815036d), so a turn within the start's second stamped with a fraction ("…:00.5Z" sorts before "…:00Z") is left out; or takes only turns after the start; or skips an opening sealed before its record was kept
  kill_test: tests/ops/replay_requests_test.go TestRequestsSinceTheDayStart
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7d-contracts) — the text comparison: replay_requests_test.go:186: since 2026-11-27T15:02:00Z: request lines for turns [2 3], want [1 2 3] (turns at 2026-11-27T15:02:00.5Z, …); after the start only (the verifier's m1f): replay_requests_test.go:186: since 2026-11-27T15:04:00.5Z: request lines for turns [3], want [2 3]; skipping an opening with no kept sha (m1e): replay_requests_test.go:186: since 2026-11-27T15:02:00Z: request lines for turns [1 3], want [1 2 3]
  status: killed
- D49: the replay record of each opening goes through the store's blob store (as at 815036d), so with a bucket configured its spotlight, readings and tool band, memory-derived text, go to the owner's bucket, and a move of the originals to the bucket takes them along
  kill_test: tests/ops/replay_requests_test.go TestReplayRecordStaysOnTheBox
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7d-contracts) — carryingOpening putting through l.S.Blobs: replay_requests_test.go:314: turn 1's spotlight went to the owner's bucket; replay_requests_test.go:314: turn 1's tool band went to the owner's bucket; DirBlobs.List walking kept/: replay_requests_test.go:317: turn 1's spotlight is among the originals a move to the bucket takes (and each kept blob of turns 1, 2 and 4)
  status: killed
- D40: n.ops copies the store its own way (VACUUM INTO in Prepare and in Backup.Once, as at 4347602), so an update's replay reads a copy of mode 644 under run/candidate, a directory the tools user may enter
  kill_test: tests/ops/copy_test.go TestStoreCopiedThroughSnapshot
  negative_check: seen red (2026-12-02, local amd64 go test on wf/r7-contracts 0b120c6) — Prepare's own VACUUM INTO: copy_test.go:50: ../../server/ops/deploy.go:195 copies the store its own way: if _, err := s.DB.ExecContext(ctx, `VACUUM INTO ?`, snap); …; copy_test.go:96: the update replayed a copy of the store of mode 644, readable beyond the server's account (run/ is open to the tools user); Backup.Once's own: copy_test.go:50: ../../server/ops/backup.go:132 copies the store its own way; and the review's split form the grep misses (2026-12-03, local amd64 go test on wf/r7c-contracts, Backup.Once running `"VACUUM "+"INTO ?"`), with a stand-in restic that stats the copy it is handed — copy_test.go:119: the backup staged a copy of the store of mode 644, readable beyond the server's account; and that form made 0600 once whole, so the stage's mode checked after passed (the verifier's m4b), with each copy watched while it is written (2026-12-03, local amd64 go test on wf/r7d-contracts) — copy_test.go:151: the backup's copy of the store, watched while it was written, was seen 140239 times, at -rw-r--r--: readable beyond the server's account before it was whole; the same form in Prepare — copy_test.go:116: the update's copy of the store, watched while it was written, was seen 115042 times, at -rw-r--r--; and Store.Snapshot itself creating at 0644 then chmodding (the verifier's m4a) — copy_test.go:116, and n.store's snapshot_test.go:79: the snapshot was -rw-r--r-- while it was written (seen 135828 times)
  status: killed
- D60: the process A01 runs as the server's account before uninstall ends at once (setpriv runs true, not sleep), so uninstall finds nothing to end and uninstall_ends_every_process holds with no process in its way
  kill_test: tests/acceptance A01 uninstall_ends_every_process (tests/demons/n.ops-D60.patch)
  negative_check: seen red (2026-12-03, plebian-sysd:22.04 box, the release artifact and acceptance.test built with the patch on wf/r7f-proof; every other A01 site green) — uninstall_ends_every_process@af257cb17b19: "with a process run as the server's account (real uid; seen running false) uninstall said \"\" and left []", which the predicate before the positive (stamp ded786481e70) held; demons.yml installs it
  status: killed
- D61: the deploy helper writes "deployed" when the candidate's binary is the running one's and "rolled back" otherwise, and neither swaps nor restarts, so the updates card reads as a deploy and a rollback while the server that served before goes on serving
  kill_test: tests/acceptance A20 deployed, rolled_back_on_failed_start (tests/demons/n.ops-D61.patch)
  negative_check: seen red (2026-12-03, plebian-sysd:22.04 box, the release artifact and acceptance.test built with the patch on wf/r8-deploy; replayed_before_deploy and every other A20 site green, the status, commit and page conjuncts of both true) — deployed@8fc30036f27b: "status \"deployed prooftest …: replayed 2 pages and requests identical\", commit prooftest, the page held the reply true, unchanged true; serving pid 1092, then 1092 (started 11932.44 s after boot, the deploy asked at 11937.03) …; the root's mark \"\", then \"\" (the candidate's \"good …\")"; rolled_back_on_failed_start@c2f63593ac5e: "status \"rolled back prooftest …: the candidate did not start; the previous program is back\", … serving pid 1092, then 1092 (started 11932.44 s after boot, the broken deploy asked at 11937.96) …; the root's mark \"\""; both held under the predicates before the box's sight (deployed@a4a3e0859a09 and rolled_back_on_failed_start@7af9d4ddb280: the status, commit and page alone); demons.yml installs it; its job in demons run 47042973061 was cancelled at the job's time limit with the runner's package install hung (40 min in apt-get, the demon never installed), and its red on the runner was seen in the next (demons run 47067048566 on 4820be5): deployed@8fc30036f27b false ("serving pid 10016, then 10016 (started 393.48 s after boot, the deploy asked at 398.63) …; the root's mark \"\", then \"\"") and rolled_back_on_failed_start@aec550d5a595 false ("the broken candidate started (uptime, path) [], seen false; serving pid 10016, then 10016"); the patch regenerated with the same statement at 85da3d5 (the deploy helper's keep, swapIn and restore), its red on the regenerated patch is the demons run's to record
  status: killed
- D62: the deploy helper never lays down or starts a candidate whose binary differs from the running one: it writes "rolled back" and restarts the program that served, so a rollback reads true from the box (a new process from the kept release) while the failed start it rolls back from never happened
  kill_test: tests/acceptance A20 rolled_back_on_failed_start (tests/demons/n.ops-D62.patch)
  negative_check: seen red (2026-12-03, plebian-sysd:22.04 box, the release artifact and acceptance.test built with the patch on wf/r8-deploy-fix; deployed and every other A20 site green) — rolled_back_on_failed_start@aec550d5a595: "status \"rolled back prooftest …: the candidate did not start; the previous program is back\", commit prooftest, the page held the reply true, unchanged true (fetched: <nil>); the broken candidate started (uptime, path) [], seen false; serving pid 1159, then 1206 (started 14905.14 s after boot, the broken deploy asked at 14904.30) from \"/opt/plebian-acc-…/bin/plebian\"; the root's mark \"good …\" …"; the predicate before the broken candidate's own record (rolled_back_on_failed_start@c2f63593ac5e) held under the same mutant (the verifier's M4, every A20 site true); demons.yml installs it; seen red on the runner with the patch installed (demons run 47042973061 on 10c8a4e): rolled_back_on_failed_start@aec550d5a595 "… the broken candidate started (uptime, path) [], seen false …"; the patch regenerated with the same statement at 85da3d5 (the deploy helper's keep, swapIn and restore), its red on the regenerated patch is the demons run's to record
  status: killed
- D63: a failed start's rollback restarts without laying the kept files back, so the broken candidate stays at the root's bin/plebian and nothing serves after the rollback
  kill_test: tests/acceptance A20 rolled_back_on_failed_start, version_is_commit (tests/demons/n.ops-D63.patch)
  negative_check: seen red (2026-12-03, plebian-sysd:22.04 box, the release artifact and acceptance.test built on wf/r8-deploy-fix with the verifier's M3 patch, the statement tests/demons/n.ops-D63.patch makes; deployed and the other A20 sites green; 322.1 s) — rolled_back_on_failed_start@aec550d5a595: "status \"\", commit , the page held the reply true, unchanged false (fetched: Get \"http://127.0.0.1:40629/v1/days/2026-12-02\": dial tcp 127.0.0.1:40629: connect: connection refused); the broken candidate started (uptime, path) [[15951.93 /opt/plebian-acc-…/bin/plebian] …"; version_is_commit@fd6cf53ab2d8: "server reports \"\", commit under test is \"prooftest\""; before the rollback's fetch and VersionIsCommit were Try, the same mutant ended in the harness's fatal "GET /v1/version: … connection refused" with no RESULT line; demons.yml installs it; seen red again with tests/demons/n.ops-D63.patch itself installed (2026-12-03, plebian-sysd:22.04 box, built from 10c8a4e; "--- FAIL: TestA20 (321.13s)"): version_is_commit "server reports \"\", commit under test is \"prooftest\"" and rolled_back_on_failed_start false, the other four A20 sites true; seen red on the runner with the patch installed (demons run 47042973061 on 10c8a4e): version_is_commit@fd6cf53ab2d8 "server reports \"\", commit under test is \"10c8a4e…\"" and rolled_back_on_failed_start@aec550d5a595 "status \"\" … connection refused …"; the patch regenerated with the same statement at 85da3d5 (the deploy helper's keep, swapIn and restore), its red on the regenerated patch is the demons run's to record
  status: killed

- D64: install puts a system package on the box (a library, a host program, a recommend), so the box after install holds more than the root, the two accounts and their linger flags (A01)
  kill_test: tests/acceptance A01 writes_only_root_accounts_linger, uninstall_restores (tests/demons/n.ops-D64.patch: install running apt-get install of the distribution's restic)
  negative_check: seen red (2026-12-14, demons run 49192992574 at c9c4a63, amd64, job 151332440523; control `--- PASS: TestA01 (256.29s)`) — `--- FAIL: TestA01 (57.72s)`; installs_no_system_package: root there while serving true; dpkg showed 1522 packages before install; install changed [restic]; writes_only_root_accounts_linger: install wrote outside its root: [/usr/bin/restic /usr/share/bash-completion/completions/restic /usr/share/doc-base/restic.restic …]; uninstall_restores: after uninstall, changed: [/usr/bin/restic …]; the red names restic's package and files, so it is the demon's and not an apt failure (the patch reddens only where the runner image lacks restic)
  status: killed
- D65: update over a v0.1.3 root removes the browser before the new server answers, so a failed start rolls back to a program whose browser is gone (A28)
  kill_test: tests/acceptance A28 browser_removed_after_answer, rolled_back_to_v013 (tests/demons/n.ops-D65.patch: Install removing the root's browser and .browser-stage right after keep(), before the new server answers; a put-back restores only the kept paths, so after the failed start neither is there)
  negative_check: seen red (2026-12-14, demons run 49192992574 at c9c4a63, amd64, job 151332440431; control `--- PASS: TestA28 (248.67s)`) — `--- FAIL: TestA28 (119.88s)`; browser_removed_after_answer: after the failed start the browser's marker "" and the stage's ""; after the update (<nil>, commit "c9c4a63071b26cb374e32450b230d24b22fe60ab") browser left false, stage left false; rolled_back_to_v013 with it (the root's files hold no browser/MARKER and no .browser-stage/MARKER)
  status: killed
- D66: update over a v0.1.3 root leaves the mail or calendar secret in the root's secrets, so a credential nothing reads stays on the box; or removes them before the new server's listeners are up, so a start that fails rolls back to a v0.1.3 whose mail and calendar feeds have lost their secrets (A28)
  kill_test: tests/acceptance A28 secrets_removed_after_listen, rolled_back_to_v013 (tests/demons/n.ops-D66.patch, the early-removal half: Install deleting the mail and calendar keys from the root's secrets right after keep(), before the new server's listeners are up); the secrets-left half is ops.Pulled's, killed by tests/ops/pulled_test.go TestPulledSettledOnce (D71's red)
  negative_check: seen red, the early-removal half (2026-12-14, demons run 49192992574 at c9c4a63, amd64, job 151332440419; control `--- PASS: TestA28 (239.22s)`) — `--- FAIL: TestA28 (134.83s)`; secrets_removed_after_listen: secrets before map[calendar:true mail:true … texts:true]; after the failed start the file 1101a726…f5fe (before de217b22…2b8b); rolled_back_to_v013 with it; the secrets-left half seen red (2026-12-13, local go test, ops.Pulled keeping the secrets) — pulled_test.go:40 (:56 as merged): start 1: secrets mail "imap-pass", calendar "caldav-pass", texts "cookies"
  status: killed
- D67: update over a v0.1.3 root deletes rows (mail, calendar, drafts, the standing table's), or touches files outside the root or the packages v0.1.3 installed (A28, G306)
  kill_test: tests/acceptance A28 rows_kept, outside_untouched (tests/demons/n.ops-D67.patch, the outside half: the update writing the program on the PATH, /usr/local/bin/plebian, a file A01's churn and allowed lists do not hold; the rows half is tests/demons/n.store-D18.patch, n.store D18's)
  negative_check: seen red (2026-12-14, demons run 49192992574 at c9c4a63, amd64, job 151332440375; control `--- PASS: TestA28 (200.67s)`) — `--- FAIL: TestA28 (94.76s)`; outside_untouched: the update (<nil>) changed packages [] and wrote outside its root [/usr/local/bin/plebian] (of 949658 paths read before it)
  status: killed
- D68: a failed start after an update from v0.1.3 does not put v0.1.3's program back, or puts it back on a store it cannot open (A28, G314)
  kill_test: tests/acceptance A28 rolled_back_to_v013 (tests/demons/n.ops-D68.patch: the deferred rollback saying the program is back and serving without putting it back); the half of a store the program put back cannot open is n.store D19's, killed by tests/ops/v013_test.go TestOlderProgramOpensNewerStore
  negative_check: seen red (2026-12-14, demons run 49192992574 at c9c4a63, amd64, job 151332440335; control `--- PASS: TestA28 (227.89s)`) — `--- FAIL: TestA28 (231.67s)`; rolled_back_to_v013: update from a release that cannot start: exit status 1 …; its server started (uptime, path) [[565.88 /opt/plebian-acc-…/bin/plebian] [566.08 …] [566.33 …] [566.58 …] [566.83 …]]; then serving "" "" (v0.1.3 "5f04db98d095ccfdf39339ee79b8a40555f249cb") … the token read false; drafts waiting [] (read false)
  status: killed
- D69: the sweep runs on the owner's inbound, so its band lacks `search` and `fetch`, or another inbound's band carries them (A26)
  kill_test: tests/ops/brief_test.go TestSweepWeekly (the sweep is enqueued as inbound kind `sweep`); tests/loop/sweep_band_test.go TestWebReadsOnlyInTheSweep (that kind's turn carries `search`, an owner's does not); tests/acceptance A26 sweep_band_only
  negative_check: seen red (2026-12-13, local go test, the sweep's inbound written as a plain clock turn, without core.SweepMeta) — sweep_band_test.go:41: the sweep's exchange ran search 0 times; the other (every turn given the sweep band) — sweep_band_test.go:33: an owner exchange ran search 1 times; A26 sweep_band_only not yet seen red
  status: open
- D71: an update from v0.1.3 that is an approved deploy (the deploy helper swaps bin and lib and restarts; no install runs) leaves the mail and calendar secrets in the secrets file and the browser profile's Google cookies under `<root>/browser`, since only `plebian install` and `plebian update` clean them (G306)
  kill_test: tests/ops/pulled_test.go TestPulledSettledOnce (ops.Pulled at each start of the new server, twice)
  negative_check: seen red (2026-12-13, local go test, ops.Pulled keeping the secrets) — pulled_test.go:40 (:56 as merged): start 1: secrets mail "imap-pass", calendar "caldav-pass", texts "cookies"; the other (Pulled emptying another directory) — pulled_test.go:52 (:59 as merged): start 1: the browser directory still holds 1 entries
  status: killed
- D70: the setup skill leaves out a first-run check of the door, the texts from the real phone, the Omi with the Tailscale app off, key expiry or the phone's update in place, or the step turning key expiry off, so what only the owner's box, phone and Claude account can show is never asked (G297, G301, G303, G304)
  kill_test: tests/ops/setup_test.go TestSetupAsksEveryFirstRunItem (every checklist id opens one bullet of the setup skill; a checklist item that has key expiry turned off needs a `- Key expiry` bullet in a numbered step that names its id and says the owner turns key expiry off)
  negative_check: seen red (2026-12-14, local go test in copies of the tree holding .claude and tests/probes, one bullet of .claude/skills/setup/SKILL.md removed at a time) — setup_test.go:101 on 6e27feb (:104 as merged): tests/probes/door/first_run_checklist.md item 1 (door.public-443): no step of the setup skill asks it (no bullet opens with its id), and the same line for door.connected, texts.lands, omi.tailscale-off-away, tailnet.expiry-off-box and phone.update-in-place; the box's `- Key expiry` bullet removed, or reworded so it does not have the owner turn key expiry off (the bullet and its id kept) — setup_test.go:114: tests/probes/tailnet/first_run_checklist.md item 1 (tailnet.expiry-off-box): no step of the setup skill has the owner turn key expiry off (no bullet opening with Key expiry names it and says the owner turns key expiry off); the phone's bullet reworded the same way — setup_test.go:114, the same line for item 2 (tailnet.expiry-off-phone)
  status: killed
- D72: the new server settles v0.1.3's pulled parts (drafts released, mail and calendar secrets removed, the browser emptied) while `<root>/run/previous` is still there, so a start that fails after listening puts v0.1.3 back on a root that has lost its secrets, its browser profile and its waiting drafts (G306, G332)
  kill_test: tests/ops/pulled_test.go TestSettleWaitsForConfirmedStart
  negative_check: seen red (2026-12-13, local go test, Settle's run/previous gate disabled) — pulled_test.go:87: with run/previous present: settled true (<nil>); the mail draft "released", the mail key kept false, the browser profile kept false
  status: killed
- D73: laying a release or a deploy candidate keeps the unpacker's owner, so a release `plebian update` lays as root is owned by the account that unpacked it, which can then replace the program root starts
  kill_test: server/ops/swap_test.go TestReleaseLaidAsRootIsRoots
  negative_check: seen red (2026-12-13, local go test as root, swapIn giving every file its source's owner whatever its flag) — swap_test.go:117: bin/plebian laid as root is owned by 1000:1000, the unpacker's; want 0:0
  status: open
- D74: a put-back lays the kept files over the root and leaves what the failed update added beside them (a binary, a library, a half-written file, a kept path that was absent at keep), so the program put back is not the one that ran
  kill_test: server/ops/swap_test.go TestRestoreIsExact
  negative_check: seen red (2026-12-13, local go test, restore's removal of files keep did not see disabled) — swap_test.go:71: after the put-back the root holds bin/bwrap=bw bin/plebian.real=new … lib/b.so=b lib/c.so.new=half … not as before; and (restore leaving kept paths absent at keep) — swap_test.go:71: after the put-back the root holds … firmware/omi.zip=fw … not as before
  status: killed
- D75: an update cut off after its swap leaves `<root>/run/previous` the only copy of v0.1.3, and the next update discards it and keeps the half-new root, so nothing can put v0.1.3 back (G331)
  kill_test: server/ops/swap_test.go TestKeepAfterCutOffUpdate
  negative_check: seen red (2026-12-13, local go test, keep ignoring an existing kept.json) — swap_test.go:91: the second keep: commit "half-commit", run/previous/bin/plebian "half", bin/plebian.real left true; want old, v013, gone
  status: killed
- D76: a migration deletes rows v0.1.3 wrote (the mail and calendar heard rows), so v0.1.3's store no longer rebuilds every turn it sealed and the cue that lit a mail row lights nothing (A28, G306)
  kill_test: tests/ops/v013_test.go TestV013StoreRebuildsAsSealed, TestV013SettledOnFirstStart
  negative_check: seen red (2026-12-13, local go test, a migration appended deleting the mail and calendar heard rows) — v013_test.go:134: replay --verify on v0.1.3's store: 17 turns, 1 heard rows, <nil>; v0.1.3 sealed 17 and landed 54; TestV013SettledOnFirstStart beside it: the cue lit "", not heard row 54
  status: killed
- D77: the store refuses a schema ahead of the program's, so v0.1.3 put back after a start that migrated cannot open its store (A28, G314)
  kill_test: tests/ops/v013_test.go TestOlderProgramOpensNewerStore
  negative_check: seen red (2026-12-13, local go test, the migration refusing a schema ahead) — v013_test.go:177: a store at schema 18 (this program's 17) refused: store: schema 18 is ahead of this program's 17
  status: killed
- D78: the first start over v0.1.3's store leaves what its pulled parts left: a pulled draft waiting (an owner's word on it would settle it failed, the tool being in no band, where the update releases it), the mail or calendar secret, the browser profile, the pulled feeds on the health list, or the mail row the cue lights missing from the opening request (A28, G306)
  kill_test: tests/ops/v013_test.go TestV013SettledOnFirstStart
  negative_check: seen red (2026-12-13, local go test, Pulled without ReleasePulled, the statement of the A28 released demon) — v013_test.go:223: pulled draft 1 is "waiting" after start 1; want released; (the secrets loop skipped) — v013_test.go:254: secret "calendar" in the secrets file: true; (the browser not emptied) — the browser directory holds 2 entries (<nil>); (the health's landing filter removed) — the health lists feeds [calendar mail texts]; of v0.1.3's (calendar, mail, texts) only texts still lands; (the exchange given no heard rows) — no request opening the cue's exchange carried <heard id="54" source="mail">; the lines after the first two predate b5aeccf; the part "no tool call more" not seen red (no plausible mutation runs a pulled tool)
  status: killed
- D79: the setup skill or a first-run checklist keeps a step or check for a pulled part (mail, calendar, the agent's browser, web search on the owner's behalf, text sending), so the owner is walked through a part the release does not have
  kill_test: tests/ops/setup_test.go TestSetupNamesNoPulledPart
  negative_check: seen red (2026-12-13, local go test, the setup skill as before the streamline in a copy of the tree: 22 lines flagged) — setup_test.go:206: .claude/skills/setup/SKILL.md:3 names a pulled part ("mail"); (a "## 12. Mail" step appended) — setup_test.go:206: .claude/skills/setup/SKILL.md:241 names a pulled part ("Mail"): "## 12. Mail"; (an omi.away item with "replies to a text" appended) — setup_test.go:206: tests/probes/omi/first_run_checklist.md:22 names a pulled part ("replies to a text")
  status: killed
- D80: the backup loop calls its night's tick (Backup.Cut) only when backups are set, so on a box with no backup the door's certificate is never asked for and a quiet door's certificate lapses (G302)
  kill_test: tests/ops/cut_test.go TestCutRunsAtPageCut
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at ec39025, Cut called only after the backup config check) — cut_test.go:39 (as merged, the wait(1) call; its helper's Fatalf is at :30): 0 cuts, want 1
  status: killed

## clauses
- [ADVISORY] origin: derived — install and update reach each account's user manager through `systemctl start user@<uid>.service` (systemd returns once it is ready) and the manager's own socket; measured: on a box without dbus-user-session, the wait for a user bus that never came made install 140 s longer and `systemctl --user -M <account>@` fails there ("Transport endpoint is not connected")
- [BINDING] origin: derived — the brief's item ids name what the owner decides: c<n> a change (approve), d<n> a differing candidate (approve accepts exactly that difference), u<n> a ready candidate (deploy); the mechanic runs once, as the tools user with the network, on plebian/brief-<id>, and CI's server workflow artifact build-<arch> is the candidate (kill_test: tests/ops/brief_test.go TestBranchThroughCIToCandidate)
- [ADVISORY] origin: derived — probe: restic 0.20.0 restored 280 MiB (store + audio) byte-identical on two runs; repository 154 MB for random data (prefab: restic 0.20.0)
- [BINDING] origin: derived — `plebian backup` runs Backup.Once as the server's account, one backup at a time on a root (an exclusive lock on run/backup.lock; the stage path stays fixed so restic finds its parent snapshot); after each backup the drill restores it, rebuilds every sealed turn and replays the newest page against the snapshot sent (kill_test: tests/ops/backup_test.go TestRestoreDrillReplaysPage; A17 backup_command_drilled)
- [BINDING] origin: derived — what install lays down from a pinned download keeps a sha256sum-format sums file beside it (the pin, then each file); update keeps it only when the release's pin is the recorded one and every file hashes as recorded (kill_test: tests/ops/speech_test.go TestSpeechKeptByPins)
- [BINDING] origin: derived — the brief comes to the owner through the loop's question inbound (AG-07), at the state moves that need the owner: u ready, d waiting, a change failed (mechanic, CI, replay) or filed as an issue, a mechanic's session link; never on the owner's own approval (kill_test: tests/ops/brief_test.go TestOwnerToldWhatWaits, TestOwnerToldWhatFailed)
- [BINDING] origin: derived — the sweep's step is `propose`; its cadence is loop.Window over propose's answered runs, else a week since the last sweep; the loop's clock leaves `propose` (Loop.OwnClock) (kill_test: tests/ops/brief_test.go TestSweepLearnsCadence; tests/loop/clock_own_test.go)
- [BINDING] origin: derived — the sweep's turn opens on inbound kind `sweep`, whose band is the owner's with `search` and `fetch`; the band is read from the inbound kind alone (A26) (D69) (kill_test: tests/ops/brief_test.go TestSweepWeekly; tests/loop/sweep_band_test.go TestWebReadsOnlyInTheSweep)
- [BINDING] origin: derived — A28: update over a v0.1.3 root keeps bin, lib, config.json, both units and firmware to put back, puts v0.1.3 back serving with its pulled drafts still waiting after a candidate that fails to start, removes `<root>/browser` and `<root>/.browser-stage` only after the new server answers with the new version, removes the mail and calendar secrets only once the start is confirmed, deletes no row, and leaves what lies outside the root (D65, D66, D67, D68) (kill_test: tests/acceptance A28 browser_removed_after_answer, secrets_removed_after_listen, rows_kept, outside_untouched, rolled_back_to_v013)
- [BINDING] origin: derived — a change whose candidate is `model:<provider> <model>` is replayed by Loop.ReplayModel on every exchange since the last deploy (opening requests rebuilt from bands, tail, inbound, and the spotlight and readings filled to the line its opening kept) and recorded as u/d like a program; deploying it calls SwitchModel (api.SetRole main) without a second replay; a model candidate outside a ready item is refused (kill_test: tests/ops/brief_test.go TestModelSwitchReplayedFirst; tests/loop/replay_model_test.go)
- [BINDING] origin: specified — PL-06 for a program candidate: `plebian replay --pages <day> --store <copy>` prints each page's sha from that day on, then `turn <n> <sha>` for each exchange opened since that day's start (every turn by id from the first sealed at or after it, its wall time read as a time, an opening sealed before its record was kept among them), the sha of its opening request as Loop.Lived rebuilds it from the store, never the sha kept at seal, followed by ` lived <kept sha>` when the opening kept a sha and it is another; Prepare runs it with the running program and the candidate on one Snapshot copy, and the difference is each page or request that either prints and the other does not print the same, and each request the running program marks as not lived (kill_test: tests/ops/replay_requests_test.go TestCandidateRequestDiffers, TestRequestsSinceTheDayStart, TestRequestsRebuiltAsLived)
- [BINDING] origin: derived — an exchange's opening turn keeps, in turns.bands, what no row holds: its spotlight, its readings filled to the line (by turn) and its tool band, each a blob by its sha, and the sha of its request as built; Loop.Lived rebuilds from the store alone the body the model received, its reply's room aside, with the spotlight, with a reading filled to the line and with the tool band it carried though the tools changed since (kill_test: tests/ops/replay_requests_test.go TestRequestsRebuiltAsLived)
- [BINDING] origin: derived — PL-07 with a bucket: an opening's replay record (spotlight, readings filled to the line, tool band) is put in the store's kept blobs (Store.Kept: data/blobs/kept, a directory, never the bucket); a move of the originals to the bucket lists <blobs>/<ab>/<sha> alone and leaves kept/, and the nightly backup and a restore carry it with the blob directory; each opening rebuilds as lived with the bucket set (kill_test: tests/ops/replay_requests_test.go TestReplayRecordStaysOnTheBox)
- [BINDING] origin: derived — n.store → n.ops snapshot: every copy n.ops makes of the store (Backup.Once's stage, Prepare's replay copy under run/candidate) is Store.Snapshot's, owner-only from its first byte, so the programs an update replays and the restic a backup runs read a copy the tools user cannot open (each watched while it is written and seen at 0600 only, under umask 0, with no restic installed); no file of the server but server/store's names VACUUM INTO (kill_test: tests/ops/copy_test.go TestStoreCopiedThroughSnapshot)
- [BINDING] origin: derived — a deploy is seen from the box, not from the server's status: after a good deploy the process serving the API port is a new one, started after the deploy was asked, running the root's bin/plebian as it now is (no " (deleted)"), the root holding the candidate's files (A20's candidates carry a mark in bin/ beside the artifact's binary); after a failed start the broken candidate's bin/plebian was started from the root's path after that deploy was asked (A20's broken candidate records each start of its `serve` in the root's run/), and then a newer process serves, from the release that served before the broken candidate (kill_test: tests/acceptance A20 deployed, rolled_back_on_failed_start; n.ops D61, D62, D63)
- [ADVISORY] origin: derived — acceptance as run with Store.Snapshot the one copy of the store (2026-12-02, local amd64, a fresh plebian-sysd:22.04 box, the release artifact built in plebian-setup-build:22.04 from wf/r7-contracts 0e8b9a2; shared cores): A20 green (83.9 s; 6 assertions true, replayed_before_deploy among them, the update's replay reading the Snapshot copy under run/candidate as the server's account), A03, A04 and A15 green beside it
- [ADVISORY] origin: derived — acceptance as run with the request replay marking what was not lived and the replay record in the kept blobs (2026-12-03, local amd64, a fresh plebian-sysd:22.04 box, the release artifact built in plebian-setup-build:22.04 from wf/r7d-contracts af87cb0): A20 green (73.8 s, 6 assertions true, replayed_before_deploy among them), A04 green (6 assertions true)
- [ADVISORY] origin: derived — acceptance as run with A20 reading the deploy from the box (2026-12-03, local amd64, two fresh plebian-sysd:22.04 boxes, the release artifact built in plebian-setup-build:22.04 from wf/r8-deploy): A20 green twice (81.0 s and 77.3 s, 6 assertions true, deployed and rolled_back_on_failed_start among them), TestNonVacuity/A20 green beside the first (every A20 site red undriven); again with the broken candidate's starts read from the box (wf/r8-deploy-fix): A20 green (76.6 s, 6 assertions true), TestNonVacuity green beside it (every A20 site red undriven); again on the merged tree (10c8a4e, three fresh boxes): A20 green three times (76.7 s, 79.3 s, 77.0 s; 6 assertions true), TestNonVacuity/A20 green beside each; the margins of the timing conjuncts, read with one added log line in two more boxes: the deploy's process started 1.00 s and 0.87 s after the deploy was asked, the broken candidate's first start came 1.15 s and 0.93 s after its deploy was asked, and the process serving after the rollback started 59.4 s and 59.2 s after the broken candidate's last start; /proc/uptime and a process's start are both whole clock ticks rounded down, so the comparisons (at or after, at or before) tie and never invert (3,000 forks: 2,919 ties, 0 inversions)
- [ADVISORY] origin: derived — a mechanic's hands-on link is the first https URL on its stdout (scrubbed of secrets), kept in the item's issue column and served as Item.link; the box pushes the branch only when HEAD moved, so a remote session pushes plebian/brief-<id> itself (kill_test: tests/ops/brief_test.go TestMechanicSessionLink)

- [BINDING] origin: derived — an account is removed (by uninstall, or by an install that finds it with its root no longer holding the program) only after its linger flag is off, `systemctl stop user@<uid>.service` has returned, and no process whose real, effective or saved uid is its remains, waited for up to that manager's TimeoutStopUSec; the root goes only once both accounts have; an account whose root holds the program elsewhere stops the install, naming that root (kill_test: tests/acceptance A01 reinstall_serves, uninstall_ends_every_process, install_after_unfinished_uninstall; MR-1)
- [BINDING] origin: derived — what only the owner's box, phone, Omi and accounts can show is a numbered item of a first-run checklist under tests/probes/<part>/ carrying an id; the setup skill asks each in the one bullet of its numbered steps that opens with that id, and sends the owner to no file of the repository (kill_test: tests/ops/setup_test.go TestSetupAsksEveryFirstRunItem)
- [BINDING] origin: derived — the setup skill appends each first-run outcome (`pass`, `fail`, `later`, `not run`) to one file of its checkout that git ignores and that is outside Claude Code's guarded directories (`first-run.jsonl` at the top; Claude Code's CHANGELOG names `.claude/`, `.git/`, `.vscode/`, `.husky` as protected paths, a write there waiting on a prompt), and offers a `fail` to the repository as a new-issue link the owner opens (kill_test: tests/ops/setup_test.go TestSetupRecordsEachOutcome)
- [BINDING] origin: derived — the setup skill answers the owner's Omi questions, and says what the Omi itself does, from the release's omi skill (`server/tools/skills/omi/SKILL.md`, the file the agent answers from, held to the pin by n.firmware's TestOmiSkillMatchesPin): it cites no Omi source of its own, takes every line about Omi's own app from that skill, and names only sections it has (kill_test: tests/ops/setup_test.go TestSetupTakesOmiFactsFromTheOmiSkill)

- [BINDING] origin: derived — update in place, at unit level: keep() saves the kept paths under `<root>/run/previous` with their owners and writes kept.json (the paths, the commit) last; a keep that finds kept.json puts it back first and returns its commit; restore() lays the kept files back exactly, removing files keep did not see and kept paths absent at keep; a release or candidate laid is owned by whoever lays it; Settle runs Pulled only once `<root>/run/previous` is gone, at the start before the loop runs, else on the watchdog's tick; v0.1.3's store opens, rebuilds every turn it sealed and lands its 54 heard rows; a program opens a store whose schema is ahead of its own (D72, D73, D74, D75, D76, D77, D78) (kill_test: server/ops/swap_test.go TestRestoreIsExact, TestKeepAfterCutOffUpdate, TestReleaseLaidAsRootIsRoots; tests/ops/pulled_test.go TestSettleWaitsForConfirmedStart; tests/ops/v013_test.go TestV013StoreRebuildsAsSealed, TestOlderProgramOpensNewerStore, TestV013SettledOnFirstStart)
- [BINDING] origin: derived — neither the setup skill nor a first-run checklist names a pulled part (D79) (kill_test: tests/ops/setup_test.go TestSetupNamesNoPulledPart)
- [BINDING] origin: derived — ops.Backup.Run calls its Cut at each page cut (4 am in the owner's time zone), before it reads whether backups are set, and at no other time; main.go hands it the API's Renew, the night's tick for the door's certificate and the tailnet keys (G302, G303) (D80) (kill_test: tests/ops/cut_test.go TestCutRunsAtPageCut)

## open gaps
- G007 — unprivileged sandbox on Raspberry Pi OS
- G008 — release signing key custody
- G009 — Android developer verification registration
- G219 — the update replay finds the day's first turn by reading every turn's time
- G227 — a rollback leaves files only the failed candidate carried
- G261 — an account's user manager starts the box's globally enabled user units beside Plebian's
- G278 — the owner's time to answer is not fitted: the stop window, leads, the retry window and the feeds' pacing use the cold start's minute
- G296 — Headscale has no door
- G297 — the frozen MCP identity; what Claude keys the always-allow choice on
- G301 — the app's own tailnet library
- G303 — tailnet key expiry
- G304 — texts pairing
- G306 — the old store
- G312 — Tailscale client diagnostics
- G314 — version skew
- G331 — where an update keeps the program it may put back, and how long it waits
- G332 — the new server settles v0.1.3's pulled parts on the watchdog's tick after confirmation
- G333 — first-run ids the node file did not list, and a retired id
