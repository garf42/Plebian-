package loop

import (
	"context"
	"encoding/json"

	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/models"
)

// Stand-ins (TP-03A, AG-02). The loop is the grammar's outside writer: the model the
// owner picked for stand-ins (Setup → Model, role "stand_in") is shown only one word and
// proposes others, once, into the word's row. Rows are requested for each word of the
// owner's messages the thread has never used, written as the exchange opens so the lamp
// reads them for this very turn, and for each word of an open loop, written after the
// exchange for the heard wake. With no stand-in model set, requests wait unwritten and
// are written once one is.

const standInSystem = `You are shown one word. Reply with other words that could stand for it: other spellings, synonyms, closely related words. Reply with the words alone, separated by spaces.`

func (l *Loop) standInRoute(ctx context.Context) (models.Route, bool) {
	var rt models.Route
	if json.Unmarshal([]byte(l.S.Setting(ctx, "route:stand_in")), &rt) != nil || rt.Model.ID == "" {
		return rt, false
	}
	rt.Provider.Key = l.Secrets.Get("provider:" + rt.Provider.ID)
	return rt, true
}

// writeStandIns writes each word's row once from the stand-in model's reply to that word
// alone. A failed call leaves the row requested, to be written later.
func (l *Loop) writeStandIns(ctx context.Context, words []string) {
	rt, ok := l.standInRoute(ctx)
	if !ok || l.G == nil {
		return
	}
	for _, w := range words {
		req := models.Request{Model: rt.Model.ID, System: []models.Block{{Type: "text", Text: standInSystem}},
			Messages: []models.Message{{Role: "user", Content: []models.Block{{Type: "text", Text: w}}}}}
		n, err := l.Counter.Count(ctx, &rt.Provider, req)
		if err != nil {
			l.Log.Printf("stand-ins for %q: %v", w, err)
			return
		}
		req.MaxTokens = l.budget(ctx, rt) - n
		if rt.Model.MaxOut > 0 && req.MaxTokens > rt.Model.MaxOut {
			req.MaxTokens = rt.Model.MaxOut
		}
		resp, err := models.SendWithin(ctx, &rt.Provider, req, l.window(ctx), l.Clock, nil)
		if err != nil {
			l.Log.Printf("stand-ins for %q: %v", w, err)
			return
		}
		l.spend(ctx, rt.Model.ID, resp.Usage)
		var said []byte
		for _, b := range resp.Content {
			if b.Type == "text" {
				said = append(append(said, b.Text...), ' ')
			}
		}
		var props []string
		for _, p := range grammar.Words(said) {
			if p != w {
				props = append(props, p)
			}
		}
		if err := l.G.WriteStandIns(ctx, w, props, l.now()); err != nil {
			l.Log.Printf("stand-ins for %q: %v", w, err)
		}
	}
}

// standInsForOwner requests and writes rows for the owner's words the thread has never
// used, before the request is assembled (TP-02 step 3).
func (l *Loop) standInsForOwner(ctx context.Context, parts []core.Part) {
	if l.G == nil {
		return
	}
	var words []string
	for _, p := range parts {
		if p.Kind == core.PartOwner {
			words = append(words, l.G.NewWords(ctx, p.Text)...)
		}
	}
	if len(words) > 0 {
		l.writeStandIns(ctx, l.G.RequestStandIns(ctx, words))
	}
}

// standInsForLoops requests rows for the words of every open loop and writes whatever is
// waiting, off the reply path; one writer runs at a time.
func (l *Loop) standInsForLoops(ctx context.Context) {
	if l.G == nil {
		return
	}
	rows, err := l.S.DB.QueryContext(ctx, `SELECT text FROM loops WHERE closed_turn IS NULL`)
	if err != nil {
		return
	}
	var text []byte
	for rows.Next() {
		var t string
		rows.Scan(&t)
		text = append(append(text, t...), '\n')
	}
	rows.Close()
	l.G.RequestStandIns(ctx, grammar.Words(text))
	if _, ok := l.standInRoute(ctx); !ok || !l.standInMu.TryLock() {
		return
	}
	go func() {
		defer l.standInMu.Unlock()
		l.writeStandIns(ctx, l.G.PendingStandIns(ctx))
	}()
}

