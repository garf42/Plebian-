package loop_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// stuck is a change-making call that never returns: the server dies while it runs.
type stuck struct {
	mu   sync.Mutex
	runs int
}

func (s *stuck) Def() models.Tool {
	return models.Tool{Name: "post_order", Description: "post", Schema: tools.Schema(nil, map[string][2]string{"qty": {"integer", "qty"}})}
}
func (s *stuck) Class(json.RawMessage) tools.Class { return tools.Local }
func (s *stuck) ReachesOut(json.RawMessage) bool   { return false }
func (s *stuck) Run(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
	s.mu.Lock()
	s.runs++
	s.mu.Unlock()
	<-ctx.Done()
	select {} // the process is gone; nothing returns
}

// D4 (n.loop), AG-06: a change-making call interrupted mid-run is reported to the agent
// as interrupted after the restart and never re-run on its own.
func TestInterruptedNotRerun(t *testing.T) {
	st := &stuck{}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("post_order", `{"qty":2}`),
		{Match: "interrupted", Reply: &model.Reply{Text: "It was interrupted; I did not post it again."}},
	}}, st)
	go k.Say("post the weekly order")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st.mu.Lock()
		n := st.runs
		st.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	k.Restart() // the old loop is abandoned mid-call, as kill -9 leaves it
	k.Run()
	st.mu.Lock()
	runs := st.runs
	st.mu.Unlock()
	if runs != 1 {
		t.Fatalf("the interrupted call ran %d times", runs)
	}
	var reported bool
	for _, r := range k.Requests() {
		if strings.Contains(string(r), "interrupted: the server stopped while this call was running") {
			reported = true
		}
	}
	if !reported {
		t.Fatal("the interruption was not reported to the agent")
	}
}

// hangs is a read that never returns on port 8080 (the server dies while it runs) and
// answers at once on any other port.
type hangs struct{ started chan struct{} }

func (h *hangs) Def() models.Tool {
	return models.Tool{Name: "probe", Description: "probe", Schema: tools.Schema(nil, map[string][2]string{"x": {"string", "x"}})}
}
func (*hangs) Class(json.RawMessage) tools.Class { return tools.Read }
func (*hangs) ReachesOut(json.RawMessage) bool   { return false }
func (h *hangs) Run(ctx context.Context, in json.RawMessage) (tools.Result, error) {
	if !strings.Contains(string(in), "8080") {
		return tools.Result{Reading: []byte("open")}, nil
	}
	h.started <- struct{}{}
	<-ctx.Done()
	select {} // the process is gone; nothing returns
}

// TP-07 tool results, AG-06, n.loop D96: a call the server stopped while it ran (as a call,
// or as a job) is read by its interrupted reading, which learn counts like any other; when
// the owner's next word leads the agent to run its step with other arguments, k credits
// that reading as having come before the redo, so readings n counted and k never could
// do not teach an interruption as no failure.
func TestInterruptedRedoneCredits(t *testing.T) {
	for _, job := range []bool{false, true} {
		t.Run(map[bool]string{false: "call", true: "job"}[job], func(t *testing.T) {
			h := &hangs{started: make(chan struct{}, 2)}
			k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
				call("probe", `{"x":"port 8080"}`),
				{Match: `job 1: still running`, Reply: &model.Reply{Text: "Probing."}},
				{Match: `kind="landing"`, Reply: &model.Reply{Text: "Noted."}},
				{Match: `interrupted`, Reply: &model.Reply{Text: "It was interrupted."}},
				{Match: `the other port`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "probe", Input: json.RawMessage(`{"x":"port 8081"}`)}}}},
			}, Default: &model.Reply{Text: "Done."}}, h)
			if job {
				k.Post("probe the port")
				k.Clock.Advance(2 * time.Minute)
				go func() { <-h.started; k.L.Enqueue(ctx, "landing", "rows:\nlit: question 1") }()
				k.Run()
				if jobState(k, "1") != "running" {
					t.Fatalf("job 1 is %q", jobState(k, "1"))
				}
			} else {
				go k.Say("probe the port")
				select {
				case <-h.started:
				case <-time.After(10 * time.Second):
					t.Fatal("the probe never ran")
				}
			}
			k.Restart() // the old loop is abandoned mid-call, as kill -9 leaves it
			k.Clock.Advance(2 * time.Minute)
			k.Run()
			if n, r := counts(k, "probe port", "exit -1"); n != 1 || r != 0 {
				t.Fatalf("the interrupted reading settled: exit -1 counts n=%d k=%d: want 1 and 0", n, r)
			}
			k.Say("try the other port")
			if n, r := counts(k, "probe port", "exit -1"); n != 1 || r != 1 {
				t.Fatalf("the interrupted call redone on the owner's word: exit -1 counts n=%d k=%d: want 1 and 1 (its reading came before the redo)", n, r)
			}
		})
	}
}
