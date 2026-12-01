package assemble_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"plebian/server/models"
	"plebian/server/store"
	"plebian/server/tools"
	"plebian/server/underlay"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// mailer is an outside change: drafted until the owner's word runs it.
type mailer struct{}

func (mailer) Def() models.Tool {
	return models.Tool{Name: "mail_send", Description: "send", Schema: tools.Schema([]string{"to"}, map[string][2]string{"to": {"string", "to"}, "body": {"string", "body"}})}
}
func (mailer) Class(json.RawMessage) tools.Class { return tools.Outside }
func (mailer) ReachesOut(json.RawMessage) bool   { return true }
func (mailer) Run(context.Context, json.RawMessage) (tools.Result, error) {
	return tools.Result{Reading: []byte("sent")}, nil
}

// calls is a reply making these calls, each {name, input}.
func calls(cs ...[2]string) *model.Step {
	r := &model.Reply{}
	for _, c := range cs {
		r.ToolCalls = append(r.ToolCalls, model.ToolCall{Name: c[0], Input: json.RawMessage(c[1])})
	}
	return &model.Step{Reply: r}
}

func says(s string) *model.Step { return &model.Step{Reply: &model.Reply{Text: s}} }

// TP-04: a message too short to match anything (here nothing through the question it
// answers either) is read through what was last heard, matched as the owner's words are.
// What was last heard is the newest stretch by wall time: offline audio of the garden hose
// that syncs late, after the talk of coffee filters, was heard earlier.
func TestFollowedThroughHeard(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		calls([2]string{"order", `{"x":"coffee filters"}`}), says("Ordered the coffee filters."),
		calls([2]string{"hose", `{"x":"garden hose"}`}), says("Hose patched."),
	}, Default: &model.Reply{Text: "ok"}}, works{"order"}, works{"hose"})
	k.Say("order more coffee filters for the kitchen")
	k.Say("fix the garden hose by the shed")
	now := k.Clock.Now()
	heard := func(at time.Time, text string) {
		stamp := at.UTC().Format(time.RFC3339Nano)
		row := underlay.Row{Source: "talk", Lines: []underlay.Line{{Speaker: "voice 1", At: stamp, Text: text}}}
		if _, err := k.S.AddHeard(ctx, store.HeardRow{Source: "talk", At: stamp, End: at.Add(time.Minute).UTC().Format(time.RFC3339Nano),
			Bytes: row.Bytes(), Landed: now.UTC().Format(time.RFC3339Nano)}); err != nil {
			t.Fatal(err)
		}
	}
	heard(now.Add(-time.Minute), "we need more coffee filters for the kitchen")
	heard(now.Add(-30*time.Minute), "the garden hose by the shed leaks again") // lands late
	k.Say("do it")
	reqs := k.Requests()
	s := lastSpotlight(reqs[len(reqs)-1])
	if !strings.Contains(s, `<followed tool="order" n="1" worked="1" of="1" season="1" turn="1">{"x":"coffee filters"}</followed>`) || strings.Contains(s, `tool="hose"`) {
		t.Fatalf("what followed \"do it\", read through what was last heard: %s", s)
	}
}

// TP-04: a clock turn is read through that window's past runs: the exchanges that held
// the morning runs of the meter log bring back the meter and the log; the log the owner
// asked for one evening with an alert is another window's run, and the alert stays out.
func TestFollowedOnClockTurn(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		calls([2]string{"meter", `{"x":"water meter"}`}, [2]string{"log", `{"x":"meter reading"}`}), says("done"),
		calls([2]string{"meter", `{"x":"water meter"}`}, [2]string{"log", `{"x":"meter reading"}`}), says("done"),
		calls([2]string{"log", `{"x":"meter reading"}`}, [2]string{"alert", `{"x":"meter high"}`}), says("done"),
	}, Default: &model.Reply{Text: "done"}}, works{"meter"}, works{"log"}, works{"alert"})
	at := func(day, hour, min int) {
		if d := time.Date(2026, 11, 27+day, hour, min, 0, 0, time.UTC).Sub(k.Clock.Now()); d > 0 {
			k.Clock.Advance(d)
		}
		k.Run()
	}
	at(1, 7, 0)
	k.Say("please read the water meter and log it")
	at(2, 7, 0)
	k.Say("please read the water meter and log it")
	at(2, 18, 0)
	k.Say("log the meter and raise an alert if it is high")
	before := len(k.Requests())
	at(3, 7, 5) // the runs were at 7:02
	k.Run()
	reqs := k.Requests()
	if len(reqs) == before {
		t.Fatal("the clock opened no turn on the third morning")
	}
	var clock []string
	for _, r := range reqs[before:] {
		if strings.Contains(texts(r), "the owner asked for") {
			clock = append(clock, lastSpotlight(r))
		}
	}
	if len(clock) == 0 {
		t.Fatal("no clock turn's request")
	}
	for _, s := range clock {
		if !strings.Contains(s, `<followed tool="meter" n="2" worked="2" of="2" season="1"`) || !strings.Contains(s, `<followed tool="log" n="2" worked="2" of="2" season="1"`) || strings.Contains(s, `tool="alert"`) {
			t.Fatalf("what followed the clock turn, read through the window's past runs: %s", s)
		}
	}
}

// TP-04: a call that waited for the owner's reply (a question) shows the owner's last two
// replies; a step that did not wait shows none.
func TestFollowedWaitedShowsReplies(t *testing.T) {
	ask := [2]string{"ask", `{"question":"Which day suits the plumber?"}`}
	gauge := [2]string{"gauge", `{"x":"cabin"}`}
	var steps []*model.Step
	for i := 0; i < 3; i++ {
		steps = append(steps, calls(gauge, ask), says("Asked."), says("Booked."))
	}
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "ok"}}, works{"gauge"})
	for _, day := range []string{"Tuesday", "Wednesday", "Thursday"} {
		k.Say("plan the plumber visit for the cabin")
		k.Say(day)
	}
	k.Say("plan the plumber visit for the cabin")
	reqs := k.Requests()
	s := lastSpotlight(reqs[len(reqs)-1])
	i := strings.Index(s, `<followed tool="ask" n="3" worked="3" of="3" season="1"`)
	if i < 0 {
		t.Fatalf("no question in what followed: %s", s)
	}
	ask3 := s[i:]
	if j := strings.Index(ask3, "\n<followed"); j >= 0 {
		ask3 = ask3[:j]
	}
	if !strings.Contains(ask3, ">Wednesday</reply>\n<reply turn=") || !strings.HasSuffix(strings.TrimSpace(ask3), ">Thursday</reply>") || strings.Contains(ask3, "Tuesday") {
		t.Fatalf("the question's followed line does not show the owner's last two replies: %s", ask3)
	}
	g := strings.Index(s, `<followed tool="gauge"`)
	if g < 0 {
		t.Fatalf("no gauge in what followed: %s", s)
	}
	if line := s[g:]; strings.HasPrefix(line[strings.Index(line, "\n")+1:], "<reply") {
		t.Fatalf("a step that never waited shows replies: %s", s)
	}
}

// TP-04, TP-07: a draft shows its step's tally of drafts run as drafted, changed or
// turned down.
func TestFollowedDraftTally(t *testing.T) {
	in := `{"to":"accountant@example.com","body":"Invoice attached."}`
	send := [2]string{"mail_send", in}
	var steps []*model.Step
	for i := 0; i < 2; i++ {
		steps = append(steps, calls(send), says("Drafted."), calls(send), says("Sent."))
	}
	k := kit.New(t, "anthropic", model.Script{Steps: steps, Default: &model.Reply{Text: "ok"}}, mailer{})
	k.Say("send the invoice to the accountant")
	k.Say("yes send it")
	k.Say("send the invoice to the accountant")
	k.Say("go ahead")
	k.Say("send the invoice to the accountant")
	reqs := k.Requests()
	s := lastSpotlight(reqs[len(reqs)-1])
	if !strings.Contains(s, `<followed tool="mail_send" n="2" worked="2" of="2" season="1" turn="5" as_drafted="2" changed="0" turned_down="0">`+in+`</followed>`) {
		t.Fatalf("the draft's followed line does not carry its step's tally: %s", s)
	}
	if !strings.Contains(s, `>yes send it</reply>`) || !strings.Contains(s, `>go ahead</reply>`) {
		t.Fatalf("the draft's followed line does not show the owner's replies: %s", s)
	}
}

// TP-04, TP-07: a struck call shows what it was redone as: the next call of its step with
// other words, in the exchange the owner's next message opened; not a later one. A step
// whose wording is not struck shows no redo.
func TestFollowedRedoneAs(t *testing.T) {
	failing := [2]string{"portctl", `{"cmd":"restart via 8080 legacy socket"}`}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		calls(failing, [2]string{"valve", `{"x":"culvert"}`}), says("Refused."),
		calls([2]string{"portctl", `{"x":"restart 8443"}`}, [2]string{"valve", `{"x":"culvert pressure"}`}), says("Done."),
		calls([2]string{"portctl", `{"x":"restart 9000"}`}), says("Done."),
	}, Default: &model.Reply{Text: "ok"}}, portctl{}, works{"valve"})
	k.Say("restart the culvert pump now")
	k.Say("use the other port")
	k.Say("restart port nine thousand please")
	if !k.R.Struck(ctx, []byte(failing[1])) {
		t.Fatalf("the failed call's wording is not struck (τ %.3f)", k.R.Trust(ctx, []byte(failing[1])))
	}
	k.Say("restart the culvert pump now")
	reqs := k.Requests()
	s := lastSpotlight(reqs[len(reqs)-1])
	if !strings.Contains(s, `<followed tool="portctl" n="1" worked="0" of="1" season="1" turn="1">`+failing[1]+"</followed>\n"+`<redone turn="3">{"x":"restart 8443"}</redone>`) {
		t.Fatalf("the struck call does not show what it was redone as: %s", s)
	}
	if !strings.Contains(s, `<followed tool="valve" n="1" worked="1" of="1" season="1" turn="1">{"x":"culvert"}</followed>`+"\n<") || strings.Count(s, "<redone") != 1 {
		t.Fatalf("a step whose wording is not struck shows a redo: %s", s)
	}
}
