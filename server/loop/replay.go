package loop

import (
	"bytes"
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
// from when bands were rebuilt. An exchange's opening turn also keeps what no row of the
// store holds (G086's remedy): its spotlight's bytes, the readings it filled to the line
// (TP-08) and the tool band it carried, each a blob named by its sha in the store's kept
// blobs (on the box, never the owner's bucket), and the sha of the request as built for
// the model that answered, its reply's room left out (MaxTokens 0).
type carried struct {
	Deep   []byte `json:"deep"`
	Recent []byte `json:"recent"`
	Tail   int    `json:"tail"`
	Spot   string `json:"spot,omitempty"`
	Cuts   string `json:"cuts,omitempty"`
	Tools  string `json:"tools,omitempty"`
	Req    []byte `json:"req,omitempty"`
}

// carrying is the record of the request about to be sealed: the bands it read and the tail
// as it stands, the turn being sealed left out.
func (l *Loop) carrying(ctx context.Context) carried {
	var deep, recent []byte
	if l.A != nil {
		deep, recent = l.A.Bands(ctx)
	}
	d, r := core.Hash(deep), core.Hash(recent)
	return carried{Deep: d[:], Recent: r[:], Tail: len(l.tail)}
}

// record is carried as turns.bands keeps it.
func (c carried) record() string {
	b, _ := json.Marshal(c)
	return string(b)
}

// carryingOpening is the record of an exchange's opening turn: carrying, and what its
// request (built for rt, spot beside parts) held that no row keeps, put in the blob store,
// with the request's sha. A blob that cannot be kept leaves its field empty, and that part
// replays as in a turn sealed before the record was kept.
func (l *Loop) carryingOpening(ctx context.Context, rt models.Route, start int, spot []byte, parts []core.Part) string {
	c := l.carrying(ctx)
	kept := l.S.Kept()
	if kept == nil {
		return c.record()
	}
	put := func(b []byte) string {
		sha, err := kept.Put(ctx, b)
		if err != nil {
			l.Log.Printf("replay record: %v", err)
			return ""
		}
		return sha
	}
	if len(spot) > 0 {
		c.Spot = put(spot)
	}
	if len(l.cuts) > 0 {
		b, _ := json.Marshal(l.cuts)
		c.Cuts = put(b)
	}
	band, _ := json.Marshal(l.inBand().Band())
	c.Tools = put(band)
	req, _ := json.Marshal(l.build(ctx, rt, start, [][]byte{spot}, nil, parts))
	h := core.Hash(req)
	c.Req = h[:]
	return c.record()
}

// Opening rebuilds the request that opened an exchange at sealed turn n, for model: the
// strata bands and the tail its request carried (turns.bands), n's inbound, the spotlight
// and the readings filled to the line it kept, and the tool band of its kind as it is now
// (the sweep's for a turn of the sweep's, bandOf). A turn
// sealed before that record was kept (empty, or '[]') is read as before it: the bands rows
// a fold at or before n wrote, and the tail since that fold (the newest sheet never folds,
// so it starts one before the fold's turn); an opening sealed before its own blobs were
// kept goes without its spotlight, its readings whole.
func (l *Loop) Opening(ctx context.Context, n int64, model string) (models.Request, error) {
	req, _, err := l.opening(ctx, n, model, false)
	return req, err
}

// Lived rebuilds the request that opened the exchange at sealed turn n as the owner lived
// it: for the model that answered it, with the tool band it carried (one sealed before
// that band was kept: the band of its kind as it is now). kept is the sha of
// that request as it was built, nil for a turn sealed before it was kept. The update
// replay prints its sha from the running program and from the candidate (PL-06).
func (l *Loop) Lived(ctx context.Context, n int64) (req models.Request, kept []byte, err error) {
	var model string
	l.S.DB.QueryRowContext(ctx, `SELECT model FROM turns WHERE id=?`, n).Scan(&model)
	return l.opening(ctx, n, model, true)
}

// turnAt is a sealed turn's id and wall time.
type turnAt struct {
	id int64
	at string
}

// since is every sealed turn from the first sealed at or after t, by id. turns.at is RFC
// 3339 of varying width, which as text sorts "…:00Z" after "…:00.5Z": the first is found
// among the turns at or after the second before t's, each read as a time.
// shortcut: reads every turn's at (no index on turns.at), as each update's replay runs once; index turns.at if that replay grows slow.
func (l *Loop) since(ctx context.Context, t time.Time) ([]turnAt, error) {
	rows, err := l.S.DB.QueryContext(ctx, `SELECT id, at FROM turns WHERE id >= (SELECT MIN(id) FROM turns WHERE at >= ?) ORDER BY id`,
		t.UTC().Truncate(time.Second).Add(-time.Second).Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	var ts []turnAt
	for rows.Next() {
		var x turnAt
		rows.Scan(&x.id, &x.at)
		if len(ts) == 0 {
			if a, err := time.Parse(time.RFC3339Nano, x.at); err != nil || a.Before(t) {
				continue
			}
		}
		ts = append(ts, x)
	}
	rows.Close()
	return ts, rows.Err()
}

// Requests is the update replay's half for requests (PL-06): "turn <n> <sha256>" for each
// exchange opened at or after since, the sha of its opening request rebuilt as lived
// (Lived, JSON), and " lived <sha256>" after it when the sha kept at seal is another: that
// request is not the one the owner lived, whatever the candidate prints. The running
// program and the candidate each print these from one snapshot of the store; a line that
// differs is a request the candidate rebuilds otherwise.
func (l *Loop) Requests(ctx context.Context, since time.Time) ([]string, error) {
	ts, err := l.since(ctx, since)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, t := range ts {
		n := t.id
		sh, err := l.S.Turn(ctx, n)
		if err != nil {
			return out, err
		}
		var prev *core.Sheet
		if p, err := l.S.Turn(ctx, n-1); err == nil {
			prev = &p
		}
		if !opens(sh, prev) {
			continue
		}
		req, kept, err := l.Lived(ctx, n)
		if err != nil {
			return out, err
		}
		b, _ := json.Marshal(req)
		h := core.Hash(b)
		line := fmt.Sprintf("turn %d %x", n, h)
		if kept != nil && !bytes.Equal(kept, h[:]) {
			line += fmt.Sprintf(" lived %x", kept)
		}
		out = append(out, line)
	}
	return out, nil
}

func (l *Loop) opening(ctx context.Context, n int64, model string, keptBand bool) (models.Request, []byte, error) {
	sh, err := l.S.Turn(ctx, n)
	if err != nil {
		return models.Request{}, nil, err
	}
	in := assemble.Input{Model: model}
	if l.Tools != nil {
		in.Tools = l.bandOf(ctx, sh.Parts).Band()
	}
	var raw string
	l.S.DB.QueryRowContext(ctx, `SELECT bands FROM turns WHERE id=?`, n).Scan(&raw)
	var from int64
	var cuts map[int64][]core.Part
	c := carried{}
	if json.Unmarshal([]byte(raw), &c) == nil {
		l.S.DB.QueryRowContext(ctx, `SELECT bytes FROM bands WHERE layer='deep' AND sha=? ORDER BY id DESC LIMIT 1`, c.Deep).Scan(&in.Deep)
		l.S.DB.QueryRowContext(ctx, `SELECT bytes FROM bands WHERE layer='recent' AND sha=? ORDER BY id DESC LIMIT 1`, c.Recent).Scan(&in.Recent)
		from = n - int64(c.Tail)
		kept := l.S.Kept()
		blob := func(what, sha string) ([]byte, error) {
			if sha == "" || kept == nil {
				return nil, nil
			}
			b, err := kept.Get(ctx, sha)
			if err != nil {
				return nil, fmt.Errorf("turn %d's %s: %w", n, what, err)
			}
			return b, nil
		}
		spot, err := blob("spotlight", c.Spot)
		if err != nil {
			return models.Request{}, nil, err
		}
		in.Spots = [][]byte{spot}
		b, err := blob("readings filled to the line", c.Cuts)
		if err != nil {
			return models.Request{}, nil, err
		}
		if b != nil {
			if err := json.Unmarshal(b, &cuts); err != nil {
				return models.Request{}, nil, fmt.Errorf("turn %d's readings filled to the line: %w", n, err)
			}
		}
		if b, err = blob("tool band", c.Tools); err != nil {
			return models.Request{}, nil, err
		}
		if b != nil && keptBand {
			in.Tools = nil
			if err := json.Unmarshal(b, &in.Tools); err != nil {
				return models.Request{}, nil, fmt.Errorf("turn %d's tool band: %w", n, err)
			}
		}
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
			return models.Request{}, nil, err
		}
		if cut, ok := cuts[id]; ok {
			t.Parts = cut
		}
		in.Tail = append(in.Tail, t)
	}
	in.Exchange = len(in.Tail)
	if cut, ok := cuts[n]; ok {
		in.Inbound = cut
	} else {
		for _, p := range sh.Parts {
			if !isOutput(p) {
				in.Inbound = append(in.Inbound, p)
			}
		}
	}
	return assemble.Build(in, l.P), c.Req, nil
}

// ReplayModel replays every exchange sealed since `since` on rt, the candidate: each
// opening request (Opening) is sent to it and the step it takes is set beside the step
// the owner lived. It returns how many exchanges took the same step and those that did
// not. What the candidate writes is not kept and runs nothing; its tokens count in Spend.
func (l *Loop) ReplayModel(ctx context.Context, since time.Time, rt models.Route) (int, []Differ, error) {
	ts, err := l.since(ctx, since)
	if err != nil {
		return 0, nil, err
	}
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
		// The reply's room as the main loop gives it (G124).
		req.MaxTokens = l.Counter.MaxTokens(rt.Model, n, l.P.BudgetCeiling)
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
