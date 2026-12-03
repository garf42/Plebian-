package recall

import (
	"context"
	"strings"

	"plebian/server/core"
	"plebian/server/grammar"
)

// Said is a part of a sealed turn, byte for byte: an owner's reply or a call what followed
// shows beside a step; the owner's words, the agent's, or the call a lit report answers in
// a lit line's exchange, with the fragments it holds (what a request printing it shows).
type Said struct {
	Turn      int64
	Kind      string // core.PartOwner, core.PartAgent or core.PartCall
	Tool      string // a call's tool
	Text      []byte
	Fragments []int64
}

// Exchange is what a lit line brings back (TP-01 λ, pattern completion): its latest
// exchange, the one that holds it, opened at the newest turn at or before the line's that
// a tool's result did not open and running to the next such turn or the turn being
// assembled, whichever comes first: the owner's words and the agent's, in order, and, when
// the line is a report (a tool's reading, a job's result), the call it answers. An answer
// returns with its question, a report with its action.
type Exchange struct {
	Turn   int64  // the turn that opened it
	Words  []Said // the owner's and the agent's, in order
	Action *Said  // the call a lit report answers
}

// ExchangeOf is a lit line's latest exchange, before turn until: the exchange of its
// newest copy (the line written again whole, by any writer), so an old copy the lamp lights
// brings back the latest telling around it. The action is the lit line's own: a report
// answers its own call whatever writer copied its words since (the agent echoing a reading
// is no report). A reading answers the call of its id laid in an earlier turn of its own
// exchange (a reading opens the turn after its call's); a job's result answers the call
// that started the job, which the job's row names, in whatever exchange that call was
// written.
func (r *R) ExchangeOf(ctx context.Context, l Lit, until int64) Exchange {
	sheets := map[int64]core.Sheet{}
	sheet := func(t int64) (core.Sheet, bool) {
		sh, ok := sheets[t]
		if !ok {
			var err error
			if sh, err = r.S.Turn(ctx, t); err != nil {
				return sh, false
			}
			sheets[t] = sh
		}
		return sh, true
	}
	var ex Exchange
	ex.Action = r.actionOf(ctx, sheet, l)
	l = r.latestCopy(ctx, l, until)
	var ok bool
	if ex.Turn, ok = r.opener(ctx, l.Turn); !ok {
		return ex
	}
	end := r.exchangeEnd(ctx, ex.Turn, until)
	// shortcut: every turn of the exchange is rebuilt for its owner's and agent's parts,
	// however many tool turns it ran; read them off the fragments table by kind when
	// exchanges run long.
	for t := ex.Turn; t < end; t++ {
		sh, ok := sheet(t)
		if !ok {
			continue
		}
		for i, p := range sh.Parts {
			if p.Kind == core.PartOwner || p.Kind == core.PartAgent {
				ex.Words = append(ex.Words, r.said(ctx, t, i, p))
			}
		}
	}
	return ex
}

// opener is the turn that opened the exchange holding turn t: the newest at or before it
// that a tool's result did not open.
func (r *R) opener(ctx context.Context, t int64) (int64, bool) {
	var o int64
	err := r.S.DB.QueryRowContext(ctx, `SELECT id FROM turns WHERE id <= ? AND opener != 'tool' ORDER BY id DESC LIMIT 1`, t).Scan(&o)
	return o, err == nil
}

// actionOf is the call lit line l answers when it is a report, read off its own part: the
// call of a reading's id in an earlier turn of its exchange, or the call that started a
// job; nil for any other line.
func (r *R) actionOf(ctx context.Context, sheet func(int64) (core.Sheet, bool), l Lit) *Said {
	lit, ok := sheet(l.Turn)
	if !ok || l.Part >= len(lit.Parts) {
		return nil
	}
	p := lit.Parts[l.Part]
	id, _, _ := strings.Cut(p.Meta, " ")
	switch p.Kind {
	case core.PartReading:
		from, ok := r.opener(ctx, l.Turn)
		if !ok {
			return nil
		}
		for t := l.Turn - 1; t >= from; t-- {
			if c := r.callIn(ctx, sheet, t, id); c != nil {
				return c
			}
		}
	case core.PartJob:
		var t int64
		var call string
		if r.S.DB.QueryRowContext(ctx, `SELECT turn, call_id FROM jobs WHERE id=?`, id).Scan(&t, &call) == nil {
			return r.callIn(ctx, sheet, t, call)
		}
	}
	return nil
}

// callIn is the call of id in turn t, or nil.
func (r *R) callIn(ctx context.Context, sheet func(int64) (core.Sheet, bool), t int64, id string) *Said {
	sh, ok := sheet(t)
	if !ok {
		return nil
	}
	for i, p := range sh.Parts {
		if p.Kind == core.PartCall && strings.HasPrefix(p.Meta, id+" ") {
			s := r.said(ctx, t, i, p)
			_, s.Tool, _ = strings.Cut(p.Meta, " ")
			return &s
		}
	}
	return nil
}

// said is part i of turn t with the fragments the grammar cut it into.
func (r *R) said(ctx context.Context, t int64, i int, p core.Part) Said {
	s := Said{Turn: t, Kind: p.Kind, Text: p.Text}
	rows, err := r.S.DB.QueryContext(ctx, `SELECT id FROM fragments WHERE turn=? AND part=? ORDER BY id`, t, i)
	if err != nil {
		return s
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			s.Fragments = append(s.Fragments, id)
		}
	}
	return s
}

// latestCopy is the newest fragment before turn until whose text is the lit line's, the
// lit line itself when none is newer: copies hold every word the line holds, so they are
// found among the newer holders of its rarest word as long as the line, newest first.
// The holders are read off and the cursor closed before any turn's bytes are: the store
// has one connection, and a turn not in its cache is rebuilt through it.
// shortcut: the walk passes the newer holders of that word, of the line's length, that are
// not copies; keep a line's newest copy on the line when old copies are lit beneath many
// such holders.
func (r *R) latestCopy(ctx context.Context, l Lit, until int64) Lit {
	var rare word
	for _, w := range r.words(ctx, []byte(l.Text), grammar.Thread) {
		if w.info > rare.info {
			rare = w
		}
	}
	if rare.sym == 0 {
		return l
	}
	type holder struct {
		Lit
		start, stop int
	}
	var holders []holder
	rows, err := r.S.DB.QueryContext(ctx, `SELECT fs.fragment, fr.turn, fr.part, fr.start, fr.stop FROM fragment_symbols fs JOIN fragments fr ON fr.id=fs.fragment
		WHERE fs.symbol=? AND fs.fragment > ? AND fr.turn IS NOT NULL AND fr.turn < ? AND fr.stop-fr.start=? ORDER BY fs.fragment DESC`, rare.sym, l.Fragment, until, len(l.Text))
	if err != nil {
		return l
	}
	for rows.Next() {
		var h holder
		if rows.Scan(&h.Fragment, &h.Turn, &h.Part, &h.start, &h.stop) == nil {
			holders = append(holders, h)
		}
	}
	rows.Close()
	for _, h := range holders {
		if b, err := r.S.TurnBytes(ctx, h.Turn); err == nil && h.stop <= len(b) && string(b[h.start:h.stop]) == l.Text {
			h.Text, h.Lambda, h.V = l.Text, l.Lambda, l.V
			return h.Lit
		}
	}
	return l
}
