# Probes

Each probe exercises one external dependency at Plebian's own dimensions, twice, and prints results that must match across runs. Results are recorded in `build/prefabs.jsonl`; re-run on arm64 in CI during phase 0.

| Probe | Run |
|---|---|
| SQLite at a million-turn store | `cd sqlite && go run . /tmp/probe.db` |
| Speech: two voices, diarization, transcription | `python3 -I speech/probe_speech.py <models-dir>` (models from sherpa-onnx releases: Parakeet-TDT 0.6B v2 int8, pyannote segmentation 3.0, TitaNet-small; voices from `espeak-ng`) |
| Backups | `RESTIC=restic backup/probe_restic.sh` |
| Texts: libgm against a fake Google Messages at its HTTP boundary; the live account at first run | `go test ./tests/feeds -run 'TestText|TestCookieMap'`, `cd tests/fixtures && go test ./texts` (libgm itself pairs, receives, sends); then `texts/first_run_checklist.md` on the owner's account and phone |
| Omi firmware pin: the tag, its commit, Omi's newest CV1 release, its toolchain | `bash tests/probes/firmware/probe_pin.sh` |
| Speech as the box runs it: the Go binding, Silero VAD, static libopus | `go run ./tests/probes/speech/binding <models-dir>` (the models server/ops/speech.go pins) |
| bubblewrap as the tools runner drives it | `go run ./tests/probes/sandbox [-bwrap <the release's bwrap>]` |
| tsnet as server/api calls it, against Tailscale's test control server | `cd tailnet && go test -count=1 -v .` |
| The printed pairing QR, decoded by ZXing | `cd qr && go test -count=1 -v .` |
| S3Blobs against MinIO (an S3 server the build did not write): a day of originals moved, one offline upload at the Omi's 512 MB, a region of MinIO's own, what it refuses | `go run ./tests/probes/s3 -minio <minio>` (MinIO built from the Go module proxy at the version its prefab row pins) |
| The owner's model provider: one authenticated listing through `models.Detect` with the repository secret `PLEBIAN_LIVE_KEY` (and `PLEBIAN_LIVE_BASE_URL`); `blocked: key` without it | `go run ./tests/probes/models` |
| First run, the box and phone (15 items, `box.pages` … `phone.update-in-place`): `owner/first_run_checklist.md` | asked in conversation by the setup skill (`/setup` on the box), outcomes in that checkout's git-ignored `first-run.jsonl` |
| First run, the Omi (14 items, `omi.pair` … `omi.tailscale-off-away`): `omi/first_run_checklist.md` | asked in conversation by the setup skill (`/setup` on the box), outcomes in that checkout's git-ignored `first-run.jsonl`; the skill's Omi facts come from the release's omi skill |
| First run, texts from the owner's account and phone (15 items, `texts.device-pairing` … `texts.cookie-formats`): `texts/first_run_checklist.md` | asked in conversation by the setup skill (`/setup` on the box), outcomes in that checkout's git-ignored `first-run.jsonl` |
| First run, the tailnet (3 items: `tailnet.expiry-off-box`, `tailnet.expiry-off-phone`, `tailnet.battery`): `tailnet/first_run_checklist.md` | asked in conversation by the setup skill (`/setup` on the box), outcomes in that checkout's git-ignored `first-run.jsonl` |
| First run, Claude's door (6 items, `door.public-443` … `door.texts`): `door/first_run_checklist.md` | asked in conversation by the setup skill (`/setup` on the box), outcomes in that checkout's git-ignored `first-run.jsonl` |
| Every first-run item has its one step | `go test ./tests/ops -run TestSetup` checks every item carries an id and has the one step that asks it, where its outcome is written, that the skill's Omi facts come from the release's omi skill, and that no step or checklist names a pulled part |
