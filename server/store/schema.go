package store

import "fmt"

// migrations are forward-only and versioned; a migration never rewrites sealed bytes.
// A node adds its own tables by appending a migration to this one list (never in init
// functions: their order follows file names). A store records each migration it ran by
// its place in the list, so every migration changes the schema and none holds a place for
// one to come: a migration later put in a place a store already ran never runs there.
var migrations = []string{
	// 1: TP-03 tables and the server's own records.
	`
CREATE TABLE turns(
  id INTEGER PRIMARY KEY,          -- n: one model call
  opener TEXT NOT NULL,
  spelling BLOB NOT NULL,          -- labels, loose words and changes; never the raw bytes
  sha BLOB NOT NULL,               -- sha256 of the exact bytes, fixed at seal
  at TEXT NOT NULL,                -- wall time, addressing only
  shown TEXT NOT NULL DEFAULT '[]',-- fragment ids the spotlight showed
  heard_opened INTEGER NOT NULL DEFAULT 0,
  outside_in_view INTEGER NOT NULL DEFAULT 0,
  model TEXT NOT NULL DEFAULT '',
  request_id TEXT NOT NULL DEFAULT '',
  bands TEXT NOT NULL DEFAULT '[]'
);
CREATE TABLE fragments(
  id INTEGER PRIMARY KEY,
  turn INTEGER,                    -- sealed turn, or NULL for a heard stretch
  heard INTEGER,                   -- heard row, or NULL
  part INTEGER NOT NULL,
  start INTEGER NOT NULL,          -- byte offsets into the row's exact bytes
  stop INTEGER NOT NULL,
  tokens INTEGER NOT NULL DEFAULT 0,
  writer TEXT NOT NULL,
  heard_opened INTEGER NOT NULL DEFAULT 0,
  light REAL NOT NULL DEFAULT 1,
  parent INTEGER,
  open INTEGER NOT NULL DEFAULT 0,
  kind TEXT NOT NULL DEFAULT 'line'
);
CREATE INDEX fragments_turn ON fragments(turn);
CREATE INDEX fragments_heard ON fragments(heard);
CREATE TABLE symbols(
  id INTEGER PRIMARY KEY,
  body TEXT NOT NULL,              -- thread | heard
  expansion BLOB NOT NULL,
  left_sym INTEGER, right_sym INTEGER,
  uses INTEGER NOT NULL DEFAULT 0,
  info REAL NOT NULL DEFAULT 0,
  rec_a REAL NOT NULL DEFAULT 0,   -- record in calls: successes
  rec_b REAL NOT NULL DEFAULT 0    -- failures
);
CREATE INDEX symbols_expansion ON symbols(body, expansion);
CREATE TABLE pairs(left_sym INTEGER, right_sym INTEGER, turn INTEGER, heard INTEGER, pos INTEGER);
CREATE INDEX pairs_lr ON pairs(left_sym, right_sym);
CREATE TABLE uses(
  symbol INTEGER NOT NULL,
  turn INTEGER,                    -- thread clock
  tick INTEGER,                    -- underlay clock (one per stretch or message)
  body TEXT NOT NULL,
  d REAL NOT NULL,                 -- decay fixed at the moment of use
  change TEXT                      -- the change if a near-match
);
CREATE INDEX uses_symbol_turn ON uses(symbol, turn);
CREATE TABLE frames(id INTEGER PRIMARY KEY, left_sym INTEGER, right_sym INTEGER, filler INTEGER, n INTEGER NOT NULL DEFAULT 0);
CREATE TABLE classes(id INTEGER PRIMARY KEY, members TEXT NOT NULL);
CREATE TABLE stand_ins(word TEXT PRIMARY KEY, proposals TEXT NOT NULL, written_at TEXT NOT NULL);
CREATE TABLE outcomes(
  id INTEGER PRIMARY KEY,
  turn INTEGER NOT NULL,           -- the turn that settled it
  call_turn INTEGER, call_id TEXT, -- the call it settles
  kind TEXT NOT NULL,              -- exit | reading | owner | draft | redo
  exit_code INTEGER, error TEXT, success INTEGER NOT NULL,
  settles TEXT NOT NULL DEFAULT '[]'
);
CREATE TABLE trust(fragment INTEGER PRIMARY KEY, a REAL NOT NULL DEFAULT 0, b REAL NOT NULL DEFAULT 0);
CREATE TABLE bands(id INTEGER PRIMARY KEY, layer TEXT NOT NULL, bytes BLOB NOT NULL, sha BLOB NOT NULL, turn INTEGER NOT NULL);
CREATE TABLE heard(
  id INTEGER PRIMARY KEY,
  source TEXT NOT NULL,            -- talk | mail | text | calendar
  at TEXT NOT NULL, end_at TEXT NOT NULL,
  spelling BLOB NOT NULL, sha BLOB NOT NULL,
  blob TEXT NOT NULL DEFAULT '',   -- sha256 of the original in the blob store
  ext TEXT NOT NULL DEFAULT '',    -- source key (mailbox/uidvalidity/uid, uid/recurrence-id, conversation/message, audio sha+span)
  covers INTEGER,                  -- an earlier reading of the same thing this one covers
  tick INTEGER NOT NULL DEFAULT 0,
  landed_at TEXT NOT NULL,
  settled INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX heard_at ON heard(at);
CREATE INDEX heard_ext ON heard(source, ext);
CREATE TABLE standing(
  step TEXT PRIMARY KEY,
  drafts INTEGER NOT NULL DEFAULT 0, as_drafted INTEGER NOT NULL DEFAULT 0,
  changed INTEGER NOT NULL DEFAULT 0, turned_down INTEGER NOT NULL DEFAULT 0,
  has_standing INTEGER NOT NULL DEFAULT 0, granted_tau REAL, grant_id TEXT
);

CREATE TABLE settings(key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE devices(id TEXT PRIMARY KEY, name TEXT NOT NULL, public_key BLOB NOT NULL, token_hash BLOB NOT NULL UNIQUE, paired_at TEXT NOT NULL);
CREATE TABLE pair_codes(code_hash BLOB PRIMARY KEY, created_at TEXT NOT NULL, used_at TEXT);
CREATE TABLE nonces(device TEXT NOT NULL, nonce TEXT NOT NULL, PRIMARY KEY(device, nonce));
CREATE TABLE owner_messages(
  id INTEGER PRIMARY KEY, device TEXT NOT NULL, client_msg_id TEXT NOT NULL,
  text TEXT NOT NULL, quote TEXT NOT NULL DEFAULT '', sent_at TEXT NOT NULL, received_at TEXT NOT NULL,
  turn INTEGER, UNIQUE(device, client_msg_id)
);
CREATE TABLE events(id INTEGER PRIMARY KEY, at TEXT NOT NULL, type TEXT NOT NULL, body TEXT NOT NULL, turn INTEGER);
CREATE TABLE calls(
  turn INTEGER NOT NULL, call_id TEXT NOT NULL, tool TEXT NOT NULL, class TEXT NOT NULL,
  state TEXT NOT NULL,             -- sealed | running | done | failed | interrupted | held | drafted
  exit_code INTEGER, job TEXT, PRIMARY KEY(turn, call_id)
);
CREATE TABLE drafts(
  id INTEGER PRIMARY KEY, turn INTEGER NOT NULL, call_id TEXT NOT NULL, step TEXT NOT NULL, tool TEXT NOT NULL,
  call BLOB NOT NULL,              -- the call exactly as written
  payload BLOB NOT NULL,           -- the exact bytes that would run
  shown TEXT NOT NULL,             -- the payload decoded for reading, nothing left out
  state TEXT NOT NULL,             -- waiting | ran | failed | declined | superseded
  shown_at TEXT NOT NULL, settled_turn INTEGER
);
CREATE TABLE jobs(id TEXT PRIMARY KEY, turn INTEGER NOT NULL, call_id TEXT NOT NULL, opener TEXT NOT NULL, state TEXT NOT NULL, result BLOB, exit_code INTEGER);
CREATE TABLE taps(id INTEGER PRIMARY KEY, at TEXT NOT NULL, how TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', stretch INTEGER, title TEXT NOT NULL DEFAULT '', line TEXT NOT NULL DEFAULT '');
CREATE TABLE voices(id INTEGER PRIMARY KEY, name TEXT NOT NULL DEFAULT '', owner INTEGER NOT NULL DEFAULT 0, embedding BLOB NOT NULL, stretches INTEGER NOT NULL DEFAULT 0, named_turn INTEGER, asked INTEGER NOT NULL DEFAULT 0);
CREATE TABLE spend(model TEXT NOT NULL, day TEXT NOT NULL, tokens_in INTEGER NOT NULL DEFAULT 0, tokens_out INTEGER NOT NULL DEFAULT 0, tokens_cached INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(model, day));
CREATE TABLE budget(model TEXT PRIMARY KEY, b INTEGER NOT NULL, state TEXT NOT NULL DEFAULT '{}');
CREATE TABLE feeds(feed TEXT PRIMARY KEY, last_landing TEXT, longest_quiet_ms INTEGER NOT NULL DEFAULT 0, cursor TEXT NOT NULL DEFAULT '{}', asked_quiet INTEGER NOT NULL DEFAULT 0);
CREATE TABLE loops(
  id INTEGER PRIMARY KEY, kind TEXT NOT NULL,  -- redline | question | order
  fragment INTEGER, step TEXT NOT NULL DEFAULT '', text TEXT NOT NULL,
  opened_turn INTEGER NOT NULL, closed_turn INTEGER, due_at TEXT, call_turn INTEGER, call_id TEXT
);
CREATE TABLE inbounds(id INTEGER PRIMARY KEY, kind TEXT NOT NULL, body TEXT NOT NULL, at TEXT NOT NULL, done INTEGER NOT NULL DEFAULT 0);
`,
	// 2: speech seconds per minute, kept with the stretch when it lands (the ribbon).
	`CREATE TABLE speech(minute TEXT PRIMARY KEY, seconds REAL NOT NULL, stretch INTEGER);`,
	// 3: offline files from the Omi that have landed (an upload repeated lands once).
	`CREATE TABLE audio_files(sha TEXT PRIMARY KEY, device_ms INTEGER NOT NULL, offset_ms INTEGER NOT NULL, landed_at TEXT NOT NULL);`,
	// 4: the grammar's indexes: where each pair occurs, which symbols each fragment holds,
	// each symbol's ink per body (folded, so a lookup is flat), near-matches.
	`ALTER TABLE pairs ADD COLUMN row_sha BLOB;
CREATE INDEX turns_sha ON turns(sha);
CREATE INDEX heard_sha ON heard(sha);
CREATE TABLE fragment_symbols(fragment INTEGER NOT NULL, symbol INTEGER NOT NULL, PRIMARY KEY(fragment, symbol));
CREATE INDEX fragment_symbols_symbol ON fragment_symbols(symbol);
CREATE TABLE inks(symbol INTEGER NOT NULL, body TEXT NOT NULL, state TEXT NOT NULL, PRIMARY KEY(symbol, body));
CREATE TABLE near_matches(id INTEGER PRIMARY KEY, body TEXT NOT NULL, writer TEXT NOT NULL, word TEXT NOT NULL, symbol INTEGER NOT NULL, change TEXT NOT NULL, turn INTEGER, tick INTEGER, settled INTEGER NOT NULL DEFAULT 0);`,
	// 5: a label the sleep pass folded back in is retired (kept for its history, never spelled with).
	`ALTER TABLE symbols ADD COLUMN retired INTEGER NOT NULL DEFAULT 0;`,
	// 6: the event that showed a draft and the event that received an owner message, so
	// "an owner message after the draft was shown" is the event log's own order.
	`ALTER TABLE drafts ADD COLUMN event INTEGER;
ALTER TABLE owner_messages ADD COLUMN event INTEGER;`,
	// 7: steps the owner asked for (or a clock turn ran and the owner answered), for the
	// clock's rule of succession, and the windows the clock has opened.
	`CREATE TABLE step_runs(id INTEGER PRIMARY KEY, step TEXT NOT NULL, tool TEXT NOT NULL, at TEXT NOT NULL, opener TEXT NOT NULL, turn INTEGER NOT NULL);
CREATE INDEX step_runs_step ON step_runs(step, at);
CREATE TABLE clock_opened(step TEXT NOT NULL, day TEXT NOT NULL, at TEXT NOT NULL, PRIMARY KEY(step, day));`,
	// 8: what a sub-agent saw while running a call, each raw output a reading of that call
	// (its bytes in the blob store); and This week's brief, item by item.
	`CREATE TABLE sub_readings(turn INTEGER NOT NULL, call_id TEXT NOT NULL, seq INTEGER NOT NULL, tool TEXT NOT NULL, input TEXT NOT NULL, failed INTEGER NOT NULL, blob TEXT NOT NULL, PRIMARY KEY(turn, call_id, seq));
CREATE TABLE brief(id TEXT PRIMARY KEY, kind TEXT NOT NULL, lane TEXT NOT NULL, text TEXT NOT NULL, replay TEXT NOT NULL DEFAULT '', state TEXT NOT NULL, origin TEXT NOT NULL DEFAULT '', branch TEXT NOT NULL DEFAULT '', issue TEXT NOT NULL DEFAULT '', candidate TEXT NOT NULL DEFAULT '', commit_sha TEXT NOT NULL DEFAULT '', differ TEXT NOT NULL DEFAULT '', at TEXT NOT NULL, turn INTEGER);`,
	// 9: jobs (AG-01): when a standing step's stop window ends and the event that announced
	// it, so a job waiting out its window survives a restart; each run's raw reading length
	// in words, for TP-02 step 11's threshold.
	`ALTER TABLE jobs ADD COLUMN runs_at TEXT;
ALTER TABLE jobs ADD COLUMN event INTEGER;
ALTER TABLE calls ADD COLUMN words INTEGER;
CREATE INDEX calls_tool_words ON calls(tool, words);`,
	// 10: reads before each reply stay flat as the store grows (TP-08, TP-T16): the newest
	// fragments holding a symbol come off an index in order (no sort over every fragment
	// that ever held it), a label's pair off an index (no scan of every symbol when one
	// forms), an earlier reading of the same size off an index (no scan of every earlier
	// fragment), open loops off a partial index, and the thread's fragment count (N in
	// λ = N^r) is a counter the store keeps on every insert and delete.
	`CREATE INDEX fragment_symbols_symbol_fragment ON fragment_symbols(symbol, fragment);
DROP INDEX fragment_symbols_symbol;
CREATE INDEX symbols_pair ON symbols(left_sym, right_sym);
CREATE INDEX fragments_size ON fragments(kind, tokens, stop-start, turn);
CREATE INDEX loops_open ON loops(id) WHERE closed_turn IS NULL;
CREATE TABLE counts(key TEXT PRIMARY KEY, n INTEGER NOT NULL);
INSERT INTO counts(key, n) SELECT 'thread_fragments', COUNT(*) FROM fragments WHERE turn IS NOT NULL;
CREATE TRIGGER fragments_counted_insert AFTER INSERT ON fragments WHEN NEW.turn IS NOT NULL
  BEGIN UPDATE counts SET n=n+1 WHERE key='thread_fragments'; END;
CREATE TRIGGER fragments_counted_delete AFTER DELETE ON fragments WHEN OLD.turn IS NOT NULL
  BEGIN UPDATE counts SET n=n-1 WHERE key='thread_fragments'; END;
CREATE TRIGGER fragments_counted_update AFTER UPDATE OF turn ON fragments
  BEGIN UPDATE counts SET n=n+(NEW.turn IS NOT NULL)-(OLD.turn IS NOT NULL) WHERE key='thread_fragments'; END;`,
	// 11: the signature check finds the redline a call failed with, and what followed the
	// draft a call became, off an index (TP-07, TP-04), so neither scans every loop or
	// draft ever written (TP-T16).
	`CREATE INDEX loops_call ON loops(call_turn, call_id);
CREATE INDEX drafts_call ON drafts(turn, call_id);`,
	// 12: a landing, each by-word read of the thread or the underlay, and a turn whose call
	// succeeds read the same few pages however much has landed or been said before
	// (tests/store/flat_test.go): a landing's tick (its source's newest tick plus one)
	// comes off (source, tick), not its source's every row; whether a row already landed
	// under its key was since covered by a newer reading, off the rows that cover, not
	// every row ever landed; a heard line's words are indexed in heard_symbols, apart from
	// the thread's (each index refuses the other's lines), so the lamp's newest heard lines
	// holding a word pass no thread line and the thread's reads pass no heard line; a talk
	// stretch takes the taps made while it was heard off the taps by time, not every tap
	// ever made (a day's taps come off it too); a success's open redlines come off the open
	// loops of that kind, not every loop ever opened; and each step of the loop finds the
	// inbounds not yet taken off those alone, not every inbound ever queued.
	`CREATE INDEX heard_source_tick ON heard(source, tick);
CREATE INDEX heard_covers ON heard(covers) WHERE covers IS NOT NULL;
CREATE TABLE heard_symbols(fragment INTEGER NOT NULL, symbol INTEGER NOT NULL, PRIMARY KEY(fragment, symbol));
CREATE INDEX heard_symbols_symbol_fragment ON heard_symbols(symbol, fragment);
INSERT INTO heard_symbols(fragment, symbol) SELECT fs.fragment, fs.symbol FROM fragment_symbols fs JOIN fragments f ON f.id=fs.fragment WHERE f.heard IS NOT NULL;
DELETE FROM fragment_symbols WHERE fragment IN (SELECT id FROM fragments WHERE heard IS NOT NULL);
CREATE TRIGGER fragment_symbols_thread BEFORE INSERT ON fragment_symbols
  WHEN EXISTS (SELECT 1 FROM fragments WHERE id=NEW.fragment AND heard IS NOT NULL)
  BEGIN SELECT RAISE(ABORT, 'a heard line''s words are indexed in heard_symbols'); END;
CREATE TRIGGER heard_symbols_heard BEFORE INSERT ON heard_symbols
  WHEN NOT EXISTS (SELECT 1 FROM fragments WHERE id=NEW.fragment AND heard IS NOT NULL)
  BEGIN SELECT RAISE(ABORT, 'a thread line''s words are indexed in fragment_symbols'); END;
CREATE INDEX taps_at ON taps(at);
CREATE INDEX loops_open_kind ON loops(kind) WHERE closed_turn IS NULL;
CREATE INDEX inbounds_open ON inbounds(id) WHERE done=0;`,
	// 13: every pass of the loop reads the same few pages however many owner messages it
	// has answered or drafts it has shown (TP-08, n.loop): the owner's messages not yet
	// taken come off those alone; whether the owner answered a clock turn's run, off the
	// messages received in the day after it; whether the owner wrote in a standing step's
	// stop window, off the messages received after the event that announced it; a call's
	// waiting draft, off the drafts still waiting. The owner's usual gap between messages
	// is a settings row the sleep pass refits, not a read of every message.
	`CREATE INDEX owner_messages_untaken ON owner_messages(id) WHERE turn IS NULL;
CREATE INDEX owner_messages_received ON owner_messages(received_at);
CREATE INDEX owner_messages_event ON owner_messages(event);
CREATE INDEX drafts_waiting ON drafts(tool) WHERE state='waiting';`,
	// 14: the heard wake's decoy record (TP-07, target–decoy): each landing that scored open
	// loops records the best score of as many of the newest closed loops, when it landed;
	// the wake's line is read off the scores by rank.
	`CREATE TABLE decoys(id INTEGER PRIMARY KEY, at TEXT NOT NULL, score REAL NOT NULL);
CREATE INDEX decoys_score ON decoys(score);`,
	// 15: the signals a step has learned mean failure (TP-07 tool results): per step and
	// signal (a non-zero exit code, "exit N", or one of a reading's words), how many settled
	// readings carried it, each counted once the agent's move that read it is known (n), and
	// how many of those came before their step being redone, TP-07's redo, the one the
	// owner's next message leads the agent to (k); step '' is the signal's count across all
	// steps. Read and written by its key, so settling a reading reads two rows per signal
	// however long the history (TP-08).
	`CREATE TABLE signals(step TEXT NOT NULL, signal TEXT NOT NULL, n INTEGER NOT NULL DEFAULT 0, k INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(step, signal)) WITHOUT ROWID;`,
	// 16: what a call's reading taught its step's signals (TP-07 tool results): 0 nothing
	// (not settled, or read in a move made with heard rows in view), 1 its signals' n
	// counted it, 2 their k too, its step redone on the owner's word. k credits a reading
	// only from 1, so k counts readings n counted, each once.
	`ALTER TABLE calls ADD COLUMN taught INTEGER NOT NULL DEFAULT 0;`,
	// 17: what the redo reads by key (TP-07, TP-08): the call a held repeat was held against
	// (a held repeat ran nothing, so its redo is of that call, whenever it was sent), whether
	// a call has been charged its redo (once, whichever of the owner's messages leads to it
	// first), and a job by the call that became it, which settling a reading and crediting
	// one look up.
	`ALTER TABLE calls ADD COLUMN held_turn INTEGER;
ALTER TABLE calls ADD COLUMN held_id TEXT;
ALTER TABLE calls ADD COLUMN redone INTEGER NOT NULL DEFAULT 0;
CREATE INDEX jobs_call ON jobs(turn, call_id);`,
	// 18: the door (AG-10): Claude's way in, authorised by a paired device's signed act. A
	// door is its own table, so a door is told from a phone by where its id is, never by a
	// string: its id stands in owner_messages.device as a device's does, it has no public
	// key (it signs nothing) and its token reads nothing on the API (device() reads devices
	// alone). Only the token's SHA-256 is kept. Rows are never deleted, an id is never
	// reused, and a revoked door stays revoked; at most one door is unrevoked (the partial
	// unique index on a value every unrevoked row shares); an id is a device's or a door's,
	// never both, whichever table is written first.
	`CREATE TABLE doors(id TEXT PRIMARY KEY, token_hash BLOB NOT NULL UNIQUE, made_at TEXT NOT NULL, by_device TEXT NOT NULL, revoked_at TEXT);
CREATE UNIQUE INDEX doors_unrevoked ON doors((revoked_at IS NULL)) WHERE revoked_at IS NULL;
CREATE TRIGGER doors_kept BEFORE DELETE ON doors
  BEGIN SELECT RAISE(ABORT, 'a door is never deleted'); END;
CREATE TRIGGER doors_fixed BEFORE UPDATE OF id, token_hash, made_at, by_device ON doors
  BEGIN SELECT RAISE(ABORT, 'a door changes only by being revoked'); END;
CREATE TRIGGER doors_stay_revoked BEFORE UPDATE OF revoked_at ON doors WHEN OLD.revoked_at IS NOT NULL
  BEGIN SELECT RAISE(ABORT, 'a revoked door stays revoked'); END;
CREATE TRIGGER doors_not_devices BEFORE INSERT ON doors WHEN EXISTS (SELECT 1 FROM devices WHERE id=NEW.id)
  BEGIN SELECT RAISE(ABORT, 'a door''s id is a device''s'); END;
CREATE TRIGGER devices_not_doors BEFORE INSERT ON devices WHEN EXISTS (SELECT 1 FROM doors WHERE id=NEW.id)
  BEGIN SELECT RAISE(ABORT, 'a device''s id is a door''s'); END;
CREATE TRIGGER devices_id_fixed BEFORE UPDATE OF id ON devices
  BEGIN SELECT RAISE(ABORT, 'a device''s id never changes'); END;`,
	// 19: an owner message's exchange ends (n.loop's exchange hook, AG-10): ended is the last
	// turn of the exchange the message opened, 0 for one refused past every ceiling, NULL
	// while it is queued or running, so a door's retry of the same text finds the exchange
	// still open off the open rows alone (G295). Messages answered before this record ends
	// where they were taken: their exchanges' ends were not kept. The messages of an exchange
	// still running come off the turn that took them on their own index (it holds only rows
	// whose exchange has not ended, so no read of every message ever answered finds it
	// shorter than the table), so reading which way a sheet's words came as it is indexed
	// reads the same pages however many messages the owner has written (TP-08).
	`ALTER TABLE owner_messages ADD COLUMN ended INTEGER;
UPDATE owner_messages SET ended=turn WHERE turn IS NOT NULL;
CREATE INDEX owner_messages_open ON owner_messages(device, text) WHERE ended IS NULL;
CREATE INDEX owner_messages_taking ON owner_messages(turn) WHERE ended IS NULL;`,
	// 20: the night's entry lines (TP-09, Plebian bindings): each line held until an owner
	// message, from the phone or through the door, quotes it or retraces it as a reply
	// retraces a question (TP-07); settled_turn is the turn whose owner words settled it.
	// id is the line's id on the page: "<entry event id>.<index>"; turn is its entry
	// event's (0 for one stamped at no turn), so the lines a message can retrace, those of
	// the entries laid within a sleep pass's span of turns before it and of the newest
	// entry however old (TP-01's reach), come off the (turn) index, as does the newest
	// entry's turn: an owner message reads those alone, however many lines are held.
	`CREATE TABLE entry_lines(id TEXT PRIMARY KEY, text TEXT NOT NULL, settled_turn INTEGER, turn INTEGER NOT NULL);
CREATE INDEX entry_lines_turn ON entry_lines(turn);
INSERT INTO entry_lines(id, text, turn) SELECT e.id || '.' || j.key, json_extract(j.value, '$.text'), COALESCE(e.turn, 0) FROM events e, json_each(e.body) j
  WHERE e.type='entry' AND json_valid(e.body) AND json_type(e.body)='array' AND json_extract(j.value, '$.text') IS NOT NULL;
UPDATE entry_lines SET settled_turn=(SELECT COALESCE(MIN(o.turn), 0) FROM owner_messages o WHERE o.quote != '' AND json_extract(o.quote, '$.kind')='line' AND json_extract(o.quote, '$.id')=entry_lines.id)
  WHERE EXISTS (SELECT 1 FROM owner_messages o WHERE o.quote != '' AND json_extract(o.quote, '$.kind')='line' AND json_extract(o.quote, '$.id')=entry_lines.id);`,
	// 21: a revoked door writes nothing (AG-10: revoke ends access): an owner message whose
	// device is a revoked door is refused by the store itself, in the write that would add
	// it, so a call whose bearer was checked a moment before the close takes no row and runs
	// no exchange. The owner's last exchange is the newest turn an owner message was taken
	// at, read off its own index (TP-07: a message settles what was sent since the owner's
	// last, whichever order messages were taken in).
	`CREATE TRIGGER owner_messages_door_open BEFORE INSERT ON owner_messages
  WHEN EXISTS (SELECT 1 FROM doors WHERE id=NEW.device AND revoked_at IS NOT NULL)
  BEGIN SELECT RAISE(ABORT, 'a revoked door writes nothing'); END;
CREATE INDEX owner_messages_turn ON owner_messages(turn);`,
}

// entryLines holds every line of every night's entry in entry_lines, so each is held until
// the owner settles it (TP-09) whichever program wrote its entry: an entry an earlier program
// wrote on this store (one that writes no entry_lines, run after a rollback) or one whose
// lines a stop cut off gets its lines here, at open, as migration 20 gave the entries before
// it, each with its entry's turn and quotes that settled them included. Idempotent: lines
// already held are kept as they are.
func (s *Store) entryLines() error {
	var from int64 // the newest entry event whose lines are held; earlier ones are all held
	if err := s.DB.QueryRow(`SELECT COALESCE(MAX(CAST(substr(id, 1, instr(id, '.')-1) AS INTEGER)), 0) FROM entry_lines`).Scan(&from); err != nil {
		return err
	}
	r, err := s.DB.Exec(`INSERT OR IGNORE INTO entry_lines(id, text, turn) SELECT e.id || '.' || j.key, json_extract(j.value, '$.text'), COALESCE(e.turn, 0) FROM events e, json_each(e.body) j
  WHERE e.id >= ? AND e.type='entry' AND json_valid(e.body) AND json_type(e.body)='array' AND json_extract(j.value, '$.text') IS NOT NULL`, from)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil
	}
	_, err = s.DB.Exec(`UPDATE entry_lines SET settled_turn=(SELECT COALESCE(MIN(o.turn), 0) FROM owner_messages o WHERE o.quote != '' AND json_extract(o.quote, '$.kind')='line' AND json_extract(o.quote, '$.id')=entry_lines.id)
  WHERE settled_turn IS NULL AND CAST(substr(id, 1, instr(id, '.')-1) AS INTEGER) >= ?
  AND EXISTS (SELECT 1 FROM owner_messages o WHERE o.quote != '' AND json_extract(o.quote, '$.kind')='line' AND json_extract(o.quote, '$.id')=entry_lines.id)`, from)
	return err
}

func (s *Store) migrate() error {
	if _, err := s.DB.Exec(`CREATE TABLE IF NOT EXISTS schema_version(v INTEGER NOT NULL)`); err != nil {
		return err
	}
	var v int
	if err := s.DB.QueryRow(`SELECT COALESCE(MAX(v),0) FROM schema_version`).Scan(&v); err != nil {
		return err
	}
	for i := v; i < len(migrations); i++ {
		tx, err := s.DB.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_version(v) VALUES(?)`, i+1); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
