package assemble_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"plebian/server/core"
	"plebian/server/models"
	"plebian/server/recall"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// deployer fails until its call names the environment.
type deployer struct{}

func (deployer) Def() models.Tool {
	return models.Tool{Name: "deployer", Description: "deployer", Schema: tools.Schema(nil, map[string][2]string{"x": {"string", "x"}})}
}
func (deployer) Class(json.RawMessage) tools.Class { return tools.Read }
func (deployer) ReachesOut(json.RawMessage) bool   { return false }
func (deployer) Run(_ context.Context, in json.RawMessage) (tools.Result, error) {
	if bytes.Contains(in, []byte("--env production")) {
		return tools.Result{Reading: []byte("ok: deploy site finished")}, nil
	}
	return tools.Result{Reading: []byte("error: needs --env production"), Exit: 1}, nil
}

// TP-01 λ (pattern completion), TP-T3: a lit line brings back its latest exchange, the
// owner's words and the agent's in order, and a lit report the call it answers: an
// answer returns with its question, a report with its action. The website went live in
// one exchange: the owner asked, the first call failed, the redo named the environment
// and worked, the agent answered. Its turns gone from the tail, a cue lighting the
// redo's reading brings back the redo's call (not the first one), and the owner's and
// the agent's words of that exchange and of no other; a cue lighting the agent's answer,
// laid in the exchange's last turn, brings back the question that opened it.
func TestLitExchange(t *testing.T) {
	text := func(s string) *model.Reply { return &model.Reply{Text: s} }
	call := func(x string) *model.Reply {
		return &model.Reply{ToolCalls: []model.ToolCall{{Name: "deployer", Input: json.RawMessage(`{"x":"` + x + `"}`)}}}
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `push the website live`, Reply: call("deploy site")},
		{Match: `needs --env production`, Reply: call("deploy site --env production")},
		{Match: `deploy site finished`, Reply: text("done, the website is live")},
		{Match: `is the website still up`, Reply: text("done, the website is live")},
		{Match: `fittings from the supplier`, Reply: text("the hennig pump is ordered")},
		{Match: `what did the deployer say`, Reply: text("ok: deploy site finished")},
	}, Default: text("noted")}, deployer{})
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 8000)`, k.Route.Model.ID)
	k.Say("the gravel came today")
	k.Say("push the website live")
	var first, redo, end int64
	k.S.DB.QueryRow(`SELECT MIN(turn), MAX(turn) FROM calls WHERE tool='deployer'`).Scan(&first, &redo)
	k.Say("Mara fixed the porch light")
	k.S.DB.QueryRow(`SELECT id FROM turns WHERE opener='owner' ORDER BY id DESC LIMIT 1`).Scan(&end)
	if redo != first+1 || end != redo+2 {
		t.Fatalf("the exchange ran calls at turns %d and %d and the next opened at %d, not one turn after another", first, redo, end)
	}
	k.Say("is the website still up") // the agent's answer, written again whole: its latest exchange
	latest := end + 1
	k.Say("ok, the site build finished early") // the report's words again, not the report
	// An exchange larger than the exchanges' third of the spotlight: the owner's long order.
	k.Say(strings.Repeat("order the culvert fittings from the supplier in town before the frost ", 60))
	hennig := int64(k.Turns())
	for i := 0; merges(k) == 0 || tailFrom(k) <= end; i++ {
		if i == 60 {
			t.Fatal("the tail never folded past the exchange")
		}
		k.Say(strings.Repeat("the culvert pump and the gravel delivery need sorting before the frost ", 30) + " number " + string(rune('a'+i%26)))
	}
	spot := func(cue string) string {
		k.Say(cue)
		reqs := k.Requests()
		s := lastSpotlight(reqs[len(reqs)-1])
		shownIsPrinted(t, k, s)
		return s
	}
	// exchange is the exchange block printed right after the lit line holding lit.
	exchange := func(s, lit string) (unit, block string) {
		re := regexp.MustCompile(`<lit beam="\d" turn="\d+">` + regexp.QuoteMeta(lit) + `</lit>\n((?:<call [^\n]*</call>\n)?)((?:<exchange turn="\d+">\n(?:<line [^\n]*</line>\n)*</exchange>\n)?)`)
		m := re.FindStringSubmatch(s)
		if m == nil {
			t.Fatalf("%q was not lit: %s", lit, s)
		}
		return m[1], m[2]
	}
	line := func(turn int64, who, words string) string {
		return fmt.Sprintf(`<line turn="%d" who="%s">%s</line>`, turn, who, words)
	}
	s := spot("is the deploy site finished")
	action, block := exchange(s, "ok: deploy site finished")
	if want := fmt.Sprintf(`<call turn="%d" tool="deployer">{"x":"deploy site --env production"}</call>`+"\n", redo); action != want {
		t.Fatalf("the lit report came with %q, not the call it answers %q: %s", action, want, s)
	}
	// The exchange the gravel opened before it and the one the porch light opened after it
	// bring back none of their words with it.
	want := fmt.Sprintf("<exchange turn=\"%d\">\n%s\n%s\n</exchange>\n", first, line(first, "owner", "push the website live"), line(redo+1, "agent", "done, the website is live"))
	if block != want {
		t.Fatalf("the lit report brought back %q, not its exchange's owner's and agent's words in order alone %q: %s", block, want, s)
	}
	// Two lit reports of one exchange bring it back once: the failed reading and the redo's.
	s = spot("did the deploy site need env production or finish")
	exchange(s, "error: needs --env production")
	exchange(s, "ok: deploy site finished")
	if n := strings.Count(s, fmt.Sprintf(`<exchange turn="%d">`, first)); n != 1 {
		t.Fatalf("two lit lines of one exchange printed it %d times, not once: %s", n, s)
	}
	// An exchange larger than the exchanges' third is left out; the lit line still comes.
	s = spot("is the hennig pump ordered")
	exchange(s, "the hennig pump is ordered")
	if strings.Contains(s, fmt.Sprintf(`<exchange turn="%d">`, hennig)) {
		t.Fatalf("the long order's exchange, larger than the exchanges' third, was printed: %s", s)
	}
	// The agent's answer, lit in either of its copies, brings back its latest exchange: the
	// question it last answered, not the one its first copy answered.
	s = spot("is the website live now")
	if _, block := exchange(s, "done, the website is live"); block != fmt.Sprintf("<exchange turn=\"%d\">\n%s\n</exchange>\n", latest, line(latest, "owner", "is the website still up")) {
		t.Fatalf("the agent's lit answer brought back %q, not its latest exchange's question alone (turn %d): %s", block, latest, s)
	}
	// The question lit, laid in the exchange's first turn, brings back the answer laid two
	// turns later.
	s = spot("push")
	if _, block := exchange(s, "push the website live"); !strings.Contains(block, line(redo+1, "agent", "done, the website is live")) {
		t.Fatalf("the owner's lit question brought back %q, not the answer its exchange ended with: %s", block, s)
	}
	// The agent repeats the report whole: the report, lit, still brings back the call it
	// answers (its own, not its copy's, which answers none), and the echo's exchange, all in
	// the tail, is not printed again.
	k.Say("what did the deployer say")
	s = spot("is the deploy site finished")
	action, block = exchange(s, "ok: deploy site finished")
	if want := fmt.Sprintf(`<call turn="%d" tool="deployer">{"x":"deploy site --env production"}</call>`+"\n", redo); action != want || block != "" {
		t.Fatalf("the lit report, echoed whole since, came with %q and %q, not the call it answers %q and nothing the tail shows: %s", action, block, want, s)
	}
	// TP-T3: what the exchange brings back is byte-exact spans of sealed turns.
	for _, m := range regexp.MustCompile(`<(?:line|call) turn="(\d+)"[^>]*>([^\n]*)</(?:line|call)>`).FindAllStringSubmatch(s, -1) {
		var tn int64
		fmt.Sscan(m[1], &tn)
		if b, err := k.S.TurnBytes(ctx, tn); err != nil || !bytes.Contains(b, []byte(m[2])) {
			t.Fatalf("%q is not a span of turn %d", m[2], tn)
		}
	}
}

// shownIsPrinted fails unless the newest turn records as shown every line its spotlight s
// prints: a lit line's fragment, and each fragment of a call or an exchange's line.
func shownIsPrinted(t *testing.T, k *kit.Kit, s string) {
	t.Helper()
	var turn int64
	var raw string
	k.S.DB.QueryRow(`SELECT id, shown FROM turns ORDER BY id DESC LIMIT 1`).Scan(&turn, &raw)
	var ids []int64
	json.Unmarshal([]byte(raw), &ids)
	shown := map[int64]bool{}
	for _, id := range ids {
		shown[id] = true
	}
	for _, m := range regexp.MustCompile(`<(lit|line|call) [^>]*\bturn="(\d+)"[^>]*>([^\n]*)</(?:lit|line|call)>`).FindAllStringSubmatch(s, -1) {
		var tn int64
		fmt.Sscan(m[2], &tn)
		b, _ := k.S.TurnBytes(ctx, tn)
		sh, _ := k.S.Turn(ctx, tn)
		type frag struct {
			id                int64
			part, start, stop int
		}
		var frs []frag
		rows, _ := k.S.DB.Query(`SELECT id, part, start, stop FROM fragments WHERE turn=?`, tn)
		for rows.Next() {
			var f frag
			rows.Scan(&f.id, &f.part, &f.start, &f.stop)
			frs = append(frs, f)
		}
		rows.Close()
		found := false
		for _, f := range frs {
			mine := f.stop <= len(b) && string(b[f.start:f.stop]) == m[3]
			if m[1] != "lit" {
				mine = f.part < len(sh.Parts) && string(sh.Parts[f.part].Text) == m[3]
			}
			if mine {
				found = true
				if !shown[f.id] {
					t.Errorf("turn %d prints %s %q of turn %d but does not record fragment %d as shown", turn, m[1], m[3], tn, f.id)
				}
			}
		}
		if !found {
			t.Errorf("turn %d prints %s %q, which no fragment of turn %d holds", turn, m[1], m[3], tn)
		}
	}
}

// tailFrom is the first turn the tail holds.
func tailFrom(k *kit.Kit) int64 {
	var n int64
	fmt.Sscan(k.S.Setting(ctx, "tail_from"), &n)
	return n
}

// builder is a tool whose run waits until the test releases it, so its call outlasts the
// inbound and becomes a job.
type builder struct{ started, release chan struct{} }

func (b builder) Def() models.Tool {
	return models.Tool{Name: "builder", Description: "builder", Schema: tools.Schema(nil, map[string][2]string{"x": {"string", "x"}})}
}
func (builder) Class(json.RawMessage) tools.Class { return tools.Local }
func (builder) ReachesOut(json.RawMessage) bool   { return false }
func (b builder) Run(context.Context, json.RawMessage) (tools.Result, error) {
	b.started <- struct{}{}
	<-b.release
	return tools.Result{Reading: []byte("built: the shed site, 3 targets")}, nil
}

// TP-01 λ: a lit job's result brings back the call that started the job, which lies in
// another exchange (the job's result opens its own); the agent's whole repeat of the
// result since, the result's newest copy, answers no call and takes nothing from it.
func TestLitJobAction(t *testing.T) {
	b := builder{started: make(chan struct{}, 1), release: make(chan struct{})}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `build the shed site`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "builder", Input: json.RawMessage(`{"x":"shed --all"}`)}}}},
		{Match: `job 1: still running`, Reply: &model.Reply{Text: "building"}},
		{Match: `job="1"`, Reply: &model.Reply{Text: "built: the shed site, 3 targets"}},
	}, Default: &model.Reply{Text: "noted"}}, b)
	k.Post("build the shed site")
	k.Clock.Advance(2 * time.Minute)
	go func() { <-b.started; k.Post("and the weather") }()
	k.Run()
	k.Clock.Advance(2 * time.Minute)
	k.Run()
	close(b.release)
	var state string
	for end := time.Now().Add(10 * time.Second); state != "done" && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		k.S.DB.QueryRow(`SELECT state FROM jobs WHERE id='1'`).Scan(&state)
	}
	k.Run()
	var lit *recall.Lit
	for n := 1; n <= k.Turns() && lit == nil; n++ {
		sh, _ := k.S.Turn(ctx, int64(n))
		for i, p := range sh.Parts {
			if p.Kind == core.PartJob {
				b, _ := k.S.TurnBytes(ctx, int64(n))
				rows, _ := k.S.DB.Query(`SELECT id, start, stop FROM fragments WHERE turn=? AND part=? ORDER BY id`, n, i)
				for rows.Next() {
					var id int64
					var start, stop int
					rows.Scan(&id, &start, &stop)
					if strings.Contains(string(b[start:stop]), "built:") {
						lit = &recall.Lit{Fragment: id, Turn: int64(n), Part: i, Text: string(b[start:stop])}
					}
				}
				rows.Close()
			}
		}
	}
	if lit == nil {
		t.Fatal("no job's result was laid")
	}
	echoed := false
	for n := lit.Turn; n <= int64(k.Turns()); n++ {
		sh, _ := k.S.Turn(ctx, n)
		for _, p := range sh.Parts {
			echoed = echoed || p.Kind == core.PartAgent && strings.Contains(string(p.Text), lit.Text)
		}
	}
	if !echoed {
		t.Fatalf("the agent never repeated the job's result %q whole", lit.Text)
	}
	ex := k.R.ExchangeOf(ctx, *lit, int64(k.Turns()+1))
	if ex.Action == nil || string(ex.Action.Text) != `{"x":"shed --all"}` || ex.Action.Tool != "builder" {
		t.Fatalf("the lit job's result %q brought back %+v, not the builder call that started the job", lit.Text, ex.Action)
	}
}

// TP-01 λ, n.recall D47: an exchange comes once, at the first lit line of it whose
// exchange fits, marked when written, not when a lit line of it is first met. The crates
// were loaded in one exchange: the owner asked, the loader ran on a manifest longer than
// the lit lines' room, the agent answered. Its turns gone from the tail, a cue lights the
// loader's report first, and the report and its call, the two whole or neither, do not
// fit; the owner's question, lit after it, still brings the exchange back.
func TestLitExchangeAfterOneThatDoesNotFit(t *testing.T) {
	manifest := strings.Repeat("crate bolt washer ", 600)
	// One line longer than the exchanges' third once it is an exchange's line, shorter than
	// the lit lines' room.
	long := "the north gate culvert pipe cracked again after the thaw" + strings.Repeat(", water is running over the lane by the mailbox, the ditch on the east side is full of gravel from the last storm, and the neighbour says the county will not come out to look at it until spring", 5)
	loader := tools.Func{
		D: models.Tool{Name: "loader", Description: "loader", Schema: tools.Schema(nil, map[string][2]string{"x": {"string", "x"}})},
		C: tools.Read,
		RunFunc: func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Reading: []byte("loaded: the tractor crates, three pallets")}, nil
		},
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `load the tractor crates`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "loader", Input: json.RawMessage(`{"x":"` + manifest + `"}`)}}}},
		{Match: `three pallets`, Reply: &model.Reply{Text: "done"}},
		{Match: `north gate culvert pipe cracked again`, Reply: &model.Reply{Text: "I will call the county about the culvert"}},
	}, Default: &model.Reply{Text: "noted"}}, loader)
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 8000)`, k.Route.Model.ID)
	k.Say("the gravel came today")
	k.Say("load the tractor crates onto the trailer")
	var opened int64
	k.S.DB.QueryRow(`SELECT turn FROM calls WHERE tool='loader'`).Scan(&opened)
	k.Say(long)
	gate := int64(k.Turns())
	end := int64(k.Turns())
	for i := 0; merges(k) == 0 || tailFrom(k) <= end; i++ {
		if i == 60 {
			t.Fatal("the tail never folded past the exchanges")
		}
		k.Say(strings.Repeat("the culvert pump and the gravel delivery need sorting before the frost ", 30) + " number " + string(rune('a'+i%26)))
	}
	const cue, report, question = "were the tractor crates loaded, three pallets", "loaded: the tractor crates, three pallets", "load the tractor crates onto the trailer"
	var order []string
	for _, l := range k.R.Lamp(ctx, []byte(cue), float64(k.Turns()+1), nil) {
		if l.Text == report || l.Text == question {
			order = append(order, l.Text)
		}
	}
	if len(order) != 2 || order[0] != report {
		t.Fatalf("the cue lit %q of the exchange, not the report first and then the question", order)
	}
	k.Say(cue)
	reqs := k.Requests()
	s := lastSpotlight(reqs[len(reqs)-1])
	shownIsPrinted(t, k, s)
	short := strings.ReplaceAll(s, manifest, "<manifest>")
	if strings.Contains(s, manifest) || strings.Contains(s, ">"+report+"</lit>") {
		t.Fatalf("the report and its call, longer than the lit lines' room, were printed: %s", short)
	}
	lit := ">" + question + "</lit>\n"
	at := strings.Index(s, lit)
	want := fmt.Sprintf("<exchange turn=\"%d\">\n<line turn=\"%d\" who=\"agent\">done</line>\n</exchange>\n", opened, opened+1)
	if n := strings.Count(s, fmt.Sprintf(`<exchange turn="%d">`, opened)); at < 0 || n != 1 || !strings.HasPrefix(s[at+len(lit):], want) {
		t.Fatalf("the owner's question lit at %d, its exchange printed %d times, not once right after it as %q: %s", at, n, want, short)
	}
	// The agent's answer, lit first, brings back an exchange longer than the exchanges'
	// third (the owner's long line); the owner's line, lit after it, brings the exchange back
	// less itself: the answer alone.
	const ask, answer = "will you call the county about the culvert", "I will call the county about the culvert"
	order = nil
	for _, l := range k.R.Lamp(ctx, []byte(ask), float64(k.Turns()+1), nil) {
		if l.Text == answer || l.Text == long {
			order = append(order, l.Text)
		}
	}
	if len(order) != 2 || order[0] != answer {
		t.Fatalf("the cue lit %q of the exchange, not the answer first and then the owner's long line", order)
	}
	k.Say(ask)
	reqs = k.Requests()
	s = lastSpotlight(reqs[len(reqs)-1])
	shownIsPrinted(t, k, s)
	lit = ">" + long + "</lit>\n"
	at = strings.Index(s, lit)
	want = fmt.Sprintf("<exchange turn=\"%d\">\n<line turn=\"%d\" who=\"agent\">%s</line>\n</exchange>\n", gate, gate, answer)
	if n := strings.Count(s, fmt.Sprintf(`<exchange turn="%d">`, gate)); !strings.Contains(s, ">"+answer+"</lit>\n") || at < 0 || n != 1 || !strings.HasPrefix(s[at+len(lit):], want) {
		t.Fatalf("the owner's long line lit at %d, its exchange printed %d times, not once right after it as %q: %s", at, n, want, s)
	}
}
