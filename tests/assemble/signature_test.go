package assemble_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// portctl fails on port 8080 and works on any other.
type portctl struct{}

func (portctl) Def() models.Tool {
	return models.Tool{Name: "portctl", Description: "portctl", Schema: tools.Schema(nil, map[string][2]string{"x": {"string", "x"}})}
}
func (portctl) Class(json.RawMessage) tools.Class { return tools.Read }
func (portctl) ReachesOut(json.RawMessage) bool   { return false }
func (portctl) Run(_ context.Context, in json.RawMessage) (tools.Result, error) {
	if bytes.Contains(in, []byte("8080")) {
		return tools.Result{Reading: []byte("connection refused"), Exit: 1}, nil
	}
	return tools.Result{Reading: []byte("restarted")}, nil
}

// merges is how many times the tail has folded into the strata.
func merges(k *kit.Kit) int {
	var st struct{ Merges int }
	json.Unmarshal([]byte(k.S.Setting(ctx, "strata")), &st)
	return st.Merges
}

// TP-02 step 9, TP-07 strikes (signature check), TP-03's worked example: a call with
// port 8080 failed and was redone on 8443, which worked, closing its redline. Once the
// call has left the tail, writing port 8080 again brings the failed call back struck,
// next to its redline, in the next request. Struck wording as common as the store's
// median word (pump, said all day) brings nothing back; the owner's words reusing 8080
// do; an open redline rides as an open loop and is not brought back a second time.
func TestSignatureCheck(t *testing.T) {
	text := func(s string) *model.Reply { return &model.Reply{Text: s} }
	call := func(x string) *model.Reply {
		return &model.Reply{ToolCalls: []model.ToolCall{{Name: "portctl", Input: json.RawMessage(`{"x":"` + x + `"}`)}}}
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `restart the culvert pump`, Reply: call("restart port 8080 pump")},
		{Match: `connection refused`, Reply: text("refused")},
		{Match: `which port failed`, Reply: text("port 8080 failed")},
		{Match: `try the other port`, Reply: call("restart port 8443")},
		{Match: `restarted`, Reply: text("done")},
		{Match: `what port does staging use`, Reply: text("Staging: copy the prod config, port 8080")},
	}, Default: text("noted")}, portctl{})
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 8000)`, k.Route.Model.ID)
	filler := func(i int) string {
		return strings.Repeat("the culvert pump and the gravel delivery need sorting before the frost ", 30) + " number " + string(rune('a'+i%26))
	}
	spot := func() string {
		reqs := k.Requests()
		return lastSpotlight(reqs[len(reqs)-1])
	}
	k.Say("restart the culvert pump")
	var failed int64
	k.S.DB.QueryRow(`SELECT turn FROM calls WHERE tool='portctl' ORDER BY turn LIMIT 1`).Scan(&failed)
	for i := 0; merges(k) == 0; i++ {
		if i == 40 {
			t.Fatal("the tail never folded")
		}
		k.Say(filler(i))
	}
	k.Say("which port failed")
	k.Say("noted")
	// The open loop carries its own <redline> (the reading, n.assemble D37); the signature
	// check's recall is a struck call and a <redline> naming when it closed.
	if s := spot(); !strings.Contains(s, `<open kind="redline"`) || strings.Contains(s, `<struck `) || strings.Contains(s, `closed="`) {
		t.Fatalf("with the redline open, the signature check brought it back besides the open loop: %s", s)
	}
	k.Say("try the other port")
	if err := k.R.ResampleCover(ctx); err != nil {
		t.Fatal(err)
	}
	if err := k.R.KeepMedianWord(ctx); err != nil { // the sleep pass
		t.Fatal(err)
	}
	k.Say("what port does staging use")
	k.Say("noted")
	struck := `<struck turn="` + itoa(failed) + `" who="agent" tool="portctl">{"x":"restart port 8080 pump"}</struck>` + "\n" + `<redline turn="`
	s := spot()
	if !strings.Contains(s, struck+itoa(failed+1)+`" closed="`) || !strings.Contains(s, "connection refused</redline>") {
		t.Fatalf("writing port 8080 again did not bring back the failed call struck beside its redline: %s", s)
	}
	// TP-T3: the redline is the reading the call failed with, a byte-exact span of its turn.
	red := s[strings.Index(s, "<redline "):]
	red = red[strings.Index(red, ">")+1 : strings.Index(red, "</redline>")]
	if b, err := k.S.TurnBytes(ctx, failed+1); err != nil || !bytes.Contains(b, []byte(red)) {
		t.Fatalf("the redline %q is not a span of turn %d", red, failed+1)
	}
	k.Say("is the pump still humming")
	if s := spot(); strings.Contains(s, "<redline ") {
		t.Fatalf("pump, as common as the median word, brought back the failed call: %s", s)
	}
	k.Say("does 8080 still refuse")
	if s := spot(); !strings.Contains(s, struck) {
		t.Fatalf("the owner's words reusing 8080 did not bring back the failed call: %s", s)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }
