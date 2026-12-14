package loop_test

import (
	"context"
	"testing"
	"time"

	"plebian/server/loop"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// running starts the loop's own cycle on a clock that stands still and stops it at the
// test's end.
func running(t *testing.T, k *kit.Kit) {
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { k.L.Run(rctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; k.L.Wait() })
}

// AG-01, n.loop D133: the wake holds one arrival and a step opens one exchange, so the
// running loop looks again after each exchange it opened: three inbounds queued on one wake
// (a landing, a question code raised and the week's sweep after one jump of the clock) are
// each opened, with no further arrival and no clock moving.
func TestQueuedInboundWaitsNoWake(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
	for _, in := range [][2]string{{"landing", "a text from the vendor"}, {"question", "the texts link has been silent"}, {"sweep", "This week's sweep."}} {
		if err := k.L.Enqueue(ctx, in[0], in[1]); err != nil {
			t.Fatal(err)
		}
	}
	running(t, k)
	deadline := time.Now().Add(20 * time.Second) // a test's bound on real time; the loop's clock stands still
	for k.Turns() < 3 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if k.Turns() != 3 {
		t.Fatalf("three inbounds queued on one wake: the running loop sealed %d turns, want each opened", k.Turns())
	}
}

// AG-01, AG-10, n.loop D134: an exchange that fails before its first sheet leaves its
// messages queued, and the loop asks them again at the next wake, once, never in a circle
// with the model that just failed them, however many messages wait.
func TestFailedExchangeAskedAgainOnlyAtAWake(t *testing.T) {
	var faults []*model.Step
	for i := 0; i < 40; i++ {
		faults = append(faults, &model.Step{Error: &model.Fault{Status: 401}})
	}
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}, Steps: faults})
	door := k.OpenDoor()
	for _, text := range []string{"what did Dale say about the culvert pipe", "and when is the gravel coming"} {
		if _, err := k.L.DoorMessage(ctx, door, text); err != nil { // it wakes nobody: Await does
			t.Fatal(err)
		}
	}
	running(t, k)
	asked := func(n int) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second) // a test's bound on real time
		for len(k.Requests()) < n && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		time.Sleep(500 * time.Millisecond) // real time in which a circling loop asks many times more
		if got := len(k.Requests()); got != n || k.Turns() != 0 {
			t.Fatalf("a model refusing every request, two door messages queued: %d requests and %d turns, want %d requests (one a wake) and none sealed", got, k.Turns(), n)
		}
	}
	asked(1)
	k.L.Wake()
	asked(2)
}

// AG-10, n.loop D135: messages open in arrival order, so a door message queued behind one
// whose exchange failed before its first sheet is not asked until that one is; whoever
// waits on it is told of that failure as the waiter on the failed one is, and both stay
// queued.
func TestWaiterBehindAFailedMessageIsTold(t *testing.T) {
	var faults []*model.Step
	for i := 0; i < 40; i++ {
		faults = append(faults, &model.Step{Error: &model.Fault{Status: 401}})
	}
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}, Steps: faults})
	door := k.OpenDoor()
	var rows []int64
	for _, text := range []string{"what did Dale say about the culvert pipe", "and when is the gravel coming"} {
		row, err := k.L.DoorMessage(ctx, door, text)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	type result struct {
		ex  loop.Exchange
		err error
	}
	got := make(chan result, 1)
	wctx, cancel := context.WithTimeout(ctx, 20*time.Second) // a test's bound on real time
	defer cancel()
	go func() {
		ex, err := k.L.Await(wctx, rows[1])
		got <- result{ex, err}
	}()
	running(t, k)
	r := <-got
	if r.err != nil || r.ex.Failed == nil || r.ex.Failed.Tool != "model" || r.ex.Failed.State != "failed" {
		t.Fatalf("a door message behind one the model refused: its waiter was told %+v (%v), want the model's failure", r.ex, r.err)
	}
	var queued int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM owner_messages WHERE turn IS NULL AND ended IS NULL`).Scan(&queued)
	if queued != 2 || k.Turns() != 0 {
		t.Fatalf("after the failure %d messages are queued and %d turns sealed, want both queued and none sealed", queued, k.Turns())
	}
}
