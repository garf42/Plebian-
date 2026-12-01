package loop_test

import (
	"encoding/json"
	"testing"

	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// D15 (n.loop), AG-01, AG-04, AG-05: the owner handing the browser wheel back opens a turn
// holding the page as outside words; the owner's hand is not a word to go out on, so a
// read past the box is drafted, and a local change is drafted with the page in view.
func TestWheelTurn(t *testing.T) {
	note := &recorder{}
	fetch := &counted{echo: echo{name: "fetch", out: "fetched", outside: true, class: tools.Read}}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `kind="wheel"`, Reply: &model.Reply{ToolCalls: []model.ToolCall{
			{Name: "fetch", Input: json.RawMessage(`{"x":"https://shop.example/orders"}`)},
			{Name: "write_note", Input: json.RawMessage(`{"x":"signed in"}`)}}}},
	}, Default: &model.Reply{Text: "drafted"}}, note, fetch)
	if err := k.L.Enqueue(ctx, "wheel", "page: https://shop.example/account\ntitle: Your account"); err != nil {
		t.Fatal(err)
	}
	k.Run()
	if k.Turns() == 0 {
		t.Fatal("the owner handing the wheel back opened no turn")
	}
	sh, _ := k.S.Turn(ctx, 1)
	w, _ := drafts(k)
	if sh.Opener != "wheel" || fetch.n() != 0 || note.n != 0 || w != 2 {
		t.Fatalf("the wheel's turn (opener %q): fetches run %d, local changes run %d, drafts %d", sh.Opener, fetch.n(), note.n, w)
	}
}
