package api_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"plebian/server/api"
	"plebian/tests/fixtures/model"
)

// n.api D35: a door's owner message and the agent's replies in its exchange carry
// "via":"door" in the message event, the thread and the day page; a phone's carry no via.
// Door replies are never pushed (notify false).
func TestDoorMessagesCarryVia(t *testing.T) {
	p := pairedServer(t, api.Hooks{})
	if err := p.k.Model.SetScript(model.Script{Default: &model.Reply{Text: "Noted."}}); err != nil {
		t.Fatal(err)
	}
	if code, _ := p.do("POST", "/v1/messages", `{"client_msg_id":"c1","text":"the pump is back on","sent_at":"2026-11-27T15:00:00Z"}`, false); code != 200 {
		t.Fatalf("a phone message answered %d", code)
	}
	p.k.Clock.Advance(2 * time.Minute)
	p.k.Run()
	door := p.k.OpenDoor()
	p.k.DoorSay(door, "what did I say about the pump")

	type msg struct{ from, text, via string }
	read := func(where string, evs []any) []msg {
		var out []msg
		for _, e := range evs {
			e := e.(map[string]any)
			if e["type"] != "message" {
				continue
			}
			via, _ := e["via"].(string)
			if v, ok := e["via"]; ok && via != "door" {
				t.Fatalf("%s: via %v", where, v)
			}
			out = append(out, msg{e["from"].(string), e["text"].(string), via})
			if e["from"] == "agent" && via == "door" && e["notify"] != false {
				t.Fatalf("%s: a door reply is pushed: notify %v", where, e["notify"])
			}
		}
		return out
	}
	want := []msg{{"owner", "the pump is back on", ""}, {"agent", "Noted.", ""}, {"owner", "what did I say about the pump", "door"}, {"agent", "Noted.", "door"}}
	check := func(where string, got []msg) {
		if len(got) != len(want) {
			t.Fatalf("%s: %v, want %v", where, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: %v, want %v", where, got, want)
			}
		}
	}

	_, th := p.do("GET", "/v1/thread", "", false)
	check("thread", read("thread", th["events"].([]any)))
	_, day := p.do("GET", "/v1/days/2026-11-27", "", false)
	check("day page", read("day page", day["thread"].([]any)))
	evs, err := p.k.S.EventsAfter(context.Background(), 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	var raw []any
	for _, e := range evs {
		var m map[string]any
		json.Unmarshal(e.Body, &m)
		if m == nil {
			continue
		}
		m["type"] = e.Type
		raw = append(raw, m)
	}
	check("message events", read("message events", raw))
}
