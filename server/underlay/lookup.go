package underlay

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"plebian/server/store"
)

// Sortable writes t to compare with a kept time c as rtrim(c,'Z'). Kept times are UTC RFC
// 3339 with trailing zeros dropped, so they differ in width, and the 'Z' after the last digit
// sorts after every digit and '.' ("…T10:00:00Z" after "…T10:00:00.52Z"); without it they sort
// as text in time order, a whole second before every fraction of it.
func Sortable(t time.Time) string { return strings.TrimSuffix(t.UTC().Format(time.RFC3339Nano), "Z") }

// Find returns heard row ids matching all given filters. shortcut: scans rows in time
// order and matches words by substring; the underlay lamp (TP-01) replaces the words
// match with surprise scoring.
func Find(ctx context.Context, s *store.Store, words, who, source string, from, to time.Time) ([]int64, error) {
	q := `SELECT id FROM heard WHERE id NOT IN (SELECT covers FROM heard WHERE covers IS NOT NULL)`
	var args []any
	if source != "" {
		q += ` AND source=?`
		args = append(args, source)
	}
	if !from.IsZero() {
		q += ` AND rtrim(at,'Z') >= ?`
		args = append(args, Sortable(from))
	}
	if !to.IsZero() {
		q += ` AND rtrim(at,'Z') < ?`
		args = append(args, Sortable(to))
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY at, id`, args...)
	if err != nil {
		return nil, err
	}
	var all []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		all = append(all, id)
	}
	rows.Close()
	ws := strings.Fields(strings.ToLower(words))
	var out []int64
	for _, id := range all {
		b, err := s.HeardBytes(ctx, id)
		if err != nil {
			return nil, err
		}
		r, err := Parse(b)
		if err != nil {
			return nil, err
		}
		// A row is one stretch, message or entry: the words may fall in any of its lines
		// (speech detection splits a sentence at a pause), from the named speaker if any.
		var text strings.Builder
		spoke := who == ""
		for _, l := range r.Lines {
			if who != "" && !strings.EqualFold(l.Speaker, who) {
				continue
			}
			spoke = true
			text.WriteString(strings.ToLower(l.Text) + "\n")
		}
		hit := spoke
		for _, w := range ws {
			if !strings.Contains(text.String(), w) {
				hit = false
			}
		}
		if hit {
			out = append(out, id)
		}
	}
	return out, nil
}

// Quote renders heard rows for one request: who said each line and when.
func Quote(ctx context.Context, s *store.Store, ids []int64) []byte {
	var b strings.Builder
	for _, id := range ids {
		raw, err := s.HeardBytes(ctx, id)
		if err != nil {
			continue
		}
		r, err := Parse(raw)
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "<heard id=\"%d\" source=\"%s\">\n", id, r.Source)
		for _, l := range r.Lines {
			fmt.Fprintf(&b, "%s · %s: %s\n", l.Speaker, l.At, l.Text)
		}
		b.WriteString("</heard>\n")
	}
	return []byte(b.String())
}

// IDs reads the row ids out of a lookup reading.
func IDs(reading []byte) []int64 {
	var out []int64
	for _, ln := range strings.Split(string(reading), "\n")[1:] {
		if id, err := strconv.ParseInt(strings.TrimSpace(ln), 10, 64); err == nil {
			out = append(out, id)
		}
	}
	return out
}
