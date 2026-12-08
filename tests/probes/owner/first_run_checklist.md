# First run on the owner's box, phone and accounts

CI takes each build through the setup skill's steps in Debian 12 and 13 arm64 systemd containers (TestOwnerPath, TestTailnetPath, the pi job in `.github/workflows/server.yml`) and runs A01–A20 against fixtures on amd64 and arm64 runners. What only the owner's Pi, phone and accounts can show is below, each line naming the gap or prefab it closes. Each line is pass/fail and carries an id.

- The owner never reads this file. The setup skill (`.claude/skills/setup/SKILL.md`) asks each item in conversation by its id and records the outcome on the box, in `first-run.jsonl` at the top of the owner's checkout (git-ignored).
- A `fail` reaches the build only as the owner sends it: the skill offers a new-issue link on the repository with the record filled in, which the owner opens signed in to GitHub. A `later` or a `fail` they keep stays on the box until a session in that checkout reads it.

1. `box.pages` On a Raspberry Pi 5 on its 16K-page kernel (`getconf PAGESIZE` prints `16384`), install ends without a line naming a part it could not put on the box, both services are `active`, and the first message is answered (G074).
2. `box.sandbox` On the owner's OS, the tools sandbox check (`bwrap … true` as the tools account) prints `sandbox ok` (G007).
3. `box.tailnet` Install's sign-in link, opened on the phone, joins the box to the owner's tailnet (Tailscale's control server, or a Headscale), and install prints `On your tailnet as …` and a pairing code (prefab tailscale.com: the owner's control plane).
4. `phone.apk` The release's APK installs on the owner's phone (Android 10 or newer) and opens on **Pair** (G044).
5. `phone.pair` The pairing link install or `plebian pair` prints in the owner's SSH session pairs the phone: the scan circle reads the terminal's QR (prefabs github.com/skip2/go-qrcode and mobile_scanner), or the link pasted or typed into **Code** takes; Settings → Pair then shows **Paired** `1 devices`.
6. `model.live` The owner's provider lists its models for the key typed on the phone, the model chosen as **Main** shows on **Model**, and the first message is answered (src.models: A19 runs in CI only with the live key).
7. `web.search` A question that needs the web, asked in the owner's own words, is answered with the pages it read (G126).
8. `mail.live` The owner's mail account connects with its app password, the **Mail** row shows `connected`, and a new mail lands as a heard row as it arrives (IMAP IDLE, PL-07; prefab github.com/emersion/go-imap/v2: Gmail's IMAP).
9. `calendar.live` The owner's secret iCal address connects, and an entry added on their calendar lands on its day (G005; G113 names the forms that land wrong).
10. `phone.notify` A message the agent starts raises a notification with the app closed; tapping it opens Chat at that message (prefab flutter_local_notifications).
11. `phone.play` A tap's play circle plays the stretch around it on the phone (prefab just_audio).
12. `bucket.live` With audio in the owner's S3-compatible bucket (Settings → System → Storage), the form takes the bucket and a stretch heard after it plays back from there (G116).
13. `backup.drill` With the owner's second disk and offsite destination in Settings → System → Backups, `plebian backup` prints `restore drill: ok …` (prefab restic 0.20.0 at the owner's destinations).
14. `box.claude` Claude Code on the box does what the setup skill leans on: a `!` root command takes sudo's password from the owner (or the second SSH session runs it); ctrl+o shows `plebian pair`'s whole QR; `claude --continue` brings the conversation back after `sudo reboot`; appends to `first-run.jsonl` raise no protected-path prompt (prefab Claude Code on the owner's box; G134).
15. `github.forms` The token link opens GitHub's new-token form with the name `Plebian updates` and Contents read and write, Issues read and write and Actions read already selected; a `fail`'s new-issue link opens the form with the record as its title and body (prefab GitHub URL templates).
16. `phone.shadows` On **Chat** the floor around the boxes shows their coloured shadows through the stage's daylight (its day passes in 48 s; none at its night), and the page scrolls without stutter while they move (G289: no device's rasteriser has drawn the shadow pass in a test; G067: the pass's cost a frame on a phone; G287: at the stage's noon few show from April into September, by the phone's date).
