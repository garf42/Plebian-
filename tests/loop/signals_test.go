package loop_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"plebian/server/core"
	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// shell runs the commands it knows, each printing its reading with its exit code; any
// other command prints nothing and exits 0.
type shell map[string]tools.Result

func (s shell) Def() models.Tool {
	return models.Tool{Name: "run", Description: "run", Schema: tools.Schema(nil, map[string][2]string{"command": {"string", "command"}})}
}
func (shell) Class(json.RawMessage) tools.Class { return tools.Read }
func (shell) ReachesOut(json.RawMessage) bool   { return false }
func (s shell) Run(_ context.Context, in json.RawMessage) (tools.Result, error) {
	var a struct{ Command string }
	json.Unmarshal(in, &a)
	return s[a.Command], nil
}

func cmd(c string) string { return fmt.Sprintf(`{"command":%q}`, c) }

// exitOutcomes are the outcomes the ledger wrote for tool results, in order: true a success.
func exitOutcomes(k *kit.Kit) []bool {
	rows, err := k.S.DB.Query(`SELECT success FROM outcomes WHERE kind='exit' ORDER BY id`)
	if err != nil {
		k.T.Fatal(err)
	}
	defer rows.Close()
	var out []bool
	for rows.Next() {
		var s bool
		rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

func count(bs []bool, v bool) int {
	n := 0
	for _, b := range bs {
		if b == v {
			n++
		}
	}
	return n
}

// TP-07 tool results, n.loop D75–D77: grep finding nothing exits 1. Until anything is
// learned, an exit status other than 0 is failure (POSIX), so the first twenty open
// redlines; the agent never redoes the step after it, so once the step has the cold
// start's twenty readings of its own, exit 1 fails nothing for it: no redline, no charge
// against its wording or standing (a success), and its word-for-word repeat runs rather
// than being held. A step with no readings of its own reads exit 1 at its rate across all
// steps: never redone, so it fails nothing either.
func TestUnredoneExitStopsFailing(t *testing.T) {
	grep := cmd("grep -r culvert notes")
	var steps []*model.Step
	for i := 0; i < core.Defaults.ColdStart; i++ {
		steps = append(steps, call("run", grep), say("Nothing about the culvert."))
	}
	steps = append(steps, call("run", grep), call("run", grep), say("Still nothing."),
		call("run", cmd("find notes -name culvert")), say("Nothing there either."))
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "Nothing new."}},
		shell{"grep -r culvert notes": {Exit: 1}, "find notes -name culvert": {Exit: 1}})
	k.L.OwnClock = map[string]bool{"run": true}
	for i := 0; i < core.Defaults.ColdStart; i++ {
		k.Say(fmt.Sprintf("any notes on the culvert, round %d", i))
	}
	if o := exitOutcomes(k); len(o) != core.Defaults.ColdStart || count(o, false) != core.Defaults.ColdStart {
		t.Fatalf("at the cold start, exit 1 settled %v: want all %d failures", o, core.Defaults.ColdStart)
	}
	reds := len(openLoops(k, "redline"))
	k.Say("check the culvert notes once more")
	o := exitOutcomes(k)[core.Defaults.ColdStart:]
	if len(o) != 2 || count(o, true) != 2 {
		t.Fatalf("after %d unredone exit 1s the step's next two readings settled %v: want both successes (the repeat run, not held)", core.Defaults.ColdStart, o)
	}
	var held, done int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM calls WHERE state='held'`).Scan(&held)
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM calls WHERE state='done'`).Scan(&done)
	if held != 0 || len(openLoops(k, "redline")) != reds {
		t.Fatalf("a learned non-failure was held %d times or opened %d redlines", held, len(openLoops(k, "redline"))-reds)
	}
	// The call's state is the verdict, which what followed reads as worked (n.recall).
	if done != 2 {
		t.Fatalf("%d calls stand done: want the two whose exit 1 the step learned is no failure", done)
	}
	k.Say("and with find?")
	if o := exitOutcomes(k)[core.Defaults.ColdStart+2:]; len(o) != 1 || !o[0] || len(openLoops(k, "redline")) != reds {
		t.Fatalf("a step with no readings of its own read exit 1 as %v (redlines %d, were %d): want its rate across all steps, never redone, a success", o, len(openLoops(k, "redline")), reds)
	}
}

// TP-07 tool results, n.loop D76, D78: exit 2 from make is followed by make run again
// with other arguments every time, so past the cold start it still fails its step; a
// step with no readings of its own (cargo) reads exit 2 at its rate across all steps and
// fails too. And a reading at exit 0 whose words came before its step being redone
// (tar printing "quota exceeded", then tar again with other arguments) is learned as
// failure: past the cold start the same words at exit 0 open a redline.
func TestRedoneSignalsFail(t *testing.T) {
	var steps []*model.Step
	for i := 0; i < core.Defaults.ColdStart; i++ {
		steps = append(steps, call("run", cmd("make build")), call("run", cmd("make -B build")),
			call("run", cmd("tar czf /backup/a.tgz notes")), call("run", cmd("tar czf /tmp/a.tgz notes")), say("Built and saved."))
	}
	steps = append(steps, call("run", cmd("make build")), say("It failed."),
		call("run", cmd("cargo build")), say("That failed too."),
		call("run", cmd("tar czf /backup/a.tgz notes")), say("Out of room."))
	quota := tools.Result{Reading: []byte("tar: /backup/a.tgz: Wrote only 4096 of 10240 bytes: disk quota exceeded")}
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "Nothing new."}},
		shell{"make build": {Reading: []byte("make: *** [build] Error 2"), Exit: 2}, "make -B build": {Reading: []byte("built")},
			"cargo build":                 {Reading: []byte("error: could not compile"), Exit: 2},
			"tar czf /backup/a.tgz notes": quota, "tar czf /tmp/a.tgz notes": {Reading: []byte("saved")}})
	k.L.OwnClock = map[string]bool{"run": true}
	k.Say("build it and save the notes, round 0")
	if o := exitOutcomes(k); len(o) != 4 || o[0] || !o[2] {
		t.Fatalf("the first round settled %v: want make's exit 2 failed (nothing learned: POSIX) and tar's words at exit 0 not (words fail nothing until learned)", o)
	}
	for i := 1; i < core.Defaults.ColdStart; i++ {
		k.Say(fmt.Sprintf("build it and save the notes, round %d", i))
	}
	base := len(exitOutcomes(k))
	for _, c := range []struct{ say, step string }{{"build it once more", "run make"}, {"and the rust one", "run cargo"}, {"save the notes again", "run tar"}} {
		k.Say(c.say)
		o := exitOutcomes(k)
		var open int
		k.S.DB.QueryRow(`SELECT COUNT(*) FROM loops WHERE kind='redline' AND step=? AND closed_turn IS NULL`, c.step).Scan(&open)
		if len(o) != base+1 || o[base] || open != 1 {
			t.Fatalf("%s: settled %v with %d open redlines: want a failure and its redline", c.step, o[base:], open)
		}
		base++
	}
}

// TP-08, n.loop D79: settling a reading reads its signals' counts by their key, the
// step's and across all steps, so a turn whose call is settled reads the same few pages
// whatever the store has learned (a thousand signal rows on one store, a million on the
// other); a settle that reads the signals by scanning grows with them.
func TestSettleFlat(t *testing.T) {
	per := map[int]float64{}
	var walked float64
	for _, n := range []int{small, big} {
		k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
			call("run", cmd("grep -r culvert notes")), say("Nothing there."),
		}, Default: &model.Reply{Text: "Nothing new."}}, shell{"grep -r culvert notes": {Reading: []byte("notes/culvert.md: order the pipe"), Exit: 0}})
		if _, err := k.S.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO signals(step, signal, n, k) SELECT printf('run step%d', x % 997), printf('word%d', x), 30, x % 31 FROM i`, n); err != nil {
			t.Fatal(err)
		}
		before := kit.Pages(t, k.S)
		k.Say("any notes on the culvert")
		per[n] = float64(kit.Pages(t, k.S) - before)
		if o := exitOutcomes(k); len(o) != 1 || !o[0] {
			t.Fatalf("the grep settled %v", o)
		}
		if n == big {
			walked = kit.Walk(t, k.S, "signals")
		}
	}
	kit.Flat(t, "a turn that settles a reading", per[small], per[big], small, big, walked)
}

// TP-T7, n.loop D81: a move made with heard rows in view teaches no signal. In a turn a
// landing opened, make fails and the agent runs it again with other arguments: the
// readings are settled as ever, but nothing is counted, so overheard words cannot teach a
// step's failures away (or in); the same moves in a turn the owner opened are counted.
func TestHeardMoveTeachesNothing(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("run", cmd("make build")), call("run", cmd("make -B build")), say("Built."),
		call("run", cmd("make build")), call("run", cmd("make -B build")), say("Built."),
	}, Default: &model.Reply{Text: "Nothing new."}},
		shell{"make build": {Reading: []byte("make: *** [build] Error 2"), Exit: 2}, "make -B build": {Reading: []byte("built")}})
	learned := func() (n int) {
		k.S.DB.QueryRow(`SELECT COALESCE(SUM(n), 0) FROM signals`).Scan(&n)
		return n
	}
	k.L.Enqueue(ctx, "landing", "rows: 1\nlit: order 1")
	k.Run()
	if o := exitOutcomes(k); len(o) != 2 || learned() != 0 {
		t.Fatalf("a landing's turn settled %v and counted %d signals: want both settled, none counted", o, learned())
	}
	k.Say("build it")
	if o := exitOutcomes(k); len(o) != 4 || learned() == 0 {
		t.Fatalf("the owner's turn settled %v and counted %d signals: want both settled and counted", o, learned())
	}
}
