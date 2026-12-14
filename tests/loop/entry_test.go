package loop_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"plebian/server/core"
	"plebian/server/store"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// turnsTo seals one sheet as turn `to`, so the loop's next turn is to+1: the store's turns
// run that far, as an owner's do after so many exchanges, without sealing each.
func turnsTo(t *testing.T, k *kit.Kit, to int64) {
	t.Helper()
	sh := core.Sheet{Opener: core.ByClock, Parts: []core.Part{{Kind: core.PartAgent, Writer: core.Agent, At: k.Clock.Now().UTC().Format(time.RFC3339), Text: []byte("Nothing new.")}}}
	n, err := k.S.Seal(ctx, sh, store.TurnMeta{At: k.Clock.Now().UTC().Format(time.RFC3339Nano), Shown: "[]"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.S.DB.Exec(`UPDATE turns SET id=? WHERE id=?`, to, n); err != nil {
		t.Fatal(err)
	}
}

// entryStep has the agent write one line in the night's entry when the owner asks for the
// one named, and say so once the entry tool has answered.
func entryStep(name, line string) []*model.Step {
	in, _ := json.Marshal(map[string]any{"lines": []map[string]string{{"text": line}}})
	return []*model.Step{
		{Match: "write entry " + name, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "entry", Input: in}}}},
		{Match: `lines on the page`, Reply: &model.Reply{Text: "Written."}},
	}
}

// entryLine is the id and turn of the held line holding text, checked against its entry
// event's turn: the entry tool writes each line at the turn its entry was laid.
func entryLine(t *testing.T, k *kit.Kit, text string) (string, int64) {
	t.Helper()
	var id string
	var turn, entryTurn int64
	if err := k.S.DB.QueryRow(`SELECT l.id, COALESCE(l.turn, -1), e.turn FROM entry_lines l JOIN events e ON e.id=CAST(substr(l.id, 1, instr(l.id, '.')-1) AS INTEGER) WHERE l.text=?`, text).Scan(&id, &turn, &entryTurn); err != nil {
		t.Fatalf("the line %q: %v", text, err)
	}
	if turn != entryTurn {
		t.Fatalf("the line %q was written at turn %d (-1 none), its entry at turn %d", text, turn, entryTurn)
	}
	return id, turn
}

// lineHeld is whether the line id is still held.
func lineHeld(k *kit.Kit, id string) bool {
	var held bool
	k.S.DB.QueryRow(`SELECT settled_turn IS NULL FROM entry_lines WHERE id=?`, id).Scan(&held)
	return held
}

// TP-09, TP-01, n.loop: an owner message retraces only the held lines its sheet can cover:
// those of the entries laid fewer than SleepTurns turns before it and those of the newest
// entry however old. A line of an older entry outside that span is settled by a quote, never
// by retracing it.
func TestHeldLineReach(t *testing.T) {
	const (
		old    = "Dale quoted twelve inch culvert pipe for the north ditch"
		newest = "Marisol wants the hydraulic coupler shipped Friday"
		inSpan = "the spare pump impeller came back from the machine shop"
		last   = "the west gate hinge needs a new pin before the frost"
	)
	var steps []*model.Step
	for _, e := range [][2]string{{"one", old}, {"two", newest}, {"three", inSpan}, {"four", last}} {
		steps = append(steps, entryStep(e[0], e[1])...)
	}
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "Noted."}})
	span := int64(core.Defaults.SleepTurns)

	k.Say("write entry one")
	oldID, _ := entryLine(t, k, old)
	turnsTo(t, k, 2*span)
	k.Say("write entry two")
	newestID, newestTurn := entryLine(t, k, newest)
	turnsTo(t, k, newestTurn+span) // the next message is more than a span after both entries

	k.Say(old + ", go with it")
	if !lineHeld(k, oldID) {
		t.Fatalf("a message retraced a line of an entry laid more than %d turns before it, not the newest: settled, want it held", span)
	}
	k.Say(newest + ", go with it")
	if lineHeld(k, newestID) {
		t.Fatalf("a message retracing the newest entry's line, laid more than %d turns before it: held, want it settled", span)
	}
	// A quote settles the old line whatever its age.
	now := k.Clock.Now().UTC().Format(time.RFC3339Nano)
	quote := fmt.Sprintf(`{"kind":"line","id":%q}`, oldID)
	if _, err := k.S.DB.Exec(`INSERT INTO owner_messages(device, client_msg_id, text, quote, sent_at, received_at) VALUES('kit', 'quote-old', 'yes', ?, ?, ?)`, quote, now, now); err != nil {
		t.Fatal(err)
	}
	k.L.Wake()
	k.Clock.Advance(2 * time.Minute)
	k.Run()
	if lineHeld(k, oldID) {
		t.Fatal("a message quoting the old line: held, want it settled")
	}

	// Two entries a turn apart: a message retraces the older one's line, inside the span.
	k.Say("write entry three")
	inSpanID, _ := entryLine(t, k, inSpan)
	k.Say("write entry four")
	lastID, _ := entryLine(t, k, last)
	k.Say(inSpan + ", good")
	if lineHeld(k, inSpanID) || !lineHeld(k, lastID) {
		t.Fatalf("a message retracing a line of the entry before the newest, inside the span: held %v (the newest's line held %v), want it settled and the newest's held", lineHeld(k, inSpanID), lineHeld(k, lastID))
	}
}

// TP-08, TP-T16, n.loop: settling held lines reads the same pages however many lines are
// held outside the reach of the owner's message (a thousand on one store, a million on the
// other, one to an entry, laid more than a span before the newest entry): the message reads
// the lines its sheet can cover off the (turn) index, never every line still held.
func TestHeldLinesSettleFlat(t *testing.T) {
	const line = "the north culvert grate was cleared of willow branches"
	per := map[int]float64{}
	var walked float64
	span := int64(core.Defaults.SleepTurns)
	for _, n := range []int{small, big} {
		k := kit.New(t, "anthropic", model.Script{Steps: entryStep("one", line), Default: &model.Reply{Text: "Noted."}})
		if _, err := k.S.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO entry_lines(id, text, turn) SELECT printf('%d.0', 1000000000+x), printf('the hens were in by dusk, night %d', x), x FROM i`, n); err != nil {
			t.Fatal(err)
		}
		turnsTo(t, k, int64(n)+span)
		k.Say("write entry one")
		id, _ := entryLine(t, k, line)
		before := kit.Pages(t, k.S)
		k.Say(line + ", good")
		per[n] = float64(kit.Pages(t, k.S) - before)
		var held int
		k.S.DB.QueryRow(`SELECT COUNT(*) FROM entry_lines WHERE settled_turn IS NULL`).Scan(&held)
		if lineHeld(k, id) || held != n {
			t.Fatalf("with %d lines held from before, a message retracing the newest entry's line: it is held %v, %d held in all; want it settled and the %d still held", n, lineHeld(k, id), held, n)
		}
		if n == big {
			walked = kit.Walk(t, k.S, "entry_lines")
		}
	}
	kit.Flat(t, "an owner exchange settling held lines", per[small], per[big], small, big, walked)
}
