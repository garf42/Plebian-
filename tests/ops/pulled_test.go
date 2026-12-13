package ops_test

import (
	"context"
	"os"
	"testing"

	"plebian/server/models"
	"plebian/server/ops"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// G306: a root from v0.1.3 on the new server's first start, as an approved deploy leaves it
// (no install runs). Waiting drafts of tools not in the owner's band are released and never
// run: the pulled tools, and fetch and search, which only the sweep's band holds and no
// owner message can run; a draft of a tool in the owner's band waits; the mail and calendar
// keys leave the secrets file; what the browser directory held goes. A second start
// changes nothing.
func TestPulledSettledOnce(t *testing.T) {
	ctx := context.Background()
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "ok"}})
	web := func(n string) tools.Tool {
		return tools.Func{D: models.Tool{Name: n, Description: "stub"}, C: tools.Read, Out: true}
	}
	k.L.Sweep = k.L.Tools.With(web("fetch"), web("search"))
	for _, tool := range []string{"mail_send", "text_send", "browser_send", "fetch", "search", "keep"} {
		if _, err := k.S.DB.Exec(`INSERT INTO drafts(turn, call_id, step, tool, call, payload, shown, state, shown_at) VALUES(1, ?, ?, ?, '{}', '{}', '', 'waiting', '')`, "c-"+tool, tool, tool); err != nil {
			t.Fatal(err)
		}
	}
	k.L.Secrets.Set("mail", "imap-pass")
	k.L.Secrets.Set("calendar", "caldav-pass")
	k.L.Secrets.Set("texts", "cookies")
	root := ops.Root(t.TempDir())
	if err := os.MkdirAll(root.P("browser", "profile", "Default"), 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(root.P("browser", "profile", "Default", "Cookies"), []byte("google"), 0o600)
	state := func() (released, waiting, events int) {
		k.S.DB.QueryRow(`SELECT COUNT(*) FROM drafts WHERE state='released' AND tool IN ('mail_send','text_send','browser_send','fetch','search')`).Scan(&released)
		k.S.DB.QueryRow(`SELECT COUNT(*) FROM drafts WHERE state='waiting' AND tool='keep'`).Scan(&waiting)
		k.S.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE type='draft' AND body LIKE '%"released"%'`).Scan(&events)
		return
	}
	for start := 1; start <= 2; start++ {
		if err := ops.Pulled(ctx, root, k.L, k.L.Secrets); err != nil {
			t.Fatal(err)
		}
		if r, w, e := state(); r != 5 || w != 1 || e != 5 {
			t.Fatalf("start %d: %d pulled drafts released, %d kept waiting, %d release events", start, r, w, e)
		}
		if k.L.Secrets.Get("mail") != "" || k.L.Secrets.Get("calendar") != "" || k.L.Secrets.Get("texts") != "cookies" {
			t.Fatalf("start %d: secrets mail %q, calendar %q, texts %q", start, k.L.Secrets.Get("mail"), k.L.Secrets.Get("calendar"), k.L.Secrets.Get("texts"))
		}
		if left, _ := os.ReadDir(root.P("browser")); len(left) != 0 {
			t.Fatalf("start %d: the browser directory still holds %d entries", start, len(left))
		}
	}
}
