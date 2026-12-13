# v0.1.3 box fixture

- What it is: the state of a Plebian box at release v0.1.3, written by v0.1.3's own code, for a test that updates such a box in place to the next release.
- Commit: 5f04db9 (v0.1.3). The generator ran v0.1.3's `serve()` in process on a fresh root, with the fixture servers (clock, model, mail, ical, texts) in process and the tools runner as v0.1.3's own `plebian runner`. No row was written by hand-written SQL.

## Files

- `state.tar.gz`: paths relative to the install root, 7,094,793 bytes (sha256 6e765c1173d21240c48f6f4ba9cd203c8dd4a71b8948838c3ececd93ed5560bc).
  - Holds `config.json`, `data/store.db` (schema 17), `data/blobs/`, `data/blobs/kept/`, `secrets/secrets.json`, `workspace/` (with `workspace/outside/53/invoice.pdf`), `browser/MARKER` and `browser/profile/`, `firmware/`, `home/server/` and `home/tools/`.
  - Leaves out `bin/` (lay v0.1.3's program or build 5f04db9) and `run/` (made at start).
  - The WAL is checkpointed, and the `-wal` and `-shm` files are not in the tar.
- `manifest.json`: every id a test needs.
  - Device: id, token, public key.
  - `turn_ids_by_kind`, `turn_ids_by_opener`, `draft_ids_by_tool` (waiting drafts only), `heard_ids_by_source`.
  - The cue's words and the mail row they light; page dates; counts per table.
  - The sha256 of v0.1.3's `TurnBytes` rebuild for each sealed turn, and of each key heard row's rebuilt bytes.
  - The tool band kept for each turn.
- `device_key.pem`: the paired device's P-256 private key (SEC 1, `EC PRIVATE KEY`). It is a throwaway test key whose scalar is sha256("plebian v0.1.3 fixture device key (test only)").
- `generator.go.txt`: the generator. It is `server/cmd/plebian/gen013_test.go` at 5f04db9, saved as text so that it does not compile here. It holds `TestGenerate`, `TestManifest` and `TestVerify`.
- `genhook.patch.txt`: the six-line hook in v0.1.3's `server/cmd/plebian/main.go` that hands the generator the loop and browser box `serve()` built.

## Store contents

- Device `5AQ5NM7KLNBMB6E3` ("fixture phone"), paired through `plebian pair` and `POST /v1/pair`.
- 54 heard rows:
  - 52 mail: rows 2–21 and 23–54. 50 of them are background mail from a crew list that gives the lamp a heard body.
    - Row 53 is the vendor invoice. Its PDF attachment is in blob `5723b0c9…`, and its original is at `data/blobs/57/5723b0c9…`.
    - Row 54 is Dale's mail, "Can I bring the gravel Wednesday?".
  - 1 calendar (row 1, "Gravel delivery").
  - 1 text (row 22, Dale, "running late, there by 10").
- 15 sealed turns in the one thread:
  - Turn 1: the owner's message, answered.
  - Turn 2: the mail feed's silence question.
  - Turn 3: crew notes.
  - Turn 4: the cue "is Dale bringing the gravel wednesday?", which lights heard row 54, quoted in the reply.
  - Turns 5–6: a failed `read` and its redline (loop 1, closed at turn 11).
  - Turns 7–8: a `keep` (order loop 2, due 2026-12-07T15:00Z).
  - Turn 9: the owner's message, day 2.
  - Turn 10: opened by the browser's wheel hand-back (opener `wheel`, parts `wheel`, `agent`).
  - Turn 11: the owner's message, day 2.
  - Turns 12–15, day 3: mail_send draft 1, text_send draft 2, `ask` (question loop 3, open).
- Waiting drafts:
  - 1 `mail_send`, step "mail_send Dale", in_reply_to 54.
  - 2 `text_send`, step "text_send c-dale".
  - 3 `browser_send`, the held checkout, from the loop's held-draft path fed by the browser box with no Chromium.
- Standing: "text_send c-crew", granted by a signed `POST /v1/admin/grant`, grant id `5AQ5NM7KLNBMB6E3:gen-6`.
- Settings include `search_url` = `https://search.example/html/?q=`. Feeds rows: mail, calendar, texts.
- Secrets file keys: `mail`, `calendar`, `texts`, and two `provider:anthropic:<loopback>` keys. Every value is a fake the generator made, for example `fixture-mail-password-not-a-secret` and `fixture-model-key-not-a-secret`.
- Days with pages: 2026-11-24 … 2026-12-03 (mail dates reach back a week). The clock ends at 2026-12-04T16:00Z, so 12-01 … 12-03 are past pages. The zone is UTC.

## Laying it under a root

- Extract `state.tar.gz` into an empty root, lay `bin/plebian`, then rewrite `config.json`'s `clock_source` to a live time fixture set at or after 2026-12-04T16:00Z.
- `texts_source`, the mail and calendar secrets, the feeds cursors, the mail rows' external ids and the model routes name loopback ports of the generator's fixtures. Those ports are gone now: the feeds fail to connect as a box whose links are down does, and a turn needs the model re-pointed (`/v1/setup/model`).
- The device signs admin bodies with `device_key.pem`: `X-Plebian-Signature` is the base64 ECDSA ASN.1 signature over sha256(body), and the body carries `nonce` and `at`.

## Rerunning the generator

- Check out 5f04db9 in a scratch worktree and apply `genhook.patch.txt`. Copy `generator.go.txt` to `server/cmd/plebian/gen013_test.go`.
- Build the program with `go build -ldflags "-X plebian/server/api.Commit=5f04db9" -o <bin>/plebian ./server/cmd/plebian`, and, from the clean tree, the fixture CLI with `cd tests/fixtures && go build -o <bin>/fixture ./cmd/fixture` (its own module).
- From `server/`, run `GEN_OUT=<short dir> PLEBIAN_BIN=<bin>/plebian go test -p 2 -timeout 40m -run 'TestGenerate$' ./cmd/plebian/`. GEN_OUT must be a short path, because the runner's unix socket path has a length limit.
- Then run `GEN_OUT=<dir> go test -run 'TestManifest$' ./cmd/plebian/`.
- Then build the tar: `tar --sort=name --owner=0 --group=0 --numeric-owner --mtime='2026-12-04 16:00Z' -czf state.tar.gz -C <dir>/root --exclude=./bin --exclude=./run --exclude=./data/store.db-shm --exclude=./data/store.db-wal .`.
- Check the result: `GEN_OUT=<new dir> PLEBIAN_BIN=… FIXTURE_BIN=<bin>/fixture FIXTURE_TAR=… FIXTURE_MANIFEST=… FIXTURE_KEY=… go test -run 'TestVerify$' ./cmd/plebian/`. It checks that:
  - the token reads the thread;
  - `/v1/open` lists the three waiting drafts;
  - the past day pages are served;
  - the invoice's original is served;
  - the key signs an action;
  - `plebian replay --verify` is ok;
  - all 15 turns rebuild to the manifest's digests;
  - the cue lights row 54.
- A rerun gives the same shape and the same numbered ids, but the device id, token, loopback ports and turn digests differ.

## Not in it

- No Omi stretch: this box has no speech models (`speech/silero_vad.onnx` is missing), so v0.1.3's audio path cannot transcribe here.
- No Chromium: `browser/` holds only a marker and an empty profile directory.
