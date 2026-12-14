<p align="center"><img src="docs/design/wordmark-on-forest.png" width="420" alt="Plebian"></p>

# Plebian

An agent you own, as your ears and memory. It hears your day through an Omi you wear, reads the texts you receive, remembers like a person does, and answers Claude through one door on your box, so the assistant you already talk to can ask it what was said, heard, texted or remembered. It runs on a box you own and talks to whichever AI model you choose.

- **Open source** — no telemetry; every release built by public CI.
- **Model agnostic** — any Anthropic-style or OpenAI-compatible provider, local models included.
- **Your data** — one directory on your box (or your own bucket). Nothing outside the box reads the store: Claude reaches the memory only by asking the agent. Nothing goes to Omi's servers or to us.
- **Changes nothing outside the box** — the agent reads, answers, keeps and drafts; it holds no tool that sends, posts or pays.
- **Asks nothing after the first connection** — the tailnet, the pairing, the Omi, texts and Claude are each connected once.
- **For working people** — a Pi and an SSD; code watches your feeds for free and the model is only called when something needs it.

## Status

From CI run 49253201916 (server) on commit 3242734, released as v0.2.0, and app run 49244747761 on f29eac4, whose app and server code 3242734 carries unchanged, the same on amd64 and arm64, each scenario run twice; the install path also passes on Debian 12 and Debian 13 arm64; TP-T1…T17 pass on both architectures (memory run 49253201941 on the same commit):

| Scenario | What it proves | State |
|---|---|---|
| A01 | install leaves nothing outside its root but its accounts and installs no system package; uninstall removes them | pass |
| A02 | pairing; an unpaired client reads nothing | pass |
| A03 | a message gets a reply; every sealed turn rebuilds byte-exact | pass |
| A04 | a failed step becomes a redline, its repeat held once | pass |
| A05 | live Omi audio lands as heard rows with speakers | pass |
| A06 | offline audio lands at its true wall time | pass |
| A07 | an unnamed voice opens one question | pass |
| A08 | overheard words never act; a landed text reaches nothing past the box | pass |
| A09 | a heard fact is answered with who and when | pass |
| A10 | a text lands, the owner's own does not; a question through the door is answered from it | pass |
| A13 | the clock opens the night's entry | pass |
| A15 | both wire formats; fallback; per-model budget | pass |
| A16 | kill -9 mid-turn loses nothing; a silent feed asks once | pass |
| A17 | a backup restores byte-identical | pass |
| A18 | A05 with an S3 bucket | pass |
| A19 | one real exchange on the owner's provider | pass |
| A20 | an update replays, deploys and rolls back | pass |
| A21 | a message through the door is answered in the same call, as a sealed turn of the one thread | pass |
| A22 | a heard fact asked through the door, with who and when; a redo charges the first call | pass |
| A23 | a voice named through the door carries the name from then on | pass |
| A24 | the night's entry and its held lines through the door; the phone's fits unmoved | pass |
| A25 | the door answers nothing unauthorised, carries none of the app's API, and ends at revoke | pass |
| A26 | the owner's exchanges carry no tool that reaches past the box; web reads only in the weekly sweep | pass |
| A27 | the app joins the tailnet by itself and carries the Omi with no route from the phone's OS | pass |
| A28 | a v0.1.3 box updates in place: nothing lost, no re-pairing, rollback on a failed start | pass |

## Install

With Claude Code on the box: over SSH, install git (`sudo apt install -y git`) and Claude Code (`curl -fsSL https://claude.ai/install.sh | bash`), clone this repository, run `claude` in it, sign in, and ask it to set up Plebian (`/setup`, `.claude/skills/setup/SKILL.md`). It installs the newest release and walks through the phone, the tailnet, pairing, the model key and stand-in, the Omi, texts, storage, backups, updates and Claude's door in that conversation, recording each first-run check in that checkout's `first-run.jsonl`. After setup, Plebian's agent answers questions about the Omi from the pinned Omi release and the Omi's live state. By hand:

1. **Server**: on a Raspberry Pi 5 (or any Debian/Ubuntu machine with systemd):
   ```
   v=v0.2.0                            # the newest tag on the Releases page
   arch=$(dpkg --print-architecture)   # arm64 on a Pi 5, amd64 on a PC or VM
   curl -LO https://github.com/garf42/Plebian-/releases/download/$v/plebian-linux-$arch.tar.gz
   curl -LO https://github.com/garf42/Plebian-/releases/download/$v/plebian-linux-$arch.tar.gz.sha256
   sha256sum -c plebian-linux-$arch.tar.gz.sha256 && tar xzf plebian-linux-$arch.tar.gz
   sudo ./plebian/bin/plebian install
   ```
   - It installs into `/opt/plebian` (`--root` to change) and creates two system accounts.
   - It downloads the speech models (sherpa-onnx's releases, pinned hashes) and installs no system package.
   - It prints a Tailscale sign-in link; once the box is on your tailnet it prints a pairing code.
   - `sudo /opt/plebian/bin/plebian pair` prints a new code.
   - `sudo ./plebian/bin/plebian update` from a newer release's tarball updates in place and puts the replaced program back if the new one does not start.
   - `sudo /opt/plebian/bin/plebian uninstall` removes the root and the two accounts.
2. **App**: on your Android phone, install `plebian.apk` from the same release. The Tailscale app is not needed: the app joins your tailnet by itself from Settings → Pair.
3. **Pair and connect**: enter the code, then go through Settings: model, feeds (texts), Claude (the door) and system (storage, backups, updates); pair the Omi from its page.
4. **Claude**: Settings → Claude opens the door and shows its URL and, once, its token; add them to your Claude account as a custom connector and set its one tool to always allow.

First run: `/setup` in Claude Code on the box asks every first-run check in conversation and records each outcome in that checkout's `first-run.jsonl`.

## Docs

- `docs/plebian.md` — what it is, the app, the Omi, where it runs, setup, Claude and the door
- `docs/agent.md` — how the agent works and why each decision was made
- `docs/tracer-paper-memory.md` — the memory
- `build/` — the build plan (constitution, node contracts, seams, probes)

## License

AGPL-3.0. Third-party notices in `NOTICE.md`.
