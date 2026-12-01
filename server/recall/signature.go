package recall

import (
	"context"
	"database/sql"
	"sort"
	"strconv"
	"strings"

	"plebian/server/core"
	"plebian/server/grammar"
)

// MedianWordKey is the setting the sleep pass keeps the store's median word in.
const MedianWordKey = "median_word"

// KeepMedianWord is recall's part of the sleep pass for the signature check (TP-07): the
// store's median word by token — the word at which the thread's words, most used first,
// reach half of all their uses — kept as its information in bits, so "rarer than the
// median word" is more information than this. A thread use carries its turn (a heard
// one its tick), so the counts come off the (symbol, turn) index. It reads and writes no
// use, cover or outcome. Until the first pass it is 0, as the covering zero point is, so
// every word counts as rarer.
func (r *R) KeepMedianWord(ctx context.Context) error {
	rows, err := r.S.DB.QueryContext(ctx, `SELECT symbol, COUNT(turn) FROM uses GROUP BY symbol`)
	if err != nil {
		return err
	}
	type wc struct {
		sym int64
		n   int
	}
	var ws []wc
	total := 0
	for rows.Next() {
		var w wc
		if rows.Scan(&w.sym, &w.n) != nil || w.n == 0 {
			continue
		}
		if _, _, word := r.G.Node(w.sym); word {
			ws = append(ws, w)
			total += w.n
		}
	}
	rows.Close()
	if total == 0 {
		return nil
	}
	sort.Slice(ws, func(i, j int) bool {
		if ws[i].n != ws[j].n {
			return ws[i].n > ws[j].n
		}
		return ws[i].sym < ws[j].sym
	})
	cum := 0
	for _, w := range ws {
		if cum += w.n; 2*cum >= total {
			return r.S.SetSetting(ctx, MedianWordKey, strconv.FormatFloat(r.Info(ctx, w.sym, grammar.Thread), 'g', -1, 64))
		}
	}
	return nil
}

// medianWord is the store's median word's information, as the last sleep pass kept it.
func (r *R) medianWord(ctx context.Context) float64 {
	v, err := strconv.ParseFloat(r.S.Setting(ctx, MedianWordKey), 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

// Recalled is a failed call the signature check brings back, with its redline: the
// reading it failed with, a byte-exact span of the turn that holds it.
type Recalled struct {
	Fragment, Turn int64 // the call's fragment and the turn that holds it
	Tool           string
	Call           []byte // the call as sealed
	ReadTurn       int64  // the turn that holds the failure's reading
	Reading        []byte // the reading as sealed
	Closed         int64  // the turn that closed the redline
}

// failedReading is the reading a redline was opened on. The ledger settles a reading as
// the turn after the newest sealed one is assembled, so it sits in the turn after the
// redline's opened turn, under its call's id (a job's result under the job's id).
func (r *R) failedReading(ctx context.Context, opened, callTurn int64, callID string) (int64, []byte) {
	var job string
	r.S.DB.QueryRowContext(ctx, `SELECT COALESCE(job, '') FROM calls WHERE turn=? AND call_id=?`, callTurn, callID).Scan(&job)
	sh, err := r.S.Turn(ctx, opened+1)
	if err != nil {
		return 0, nil
	}
	for _, p := range sh.Parts {
		if (p.Kind == core.PartReading && strings.HasPrefix(p.Meta, callID+" ")) || (job != "" && p.Kind == core.PartJob && strings.HasPrefix(p.Meta, job+" ")) {
			return opened + 1, p.Text
		}
	}
	return 0, nil
}

// Signatures is the signature check (TP-02 step 9, TP-07 strikes): each word of new
// writing whose record (read as τ reads it, from the innermost symbol around the word
// that has one) is under the strike line, and that is rarer than the store's median
// word, brings back the newest call that failed with it, next to its redline. An open
// redline already rides the spotlight as an open loop, and a call in exclude is in view;
// neither comes back. A word's calls are found among its newest Reach holders.
func (r *R) Signatures(ctx context.Context, writing []byte, exclude map[int64]bool) []Recalled {
	median := r.medianWord(ctx)
	var struck []int64
	seen := map[int64]bool{}
	for _, p := range r.paths(ctx, writing) {
		// The innermost symbol with a record is the word itself whenever any has one: a
		// charge writes every symbol of the wording's paths, the word first, so a word no
		// call held has no record around it either, and is read once.
		id := p.syms[0]
		if seen[id] {
			continue
		}
		seen[id] = true
		var a, b float64
		r.S.DB.QueryRowContext(ctx, `SELECT rec_a, rec_b FROM symbols WHERE id=?`, id).Scan(&a, &b)
		if a+b > 0 && (1+a)/(2+a+b) < r.P.StrikeLine && r.Info(ctx, id, grammar.Thread) > median {
			struck = append(struck, id)
		}
	}
	var out []Recalled
	back := map[int64]bool{}
	for _, s := range struck {
		rows, err := r.S.DB.QueryContext(ctx, `SELECT fs.fragment, fr.turn, fr.part, fr.kind FROM fragment_symbols fs JOIN fragments fr ON fr.id=fs.fragment
			WHERE fs.symbol=? AND fr.turn IS NOT NULL ORDER BY fs.fragment DESC LIMIT ?`, s, Reach)
		if err != nil {
			continue
		}
		type held struct {
			fragment, turn int64
			part           int
		}
		var calls []held
		for rows.Next() {
			var h held
			var kind string
			if rows.Scan(&h.fragment, &h.turn, &h.part, &kind) == nil && kind == core.PartCall && !exclude[h.fragment] && !back[h.fragment] {
				calls = append(calls, h)
			}
		}
		rows.Close()
		for _, h := range calls {
			var failed int
			if r.S.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM loops WHERE call_turn=? AND kind='redline'`, h.turn).Scan(&failed); failed == 0 {
				continue // no call of its turn failed: its sheet is not rebuilt
			}
			sh, err := r.S.Turn(ctx, h.turn)
			if err != nil || h.part >= len(sh.Parts) || sh.Parts[h.part].Kind != core.PartCall {
				continue
			}
			c := sh.Parts[h.part]
			id, tool, _ := strings.Cut(c.Meta, " ")
			rc := Recalled{Fragment: h.fragment, Turn: h.turn, Tool: tool, Call: c.Text}
			var opened int64
			var closed sql.NullInt64
			if r.S.DB.QueryRowContext(ctx, `SELECT opened_turn, closed_turn FROM loops WHERE call_turn=? AND call_id=? AND kind='redline' ORDER BY id DESC LIMIT 1`, h.turn, id).Scan(&opened, &closed) != nil {
				continue // it never failed
			}
			if closed.Valid {
				rc.Closed = closed.Int64
				if rc.ReadTurn, rc.Reading = r.failedReading(ctx, opened, h.turn, id); rc.Reading != nil {
					back[h.fragment] = true
					out = append(out, rc)
				}
			}
			break // the newest call that failed with this wording
		}
	}
	return out
}
