package recall_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"plebian/server/core"
	"plebian/server/models"
	"plebian/server/store"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/fixtures/year"
	"plebian/tests/kit"
)

// long skips a test that lives through a year or builds a million-turn store: it runs in
// .github/workflows/memory.yml, not on every push.
func long(t *testing.T) {
	t.Helper()
	if os.Getenv("PLEBIAN_TP_LONG") == "" {
		t.Skip("set PLEBIAN_TP_LONG=1 (the memory workflow does)")
	}
}

// standIn is the model for the year: deterministic, reading only the request it is sent
// and never missing what the request shows (gap G036). It answers a question from the
// fact when the fact's answer is anywhere in the request and asks for it otherwise; it
// writes a step's call with the words a redo once added when those words are anywhere in
// the request, and bare otherwise; after a failed call it redoes the call with the words
// the error names. Scripted (fromView false), it answers from the year alone, so two
// stores living the same events seal the same sheets.
type standIn struct {
	mu       sync.Mutex
	p        *model.Provider
	fromView bool
	ev       year.Event
	asked    bool
}

func (s *standIn) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/v1/messages") {
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
			reply := s.decide(body)
			s.p.SetScript(model.Script{Default: &reply})
		}
		h.ServeHTTP(w, r)
	})
}

// shown is every word the request carries: system rules, strata, tail, spotlight,
// inbound, call inputs and tool results; and the newest tool result, if the request
// answers a call.
func shown(body []byte) (all, result string, isResult bool) {
	var req struct {
		System   []struct{ Text string } `json:"system"`
		Messages []struct {
			Role    string            `json:"role"`
			Content []json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	json.Unmarshal(body, &req)
	var b strings.Builder
	for _, s := range req.System {
		b.WriteString(s.Text + "\n")
	}
	for i, m := range req.Messages {
		for _, c := range m.Content {
			var blk struct {
				Type    string          `json:"type"`
				Text    string          `json:"text"`
				Input   json.RawMessage `json:"input"`
				Content json.RawMessage `json:"content"`
			}
			json.Unmarshal(c, &blk)
			text := blk.Text
			switch blk.Type {
			case "tool_use":
				var in map[string]any
				json.Unmarshal(blk.Input, &in)
				for _, v := range in {
					if s, ok := v.(string); ok {
						text += s + " "
					}
				}
			case "tool_result":
				var s string
				if json.Unmarshal(blk.Content, &s) != nil {
					var parts []struct{ Text string }
					json.Unmarshal(blk.Content, &parts)
					for _, p := range parts {
						s += p.Text
					}
				}
				text = s
				if i == len(req.Messages)-1 {
					result, isResult = s, true
				}
			}
			b.WriteString(text + "\n")
		}
	}
	return b.String(), result, isResult
}

func callOf(command string) model.Reply {
	in, _ := json.Marshal(map[string]string{"command": command})
	return model.Reply{ToolCalls: []model.ToolCall{{Name: "run", Input: in}}}
}

func (s *standIn) decide(body []byte) model.Reply {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, result, isResult := shown(body)
	ev := s.ev
	sees := func(words string) bool { return strings.Contains(all, words) }
	switch {
	case isResult:
		if ev.Step != nil && strings.HasPrefix(result, "error:") && strings.Contains(result, ev.Step.Lesson) {
			return callOf(ev.Step.Bare + " " + ev.Step.Lesson) // a redo that adds the words the error names
		}
		return model.Reply{Text: "done"}
	case ev.Kind == year.Task:
		knows := !ev.First
		if s.fromView {
			knows = sees(ev.Step.Lesson)
		}
		if knows {
			return callOf(ev.Step.Bare + " " + ev.Step.Lesson)
		}
		return callOf(ev.Step.Bare)
	case ev.Kind == year.Probe:
		if !s.fromView || sees(ev.Fact.Answer) {
			return model.Reply{Text: ev.Fact.Tellings[0]}
		}
		s.asked = true
		return model.Reply{Text: year.Asked(ev.Fact)}
	case ev.Reply != "":
		return model.Reply{Text: ev.Reply}
	}
	return model.Reply{Text: "noted"}
}

// runTool runs the year's commands in the agent's workspace (a local change).
var runTool = tools.Func{
	D: models.Tool{Name: "run", Description: "Run a command in the workspace.", Schema: tools.Schema([]string{"command"}, map[string][2]string{"command": {"string", "the command line"}})},
	C: tools.Local,
	RunFunc: func(_ context.Context, in json.RawMessage) (tools.Result, error) {
		var a struct {
			Command string `json:"command"`
		}
		json.Unmarshal(in, &a)
		reading, ok := year.Run(a.Command)
		exit := 0
		if !ok {
			exit = 1
		}
		return tools.Result{Reading: []byte(reading), Exit: exit}, nil
	},
}

// life is one store living the year's events through the real loop and the stand-in.
type life struct {
	k       *kit.Kit
	s       *standIn
	start   time.Time
	retells int
	retold  []string                 // each re-tell: its day and the fact's topic
	cur     map[string]time.Duration // this event's time per stage, while one is timed
	slept   int                      // turns at the last sleep
}

// sleep runs recall's part of the sleep pass, as the loop's pass does every SleepTurns
// turns when the agent never idles: the covering zero point resampled, then the store's
// median word kept, which the lamp's reach reads. The kit wires no sleep pass and the
// grammar's Re-Pair does not run here (G094). It runs between events, never inside a
// timed one.
func (l *life) sleep(t testing.TB) {
	n := l.k.Turns()
	if n/core.Defaults.SleepTurns == l.slept/core.Defaults.SleepTurns {
		return
	}
	l.slept = n
	ctx := context.Background()
	if err := errors.Join(l.k.R.ResampleCover(ctx), l.k.R.KeepMedianWord(ctx)); err != nil {
		t.Errorf("the sleep pass at turn %d: %v", n, err)
	}
}

// newLife opens the store in dir with B pinned at its start (TP-06): neither life runs the
// budget controller, so both read the same B all year, as TP-T17's terms say ("a plain
// recent window of the same B"); window drops the assembler, leaving the loop's plain
// recent window.
func newLife(t testing.TB, dir string, fromView, window bool) *life {
	s := &standIn{fromView: fromView}
	k := kit.NewIn(t, dir, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}}, s.wrap, runTool)
	s.p = k.Model
	k.L.Budget = nil
	if window {
		k.L.A = nil
	}
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, ?) ON CONFLICT(model) DO UPDATE SET b=excluded.b`, k.Route.Model.ID, core.Defaults.BudgetStart)
	return &life{k: k, s: s, start: k.Clock.Now()}
}

// live sends one owner message on its day, and the owner's re-tell when the agent asked
// for what the message asked.
func (l *life) live(e year.Event) {
	if at := l.start.Add(time.Duration(e.Day) * 24 * time.Hour); l.k.Clock.Now().Before(at) {
		l.k.Clock.Advance(at.Sub(l.k.Clock.Now()))
	}
	l.say(e)
	l.s.mu.Lock()
	asked := l.s.asked
	l.s.asked = false
	l.s.mu.Unlock()
	if asked {
		l.retells++
		l.retold = append(l.retold, fmt.Sprintf("day %d %s", e.Day+1, e.Fact.Topic))
		r := year.Retold(e.Fact)
		r.Day = e.Day
		l.say(r)
	}
}

func (l *life) say(e year.Event) {
	l.s.mu.Lock()
	l.s.ev = e
	l.s.mu.Unlock()
	l.k.Say(e.Text)
	// The fixture keeps every request it is sent; a year of them would fill the memory.
	if resp, err := http.Post(strings.TrimSuffix(l.k.Route.Provider.BaseURL, "/anthropic")+"/control/reset", "application/json", nil); err == nil {
		resp.Body.Close()
	}
}

// struckRepeats counts, in turn order, calls of a step written without the words a redo
// of that step added (TP-07: a redo that adds words teaches the whole step; any call of
// it without them is struck until it works), and all calls of the year's steps. Each
// repeat is described: its turn and step, the words it lacked, how many failed calls of
// the step and lines holding those words its request showed (turns.shown: the lit lines
// and the signature check's recalls), and how many turns back the step last failed.
func struckRepeats(t testing.TB, s *store.Store) (repeats, calls int, why []string) {
	ctx := context.Background()
	type call struct {
		step  string
		words map[string]bool
		turn  int64
	}
	lesson := map[string][]string{}
	failed := map[string]call{}
	lastFailed := map[string]int64{}
	pending := map[string]call{}
	var n int64
	s.DB.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM turns`).Scan(&n)
	missing := func(c call) bool {
		for _, w := range lesson[c.step] {
			if !c.words[w] {
				return true
			}
		}
		return false
	}
	describe := func(c call) string {
		var js string
		var ids []int64
		s.DB.QueryRow(`SELECT shown FROM turns WHERE id=?`, c.turn).Scan(&js)
		json.Unmarshal([]byte(js), &ids)
		recalled, holding := 0, 0
		for _, id := range ids {
			var ft int64
			var start, stop int
			var kind string
			if s.DB.QueryRow(`SELECT turn, start, stop, kind FROM fragments WHERE id=?`, id).Scan(&ft, &start, &stop, &kind) != nil {
				continue
			}
			b, err := s.TurnBytes(ctx, ft)
			if err != nil || stop > len(b) {
				continue
			}
			text := string(b[start:stop])
			var red int
			if s.DB.QueryRow(`SELECT COUNT(*) FROM loops WHERE call_turn=? AND kind='redline'`, ft).Scan(&red); kind == core.PartCall && red > 0 && strings.Contains(text, `"`+c.step+" ") {
				recalled++
			}
			all := true
			for _, w := range lesson[c.step] {
				all = all && strings.Contains(text, w)
			}
			if all {
				holding++
			}
		}
		return fmt.Sprintf("turn %d %s without %q: shown %d failed calls of it, %d lines holding the words; it last failed %d turns back", c.turn, c.step, strings.Join(lesson[c.step], " "), recalled, holding, c.turn-lastFailed[c.step])
	}
	for i := int64(1); i <= n; i++ {
		sh, err := s.Turn(ctx, i)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range sh.Parts {
			switch p.Kind {
			case core.PartCall:
				id, tool, _ := strings.Cut(p.Meta, " ")
				var a struct {
					Command string `json:"command"`
				}
				if tool != "run" || json.Unmarshal(p.Text, &a) != nil || a.Command == "" {
					continue
				}
				f := strings.Fields(a.Command)
				c := call{step: f[0], words: map[string]bool{}, turn: i}
				for _, w := range f {
					c.words[w] = true
				}
				calls++
				if missing(c) {
					repeats++
					why = append(why, describe(c))
				}
				pending[id] = c
			case core.PartReading:
				f := strings.Fields(p.Meta)
				if len(f) < 2 {
					continue
				}
				c, ok := pending[f[0]]
				if !ok {
					continue
				}
				delete(pending, f[0])
				if f[1] != "0" {
					failed[c.step] = c
					lastFailed[c.step] = c.turn
					continue
				}
				if missing(c) {
					delete(lesson, c.step) // it worked without them: no longer struck
				}
				if prev, ok := failed[c.step]; ok {
					keeps := true
					for w := range prev.words {
						keeps = keeps && c.words[w]
					}
					var added []string
					for w := range c.words {
						if !prev.words[w] {
							added = append(added, w)
						}
					}
					if keeps && len(added) > 0 {
						lesson[c.step] = added
					}
				}
				delete(failed, c.step)
			}
		}
	}
	return repeats, calls, why
}
