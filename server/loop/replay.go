package loop

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"plebian/server/assemble"
	"plebian/server/core"
	"plebian/server/models"
)

// The model replay (AG-08): the replay that gates updates is the instrument that can gate
// a model switch. Each exchange sealed since a time is replayed on a candidate model, and
// the step the candidate takes is set beside the step the owner lived.

// Differ is one exchange whose candidate step differs from the lived one.
type Differ struct {
	Turn             int64
	At               string // the opening turn's wall time
	Lived, Candidate string // "reply" for words, else the first call's step
	Failed           string // the candidate's error, when it took no step
}

func (d Differ) String() string {
	if d.Failed != "" {
		return fmt.Sprintf("turn %d: lived %s, the candidate failed (%s)", d.Turn, d.Lived, d.Failed)
	}
	return fmt.Sprintf("turn %d: lived %s, the candidate %s", d.Turn, d.Lived, d.Candidate)
}

// stepOf is the step a sheet's outputs take: its first call's step, else "reply".
func stepOf(parts []core.Part) string {
	for _, p := range parts {
		if p.Kind == core.PartCall {
			_, name, _ := strings.Cut(p.Meta, " ")
			return step(name, p.Text)
		}
	}
	return "reply"
}

func isOutput(p core.Part) bool { return p.Kind == core.PartAgent || p.Kind == core.PartCall }

// opens reports whether sheet opened its exchange: its inbound holds more than readings,
// or the sheet before it called nothing (that exchange had closed).
func opens(sh core.Sheet, prev *core.Sheet) bool {
	for _, p := range sh.Parts {
		if !isOutput(p) && p.Kind != core.PartReading {
			return true
		}
	}
	if prev == nil {
		return true
	}
	for _, p := range prev.Parts {
		if p.Kind == core.PartCall {
			return false
		}
	}
	return true
}

// carried is what a turn's request held besides the turn's own inbound, kept with its
// sheet (turns.bands) so the replay rebuilds that request as it was (AG-08): each strata
// band's sha and how many tail sheets came before the turn. A fold, a cold re-rank and a
// ceiling's fold each leave the record as it is at the next seal, so nothing is read back
// from when bands were rebuilt.
type carried struct {
	Deep   []byte `json:"deep"`
	Recent []byte `json:"recent"`
	Tail   int    `json:"tail"`
}

// carrying is the record of the request about to be sealed: the bands it read and the tail
// as it stands, the turn being sealed left out.
func (l *Loop) carrying(ctx context.Context) string {
	var deep, recent []byte
	if l.A != nil {
		deep, recent = l.A.Bands(ctx)
	}
	d, r := core.Hash(deep), core.Hash(recent)
	b, _ := json.Marshal(carried{Deep: d[:], Recent: r[:], Tail: len(l.tail)})
	return string(b)
}

// Opening rebuilds the request that opened an exchange at sealed turn n, for model: the
// strata bands and the tail its request carried (turns.bands), n's inbound, and the tool
// band as it is now. A turn sealed before that record was kept (empty, or '[]') is read as before
// it: the bands rows a fold at or before n wrote, and the tail since that fold (the newest
// sheet never folds, so it starts one before the fold's turn).
// shortcut: the spotlight, computed from the store as it stood and not kept per turn, is
// left out; upgrade: keep each opening's spotlight bytes (a blob, its sha in turns.bands)
// at seal, and this request is the one the owner lived.
func (l *Loop) Opening(ctx context.Context, n int64, model string) (models.Request, error) {
	sh, err := l.S.Turn(ctx, n)
	if err != nil {
		return models.Request{}, err
	}
	in := assemble.Input{Model: model, Tools: l.Tools.Band()}
	var raw string
	l.S.DB.QueryRowContext(ctx, `SELECT bands FROM turns WHERE id=?`, n).Scan(&raw)
	var from int64
	if c := (carried{}); json.Unmarshal([]byte(raw), &c) == nil {
		l.S.DB.QueryRowContext(ctx, `SELECT bytes FROM bands WHERE layer='deep' AND sha=? ORDER BY id DESC LIMIT 1`, c.Deep).Scan(&in.Deep)
		l.S.DB.QueryRowContext(ctx, `SELECT bytes FROM bands WHERE layer='recent' AND sha=? ORDER BY id DESC LIMIT 1`, c.Recent).Scan(&in.Recent)
		from = n - int64(c.Tail)
	} else {
		var fold int64
		l.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(turn),0) FROM bands WHERE turn <= ?`, n).Scan(&fold)
		for _, layer := range []string{"deep", "recent"} {
			var b []byte
			l.S.DB.QueryRowContext(ctx, `SELECT bytes FROM bands WHERE layer=? AND turn <= ? ORDER BY id DESC LIMIT 1`, layer, n).Scan(&b)
			if layer == "deep" {
				in.Deep = b
			} else {
				in.Recent = b
			}
		}
		from = fold - 1
		if fold == 0 {
			l.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MIN(id),0) FROM turns`).Scan(&from)
		}
	}
	for id := from; id < n; id++ {
		t, err := l.S.Turn(ctx, id)
		if err != nil {
			return models.Request{}, err
		}
		in.Tail = append(in.Tail, t)
	}
	in.Exchange = len(in.Tail)
	for _, p := range sh.Parts {
		if !isOutput(p) {
			in.Inbound = append(in.Inbound, p)
		}
	}
	return assemble.Build(in, l.P), nil
}

// ReplayModel replays every exchange sealed since `since` on rt, the candidate: each
// opening request (Opening) is sent to it and the step it takes is set beside the step
// the owner lived. It returns how many exchanges took the same step and those that did
// not. What the candidate writes is not kept and runs nothing; its tokens count in Spend.
func (l *Loop) ReplayModel(ctx context.Context, since time.Time, rt models.Route) (int, []Differ, error) {
	rows, err := l.S.DB.QueryContext(ctx, `SELECT id, at FROM turns WHERE at >= ? ORDER BY id`, since.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, nil, err
	}
	type turn struct {
		id int64
		at string
	}
	var ts []turn
	for rows.Next() {
		var t turn
		rows.Scan(&t.id, &t.at)
		ts = append(ts, t)
	}
	rows.Close()
	same := 0
	var differ []Differ
	for _, t := range ts {
		sh, err := l.S.Turn(ctx, t.id)
		if err != nil {
			return same, differ, err
		}
		var prev *core.Sheet
		if p, err := l.S.Turn(ctx, t.id-1); err == nil {
			prev = &p
		}
		if !opens(sh, prev) {
			continue
		}
		req, err := l.Opening(ctx, t.id, rt.Model.ID)
		if err != nil {
			return same, differ, err
		}
		n, err := l.Counter.Count(ctx, &rt.Provider, req)
		if err != nil {
			return same, differ, err
		}
		ceiling := l.P.BudgetCeiling
		if lim := l.Counter.ContextLimit(rt.Model); lim > 0 && lim < ceiling {
			ceiling = lim
		}
		req.MaxTokens = l.budget(ctx, rt) - n
		if req.MaxTokens <= 0 {
			req.MaxTokens = ceiling - n
		}
		if rt.Model.MaxOut > 0 && req.MaxTokens > rt.Model.MaxOut {
			req.MaxTokens = rt.Model.MaxOut
		}
		lived := stepOf(sh.Parts)
		resp, err := models.SendWithin(ctx, &rt.Provider, req, l.window(ctx), l.Clock, nil)
		if err != nil {
			differ = append(differ, Differ{Turn: t.id, At: t.at, Lived: lived, Failed: err.Error()})
			continue
		}
		l.spend(ctx, rt.Model.ID, resp.Usage)
		if got := stepOf(outputParts(resp, t.at)); got != lived {
			differ = append(differ, Differ{Turn: t.id, At: t.at, Lived: lived, Candidate: got})
			continue
		}
		same++
	}
	return same, differ, nil
}
