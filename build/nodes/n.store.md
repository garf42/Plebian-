# node: n.store

spec: TP-03 (tables), TP-08, TP-T2, TP-T14, TP-T16 (what the reads before a reply and at each landing go through); AG-05 (OS users), AG-06 (write-ahead); PL-07 (storage, cloud option)

## assume
[BINDING] origin: specified
- in: src.host — Linux with systemd; a root path chosen at install; a data directory on any mounted drive; optionally an S3-compatible bucket with credentials

## guarantee
[BINDING] origin: specified
- out: one SQLite file `<root>/data/store.db` holding every TP-03 table; a blob store (directory or S3-compatible bucket) holding audio originals and messages as received, each addressed by its sha256
- the store file is owned by the server user, mode 0600; opening it as the tools user fails with a permission error
- a row is durable before the call it records runs; after kill -9 every sealed turn is present
- every sealed turn and heard row rebuilds byte for byte from its spelling and matches the hash fixed at seal, before and after any respelling
- a consistent snapshot of the store can be taken while the server is serving, and restores to a store that passes the rebuild check
- migrations are forward-only and versioned; sealed content is byte-identical across a migration
- a blob read returns exactly the bytes written under its hash, from either backend

## oracle
type: derivable
risk: semantic,reproducibility
fixtures: `tests/store/` (synthetic sheets with known bytes); probe `tests/probes/sqlite`; MR-1, MR-2, MR-3

## metamorphic relations
[BINDING] origin: specified
- MR-1: write the same sheets in two separate processes ⇒ identical row hashes and identical spellings
- MR-2: snapshot, restore to a fresh root, rebuild ⇒ every hash matches
- MR-3: swap the blob backend (directory ↔ S3-compatible) ⇒ identical reads by hash

## demons
- D1: hashes the stored spelling instead of the rebuilt bytes, so a corrupt expansion still "verifies"
  kill_test: tests/store/test_rebuild_hash
  negative_check: seen red (re-run 2026-11-27) — store_test.go:57: verify passed a corrupted store
  status: killed
- D2: creates the store under the default umask, readable by the tools user
  kill_test: tests/store/test_tools_user_denied
  negative_check: seen red (re-run 2026-11-27) — store_test.go:81: /tmp/TestToolsUserDenied2635390259/001/data/store.db is -rw-r--r--: readable beyond its owner
  status: killed
- D3: buffers writes behind the call, so a crash loses the last sealed turn
  kill_test: tests/store/test_kill9_durable
  negative_check: seen red (re-run 2026-11-27) — store_test.go:149: turn 200 (of 200 reported sealed) lost after kill -9: sql: no rows in result set
  status: killed
- D4: the newest fragments holding a symbol are found by sorting every fragment that ever held it (no (symbol, fragment) index)
  kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn
  negative_check: seen red (2026-12-01, migration 10 keeping the (symbol) index alone, on a copy of the million-turn store TP-T16 wrote with its index swapped the same way) — the big store lived its recent history at about 12 s a turn (52 of 1,000 turns in 10 min, 999,052 to 999,053 in 30 s, against all 1,000 in 81 s without the demon); stopped at 23 min, the goroutine dump held the loop in recall.(*R).Cover's newest-fragments query reading pages; the test's limit would have expired first
  status: killed
- D5: a label's pair (its retired twin) is found by scanning every symbol
  kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn
  negative_check: seen red (2026-12-01, migration 10 without symbols_pair, on a copy of the million-turn store TP-T16 wrote with that index dropped) — flat_test.go:141: event: median 562.926797ms on the million-turn store past the thousand-turn store's largest 101.872022ms; in that run assemble crossed its bound too (12.345702ms past 11.81629ms), a stage the demon does not touch (n.recall's TP-T16 note)
  status: killed
- D6: an earlier reading of the same size is found by scanning every earlier fragment
  kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn
  negative_check: seen red (2026-12-01, migration 10 without fragments_size, on a copy of the million-turn store TP-T16 wrote with that index dropped) — flat_test.go:141: index: median 405.313943ms on the million-turn store past the thousand-turn store's largest 28.928145ms; event: median 494.715271ms on the million-turn store past the thousand-turn store's largest 152.030681ms
  status: killed
- D7: S3Blobs derives its signing key from the request's time stamp where SigV4 takes its day, a signature no S3 server takes (the S3 fixture that checked only the key id let it pass: G116)
  kill_test: tests/store/s3_test.go TestBucketBlobs; tests/acceptance A18 bucket_set (tests/demons/n.store-D7.patch)
  negative_check: seen red (2026-12-01, the patch on wf/proof 14b7a56) — local go test: s3_test.go:28: moved 0: moving f59849a4…: bucket PUT answered 403; plebian-sysd:22.04 box, A18 against the release artifact built with it: bucket_set: storage setup answered 502 (audio_in_bucket and nothing_left_on_disk red after it). With the fixture as it stood at 444d524 (the key id alone), TestBucketBlobs passed with the demon installed
  status: killed
- D8: a landing's tick (its source's newest tick plus one) is read by walking every row its source holds (no (source, tick) index), so a first sync is quadratic (G160)
  kill_test: tests/store/flat_test.go TestLandingFlat
  negative_check: seen red (2026-12-02, local amd64 go test, migration 12 without heard_source_tick) — flat_test.go:126: a landing read 11452.0 pages at 44530, past 118.5 (53.2 at 122, times ln 44530 / ln 122)
  status: killed
- D9: a landing's check whether its key's newest row was since covered lists every row ever landed (no index on covers), or every row that covers another (Lander.Put's NOT IN form)
  kill_test: tests/store/flat_test.go TestLandingFlat
  negative_check: seen red (2026-12-02, local amd64 go test) — migration 12 without heard_covers: flat_test.go:126: a repeat read 2927.0 pages at 44530, past 55.7 (25.0 at 122, times ln 44530 / ln 122); with the index but Lander.Put's check as `id NOT IN (SELECT covers FROM heard WHERE covers IS NOT NULL)` (as at fb14739): a repeat read 74.0 pages at 44530, past 15.6 (7.0 at 122, times ln 44530 / ln 122)
  status: killed
- D10: a heard line's words share the thread's word index (fragment_symbols), so the lamp finds the newest heard lines holding a word by sorting, or walking past, every thread line holding it, and the thread's by-word reads (cover, recall's lamp, what followed, the signature check) walk past every heard line holding it
  kill_test: tests/store/flat_test.go TestLampFlat; TestThreadFlat
  negative_check: seen red (2026-12-02, local amd64 go test, migration 12 without heard_symbols, its move and fragment_symbols_thread, server/underlay/land.go as at fb14739) — flat_test.go:202: the lamp read 14242.0 pages at 1000000, past 66.0 (33.0 at 1000, times ln 1000000 / ln 1000); flat_test.go:204: the heard line's words are not indexed apart from the thread's: [at 1000: 0 of its words in heard_symbols, 6 in fragment_symbols, a heard word written to fragment_symbols: <nil> …]; flat_test.go:230: a turn read 1875141.0 pages at 44530, past 8714.2 (3911.0 at 122, times ln 44530 / ln 122). With migration 12 whole but no fragment_symbols_thread: flat_test.go:204: … 1 of its words in heard_symbols, 0 in fragment_symbols, a heard word written to fragment_symbols: <nil>. An earlier cut of the fix (a heard flag on fragment_symbols, the lamp reading `fr.heard IS NOT NULL ORDER BY fs.fragment DESC`, a walk) read 2003912.0 pages at 1000000 against 1018.0 at 1000 in the lamp test
  status: killed
- D11: a turn finds what is still open by scanning every row ever written: the open redlines a success may close (closeRetraced's `closed_turn IS NULL AND kind='redline' AND call_turn IS NOT NULL`, with no ORDER BY, took no index: SCAN loops), and the inbound the loop takes next at each step (`done=0 AND … ORDER BY id LIMIT 1` walked every inbound ever taken: SCAN inbounds)
  kill_test: tests/store/flat_test.go TestOpenFlat
  negative_check: seen red (2026-12-02, local amd64 go test) — migration 12 without loops_open_kind: flat_test.go:274: a turn with a success read 41614.0 pages at 1000000, past 6494.0 (3247.0 at 1000, times ln 1000000 / ln 1000); without inbounds_open: flat_test.go:274: a turn with a success read 110221.0 pages at 1000000, past 6628.0 (3314.0 at 1000, times ln 1000000 / ln 1000)
  status: killed

## clauses
- [BINDING] origin: derived — no read before a reply scans the history: the newest fragments holding a symbol come off the (symbol, fragment) index, a label's pair off (left, right), an earlier reading of the same size off (kind, tokens, size, turn), open loops off a partial index, and the thread's fragment count off a counter the store's triggers keep (migration 10) (kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn)
- [BINDING] origin: derived — a landing reads the same few pages however much has landed before it, and a turn however many loops and inbounds came before it: a landing's tick (its source's newest plus one, read in the statement that writes the row, so two landings of a source never share one) off heard(source, tick); whether its key's newest reading was since covered off heard(covers); a heard line's words in heard_symbols, apart from the thread's fragment_symbols (which refuses them), so the lamp's newest heard lines holding a word pass no thread line and the thread's by-word reads pass no heard line; a success's open redlines off the open loops of their kind, and the loop's next inbound off the inbounds not yet taken (migration 12). Pages are counted, not timed: the large store may read at most ln(large)/ln(small) times the small store's pages, a B-tree's depth (kill_test: tests/store/flat_test.go TestLandingFlat; TestLampFlat; TestThreadFlat; TestOpenFlat)
- [BINDING] origin: derived — S3Blobs signs every request with AWS Signature Version 4 in the header form (host, x-amz-content-sha256 and x-amz-date signed; the payload's SHA-256; the key derived from the day, the region and s3), and a server verifying it as S3 does takes it: the S3 fixture, which AWS's own suite vectors hold to AWS's signatures (n.proof) (kill_test: tests/store/s3_test.go TestBucketBlobs; tests/acceptance A18 bucket_set)
- [ADVISORY] origin: derived — migration 12 as run (2026-12-02, local amd64, four cores shared with four other builds, load 6–13): on a 480 MB store (1,044,530 fragments, 6,267,180 word rows, a million loops and taken inbounds, a year of mail) it took 4.3 s and moved 267,180 heard word rows to heard_symbols, leaving 6,000,000; TP-T16 passed on ef7abb8 (deep past 999,000 turns in 32m3s against 25–31 min before the store refused heard words in fragment_symbols; medians 1M / 1K largest: assemble 39.0 / 67.0 ms, index 16.8 / 80.4 ms, cover 34.9 / 53.6 ms, event 227.6 / 360.9 ms); tests/probes/imap at 365 days landed 44,530 in 442.4 s against 1,093 s at fb14739 in the same hour, 9.9 ms a message at 365 days and 13.4 at 90 (go-imap prefab row)
- [ADVISORY] origin: derived — pure-Go SQLite (modernc v1.63.0) wrote 1M turns + 4M uses in 26–28 s and snapshotted 232 MB with VACUUM INTO in 1.2 s on two x86 cores; rerun the probe on arm64 CI before relying on these on a Pi (prefab: modernc.org/sqlite v1.63.0)

## open gaps
- none
