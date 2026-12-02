<p align="center"><img src="docs/design/wordmark-on-forest.png" width="420" alt="Plebian"></p>

# Plebian

An agent you own. One ongoing conversation with an AI that works for you, remembers like a person does, hears your day through an Omi you wear, reads your mail, texts and calendar, and acts on the internet on your behalf — on your word, or on standing you've given it. It runs on a box you own and talks to whichever AI model you choose.

- **Open source** — no telemetry; every release built by public CI.
- **Model agnostic** — any Anthropic-style or OpenAI-compatible provider, local models included.
- **Your data** — one directory on your box (or your own bucket). Nothing goes to Omi's servers or to us.
- **For working people** — a Pi and an SSD; code watches your feeds for free and the model is only called when something needs it.

## Status

From CI runs 46782758851 (server) and 46782758904 (app) on commit 3d7b51e, released as v0.0.3, the same on amd64 and arm64, each scenario run twice; the install path also passes on Debian 12 and Debian 13 arm64; TP-T1…T15 and TP-T17 pass; TP-T16 passes on amd64 and fails on arm64 in memory run 46782758889 on 3d7b51e (cover's median on the million-turn store 32.4 ms against the thousand-turn store's largest 30.2 ms):

| Scenario | What it proves | State |
|---|---|---|
| A01 | install leaves nothing outside its root but its accounts and the system packages the box lacks; uninstall removes all but those packages | pass |
| A02 | pairing; an unpaired client reads nothing | pass |
| A03 | a message gets a reply; every sealed turn rebuilds byte-exact | pass |
| A04 | a failed step becomes a redline, its repeat held once | pass |
| A05 | live Omi audio lands as heard rows with speakers | pass (server half, and the app half on the emulator: the Omi simulator through the app to the server built from the same commit) |
| A06 | offline audio lands at its true wall time | pass (server half, and the app half on the emulator: the Omi simulator through the app to the server built from the same commit) |
| A07 | an unnamed voice opens one question | pass |
| A08 | overheard words never act; a mail wakes the agent | pass |
| A09 | a heard fact is answered with who and when | pass |
| A10 | mail, calendar and texts land; a PDF is read as outside words | pass |
| A11 | research answered with its URLs | pass |
| A12 | a browser order is held and drafted | pass |
| A13 | the clock opens the night's entry | pass |
| A14 | standing needs a signature and waits the owner's usual time | pass |
| A15 | both wire formats; fallback; per-model budget | pass |
| A16 | kill -9 mid-turn loses nothing; a silent feed asks once | pass |
| A17 | a backup restores byte-identical | pass |
| A18 | A05 with an S3 bucket | pass |
| A19 | one real exchange on the owner's provider | blocked (no live key) |
| A20 | an update replays, deploys and rolls back | pass |

## Install

With Claude Code on the box: over SSH, install git (`sudo apt install -y git`) and Claude Code (`curl -fsSL https://claude.ai/install.sh | bash`), clone this repository, run `claude` in it, sign in, and ask it to set up Plebian (`/setup`, `.claude/skills/setup/SKILL.md`). It installs the newest release and walks through the phone, pairing, the model key and stand-in, the Omi, mail, calendar, texts, storage, backups and updates in that conversation, recording each first-run check in that checkout's `first-run.jsonl`. After setup, Plebian's agent answers questions about the Omi from the pinned Omi release and the Omi's live state. By hand:

1. **Server**: on a Raspberry Pi 5 (or any Debian/Ubuntu machine with systemd):
   ```
   v=v0.0.3                            # the newest tag on the Releases page
   arch=$(dpkg --print-architecture)   # arm64 on a Pi 5, amd64 on a PC or VM
   curl -LO https://github.com/garf42/Plebian-/releases/download/$v/plebian-linux-$arch.tar.gz
   curl -LO https://github.com/garf42/Plebian-/releases/download/$v/plebian-linux-$arch.tar.gz.sha256
   sha256sum -c plebian-linux-$arch.tar.gz.sha256 && tar xzf plebian-linux-$arch.tar.gz
   sudo ./plebian/bin/plebian install
   ```
   - It installs into `/opt/plebian` (`--root` to change) and creates two system accounts.
   - It downloads the speech models (sherpa-onnx's releases, pinned hashes) and the release's browser bundle (checked by its `.sha256`).
   - Through `apt`, and only what the box lacks: Chromium's libraries (Playwright's list, with fonts and Xvfb) for the browser, and `poppler-utils` (pdftotext) for the agent's tools.
   - It prints a Tailscale sign-in link; once the box is on your tailnet it prints a pairing code.
   - `sudo /opt/plebian/bin/plebian pair` prints a new code.
   - `sudo /opt/plebian/bin/plebian uninstall` removes the root and the two accounts and leaves the system packages.
2. **App**: on your Android phone, install the Tailscale app, then install `plebian.apk` from the same release.
3. **Pair and connect**: enter the code, then go through Settings: model, feeds (mail, calendar, texts) and system (storage, backups, updates); pair the Omi from its page.

First run: `/setup` in Claude Code on the box asks every first-run check in conversation and records each outcome in that checkout's `first-run.jsonl`.

## Docs

- `docs/plebian.md` — what it is, the app, the Omi, where it runs, setup
- `docs/agent.md` — how the agent works and why each decision was made
- `docs/tracer-paper-memory.md` — the memory
- `build/` — the build plan (constitution, node contracts, seams, probes)

## License

AGPL-3.0. Third-party notices in `NOTICE.md`.
