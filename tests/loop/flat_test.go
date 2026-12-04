package loop_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"plebian/server/core"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// TP-T16's two stores, as tests/store counts them: a thousand rows and a million.
const small, big = 1_000, 1_000_000

// answeredMessages writes n owner messages the loop has already answered, as the API and
// the loop leave them: two to a turn, ten seconds apart, a turn a minute (a million of
// them span the year before the kit's clock).
func answeredMessages(t *testing.T, k *kit.Kit, n int) {
	t.Helper()
	if _, err := k.S.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO owner_messages(device, client_msg_id, text, sent_at, received_at, turn)
SELECT 'kit', printf('old-%d', x), printf('how is the culvert holding up, day %d', x), at, at, (x+1)/2 FROM
  (SELECT x, strftime('%Y-%m-%dT%H:%M:%fZ', '2025-11-01', printf('+%d seconds', (x-1)/2*60 + (x-1)%2*10)) AS at FROM i)`, n); err != nil {
		t.Fatal(err)
	}
}

// n.loop D50: an idle pass, with nothing pending and no turn to take, reads the same few
// pages however many owner messages the loop has answered (a thousand on one store, a
// million on the other). The pass looks for the owner's messages not yet taken, the
// owner's usual gap between them and usual time to answer (the lead of a kept order's
// turn), and whether the owner answered a clock turn's run; a pass that finds any of
// them by reading every message ever answered grows with them (TP-08).
func TestIdlePassFlat(t *testing.T) {
	per := map[int]float64{}
	var walked float64
	for _, n := range []int{small, big} {
		k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
		answeredMessages(t, k, n)
		// A step the owner asked for, run again by a clock turn the owner has not answered,
		// and a kept order due next week: the clock reads both on every pass.
		if _, err := k.S.DB.Exec(`INSERT INTO step_runs(step, tool, at, opener, turn) VALUES
  ('run date', 'run', '2026-11-25T09:00:00Z', 'owner', 1), ('run date', 'run', '2026-11-26T09:00:00Z', 'clock', 2);
INSERT INTO loops(kind, text, opened_turn, due_at) VALUES('order', 'call the quarry about the gravel', 1, '2026-12-04T09:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		if err := k.L.Step(ctx); err != nil {
			t.Fatal(err)
		}
		before := kit.Pages(t, k.S)
		if err := k.L.Step(ctx); err != nil {
			t.Fatal(err)
		}
		per[n] = float64(kit.Pages(t, k.S) - before)
		if k.Turns() != 0 {
			t.Fatalf("an idle pass took %d turns", k.Turns())
		}
		if n == big {
			walked = kit.Walk(t, k.S, "owner_messages")
		}
	}
	kit.Flat(t, "an idle pass", per[small], per[big], small, big, walked)
}

// n.loop D52: a turn whose call is drafted reads the same pages however many drafts of
// that tool were shown and settled before it (a thousand on one store, a million on the
// other: run as drafted, turned down, drafted again). The turn looks for a waiting draft
// the call repeats, supersedes a waiting draft of the same call, and reads the waiting
// drafts the owner's reply may close and the release may close; any of them that finds
// the waiting drafts by reading every draft ever written grows with them.
func TestDraftFlat(t *testing.T) {
	const invoice = `{"to":"bob@example.test","body":"the culvert invoice"}`
	per := map[int]float64{}
	var walked float64
	for _, n := range []int{small, big} {
		k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
			{Match: `post bob the invoice`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(invoice)}}}},
			{Match: `drafted`, Reply: &model.Reply{Text: "Drafted."}},
		}, Default: &model.Reply{Text: "Nothing new."}}, &sends{})
		if _, err := k.S.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO drafts(turn, call_id, step, tool, call, payload, shown, state, shown_at, settled_turn)
SELECT x, printf('toolu_old_%d', x), 'mail_send bob@example.test', 'mail_send', CAST(? AS BLOB), CAST(? AS BLOB), ?,
  CASE x%3 WHEN 0 THEN 'ran' WHEN 1 THEN 'declined' ELSE 'superseded' END, '2025-11-01T00:00:00Z', x FROM i`, n, invoice, invoice, invoice); err != nil {
			t.Fatal(err)
		}
		before := kit.Pages(t, k.S)
		k.Say("post bob the invoice for the culvert")
		per[n] = float64(kit.Pages(t, k.S) - before)
		var waiting, newest int64
		k.S.DB.QueryRow(`SELECT COUNT(*), MAX(id) FROM drafts WHERE state='waiting'`).Scan(&waiting, &newest)
		if waiting != 1 || newest != int64(n)+1 {
			t.Fatalf("after %d settled drafts the call left %d waiting (newest %d), want the one it drafted", n, waiting, newest)
		}
		if n == big {
			walked = kit.Walk(t, k.S, "drafts")
		}
	}
	kit.Flat(t, "a turn that drafts a call", per[small], per[big], small, big, walked)
}

// TP-08, n.loop D51: the owner's usual gap between messages is the sleep pass's fit, read
// off one settings row: one sample for each message taken at a turn, the gap to the
// owner's next message when that came before the answer existed, else 0. An owner who
// writes in pairs, a second message ten seconds after the first gathered into one turn,
// has their next message taken ten seconds after it arrives once the sleep pass has run
// over the cold start's twenty messages; until it runs, the cold start's minute holds, and
// it still holds after a fit of one message fewer.
func TestUsualGapRefit(t *testing.T) {
	for _, c := range []struct {
		messages int
		median   time.Duration // the upper median: an odd count of pairs ends on a lone message
	}{{core.Defaults.ColdStart - 1, 0}, {core.Defaults.ColdStart, 10 * time.Second}} {
		k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
		answeredMessages(t, k, c.messages)
		k.Post("is the culvert holding")
		k.Clock.Advance(30 * time.Second)
		k.Run()
		if k.Turns() != 0 {
			t.Fatalf("before the sleep pass the message was taken 30 s after it arrived (%d turns), inside the cold start's minute", k.Turns())
		}
		if err := k.L.SleepPass(ctx); err != nil {
			t.Fatal(err)
		}
		k.Run()
		want := 0
		if c.messages >= core.Defaults.ColdStart {
			want = 1
		}
		if fit := k.S.Setting(ctx, "usual_gap"); k.Turns() != want || fit != fmt.Sprintf("%d %d", c.messages, int64(c.median)) {
			t.Fatalf("after the sleep pass (fit %q, want %d messages, median %v) the message 30 s old opened %d turns, want %d", fit, c.messages, c.median, k.Turns(), want)
		}
	}
	// One turn gathering 22 messages, written so the middle sample as written is not the
	// median: ten gaps of 5 s, ten of 40 s, then one of 12 s, and the last message, which
	// nothing followed (0). Their median is 12 s; their mean (21 s), longest, shortest and
	// middle-as-written (40 s) each differ from it.
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
	var gaps []time.Duration
	for i := 0; i < 10; i++ {
		gaps = append(gaps, 5*time.Second)
	}
	for i := 0; i < 10; i++ {
		gaps = append(gaps, 40*time.Second)
	}
	gaps = append(gaps, 12*time.Second, 0)
	at := k.Clock.Now().Add(-48 * time.Hour)
	for i, g := range gaps {
		ts := at.UTC().Format(time.RFC3339Nano)
		if _, err := k.S.DB.Exec(`INSERT INTO owner_messages(device, client_msg_id, text, sent_at, received_at, turn) VALUES('kit', ?, 'how is the culvert', ?, ?, 1)`, fmt.Sprintf("burst-%d", i), ts, ts); err != nil {
			t.Fatal(err)
		}
		at = at.Add(g)
	}
	if err := k.L.SleepPass(ctx); err != nil {
		t.Fatal(err)
	}
	if fit, want := k.S.Setting(ctx, "usual_gap"), fmt.Sprintf("%d %d", len(gaps), int64(12*time.Second)); fit != want {
		t.Fatalf("gaps of 5 s (10), 40 s (10), 12 s (1) and a last message nothing followed fit as %q, want their median: %q", fit, want)
	}
}

// TP-08, n.loop D108, D109, D110, D111: an owner who writes one message at a time, each
// answered before the next, teaches the sleep pass that nothing follows their messages:
// past the cold start's twenty, the fit is 0 and their next message is taken at the next
// step. The owner's time to answer the agent does not learn 0 with it: it is the cold
// start's minute until its own fit exists (the feeds' pacing, the models' retry window,
// a standing step's stop window and a kept order's lead read it).
func TestUsualGapSingleMessages(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
	for i := 0; i < core.Defaults.ColdStart; i++ {
		k.Say(fmt.Sprintf("is the culvert holding, check %d", i))
		k.Clock.Advance(5 * time.Minute)
	}
	if err := k.L.SleepPass(ctx); err != nil {
		t.Fatal(err)
	}
	before := k.Turns()
	k.Post("and the north gate")
	k.Run()
	if fit, want := k.S.Setting(ctx, "usual_gap"), fmt.Sprintf("%d 0", core.Defaults.ColdStart); k.Turns() != before+1 || fit != want {
		t.Fatalf("after %d single messages (fit %q, want %q) the next message opened %d turns at once, want 1", core.Defaults.ColdStart, fit, want, k.Turns()-before)
	}
	if u := k.L.Usual(ctx); u != core.Defaults.UsualGap {
		t.Fatalf("with the usual gap fit at 0 the owner's time to answer reads %v, want the cold start's %v", u, core.Defaults.UsualGap)
	}
}

// TP-08, n.loop D111, G197: a message the owner followed while its answer was still being
// made (here, the provider asking for 30 s) is followed though the follower opens a turn
// of its own: its gap counts, so the fit can rise past the pause in force.
func TestUsualGapFollowedWhileAnswering(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{{Error: &model.Fault{Status: 429, RetryAfterS: 30}}}, Default: &model.Reply{Text: "Noted."}})
	k.Post("is the culvert holding")
	k.Clock.Advance(core.Defaults.UsualGap)
	done := make(chan error, 1)
	go func() { done <- k.L.Step(ctx) }()
	kit.Until(t, 10*time.Second, "the turn waiting on the provider", func() bool { return k.Clock.Waiting() > 0 })
	k.Clock.Advance(10 * time.Second)
	k.Post("and the north gate")
	k.Clock.Advance(20 * time.Second)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	k.Clock.Advance(core.Defaults.UsualGap)
	k.Run()
	if k.Turns() != 2 {
		t.Fatalf("%d turns, want 2: the follower opens its own", k.Turns())
	}
	if err := k.L.SleepPass(ctx); err != nil {
		t.Fatal(err)
	}
	if fit, want := k.S.Setting(ctx, "usual_gap"), fmt.Sprintf("2 %d", int64(70*time.Second)); fit != want {
		t.Fatalf("a message followed 70 s later, before its answer existed, fits as %q, want %q", fit, want)
	}
}

// zeroFit stores the usual gap of an owner who never follows a message up (the sleep
// pass's fit of ColdStart messages, median 0): the gather pause is gone, and the owner's
// time to answer, which the stop window and a kept order's lead read, is not (D110).
func zeroFit(t *testing.T, k *kit.Kit) {
	t.Helper()
	if err := k.S.SetSetting(ctx, "usual_gap", fmt.Sprintf("%d 0", core.Defaults.ColdStart)); err != nil {
		t.Fatal(err)
	}
}

// TP-08, n.loop D51 (third form): the running loop calls the sleep pass, the loop's own
// refit of the usual gap first: a server that takes a turn and then stays idle SleepIdle
// has the usual gap written, with no test calling the pass itself.
func TestRunSleepsWhenIdle(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
	k.Post("is the culvert holding")
	k.Clock.Advance(2 * time.Minute)
	rctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { k.L.Run(rctx); close(done) }()
	defer func() { cancel(); <-done; k.L.Wait() }()
	waitFor := func(what func() string, ok func() bool) {
		for end := time.Now().Add(30 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("the running loop: %s", what())
			}
		}
	}
	waitFor(func() string { return "took no turn" }, func() bool { return k.Turns() == 1 })
	if fit := k.S.Setting(ctx, "usual_gap"); fit != "" {
		t.Fatalf("the usual gap was refit (%q) before the loop was idle %v", fit, core.Defaults.SleepIdle)
	}
	// The turn's row is written before the exchange ends and marks the loop active, so the
	// clock moves SleepIdle at a time until the pass has run, whenever the exchange ended.
	// The one message it took, which nothing followed: one sample, 0.
	want := "1 0"
	waitFor(func() string {
		return fmt.Sprintf("idle %v at a time after its turn, the usual gap reads %q, want %q", core.Defaults.SleepIdle, k.S.Setting(ctx, "usual_gap"), want)
	}, func() bool {
		if k.S.Setting(ctx, "usual_gap") == want {
			return true
		}
		k.Clock.Advance(core.Defaults.SleepIdle)
		return false
	})
}

// TP-08, n.loop D50: a standing step's stop window asks, as it wakes, whether the owner
// wrote since the call was announced; that reads the same pages however many owner
// messages the loop answered before (a thousand on one store, a million on the other).
func TestStopWindowFlat(t *testing.T) {
	const order = `{"to":"vendor@example.com","body":"weekly order"}`
	per := map[int]float64{}
	var walked float64
	for _, n := range []int{small, big} {
		sent := &sends{}
		k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{call("mail_send", order), say("It goes out after the stop window.")},
			Default: &model.Reply{Text: "Sent."}}, sent)
		answeredMessages(t, k, n)
		if err := k.L.Grant(ctx, "mail_send vendor@example.com", "test"); err != nil {
			t.Fatal(err)
		}
		k.Say("send the weekly order")
		before := kit.Pages(t, k.S)
		k.Clock.Advance(time.Minute + time.Second) // the cold start's usual time to answer
		k.L.Wait()
		per[n] = float64(kit.Pages(t, k.S) - before)
		if len(sent.sent()) != 1 {
			t.Fatalf("after its stop window the standing step ran %d times, want once", len(sent.sent()))
		}
		if n == big {
			walked = kit.Walk(t, k.S, "owner_messages")
		}
	}
	kit.Flat(t, "a standing step's stop window", per[small], per[big], small, big, walked)
}

// TP-08, n.loop D102: a call that becomes a job takes the next job's number off the end of
// the jobs, so the turn that starts one reads the same pages however many jobs there have
// been (a thousand on one store, a million on the other).
func TestJobStartFlat(t *testing.T) {
	const order = `{"to":"vendor@example.com","body":"weekly order"}`
	per := map[int]float64{}
	var walked float64
	for _, n := range []int{small, big} {
		k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{call("mail_send", order), say("It goes out after the stop window.")},
			Default: &model.Reply{Text: "Sent."}}, &sends{})
		if _, err := k.S.DB.Exec(`WITH RECURSIVE i(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM i WHERE x < ?)
INSERT INTO jobs(id, turn, call_id, opener, state, result, exit_code) SELECT x, 1000000000+x, 'call', 'owner', 'done', 'ok', 0 FROM i`, n); err != nil {
			t.Fatal(err)
		}
		if err := k.L.Grant(ctx, "mail_send vendor@example.com", "test"); err != nil {
			t.Fatal(err)
		}
		before := kit.Pages(t, k.S)
		k.Say("send the weekly order")
		per[n] = float64(kit.Pages(t, k.S) - before)
		if s := jobState(k, fmt.Sprint(n+1)); s == "" {
			t.Fatalf("no job %d started after %d before it", n+1, n)
		}
		if n == big {
			walked = kit.Walk(t, k.S, "jobs")
		}
	}
	kit.Flat(t, "a turn whose call becomes a job", per[small], per[big], small, big, walked)
}
