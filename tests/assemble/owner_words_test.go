package assemble_test

import (
	"fmt"
	"strings"
	"testing"

	"plebian/server/core"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// D36 (n.assemble), TP-08, TP-T4, G106: an opening whose owner's words alone pass B goes
// out with them whole, past B and within the ceiling: TP-08 cuts only readings, never the
// owner's or the agent's words, so this is the one opening B does not hold.
func TestOwnerWordsPastBGoWhole(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Read it all."}})
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 8000)`, k.Route.Model.ID)
	var words strings.Builder
	for i := 0; words.Len() < 40000; i++ {
		fmt.Fprintf(&words, "line %d of the gate log the owner pasted: north gate stalled at forty percent\n", i)
	}
	k.Say(words.String())
	reqs := k.Requests()
	last := reqs[len(reqs)-1]
	B, n := bFor(k.S, k.Route.Model.ID), count(t, k, last)
	if !strings.Contains(texts(last), words.String()) {
		t.Fatalf("the owner's %d bytes were cut to hold the opening to B %d (it counted %d tokens)", words.Len(), B, n)
	}
	if n <= B {
		t.Fatalf("the opening counted %d tokens within B %d: the owner's %d bytes did not pass it", n, B, words.Len())
	}
	if n > core.Defaults.BudgetCeiling {
		t.Fatalf("the opening counted %d tokens past the ceiling %d", n, core.Defaults.BudgetCeiling)
	}
}
