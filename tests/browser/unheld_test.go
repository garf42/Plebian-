package browser_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"plebian/server/browser"
	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/fixtures/web"
	"plebian/tests/kit"
)

// D9 (n.browser), G011: a held draft the owner turns down no longer waits on the owner,
// so the loop says so (Loop.Unheld) and the browser fails what it held, unsent, and
// closes once nothing else needs it; until then the browser stays open and holds the
// loopback gate (G016), so every networked job is refused. Driven through the real loop
// and the real browser.
func TestTurnedDownHeldDraftClosesBrowser(t *testing.T) {
	node, cli := mcpCli(t)
	ctx := context.Background()
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Noted."}})
	e := &env{site: web.New("owner", "pw-fixture")}
	srv := httptest.NewServer(e.site.Handler())
	t.Cleanup(srv.Close)
	e.url = srv.URL
	var held []int64
	box := &browser.Box{Chrome: chrome(t), Node: node, MCPCli: cli, Profile: t.TempDir(),
		Draft: func(ctx context.Context, _ int64, reqs []browser.Request) (int64, error) {
			var shown []string
			for _, q := range reqs {
				shown = append(shown, q.Shown())
			}
			id, err := k.L.HeldDraft(ctx, strings.Join(shown, "\n\n"))
			e.mu.Lock()
			e.drafts = append(e.drafts, reqs)
			held = append(held, id)
			e.mu.Unlock()
			return id, err
		}}
	k.L.Unheld = box.Drop
	t.Cleanup(func() { // a failed run leaves no browser behind
		if g := box.Guard(); g != nil {
			e.mu.Lock()
			ids := append([]int64(nil), held...)
			e.mu.Unlock()
			for _, id := range ids {
				g.Drop(ctx, id)
			}
		}
		box.StopIfIdle()
	})
	k.Say("order a bag of gravel from the store")
	g, _, err := box.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	e.g = g
	e.visit(t)
	if d := e.click(t, "buy", true); len(d) != 1 || d[0].Method != "POST" {
		t.Fatalf("the order was not held: %+v", d)
	}
	// D12: a last action that held nothing, then the page's own POST once the task has
	// settled: no open action holds it, so no draft would ever show it; it is failed in the
	// page, not left held in a group no draft names.
	g.Step(ctx)
	g.Settle(ctx)
	if r := e.pageFetch(t, "after the task"); r != "failed" {
		t.Fatalf("the page's POST after the task settled: %s", r)
	}
	box.StopIfIdle()
	if box.Guard() == nil {
		t.Fatal("the browser closed while a request was held for the owner")
	}
	if r, err := tools.Loopback.Job(); !errors.Is(err, tools.ErrBrowserOpen) {
		if r != nil {
			r()
		}
		t.Fatalf("a networked job while the browser holds a request: %v", err)
	}
	k.Say("not those")
	var state string
	k.S.DB.QueryRow(`SELECT state FROM drafts WHERE tool='browser_send' ORDER BY id DESC LIMIT 1`).Scan(&state)
	if state != "declined" {
		t.Fatalf("the held draft is %q after the owner turned it down", state)
	}
	if box.Guard() != nil {
		t.Fatal("the browser stayed open after the owner turned the held draft down")
	}
	if n := e.count("POST", "/store/api/orders"); n != 0 {
		t.Fatalf("the turned-down order reached the site %d times", n)
	}
	kit.Until(t, 10*time.Second, "the loopback gate free once the browser exited", func() bool {
		r, err := tools.Loopback.Job()
		if err == nil {
			r()
		}
		return err == nil
	})
}

// heldMaker stands in for a browse task that left a request held: its run records the
// held draft, as the guard does, and reads as browse's reading does.
type heldMaker struct{ k **kit.Kit }

func (heldMaker) Def() models.Tool {
	return models.Tool{Name: "browse_stub", Description: "A browse task that holds an order.", Schema: tools.Schema(nil, map[string][2]string{})}
}
func (heldMaker) Class(json.RawMessage) tools.Class { return tools.Read }
func (heldMaker) ReachesOut(json.RawMessage) bool   { return false }
func (h heldMaker) Run(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
	id, err := (*h.k).L.HeldDraft(ctx, "POST https://shop.example/cart")
	if err != nil {
		return tools.Result{}, err
	}
	return tools.Result{Reading: []byte(fmt.Sprintf("held for the owner's word: draft %d (browser_send {\"held\": %d} sends it once the owner says so)", id, id))}, nil
}

// D10 (n.browser), G011: the agent repeating browser_send for a held draft in the same
// exchange drafts it again, superseding the first draft with one that carries the same
// held requests: the browser keeps them. Turned down, the repeat lets them go.
func TestRepeatedHeldDraftKeepsItsRequests(t *testing.T) {
	var k *kit.Kit
	var dropped []int64
	const first = 1 // the store's first draft
	k = kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: "buy a bag of gravel", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browse_stub", Input: json.RawMessage(`{}`)}}}},
		{Match: "held for the owner's word", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "browser_send", Input: json.RawMessage(fmt.Sprintf(`{"held": %d}`, first))}}}},
		{Match: "drafted", Reply: &model.Reply{Text: "The order waits for your word."}},
	}, Default: &model.Reply{Text: "Noted."}}, heldMaker{&k}, browser.Send{B: &browser.Box{}})
	k.L.Unheld = func(_ context.Context, n int64) { dropped = append(dropped, n) }
	k.Say("buy a bag of gravel from the store")
	var states []string
	rows, _ := k.S.DB.Query(`SELECT id || ' ' || state || ' ' || call FROM drafts WHERE tool='browser_send' ORDER BY id`)
	for rows.Next() {
		var s string
		rows.Scan(&s)
		states = append(states, s)
	}
	rows.Close()
	if len(states) != 2 || !strings.Contains(states[0], "superseded") || !strings.Contains(states[1], "waiting") || len(dropped) != 0 {
		t.Fatalf("the agent repeated the held draft's call: drafts %q, dropped %v", states, dropped)
	}
	k.Say("not those")
	if len(dropped) != 1 || dropped[0] != first {
		t.Fatalf("the owner turned the repeat down: dropped %v, want [%d]", dropped, first)
	}
}
