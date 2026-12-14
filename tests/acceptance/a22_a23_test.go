package acceptance

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

// quotedLine is the line of the model's requests that quotes a heard line holding word with
// who and when (the lookup's rows beside its result, "<who> · <at>"), or "".
func quotedLine(h *H, word string) string {
	q := ""
	for _, r := range Requests(h.T, h.Fixtures["model:anthropic"]) {
		var body map[string]any
		json.Unmarshal(r.Body, &body)
		b, _ := json.Marshal(body)
		for _, ln := range strings.Split(strings.ReplaceAll(string(b), `\n`, "\n"), "\n") {
			if strings.Contains(strings.ToLower(ln), word) && strings.Contains(ln, " · ") {
				q = ln
			}
		}
	}
	return q
}

func init() {
	// A22: a heard fact asked through the door is answered with who said it and when; a
	// second ask that makes the agent redo a step with other arguments charges the first call
	// as failed.
	const first = "when is the gravel coming? I'm planning the yard week"
	const second = "no, how much gravel did they say?"
	type a22 struct {
		lineAt, speaker string
		answer, again   DoorCall
		errs            [2]error
		quoted          string
		firstCall       string // the first lookup's call id
		calls           int    // lookups the agent sent
		redo            string // redo outcomes charged to the first lookup, none a success
		redone          string // calls.redone of the first lookup
	}
	var st *a22
	register(Scenario{
		ID: "A22",
		Setup: func(t testing.TB) *H {
			st = &a22{}
			h := InstallSpeech(t)
			h.Fixtures["speech"] = StartFixture(t, "speech")
			// The second ask leads the agent to the same step (lookup, first word "gravel")
			// with other arguments: TP-07's redo.
			h.Model("anthropic", []map[string]any{
				{"match": "when is the gravel", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "lookup", "input": map[string]any{"words": "gravel wednesday"}}}}},
				{"match": "(?i)wednesday", "reply": map[string]any{"text": "Wednesday, the speaker said it this morning."}},
				{"match": "how much gravel", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "lookup", "input": map[string]any{"words": "gravel yards"}}}}},
				{"match": "(?i)yards", "reply": map[string]any{"text": "Fifteen yards."}},
			})
			return h
		},
		Drive: func(h *H) {
			at := h.Now().Add(-90 * time.Minute)
			h.Live(Speech(h.T, h.Fixtures["speech"], talk), 0, at)
			Until(3*time.Minute, func() bool { return len(h.Heard(at)) == 1 })
			for _, r := range h.Heard(at) {
				for _, l := range r.Lines {
					if strings.Contains(strings.ToLower(l.Text), "wednesday") {
						st.lineAt, st.speaker = l.At, l.Speaker
					}
				}
			}
			d, _ := h.OpenDoor()
			if d == nil {
				return
			}
			st.answer, st.errs[0] = d.Message(first)
			st.quoted = quotedLine(h, "wednesday")
			st.again, st.errs[1] = d.Message(second)
			rows, _ := h.StoreRows(`SELECT call_id FROM calls WHERE tool='lookup' ORDER BY turn, call_id`)
			st.calls = len(rows)
			if len(rows) > 0 {
				st.firstCall = fmt.Sprint(rows[0][0])
				st.redo = One(h.StoreRows(`SELECT COUNT(*) || ' ' || COALESCE(SUM(success), 0) FROM outcomes WHERE kind='redo' AND call_id=?`, st.firstCall))
				st.redone = One(h.StoreRows(`SELECT redone FROM calls WHERE tool='lookup' AND call_id=?`, st.firstCall))
			}
		},
		Assert: func(h *H, c *C) {
			c.Check("fact_heard", st.lineAt != "" && st.speaker != "", "no heard line held the fact")
			answered := st.errs[0] == nil && !st.answer.IsError && len(st.answer.Texts) == 1 && strings.HasPrefix(st.answer.Texts[0], "Wednesday")
			c.Check("answered_in_the_call", answered, "the door's call answered %q (error %v, isError %v)", st.answer.Texts, st.errs[0], st.answer.IsError)
			c.Check("who_and_when_in_view", answered && st.quoted != "" && st.speaker != "" && strings.Contains(st.quoted, st.speaker+" · "+st.lineAt), "answered %v; the request quoted %q; the line is %s at %s", answered, st.quoted, st.speaker, st.lineAt)
			again := st.errs[1] == nil && !st.again.IsError && strings.Join(st.again.Texts, "|") == "Fifteen yards."
			c.Check("redo_charged_first_call", again && st.calls == 2 && st.redo == "1 0" && st.redone == "1", "the second ask answered %q (error %v); %d lookups; the first (%s) charged redo outcomes (count, successes) %q, redone %q", st.again.Texts, st.errs[1], st.calls, st.firstCall, st.redo, st.redone)
		},
	})

	// A23: an unnamed voice's question answered through the door names the voice from then
	// on.
	type a23 struct {
		asked, questions int
		voice            int
		answer           DoorCall
		err              error
		third            HeardRow
	}
	var s23 *a23
	register(Scenario{
		ID: "A23",
		Setup: func(t testing.TB) *H {
			s23 = &a23{}
			h := InstallSpeech(t)
			h.Fixtures["speech"] = StartFixture(t, "speech")
			h.Model("anthropic", []map[string]any{
				{"match": "has no name", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "ask", "input": map[string]any{"question": "Whose voice is this?"}}}}},
				{"match": "asked", "reply": map[string]any{"text": "Whose voice is this?"}},
			})
			return h
		},
		Drive: func(h *H) {
			sp := h.Fixtures["speech"]
			at := h.Now().Add(-2 * time.Hour)
			h.Live(Speech(h.T, sp, talk), 0, at)
			Until(3*time.Minute, func() bool { return len(h.Heard(at)) == 1 })
			// The second stretch holds one voice only.
			h.Live(Speech(h.T, sp, []Line{talk[0], talk[2]}), 9000, at.Add(30*time.Minute))
			Until(3*time.Minute, func() bool { return len(h.Heard(at)) == 2 })
			Until(90*time.Second, func() bool { return len(AgentMessages(h.Today())) > 0 })
			re := regexp.MustCompile(`has no name: voice (\d+)`)
			asked := map[string]bool{}
			for _, r := range Requests(h.T, h.Fixtures["model:anthropic"]) {
				if q := r.Opened("question"); !asked[q] {
					if m := re.FindStringSubmatch(q); m != nil {
						asked[q] = true
						s23.asked++
						fmt.Sscan(m[1], &s23.voice)
					}
				}
			}
			var open struct{ Questions []struct{ ID, Text string } }
			h.Do("GET", "/v1/open", nil, &open, true)
			s23.questions = len(open.Questions)
			if s23.voice == 0 {
				return
			}
			// The answer comes through the door, in the caller's words for the owner: the model
			// points at them.
			post(h.T, h.Fixtures["model:anthropic"].URL("/control/script"), map[string]any{"steps": []map[string]any{
				{"match": "Dale", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "keep", "input": map[string]any{"words": "Dale", "voice": s23.voice}}}}},
				{"match": "named", "reply": map[string]any{"text": "Dale it is."}},
			}})
			d, _ := h.OpenDoor()
			if d == nil {
				return
			}
			s23.answer, s23.err = d.Message("that's Dale, he hauls the gravel; I'm sorting the yard contacts")
			third := at.Add(60 * time.Minute)
			h.Live(Speech(h.T, sp, []Line{talk[0], talk[2]}), 20000, third)
			Until(3*time.Minute, func() bool { return len(h.Heard(at)) == 3 })
			for _, r := range h.Heard(at) {
				if t, err := time.Parse(time.RFC3339Nano, r.At); err == nil && !t.Before(third) {
					s23.third = r
				}
			}
		},
		Assert: func(h *H, c *C) {
			c.Check("one_question", s23.asked == 1 && s23.questions == 1, "the harness asked %d times; %d questions open", s23.asked, s23.questions)
			c.Check("door_answer_names_voice", s23.err == nil && !s23.answer.IsError && strings.Join(s23.answer.Texts, "|") == "Dale it is.", "the door's call for voice %d answered %q (error %v, isError %v)", s23.voice, s23.answer.Texts, s23.err, s23.answer.IsError)
			c.Check("later_stretch_carries_name", len(s23.third.Lines) > 0 && s23.third.Speakers()["Dale"] && len(s23.third.Speakers()) == 1, "the third stretch's speakers %v", s23.third.Speakers())
		},
	})
}

func TestA22(t *testing.T) { Run(t, "A22") }
func TestA23(t *testing.T) { Run(t, "A23") }
