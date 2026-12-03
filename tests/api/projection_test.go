package api_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"plebian/server/api"
	"plebian/server/store"
	"plebian/server/underlay"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// D13 (n.api): what was made in the first second after a page's cut is on that page. Times
// are kept as RFC 3339 with trailing zeros dropped, so compared as text with the cut
// written the same way ("…T10:00:00Z"), a time in that second ("…T10:00:00.52Z") sorts
// before the cut and lands on the page before (A09's red, its stretch begun at the cut).
func TestPageHoldsItsFirstSecond(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "ok"}})
	ctx := context.Background()
	k.S.SetSetting(ctx, "tz", "America/Chicago")
	loc := api.Location(ctx, k.S)
	cut, _, _ := api.DayRange("2026-12-03", loc)
	at := cut.Add(520 * time.Millisecond).Format(time.RFC3339Nano)
	r := underlay.Row{Source: "talk", Lines: []underlay.Line{{Speaker: "voice 1", At: at, Text: "so about that gravel delivery I can bring it wednesday"}}}
	if _, err := k.S.AddHeard(ctx, store.HeardRow{Source: "talk", At: at, End: cut.Add(4 * time.Second).Format(time.RFC3339Nano), Bytes: r.Bytes(), Blob: strings.Repeat("ab", 32), Landed: at}); err != nil {
		t.Fatal(err)
	}
	if _, err := k.S.DB.ExecContext(ctx, `INSERT INTO taps(at, how) VALUES(?, 'omi')`, at); err != nil {
		t.Fatal(err)
	}
	a := &api.Server{S: k.S, Clock: k.Clock}
	for date, want := range map[string]int{"2026-12-02": 0, "2026-12-03": 1} {
		p, err := a.Page(ctx, date)
		if err != nil {
			t.Fatal(err)
		}
		if h, tp := len(p["heard"].([]api.HeardOut)), len(p["taps"].([]api.TapOut)); h != want || tp != want {
			t.Errorf("page %s holds %d heard rows and %d taps made at %s (its cut %s), want %d", date, h, tp, at, p["cut"], want)
		}
	}
}

// D3 (n.api): a page is a projection of the store alone: rendered at two different
// times, it is byte-identical, so a replay of it can match.
func TestPageReadsNoClock(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "Wednesday, by the culvert."}})
	k.S.SetSetting(context.Background(), "tz", "America/Chicago")
	k.Say("when is the gravel coming?")
	a := &api.Server{S: k.S, Clock: k.Clock}
	date := api.DayOf(k.Clock.Now(), api.Location(context.Background(), k.S))
	p1, err := a.Page(context.Background(), date)
	if err != nil {
		t.Fatal(err)
	}
	k.Clock.Advance(26 * time.Hour)
	p2, _ := a.Page(context.Background(), date)
	b1, _ := json.Marshal(p1)
	b2, _ := json.Marshal(p2)
	if string(b1) != string(b2) || len(p1["thread"].([]map[string]any)) == 0 {
		t.Fatalf("the page changed with the clock:\n%s\n%s", b1, b2)
	}
}
