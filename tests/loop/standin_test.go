package loop_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"plebian/server/models"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// useStandIns starts a stand-in model and picks it for the stand-in role, as Setup does.
func useStandIns(t *testing.T, k *kit.Kit, reply string) *model.Provider {
	m := model.New("stand-in-key")
	m.SetScript(model.Script{Default: &model.Reply{Text: reply}})
	srv := httptest.NewServer(m.Handler())
	t.Cleanup(srv.Close)
	p, ms, err := models.Detect(context.Background(), srv.URL+"/anthropic", "stand-in-key", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(models.Route{Provider: p, Model: ms[0]})
	k.S.SetSetting(ctx, "route:stand_in", string(b))
	k.L.Secrets.Set("provider:"+p.ID, "stand-in-key")
	return m
}

// shownTo is what a model was shown in each call: every system and message text.
func shownTo(m *model.Provider) [][]string {
	var out [][]string
	for _, r := range m.Requests() {
		if r.URL != "/anthropic/v1/messages" {
			continue
		}
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"messages"`
		}
		json.Unmarshal(r.Body, &req)
		var shown []string
		for _, m := range req.Messages {
			for _, c := range m.Content {
				shown = append(shown, m.Role+": "+c.Text)
			}
		}
		out = append(out, shown)
	}
	return out
}

// TP-03A, TP-07 heard wake: each word of an open loop gets a stand-in row, written after
// the exchange that opened the loop.
func TestStandInsForOpenLoops(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{call("ask", `{"question":"has the culvert shipped"}`)}, Default: &model.Reply{Text: "asked"}})
	useStandIns(t, k, "pipe drain")
	k.Say("check on the order")
	waitFor(t, func() bool { return k.G.StandInsOf(ctx, "culvert") != nil && len(k.G.PendingStandIns(ctx)) == 0 })
	if got := k.G.StandInsOf(ctx, "culvert"); !reflect.DeepEqual(got, []string{"pipe", "drain"}) {
		t.Fatalf("the open question's word culvert: %v", got)
	}
}

// D16 (n.loop), TP-03A, AG-02: the stand-in model is shown only one word, a word the
// thread has never used, and its proposals are written into that word's row as the
// exchange the word arrived in opens; with no stand-in model set the rows wait, and they
// are written once one is.
func TestStandInShownOnlyTheWord(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "ok"}})
	k.Say("the gravel comes Wednesday")
	k.Say("when does the aggregate arrive")
	waiting := []string{"the", "gravel", "comes", "wednesday", "when", "does", "aggregate", "arrive"}
	if got := k.G.PendingStandIns(ctx); !reflect.DeepEqual(got, waiting) {
		t.Fatalf("waiting rows with no stand-in model: %v", got)
	}
	m := useStandIns(t, k, "gravel stone ballast")
	k.Post("is the macadam here")
	k.Clock.Advance(2 * time.Minute)
	k.L.Step(ctx) // one exchange: the owner's message
	shown := shownTo(m)
	if len(shown) < 3 || !reflect.DeepEqual([]string{shown[0][0], shown[1][0], shown[2][0]}, []string{"user: is", "user: macadam", "user: here"}) {
		t.Fatalf("the stand-in model was shown %v", shown)
	}
	for _, s := range shown {
		if len(s) != 1 {
			t.Fatalf("the stand-in model was shown more than one word: %q", s)
		}
	}
	if got := k.G.StandInsOf(ctx, "macadam"); !reflect.DeepEqual(got, []string{"gravel", "stone", "ballast"}) {
		t.Fatalf("macadam's row: %v", got)
	}
	waitFor(t, func() bool { return len(k.G.PendingStandIns(ctx)) == 0 })
	if got := k.G.StandInsOf(ctx, "aggregate"); !reflect.DeepEqual(got, []string{"gravel", "stone", "ballast"}) {
		t.Fatalf("aggregate's row, written once a stand-in model was set: %v", got)
	}
}
