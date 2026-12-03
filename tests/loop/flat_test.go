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
// off one settings row. An owner who writes in bursts, a second message ten seconds after
// the first, gathered into one turn the cold start's twenty times over, has their next
// message taken ten seconds after it arrives once the sleep pass has run; until it runs,
// the cold start's minute holds, and it still holds after a fit of one gap fewer.
func TestUsualGapRefit(t *testing.T) {
	for _, gaps := range []int{core.Defaults.ColdStart - 1, core.Defaults.ColdStart} {
		k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
		answeredMessages(t, k, 2*gaps)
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
		if gaps >= core.Defaults.ColdStart {
			want = 1
		}
		if fit := k.S.Setting(ctx, "usual_gap"); k.Turns() != want || fit != fmt.Sprintf("%d %d", gaps, int64(10*time.Second)) {
			t.Fatalf("after the sleep pass (fit %q, want %d gaps of 10 s) the message 30 s old opened %d turns, want %d", fit, gaps, k.Turns(), want)
		}
	}
	// Gaps of three sizes in unequal counts, written so the middle one written is not the
	// median: ten of 5 s, ten of 40 s, then one of 12 s. Their median is 12 s; their mean
	// (22 s), longest, shortest and middle-as-written (40 s) each differ from it.
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
	var gaps []time.Duration
	for i := 0; i < 10; i++ {
		gaps = append(gaps, 5*time.Second)
	}
	for i := 0; i < 10; i++ {
		gaps = append(gaps, 40*time.Second)
	}
	gaps = append(gaps, 12*time.Second)
	at := k.Clock.Now().Add(-48 * time.Hour)
	for i, g := range gaps {
		for j, t0 := range []time.Time{at, at.Add(g)} {
			ts := t0.UTC().Format(time.RFC3339Nano)
			if _, err := k.S.DB.Exec(`INSERT INTO owner_messages(device, client_msg_id, text, sent_at, received_at, turn) VALUES('kit', ?, 'how is the culvert', ?, ?, ?)`, fmt.Sprintf("burst-%d-%d", i, j), ts, ts, i+1); err != nil {
				t.Fatal(err)
			}
		}
		at = at.Add(time.Hour)
	}
	if err := k.L.SleepPass(ctx); err != nil {
		t.Fatal(err)
	}
	if fit, want := k.S.Setting(ctx, "usual_gap"), fmt.Sprintf("%d %d", len(gaps), int64(12*time.Second)); fit != want {
		t.Fatalf("gaps of 5 s (10), 40 s (10) and 12 s (1) fit as %q, want their median: %q", fit, want)
	}
}

// TP-08, n.loop D51 (third form): the running loop calls the sleep pass, the loop's own
// refit of the usual gap first: a server that takes a turn and then stays idle SleepIdle
// has the usual gap written, with no test calling the pass itself.
func TestRunSleepsWhenIdle(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
	answeredMessages(t, k, 2*core.Defaults.ColdStart)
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
	want := fmt.Sprintf("%d %d", core.Defaults.ColdStart, int64(10*time.Second))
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
