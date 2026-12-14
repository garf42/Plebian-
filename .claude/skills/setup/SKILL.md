---
name: setup
description: Install and set up Plebian on this box (a Raspberry Pi 5, or any arm64/amd64 Linux machine with systemd) from the repository's newest release, then walk the owner, in this conversation, through the phone, the model key and stand-in, the Omi, mail, calendar, texts and a final check, recording what only real hardware can prove. Use when asked to install, set up, check, update, repair or uninstall Plebian here; not for building or changing Plebian.
---

# Setting up Plebian on this box

The owner cloned this repository on the box and asked for Plebian, usually over SSH with no screen on the box. This is not the build: do not edit the repository, run the build plan or build from source. Install the newest release, then walk the owner through every other step in this conversation (PL-08 in `docs/plebian.md`): the phone, the model, the Omi, mail, calendar and texts. The owner reads nothing but this chat and the phone.

## Rules

- You run commands on the box; the owner does everything on the phone (and, for a Gmail app password or the calendar's address, in a browser signed in to their Google account).
- One step at a time: say what to do in plain words, ask what they see, and wait. The owner answers in their own words; read what they say and go on from it. Never offer a menu, numbered choices or yes/no options, and no question tool with fixed answers.
- Never send the owner to a file, a README or a checklist. What they need, you say here; what the box shows, you read yourself and tell them in a line.
- Name what the owner taps by what the app shows (its strings are `app/lib/strings.dart`; it draws labels in capitals). Section titles, field labels and statuses are text. Each circle shows a glyph and carries a spoken label (TalkBack reads it): name the circle by its glyph and place, its spoken label after it, e.g. "the check circle at the end of **Key** (Connect model)".
- The model's API key is typed on the phone in Settings → Model and stored on the box in `/opt/plebian/secrets/secrets.json` (the server account's alone). Never ask for it, never accept it pasted here, never read, print or copy that file. If the owner pastes a key here, tell them to revoke it at their provider and make a new one for the phone.
- The same for every other secret the owner sets up: the mail app password, the calendar's secret address, Google's cookies, the bucket's secret, the GitHub token. Each is typed or pasted on the phone only. One pasted here is spent: the owner makes a new one (a new app password, a reset address, a new token).
- Root commands go through `sudo`. Check `sudo -n true` first; if it asks for a password, give the owner each root command to type here with a leading `!` (Claude Code runs it in their own shell, where they can answer sudo, and you see its output) or in a second SSH session to the box, and read results back with commands that need no root. The install goes to the second session: a `!` command holds this conversation until it ends, and install waits up to 15 minutes for the tailnet sign-in; its sign-in link is then in front of the owner, and they tell you what it printed last.
- The server account's services are read through its own manager, which needs no user D-Bus: `sudo runuser -u plebian -- env XDG_RUNTIME_DIR=/run/user/$(id -u plebian) systemctl --user <verb> plebian.service` (the tools account: `plebian-tools`, `plebian-runner.service`).
- Every step can be re-run. Running `install` or `update` over an installed root keeps the store, the pairings, the key and the settings it was given (zone, tailnet).
- Report each step's result to the owner in a line: what ran, what it showed.
- Some checks take minutes, a walk or a day. Offer each where the walkthrough reaches it; one the owner leaves for later is recorded `later`, and a later run of this skill comes back to it.
- The owner may ask anything about the Omi on the way (pairing, the button and its buzzes, the light, live and stored audio, battery, charging, firmware, range). Answer from the release's omi skill, the file Plebian's agent answers the same questions from: `git show <commit>:server/tools/skills/omi/SKILL.md` in this checkout, with the commit `/opt/plebian/bin/plebian version` prints (`git fetch --tags origin` first if the checkout lacks it); before the install, or for a release that carries none, this checkout's own `server/tools/skills/omi/SKILL.md`. Each of its facts names its source in Omi's code at the release Plebian pins or in Plebian's own; what it does not settle, say so rather than guess. After setup, Plebian's agent in **Chat** answers from the same file and the Omi's live state.

## Records

What only the owner's box, phone and accounts can prove carries an id in backticks below (`box.pages`, `omi.pair`, …). Record each as its outcome becomes known.

- Append one JSON line per outcome to `first-run.jsonl` at the top of this checkout: `{"id":"omi.tap","result":"pass","seen":"one short buzz; a tap on the ribbon at 14:02","at":"<UTC time, RFC 3339>","release":"<tag> <commit>"}`. `release` is the installed tag and commit (`/opt/plebian/bin/plebian version`).
- `result` is one of four: `pass`; `fail`; `later` (the owner left it for another time: still open); `not run` (it does not apply to this box or this owner, the reason in `seen`: no firmware offered to this Omi, no bucket, the sign-in passed so the cookies were not needed).
- `seen` holds what the app or the box showed: statuses, counts, times, the box's own lines. Never what was said, who wrote, a name, an address or a key.
- Lines are only appended; the last line for an id is its outcome. An id with no line yet is open, as is one whose last line is `later`.
- Why there: the repository's `.gitignore` names it, so it never reaches a commit and the checkout stays as cloned for updates; it sits outside `.claude/`, which Claude Code guards (a write there asks the owner first); any later Claude Code session in this checkout reads it; it is the owner's own file, needs no root, and outlives an uninstall of `/opt/plebian` (it describes the hardware, not the install).
- At the start of every run of this skill, read it if it is there: tell the owner in a line what has passed, what failed and what is still open, and offer the open items as the walkthrough reaches them.
- A `fail` is the build's to fix, not the owner's: say what failed in a line, record what was seen, and go on. Then ask whether they want it sent to the build; on their word, give them a new-issue link on this repository's origin (`$repo`, step 2) with the record filled in, `https://github.com/$repo/issues/new?title=<URL-encoded "first run: <id> failed">&body=<URL-encoded record line>`, to open in a browser signed in to GitHub and submit (GitHub fills an issue from those two parameters; `github.forms` records what the form showed). The record holds no name, address or key, so it can go where the repository's readers see it.
- Before this session ends, tell the owner in a line which items are still open, and that asking Claude Code in this checkout to set up Plebian again picks them up.

## 1. Check the box

Run these and stop at the first hard failure, saying what the box lacks.

- Architecture: `dpkg --print-architecture` must be `arm64` (a Pi 5) or `amd64`; releases are built for exactly these two (AG-09). A 32-bit Raspberry Pi OS (`armhf`) cannot run Plebian: the owner reinstalls the 64-bit image.
- Operating system: `. /etc/os-release; echo "$PRETTY_NAME"`: Raspberry Pi OS (64-bit), Debian or Ubuntu. `ldd --version | head -1` must show glibc 2.35 or newer: releases are built on Ubuntu 22.04 (glibc 2.35), so Raspberry Pi OS bookworm (Debian 12) and trixie (Debian 13) and Ubuntu 22.04 or newer run them.
- systemd and apt: `ps -p 1 -o comm=` prints `systemd`; `command -v apt-get loginctl runuser` finds all three. Install creates user-level services with linger and adds missing system packages through apt.
- User namespaces, which the tools sandbox (bubblewrap) needs: `cat /proc/sys/kernel/apparmor_restrict_unprivileged_userns 2>/dev/null` prints nothing on Raspberry Pi OS and Debian; a `1` (Ubuntu 23.10 and newer) confines them, and the agent's shell steps fail there (`build/gaps.md` G007). Say so and go on if the owner wants to.
- The board: `tr -d '\0' < /proc/device-tree/model` (a Pi prints its model), `grep MemTotal /proc/meminfo` and `getconf PAGESIZE` (`16384` on a Pi 5's own kernel; `box.pages` in step 7 records whether everything runs on it). PL-07 names a Pi 5 with 8 GB or more and an SSD; say so if the box has less, and go on if the owner wants to.
- Disk: `df -h /opt` and `findmnt -no SOURCE /`. Install puts about 1.3 GB under `/opt/plebian` (speech models and the browser; measured on v0.0.1) plus Chromium's libraries through apt; audio then grows about 170 MB a day (PL-07). A root on `/dev/mmcblk*` is the SD card: say an SSD is the spec'd home for the data.
- Time zone: `timedatectl show -p Timezone --value`. Days cut at 4 am in the owner's time zone, and install takes the box's zone unless given `--tz`. If the zone looks like a default (`Etc/UTC`, `UTC`, or `Europe/London` on a fresh Raspberry Pi OS), ask the owner where they live and pass the zone for it as `--tz <Area/City>`.
- Network: `curl -sS -o /dev/null -w '%{http_code}\n' https://api.github.com` (the release, speech models, browser) and `curl -sS -o /dev/null -w '%{http_code}\n' https://controlplane.tailscale.com/key?v=1` (the tailnet) each print a status. A failure here is the box's network: fix that first.
- An earlier install: `/opt/plebian/bin/plebian version` prints its tag and commit. If present, go to step 7 (verify) and then to the records still open, unless the owner asked to reinstall or update (then step 2 with `update`).
- Ask where they are typing to you from: a computer, or the phone itself (an SSH app). Links you give later are opened on the phone; from a computer they open the Tailscale one there and carry the others to the phone the shortest way.
- The tailnet: ask the owner how they reach their own devices away from home. The phone reaches the box over Tailscale (free for personal use; PL-07). If they have no Tailscale account, they make one when they sign in to the Tailscale app on the phone (step 2). An owner with a Headscale of their own gives its URL (`--control-url <url>`); one with a Tailscale auth key in a file on the box gives its path (`--auth-key-file <file>`; install keeps a copy in the root, and the owner's file can then go).

## 2. Install, and the phone joins the tailnet

- The repository: `repo=$(git remote get-url origin | sed -E 's#^(git@github.com:|https://github.com/)##; s#\.git$##')`.
- The newest release, pre-releases included: `tag=$(curl -fsSL "https://api.github.com/repos/$repo/releases?per_page=1" | python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["tag_name"])')`.
- Download into a fresh directory and check it:
  ```
  arch=$(dpkg --print-architecture); work=$(mktemp -d); cd "$work"
  curl -fsSLO "https://github.com/$repo/releases/download/$tag/plebian-linux-$arch.tar.gz"
  curl -fsSLO "https://github.com/$repo/releases/download/$tag/plebian-linux-$arch.tar.gz.sha256"
  sha256sum -c "plebian-linux-$arch.tar.gz.sha256" && tar xzf "plebian-linux-$arch.tar.gz"
  ./plebian/bin/plebian version
  ```
- Install, as a background command (it waits up to 15 minutes for the tailnet sign-in, longer than a foreground command may run), and read its output as it comes: `sudo ./plebian/bin/plebian install` (add `--tz`, `--control-url` or `--auth-key-file` from step 1). Where sudo asks for a password, the owner runs it in a second SSH session (Rules), `cd` into that directory first: give them both lines.
  - It downloads the speech models and the release's browser bundle, each checked against its pinned sum; adds what the box lacks through apt (poppler-utils, Chromium's libraries); creates the accounts `plebian` and `plebian-tools`; starts their services.
  - A line `browser not installed:`, `speech models not installed:` or `the box's system packages:` names a download or apt failure: the rest still runs. Fix the cause (usually the network) and run the same install again.
- While it downloads, the phone (it needs Android 10 or newer and a fingerprint set up in Android's settings: the app makes its device key in the phone's secure hardware behind it; PL-07, Pairing). Ask the owner to install the Tailscale app from the Play Store and sign in, making an account there if they have none; ask what the app shows once they are in.
- `Plebian is installed in /opt/plebian`, then `Sign this box into your tailnet: https://login.tailscale.com/…` (a Headscale's link with `--control-url`): give the owner that link in your message. They open it in a browser signed in to the same account as the Tailscale app (on the phone, or on the computer they type from) and connect the device; the box then appears in the Tailscale app as `plebian`.
  - No sign-in link after a minute: `sudo journalctl _UID=$(id -u plebian) --no-pager -o cat | grep tailnet | tail -5`. Nothing past `NeedsLogin` means the box does not reach Tailscale's control server (step 1, network).
- `box.tailnet`: `On your tailnet as 100.x.y.z:80`, then a QR code, `Pairing code:` and a `plebian://pair?…` link: the box is reachable from the phone. Keep that link for step 4: it is the code the phone pairs with.

## 3. The app

- The services: both of these print `active`. Install started them; they start again at boot (linger) and the watchdog restarts the server.
  ```
  sudo runuser -u plebian -- env XDG_RUNTIME_DIR=/run/user/$(id -u plebian) systemctl --user is-active plebian.service
  sudo runuser -u plebian-tools -- env XDG_RUNTIME_DIR=/run/user/$(id -u plebian-tools) systemctl --user is-active plebian-runner.service
  ```
- Give the owner the APK's link, with the repository and tag filled in: `https://github.com/$repo/releases/download/$tag/plebian.apk`. A release whose APK build failed carries none; then give the newest release that has one: `curl -fsSL "https://api.github.com/repos/$repo/releases" | python3 -c 'import json,sys; print(next(a["browser_download_url"] for r in json.load(sys.stdin) for a in r["assets"] if a["name"]=="plebian.apk"))'`.
  - From a computer, the repository's Releases page, `https://github.com/$repo/releases`, is shorter to type on the phone: `plebian.apk` is under the newest release that carries it.
- `phone.apk`: they open it in the phone's browser, allow installs from the browser when Android asks, install it and open Plebian. Ask what it shows: an unpaired app shows only **Pair** and its **Code** field.
  - Android refuses the install over a v0.0.x app ("App not installed", or a package conflict): the APK is signed with the release's key from v0.1.0, and v0.0.x with a debug key. They remove the Plebian app from the phone, install the APK again, and pair again (`phone.pair`); the conversation and everything heard are on the box.

## 4. Pair the phone

A code works once and stays good until a phone uses it, and a fresh one does not end the earlier ones; so the phone pairs with the code install printed (step 2), and a fresh one is made only for a scan in front of the owner.

- From the phone (step 1): give them install's `plebian://pair?…` link alone in your message. They copy it, long-press **Code** in Plebian, paste, and tap the check circle (Pair code). The line breaks and indents a wrap puts in a copied link do not matter: the app drops them. If install ran in their second session, they copy the link from there.
- From a computer: if install ran in their second session, its QR is in front of them. Otherwise, to scan, ask them to type `! sudo /opt/plebian/bin/plebian pair` here: it prints a fresh QR code, `Pairing code:` and its link (Claude Code shows a long command's output cut short; ctrl+o shows all of it, the whole QR included). On the phone, the scan circle at the end of **Code** (corner brackets; Scan code), allow the camera, and point it at the QR. Without a scan, install's link typed into **Code** pairs the same; the code alone does not (the link names the box).
- It answers `this box is not on your tailnet yet`: the sign-in in step 2 is not done; the message carries the link when the box has one.
- Paired, the app opens on **Chat**.
  - `unreachable` under the field: the phone does not reach the box (Tailscale off on the phone, or another account). `refused` with a status: the code was used or mistyped; make a fresh one (`! sudo /opt/plebian/bin/plebian pair`) and pair with its link.
- `phone.pair`: ask them to open **Settings** (the menu: tap the wordmark `plebian` with the hand at the top; it opens **Chat** · **Journal** · **Tasks** · **Omi** · the gear) → **Pair**: it shows **Paired** `1 devices`. A section of Settings opens by tapping its title. Record the way they paired (scan, pasted link or typed link) in `seen`. A second phone pairs the same way, with a fresh code.

## 5. The model and its stand-in

- Ask which AI provider they use and whether they have an API key for it. Anthropic needs nothing but the key; another provider also needs its endpoint URL (OpenAI-compatible: OpenAI, Gemini's compatible endpoint, OpenRouter, DeepSeek, Mistral, Groq; a local runtime needs only its URL; AG-02). If they have no key, they make one in their provider's console now.
- On the phone: **Settings** → **Model**. **Endpoint** stays empty for Anthropic (another provider: its endpoint URL); the key goes into **Key**; then the check circle at the end of **Key** (Connect model). The rows **Main**, **Sub**, **Stand-in** and **Fallback** appear.
  - `refused 502` under the fields: the provider did not answer the listing with that key (a wrong or revoked key, or no network from the box: `curl -sS -o /dev/null -w '%{http_code}\n' https://api.anthropic.com/v1/models` prints `401` without a key, which proves the route).
- **Main**: ask which of their provider's models they want the agent to run on; the cycle circle beside **Main** (Change main model) steps through the provider's own listing until it shows; the **Model** line above then names it.
- **Stand-in**: say in a line what it is, then ask which small model they want there. A stand-in model is shown one word at a time (a word the owner uses that the thread never has, or a word of something still open) and its other words for it are written once into that word's row, so Plebian finds what they mean when they word it differently; it sees nothing else (AG-02, TP-03A). Any small model does, one they run locally too. There is no default: until one is picked, those rows wait unwritten and recall runs on the owner's own words alone (`build/gaps.md` G090). The cycle circle beside **Stand-in** (Change stand-in model) steps to it.
- **Sub** (a cheaper model for sub-agents; the main one by default) and **Fallback** (a second provider, connected the same way, taking a turn when the first fails) are the owner's to add now or later: ask whether they want either.
- The first message's answer is recorded in step 7 (`model.live`).

## 6. The Omi

Read the omi skill (Rules) first: every fact about the Omi itself (turning it on and off, the button, its buzzes and light, Omi's own app, charging, its firmware update) comes from it, said in a line where a check needs it. Each check below is one the owner does with the Omi and the phone; ask what they saw and record it. Do the quick ones now; offer the ones that take a walk, ten minutes or a restart when the owner has the time.

- Before pairing: the Omi charged and on (the omi skill's **Turning it on and off**), Bluetooth on the phone. The Omi holds one phone link at a time: if Omi's own app holds it, the owner frees it as the omi skill's **Pairing** says, unmuting it there first if it was muted there (the omi skill's **Live audio and stored audio**: Plebian neither reads nor changes that mute).
- `omi.pair`: **Omi** in the menu → tap **Pendants**; allow Nearby devices when Android asks (Location on Android 11 and older). Each Omi in range is listed by its name and Bluetooth address; the check circle beside it (Pair: <its name>). Android then asks to let Plebian ignore battery optimization: allow it, so the link holds with the screen off and the app closed. The page head shows the live dot and `live`, with **Battery** and **Firmware**; **Waiting** counts recordings still to sync. Ask what it shows.
- `omi.firmware`: when the release carries Plebian's firmware for that Omi's revision and the Omi reports a bootloader the package names, the page shows **Firmware** under **Pendants**; with none, record `not run` with the cause from the omi skill's **Firmware and its update** (the Omi's revision is not the package's, and what Omi's own app offers it is Omi's servers' decision; its bootloader is not one the package names, or it reports none; it already runs Plebian's build) and go on. Open it: `PLEBIAN · <revision>` with a check circle (Install: Firmware <revision>), there once the battery is at 30% or more. Tapping it uploads (the level fills), the Omi restarts and links again by itself, and **Firmware** goes. `FAILED` beside it instead: the install did not take: the images did not come as offered, the Omi refused or did not answer a step, the link dropped while it ran, or the Omi came back not running the package. An Omi that does not come back within three minutes (Plebian's wait, `app/lib/link.dart` firmwareVerifyWait) shows no **Firmware** until it links again, and `FAILED` then, unless it came back running the package (no **Firmware**). The omi skill's **Firmware and its update** says what follows each; record `fail` with what the page showed and whether the Omi restarted (it buzzes once as it starts). Then: Bluetooth off on the phone and a double-tap gives one long buzz; Bluetooth back on and a double-tap gives one short buzz and a tap. Plebian's firmware is Omi's release with one change: a double-tap with no phone in reach gives the long buzz (PL-06). Optional; Omi's own firmware works as it is.
- `omi.tap`: a double-tap on the Omi near the phone gives one short buzz, and a tap shows on Today's ribbon at that minute (**Chat**, the day's row at the top, opens its page).
- `omi.talk`: they talk for a minute with someone nearby. Today's ribbon fills while they talk; within a minute of the conversation ending its lines are on the day page under two different speaker labels.
- `omi.voices`: the next time they talk with that person, each voice heard twice with no name (theirs too) becomes a question in **Tasks**. They answer each in their own words ("that's me", "that was …"); the next conversation carries the names. Voices are learned this way only, the owner's included.
- `omi.offline`: Bluetooth off on the phone, a minute of talk, a double-tap (no tap; a long buzz only with Plebian's firmware), Bluetooth back on. Without opening the app, the Omi links again, and that minute syncs and lands at the time it was said.
- `omi.locked`: the phone locked for ten minutes while they talk: the talk lands, and the Omi page shows the link held.
- `omi.range`: a few minutes out of Bluetooth range while talking, then back: the Omi links again by itself and the stretch lands at the time it was said.
- `omi.phone-restart`: the phone restarted with the Omi on and nearby, then Plebian opened once: the Omi links without pairing again.
- `omi.away`: away from home Wi-Fi with Tailscale on, a message to the agent in **Chat** is answered.
- `omi.power`: the Omi powered off by the gesture the omi skill's **Turning it on and off** gives: the Omi page shows `out of range`; its gesture to turn on starts it again.
- `omi.box-reboot`: rebooting the box ends this session. Before it, tell the owner to come back with `ssh` to the box and `claude --continue` in this checkout. Then `sudo reboot`. Once it is back: the app reaches the box without pairing again (`unreachable` gone from **Chat**), and step 3's services read `active`.
- `box.claude`: once this session is back through `claude --continue`, what Claude Code on this box did with what this skill leans on: a `!` root command whose sudo password the owner answered (or the second SSH session ran it), ctrl+o showing `plebian pair`'s whole QR, `claude --continue` bringing this conversation back after the reboot, and the appends to `first-run.jsonl` going through with no protected-path prompt (ask the owner whether Claude Code asked about one). `seen` names each and how it went, one this run never met as `not met`.
- `omi.ask`: the owner asks the agent in **Chat**, in their own words, how much battery the Omi has and what its light means right now. The answer gives the level the Omi page shows (as of the app's last report) and the light from Omi's own firmware, and names where each comes from. Ask what it said. From here on, the owner's questions about the Omi go there.

## 7. Verify

- Version: `addr=$(sudo cat /opt/plebian/run/api.json | python3 -c 'import json,sys; print(json.load(sys.stdin)["addr"])'); curl -s "http://$addr/v1/version"` prints the release's `version` (the tag) and `commit` (`api.json` is the server account's; the local address changes at each start).
- Services: both `active` (step 3).
- `box.sandbox`: `sudo runuser -u plebian-tools -- /opt/plebian/bin/bwrap --die-with-parent --new-session --unshare-all --ro-bind / / --dev /dev --proc /proc true && echo sandbox ok` prints `sandbox ok` (the namespaces the agent's shell steps run in).
- `model.live`: the owner types anything in **Message** on **Chat** and taps the arrow circle (Send). The reply comes after the owner's usual pause between messages, one minute until the box has learned the owner's own (the cold-start value, D19). Then on the box: `sudo runuser -u plebian -- /opt/plebian/bin/plebian replay --verify` prints `{"turns":N,…,"ok":true}` with N at least 1: the exchange is sealed and rebuilds byte-exact.
- `box.pages`: on a Pi 5, once `model.live` has passed, with `getconf PAGESIZE` in `seen`: install ended with no line naming a part it could not lay down, both services are `active`, and the message was answered (a box that is not a Pi 5: `not run`, its page size in `seen`).
- `web.search`: the owner asks something that needs the web, in their own words; the reply cites the pages it read (AG-03, A11).
- Health, read by the owner in the app: **Settings** → **System**: **Server** shows the tag and commit, **Storage** free space and days left, **Model** `answered` with a time once a reply has come, **Backup** and **Restore** the last backup and its drill once Backups is set.
- `phone.play`: once a conversation has landed, a tap opened on the day page shows a play circle beside the stretch around it; tapped, it plays on the phone.
- `phone.notify`: a message the agent starts on its own (a question about a voice, something the owner asked to be reminded of) raises a notification with the app closed; tapping it opens **Chat** at that message. Ask about it whenever the first one has come; until then it stays open.
- `phone.shadows`: on **Chat**, the owner watches the floor around the boxes for a minute. The stage's day passes in 48 s: through its daylight the boxes cast coloured shadows that move with its sun, and none at its night; from April into September few show at the stage's noon, so they watch its morning and evening too. It passes if they see them and the page scrolls without stutter meanwhile; otherwise `seen` holds which of the two it was.
- Errors, if any: `sudo journalctl _UID=$(id -u plebian) --since -15min --no-pager -o cat` (the server) and `_UID=$(id -u plebian-tools)` (the tools runner).

## 8. Mail

Optional, any time (PL-08 step 6). Ask whether they want their mail in Plebian, and which provider it is.

- Gmail (PL-07; Delta Chat's provider database, `_providers/gmail.md`): 2-Step Verification on for the account, then an app password made at myaccount.google.com/apppasswords in a browser signed in to it. The fields: **IMAP** `imap.gmail.com:993`, **SMTP** `smtp.gmail.com:465`, **User** the full address, **Password** the app password. If the sign-in is still refused, IMAP is off in Gmail's settings: Settings → See all settings → Forwarding and POP/IMAP → IMAP access → Enable IMAP.
- Another provider: read its entry in Delta Chat's provider database yourself, `curl -fsSL https://raw.githubusercontent.com/deltachat/provider-db/master/_providers/<provider>.md` (its `server:` list: IMAP and SMTP host and port; its notes say whether it needs an app password), and give the owner each field. Each server is `host:port`: port 993 (IMAP) and 465 (SMTP) are TLS from the start, any other port is upgraded with STARTTLS (`server/feeds/mail.go`).
- On the phone: **Settings** → **Feeds** → **Mail**, the four fields, then the check circle at the end of **Password** (Save mail). The **Mail** row then reads `connected`, and `last landing` with a time once mail has come.
  - `refused 400` under the fields: the box could not sign in; `sudo journalctl _UID=$(id -u plebian) --since -5min --no-pager -o cat | grep -i imap` says why, and you tell them in a line.
- `mail.live`: a mail sent to the account lands as a heard row on Today's page as it arrives (IMAP IDLE, PL-07).

## 9. Calendar

Optional, any time. Ask whether they want their calendar in Plebian, and which calendar it is. Plebian reads any iCalendar feed address (`https://`, `http://` or `webcal://`).

- Google Calendar: the calendar's secret address in iCal format, from that calendar's settings in Google Calendar (PL-07). Read Google Calendar's own help on the secret address yourself and give the owner its steps as they stand today, with what it says about who can read the calendar with the address and how to reset it. They carry the address to the phone their own way.
- Another calendar: its own share or subscribe address in iCalendar format.
- On the phone: **Settings** → **Feeds** → **Calendar**, the address in **URL**, then the check circle (Save calendar). The **Calendar** row reads `connected`. `refused 400`: the address answered with something that is not a calendar.
- `calendar.live`: an entry they add for today lands on the day page once the feed shows it (Google may take a while to update a secret address: G005).

## 10. Texts

Optional, any time (PL-07). Plebian links to Google Messages as a linked device, the way Messages for web does; the phone must stay online. Ask whether they want their texts in Plebian and whether Google Messages is their texting app.

- `texts.device-pairing`: on the phone, in Google Messages, their profile picture → **Device pairing**, on for the Google account they will sign in with. Ask what it shows.
- `texts.cookies`: on a computer, a private browser window, sign in at messages.google.com; open the browser's developer tools (Network), reload, find a request to messages.google.com/web/config and copy it as cURL (or its Cookie header). They carry it to the phone, paste it into **Cookies** in the **Texts** row and tap its check circle (Save texts): the row's status reads `emoji` and shows one emoji. A paste missing one of SID, HSID, OSID, SSID, APISID, SAPISID is refused naming it: copy the request again.
- `texts.emoji`: the phone shows a pairing request offering emojis; the one Plebian shows is among them; tapping it, the **Texts** row reads `connected`. Another emoji reads `user chose incorrect emoji on phone` and they paste again.
  - Any other words on the row are Google's or the link's own reason, lower-case; `cookies ended` means Google refused the cookies (signed out of that window): paste a new window's cookies.
- `texts.lands`: someone texts them: within a minute a heard row lands on the day page under the contact's name (or the number), at the time the phone stamped it.
- `texts.burst`: several texts in a few seconds (a group chat): all land.
- `texts.reply`: a text they send from the phone lands nothing.
- `texts.airplane`: airplane mode on the phone for ten minutes while a text arrives, then off: it lands, at the time the phone stamped it.
- `texts.restart`: stop the server (`sudo runuser -u plebian -- env XDG_RUNTIME_DIR=/run/user/$(id -u plebian) systemctl --user stop plebian.service`), have someone text them, then start it (the same command with `start`): the link comes back without pairing again, the text sent while it was stopped lands once at the time the phone stamped it, and the row shows its last landing.
- `texts.refresh`: a day later, texts still land (the session's refreshed token was kept). Ask about it on the next run of this skill.
- `texts.repair`: only if the owner wants it checked: on the phone, Device pairing → remove Plebian's browser. Within a minute the phone shows a pairing request and the agent asks in **Tasks**, with a phone notification, naming one emoji that is among those offered; tapping it, the row reads `connected` again with no paste, and a text sent afterwards lands. Otherwise `not run`.
- `texts.repair-refused`: only after `texts.repair`, if the owner wants it checked: the same again, tapping another emoji. The row reads the phone's refusal (`user chose incorrect emoji on phone` or Google's own words), the agent asks once, saying the cookies are kept, and no further pairing request reaches the phone within an hour; restarting the server (`texts.restart`'s commands) brings one pairing request and the agent's question naming its emoji, with no paste. Otherwise `not run`.
- `texts.cookies-ended`: only if the owner wants it checked, since it ends the link: in the private window the cookies came from, sign out of Google. Within a minute the row reads `cookies ended` and the agent asks once, with a phone notification; no pairing request reaches the phone. Pasting a new signed-in window's cookies brings the row back to `emoji`. Otherwise `not run`.
- `texts.inactive`: only if they have another computer: with the link connected, open messages.google.com there on the same account and use it. Record the row's words (`browser inactive` or Google's own), the row an hour later, and whether texts landed in that hour. Otherwise `not run`.
- `texts.reason`: every status the row showed during these steps is lower-case words, never a raw code; record each one that is not `connected`, `last landing …`, `emoji` or `cookies ended`.
- `texts.cookie-formats`: only if the owner wants it checked: paste the cookies as a Cookie header, as a cURL command, and as a JSON export from a cookie extension; each reaches `emoji` (each pairing is finished or let time out before the next). Otherwise `not run`.

## 11. Storage, backups, updates

Optional, any time, each a form in **Settings** → **System** (PL-08 steps 7 and 8). Ask about each in a line.

- `bucket.live`, Storage: audio and originals in their own S3-compatible bucket instead of the box's disk. The fields **Endpoint**, **Bucket**, **Key**, **Secret**, **Region** are the bucket provider's; then the check circle (Save storage), and **Storage** reads `bucket`. A conversation heard after it plays back from a tap (as `phone.play`). Without a bucket: `not run`.
- `backup.drill`, Backups: a second disk and an offsite destination, each a restic repository the server account writes (AG-06).
  - A second disk is an absolute path on a drive mounted on the box: `lsblk -o NAME,SIZE,FSTYPE,MOUNTPOINT` shows them; make the directory the server account's: `sudo install -d -o plebian -g plebian <mountpoint>/plebian-backup`.
  - Offsite: another such path, an `sftp:user@host:/path` destination, or a `rest:https://user:password@host/` server.
  - An `sftp:` destination: its SSH key in the server account's home, `sudo runuser -u plebian -- ssh-keygen -t ed25519 -N '' -f /opt/plebian/home/server/.ssh/id_ed25519`, whose `.pub` line you give the owner to add on that host. Once they have, record the host's key as the server account: `sudo runuser -u plebian -- sftp -o StrictHostKeyChecking=accept-new -b /dev/null user@host` prints `Permanently added` and exits 0 (a refusal there means the key is not on the host yet). restic runs ssh with no terminal to ask on, so without this the first backup fails with `Host key verification failed`. `sudo runuser -u plebian -- ssh-keygen -lF host` prints the key's fingerprint, for an owner whose host lists its own to compare.
  - They fill **Second disk** and **Offsite** and tap the check circle (Save backups). The **Backup key** shows once: the owner keeps it where they keep passwords; it alone decrypts the backups.
  - Then `sudo /opt/plebian/bin/plebian backup`: `backup: last backup <time>` and `restore drill: ok <time>: N turns: M heard: page <day>` pass it.
- Updates: **GitHub token** and **Mechanic**, then the check circle at the end of **Mechanic** (Save updates). Both are typed on the phone; a token the repository refuses reads `refused 502`, and the earlier one stays.
  - **GitHub token**: a fine-grained token on their copy of this repository, with the access Plebian's calls take (`server/ops/brief.go`): Contents read and write (the mechanic's branch is cloned and pushed), Issues read and write (the brief files issues), Actions read (CI's runs and their artifacts); Metadata read comes with any token. Give them `https://github.com/settings/personal-access-tokens/new?name=Plebian+updates&contents=write&issues=write&actions=read`: GitHub fills a new token's name and access from those parameters. They choose **Only select repositories** and their copy, and its expiry; when it ends, a new one goes into the same field.
  - `github.forms`: ask what the token link opened: GitHub's new-token form with the name `Plebian updates` and Contents read and write, Issues read and write and Actions read already selected. A `fail`'s new-issue link (Records) is met the same way: the form opened with the record as its title and body. `seen` names each form met and what it showed; with no token made and no `fail` sent, `not run`.
  - **Mechanic**, if they use one: the command that starts their coding agent headless with the change's text in `PLEBIAN_TASK` (e.g. `claude -p "$PLEBIAN_TASK"`; PL-06).

## Repair, update, uninstall

- Restart the server: `sudo runuser -u plebian -- env XDG_RUNTIME_DIR=/run/user/$(id -u plebian) systemctl --user restart plebian.service`.
- A new pairing code: `! sudo /opt/plebian/bin/plebian pair` (step 4).
- Update to a newer release: steps 1 (the earlier-install line) and 2 with the newer tag, running `sudo ./plebian/bin/plebian update` (it refuses a box without Plebian). The store, the pairings, the key and the zone and tailnet settings stay, and both services restart on the new program; check the version (step 7) shows the new tag. Speech models and the browser still as their pinned sums laid them down are kept (`speech models kept: as installed, by their pinned sums`, `browser kept: as installed, by its pinned sum`); a missing or changed file downloads again. The app's own path, **Settings** → **Proposals** → **Deploy** (PL-06, replayed first, rolled back on a failed start), deploys a candidate once a proposal names one (`build/gaps.md` G045: nothing proposes releases yet). A new release is new hardware evidence: offer the records again where they bear on what changed.
- Back up now, once the owner has set up **Backups** in **Settings** → **System**: `sudo /opt/plebian/bin/plebian backup`. It prints `backup: last backup <time>` and `restore drill: ok <time>: N turns: M heard: page <day>` (the backup restored to scratch space, rebuilt and its newest page replayed). `backups are not set up` means the Backups form has not been filled yet.
- Uninstall: `sudo /opt/plebian/bin/plebian uninstall` removes `/opt/plebian` and the two accounts, and leaves the system packages install added (other software may use them). It ends every process of the two accounts first; if one cannot be removed, it says so (`processes [<pid>…] still run as uid <uid>` names what still runs as it) and `/opt/plebian` stays, so the same command retries once that process is gone. The owner removes the box from the Tailscale admin page and the app from the phone. `first-run.jsonl` stays with this checkout.
- Install again after an uninstall: step 2 as on a clean box. Accounts left by an uninstall that did not finish are removed by the install itself; `Plebian is installed at <root>` means another root holds it, and the line names that root's `update` and `uninstall` commands.
