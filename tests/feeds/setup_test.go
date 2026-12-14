package feeds_test

import (
	"strings"
	"testing"

	"plebian/server/feeds"
	"plebian/server/store"
	"plebian/server/underlay"
)

// olderRows lays what v0.1.3 left in a store for the feeds that land nothing now: a heard
// row each of mail and calendar, and their feeds rows (tests/fixtures/v013's), beside the
// texts feed's.
func olderRows(t *testing.T, e *env) {
	for _, src := range []string{"mail", "calendar"} {
		at := "2026-12-01T15:00:00Z"
		r := underlay.Row{Source: src, Lines: []underlay.Line{{Speaker: "Dale", At: at, Text: "Can I bring the gravel Wednesday?"}}}
		if _, err := e.s.AddHeard(ctx, store.HeardRow{Source: src, At: at, End: at, Bytes: r.Bytes(), Blob: strings.Repeat("ab", 32), Ext: src + "-1", Landed: at}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.s.DB.ExecContext(ctx, `INSERT INTO feeds(feed, last_landing, longest_quiet_ms, asked_quiet) VALUES
		('calendar', '2026-12-01T15:00:00Z', 0, 0), ('mail', '2026-12-01T15:02:00Z', 60000, 1), ('texts', '2026-12-01T15:02:00Z', 0, 0)`); err != nil {
		t.Fatal(err)
	}
}

// n.feeds D39: the Feeds cards list the texts card alone, though the store holds rows and
// feeds rows mail and calendar landed at v0.1.3.
func TestCardsTextsOnly(t *testing.T) {
	e := newEnv(t)
	olderRows(t, e)
	s := &feeds.Setup{Texts: &feeds.Texts{L: e.l}}
	var ids []string
	for _, c := range s.Cards(ctx) {
		ids = append(ids, c["id"].(string))
	}
	if len(ids) != 1 || ids[0] != "texts" {
		t.Fatalf("the Feeds cards are %q, want the texts card alone", ids)
	}
}
