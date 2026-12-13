package store

import (
	"context"
	"crypto/sha256"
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
