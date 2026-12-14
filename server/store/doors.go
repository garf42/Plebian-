package store

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"strings"
)

// The door (AG-10): Claude's way in. A door is a row of doors, never of devices, so
// nothing a door holds reads the API or signs an act; its id stands in
// owner_messages.device as a paired phone's does (migration 18).

// NewID is an id as a paired device's is made: 10 random bytes, base32 (the API's pairing
// makes device ids the same way, so a door's id is a device's in form, told apart only by
// its table).
func NewID() string {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return strings.TrimRight(base32.StdEncoding.EncodeToString(b), "=")
}

// OpenDoor revokes the unrevoked door, if any, and makes a new one for the token whose
// SHA-256 is tokenHash, by the paired device that signed the act, in one transaction: at
// most one door is ever unrevoked (the store refuses a second). It returns the new door's
// id.
func (s *Store) OpenDoor(ctx context.Context, tokenHash []byte, byDevice, at string) (string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE doors SET revoked_at=? WHERE revoked_at IS NULL`, at); err != nil {
		return "", err
	}
	id := NewID()
	if _, err := tx.ExecContext(ctx, `INSERT INTO doors(id, token_hash, made_at, by_device) VALUES(?,?,?,?)`, id, tokenHash, at, byDevice); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	s.revoke()
	return id, nil
}

// CloseDoor revokes the unrevoked door; with none open it changes nothing.
func (s *Store) CloseDoor(ctx context.Context, at string) error {
	if _, err := s.DB.ExecContext(ctx, `UPDATE doors SET revoked_at=? WHERE revoked_at IS NULL`, at); err != nil {
		return err
	}
	s.revoke()
	return nil
}

// OnRevoke has f called after every write that revokes a door, whoever makes it (OpenDoor,
// CloseDoor), once that write is committed and before the write's call returns: what a
// revoked door was let do ends before the revoking call returns (n.door's connections,
// Door.Serve).
// shortcut: a call is never taken back (one Door to a store in a server process), have
// OnRevoke return its removal when a store outlives the doors built on it.
func (s *Store) OnRevoke(f func()) {
	s.revokeMu.Lock()
	defer s.revokeMu.Unlock()
	s.revoked = append(s.revoked, f)
}

func (s *Store) revoke() {
	s.revokeMu.Lock()
	fs := s.revoked
	s.revokeMu.Unlock()
	for _, f := range fs {
		f()
	}
}

// DoorByToken is the unrevoked door whose token's SHA-256 is tokenHash. It reads the
// store on every call, so a door revoked a moment ago is no door now.
func (s *Store) DoorByToken(ctx context.Context, tokenHash []byte) (string, bool) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM doors WHERE token_hash=? AND revoked_at IS NULL`, tokenHash).Scan(&id)
	return id, err == nil
}

// UnrevokedDoor is the door that is open, if one is.
func (s *Store) UnrevokedDoor(ctx context.Context) (string, bool) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM doors WHERE revoked_at IS NULL`).Scan(&id)
	return id, err == nil
}

// IsDoor reports whether id is a door's (revoked or not): its table says so.
func (s *Store) IsDoor(ctx context.Context, id string) bool {
	var one int
	return s.DB.QueryRowContext(ctx, `SELECT 1 FROM doors WHERE id=?`, id).Scan(&one) == nil
}

// DoorTurn reports whether the owner's words in turn n, sealed by an exchange still
// running (as the index reads a sheet the moment it is sealed), came through a door: a
// door message opens its exchange alone, so the owner messages a turn took are all a
// door's or all a phone's.
func (s *Store) DoorTurn(ctx context.Context, n int64) bool {
	var one int
	return s.DB.QueryRowContext(ctx, `SELECT 1 FROM owner_messages o JOIN doors d ON d.id = o.device WHERE o.turn=? AND o.ended IS NULL LIMIT 1`, n).Scan(&one) == nil
}

// OwnerMessage receives one owner message, from a paired phone or a door, as the one way
// either is written: the row, then (when it is new) its message event, which carries
// "via": "door" when its device is a door's (told by the doors table), and the event's id
// on the row. A message whose (device, client_msg_id) is already held is that row, not
// a second one (fresh is false). quote is the quote as stored ("" for none) and shown as
// the event carries it (nil for none).
func (s *Store) OwnerMessage(ctx context.Context, device, clientMsgID, text, quote string, shown any, sentAt, receivedAt string) (id int64, fresh bool, err error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO owner_messages(device, client_msg_id, text, quote, sent_at, received_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(device, client_msg_id) DO NOTHING`, device, clientMsgID, text, quote, sentAt, receivedAt)
	if err != nil {
		return 0, false, err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM owner_messages WHERE device=? AND client_msg_id=?`, device, clientMsgID).Scan(&id); err != nil {
		return 0, false, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return id, false, nil
	}
	body := map[string]any{"from": "owner", "text": text, "client_msg_id": clientMsgID, "notify": false}
	if shown != nil {
		body["quote"] = shown // the message carries what it answered, as the owner saw it
	}
	if s.IsDoor(ctx, device) {
		body["via"] = "door"
	}
	ev, err := s.Emit(ctx, receivedAt, "message", body, 0)
	if err != nil {
		return id, true, err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE owner_messages SET event=? WHERE id=?`, ev, id)
	return id, true, err
}
