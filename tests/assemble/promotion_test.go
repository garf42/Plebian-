package assemble_test

import (
	"encoding/json"
	"testing"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// TP-05 promotion on a store an earlier build left: that build kept the fold of its last
// promotion as the recent pool after drawing the deep shortlist from it, so the recent
// pool's turns and the deep shortlist share fragments. The next promotion ranks each
// fragment once, so the deep band renders each line once.
func TestPromotionRanksEachFragmentOnce(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "ok"}})
	model := k.Route.Model.ID
	for _, s := range []string{"the pump in the culvert needs a restart", "and the gauge reads low", "and the hoses are cracked"} {
		k.Say(s)
	}
	var deep []int64
	rows, err := k.S.DB.Query(`SELECT id FROM fragments WHERE turn BETWEEN 1 AND 3 ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		deep = append(deep, id)
	}
	rows.Close()
	// As that build left it after its seventh merge: the shortlist drawn from turns 1–3
	// at the fourth, turn 3 (that merge's fold) kept as the recent pool.
	old, _ := json.Marshal(map[string]any{"merges": 7, "recent": []int64{3}, "deep": deep})
	k.S.SetSetting(ctx, "strata", string(old))
	k.Say("and the valve sticks")
	k.L.A.Merge(ctx, model, 200000, 0, 0, false, []int64{4}, 5) // the eighth merge: a promotion
	band, _ := k.L.A.Bands(ctx)
	seen := map[string]bool{}
	for _, l := range lines(band) {
		if seen[l] {
			t.Fatalf("the deep band renders a line twice: %q\n%s", l, band)
		}
		seen[l] = true
	}
	if !seen["3 owner and the hoses are cracked"] {
		t.Fatalf("the promotion left the recent pool's line out of the deep band:\n%s", band)
	}
}
