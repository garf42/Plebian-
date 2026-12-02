package loop_test

import (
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
