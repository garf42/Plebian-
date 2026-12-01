package recall

import (
	"context"
	"strings"

	"plebian/server/core"
)

// Line is a thread fragment with its writer and its byte-exact text.
type Line struct {
	Fragment, Turn int64
	Writer         string
	Text           []byte
}

// StruckLines (TP-07 strikes): of the given lines, which a frozen band shows unstruck,
// those now under the strike line because a failure charged after the band was built
// reached their wording. τ moves only when an outcome is charged, and only a failure
// lowers it, so a line whose words no such failed call holds is not read again. Every
// failure is a redline; after is the newest loop id when the band was built. The owner's
// own lines are the record of what was said and are never struck.
func (r *R) StruckLines(ctx context.Context, lines []int64, after int64) []Line {
	if len(lines) == 0 {
		return nil
	}
	words := map[int64]bool{}
	rows, err := r.S.DB.QueryContext(ctx, `SELECT call_turn, call_id FROM loops WHERE id > ? AND kind='redline' AND call_turn IS NOT NULL`, after)
	if err != nil {
		return nil
	}
	type call struct {
		turn int64
		id   string
	}
	var calls []call
	for rows.Next() {
		var c call
		if rows.Scan(&c.turn, &c.id) == nil {
			calls = append(calls, c)
		}
	}
	rows.Close()
	for _, c := range calls {
		sh, err := r.S.Turn(ctx, c.turn)
		if err != nil {
			continue
		}
		for _, p := range sh.Parts {
			if p.Kind == core.PartCall && strings.HasPrefix(p.Meta, c.id+" ") {
				for _, pa := range r.paths(ctx, p.Text) {
					words[pa.syms[0]] = true
				}
			}
		}
	}
	if len(words) == 0 {
		return nil
	}
	var out []Line
	for _, id := range lines {
		var l Line
		var start, stop int
		if r.S.DB.QueryRowContext(ctx, `SELECT id, turn, start, stop, writer FROM fragments WHERE id=? AND turn IS NOT NULL`, id).Scan(&l.Fragment, &l.Turn, &start, &stop, &l.Writer) != nil || l.Writer == string(core.Owner) {
			continue
		}
		hit := false
		srows, err := r.S.DB.QueryContext(ctx, `SELECT symbol FROM fragment_symbols WHERE fragment=?`, id)
		if err != nil {
			continue
		}
		for srows.Next() {
			var s int64
			if srows.Scan(&s) == nil && words[s] {
				hit = true
			}
		}
		srows.Close()
		if !hit {
			continue
		}
		b, err := r.S.TurnBytes(ctx, l.Turn)
		if err != nil || stop > len(b) {
			continue
		}
		l.Text = b[start:stop]
		if r.Struck(ctx, l.Text) {
			out = append(out, l)
		}
	}
	return out
}
