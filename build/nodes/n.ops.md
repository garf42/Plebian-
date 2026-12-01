# node: n.ops

spec: AG-02 (spend), AG-06 (watchdog, backups, health), AG-08, AG-09; PL-06 (proposals), PL-07 (where it runs, cloud option, isolation, Tailscale), PL-08 (setup)

## assume
[BINDING] origin: specified
- in: n.api — the server program and its version endpoint
- in: n.store — snapshot and restore of the store and the blob store
- in: src.host — a Debian/Ubuntu or Raspberry Pi OS host with systemd; the owner's Tailscale (or Headscale) tailnet; optionally an S3-compatible bucket
- in: src.github — tags, CI, releases, issues

## guarantee
[BINDING] origin: specified
- out: release artifacts for linux/arm64 and linux/amd64 with pinned checksums (bubblewrap built among them); one program with install, update, uninstall, serve, pair, backup, restore and replay; a user-level service per account (the server; the tools user's runner) with a watchdog; the Proposals pipeline (sweep task → brief items → owner approvals → mechanic run or repository issue → candidate → replay → deploy)
- install writes nothing outside its root except its two system accounts, their linger flags and the system packages the box lacks for what Plebian runs (Chromium's libraries through Playwright's list, the host programs the tools use), installed through the system's package manager; uninstall removes everything else install created; a pre-existing service, directory and port on the host are untouched (L0051)
- install takes the browser bundle released with its program, by the sum stamped into it and the .sha256 beside it, and swaps it in whole
- the server joins the owner's tailnet as its own device through Tailscale's embedded library (state under the root; install prints the sign-in link, Tailscale's or a Headscale's, or takes an auth key from a file wherever root reads it); a pairing link names the tailnet address, and none is made before the box has joined; the API listens only there and on localhost; every port bound on the host is one found free, and the tailnet port is HTTP's 80 on tsnet's own stack (L0036)
- with a bucket configured, audio and originals live in the bucket and nothing else changes
- nightly backups (restic) go to a second disk and an offsite destination, encrypted with the owner's key; a restore into a fresh root replays a page byte-identical
- an update replays every page and request since the last deploy; any difference blocks the deploy until the owner approves it in Settings → Proposals; a failed start after deploy rolls back to the previous version
- the brief shows each feed's last landing, model reachability, spend per model per day, disk space and days left at the current rate, the last backup and the last restore drill
- release builds are reproducible from the tagged commit in public CI

## oracle
type: derivable
risk: reproducibility
fixtures: scenarios A01, A17, A18, A20; probe `tests/probes/backup`

## metamorphic relations
[BINDING] origin: specified
- MR-1: install, uninstall, install again ⇒ the same files and ports as the first install
- MR-2: back up, restore elsewhere, back up again ⇒ identical snapshot contents

## demons
- D1: installs a system-level unit file outside the root
  kill_test: tests/acceptance A01 (tests/demons/n.ops-D1.patch)
  negative_check: seen red (2026-11-27, demons run 45982484950) — writes_only_root_accounts_linger: install wrote outside its root: [/etc/systemd/system/plebian.service]
  status: killed
- D2: backs up the store file without its write-ahead log, so a restore loses the last turns
  kill_test: tests/ops/backup_test.go TestRestoreHoldsEveryTurn (and A17 in acceptance)
  negative_check: seen red (re-run 2026-11-27) — backup_test.go:92: the restored store holds 0 of 30 sealed turns
  status: killed
- D3: deploys without replaying
  kill_test: tests/acceptance A20 (tests/demons/n.ops-D3.patch)
  negative_check: seen red (2026-11-27, demons run 45982484950) — replayed_before_deploy: updates card "deployed 65e8f60… at 2026-11-27T10:30:19Z: replayed 0 pages identical"
  status: killed
- D4: takes a browser bundle that does not match its .sha256
  kill_test: tests/ops/browser_test.go TestBrowserBundleChecked
  negative_check: seen red (2026-11-27) — browser_test.go:53: a bundle that does not match its sha256 was taken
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
  kill_test: acceptance A01–A03 on a box without tzdata (the plebian-sysd:22.04 systemd container, Ubuntu 22.04 minimal)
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
- D10: the owner's path ends as set up while install printed that it could not put a part on the box (`the box's system packages:`, `browser not installed:`, `speech models not installed:`), so the agent's browser or PDF reading is missing on a box that reads as working
  kill_test: tests/acceptance/owner_test.go TestOwnerPath (install's output and update's name nothing they could not do)
  negative_check: seen red (2026-12-01, the tree of 3295c34 in the plebian-sysd:22.04 container, its apt pointed at a dead proxy) — owner_test.go:45: install: the box's system packages: apt-get install -y -qq --no-install-recommends poppler-utils: exit status 100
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

## clauses
- [ADVISORY] origin: derived — install and update reach each account's user manager through `systemctl start user@<uid>.service` (systemd returns once it is ready) and the manager's own socket; measured: on a box without dbus-user-session, the wait for a user bus that never came made install 140 s longer and `systemctl --user -M <account>@` fails there ("Transport endpoint is not connected")
- [BINDING] origin: derived — the brief's item ids name what the owner decides: c<n> a change (approve), d<n> a differing candidate (approve accepts exactly that difference), u<n> a ready candidate (deploy), a standing step by its name (grant); the mechanic runs once, as the tools user with the network, on plebian/brief-<id>, and CI's server workflow artifact build-<arch> is the candidate (kill_test: tests/ops/brief_test.go TestBranchThroughCIToCandidate)
- [ADVISORY] origin: derived — probe: restic 0.20.0 restored 280 MiB (store + audio) byte-identical on two runs; repository 154 MB for random data (prefab: restic 0.20.0)

## open gaps
- G007 — unprivileged sandbox on Raspberry Pi OS
- G008 — release signing key custody
- G009 — Android developer verification registration
