package loop_test

import (
	"encoding/json"
	"testing"

	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// redos are the outcomes of kind redo: how many, and the calls they settle.
func redos(k *kit.Kit) (n int, calls []string) {
	rows, err := k.S.DB.Query(`SELECT call_id, success FROM outcomes WHERE kind='redo' ORDER BY id`)
	if err != nil {
		k.T.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var ok int
		rows.Scan(&id, &ok)
		if ok != 0 {
			k.T.Fatalf("a redo settled call %s as a success", id)
		}
		n++
		calls = append(calls, id)
	}
	return n, calls
}

// budgetBad is the failures, redos and in-view re-tells the kit model's budget controller
// has counted at the start (TP-06), read from its budget row.
func budgetBad(k *kit.Kit) (bad, all int) {
	var s string
	k.S.DB.QueryRow(`SELECT state FROM budget WHERE model=?`, k.Route.Model.ID).Scan(&s)
	var st struct{ N0, K0 int }
	json.Unmarshal([]byte(s), &st)
	return st.K0, st.N0
}

func callID(k *kit.Kit, nth int) string {
	var id string
	k.S.DB.QueryRow(`SELECT call_id FROM calls ORDER BY turn, rowid LIMIT 1 OFFSET ?`, nth).Scan(&id)
	return id
}

// TP-07, TP-02 step 2, n.loop D28, D29: when the owner's message leads the agent's next
// move to run the same step again with other arguments, the first call counts as failed:
// an outcome of kind redo on that call, which the budget controller's CUSUM counts with
// the other failures (TP-06). A word-for-word repeat is no redo.
func TestRedoCountsAsFailed(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("run", `{"command":"systemctl restart nginx"}`), say("Restarted."),
		call("run", `{"command":"systemctl restart nginx2"}`), say("Restarted nginx2."),
		call("run", `{"command":"systemctl restart nginx2"}`), say("Restarted it again."),
	}, Default: &model.Reply{Text: "Glad to."}}, failsOn{name: "run", phrase: "never"})
	if err := k.L.Grant(ctx, "run systemctl", "grant-1"); err != nil {
		t.Fatal(err)
	}
	k.Say("restart the web server")
	k.Say("no, the other one, nginx2")
	n, calls := redos(k)
	if n != 1 || calls[0] != callID(k, 0) {
		t.Fatalf("the owner led the agent to rerun the step with other arguments: %d redo outcomes %v, want 1 on the first call %s", n, calls, callID(k, 0))
	}
	var standing int
	k.S.DB.QueryRow(`SELECT has_standing FROM standing WHERE step='run systemctl'`).Scan(&standing)
	if standing != 0 {
		t.Fatal("a run the owner had redone kept its step's standing (TP-03: lowered at once)")
	}
	k.Say("once more please")
	if n, calls := redos(k); n != 1 {
		t.Fatalf("a word-for-word repeat was read as a redo: %d redo outcomes %v", n, calls)
	}
	k.Say("thanks")
	if bad, all := budgetBad(k); bad != 1 || all != 4 {
		t.Fatalf("the budget controller counted %d bad of %d outcomes at the start, want the redo: 1 of 4", bad, all)
	}
}

// TP-06, TP-T7, n.loop D30: a call written in a turn overheard words opened, redone on
// the owner's word, is a correction of a line written from what was heard: the
// recognizer's miss, never counted by the budget controller.
func TestOverheardCallNotRedone(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("status", `{"x":"pump one"}`), say("Pump one is fine."),
		call("status", `{"x":"pump two"}`), say("Pump two is fine."),
	}, Default: &model.Reply{Text: "Glad to."}}, echo{name: "status", out: "fine", class: tools.Read})
	k.L.Enqueue(ctx, "landing", "rows:\nlit: question 1")
	k.Run()
	k.Say("check pump two instead")
	if n, calls := redos(k); n != 0 {
		t.Fatalf("a call written in a turn overheard words opened was redone: %d redo outcomes %v", n, calls)
	}
	k.Say("thanks")
	if bad, _ := budgetBad(k); bad != 0 {
		t.Fatalf("the budget controller counted %d bad outcomes from a correction of what was heard", bad)
	}
}

// TP-07, n.loop D31: a draft is a question only the owner's message settles; changed, it
// is a redo: the draft failed, its step's tally counts it changed, and its bytes no longer
// wait to run.
func TestChangedDraftFailed(t *testing.T) {
	s := &sends{}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("mail_send", `{"to":"bob@example.test","body":"invoice A"}`), say("Drafted."),
		call("mail_send", `{"to":"bob@example.test","body":"invoice B"}`), say("Drafted again."),
	}}, s)
	k.Say("mail bob the invoice")
	k.Say("make it invoice B")
	var first, changed int
	var state string
	k.S.DB.QueryRow(`SELECT id, state FROM drafts ORDER BY id LIMIT 1`).Scan(&first, &state)
	k.S.DB.QueryRow(`SELECT changed FROM standing WHERE step='mail_send bob@example.test'`).Scan(&changed)
	if state != "failed" || changed != 1 {
		t.Fatalf("the owner changed draft %d: it is %q, its step's tally counts %d changed", first, state, changed)
	}
	if w, _ := drafts(k); w != 1 {
		t.Fatalf("%d drafts wait, want the changed one only", w)
	}
	if n, _ := redos(k); n != 1 || len(s.sent()) != 0 {
		t.Fatalf("redo outcomes %d, sent %d", n, len(s.sent()))
	}
}

// TP-07, TP-06, TP-T7, n.loop D31: a draft written in a turn overheard words opened, which
// the owner's message leads the agent to change, is settled all the same: it failed, its
// step's tally counts it changed, and its bytes no longer wait to run; correcting what was
// written from heard words writes no outcome.
func TestOverheardDraftChanged(t *testing.T) {
	s := &sends{}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("mail_send", `{"to":"bob@example.test","body":"invoice A"}`), say("Drafted."),
		call("mail_send", `{"to":"bob@example.test","body":"invoice C"}`), say("Drafted again."),
	}}, s)
	k.L.Enqueue(ctx, "landing", "rows:\nlit: question 1")
	k.Run()
	k.Say("make it invoice C")
	var state string
	var changed int
	k.S.DB.QueryRow(`SELECT state FROM drafts ORDER BY id LIMIT 1`).Scan(&state)
	k.S.DB.QueryRow(`SELECT changed FROM standing WHERE step='mail_send bob@example.test'`).Scan(&changed)
	if n, _ := redos(k); state != "failed" || changed != 1 || n != 0 {
		t.Fatalf("the owner changed the draft a landing's turn wrote: it is %q, its step's tally counts %d changed, %d redo outcomes", state, changed, n)
	}
}
