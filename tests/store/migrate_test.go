package store_test

import (
	"strings"
	"testing"
	"time"

	"plebian/server/core"
	"plebian/server/store"
	"plebian/server/underlay"
)

// words is every (fragment, symbol) row of a word index.
func words(t *testing.T, s *store.Store, index string) map[[2]int64]bool {
	t.Helper()
	rows, err := s.DB.Query(`SELECT fragment, symbol FROM ` + index)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[[2]int64]bool{}
	for rows.Next() {
		var k [2]int64
		rows.Scan(&k[0], &k[1])
		out[k] = true
	}
	return out
}

// D10: an owner's store from before migration 12 keeps every word on upgrade: the heard
// lines' words move to heard_symbols, the thread's stay in fragment_symbols, and each
// index then refuses the other's lines. The store is the one version 11 left: thread
// lines sealed and indexed by the grammar, heard lines landed by the underlay (sharing
// words with the thread), every word row in fragment_symbols, none of migration 12's
// tables, triggers or indexes.
func TestMigration12Moves(t *testing.T) {
	dir := t.TempDir()
	s, g := open(t, dir)
	for _, text := range []string{"ask Marisol whether the hydraulic coupler shipped", "the gravel comes Wednesday"} {
		sh := core.Sheet{Opener: core.ByOwner, Parts: []core.Part{{Kind: core.PartOwner, Writer: core.Owner, At: "x", Text: []byte(text)}}}
		n, err := s.Seal(ctx, sh, store.TurnMeta{At: "x", Shown: "[]"})
		if err != nil {
			t.Fatal(err)
		}
		g.Index(ctx, n, sh, false, core.Defaults)
	}
	u := &underlay.U{S: s, G: g, P: core.Defaults}
	at := time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC).Format(time.RFC3339)
	for _, lines := range [][]string{{"Can I bring the gravel Wednesday?", "Marisol said the coupler shipped"}, {"fifteen yards should do it"}} {
		r := underlay.Row{Source: "talk"}
		for _, l := range lines {
			r.Lines = append(r.Lines, underlay.Line{Speaker: "voice 1", At: at, Text: l})
		}
		id, err := s.AddHeard(ctx, store.HeardRow{Source: "talk", At: at, End: at, Bytes: r.Bytes(), Landed: at})
		if err != nil {
			t.Fatal(err)
		}
		if err := u.Land(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	heard, thread := words(t, s, "heard_symbols"), words(t, s, "fragment_symbols")
	gravel, _ := g.Terminal("gravel")
	holds := func(index map[[2]int64]bool) bool {
		for k := range index {
			if k[1] == gravel {
				return true
			}
		}
		return false
	}
	if len(heard) == 0 || len(thread) == 0 || !holds(heard) || !holds(thread) {
		t.Fatalf("%d heard word rows, %d thread word rows, gravel in both: %v", len(heard), len(thread), holds(heard) && holds(thread))
	}
	var latest int
	s.DB.QueryRow(`SELECT MAX(v) FROM schema_version`).Scan(&latest)
	for _, q := range []string{
		// Migration 21's trigger and index, 20's table, 19's indexes and column, 18's table and
		// triggers, 17's index and columns, 16's column, 15's and 14's tables and 13's indexes, so
		// the store is the one version 11 left, with a call and a job in it.
		`DROP TRIGGER owner_messages_door_open`, `DROP INDEX owner_messages_turn`, `DROP TABLE entry_lines`, `DROP INDEX owner_messages_taking`, `DROP INDEX owner_messages_open`, `ALTER TABLE owner_messages DROP COLUMN ended`,
		`DROP TRIGGER devices_id_fixed`, `DROP TRIGGER devices_not_doors`, `DROP TABLE doors`,
		`DROP INDEX IF EXISTS jobs_call`, `ALTER TABLE calls DROP COLUMN redone`, `ALTER TABLE calls DROP COLUMN held_id`, `ALTER TABLE calls DROP COLUMN held_turn`,
		`ALTER TABLE calls DROP COLUMN taught`, `DROP TABLE signals`, `DROP TABLE decoys`,
		`INSERT INTO calls(turn, call_id, tool, class, state) VALUES(900, 'old', 'run', 'read', 'failed')`,
		`INSERT INTO jobs(id, turn, call_id, opener, state) VALUES('old', 900, 'old', 'owner', 'done')`,
		`DROP INDEX owner_messages_untaken`, `DROP INDEX owner_messages_received`, `DROP INDEX owner_messages_event`, `DROP INDEX drafts_waiting`,
		`DROP TRIGGER fragment_symbols_thread`,
		`INSERT INTO fragment_symbols(fragment, symbol) SELECT fragment, symbol FROM heard_symbols`,
		`DROP TABLE heard_symbols`,
		`DROP INDEX heard_source_tick`, `DROP INDEX heard_covers`, `DROP INDEX taps_at`, `DROP INDEX loops_open_kind`, `DROP INDEX inbounds_open`,
		`DELETE FROM schema_version WHERE v >= 12`,
	} {
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	s.Close()

	s, _ = open(t, dir)
	defer s.Close()
	var v int
	s.DB.QueryRow(`SELECT MAX(v) FROM schema_version`).Scan(&v)
	movedHeard, keptThread := words(t, s, "heard_symbols"), words(t, s, "fragment_symbols")
	same := func(a, b map[[2]int64]bool) bool {
		if len(a) != len(b) {
			return false
		}
		for k := range a {
			if !b[k] {
				return false
			}
		}
		return true
	}
	if v != latest || !same(movedHeard, heard) || !same(keptThread, thread) {
		t.Errorf("upgraded to version %d: heard_symbols %d rows (%d before, same: %v), fragment_symbols %d rows (%d before, same: %v)",
			v, len(movedHeard), len(heard), same(movedHeard, heard), len(keptThread), len(thread), same(keptThread, thread))
	}
	// A call an older version wrote taught nothing and was held against nothing; its job is
	// found by the call, off the index.
	var taught, redone, plan string
	var heldTurn any
	s.DB.QueryRow(`SELECT taught, redone, held_turn FROM calls WHERE turn=900 AND call_id='old'`).Scan(&taught, &redone, &heldTurn)
	s.DB.QueryRow(`EXPLAIN QUERY PLAN SELECT id FROM jobs WHERE turn=900 AND call_id='old'`).Scan(new(int), new(int), new(int), &plan)
	if taught != "0" || redone != "0" || heldTurn != nil || !strings.Contains(plan, "jobs_call") {
		t.Errorf("an older version's call upgraded: taught %q, redone %q, held against turn %v; its job is found by %q: want 0, 0, none, and the index jobs_call", taught, redone, heldTurn, plan)
	}
	var heardFrag, threadFrag int64
	s.DB.QueryRow(`SELECT MIN(id) FROM fragments WHERE heard IS NOT NULL`).Scan(&heardFrag)
	s.DB.QueryRow(`SELECT MIN(id) FROM fragments WHERE heard IS NULL`).Scan(&threadFrag)
	_, toThread := s.DB.Exec(`INSERT OR IGNORE INTO fragment_symbols(fragment, symbol) VALUES(?,?)`, heardFrag, gravel)
	_, toHeard := s.DB.Exec(`INSERT OR IGNORE INTO heard_symbols(fragment, symbol) VALUES(?,?)`, threadFrag, gravel)
	if toThread == nil || toHeard == nil {
		t.Errorf("after the upgrade a heard word written to fragment_symbols: %v; a thread word written to heard_symbols: %v", toThread, toHeard)
	}
}
