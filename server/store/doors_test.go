package store

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

// D17 (n.store), AG-10: the doors migration holds at most one unrevoked door, a door is
// told from a phone by its table (an id is a device's or a door's, never both), and a
// door row is never deleted, changed or un-revoked; opening a door revokes the one open.
func TestOneUnrevokedDoor(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "store.db"), DirBlobs{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	hash := func(tok string) []byte { h := sha256.Sum256([]byte(tok)); return h[:] }
	at := "2026-12-13T10:00:00Z"
	if _, err := s.DB.Exec(`INSERT INTO devices(id, name, public_key, token_hash, paired_at) VALUES('PHONE', 'phone', x'00', ?, ?)`, hash("device"), at); err != nil {
		t.Fatal(err)
	}
	first, err := s.OpenDoor(ctx, hash("one"), "PHONE", at)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.OpenDoor(ctx, hash("two"), "PHONE", at)
	if err != nil {
		t.Fatal(err)
	}
	var open int
	s.DB.QueryRow(`SELECT COUNT(*) FROM doors WHERE revoked_at IS NULL`).Scan(&open)
	if _, ok := s.DoorByToken(ctx, hash("one")); ok || open != 1 {
		t.Fatalf("after a second open, %d doors unrevoked and the first token still reads a door", open)
	}
	if id, ok := s.DoorByToken(ctx, hash("two")); !ok || id != second || id == first {
		t.Fatalf("the second token reads door %q (%v), want %q", id, ok, second)
	}
	// The store itself refuses what the functions never write.
	for what, q := range map[string]string{
		"a second unrevoked door":     `INSERT INTO doors(id, token_hash, made_at, by_device) VALUES('X2', x'02', '` + at + `', 'PHONE')`,
		"a door with a device's id":   `INSERT INTO doors(id, token_hash, made_at, by_device, revoked_at) VALUES('PHONE', x'03', '` + at + `', 'PHONE', '` + at + `')`,
		"a device with a door's id":   `INSERT INTO devices(id, name, public_key, token_hash, paired_at) VALUES('` + second + `', 'p', x'00', x'04', '` + at + `')`,
		"a door deleted":              `DELETE FROM doors WHERE id='` + first + `'`,
		"a revoked door opened again": `UPDATE doors SET revoked_at=NULL WHERE id='` + first + `'`,
		"a door's token changed":      `UPDATE doors SET token_hash=x'05' WHERE id='` + second + `'`,
	} {
		if _, err := s.DB.Exec(q); err == nil {
			t.Errorf("the store took %s", what)
		}
	}
	if !s.IsDoor(ctx, first) || s.IsDoor(ctx, "PHONE") {
		t.Fatalf("IsDoor: door %v, phone %v", s.IsDoor(ctx, first), s.IsDoor(ctx, "PHONE"))
	}
	if err := s.CloseDoor(ctx, at); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.UnrevokedDoor(ctx); ok {
		t.Fatal("a door is open after close")
	}
	if _, ok := s.DoorByToken(ctx, hash("two")); ok {
		t.Fatal("a closed door's token still reads a door")
	}
}

// n.door "revoke ends access", AG-10: a revoked door writes nothing: the store refuses an
// owner message whose device is a revoked door in the write that would add it, so a call
// whose bearer was checked just before the close takes no row and opens no exchange; an
// open door's message and a phone's are taken as before.
func TestRevokedDoorWritesNothing(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "store.db"), DirBlobs{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	at := "2026-12-13T10:00:00Z"
	if _, err := s.DB.Exec(`INSERT INTO devices(id, name, public_key, token_hash, paired_at) VALUES('PHONE', 'phone', x'00', x'01', ?)`, at); err != nil {
		t.Fatal(err)
	}
	d, err := s.OpenDoor(ctx, []byte("hash"), "PHONE", at)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.OwnerMessage(ctx, d, "C1", "while open", "", nil, at, at); err != nil {
		t.Fatalf("an open door's message: %v", err)
	}
	if err := s.CloseDoor(ctx, at); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.OwnerMessage(ctx, d, "C2", "after the close", "", nil, at, at); err == nil {
		t.Fatal("the store took a revoked door's message")
	}
	if _, _, err := s.OwnerMessage(ctx, "PHONE", "C3", "from the phone", "", nil, at, at); err != nil {
		t.Fatalf("a phone's message: %v", err)
	}
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM owner_messages`).Scan(&n)
	if n != 2 {
		t.Fatalf("%d owner messages, want the open door's and the phone's", n)
	}
}

// TP-09, n.store: every line of every night's entry is held whichever program wrote the
// entry: an entry written with no entry_lines (by v0.1.3 run on this store after a rollback,
// or cut off by a stop) has its lines held at the next open, a line a quote already settled
// is settled at that quote's turn, and opening again changes nothing.
func TestEntryLinesHeldWhoeverWrote(t *testing.T) {
	ctx := context.Background()
	path, blobs := filepath.Join(t.TempDir(), "store.db"), DirBlobs{Dir: t.TempDir()}
	s, err := Open(path, blobs)
	if err != nil {
		t.Fatal(err)
	}
	at := "2026-12-13T10:00:00Z"
	lines := []map[string]string{{"text": "the culvert held"}, {"text": "pump two restarted"}}
	first, _ := s.Emit(ctx, at, "entry", lines, 1)
	for i := range lines {
		s.DB.Exec(`INSERT INTO entry_lines(id, text) VALUES(?, ?)`, fmt.Sprintf("%d.%d", first, i), lines[i]["text"])
	}
	// What an older program writes: the entry event alone, and an owner message quoting a line.
	second, _ := s.Emit(ctx, at, "entry", []map[string]string{{"text": "the gate was left open"}, {"text": "the hens are in"}}, 2)
	s.DB.Exec(`INSERT INTO devices(id, name, public_key, token_hash, paired_at) VALUES('PHONE', 'phone', x'00', x'01', ?)`, at)
	quote := fmt.Sprintf(`{"kind":"line","id":"%d.1"}`, second)
	if _, err := s.DB.Exec(`INSERT INTO owner_messages(device, client_msg_id, text, quote, sent_at, received_at, turn) VALUES('PHONE', 'C1', 'yes', ?, ?, ?, 3)`, quote, at, at); err != nil {
		t.Fatal(err)
	}
	s.Close()
	held := func() map[string]int64 {
		s, err := Open(path, blobs)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		out := map[string]int64{}
		rs, _ := s.DB.Query(`SELECT id, COALESCE(settled_turn, -1) FROM entry_lines`)
		defer rs.Close()
		for rs.Next() {
			var id string
			var st int64
			rs.Scan(&id, &st)
			out[id] = st
		}
		return out
	}
	want := map[string]int64{fmt.Sprintf("%d.0", first): -1, fmt.Sprintf("%d.1", first): -1, fmt.Sprintf("%d.0", second): -1, fmt.Sprintf("%d.1", second): 3}
	for range 2 {
		if got := held(); !maps.Equal(got, want) {
			t.Fatalf("entry lines (id: settled turn, -1 held) %v, want %v", got, want)
		}
	}
}

// TP-09, TP-01, n.store: every held line carries its entry's turn, which bounds the owner
// messages that can retrace it, whoever wrote it: migration 20's backfill of the entries
// before it (an entry stamped at no turn takes 0, before every turn), and the lines given
// at open to an entry an older program wrote after a rollback.
func TestEntryLinesCarryTheirTurn(t *testing.T) {
	ctx := context.Background()
	path, blobs := filepath.Join(t.TempDir(), "store.db"), DirBlobs{Dir: t.TempDir()}
	s, err := Open(path, blobs)
	if err != nil {
		t.Fatal(err)
	}
	at := "2026-12-13T10:00:00Z"
	want := map[string]int64{}
	for _, e := range []struct {
		turn int64
		text string
	}{{3, "the culvert held"}, {7, "pump two restarted"}, {0, "the hens are in"}} {
		id, _ := s.Emit(ctx, at, "entry", []map[string]string{{"text": e.text}}, e.turn)
		want[fmt.Sprintf("%d.0", id)] = e.turn
	}
	// The store as migration 19 left it, the entries in its events: migration 20 backfills.
	for _, q := range []string{`DROP TRIGGER owner_messages_door_open`, `DROP INDEX owner_messages_turn`, `DROP TABLE entry_lines`, `DELETE FROM schema_version WHERE v >= 20`} {
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	s.Close()
	turns := func() map[string]int64 {
		s, err := Open(path, blobs)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		out := map[string]int64{}
		rs, _ := s.DB.Query(`SELECT id, COALESCE(turn, -1) FROM entry_lines`)
		defer rs.Close()
		for rs.Next() {
			var id string
			var turn int64
			rs.Scan(&id, &turn)
			out[id] = turn
		}
		return out
	}
	if got := turns(); !maps.Equal(got, want) {
		t.Fatalf("after migration 20 the entry lines (id: turn, -1 none) %v, want %v", got, want)
	}
	// What an older program writes after a rollback: the entry event alone.
	s, err = Open(path, blobs)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := s.Emit(ctx, at, "entry", []map[string]string{{"text": "the gate was left open"}, {"text": "the north field is cut"}}, 9)
	want[fmt.Sprintf("%d.0", id)], want[fmt.Sprintf("%d.1", id)] = 9, 9
	s.Close()
	if got := turns(); !maps.Equal(got, want) {
		t.Fatalf("after an older program's entry the entry lines (id: turn, -1 none) %v, want %v", got, want)
	}
}

// n.store: a line is settled by an owner message taken at a turn; one quoted only by a
// message still queued stays held, both when migration 20 backfills and when the open lays
// the lines an older program's entry left.
func TestEntryLinesQueuedQuoteHolds(t *testing.T) {
	ctx := context.Background()
	path, blobs := filepath.Join(t.TempDir(), "store.db"), DirBlobs{Dir: t.TempDir()}
	s, err := Open(path, blobs)
	if err != nil {
		t.Fatal(err)
	}
	at := "2026-12-13T10:00:00Z"
	s.DB.Exec(`INSERT INTO devices(id, name, public_key, token_hash, paired_at) VALUES('PHONE', 'phone', x'00', x'01', ?)`, at)
	quote := func(id int64, line int, msg string, turn any) string {
		q := fmt.Sprintf(`{"kind":"line","id":"%d.%d"}`, id, line)
		if _, err := s.DB.Exec(`INSERT INTO owner_messages(device, client_msg_id, text, quote, sent_at, received_at, turn) VALUES('PHONE', ?, 'yes', ?, ?, ?, ?)`, msg, q, at, at, turn); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%d.%d", id, line)
	}
	lines := []map[string]string{{"text": "the culvert held"}, {"text": "pump two restarted"}, {"text": "the north gate was shut"}}
	first, _ := s.Emit(ctx, at, "entry", lines, 1)
	// A message kept at turn 0 (refused past the ceiling) was taken by no turn: it settles nothing.
	want := map[string]int64{quote(first, 0, "C1", nil): -1, quote(first, 1, "C2", 4): 4, quote(first, 2, "C5", 0): -1}
	// The store as migration 19 left it, the entries in its events: migration 20 backfills.
	for _, q := range []string{`DROP TRIGGER owner_messages_door_open`, `DROP INDEX owner_messages_turn`, `DROP TABLE entry_lines`, `DELETE FROM schema_version WHERE v >= 20`} {
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	s.Close()
	settled := func() map[string]int64 {
		s, err := Open(path, blobs)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		out := map[string]int64{}
		rs, _ := s.DB.Query(`SELECT id, COALESCE(settled_turn, -1) FROM entry_lines`)
		defer rs.Close()
		for rs.Next() {
			var id string
			var turn int64
			rs.Scan(&id, &turn)
			out[id] = turn
		}
		return out
	}
	if got := settled(); !maps.Equal(got, want) {
		t.Fatalf("after migration 20 the entry lines (id: settled turn, -1 held) %v, want %v", got, want)
	}
	// What an older program writes after a rollback: the entry event alone, then the quotes.
	if s, err = Open(path, blobs); err != nil {
		t.Fatal(err)
	}
	second, _ := s.Emit(ctx, at, "entry", lines, 6)
	want[quote(second, 0, "C3", nil)], want[quote(second, 1, "C4", 8)], want[quote(second, 2, "C6", 0)] = -1, 8, -1
	s.DB.Exec(`DELETE FROM entry_lines WHERE id LIKE ?`, fmt.Sprintf("%d.%%", second))
	s.Close()
	if got := settled(); !maps.Equal(got, want) {
		t.Fatalf("after an older program's entry the entry lines (id: settled turn, -1 held) %v, want %v", got, want)
	}
}

// n.store: the store's file is the path it was given, whatever the path holds. SQLite reads
// the name as a URI, where '#' starts a fragment, '?' the query and '%' an escape: a root
// under such a directory must not open another file or lose its pragmas.
func TestOpenAtAPathWithURIMarks(t *testing.T) {
	for _, name := range []string{"a#b", "a?b", "a%41b", "no_tailnet#01"} {
		dir := filepath.Join(t.TempDir(), name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "store.db")
		s, err := Open(path, DirBlobs{Dir: t.TempDir()})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var mode string
		var fk int
		s.DB.QueryRow(`PRAGMA journal_mode`).Scan(&mode)
		s.DB.QueryRow(`PRAGMA foreign_keys`).Scan(&fk)
		s.Close()
		st, err := os.Stat(path)
		if err != nil || st.Size() == 0 || mode != "wal" || fk != 1 {
			t.Errorf("%s: the store at %s holds %v bytes (%v), journal_mode %q, foreign_keys %d; want the schema in that file, wal and 1", name, path, st.Size(), err, mode, fk)
		}
		if es, _ := os.ReadDir(filepath.Dir(dir)); len(es) != 1 {
			t.Errorf("%s: the store's directory has %d neighbours, want itself alone: %v", name, len(es), es)
		}
	}
}
