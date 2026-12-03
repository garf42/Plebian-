package assemble_test

import (
	"testing"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// D19 (n.loop), TP-06: the loop opens each exchange under the B its own model's row
// holds, never another model's. The main model holds 32K; another model the agent used
// holds 16K. Forty long owner messages grow the openings past 16K, and nothing folds them
// back under it, since the main model's B is 32K.
func TestLoopReadsItsModelsB(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}})
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 32000), ('another-model', 16000)`, k.Route.Model.ID)
	for i := 0; i < 40; i++ {
		k.Say(long(i))
	}
	most := 0
	for _, r := range k.Requests() {
		most = max(most, count(t, k, r))
	}
	if most <= 16000 || most > 32000 {
		t.Fatalf("the largest opening counted %d tokens; under the main model's own B of 32000 forty long messages pass 16000 without a fold", most)
	}
}
