package loop_test

import (
	"encoding/json"
	"testing"
	"time"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

func turnsBy(k *kit.Kit, opener string) int {
	var n int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM turns WHERE opener=?`, opener).Scan(&n)
	return n
}

// D17 (n.loop), Plebian bindings (kept orders with a time): a kept order with a time
// opens a turn of its own early by the owner's usual time to answer the agent, once.
func TestTimedOrderOpensTurn(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{})
	due := k.Clock.Now().Add(3 * time.Hour).UTC().Format(time.RFC3339)
	keep, _ := json.Marshal(map[string]string{"words": "call Dale about the gravel at six", "at": due})
	k.Model.SetScript(model.Script{Steps: []*model.Step{
		{Match: "call Dale", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "keep", Input: keep}}}},
		{Match: "kept", Reply: &model.Reply{Text: "Kept."}},
		{Match: "comes due", Reply: &model.Reply{Text: "Time to call Dale about the gravel."}},
	}})
	zeroFit(t, k) // the lead is the owner's time to answer, not their gap between messages (D110)
	k.Say("call Dale about the gravel at six")
	lead := time.Minute // the cold-start usual time to answer
	k.Clock.Advance(3*time.Hour - 2*time.Minute - lead - time.Second)
	k.Run()
	if n := turnsBy(k, "order"); n != 0 {
		t.Fatalf("the order opened %d turns before its lead", n)
	}
	k.Clock.Advance(2 * time.Second)
	k.Run()
	if n := turnsBy(k, "order"); n != 1 || !said(k, "Time to call Dale about the gravel.") {
		t.Fatalf("the order coming due opened %d turns", n)
	}
	k.Clock.Advance(2 * time.Hour)
	k.Run()
	if n := turnsBy(k, "order"); n != 1 {
		t.Fatalf("the order opened %d turns", n)
	}
}
