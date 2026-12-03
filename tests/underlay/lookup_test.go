package underlay_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"plebian/server/store"
	"plebian/server/underlay"
)

// add keeps a row of the source made at at, a newer reading of covers when covers is not 0.
func (e *env) add(t *testing.T, source string, at time.Time, covers int64, lines ...underlay.Line) int64 {
	k := at.Format(time.RFC3339Nano)
	for i := range lines {
		lines[i].At = k
	}
	r := underlay.Row{Source: source, Lines: lines}
	id, err := e.s.AddHeard(ctx, store.HeardRow{Source: source, At: k, End: k, Bytes: r.Bytes(), Covers: covers, Landed: k})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// Every lookup of the words, who and source given (each word and speaker in one case and
// another, a speaker whose name another's begins with, a source that holds rows and one
// that holds none, bounded and not) finds exactly the rows, in time order and ties in id
// order (rows of one second at every width, one added after a later one), a plain filter
// of the rows written down finds: a row a newer reading covers never, its newer reading in
// its place; a source's rows only; given who, a row in which that speaker, whatever its
// case, spoke, the words counted in that speaker's lines alone; every word, whatever its
// case, in some line of the row, never across two of its lines. Two letters match where
// strings.EqualFold matches them or both are among I, i, İ and ı (İ lowers to i, ı uppers to
// I, outside the orbits EqualFold compares by); a word is in a line where some run of the
// line's letters as long as the word matches it letter for letter, and a speaker is who
// where its letters, a space among them, match who's. Rows, words and speakers hold letters
// whose lower case is not their fold (Σ lowers to σ, never ς; ſ and K, the Kelvin sign, fold
// with s and k), ẞ, which folds with ß and never with ss, İ and ı, "?", and invalid bytes,
// one and two in a row, and a speaker holds a space before its name: an invalid byte
// matches an invalid byte or U+FFFD alone, never "?".
func TestLookupFilters(t *testing.T) {
	e := open(t)
	t0 := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	sec := func(n int) time.Time { return t0.Add(time.Duration(n) * time.Second) }
	type kept struct {
		id      int64
		source  string
		at      time.Time
		lines   []underlay.Line
		covered bool
	}
	var rows []*kept
	add := func(source string, at time.Time, covers *kept, lines ...underlay.Line) *kept {
		var c int64
		if covers != nil {
			c, covers.covered = covers.id, true
		}
		k := &kept{e.add(t, source, at, c, lines...), source, at, lines, false}
		rows = append(rows, k)
		return k
	}
	l := func(who, text string) underlay.Line { return underlay.Line{Speaker: who, Text: text} }
	add("talk", sec(0), nil, l("Voice 1", "The Gravel comes"), l("Ana", "on WEDNESDAY"))
	older := add("talk", sec(1), nil, l("voice 2", "gravel comes Wednesday"))
	add("talk", sec(1), older, l("Ana", "gravel comes Thursday"))
	add("mail", sec(2), nil, l("Ana", "Gravel invoice attached"))
	add("text", sec(3), nil, l("BOB", "gravel Wednesday"), l("Ana", "thursday then"))
	add("calendar", sec(5), nil, l("Ana", "pick up gravel"))
	add("talk", sec(4).Add(5e8), nil, l("Voice 12", "gravel comes Wednesday"))
	add("text", sec(4), nil, l("Ana", "the gra"), l("Ana", "vel Thursday"))
	add("mail", sec(4).Add(52e7), nil, l("ana", "gravel thursday"))
	add("mail", sec(2).Add(3e8), nil, l("ΝΙΚΟΣ", "Η ΟΔΟΣ ΚΛΕΙΣΤΗ"))
	add("talk", sec(7), nil, l("Ana", "κλειστή οδος, gravel Thursday"))
	add("text", sec(6), nil, l("\u212Aim", "ſtop the gravel"))
	add("calendar", sec(3).Add(7e8), nil, l("Ana", "STRAẞE gravel"))
	add("text", sec(2).Add(6e8), nil, l("İrem", "İSTANBUL trip"))
	add("talk", sec(3).Add(2e8), nil, l("Ana", "ılık gravel"))
	add("mail", sec(4).Add(1e8), nil, l("Ana", "bad\xffbyte"))
	add("mail", sec(6).Add(3e8), nil, l("Ana", "a \uFFFD mark"))
	add("text", sec(1).Add(9e8), nil, l("Ana", "gravel?"))
	add("talk", sec(5).Add(4e8), nil, l("Ana", "two\xff\xfebytes"))
	add("mail", sec(3).Add(5e8), nil, l("bad\xffname", "gravel note"))
	add("talk", sec(6).Add(8e8), nil, l(" Ana", "gravel aside"))
	inTime := slices.Clone(rows)
	slices.SortStableFunc(inTime, func(a, b *kept) int { return a.at.Compare(b.at) })

	letter := func(a, b rune) bool {
		return strings.EqualFold(string(a), string(b)) || strings.ContainsRune("Ii\u0130\u0131", a) && strings.ContainsRune("Ii\u0130\u0131", b)
	}
	match := func(a, b []rune) bool { return slices.EqualFunc(a, b, letter) }
	var wrong []string
	n := 0
	for _, words := range []string{"", "gravel", "GRAVEL wednesday", "gravel thursday", "comes wednesday", "invoice", "Thursday", "οδος", "ΟΔΟΣ", "STOP", "straße", "strasse", "istanbul", "İSTANBUL", "ISTANBUL", "ılık", "ILIK", "ilik", "\xff", "bad\xffbyte", "?", "\xff\xfe"} {
		for _, who := range []string{"", "ana", "ANA", "Voice 1", "voice 2", "bob", "nobody", "νικος", "kim", "irem", "İREM", "bad\xffname", "BAD\uFFFDNAME", "bad?name"} {
			for _, source := range []string{"", "talk", "mail", "text", "nowhere"} {
				for _, span := range [][2]time.Time{{}, {sec(1), sec(5)}} {
					got, err := underlay.Find(ctx, e.s, words, who, source, span[0], span[1])
					if err != nil {
						t.Fatal(err)
					}
					var want []int64
					for _, r := range inTime {
						if r.covered || source != "" && r.source != source || !span[0].IsZero() && (r.at.Before(span[0]) || !r.at.Before(span[1])) {
							continue
						}
						var said []string
						for _, ln := range r.lines {
							if who == "" || match([]rune(ln.Speaker), []rune(who)) {
								said = append(said, ln.Text)
							}
						}
						hit := len(said) > 0
						for _, w := range strings.Fields(words) {
							hit = hit && slices.ContainsFunc(said, func(s string) bool {
								rs, rw := []rune(s), []rune(w)
								for i := 0; i+len(rw) <= len(rs); i++ {
									if match(rs[i:i+len(rw)], rw) {
										return true
									}
								}
								return false
							})
						}
						if hit {
							want = append(want, r.id)
						}
					}
					n++
					if !slices.Equal(got, want) {
						wrong = append(wrong, fmt.Sprintf("words %q who %q source %q from %v: found %v, want %v", words, who, source, span[0].Format(time.TimeOnly), got, want))
					}
				}
			}
		}
	}
	if len(wrong) > 0 {
		t.Fatalf("%d of %d lookups found wrong, the first: %v", len(wrong), n, wrong[:min(len(wrong), 3)])
	}
}
