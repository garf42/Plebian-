package grammar_test

import (
	"crypto/sha256"
	"testing"

	"plebian/server/core"
	"plebian/server/store"
)

// G300, n.grammar D10: the round trip is fitted to how the owner types. A phone's
// misspelling is recorded as a near-match of the word the thread uses; the same words
// through the door are indexed exactly as written, with no near-match record.
func TestDoorTextSkipsTheRoundTrip(t *testing.T) {
	const typo = "send the confg over"
	nearMatches := func(door bool) (n int) {
		s, g := open(t)
		seal(t, s, g, sheet(core.Agent, "the config is ready"))
		device := "PHONE"
		if door {
			h := sha256.Sum256([]byte("door token"))
			var err error
			if device, err = s.OpenDoor(ctx, h[:], "PHONE", "x"); err != nil {
				t.Fatal(err)
			}
		}
		sh := sheet(core.Owner, typo)
		turn, err := s.Seal(ctx, sh, store.TurnMeta{At: "x", Shown: "[]"})
		if err != nil {
			t.Fatal(err)
		}
		// The message the loop took at this turn, its exchange still running.
		if _, err := s.DB.Exec(`INSERT INTO owner_messages(device, client_msg_id, text, sent_at, received_at, turn) VALUES(?, ?, ?, 'x', 'x', ?)`, device, store.NewID(), typo, turn); err != nil {
			t.Fatal(err)
		}
		if _, err := g.Index(ctx, turn, sh, false, core.Defaults); err != nil {
			t.Fatal(err)
		}
		s.DB.QueryRow(`SELECT COUNT(*) FROM near_matches WHERE word='confg'`).Scan(&n)
		return n
	}
	if got := nearMatches(false); got != 1 {
		t.Fatalf("the phone's misspelling: %d near-matches of confg, want 1", got)
	}
	if got := nearMatches(true); got != 0 {
		t.Fatalf("the door's words ran the round trip: %d near-matches of confg", got)
	}
}
