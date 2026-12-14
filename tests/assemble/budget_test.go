package assemble_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"plebian/server/budget"
	"plebian/server/core"
	"plebian/server/models"
	"plebian/server/store"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// stepTool is a read whose run succeeds or fails as its input says. Its reading is the
// harness's own record, so no sub-agent reads it.
var stepTool = tools.Func{
	D: models.Tool{Name: "step", Description: "Run a step.", Schema: tools.Schema([]string{"n"}, map[string][2]string{"n": {"string", "which"}, "fail": {"string", "fail"}})},
	C: tools.Read, R: true,
	RunFunc: func(_ context.Context, in json.RawMessage) (tools.Result, error) {
		var a struct{ N, Fail string }
		json.Unmarshal(in, &a)
		if a.Fail != "" {
			return tools.Result{Reading: []byte("step " + a.N + " failed"), Exit: 1}, nil
		}
		return tools.Result{Reading: []byte("step " + a.N + " ok"), Exit: 0}, nil
	},
}

func stepCall(n int, fail bool) *model.Step {
	in := fmt.Sprintf(`{"n":"%d"}`, n)
	if fail {
		in = fmt.Sprintf(`{"n":"%d","fail":"yes"}`, n)
	}
	return &model.Step{Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "step", Input: json.RawMessage(in)}}}}
}

// TP-06: failures past their rate at the start feed the CUSUM; when it crosses, B shrinks
// by a quarter, as the next exchange opens. Twenty settled steps give the start rate its
// cold-start samples; then steps fail.
func TestBudgetShrinksOnCUSUM(t *testing.T) {
	var steps []*model.Step
	for i := 0; i < 20; i++ {
		steps = append(steps, stepCall(i, false))
	}
	for i := 20; i < 28; i++ {
		steps = append(steps, stepCall(i, true))
	}
	steps = append(steps, &model.Step{Reply: &model.Reply{Text: "done"}})
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "noted"}}, stepTool)
	// B is read where it is held, the model's budget row; it moves only as an exchange
	// opens, so the row after an exchange is the B that exchange was sent under.
	k.Say("run the steps")
	if b := bFor(k.S, k.Route.Model.ID); b != core.Defaults.BudgetStart {
		t.Fatalf("the first exchange was sent under B %d, not the start %d", b, core.Defaults.BudgetStart)
	}
	k.Say("how did it go")
	want := int(float64(core.Defaults.BudgetStart) * core.Defaults.BudgetShrink)
	if b := bFor(k.S, k.Route.Model.ID); b != want {
		t.Fatalf("after 20 successes and 8 failures the next exchange opened under B %d, want %d", b, want)
	}
}

// open is a controller on a fresh store, with turns sealed by the given models.
func openStore(t *testing.T) (*store.Store, *budget.Controller) {
	s, err := store.Open(filepath.Join(t.TempDir(), "store.db"), store.DirBlobs{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, &budget.Controller{S: s, P: core.Defaults}
}

func outcomes(t *testing.T, s *store.Store, model string, ok ...bool) {
	for _, o := range ok {
		res, err := s.DB.Exec(`INSERT INTO turns(opener, spelling, sha, at, model) VALUES('owner', x'00', x'00', '', ?)`, model)
		if err != nil {
			t.Fatal(err)
		}
		n, _ := res.LastInsertId()
		v := 0
		if o {
			v = 1
		}
		s.DB.Exec(`INSERT INTO outcomes(turn, call_turn, call_id, kind, success) VALUES(?,?,'c','exit',?)`, n, n, v)
	}
}

func bFor(s *store.Store, model string) int {
	b := core.Defaults.BudgetStart
	s.DB.QueryRow(`SELECT b FROM budget WHERE model=?`, model).Scan(&b)
	return b
}

func repeat(v bool, n int) []bool {
	out := make([]bool, n)
	for i := range out {
		out[i] = v
	}
	return out
}

// TP-06 / A15: each model keeps its own controller state; one model's failures move its
// B and leave the other's where it was.
func TestBudgetPerModel(t *testing.T) {
	s, c := openStore(t)
	outcomes(t, s, "model-a", repeat(true, 20)...)
	outcomes(t, s, "model-b", repeat(true, 20)...)
	outcomes(t, s, "model-a", repeat(false, 8)...)
	if err := c.Open(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if a, b := bFor(s, "model-a"), bFor(s, "model-b"); a >= core.Defaults.BudgetStart || b != core.Defaults.BudgetStart {
		t.Fatalf("model-a's failures left B at %d for model-a and %d for model-b", a, b)
	}
	// D38: B starts at 32K for a model with no row (a new model, TP-06); a model switched
	// back to reads the B its own row holds, never the start again on a change of model.
	held := bFor(s, "model-a")
	outcomes(t, s, "model-b", repeat(true, 5)...)
	if err := c.Open(ctx, nil); err != nil {
		t.Fatal(err)
	}
	outcomes(t, s, "model-a", repeat(true, 5)...)
	if err := c.Open(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if a := bFor(s, "model-a"); a != held {
		t.Fatalf("switched back to model-a after model-b, model-a's B is %d, want the %d its row held", a, held)
	}
}

// TP-06: B never shrinks past the floor and never grows past the ceiling; each is capped
// at the model's context limit.
func TestBudgetFloorAndCeiling(t *testing.T) {
	s, c := openStore(t)
	outcomes(t, s, "m", repeat(true, 20)...)
	outcomes(t, s, "m", repeat(false, 400)...)
	c.Open(ctx, nil)
	if b := bFor(s, "m"); b != core.Defaults.BudgetFloor {
		t.Fatalf("after 400 failures B is %d, want the floor %d", b, core.Defaults.BudgetFloor)
	}
	for i := 0; i < 30; i++ {
		c.Retold(ctx, "m", 0, 1)
		outcomes(t, s, "m", repeat(true, core.Defaults.BudgetGrowEvery)...)
		c.Open(ctx, nil)
	}
	if b := bFor(s, "m"); b != core.Defaults.BudgetCeiling {
		t.Fatalf("after 30 re-tells one step up B is %d, want the ceiling %d", b, core.Defaults.BudgetCeiling)
	}
	// A model whose context is 20K starts, shrinks and grows within it.
	limit := func(string) int { return 20000 }
	c.Retold(ctx, "small", 0, 1)
	c.Open(ctx, limit)
	if b := bFor(s, "small"); b != 20000 {
		t.Fatalf("a 20K model grew to %d", b)
	}
	outcomes(t, s, "small", repeat(true, 20)...)
	outcomes(t, s, "small", repeat(false, 400)...)
	c.Open(ctx, limit)
	if b := bFor(s, "small"); b != core.Defaults.BudgetFloor {
		t.Fatalf("a 20K model shrank to %d, want the floor %d", b, core.Defaults.BudgetFloor)
	}
}

// TP-06: B grows a step on a re-tell one step up would have shown, at most once per 20
// outcomes.
func TestBudgetGrowsOncePer20(t *testing.T) {
	s, c := openStore(t)
	c.Retold(ctx, "m", 0, 1)
	c.Open(ctx, nil)
	if b := bFor(s, "m"); b != core.Defaults.BudgetStart+core.Defaults.BudgetStep {
		t.Fatalf("a re-tell one step up left B at %d", b)
	}
	outcomes(t, s, "m", repeat(true, core.Defaults.BudgetGrowEvery-1)...)
	c.Retold(ctx, "m", 0, 1)
	c.Open(ctx, nil)
	if b := bFor(s, "m"); b != core.Defaults.BudgetStart+core.Defaults.BudgetStep {
		t.Fatalf("B grew again within %d outcomes: %d", core.Defaults.BudgetGrowEvery, b)
	}
	outcomes(t, s, "m", true)
	c.Retold(ctx, "m", 0, 1)
	c.Open(ctx, nil)
	if b := bFor(s, "m"); b != core.Defaults.BudgetStart+2*core.Defaults.BudgetStep {
		t.Fatalf("B did not grow after %d outcomes: %d", core.Defaults.BudgetGrowEvery, b)
	}
}

// TP-06 (Page): the CUSUM is tuned to about one false alarm per 1,000 outcomes: its
// threshold is the least whose in-control run length reaches it, and a long in-control
// run alarms at that rate (simulated, seeded).
func TestCUSUMTuned(t *testing.T) {
	for h := 1; h < 8; h++ { // the ±1 walk from 0: h(h+1) outcomes to reach h
		if got := budget.ARL(0.5, 2, h); got < float64(h*(h+1))-1e-6 || got > float64(h*(h+1))+1e-6 {
			t.Fatalf("ARL(0.5, 2, %d) = %v, want %d", h, got, h*(h+1))
		}
	}
	for _, p0 := range []float64{0.05, 0.1, 0.2, 0.3, 0.5} {
		m, h, ok := budget.Chart(p0, core.Defaults.BudgetRise, core.Defaults.BudgetARL)
		if !ok {
			t.Fatalf("no chart for %v", p0)
		}
		if budget.ARL(p0, m, h) < float64(core.Defaults.BudgetARL) || budget.ARL(p0, m, h-1) >= float64(core.Defaults.BudgetARL) {
			t.Fatalf("p0 %v: h %d is not the least threshold with a run length of %d", p0, h, core.Defaults.BudgetARL)
		}
		rng := rand.New(rand.NewSource(1))
		n, alarms, z := 2_000_000, 0, 0
		for i := 0; i < n; i++ {
			if rng.Float64() < p0 {
				z += m - 1
			} else if z > 0 {
				z--
			}
			if z >= h {
				alarms++
				z = 0
			}
		}
		if run := float64(n) / float64(alarms); run < 0.9*float64(core.Defaults.BudgetARL) || run > 1.2*float64(core.Defaults.BudgetARL) {
			t.Fatalf("p0 %v: one false alarm per %.0f outcomes", p0, run)
		}
	}
}

// TP-06 and TP-T7: a re-tell of a line that was in view is a miss; of a line one step up
// would have shown, a reason to grow; a re-tell of a line written in a turn overheard
// words opened counts for nothing, and the agent's own line is what the owner answers.
func TestRetellsRead(t *testing.T) {
	s, _ := openStore(t)
	add := func(turn int64, writer string, heardOpened int, parent int64) int64 {
		s.DB.Exec(`INSERT OR IGNORE INTO turns(id, opener, spelling, sha, at) VALUES(?, 'owner', x'00', x'00', '')`, turn)
		var p any
		if parent != 0 {
			p = parent
		}
		res, err := s.DB.Exec(`INSERT INTO fragments(turn, part, start, stop, writer, heard_opened, parent) VALUES(?,0,0,1,?,?,?)`, turn, writer, heardOpened, p)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	inView := add(1, "owner", 0, 0)
	up := add(2, "tool", 0, 0)
	far := add(3, "owner", 0, 0)
	fromHeard := add(4, "owner", 1, 0)
	asked := add(5, "agent", 0, 0)
	for _, p := range []int64{inView, up, far, fromHeard, asked} {
		add(9, "owner", 0, p)
	}
	v := budget.View{InView: map[int64]bool{inView: true, fromHeard: true, asked: true}, Up: map[int64]bool{up: true}}
	missed, grow, err := budget.Retells(ctx, s.DB, 9, v)
	if err != nil {
		t.Fatal(err)
	}
	if missed != 1 || grow != 1 {
		t.Fatalf("re-tells read as %d missed and %d one step up, want 1 and 1", missed, grow)
	}
}

// TP-06 through the loop: the owner telling again a line the request showed is a miss
// charged to the model that read it.
func TestRetellInViewIsMissed(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}})
	k.Say("the code for the north gate is 4417")
	k.Say("the code for the north gate is 4417")
	var st string
	k.S.DB.QueryRow(`SELECT state FROM budget WHERE model=?`, k.Route.Model.ID).Scan(&st)
	if !strings.Contains(st, `"missed":1`) {
		t.Fatalf("the re-tell of a line in the tail was not read as a miss: %q", st)
	}
	k.Say("thanks")
	k.S.DB.QueryRow(`SELECT state FROM budget WHERE model=?`, k.Route.Model.ID).Scan(&st)
	if !strings.Contains(st, `"k0":1`) {
		t.Fatalf("the miss did not reach the start rate at the next opening: %q", st)
	}
}

// TP-06: a line a strata band showed is in view as much as one in the tail; told again,
// it is the model's miss. The record of what each band shows is the one strikes read too.
// The fact's sheet is folded into the recent band and the loop restarts with its tail
// past it, so only the band shows it.
func TestRetellInStrataIsMissed(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}})
	k.Say("the code for the north gate is 4417")
	k.Say("and the gravel comes on tuesday")
	k.L.A.Merge(ctx, k.Route.Model.ID, 200000, 0, 0, false, []int64{1}, 3)
	k.S.SetSetting(ctx, "tail_from", "2")
	k.Restart()
	if _, recent := k.L.A.Bands(ctx); !strings.Contains(string(recent), ">the code for the north gate is 4417</line>") {
		t.Fatalf("the recent band does not show the fact: %s", recent)
	}
	k.Say("the code for the north gate is 4417")
	var st string
	k.S.DB.QueryRow(`SELECT state FROM budget WHERE model=?`, k.Route.Model.ID).Scan(&st)
	if !strings.Contains(st, `"missed":1`) {
		t.Fatalf("the re-tell of a line the recent band showed was not read as a miss: %q", st)
	}
}

// TP-06 through the loop: a line the window dropped that one step up would have kept,
// told again, grows B a step at the next opening. The line is a tool's reading (readings
// hold no strata place), and the fold that dropped it would not have been needed one step
// up.
func TestRetellOneStepUpGrows(t *testing.T) {
	k, fact := upKit(t)
	k.Say(fact)
	k.Say("thanks")
	if b := bFor(k.S, k.Route.Model.ID); b != 16000+core.Defaults.BudgetStep {
		t.Fatalf("a re-tell one step up left B at %d; the next exchange opened under it", b)
	}
}

// upKit is a store at B = 16K whose first fold dropped a tool's line one step up would
// have kept, and that line.
func upKit(t *testing.T) (*kit.Kit, string) {
	fact := "North gate code: 4417." // no word the padding or the agent writes, so no beam lights it
	gate := tools.Func{
		D: models.Tool{Name: "gate", Description: "Read the gate's card.", Schema: tools.Schema(nil, map[string][2]string{})},
		C: tools.Read, R: true,
		RunFunc: func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Reading: []byte(fact)}, nil
		},
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: "read the gate card", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "gate", Input: json.RawMessage(`{}`)}}}},
	}, Default: &model.Reply{Text: "noted"}}, gate)
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 16000)`, k.Route.Model.ID)
	k.Say("read the gate card")
	for i := 0; i < 60 && !strings.Contains(k.S.Setting(ctx, "strata"), `"merges":1`); i++ {
		k.Say(long(i))
	}
	var st struct {
		Margin struct{ Deep, Recent, Tail []int64 }
	}
	json.Unmarshal([]byte(k.S.Setting(ctx, "strata")), &st)
	var told int64
	k.S.DB.QueryRow(`SELECT id FROM fragments WHERE writer='tool' ORDER BY id LIMIT 1`).Scan(&told)
	inMargin := false
	for _, id := range append(append(st.Margin.Deep, st.Margin.Recent...), st.Margin.Tail...) {
		inMargin = inMargin || id == told
	}
	if !inMargin {
		t.Fatalf("the gate card's line %d is not one step up after the first fold: %+v", told, st.Margin)
	}
	return k, fact
}

// G300, n.assemble D45: only a line of an owner's message from the phone is read as a
// re-tell. The door telling again a line in view, or one one step up would have shown,
// moves nothing: no miss reaches the start rate and B does not grow at the next opening;
// the phone telling the same lines again moves both.
func TestDoorRetellMovesNoBudget(t *testing.T) {
	k0 := func(k *kit.Kit) int {
		var st string
		k.S.DB.QueryRow(`SELECT state FROM budget WHERE model=?`, k.Route.Model.ID).Scan(&st)
		var v struct{ K0 int }
		json.Unmarshal([]byte(st), &v)
		return v.K0
	}
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}})
	door := k.OpenDoor()
	k.Say("the code for the north gate is 4417")
	k.DoorSay(door, "the code for the north gate is 4417")
	k.Say("thanks")
	if n := k0(k); n != 0 {
		t.Fatalf("the door telling again a line in view reached the start rate as %d misses, want 0", n)
	}
	k.Say("the code for the north gate is 4417")
	k.Say("thanks")
	if n := k0(k); n != 1 {
		t.Fatalf("the phone telling again a line in view reached the start rate as %d misses, want 1", n)
	}

	k, fact := upKit(t)
	k.DoorSay(k.OpenDoor(), fact)
	k.Say("thanks")
	if b := bFor(k.S, k.Route.Model.ID); b != 16000 {
		t.Fatalf("the door telling again a line one step up moved B to %d, want 16000", b)
	}
	k, fact = upKit(t)
	k.Say(fact)
	k.Say("thanks")
	if b := bFor(k.S, k.Route.Model.ID); b != 16000+core.Defaults.BudgetStep {
		t.Fatalf("the phone telling again a line one step up left B at %d, want %d", b, 16000+core.Defaults.BudgetStep)
	}
}

// What a request showed is what it carries: every line its turn records as shown by the
// spotlight is a line the request wrote (a lit line, or a line of the exchange one brought
// back), so a re-tell is never read as a miss of a line the spotlight's cap left out.
func TestShownIsWritten(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}})
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 8000)`, k.Route.Model.ID)
	for i := 0; i < 30; i++ { // lit lines long enough that the spotlight's cap leaves some out
		k.Say(fmt.Sprintf("the culvert at the %s field drains toward the %s ditch past post %d, under the lane, through the hedge gap, along the willow row and out past the stone wall into the low meadow", []string{"north", "south", "east", "west"}[i%4], []string{"long", "short", "old"}[i%3], i))
	}
	for i := 0; i < 30; i++ { // folds the culvert lines out of the tail, where the lamp reaches them
		k.Say(long(i))
	}
	k.Say("which way does the culvert drain")
	reqs := k.Requests()
	last := reqs[len(reqs)-1]
	var turn int64
	var shown string
	k.S.DB.QueryRow(`SELECT id, shown FROM turns ORDER BY id DESC LIMIT 1`).Scan(&turn, &shown)
	var ids []int64
	json.Unmarshal([]byte(shown), &ids)
	if len(ids) == 0 {
		t.Fatal("the spotlight showed no lit line")
	}
	for _, id := range ids {
		var tn int64
		var start, stop int
		k.S.DB.QueryRow(`SELECT turn, start, stop FROM fragments WHERE id=?`, id).Scan(&tn, &start, &stop)
		b, _ := k.S.TurnBytes(ctx, tn)
		carried := false
		for _, m := range regexp.MustCompile(fmt.Sprintf(`(?s)<(?:lit|line|call) [^>]*\bturn="%d"[^>]*>(.*?)</(?:lit|line|call)>`, tn)).FindAllStringSubmatch(lastSpotlight(last), -1) {
			carried = carried || strings.Contains(m[1], string(b[start:stop]))
		}
		if !carried {
			t.Fatalf("turn %d records line %d as shown, but its request carries no such line", turn, id)
		}
	}
}

// TP-T7: the budget controller reads nothing overheard: it imports no part that holds the
// underlay, and names no overheard table or column but the thread's own heard_opened mark.
func TestControllerReadsNoUnderlay(t *testing.T) {
	fs := token.NewFileSet()
	pkgs, err := parser.ParseDir(fs, "../../server/budget", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pkgs {
		for name, f := range p.Files {
			for _, im := range f.Imports {
				path, _ := strconv.Unquote(im.Path.Value)
				for _, bad := range []string{"underlay", "audio", "feeds", "speech", "api"} {
					if strings.HasSuffix(path, "/server/"+bad) {
						t.Fatalf("%s imports %s", name, path)
					}
				}
			}
			ast.Inspect(f, func(n ast.Node) bool {
				var s string
				switch x := n.(type) {
				case *ast.BasicLit:
					s = x.Value
				case *ast.Ident:
					s = x.Name
				default:
					return true
				}
				if strings.Contains(strings.ToLower(strings.ReplaceAll(s, "heard_opened", "")), "heard") {
					t.Fatalf("%s names %q", name, s)
				}
				return true
			})
		}
	}
}

// TP-08 and TP-T4: an opening request whose newest sheet alone passes what B leaves keeps
// the newest sheet (it never folds) and still stays within B: the oversized reading in it
// fills to the line, as byte-exact spans of the sealed reading with gap markers counted
// by the harness.
func TestOversizedNewestSheetFillsToLine(t *testing.T) {
	var big bytes.Buffer
	for i := 0; i < 700; i++ {
		fmt.Fprintf(&big, "log line %d: the pump at station %d reported pressure nominal\n", i, i%37)
	}
	dump := tools.Func{
		D: models.Tool{Name: "dump", Description: "Dump the log.", Schema: tools.Schema(nil, map[string][2]string{})},
		C: tools.Read, R: true,
		RunFunc: func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Reading: big.Bytes()}, nil
		},
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: "dump the log", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "dump", Input: json.RawMessage(`{}`)}}}},
		{Reply: &model.Reply{Text: "The pumps are nominal."}},
	}, Default: &model.Reply{Text: "noted"}}, dump)
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 8000)`, k.Route.Model.ID)
	k.Say("dump the log")
	k.Say("anything odd in it")
	reqs := k.Requests()
	last := reqs[len(reqs)-1]
	B := bFor(k.S, k.Route.Model.ID)
	if n := count(t, k, last); n > B {
		t.Fatalf("the opening request after the oversized reading counted %d tokens, B is %d", n, B)
	}
	var m struct {
		Messages []struct {
			Content []struct {
				Type    string          `json:"type"`
				Content json.RawMessage `json:"content"`
			} `json:"content"`
		} `json:"messages"`
	}
	json.Unmarshal(last, &m)
	var result string
	for _, msg := range m.Messages {
		for _, c := range msg.Content {
			if c.Type == "tool_result" {
				var s string
				if json.Unmarshal(c.Content, &s) != nil {
					var ps []struct{ Text string }
					json.Unmarshal(c.Content, &ps)
					for _, p := range ps {
						s += p.Text
					}
				}
				result = s
			}
		}
	}
	if result == "" {
		t.Fatal("the newest sheet's reading left the request: the newest sheet folded")
	}
	if !strings.Contains(result, `<harness kind="gap"`) {
		t.Fatal("the reading was sent whole")
	}
	for _, piece := range strings.Split(result, "\n") {
		if piece == "" || strings.HasPrefix(piece, `<harness kind="gap"`) {
			continue
		}
		if !bytes.Contains(big.Bytes(), []byte(piece)) {
			t.Fatalf("%q is not a span of the reading", piece)
		}
	}
}

// TP-T4: none exceeds the ceiling: an exchange that reaches it folds what came before it
// and its readings fill to the line, and the exchange goes on.
func TestExchangeAtCeilingFolds(t *testing.T) {
	var chunk bytes.Buffer
	for i := 0; i < 150; i++ {
		fmt.Fprintf(&chunk, "row %d: the culvert sensor reads dry\n", i)
	}
	read := tools.Func{
		D: models.Tool{Name: "read", Description: "Read rows.", Schema: tools.Schema([]string{"n"}, map[string][2]string{"n": {"string", "which"}})},
		C: tools.Read, R: true,
		RunFunc: func(_ context.Context, in json.RawMessage) (tools.Result, error) {
			return tools.Result{Reading: append(append([]byte{}, in...), chunk.Bytes()...)}, nil
		},
	}
	var steps []*model.Step
	for i := 0; i < 12; i++ {
		steps = append(steps, &model.Step{Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "read", Input: json.RawMessage(fmt.Sprintf(`{"n":"%d"}`, i))}}}})
	}
	steps = append(steps, &model.Step{Reply: &model.Reply{Text: "All dry."}})
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}}, read)
	// A model whose context is 15K: its ceiling.
	rt := k.Route
	rt.Model.Context = 15000
	rs, _ := json.Marshal([]models.Route{rt})
	k.S.SetSetting(ctx, "routes", string(rs))
	for i := 0; i < 6; i++ {
		k.Say(long(i))
	}
	k.Model.SetScript(model.Script{Steps: steps, Default: &model.Reply{Text: "noted"}})
	before := len(k.Requests())
	k.Say("read all the rows")
	reqs := k.Requests()[before:]
	if len(reqs) != 13 {
		t.Fatalf("the exchange sent %d requests, want 13: it stopped at the ceiling", len(reqs))
	}
	// Every request leaves its reply room within what the model takes (G124): never 0, and
	// with the request never past the context limit nor past the output cap.
	for i, r := range reqs {
		var m struct {
			MaxTokens int `json:"max_tokens"`
		}
		json.Unmarshal(r, &m)
		n := count(t, k, r)
		if n > 15000 {
			t.Fatalf("request %d of the exchange counted %d tokens, the ceiling is 15000", i, n)
		}
		if m.MaxTokens < 1 || n+m.MaxTokens > 15000 || m.MaxTokens > rt.Model.MaxOut {
			t.Fatalf("request %d of %d tokens left its reply %d tokens, within a context of 15000 and an output cap of %d", i, n, m.MaxTokens, rt.Model.MaxOut)
		}
	}
}
