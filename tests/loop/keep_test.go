package loop_test

import (
	"fmt"
	"testing"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// TP-08, n.loop D64: a turn whose keep call answers the owner's order reads the same pages
// however many owner messages the loop has answered before (a thousand on one store, a
// million on the other). The keep checks its words are the owner's against the messages
// the loop holds in view and the orders already kept; one that searches every message the
// owner ever wrote grows with them.
func TestKeepFlat(t *testing.T) {
	per := map[int]float64{}
	var walked float64
	for _, n := range []int{small, big} {
		k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
			{Match: `backups`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "keep", Input: []byte(`{"words":"keep the backups going every night"}`)}}}},
			{Match: `kept`, Reply: &model.Reply{Text: "Kept."}},
		}, Default: &model.Reply{Text: "Noted."}})
		answeredMessages(t, k, n)
		before := kit.Pages(t, k.S)
		k.Say("keep the backups going every night")
		per[n] = float64(kit.Pages(t, k.S) - before)
		if got := orders(t, k); len(got) != 1 || got[0] != "keep the backups going every night open=true" {
			t.Fatalf("after %d answered messages the keep left the orders %v, want the one the owner gave", n, got)
		}
		if n == big {
			walked = kit.Walk(t, k.S, "owner_messages")
		}
	}
	kit.Flat(t, "a turn whose keep answers an order", per[small], per[big], small, big, walked)
}

// TP-07: a keep points only at the owner's words: words the owner never wrote keep
// nothing; an order kept from a message the loop no longer holds in view is released by a
// keep that points at its words again.
func TestKeepPointsAtOwnersWords(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `gutters`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "keep", Input: []byte(`{"words":"clean the gutters every Sunday"}`)}}}},
		{Match: `nightly`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "keep", Input: []byte(`{"words":"keep the backups going every night","release":true}`)}}}},
	}, Default: &model.Reply{Text: "Noted."}})
	if _, err := k.S.DB.Exec(`INSERT INTO loops(kind, text, opened_turn) VALUES('order', 'keep the backups going every night', 0)`); err != nil {
		t.Fatal(err)
	}
	k.Say("the gutters look full")
	k.Say("stop doing that nightly thing")
	if got := orders(t, k); len(got) != 1 || got[0] != "keep the backups going every night open=false" {
		t.Fatalf("orders %v, want only the owner's, released", got)
	}
}

func orders(t *testing.T, k *kit.Kit) []string {
	rows, err := k.S.DB.Query(`SELECT text, closed_turn IS NULL FROM loops WHERE kind='order' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var text string
		var open bool
		rows.Scan(&text, &open)
		got = append(got, fmt.Sprintf("%s open=%v", text, open))
	}
	return got
}
