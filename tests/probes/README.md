# Probes

Each probe exercises one external dependency at Plebian's own dimensions, twice, and prints results that must match across runs. Results are recorded in `build/prefabs.jsonl`; re-run on arm64 in CI during phase 0.

| Probe | Run |
|---|---|
| SQLite at a million-turn store | `cd sqlite && go run . /tmp/probe.db` |
| Speech: two voices, diarization, transcription | `python3 -I speech/probe_speech.py <models-dir>` (models from sherpa-onnx releases: Parakeet-TDT 0.6B v2 int8, pyannote segmentation 3.0, TitaNet-small; voices from `espeak-ng`) |
| Browser: held unsafe requests, owner input, cookies | `python3 -I browser/probe_browser.py` (Playwright for Python, Chrome) |
| MCP client ↔ Playwright MCP over CDP | `cd mcp && npm i @playwright/mcp && go run .` |
| Backups | `RESTIC=restic backup/probe_restic.sh` |
| Texts: libgm against a fake Google Messages at its HTTP boundary; the live account at first run | `go test ./tests/feeds -run 'TestText|TestCookieMap'`, `cd tests/fixtures && go test ./texts` (libgm itself pairs, receives, sends), `go test ./tests/browser -run TestSignInThrowaway`; then `texts/first_run_checklist.md` on the owner's account and phone |
| Omi firmware pin: the tag, its commit, Omi's newest CV1 release, its toolchain | `bash tests/probes/firmware/probe_pin.sh` |
| Speech as the box runs it: the Go binding, Silero VAD, static libopus | `go run ./tests/probes/speech/binding <models-dir>` (the models server/ops/speech.go pins) |
| bubblewrap as the tools runner drives it; pdftotext read through it | `go run ./tests/probes/sandbox [-bwrap <the release's bwrap>] [-chrome <chrome>]` |
| go-imap against Dovecot: a year of mail, then a day of IDLE pushes, then a restart | `go run ./tests/probes/imap [-image dovecot/dovecot:2.3.21 \| -dovecot "sudo -n /usr/sbin/dovecot"]` |
| go-ical on RFC 5545's recurrence, exception, override, zone, date and floating forms | `go run ./tests/probes/ical` |
| tsnet as server/api calls it, against Tailscale's test control server | `cd tailnet && go test -count=1 -v .` |
| The printed pairing QR, decoded by ZXing | `cd qr && go test -count=1 -v .` |
| S3Blobs against MinIO (an S3 server the build did not write): a day of originals moved, one offline upload at the Omi's 512 MB, a region of MinIO's own, what it refuses | `go run ./tests/probes/s3 -minio <minio>` (MinIO built from the Go module proxy at the version its prefab row pins) |
| The owner's model provider: one authenticated listing through `models.Detect` with the repository secret `PLEBIAN_LIVE_KEY` (and `PLEBIAN_LIVE_BASE_URL`); `blocked: key` without it | `go run ./tests/probes/models` |
| Playwright's install-deps on Debian 12 and 13 arm64 | the server workflow's `pi` job (TestOwnerPath on each base, after `install-deps --dry-run`) |
| First run: what only the owner's box, phone, Omi and accounts show (`omi/`, `texts/`, `owner/first_run_checklist.md`, each item with an id) | asked in conversation by the setup skill (`/setup` on the box), outcomes in that checkout's git-ignored `first-run.jsonl`; `go test ./tests/ops -run TestSetup` checks every item has the one step that asks it, where its outcome is written, and that the skill's Omi facts come from the release's omi skill |
