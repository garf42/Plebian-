package ops_test

import (
	"context"
	"testing"

	"plebian/server/ops"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// G306: a store and secrets file from v0.1.3 on the new server's first start. Drafts of
// tools in no band are released and never run; a draft of a tool still in a band waits;
// the mail and calendar keys leave the secrets file. A second start changes nothing.
func TestPulledSettledOnce(t *testing.T) {
	ctx := context.Background()
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "ok"}})
	for _, tool := range []string{"mail_send", "text_send", "browser_send", "keep"} {
		if _, err := k.S.DB.Exec(`INSERT INTO drafts(turn, call_id, step, tool, call, payload, shown, state, shown_at) VALUES(1, ?, ?, ?, '{}', '{}', '', 'waiting', '')`, "c-"+tool, tool, tool); err != nil {
			t.Fatal(err)
		}
	}
	k.L.Secrets.Set("mail", "imap-pass")
	k.L.Secrets.Set("calendar", "caldav-pass")
	k.L.Secrets.Set("texts", "cookies")
	state := func() (released, waiting, events int) {
		k.S.DB.QueryRow(`SELECT COUNT(*) FROM drafts WHERE state='released' AND tool IN ('mail_send','text_send','browser_send')`).Scan(&released)
		k.S.DB.QueryRow(`SELECT COUNT(*) FROM drafts WHERE state='waiting' AND tool='keep'`).Scan(&waiting)
		k.S.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE type='draft' AND body LIKE '%"released"%'`).Scan(&events)
		return
	}
	for start := 1; start <= 2; start++ {
		if err := ops.Pulled(ctx, k.L, k.L.Secrets); err != nil {
			t.Fatal(err)
		}
		if r, w, e := state(); r != 3 || w != 1 || e != 3 {
			t.Fatalf("start %d: %d pulled drafts released, %d kept waiting, %d release events", start, r, w, e)
		}
		if k.L.Secrets.Get("mail") != "" || k.L.Secrets.Get("calendar") != "" || k.L.Secrets.Get("texts") != "cookies" {
			t.Fatalf("start %d: secrets mail %q, calendar %q, texts %q", start, k.L.Secrets.Get("mail"), k.L.Secrets.Get("calendar"), k.L.Secrets.Get("texts"))
		}
	}
}
