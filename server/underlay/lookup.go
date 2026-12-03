package underlay

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"plebian/server/store"
)

// Within writes "kept time column c from from to to" as SQL conditions, each led by " AND ",
// and their arguments. A zero from or to is no bound; from is inclusive, to inclusive when
// closed, else exclusive. Kept times are UTC RFC 3339 with trailing zeros dropped, so they
// differ in width and do not sort as text in time order within a second: the 'Z' after the
// last digit sorts after every digit and '.' ("…T10:00:00Z" after "…T10:00:00.52Z"). Every
// kept time of one second sorts from that second written without its Z (a prefix of them
// all, the lowest) to it written with Z (the highest), so c from from's whole second to to's
// whole second with Z is a range c's index serves holding exactly the kept times of those
// seconds; within it, rtrim(c,'Z') sorts as text in time order and cuts inside the edge
// seconds against the bound written without its Z. An exclusive to that is a whole second
// takes none of its own second's kept times, so the range ends at it written without its Z,
// below them all. c is a column name, never a value.
func Within(c string, from, to time.Time, closed bool) (string, []any) {
	bare := func(t time.Time) string { return strings.TrimSuffix(t.UTC().Format(time.RFC3339Nano), "Z") }
	var q string
	var args []any
	if !from.IsZero() {
		q += " AND " + c + " >= ? AND rtrim(" + c + ",'Z') >= ?"
		args = append(args, bare(from.Truncate(time.Second)), bare(from))
	}
	if !to.IsZero() {
		op := "<"
		if closed {
			op = "<="
		}
		hi := bare(to.Truncate(time.Second)) + "Z"
		if !closed && to.Equal(to.Truncate(time.Second)) {
			hi = bare(to)
		}
		q += " AND " + c + " <= ? AND rtrim(" + c + ",'Z') " + op + " ?"
		args = append(args, hi, bare(to))
	}
	return q, args
}

// Find returns heard row ids matching all given filters, in time order (rtrim(at,'Z'), as
// Within), ties in id order. shortcut: scans rows and matches words by substring; the
// underlay lamp (TP-01) replaces the words match with surprise scoring. Words, a line's text
// and who match through one fold, letter for letter: two letters match when Unicode's simple
// upper-case, lower-case or case-fold mapping relates them, directly or through other
// letters ("ΟΔΟΣ" matches "οδος", "ſtop" "stop"; I, i, İ and ı are one class, so "ilik"
// matches "ılık" and "istanbul" "İSTANBUL"); "ß" never matches "ss"; an invalid byte folds
// as U+FFFD, matching an invalid byte or U+FFFD alone. Bounded on both sides,
// its rows come off heard_at as a range whatever the source (the planner would take
// heard_source_tick for a source and walk all its rows), and its reads stay flat in heard's
// size; unbounded with a source, off heard_source_tick (heard_at would walk every source's
// rows). shortcut: bounded on one side only, it walks every row past that bound off
// heard_at, given a source every source's rows past it (heard_at holds no source, and
// heard_source_tick, holding no time, would walk all of the source's rows instead); an
// index on heard(source, at) would serve it. A row a newer reading covers is
// left out by one probe of heard_covers per row the span and the source keep (SQLite runs
// the correlated probe after the other terms whatever their order), not a read of every
// newer reading.
func Find(ctx context.Context, s *store.Store, words, who, source string, from, to time.Time) ([]int64, error) {
	span, at := Within("at", from, to, false)
	q := `SELECT id FROM heard`
	if span != "" {
		q += ` INDEXED BY heard_at`
	} else if source != "" {
		q += ` INDEXED BY heard_source_tick`
	}
	q += ` WHERE NOT EXISTS (SELECT 1 FROM heard c WHERE c.covers=heard.id)` + span
	args := at
	if source != "" {
		q += ` AND source=?`
		args = append(args, source)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY rtrim(at,'Z'), id`, args...)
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
	ws, fw := strings.Fields(fold(words)), fold(who)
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
			if who != "" && fold(l.Speaker) != fw {
				continue
			}
			spoke = true
			text.WriteString(fold(l.Text) + "\n")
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

// fold maps each rune of s to one rune of its class, the runes Unicode's simple upper-case,
// lower-case and case-fold mappings (unicode.ToUpper, ToLower, ToTitle, SimpleFold) relate,
// directly or through other runes: the least rune of the SimpleFold orbit of the rune's
// upper case lowered. Every rune's mappings stay in its SimpleFold orbit but İ's lower case
// (i) and ı's upper case (I), which ToUpper then ToLower carry into the orbit of I and i, so
// I, i, İ and ı fold alike and the other classes are the orbits (TestFoldIsTheClosure holds
// it over every rune). An invalid byte reaches it as U+FFFD, kept.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		r = unicode.ToLower(unicode.ToUpper(r))
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			least = min(least, f)
		}
		return least
	}, s)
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
