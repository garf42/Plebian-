---
name: setup
description: Install and set up Plebian on this box (a Raspberry Pi 5, or any arm64/amd64 Linux machine with systemd) from the repository's newest release, then walk the owner through the phone, the model key, the Omi and a verification pass. Use when asked to install, set up, check, update, repair or uninstall Plebian here; not for building or changing Plebian.
---

# Setting up Plebian on this box

The owner cloned this repository on the box and asked for Plebian. This is not the build: do not edit the repository, run the build plan or build from source. Install the newest release, then guide the owner through the phone steps (PL-08 in `docs/plebian.md`).

## Rules

- You run commands on the box; the owner does everything on the phone.
- Name what the owner taps by what the app shows (its strings are `app/lib/strings.dart`; it draws labels in capitals). Section titles, field labels and statuses are text. Each circle shows a glyph and carries a spoken label (TalkBack reads it): name the circle by its glyph and place, its spoken label after it, e.g. "the check circle at the end of **Key** (Connect model)".
- The model's API key is typed on the phone in Settings → Model and stored on the box in `/opt/plebian/secrets/secrets.json` (the server account's alone). Never ask for it, never accept it pasted here, never read, print or copy that file. If the owner pastes a key here, tell them to revoke it at their provider and make a new one for the phone.
- Root commands go through `sudo`. Check `sudo -n true` first; if it asks for a password, give the owner each root command to type with a leading `!` (it runs in their own shell, where they can answer sudo) or in a second terminal on the box, and read results back with commands that need no root.
- The server account's services are read through its own manager, which needs no user D-Bus: `sudo runuser -u plebian -- env XDG_RUNTIME_DIR=/run/user/$(id -u plebian) systemctl --user <verb> plebian.service` (the tools account: `plebian-tools`, `plebian-runner.service`).
- Every step can be re-run. Running `install` or `update` over an installed root keeps the store, the pairings, the key and the settings it was given (zone, tailnet).
- Report each step's result to the owner in a line: what ran, what it showed.

## 1. Check the box

Run these and stop at the first hard failure, saying what the box lacks.

- Architecture: `dpkg --print-architecture` must be `arm64` (a Pi 5) or `amd64`; releases are built for exactly these two (AG-09). A 32-bit Raspberry Pi OS (`armhf`) cannot run Plebian: the owner reinstalls the 64-bit image.
- Operating system: `. /etc/os-release; echo "$PRETTY_NAME"`: Raspberry Pi OS (64-bit), Debian or Ubuntu. `ldd --version | head -1` must show glibc 2.35 or newer: releases are built on Ubuntu 22.04 (glibc 2.35), so Raspberry Pi OS bookworm (Debian 12) and trixie (Debian 13) and Ubuntu 22.04 or newer run them.
- systemd and apt: `ps -p 1 -o comm=` prints `systemd`; `command -v apt-get loginctl runuser` finds all three. Install creates user-level services with linger and adds missing system packages through apt.
- User namespaces, which the tools sandbox (bubblewrap) needs: `cat /proc/sys/kernel/apparmor_restrict_unprivileged_userns 2>/dev/null` prints nothing on Raspberry Pi OS and Debian; a `1` (Ubuntu 23.10 and newer) confines them, and the agent's shell steps fail there (`build/gaps.md` G007). Say so and go on if the owner wants to.
- The board: `tr -d '\0' < /proc/device-tree/model` (a Pi prints its model) and `grep MemTotal /proc/meminfo`. PL-07 names a Pi 5 with 8 GB or more and an SSD; say so if the box has less, and go on if the owner wants to.
- Disk: `df -h /opt` and `findmnt -no SOURCE /`. Install puts about 1.3 GB under `/opt/plebian` (speech models and the browser; measured on v0.0.1) plus Chromium's libraries through apt; audio then grows about 170 MB a day (PL-07). A root on `/dev/mmcblk*` is the SD card: say an SSD is the spec'd home for the data.
- Time zone: `timedatectl show -p Timezone --value`. Days cut at 4 am in the owner's time zone, and install takes the box's zone unless given `--tz`. Ask the owner where they live if the zone looks like a default (`Etc/UTC`, `UTC`, or `Europe/London` on a fresh Raspberry Pi OS) and pass `--tz <Area/City>`.
- Network: `curl -sS -o /dev/null -w '%{http_code}\n' https://api.github.com` (the release, speech models, browser) and `curl -sS -o /dev/null -w '%{http_code}\n' https://controlplane.tailscale.com/key?v=1` (the tailnet) each print a status. A failure here is the box's network: fix that first.
- An earlier install: `/opt/plebian/bin/plebian version` prints its tag and commit. If present, go to step 6 (verify) unless the owner asked to reinstall or update (then step 2 with `update`).

## 2. Install from the newest release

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
- Install, as a background command (it waits up to 15 minutes for the tailnet sign-in, longer than a foreground command may run), and read its output as it comes: `sudo ./plebian/bin/plebian install` (add `--tz <Area/City>` from step 1).
  - It downloads the speech models and the release's browser bundle, each checked against its pinned sum; adds what the box lacks through apt (poppler-utils, Chromium's libraries); creates the accounts `plebian` and `plebian-tools`; starts their services.
  - A line `browser not installed:`, `speech models not installed:` or `the box's system packages:` names a download or apt failure: the rest still runs. Fix the cause (usually the network) and run the same install again.
  - `Plebian is installed in /opt/plebian`, then `Sign this box into your tailnet: https://login.tailscale.com/…`: give the owner that link (step 3 says where to open it).
  - `On your tailnet as 100.x.y.z:80`, then a QR code, `Pairing code:` and a `plebian://pair?…` link: the box is reachable from the phone.
  - No sign-in link after a minute: `sudo journalctl _UID=$(id -u plebian) --no-pager -o cat | grep tailnet | tail -5`. Nothing past `NeedsLogin` means the box does not reach Tailscale's control server (step 1, network).
  - Owners with a Tailscale auth key: `--auth-key-file <file>` instead of the link (install keeps a copy in the root; the owner's file can then go); with Headscale: `--control-url <url>`, and the sign-in link is the Headscale's.

## 3. Start, and the phone

- The services: both of these print `active`. Install started them; they start again at boot (linger) and the watchdog restarts the server.
  ```
  sudo runuser -u plebian -- env XDG_RUNTIME_DIR=/run/user/$(id -u plebian) systemctl --user is-active plebian.service
  sudo runuser -u plebian-tools -- env XDG_RUNTIME_DIR=/run/user/$(id -u plebian-tools) systemctl --user is-active plebian-runner.service
  ```
- The phone needs Android 10 or newer and a fingerprint set up in Android's settings: the app makes its device key in the phone's secure hardware behind it (PL-07, Pairing).
- On the phone, the owner:
  - installs the Tailscale app from the Play Store and signs in with the same account they open the sign-in link with; the box appears there as `plebian`;
  - opens the sign-in link (on the phone or any browser signed in to that account) and connects the device;
  - opens the APK's link in the phone's browser, allows installs from the browser when Android asks, and installs it. Give the link with the repository and tag filled in: `https://github.com/$repo/releases/download/$tag/plebian.apk`. A release whose APK build failed carries none; then give the newest release that has one: `curl -fsSL "https://api.github.com/repos/$repo/releases" | python3 -c 'import json,sys; print(next(a["browser_download_url"] for r in json.load(sys.stdin) for a in r["assets"] if a["name"]=="plebian.apk"))'`.

## 4. Pair the phone

- The QR is for the owner's eyes: ask them to type `! sudo /opt/plebian/bin/plebian pair` here. It prints a fresh QR code and link; each code works once.
  - If it answers `this box is not on your tailnet yet`, the sign-in in step 2 is not done; the message carries the link when the box has one.
- On the phone, the owner opens Plebian. An unpaired app shows only **Pair** and its **Code** field. They tap the scan circle (corner brackets; Scan code), allow the camera, and point it at the QR; or they type the `plebian://pair?…` link into **Code** and tap the check circle (Pair code). Paired, the app opens on **Chat**.
  - `unreachable` under the field: the phone does not reach the box (Tailscale off on the phone, or another account). `refused` with a status: the code was used or mistyped; make a fresh one.
- **Settings** (the gear in the menu) → **Pair** then shows **Paired** `1 devices`; a second phone pairs there with a new code.

## 5. Model, then the Omi

- The menu: tap the wordmark `plebian` with the hand at the top (Menu); it opens **Chat** · **Journal** · **Tasks** · **Omi** · the gear (Settings). A section of Settings opens by tapping its title.
- Model (the owner, on the phone): **Settings** → **Model**. Leave **Endpoint** empty for Anthropic (another provider: its endpoint URL), paste the API key into **Key**, tap the check circle at the end of **Key** (Connect model). The rows **Main**, **Sub**, **Stand-in** and **Fallback** appear; tap the cycle circle beside **Main** (Change main model) until the model they want shows there; the **Model** line above then names it. **Main** is the one the agent needs; **Fallback** (a second provider, connected the same way) is optional.
  - Then the cycle circle beside **Stand-in** (Change stand-in model) until a small model from the listing shows there (AG-02: any small model; the provider's smallest does). Until one is set, stand-in rows wait unwritten and recall runs on the owner's own words alone (`build/gaps.md` G090).
  - `refused 502` under the fields means the provider did not answer the listing with that key: a wrong or revoked key, or no network from the box (`curl -sS -o /dev/null -w '%{http_code}\n' https://api.anthropic.com/v1/models` prints `401` without a key, which proves the route).
- Omi (the owner, on the phone), as PL-08 step 5:
  - The Omi charged and on, Bluetooth on. The Omi holds one phone link at a time: in Omi's own app, **Unpair Device**, then **Forget** it under Android's Bluetooth settings (or the phone that holds it turns Bluetooth off).
  - **Omi** in the menu → tap **Pendants**; allow Nearby devices when Android asks (Location on Android 11 and older). Each Omi in range is listed by its name and Bluetooth address; tap the check circle beside it (Pair: <its name>).
  - Android then asks to let Plebian ignore battery optimization: allow it, so the link holds with the screen off and the app closed.
  - The page head then shows the live dot and `live`, with **Battery** and **Firmware**; **Waiting** counts recordings still to sync.
  - When the release carries Plebian's firmware for that Omi's revision, the page shows **Firmware** under **Pendants**: open it; `PLEBIAN · <revision>` with a check circle (Install: Firmware <revision>), there once the battery is at 30% or more. Tapping it uploads (the level fills), the Omi restarts and links again by itself, and **Firmware** goes. From then on a double-tap with the phone out of reach gives the long buzz. Optional; Omi's own firmware works as it is.
  - Voices, the owner's included, are learned when the agent asks who a voice is (in **Tasks**); the owner answers in their own words.
- Optional, each a section of Settings, any time (PL-08 steps 6–8): **Feeds** (Mail, Calendar, Texts), **System** (Storage, Backups and the backup key, Updates).
- Texts (the owner, on the phone), as PL-07: in Google Messages, profile picture → **Device pairing** on for their Google account. Then **Settings** → **Feeds** → **Texts** → the check circle beside **Google** (Connect texts): the live view opens on Google's sign-in in the box's browser, with the owner's hand on it; they sign in, and the view closes by itself. The **Texts** row then shows **Emoji** and one emoji; on the phone they tap that same emoji in the pairing request, and the row reads `connected`.
  - Google refusing the sign-in ("this browser or app may not be secure") is gap G015: the owner signs into messages.google.com in a private window on a computer, copies a request to messages.google.com/web/config as cURL from the developer tools, pastes it into **Cookies** in the **Texts** row and taps its check circle (Save texts); the emoji step is the same.
  - The row's other words say why a pairing stopped: `wrong emoji`, `timed out`, `phone not responding`, `no phone` (Device pairing off, or another account), `signed out`.

## 6. Verify

- Version: `addr=$(sudo cat /opt/plebian/run/api.json | python3 -c 'import json,sys; print(json.load(sys.stdin)["addr"])'); curl -s "http://$addr/v1/version"` prints the release's `version` (the tag) and `commit` (`api.json` is the server account's; the local address changes at each start).
- Services: both `active` (step 3).
- The tools sandbox: `sudo runuser -u plebian-tools -- /opt/plebian/bin/bwrap --die-with-parent --new-session --unshare-all --ro-bind / / --dev /dev --proc /proc true && echo sandbox ok` prints `sandbox ok` (the namespaces the agent's shell steps run in).
- Health, read by the owner in the app: **Settings** → **System**: **Server** shows the tag and commit, **Storage** free space and days left, **Model** `answered` with a time once a reply has come, **Backup** and **Restore** the last backup and its drill once Backups is set; **Settings** → **Model** shows the main model.
- A test message: the owner types anything in **Message** on **Chat** and taps the arrow circle (Send). The reply comes after the owner's usual pause between messages, one minute until the box has learned the owner's own (the cold-start value, D19). Then on the box: `sudo runuser -u plebian -- /opt/plebian/bin/plebian replay --verify` prints `{"turns":N,…,"ok":true}` with N at least 1: the exchange is sealed and rebuilds byte-exact.
- A tool: the owner asks something that needs the web, in their own words; the reply cites the pages it read (AG-03, A11).
- Errors, if any: `sudo journalctl _UID=$(id -u plebian) --since -15min --no-pager -o cat` (the server) and `_UID=$(id -u plebian-tools)` (the tools runner).
- The real Omi, first run: `tests/probes/omi/first_run_checklist.md`.
- Texts, if connected: `tests/probes/texts/first_run_checklist.md`.

## Repair, update, uninstall

- Restart the server: `sudo runuser -u plebian -- env XDG_RUNTIME_DIR=/run/user/$(id -u plebian) systemctl --user restart plebian.service`.
- A new pairing code: `! sudo /opt/plebian/bin/plebian pair` (step 4).
- Update to a newer release: steps 1 (the earlier-install line) and 2 with the newer tag, running `sudo ./plebian/bin/plebian update` (it refuses a box without Plebian). The store, the pairings, the key and the zone and tailnet settings stay, and both services restart on the new program; check the version (step 6) shows the new tag. Speech models and the browser still as their pinned sums laid them down are kept (`speech models kept: as installed, by their pinned sums`, `browser kept: as installed, by its pinned sum`); a missing or changed file downloads again. The app's own path, **Settings** → **Proposals** → **Deploy** (PL-06, replayed first, rolled back on a failed start), deploys a candidate once a proposal names one (`build/gaps.md` G045: nothing proposes releases yet).
- Back up now, once the owner has set up **Backups** in **Settings** → **System**: `sudo /opt/plebian/bin/plebian backup`. It prints `backup: last backup <time>` and `restore drill: ok <time>: N turns: M heard: page <day>` (the backup restored to scratch space, rebuilt and its newest page replayed). `backups are not set up` means the Backups form has not been filled yet.
- Uninstall: `sudo /opt/plebian/bin/plebian uninstall` removes `/opt/plebian` and the two accounts, and leaves the system packages install added (other software may use them). It ends every process of the two accounts first; if one cannot be removed, it says so (`processes [<pid>…] still run as uid <uid>` names what still runs as it) and `/opt/plebian` stays, so the same command retries once that process is gone. The owner removes the box from the Tailscale admin page and the app from the phone.
- Install again after an uninstall: step 2 as on a clean box. Accounts left by an uninstall that did not finish are removed by the install itself; `Plebian is installed at <root>` means another root holds it, and the line names that root's `update` and `uninstall` commands.
