package grammar

import (
	"context"
	"encoding/json"
	"strings"
)

// Stand-ins (TP-03A). A word the thread has never used, or a word of an open loop, gets a
// row in stand_ins, written once from outside the memory: a small model, shown only that
// word, proposes others. The grammar requests rows and reads them; it calls no model
// (TP-T1). A requested row has empty proposals and no time; a written one holds the
// proposals as a JSON list and never changes.

// requestStandIn writes a request row for a word that has none; it reports a new request.
func (g *G) requestStandIn(ctx context.Context, word string) bool {
	res, err := g.S.DB.ExecContext(ctx, `INSERT OR IGNORE INTO stand_ins(word, proposals, written_at) VALUES(?, '', '')`, word)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}

// NewWords are the words of the owner's text that the round trip would leave as words
// the thread has never used: none the thread knows, none with an ending of one, none a
// near-match of one. Nothing is recorded.
func (g *G) NewWords(ctx context.Context, text []byte) []string {
	vocab := g.vocabulary(ctx, Thread)
	total := g.totalUses(ctx, Thread)
	seen := map[string]bool{}
	var out []string
	for _, t := range Tokenize(text) {
		if !IsWord(t) {
			continue
		}
		w := string(t)
		lw := strings.ToLower(w)
		if seen[lw] {
			continue
		}
		seen[lw] = true
		if known, id, bits, fresh, _ := g.nearest(ctx, w, vocab, total, Thread); known || (id != 0 && bits < fresh) {
			continue
		}
		out = append(out, lw)
	}
	return out
}

// Words are a text's distinct words, lowercased (an open loop's words, for the wake).
func Words(text []byte) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range Tokenize(text) {
		if w := strings.ToLower(string(t)); IsWord(t) && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

// RequestStandIns requests a row for each word that has none and returns the words whose
// rows are not yet written.
func (g *G) RequestStandIns(ctx context.Context, words []string) []string {
	var open []string
	for _, w := range words {
		g.requestStandIn(ctx, w)
		var p string
		if g.S.DB.QueryRowContext(ctx, `SELECT proposals FROM stand_ins WHERE word=?`, w).Scan(&p) == nil && p == "" {
			open = append(open, w)
		}
	}
	return open
}

// PendingStandIns are the words whose rows are requested and not yet written.
func (g *G) PendingStandIns(ctx context.Context) []string {
	rows, err := g.S.DB.QueryContext(ctx, `SELECT word FROM stand_ins WHERE proposals='' ORDER BY rowid`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var w string
		rows.Scan(&w)
		out = append(out, w)
	}
	return out
}

// WriteStandIns writes a requested row once: the words proposed for it, at a time.
// A written row never changes, so a replay reads the same rows.
func (g *G) WriteStandIns(ctx context.Context, word string, proposals []string, at string) error {
	if proposals == nil {
		proposals = []string{}
	}
	b, _ := json.Marshal(proposals)
	_, err := g.S.DB.ExecContext(ctx, `UPDATE stand_ins SET proposals=?, written_at=? WHERE word=? AND proposals=''`, string(b), at, word)
	return err
}

// StandInsOf are the words written for a word, nil while its row is unwritten.
func (g *G) StandInsOf(ctx context.Context, word string) []string {
	var p string
	if g.S.DB.QueryRowContext(ctx, `SELECT proposals FROM stand_ins WHERE word=?`, strings.ToLower(word)).Scan(&p) != nil || p == "" {
		return nil
	}
	var out []string
	json.Unmarshal([]byte(p), &out)
	return out
}
