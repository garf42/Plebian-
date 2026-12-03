package loop_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/models"
	"plebian/server/store"
	"plebian/server/tools"
	"plebian/server/underlay"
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

// TP-07 tool results, n.loop D75–D77, D87: grep finding nothing exits 1. Until anything is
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
	// The repeat word for word, in the agent's move and on the owner's next word, is no
	// redo (D87).
	if n, r := counts(k, "run grep", "exit 1"); n != core.Defaults.ColdStart+2 || r != 0 {
		t.Fatalf("exit 1 for run grep counts n=%d k=%d after word-for-word repeats: want n=%d, k=0", n, r, core.Defaults.ColdStart+2)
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

// counts reads a signal's counts for a step ("" across all steps): how many readings
// carried it (n) and how many of those came before the step being redone (k).
func counts(k *kit.Kit, step, signal string) (n, r int) {
	k.S.DB.QueryRow(`SELECT n, k FROM signals WHERE step=? AND signal=?`, step, signal).Scan(&n, &r)
	return n, r
}

// several is one scripted move holding a run call for each input.
func several(inputs ...string) *model.Step {
	var cs []model.ToolCall
	for _, in := range inputs {
		cs = append(cs, model.ToolCall{Name: "run", Input: []byte(in)})
	}
	return &model.Step{Reply: &model.Reply{ToolCalls: cs}}
}

// TP-07 tool results, n.loop D76, D78: make's exit 2 is reported, and each time the
// owner's next message leads the agent to run make again with other arguments (TP-07's
// redo), so past the cold start it still fails its step; a step with no readings of its
// own (cargo) reads exit 2 at its rate across all steps and fails too. And a reading at
// exit 0 whose words came before its step being redone (tar printing "quota exceeded",
// then, on the owner's word, tar again with other arguments) is learned as failure: past
// the cold start the same words at exit 0 open a redline. A reading fails when any of its
// signals does (n.loop D92): the last one's first word, "saved", is one the step learned
// fails nothing (tar's successes printed it, never redone).
func TestRedoneSignalsFail(t *testing.T) {
	var steps []*model.Step
	for i := 0; i < core.Defaults.ColdStart; i++ {
		steps = append(steps, several(cmd("make build"), cmd("tar czf /backup/a.tgz notes")), say("Neither went through."),
			several(cmd("make -B build"), cmd("tar czf /tmp/a.tgz notes")), say("Built and saved."),
			say("Glad to."))
	}
	steps = append(steps, call("run", cmd("make build")), say("It failed."),
		call("run", cmd("cargo build")), say("That failed too."),
		call("run", cmd("tar czf /backup/b.tgz notes")), say("Out of room."))
	quota := tools.Result{Reading: []byte("tar: /backup/a.tgz: Wrote only 4096 of 10240 bytes: disk quota exceeded")}
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "Nothing new."}},
		shell{"make build": {Reading: []byte("make: *** [build] Error 2"), Exit: 2}, "make -B build": {Reading: []byte("built")},
			"cargo build":                 {Reading: []byte("error: could not compile"), Exit: 2},
			"tar czf /backup/a.tgz notes": quota, "tar czf /tmp/a.tgz notes": {Reading: []byte("saved")},
			"tar czf /backup/b.tgz notes": {Reading: []byte("saved 4096 of 10240 bytes to /backup/b.tgz: disk quota exceeded")}})
	k.L.OwnClock = map[string]bool{"run": true}
	round := func(i int) {
		k.Say(fmt.Sprintf("build it and save the notes, round %d", i))
		k.Say(fmt.Sprintf("try both again, round %d", i))
		k.Say(fmt.Sprintf("thanks, round %d", i))
	}
	round(0)
	if o := exitOutcomes(k); len(o) != 4 || o[0] || !o[1] {
		t.Fatalf("the first round settled %v: want make's exit 2 failed (nothing learned: POSIX) and tar's words at exit 0 not (words fail nothing until learned)", o)
	}
	for i := 1; i < core.Defaults.ColdStart; i++ {
		round(i)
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

// TP-07 tool results ("grep finding nothing ... fails nothing"), n.loop D83: the agent
// works through a step on its own, grep after grep with other words, two finding nothing
// (exit 1) and three finding the note, and the owner's next message asks something else.
// Only the owner's message leads to TP-07's redo, so the agent's own next grep redoes
// nothing: past the cold start a grep finding nothing passes and a grep finding the note
// passes.
func TestExploringRedoesNothing(t *testing.T) {
	found := tools.Result{Reading: []byte("notes/culvert.md: order the pipe before the gravel")}
	sh := shell{"grep -r order notes": {Exit: 1}, "grep -r gravel notes": found}
	var steps []*model.Step
	rounds := core.Defaults.ColdStart / 2
	for i := 0; i < rounds; i++ {
		for _, w := range []string{"culvert", "pipe"} {
			c := fmt.Sprintf("grep -r %s-%d notes", w, i)
			sh[c] = tools.Result{Exit: 1}
			steps = append(steps, call("run", cmd(c)))
		}
		for _, w := range []string{"Culvert", "pipe", "gravel"} {
			c := fmt.Sprintf("grep -ri %s-%d .", w, i)
			sh[c] = found
			steps = append(steps, call("run", cmd(c)))
		}
		steps = append(steps, say("Found it."))
	}
	steps = append(steps, call("run", cmd("grep -r order notes")), call("run", cmd("grep -r gravel notes")), say("Found it."))
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "Nothing new."}}, sh)
	k.L.OwnClock = map[string]bool{"run": true}
	for i := 0; i < rounds; i++ {
		k.Say(fmt.Sprintf("where are the culvert notes, round %d", i))
	}
	if n, r := counts(k, "run grep", "exit 1"); n != core.Defaults.ColdStart || r != 0 {
		t.Fatalf("exit 1 for run grep counts n=%d k=%d: want n=%d, k=0 (the agent's own next grep is no redo)", n, r, core.Defaults.ColdStart)
	}
	reds := len(openLoops(k, "redline"))
	k.Say("and the order?")
	if o := exitOutcomes(k)[5*rounds:]; len(o) != 2 || !o[0] || !o[1] || len(openLoops(k, "redline")) != reds {
		t.Fatalf("after %d rounds of exploring, a grep finding nothing and one finding the note settled %v (redlines %d, were %d): want both successes", rounds, o, len(openLoops(k, "redline")), reds)
	}
}

// TP-07 tool results, n.loop D91: once a step has the cold start's readings of its own
// carrying a signal, its own counts decide, not the signal's across all steps. Each
// round make, cargo and grep exit 2 in one move, and the owner's word leads the agent to
// run make and cargo again with other arguments, never grep: past the cold start exit 2
// came before a redo 40 times in 60 across all steps (it fails there), never for grep, so
// grep's next exit 2 is no failure.
func TestStepOwnCountsDecide(t *testing.T) {
	var steps []*model.Step
	for i := 0; i < core.Defaults.ColdStart; i++ {
		steps = append(steps, several(cmd("make build"), cmd("cargo build"), cmd("grep -r culvert notes")), say("All three failed."),
			several(cmd("make -B build"), cmd("cargo build --release")), say("Built both."), say("Glad to."))
	}
	steps = append(steps, call("run", cmd("grep -r culvert notes")), say("Nothing about the culvert."))
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "Nothing new."}},
		shell{"make build": {Reading: []byte("make: *** [build] Error 2"), Exit: 2}, "make -B build": {Reading: []byte("built")},
			"cargo build": {Reading: []byte("error: could not compile"), Exit: 2}, "cargo build --release": {Reading: []byte("compiled")},
			"grep -r culvert notes": {Exit: 2}})
	k.L.OwnClock = map[string]bool{"run": true}
	for i := 0; i < core.Defaults.ColdStart; i++ {
		k.Say(fmt.Sprintf("build both and look for the culvert, round %d", i))
		k.Say(fmt.Sprintf("try the builds again, round %d", i))
		k.Say(fmt.Sprintf("thanks, round %d", i))
	}
	n, r := counts(k, "", "exit 2")
	gn, gr := counts(k, "run grep", "exit 2")
	if n != 3*core.Defaults.ColdStart || r != 2*core.Defaults.ColdStart || gn != core.Defaults.ColdStart || gr != 0 {
		t.Fatalf("exit 2 counts n=%d k=%d across all steps, n=%d k=%d for run grep: want %d and %d, %d and 0", n, r, gn, gr, 3*core.Defaults.ColdStart, 2*core.Defaults.ColdStart, core.Defaults.ColdStart)
	}
	k.Say("look for the culvert once more")
	if o := exitOutcomes(k); !o[len(o)-1] {
		t.Fatalf("grep's exit 2, never redone in its own %d readings, settled as a failure: want its own counts to decide, not the rate across all steps", core.Defaults.ColdStart)
	}
}

// TP-07 tool results, n.loop D84, D85: "more often than not" is strict. make's exit 2 is
// redone on the owner's word in every other round; in the rounds between, the owner's
// word leads the agent to another step (cargo), which redoes nothing of make. Past the
// cold start exit 2 came before make being redone exactly half the time, (k+1)/(n+2) =
// ½, so make's next exit 2 is no failure.
func TestHalfRedoneIsNoFailure(t *testing.T) {
	sh := shell{"cargo build": {Reading: []byte("compiled")}, "make -B build": {Reading: []byte("built")}}
	var steps []*model.Step
	for i := 0; i < core.Defaults.ColdStart; i++ {
		c := fmt.Sprintf("make build-%d", i)
		sh[c] = tools.Result{Reading: []byte("make: *** [build] Error 2"), Exit: 2}
		again := cmd("cargo build")
		if i%2 == 0 {
			again = cmd("make -B build")
		}
		steps = append(steps, call("run", cmd(c)), say("It failed."), call("run", again), say("Done."), say("Glad to."))
	}
	sh["make build-last"] = tools.Result{Reading: []byte("make: *** [build] Error 2"), Exit: 2}
	steps = append(steps, call("run", cmd("make build-last")), say("It failed."))
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "Nothing new."}}, sh)
	k.L.OwnClock = map[string]bool{"run": true}
	for i := 0; i < core.Defaults.ColdStart; i++ {
		k.Say(fmt.Sprintf("build it, round %d", i))
		k.Say(fmt.Sprintf("try again, round %d", i))
		k.Say(fmt.Sprintf("thanks, round %d", i))
	}
	if n, r := counts(k, "run make", "exit 2"); n != core.Defaults.ColdStart || 2*r != n {
		t.Fatalf("exit 2 for run make counts n=%d k=%d: want n=%d and half of them redone (cargo redoes nothing of make)", n, r, core.Defaults.ColdStart)
	}
	reds := len(openLoops(k, "redline"))
	k.Say("build it once more")
	if o := exitOutcomes(k); !o[len(o)-1] || len(openLoops(k, "redline")) != reds {
		t.Fatalf("an exit 2 redone exactly half the time settled %v (redlines %d, were %d): want no failure, (k+1)/(n+2) = ½ is not more often than not", o[len(o)-1], len(openLoops(k, "redline")), reds)
	}
}

// TP-07 tool results, n.loop D86, D88: k counts only readings n counted. A reading read
// with heard rows in view counts nothing, so its redo on the owner's word adds no k
// either, whatever the signal's history. make fails and is redone on the owner's word
// (n=1, k=1); fails and is left (n=2, k=1); then fails in an exchange whose lookup quoted
// heard rows (not counted), and is redone on the owner's word: still n=2, k=1.
func TestRedoneNeverPastReadings(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("run", cmd("make build")), say("It failed."), call("run", cmd("make -B build")), say("Built."), say("Glad to."),
		call("run", cmd("make build")), say("It failed."), say("Left as it is."),
		call("lookup", `{"words":"gravel"}`), call("run", cmd("make build")), say("It failed."), call("run", cmd("make -B build")), say("Built."),
	}, Default: &model.Reply{Text: "Nothing new."}},
		shell{"make build": {Reading: []byte("make: *** [build] Error 2"), Exit: 2}, "make -B build": {Reading: []byte("built")}})
	k.L.OwnClock = map[string]bool{"run": true}
	row := underlay.Row{Source: "talk", Lines: []underlay.Line{{Speaker: "Dana", At: "2026-11-27T10:00:00Z", Text: "the gravel comes Wednesday"}}}
	if _, err := k.S.AddHeard(ctx, store.HeardRow{Source: "talk", At: row.Lines[0].At, End: row.Lines[0].At, Bytes: row.Bytes(), Landed: row.Lines[0].At}); err != nil {
		t.Fatal(err)
	}
	k.Say("build it")
	k.Say("try again")
	k.Say("thanks")
	if n, r := counts(k, "run make", "exit 2"); n != 1 || r != 1 {
		t.Fatalf("after one redone failure exit 2 counts n=%d k=%d: want 1 and 1", n, r)
	}
	k.Say("build it again")
	k.Say("leave it")
	if n, r := counts(k, "run make", "exit 2"); n != 2 || r != 1 {
		t.Fatalf("after a failure left as it is exit 2 counts n=%d k=%d: want 2 and 1", n, r)
	}
	k.Say("what did Dana say about the gravel, then build it")
	k.Say("try again")
	if n, r := counts(k, "run make", "exit 2"); n != 2 || r != 1 {
		t.Fatalf("a failure read with heard rows in view, then redone: exit 2 counts n=%d k=%d: want 2 and 1 (k counts only readings n counted)", n, r)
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

	// A sub-agent's reading's signals are the words of the raw output it read, up to
	// tools.MaxOutput a stream (n.loop D93): its settle (fails, learn) and its later redo on
	// the owner's word (redoneLater) read and write two rows per distinct word, by key, so
	// per word they read the same few pages whatever the store has learned; a settle that
	// scanned the signals for each word would add a walk of them per word.
	raw := variedText(tools.MaxOutput)
	words := float64(len(grammar.Words(raw)))
	clear(per)
	for _, n := range []int{small, big} {
		k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
			call("run", cmd("journalctl --since today")), say("Read it."),
			call("run", cmd("journalctl --since yesterday")), say("Read that too."),
		}, Default: &model.Reply{Text: "Nothing new."}}, shell{"journalctl --since today": {Reading: raw}, "journalctl --since yesterday": {Reading: []byte("quiet")}})
		k.Sub.SetScript(model.Script{Default: &model.Reply{Text: "Notes: the journal is long."}})
		if _, err := k.S.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO signals(step, signal, n, k) SELECT printf('run step%d', x % 997), printf('word%d', x), 30, x % 31 FROM i`, n); err != nil {
			t.Fatal(err)
		}
		before := kit.Pages(t, k.S)
		k.Say("read today's journal")
		k.Say("try another day")
		per[n] = float64(kit.Pages(t, k.S)-before) / words
		if c, r := counts(k, "run journalctl", grammar.Words(raw)[0]); c != 1 || r != 1 {
			t.Fatalf("the journal's first word counts n=%d k=%d: want it counted and redone once", c, r)
		}
		if n == big {
			walked = kit.Walk(t, k.S, "signals")
		}
	}
	t.Logf("a sub-agent's reading of %d bytes: %.0f distinct words", len(raw), words)
	kit.Flat(t, "a settle and a redo of a sub-agent's reading, per word", per[small], per[big], small, big, walked)
}

// variedText is size bytes of words of three to ten random letters, nearly every one
// distinct, from a fixed seed.
func variedText(size int) []byte {
	r := rand.New(rand.NewSource(1))
	var b strings.Builder
	for b.Len() < size {
		for i := 3 + r.Intn(8); i > 0; i-- {
			b.WriteByte(byte('a' + r.Intn(26)))
		}
		b.WriteByte(' ')
	}
	return []byte(b.String()[:size])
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
