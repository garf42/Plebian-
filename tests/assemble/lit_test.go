package assemble_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"plebian/server/models"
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
	for i := 0; merges(k) == 0 || tailFrom(k) <= end; i++ {
		if i == 60 {
			t.Fatal("the tail never folded past the exchange")
		}
		k.Say(strings.Repeat("the culvert pump and the gravel delivery need sorting before the frost ", 30) + " number " + string(rune('a'+i%26)))
	}
	spot := func(cue string) string {
		k.Say(cue)
		reqs := k.Requests()
		return lastSpotlight(reqs[len(reqs)-1])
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
	// TP-T3: what the exchange brings back is byte-exact spans of sealed turns.
	for _, m := range regexp.MustCompile(`<(?:line|call) turn="(\d+)"[^>]*>([^\n]*)</(?:line|call)>`).FindAllStringSubmatch(s, -1) {
		var tn int64
		fmt.Sscan(m[1], &tn)
		if b, err := k.S.TurnBytes(ctx, tn); err != nil || !bytes.Contains(b, []byte(m[2])) {
			t.Fatalf("%q is not a span of turn %d", m[2], tn)
		}
	}
}

// tailFrom is the first turn the tail holds.
func tailFrom(k *kit.Kit) int64 {
	var n int64
	fmt.Sscan(k.S.Setting(ctx, "tail_from"), &n)
	return n
}
