package grammar_test

import (
	"reflect"
	"testing"

	"plebian/server/core"
	"plebian/server/store"
)

// D6 (n.grammar), TP-03A, TP-T1: a word's stand-in row is written once from outside and
// never changes after, so a replay reads the same rows; a request waits unwritten.
func TestStandInWrittenOnce(t *testing.T) {
	s, g := open(t)
	if open := g.RequestStandIns(ctx, []string{"aggregate"}); !reflect.DeepEqual(open, []string{"aggregate"}) {
		t.Fatalf("waiting rows %v", open)
	}
	if got := g.StandInsOf(ctx, "aggregate"); got != nil {
		t.Fatalf("a requested row reads %v before it is written", got)
	}
	g.WriteStandIns(ctx, "aggregate", []string{"gravel", "stone"}, "2026-12-01T10:00:00Z")
	g.WriteStandIns(ctx, "aggregate", []string{"concrete"}, "2026-12-01T11:00:00Z")
	var at string
	s.DB.QueryRow(`SELECT written_at FROM stand_ins WHERE word='aggregate'`).Scan(&at)
	if got := g.StandInsOf(ctx, "aggregate"); !reflect.DeepEqual(got, []string{"gravel", "stone"}) || at != "2026-12-01T10:00:00Z" {
		t.Fatalf("the row reads %v written at %s: a written row changed", got, at)
	}
	if open := g.RequestStandIns(ctx, []string{"aggregate"}); len(open) != 0 || len(g.PendingStandIns(ctx)) != 0 {
		t.Fatalf("a written row is requested again: %v", open)
	}
}

// TP-02 step 3: the words the round trip leaves as new to the thread are the ones that
// get stand-in rows: not a word the thread uses, not one with its ending, not a typo.
func TestNewWords(t *testing.T) {
	s, g := open(t)
	sh := core.Sheet{Opener: core.ByOwner, Parts: []core.Part{{Kind: core.PartOwner, Writer: core.Owner, At: "x", Text: []byte("restart the config service")}}}
	n, _ := s.Seal(ctx, sh, store.TurnMeta{At: "x", Shown: "[]"})
	g.Index(ctx, n, sh, false, core.Defaults)
	got := g.NewWords(ctx, []byte("Restarted the confg service and the aggregate"))
	if !reflect.DeepEqual(got, []string{"and", "aggregate"}) {
		t.Fatalf("new words %v", got)
	}
}
