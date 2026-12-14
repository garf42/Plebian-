# v0.1.3 box fixture

- What it is: the state of a Plebian box at release v0.1.3, for a test that updates such a box in place to the next release.
- Commit: 5f04db9 (v0.1.3). The generator ran v0.1.3's `serve()` in process on a fresh root, with the fixture servers (clock, model, mail, ical, texts) in process and the tools runner as v0.1.3's own `plebian runner`. No row was written by hand-written SQL.
- Writers: every file under the root was written by v0.1.3's code, except `browser/MARKER` and `browser/profile/`.
  - The generator placed those two. v0.1.3 makes `<root>/browser` only in install, from a Chromium bundle, and this box has none. They stand in for that directory (`manifest.placed_by_generator`).
  - `workspace/outside/53/invoice.pdf` was written by v0.1.3's runner: turn 9's `lookup {"row":53}` went through `feeds.PutOut` and `tools.Job{Put}`.

## Files

- `state.tar.gz`: paths relative to the install root, 7,111,004 bytes (sha256 22a7a4e4bb70adf475d1382f0e202bf3747ab521d5131e8d72e24073bc5f455b).
  - Holds `config.json`, `data/store.db` (schema 17), `data/blobs/`, `data/blobs/kept/`, `secrets/secrets.json`, `workspace/` (with `workspace/outside/53/invoice.pdf`), `browser/MARKER` and `browser/profile/`, `firmware/`, `home/server/` and `home/tools/`.
  - Leaves out `bin/` (lay v0.1.3's program or build 5f04db9) and `run/` (made at start).
  - The WAL is checkpointed, and the `-wal` and `-shm` files are not in the tar.
- `manifest.json`: every id a test needs. It is the reference for ids.
  - Device: id, token, public key.
  - `turn_ids_by_kind`, `turn_ids_by_opener`, `draft_ids_by_tool` (waiting drafts only), `heard_ids_by_source`.
  - The cue's words and the mail row they light; page dates; counts per table.
  - The sha256 of v0.1.3's `TurnBytes` rebuild for each sealed turn, and of each key heard row's rebuilt bytes.
  - The tool band kept for each turn.
  - `fakes`, `placed_by_generator`, `host_clock_stamps`, `not_in_it`.
- `device_key.pem`: the paired device's P-256 private key (SEC 1, `EC PRIVATE KEY`). It is a throwaway test key whose scalar is sha256("plebian v0.1.3 fixture device key (test only)").
- `generator.go.txt`: the generator. It is `server/cmd/plebian/gen013_test.go` at 5f04db9, saved as text so that it does not compile here. It holds `TestGenerate`, `TestManifest` and `TestVerify`.
- `genhook.patch.txt`: the six-line hook in v0.1.3's `server/cmd/plebian/main.go` that hands the generator the loop and browser box `serve()` built.

## Store contents

- Device `227GBW4ETUAPKLD2` ("fixture phone"). Its pair code was made by v0.1.3's `api.NewPairCode` (what `plebian pair` calls), stamped with the fixture clock. It paired through `POST /v1/pair`.
- 54 heard rows:
  - 52 mail: rows 1, 3–24 and 26–54. 50 of them are background mail from a crew list that gives the lamp a heard body.
    - Row 53 is the vendor invoice. Its PDF attachment is in blob `5723b0c9…`, and its original is at `data/blobs/57/5723b0c9…`.
    - Row 54 is Dale's mail, "Can I bring the gravel Wednesday?".
  - 1 calendar (row 2, "Gravel delivery").
  - 1 text (row 25, Dale, "running late, there by 10").
- 17 sealed turns in the one thread:
  - Turn 1: the owner's message, answered.
  - Turn 2: the mail feed's silence question.
  - Turn 3: crew notes.
  - Turn 4: the cue "is Dale bringing the gravel wednesday?", which lights heard row 54, quoted in the reply.
  - Turns 5–6: a failed `read` and its redline (loop 1, closed at turn 13).
  - Turns 7–8: a `keep` (order loop 2, due 2026-12-07T15:00Z).
  - Turns 9–10: `lookup` with `row` 53, which put the invoice's PDF in the outside folder.
  - Turn 11: the owner's message, day 2.
  - Turn 12: opened by the browser's wheel hand-back (opener `wheel`, parts `wheel`, `agent`).
  - Turn 13: the owner's message, day 2.
  - Turns 14–17, day 3: mail_send draft 1, text_send draft 2, `ask` (question loop 3, open).
- Waiting drafts:
  - 1 `mail_send`, step "mail_send Dale", in_reply_to 54.
  - 2 `text_send`, step "text_send c-dale".
  - 3 `browser_send`, the held checkout, from the loop's held-draft path fed by the browser box with no Chromium.
- Standing: "text_send c-crew", granted by a signed `POST /v1/admin/grant`, grant id `227GBW4ETUAPKLD2:gen-7`.
- Settings include `search_url` = `https://search.example/html/?q=`. Feeds rows: mail, calendar, texts.
- Secrets file keys: `mail`, `calendar`, `texts`, and two `provider:anthropic:<loopback>` keys. Every value is a fake the generator made:
  - `fixture-mail-password-not-a-secret`, `fixture-model-key-not-a-secret`, `fixture-sub-key-not-a-secret`, `owner@example.com`.
  - `texts` is a Google Messages session minted by `tests/fixtures/texts` (the fake Google Messages server) at a loopback port now gone. Every key, cookie and token in it is random test material (`manifest.fakes.texts_session`).
- Days with pages: 2026-11-24 … 2026-12-03 (mail dates reach back a week). The clock ends at 2026-12-04T16:00Z, so 12-01 … 12-03 are past pages. The zone is UTC.
- Times: every stored time is the fixture clock's, except two values in the `texts` secret (`manifest.host_clock_stamps`):
  - `tachyon_expiry`: libgm's host clock plus the token's 24 h TTL.
  - `dest_phone_id`: the fake server's phone id, its host clock in microseconds.
  - Both carry the generating host's date, after `clock.end`. No ordering or "nothing after the clock's end" check should read them.
  - The calendar cursor's `last_modified` is the fixture clock's (the generator serves the ical fixture with a Last-Modified of the fixture clock's hour before day 1).

## Laying it under a root

- Extract `state.tar.gz` into an empty root, lay `bin/plebian`, then rewrite `config.json`'s `clock_source` to a live time fixture set at or after the last turn (`manifest.turns`' last `at`, 2026-12-03T15:02Z; no row of the store is stamped later, the keep order's due date apart).
- The three drafts were shown in the last turn's exchange. v0.1.3 holds a waiting draft for a day until its pool has fitted a line (TP-07), so on a clock past 2026-12-04T15:02Z v0.1.3 itself releases them at the first turn it takes; a scenario that needs them waiting under v0.1.3 sets its clock inside that day.
- `texts_source`, the mail and calendar secrets, the feeds cursors, the mail rows' external ids and the model routes name loopback ports of the generator's fixtures. Those ports are gone now: the feeds fail to connect as a box whose links are down does, and a turn needs the model re-pointed (`/v1/setup/model`).
- The device signs admin bodies with `device_key.pem`: `X-Plebian-Signature` is the base64 ECDSA ASN.1 signature over sha256(body), and the body carries `nonce` and `at`.

## Rerunning the generator

- Build the v0.1.3 program from a pristine 5f04db9 (`git archive 5f04db9`, or a fresh worktree with no hook): `go build -ldflags "-X plebian/server/api.Commit=5f04db9" -o <bin>/plebian ./server/cmd/plebian`. Build the fixture CLI there too: `cd tests/fixtures && go build -o <bin>/fixture ./cmd/fixture` (its own module).
- In a separate 5f04db9 scratch worktree, apply `genhook.patch.txt` and copy `generator.go.txt` to `server/cmd/plebian/gen013_test.go`. The hooked tree is for running the generator only; the program laid in the root is the pristine one.
- From the hooked tree's `server/`, run `GEN_OUT=<short dir> PLEBIAN_BIN=<bin>/plebian go test -p 2 -timeout 40m -run 'TestGenerate$' ./cmd/plebian/`. GEN_OUT must be a short path, because the runner's unix socket path has a length limit.
- Then run `GEN_OUT=<dir> go test -run 'TestManifest$' ./cmd/plebian/`.
- Then build the tar: `tar --sort=name --owner=0 --group=0 --numeric-owner --mtime='2026-12-04 16:00Z' -czf state.tar.gz -C <dir>/root --exclude=./bin --exclude=./run --exclude=./data/store.db-shm --exclude=./data/store.db-wal .`.
- Check the result: `GEN_OUT=<new dir> PLEBIAN_BIN=… FIXTURE_BIN=<bin>/fixture FIXTURE_TAR=… FIXTURE_MANIFEST=… FIXTURE_KEY=… go test -run 'TestVerify$' ./cmd/plebian/`. It checks that:
  - the token reads the thread;
  - `/v1/open` lists the three waiting drafts;
  - the past day pages are served;
  - the invoice's original is served;
  - the put-out file equals the invoice's attachment;
  - the key signs an action;
  - `plebian replay --verify` is ok;
  - all 17 turns rebuild to the manifest's digests;
  - the cue lights row 54.
- A rerun gives the same shape, but the device id, token, loopback ports, turn digests and the text row's id can differ. The committed manifest matches only the committed tar.

## Not in it

- No Omi stretch: this box has no speech models (`speech/silero_vad.onnx` is missing), so v0.1.3's audio path cannot transcribe here.
- No Chromium: `browser/` holds only a marker and an empty profile directory, both placed by the generator.
- No `.browser-stage`: v0.1.3's install removes it when it returns, so a box holds one only after an install died part way. A test of its removal must plant one.
- No `tailscale/` directory.
