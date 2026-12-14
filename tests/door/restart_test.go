package door_test

import (
	"bytes"
	"slices"
	"testing"

	"plebian/tests/fixtures/model"
)

// n.door D17, MR-1: a door open before a restart is the same door after it: its listener
// opens at start, the same token is answered, and initialize, discover and tools/list are
// byte-identical; nothing is minted afresh.
func TestDoorSurvivesRestart(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	u, tok := b.open()
	before := identity(t, u, tok)
	if got := texts(say(t, claude(t, u, tok, nil), "is the gate shut")); !slices.Equal(got, []string{"Noted."}) {
		t.Fatalf("before the restart the door answered %v", got)
	}
	var id string
	b.k.S.DB.QueryRow(`SELECT id FROM doors WHERE revoked_at IS NULL`).Scan(&id)
	b.restart()
	u = b.doorURL()
	if u == "" {
		t.Fatal("after a restart the door's listener is not open")
	}
	after := identity(t, u, tok)
	for name, want := range before {
		if !bytes.Equal(after[name], want) {
			t.Fatalf("%s after a restart:\n%s\nbefore:\n%s", name, after[name], want)
		}
	}
	if got := texts(say(t, claude(t, u, tok, nil), "is the gate open")); !slices.Equal(got, []string{"Noted."}) {
		t.Fatalf("after the restart the door answered %v", got)
	}
	var doors int
	var still string
	b.k.S.DB.QueryRow(`SELECT COUNT(*) FROM doors`).Scan(&doors)
	b.k.S.DB.QueryRow(`SELECT id FROM doors WHERE revoked_at IS NULL`).Scan(&still)
	if doors != 1 || still != id {
		t.Fatalf("after a restart: %d doors, the open one %q, want the one door %q", doors, still, id)
	}
}
