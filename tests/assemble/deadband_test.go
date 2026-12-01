package assemble_test

import (
	"bytes"
	"fmt"
	"testing"

	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// TP-05 and the Parameter schedule's deadband: a line a band shows keeps its place against
// one it does not show until that one's v beats its own by more than the deadband, so a
// band rebuilt as v drifts does not flicker at the line and break the cache. Two of the
// owner's lines take turns at the line: one said four times spaced out, one four times in
// a row after it; the massed line's ink starts higher and falls faster (Pavlik &
// Anderson's spacing effect), so as the turn clock runs the spaced line overtakes it. The
// recent band has room for one of them; it is rebuilt cold at each turn.
func TestDeadbandHoldsTheLine(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}})
	model := k.Route.Model.ID
	massed := "the culvert pipe wants fresh gravel today"
	spaced := "check every north fence post for rot"
	item := 0
	var spacedTurn, massedTurn int64
	for _, gap := range []int{6, 12, 24, 0} {
		k.Say(spaced)
		spacedTurn = int64(k.Turns())
		for i := 0; i < gap; i++ {
			item++
			k.Say(fmt.Sprintf("item %d", item))
		}
	}
	for i := 0; i < 4; i++ {
		k.Say(massed)
	}
	massedTurn = int64(k.Turns())
	// v of an owner's line of five words or more: its ink times its light (τ is 1).
	v := func(text string, turn int64, now float64) float64 {
		var light float64
		k.S.DB.QueryRow(`SELECT light FROM fragments WHERE turn=? AND writer='owner'`, turn).Scan(&light)
		return k.R.Ink(ctx, []byte(text), grammar.Thread, now) * light
	}
	// Room in the recent band for either line and the two replies, not both lines.
	count := func(s string) int { return k.L.Counter.CountText(model, []byte(s)) }
	room := max(count(massed), count(spaced)) + 2*count("noted")
	if room >= count(massed)+count(spaced) {
		t.Fatalf("the replies take as much room as a line: %d", room)
	}
	B := 0
	for recent := 0; recent < room; {
		B++
		s := int(float64(B) * core.Defaults.StrataShare)
		recent = s - int(float64(s)*core.Defaults.DeepShare)
	}
	shows := func(band []byte) (m, s bool) {
		return bytes.Contains(band, []byte(">"+massed+"</line>")), bytes.Contains(band, []byte(">"+spaced+"</line>"))
	}
	now := float64(massedTurn + 1)
	k.L.A.Merge(ctx, model, B, 0, 0, false, []int64{spacedTurn, massedTurn}, now)
	_, first := k.L.A.Bands(ctx)
	if m, s := shows(first); !m || s {
		t.Fatalf("the first build does not show the massed line alone (r %.3f): %s", v(spaced, spacedTurn, now)/v(massed, massedTurn, now), first)
	}
	db := core.Defaults.Deadband
	last := v(spaced, spacedTurn, now) / v(massed, massedTurn, now)
	held := 0 // rebuilds that kept the massed line with the spaced line ahead within the deadband
	for n := now + 1; n < now+1000; n++ {
		k.L.A.Rebuild(ctx, model, B, 0, 0, n)
		_, band := k.L.A.Bands(ctx)
		r := v(spaced, spacedTurn, n) / v(massed, massedTurn, n)
		m, s := shows(band)
		if !s {
			if !bytes.Equal(band, first) {
				t.Fatalf("turn %.0f: the band changed with the massed line still at the line (r %.3f):\n%s\nwas\n%s", n, r, band, first)
			}
			if r > 1 {
				held++
			}
			last = r
			continue
		}
		if m {
			t.Fatalf("turn %.0f: the band shows both lines: %s", n, band)
		}
		if r <= 1+db || last > 1+db || held == 0 {
			t.Fatalf("turn %.0f: the spaced line took the massed line's place at r %.4f (the rebuild before at %.4f, %d rebuilds held it ahead within the deadband); the deadband is %.2f", n, r, last, held, db)
		}
		t.Logf("turn %.0f: the spaced line took the place at r %.4f, the rebuild before at %.4f, after %d rebuilds held it ahead within the deadband", n, r, last, held)
		return
	}
	t.Fatalf("the spaced line never took the massed line's place (r %.3f)", last)
}
