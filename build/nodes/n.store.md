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
- migrations only add: no row is ever deleted by one, migration 0's SQL is never edited, and the store never refuses a schema ahead of its program (G306, G314)
- the doors table (an appended migration): doors(id, token_hash UNIQUE, made_at, by_device, revoked_at), at most one door unrevoked (a partial unique index), an id held in devices or doors but never both; each owner message keeps the device or door it came through (AG-10)
- rows of sources no feed lands any more (mail, calendar), their blobs, the standing table and the drafts of tools no longer in the band stay in the store (G299, G306)
- a blob read returns exactly the bytes written under its hash, from either backend
- what only the box reads back (n.loop's replay record) is kept in Store.Kept, a blob directory of its own inside the originals' directory, never the bucket; a move of the originals to the bucket leaves it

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
  kill_test: tests/store/store_test.go TestRebuildHash
  negative_check: seen red (re-run 2026-11-27) — store_test.go:57: verify passed a corrupted store
  status: killed
- D2: creates the store under the default umask, readable by the tools user
  kill_test: tests/store/store_test.go TestToolsUserDenied
  negative_check: seen red (re-run 2026-11-27) — store_test.go:81: /tmp/TestToolsUserDenied2635390259/001/data/store.db is -rw-r--r--: readable beyond its owner
  status: killed
- D3: buffers writes behind the call, so a crash loses the last sealed turn
  kill_test: tests/store/store_test.go TestKill9Durable
  negative_check: seen red (re-run 2026-11-27) — store_test.go:149: turn 200 (of 200 reported sealed) lost after kill -9: sql: no rows in result set
  status: killed
- D4: the newest fragments holding a symbol are found by sorting every fragment that ever held it (no (symbol, fragment) index)
  kill_test: tests/store/flat_test.go TestHoldersFlat; tests/recall/flat_test.go TestTP16FlatPerTurn
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r8-underlay, migration 10 keeping the (symbol) index alone: its CREATE INDEX fragment_symbols_symbol_fragment and DROP INDEX fragment_symbols_symbol removed) — flat_test.go:324: laying a line read 12076903.0 pages at 1000000, past 12480.0 (6240.0 at 1000, times ln 1000000 / ln 1000), in 19 s; without the demon 175.0 and 226.0 pages (bound 350.0). TP-T16 with the same demon (2026-12-01, a copy of its million-turn store) never printed a failure: stopped at 23 min, about 12 s a turn against 81 s for all 1,000 without it, the goroutine dump in recall.(*R).Cover's newest-fragments query; the measured lay's own positive, its line's parent the newest line before it (2026-12-03, local amd64 go test -overlay on wf/r8h-audit, recall.Cover returning at once) — flat_test.go:327: at 1000 lines the line said again covers fragment 0, want the newest line before it, 1000; the test as b8e0289 had it passed that cover at 123.0 and 148.0 pages (the audit of b8e0289)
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
  negative_check: seen red (2026-12-02, local amd64 go test, migration 12 without heard_source_tick; re-run on 6e0db83) — flat_test.go:153: a landing read 11452.0 pages at 44530, past 118.5 (53.2 at 122, times ln 44530 / ln 122)
  status: killed
- D9: a landing's check whether its key's newest row was since covered lists every row ever landed (no index on covers), or every row that covers another (Lander.Put's NOT IN form)
  kill_test: tests/store/flat_test.go TestLandingFlat
  negative_check: seen red (2026-12-02, local amd64 go test; re-run on 6e0db83) — migration 12 without heard_covers: flat_test.go:153: a repeat read 2927.0 pages at 44530, past 55.7 (25.0 at 122, times ln 44530 / ln 122); with the index but Lander.Put's check as `id NOT IN (SELECT covers FROM heard WHERE covers IS NOT NULL)` (as at fb14739): flat_test.go:153: a repeat read 74.0 pages at 44530, past 15.6 (7.0 at 122, times ln 44530 / ln 122)
  status: killed
- D10: a heard line's words share the thread's word index (fragment_symbols), so the lamp finds the newest heard lines holding a word by sorting, or walking past, every thread line holding it, and the thread's by-word reads (cover, recall's lamp, what followed, the signature check) walk past every heard line holding it; or either index takes the other's lines; or an upgraded store loses its heard lines' words, or keeps them in fragment_symbols; or a turn walks the heard rows or their lines at all
  kill_test: tests/store/flat_test.go TestLampFlat; TestThreadFlat; tests/store/migrate_test.go TestMigration12Moves
  negative_check: seen red (2026-12-02, local amd64 go test, each form on 6e0db83 with its removal from there) — migration 12 without heard_symbols, its move, its delete and both refusals, server/underlay/land.go as at fb14739: flat_test.go:239: the lamp read 14242.0 pages at 1000000, past 66.0 (33.0 at 1000, times ln 1000000 / ln 1000); flat_test.go:241: the heard line's words are not indexed apart from the thread's: [at 1000: 0 of its words in heard_symbols, 6 in fragment_symbols, a heard word written to fragment_symbols: <nil> …]; flat_test.go:273: a turn read 42082250.0 pages at 1000000, past 44858.0 (22429.0 at 1000, times ln 1000000 / ln 1000). Without fragment_symbols_thread: flat_test.go:241: … 1 of its words in heard_symbols, 0 in fragment_symbols, a heard word written to fragment_symbols: <nil>, a thread word written to heard_symbols: constraint failed: a thread line's words are indexed in fragment_symbols (1811). Without heard_symbols_heard: flat_test.go:241: … a heard word written to fragment_symbols: constraint failed: a heard line's words are indexed in heard_symbols (1811), a thread word written to heard_symbols: <nil>; migrate_test.go:113: after the upgrade … a thread word written to heard_symbols: <nil>. Migration 12 without its move: migrate_test.go:104: upgraded to version 12: heard_symbols 0 rows (23 before, same: false), fragment_symbols 12 rows (12 before, same: true). Without its delete: migrate_test.go:104: upgraded to version 12: heard_symbols 23 rows (23 before, same: true), fragment_symbols 35 rows (12 before, same: false). recall's Cover walking the fragments each turn (`SELECT COUNT(*) FROM fragments WHERE writer <> 'zzz'`, the reviewer's form): flat_test.go:273: a turn read 20272.0 pages at 1000000, past 2662.0 (1331.0 at 1000, times ln 1000000 / ln 1000); walking the heard lines alone (`… WHERE heard IS NOT NULL`, off fragments_heard): a turn read 4715.0 pages at 1000000, past 2630.0 (1315.0 at 1000, times ln 1000000 / ln 1000). TestThreadFlat as it stood at 2073151 (a day's and a year's heard lines, which both walks passed) fails its own check: flat_test.go:273: a turn: a walk of the large store's rows (133 pages) on top of its 1365.0 stays within 2898.8: the test cannot see one. An earlier cut of the fix (a heard flag on fragment_symbols, the lamp reading `fr.heard IS NOT NULL ORDER BY fs.fragment DESC`, a walk) read 2003912.0 pages at 1000000 against 1018.0 at 1000 in the lamp test
  status: killed
- D11: a turn or a talk landing finds what is still open by scanning every row ever written: the open redlines a success may close (closeRetraced's `closed_turn IS NULL AND kind='redline' AND call_turn IS NOT NULL`, with no ORDER BY, took no index: SCAN loops), the inbound the loop takes next at each step (`done=0 AND … ORDER BY id LIMIT 1` walked every inbound ever taken: SCAN inbounds), and the taps a talk stretch takes (`stretch IS NULL AND at >= ? AND at <= ?`: SCAN taps)
  kill_test: tests/store/flat_test.go TestOpenFlat; TestTalkLandingFlat
  negative_check: seen red (2026-12-02, local amd64 go test, each on 6e0db83 with its index removed) — migration 12 without loops_open_kind: flat_test.go:321: a turn with a success read 41614.0 pages at 1000000, past 6494.0 (3247.0 at 1000, times ln 1000000 / ln 1000); without inbounds_open: flat_test.go:321: a turn with a success read 110221.0 pages at 1000000, past 6628.0 (3314.0 at 1000, times ln 1000000 / ln 1000); without taps_at: flat_test.go:387: a talk landing read 12746.0 pages at 1000000, past 790.0 (395.0 at 1000, times ln 1000000 / ln 1000); seen red again (2026-12-03, server runs 47107654526 and 47107659948 on ce72592, both architectures, and local amd64) with taps_at there and the statement comparing rtrim(at,'Z') alone, which no index serves: flat_test.go:445: a talk landing read 12746.0 pages at 1000000, past 790.0 (395.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D12: Store.Snapshot copies with VACUUM INTO under the process's umask and makes the copy 0600 only once it is whole (as at 4347602), so for the whole copy a store copy in a directory the tools user may enter (an update's run/candidate) is readable by it; or it never makes the copy 0600
  kill_test: tests/store/snapshot_test.go TestSnapshotOwnerOnly
  negative_check: seen red (2026-12-02, local amd64 go test on wf/r7-contracts 7255967, Snapshot as at 4347602: VACUUM INTO, then chmod) — snapshot_test.go:79: the snapshot was -rw-r--r-- while it was written (seen 147177 times): readable beyond the server's account before it was whole; with the chmod dropped too — snapshot_test.go:76: the snapshot is -rw-r--r--: readable beyond the server's account
  status: killed
- D15: a caller reads a turn's bytes, or anything else of the store, inside a loop over a cursor it holds open (recall's latestCopy on 73b0a92: TurnBytes for each newer holder of the lit line's rarest word): the store has one connection, so with the turn not in the cache (after a restart, or a turn the tail never read) the read waits on the connection the cursor holds and the loop never moves again (memory run 47000473030: TP-T16 on both runners still running at 65 min, where it takes 27 to 33)
  kill_test: tests/store/rows_test.go TestNoCallUnderOpenRows
  negative_check: seen red (2026-12-03, local amd64, latestCopy as at 73b0a92) — rows_test.go:54: "on the store's one connection these wait on themselves: ../../server/recall/exchange.go:154:16: a call takes ctx while the cursor of the loop at line 148 is open"; and lived: 5,000 deep-past turns and the year's first event, go test -timeout 90s: "panic: test timed out" with the loop's goroutine in database/sql.(*DB).conn under store.(*Store).rebuild, recall.(*R).latestCopy, assemble.(*Assembler).Spotlight; with the holders read off first, 40,000 deep-past turns and 120 events in 11 s
  status: killed

- D13: the decoy record has no index on its score, so the wake's line (its k-th best score) sorts every landing ever recorded
  kill_test: tests/underlay/decoy_test.go TestDecoyLineFlat
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7c-contracts, migration 15 without decoys_score, the decoy record's migration then numbered 15) — decoy_test.go:39: a landing's decoy line read 8272.0 pages at 1000000, past 1266.0 (633.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D16: a migration holds a place for another branch's (`SELECT 1`, as at 815036d's migration 14), so every store this build opens records that place as run, and the migration later put there never runs on them
  kill_test: server/store/schema_test.go TestEveryMigrationChangesTheSchema
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7d-contracts, `SELECT 1;` put back as migration 14) — schema_test.go:40: migration 14 changes no schema: a store records it as run, so a migration later put in its place never runs there
  status: killed
- D17: the doors migration lets two unrevoked doors stand, or one id be both a device and a door, so a revoked door's token still answers or a door reads as a device (AG-10)
  kill_test: server/store/doors_test.go TestOneUnrevokedDoor
  negative_check: seen red (2026-12-13, local go test in a copy of the tree, lines as at 8a99215, the partial unique index doors_unrevoked dropped) — doors_test.go:51 (:53 as merged): the store took a second unrevoked door; the other (the trigger doors_not_devices's condition set to 0) — the same line: the store took a door with a device's id; the third (devices_not_doors's condition set to 0) — the same line: the store took a device with a door's id
  status: killed
- D18: a migration deletes rows (mail, calendar, drafts, the standing table's) or edits migration 0, so a v0.1.3 store loses what it held or its sealed turns no longer rebuild (A28, G306)
  kill_test: server/store/schema_test.go TestMigrationsOnlyAdd (migrations 1 to 17 on an empty store make exactly the sqlite_master of v0.1.3's store in tests/fixtures/v013/state.tar.gz, and store.Open of that store keeps every row it held; an edit of an old migration that leaves the schema it makes as it was is outside it); tests/ops/v013_test.go TestV013StoreRebuildsAsSealed, TestV013SettledOnFirstStart; tests/acceptance A28 rows_kept, sealed_turns_rebuild, cue_lights_mail_row (tests/demons/n.store-D18.patch: the last migration ending with a DELETE of the heard rows of mail and calendar)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree, a migration appended that deletes the heard rows of mail and calendar) — schema_test.go:198: migrations 18 to 21 lost 53 of the 131048 rows v0.1.3 held; the other (a migration appended that deletes the waiting drafts of mail_send, text_send and browser_send) — schema_test.go:198: migrations 18 to 21 lost 3 of the 131048 rows v0.1.3 held; the other (migration 1 edited, turns.model DEFAULT '' made 'none') — schema_test.go:173: migrations 1 to 17 make table turns as "CREATE TABLE turns(… model TEXT NOT NULL DEFAULT 'none', …)", v0.1.3 made it as "CREATE TABLE turns(… model TEXT NOT NULL DEFAULT '', …)"; with tests/demons/n.store-D18.patch applied — v013_test.go:134: replay --verify on v0.1.3's store: 17 turns, 1 heard rows, <nil>; v0.1.3 sealed 17 and landed 54; v013_test.go:237: the cue "is Dale bringing the gravel wednesday?" lit "", not heard row 54; A28's red (rows_kept, sealed_turns_rebuild, cue_lights_mail_row) pending: demons.yml's row for the patch awaits its first CI run
  status: killed
- D19: the store refuses to open with a schema ahead of its program, so the program a failed start puts back cannot open the store the new one migrated (A28, G314)
  kill_test: tests/ops/v013_test.go TestOlderProgramOpensNewerStore (store.Open of v0.1.3's store moved one schema past this program's; tests/demons/n.store-D19.patch, run by demons.yml in tests/ops); A28's run does not reach this demon: its broken candidate exits at serve before it opens the store, and the program a failed start puts back is v0.1.3's own release
  negative_check: seen red (2026-12-14, local go test in a copy of the tree, migrate() refusing a schema_version past len(migrations), the form of tests/demons/n.store-D19.patch) — v013_test.go:177: a store at schema 21 (this program's 20) refused: the store's schema 21 is ahead of this program's 20; the patch's red in demons.yml awaits its first CI run
  status: killed
- D20: an owner message is checked against the unrevoked doors in one statement and written in another, so a door call whose bearer passed a moment before a close still writes its row and runs its exchange after the revoke
  kill_test: server/store/doors_test.go TestRevokedDoorWritesNothing
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at e3f0171, the trigger owner_messages_door_open's condition ending `AND 0`) — doors_test.go:96 (as merged): the store took a revoked door's message
  status: killed
- D21: entry_lines is filled once, by migration 20, so the lines of an entry an older program wrote after a rollback (or one a stop cut off) are never held, and no owner message can settle them
  kill_test: server/store/doors_test.go TestEntryLinesHeldWhoeverWrote
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at e3f0171, entryLines() not called at open) — doors_test.go:153 (as merged): entry lines (id: settled turn, -1 held) map[1.0:-1 1.1:-1], want map[1.0:-1 1.1:-1 2.0:-1 2.1:3]
  status: killed

## clauses
- [BINDING] origin: derived — no read before a reply scans the history: the newest fragments holding a symbol come off the (symbol, fragment) index, a label's pair off (left, right), an earlier reading of the same size off (kind, tokens, size, turn), open loops off a partial index, and the thread's fragment count off a counter the store's triggers keep (migration 10) (kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn)
- [BINDING] origin: derived — a landing reads the same few pages however much has landed before it, and a turn however many heard lines, loops and inbounds came before it: a landing's tick (its source's newest plus one, read in the statement that writes the row, so two landings of a source never share one) off heard(source, tick); whether its key's newest reading was since covered off heard(covers); a heard line's words in heard_symbols and a thread line's in fragment_symbols, each index refusing the other's lines, so the lamp's newest heard lines holding a word pass no thread line and the thread's by-word reads pass no heard line; a talk stretch's taps off taps(at); a success's open redlines off the open loops of their kind, and the loop's next inbound off the inbounds not yet taken (migration 12); a store from before migration 12 keeps every word row, the heard lines' moved to heard_symbols. Pages are counted, not timed: a descent reads a page per level and levels grow with the log of the rows, so the large store may read at most ln(large)/ln(small) times the small store's pages, and each test fails unless a walk of the large store's growing rows would carry its read past that bound (kill_test: tests/store/flat_test.go TestLandingFlat; TestLampFlat; TestThreadFlat; TestOpenFlat; TestTalkLandingFlat; tests/store/migrate_test.go TestMigration12Moves)
- [BINDING] origin: derived — S3Blobs signs every request with AWS Signature Version 4 in the header form (host, x-amz-content-sha256 and x-amz-date signed; the payload's SHA-256; the key derived from the day, the region and s3), and a server verifying it as S3 does takes it: the S3 fixture, which AWS's own suite vectors hold to AWS's signatures (n.proof) (kill_test: tests/store/s3_test.go TestBucketBlobs; tests/acceptance A18 bucket_set)
- [BINDING] origin: derived — Store.Snapshot is the one way the store is copied (n.ops's backup stage and an update's replay copy): it creates its destination empty at 0600 before VACUUM INTO writes a page into it (SQLite takes an empty file as its target and keeps its mode), so a copy is the server account's alone from its first byte wherever it lands, and it restores to a store whose every sealed turn rebuilds (MR-2) (kill_test: tests/store/snapshot_test.go TestSnapshotOwnerOnly)
- [BINDING] origin: derived — the store's one connection serves one statement at a time, so nothing under server/ reaches the store while a cursor over it is open: a loop over a cursor hands the context to no call; what its rows need is read once the cursor is closed (D15) (kill_test: tests/store/rows_test.go TestNoCallUnderOpenRows)
- [ADVISORY] origin: derived — migration 12 as run (2026-12-02, local amd64, four cores shared with four other builds, load 6–13): on a 480 MB store (1,044,530 fragments, 6,267,180 word rows, a million loops and taken inbounds, a year of mail) it took 4.3 s and moved 267,180 heard word rows to heard_symbols, leaving 6,000,000; TP-T16 passed on ef7abb8 (deep past 999,000 turns in 32m3s against 25–31 min before the store refused heard words in fragment_symbols; medians 1M / 1K largest: assemble 39.0 / 67.0 ms, index 16.8 / 80.4 ms, cover 34.9 / 53.6 ms, event 227.6 / 360.9 ms); TP-T16 passed again on d2dfcaf (migration 12 whole, code as at 6e0db83; deep past 26m55s, the machine quiet until the last minutes; medians 1M / 1K largest: assemble 43.5 / 66.4 ms, index 15.1 / 76.1 ms, cover 34.4 / 36.0 ms, event 212.9 / 377.1 ms); tests/probes/imap at 365 days landed 44,530 in 442.4 s against 1,093 s at fb14739 in the same hour, 9.9 ms a message at 365 days and 13.4 at 90; on 6e0db83 with the machine quiet (load 0.5–1), 179.5 s at 365 days and 44.4 s at 90, 4.0 ms a message at both (go-imap prefab row). heard_symbols_heard and taps_at came after the 480 MB run: the refusal is created after the move and fires on none of its rows, and taps_at builds over the taps a store holds (none in that store)
- [ADVISORY] origin: derived — pure-Go SQLite (modernc v1.63.0) wrote 1M turns + 4M uses in 26–28 s and snapshotted 232 MB with VACUUM INTO in 1.2 s on two x86 cores; rerun the probe on arm64 CI before relying on these on a Pi (prefab: modernc.org/sqlite v1.63.0)

- [BINDING] origin: derived — migration 14: the heard wake's decoy record (decoys: id, at, score), its score indexed, so a landing ranks the record off the index's end and reads its ends by id, the same few pages however many landings it holds (kill_test: tests/underlay/decoy_test.go TestDecoyLineFlat)
- [BINDING] origin: derived — a store records each migration it ran by its place in the list, so every migration changes the schema and none holds a place for one to come (a migration later put in a place a store already ran would never run there); a new migration is appended after the last (kill_test: server/store/schema_test.go TestEveryMigrationChangesTheSchema)
- [BINDING] origin: derived — the doors table is an appended migration with token_hash unique and a partial unique index holding at most one unrevoked door; devices and doors share no id (D17) (kill_test: server/store/doors_test.go TestOneUnrevokedDoor)
- [BINDING] origin: derived — no migration deletes a row or edits migration 0, and the store opens a schema ahead of its program (D18, D19) (kill_test: server/store/schema_test.go TestMigrationsOnlyAdd; tests/ops/v013_test.go TestOlderProgramOpensNewerStore)
- [BINDING] origin: derived — migration 21: the trigger owner_messages_door_open refuses, in the insert itself, an owner message whose device is a revoked door, so a call whose bearer was checked a moment before a close writes no row and runs no exchange (AG-10: revoke ends access) (D20); and the index owner_messages_turn, off which n.loop reads the owner's last exchange as the newest turn an owner message was taken at (its kill test is n.loop's; no test here times that read) (kill_test: server/store/doors_test.go TestRevokedDoorWritesNothing)
- [BINDING] origin: derived — at open, after the migrations, the store gives entry_lines the lines of every entry event from the newest one whose lines it holds onward (INSERT OR IGNORE, so lines already held keep their state), settled by the owner messages that quote them, so an entry an older program wrote on this store after a rollback, or one whose lines a stop cut off, is held until the owner settles it (TP-09) (D21) (kill_test: server/store/doors_test.go TestEntryLinesHeldWhoeverWrote)

## open gaps
- G244 — kept times differ in width; compared as text they misorder within a second
- G306 — the old store
- G314 — version skew
