package assemble

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/recall"
)

// Heard lights heard lines past chance for a cue (n.underlay); it returns them quoted,
// with who said each and when, for this request only.
type Heard func(ctx context.Context, cue []byte) []byte

// Cue is what lights a spotlight: the inbound and the agent's last words (the lamp's two
// beams), and for what followed, the owner's words that opened the exchange (or, for a
// clock turn, the turns of its window's past runs), its first turn, the steps it has
// already run and the wall time (for the season).
type Cue struct {
	Inbound, LastWords []byte
	Owner              []byte
	Runs               []int64
	From               int64
	Done               map[string]bool
	At                 time.Time
}

// Spotlight is the quoted record beside the inbound, capped at SpotlightShare of B and
// filled in order: open loops, kept orders among them; strikes waiting for a rebuild;
// what followed; then lit lines and heard lines lit past chance (a third each, room heard
// lines leave going to lit lines); use counts ride with lit lines. Every line is a
// byte-exact span or a count the harness computed: an open redline is its failed call and
// the reading it failed with, each from the turn that holds it (openRedline).
func (a *Assembler) Spotlight(ctx context.Context, model string, B int, cue Cue, inView map[int64]bool, heard Heard, now float64) ([]byte, []int64) {
	inbound, lastWords := cue.Inbound, cue.LastWords
	capTokens := int(float64(B) * a.P.SpotlightShare)
	var b bytes.Buffer
	var shown []int64
	used := 0
	put := func(s string) bool {
		n := a.Counter.CountText(model, []byte(s))
		if used+n > capTokens {
			return false
		}
		b.WriteString(s)
		used += n
		return true
	}
	// Open loops first: redlines, questions, kept orders.
	rows, err := a.S.DB.QueryContext(ctx, `SELECT id, kind, text, opened_turn, COALESCE(call_turn, 0), COALESCE(call_id, '') FROM loops WHERE closed_turn IS NULL ORDER BY id`)
	if err == nil {
		type loop struct {
			id         int64
			kind, text string
			turn, call int64
			callID     string
		}
		var ls []loop
		for rows.Next() {
			var l loop
			rows.Scan(&l.id, &l.kind, &l.text, &l.turn, &l.call, &l.callID)
			ls = append(ls, l)
		}
		rows.Close()
		for _, l := range ls {
			alts := []string{fmt.Sprintf("<open kind=\"%s\" turn=\"%d\">%s</open>\n", l.kind, l.turn, l.text)}
			if l.kind == "redline" {
				alts = a.openRedline(ctx, l.turn, l.call, l.callID)
			}
			placed := len(alts) == 0 // a redline whose call the store does not hold has no line
			for _, line := range alts {
				if placed = put(line); placed {
					break
				}
			}
			if !placed {
				break
			}
		}
	}
	// Strikes a frozen band can't show yet ride here until its next rebuild (TP-07).
	st := a.load(ctx)
	struck := map[int64]bool{}
	for _, band := range []struct {
		lines []int64
		after int64
	}{{st.Shown.Deep.unstruck(), st.Shown.Deep.Loop}, {st.Shown.Recent.unstruck(), st.Shown.Recent.Loop}} {
		for _, l := range a.R.StruckLines(ctx, band.lines, band.after) {
			if !struck[l.Fragment] && put(fmt.Sprintf("<struck turn=\"%d\" who=\"%s\">%s</struck>\n", l.Turn, l.Writer, l.Text)) {
				struck[l.Fragment] = true
				shown = append(shown, l.Fragment)
			}
		}
	}
	// Signature check: new writing (the owner's words that opened this exchange, the
	// newest sheet's words and calls) that reuses struck wording rarer than the store's
	// median word brings back the call that failed with it, next to its redline (TP-02
	// step 9, TP-07): the reading it failed with, whole, or its first fragment and a gap
	// marker when the whole does not fit.
	for _, rc := range a.R.Signatures(ctx, a.writing(ctx, cue.Owner), int64(now), inView) {
		if struck[rc.Fragment] {
			continue
		}
		line := func(reading string) string {
			return fmt.Sprintf("<struck turn=\"%d\" who=\"agent\" tool=\"%s\">%s</struck>\n<redline turn=\"%d\" closed=\"%d\">%s</redline>\n", rc.Turn, rc.Tool, rc.Call, rc.ReadTurn, rc.Closed, reading)
		}
		ok := put(line(string(rc.Reading)))
		if frs := grammar.Fragments(rc.Reading); !ok && len(frs) > 1 {
			ok = put(line(string(rc.Reading[frs[0][0]:frs[0][1]]) + "\n" + Gap(len(frs)-1)))
		}
		if ok {
			struck[rc.Fragment] = true
			shown = append(shown, rc.Fragment)
		}
	}
	// What followed: the steps that came next when the owner said this before (TP-04),
	// with the owner's last two replies to a step that waited for one, a draft's tally and
	// what a struck call was redone as.
	for _, f := range a.R.Followed(ctx, cue.Owner, lastWords, cue.Runs, cue.From, cue.At, cue.Done) {
		season := 0
		if f.Season {
			season = 1
		}
		tally := ""
		if t := f.Tally; t != nil {
			tally = fmt.Sprintf(" as_drafted=\"%d\" changed=\"%d\" turned_down=\"%d\"", t.AsDrafted, t.Changed, t.TurnedDown)
		}
		line := fmt.Sprintf("<followed tool=\"%s\" n=\"%d\" worked=\"%d\" of=\"%d\" season=\"%d\" turn=\"%d\"%s>%s</followed>\n", f.Tool, f.N, f.Worked, f.Of, season, f.Turn, tally, f.Wording)
		for _, rp := range f.Replies {
			line += fmt.Sprintf("<reply turn=\"%d\">%s</reply>\n", rp.Turn, rp.Text)
		}
		if rd := f.Redone; rd != nil {
			line += fmt.Sprintf("<redone turn=\"%d\">%s</redone>\n", rd.Turn, rd.Text)
		}
		if !put(line) {
			break
		}
	}
	rest := capTokens - used
	third := rest / 3
	// Lit lines: two beams, half the light each (the inbound, the agent's last words).
	// Each brings back its exchange (TP-01 λ): a lit report rides with the call it answers,
	// the two whole or neither, in the lit lines' room; the owner's and the agent's words of
	// its exchange, in order, in the exchanges' third, once per exchange, less what the tail
	// already shows and a part the lit line stands for. What is shown is only what is written:
	// what the request carries is what was in view.
	type unit struct {
		line string
		ids  []int64
		ex   recall.Exchange
		text string // the lit line's text, which its exchange's words leave out
	}
	var units []unit
	seen := map[int64]bool{}
	for k, cue := range [][]byte{inbound, lastWords} {
		if len(bytes.TrimSpace(cue)) == 0 {
			continue
		}
		for i, l := range a.R.Lamp(ctx, cue, now, inView) {
			if seen[l.Fragment] || i >= 8 {
				continue
			}
			seen[l.Fragment] = true
			ex := a.R.ExchangeOf(ctx, l, int64(now))
			u := unit{line: fmt.Sprintf("<lit beam=\"%d\" turn=\"%d\">%s</lit>\n", k+1, l.Turn, l.Text), ids: []int64{l.Fragment}, ex: ex, text: l.Text}
			if c := ex.Action; c != nil {
				u.line += fmt.Sprintf("<call turn=\"%d\" tool=\"%s\">%s</call>\n", c.Turn, c.Tool, c.Text)
				u.ids = append(u.ids, c.Fragments...)
			}
			units = append(units, u)
		}
	}
	var heardText []byte
	if heard != nil {
		heardText = heard(ctx, inbound)
	}
	heardBudget := third
	if n := a.Counter.CountText(model, heardText); n < heardBudget {
		heardBudget = n
	}
	// A third each for lit lines, the exchanges they bring back and heard lines; room heard
	// lines leave goes to lit lines, and counts ride with them. Each is filled in rank order,
	// a line longer than the room left giving way to the next.
	exBudget := third
	litBudget := rest - heardBudget - exBudget - third/3
	lused, eused := 0, 0
	opened := map[int64]bool{} // exchanges written: each comes once
	for _, u := range units {
		n := a.Counter.CountText(model, []byte(u.line))
		if lused+n > litBudget {
			continue
		}
		b.WriteString(u.line)
		shown = append(shown, u.ids...)
		lused += n
		if opened[u.ex.Turn] {
			continue
		}
		var lines strings.Builder
		var ids []int64
		for _, w := range u.ex.Words {
			if len(bytes.TrimSpace(w.Text)) == 0 || string(w.Text) == u.text || allIn(w.Fragments, inView) {
				continue
			}
			fmt.Fprintf(&lines, "<line turn=\"%d\" who=\"%s\">%s</line>\n", w.Turn, w.Kind, w.Text)
			ids = append(ids, w.Fragments...)
		}
		if lines.Len() == 0 {
			continue
		}
		block := fmt.Sprintf("<exchange turn=\"%d\">\n%s</exchange>\n", u.ex.Turn, lines.String())
		if m := a.Counter.CountText(model, []byte(block)); eused+m <= exBudget {
			b.WriteString(block)
			shown = append(shown, ids...)
			eused += m
			opened[u.ex.Turn] = true
		}
	}
	if len(heardText) > 0 && a.Counter.CountText(model, heardText) <= heardBudget {
		b.Write(heardText)
	}
	// Use counts for the inbound's rarest words, in each body apart.
	type wc struct {
		w    string
		info float64
	}
	var ws []wc
	for _, t := range grammar.Tokenize(inbound) {
		if grammar.IsWord(t) {
			if id, ok := a.G.Terminal(string(t)); ok {
				ws = append(ws, wc{string(t), a.R.Info(ctx, id, grammar.Thread)})
			}
		}
	}
	sort.SliceStable(ws, func(i, j int) bool { return ws[i].info > ws[j].info })
	done := map[string]bool{}
	for i := 0; i < len(ws) && len(done) < 3; i++ {
		w := strings.ToLower(ws[i].w)
		if done[w] {
			continue
		}
		done[w] = true
		c := a.R.Counts(ctx, ws[i].w)
		b.WriteString(fmt.Sprintf("<harness kind=\"counts\" word=%q thread=\"%d\" heard=\"%d\" first_turn=\"%d\" last_turn=\"%d\"/>\n", ws[i].w, c.Thread, c.Heard, c.FirstTurn, c.LastTurn))
	}
	if b.Len() == 0 {
		return nil, shown
	}
	return append(append([]byte("<spotlight>\n"), b.Bytes()...), []byte("</spotlight>")...), shown
}

// writing is the new writing the signature check reads (TP-07): the owner's words that
// opened this exchange and the newest sealed sheet's words and calls, which no request
// carried before this one.
func (a *Assembler) writing(ctx context.Context, owner []byte) []byte {
	w := append([]byte(nil), owner...)
	var n int64
	a.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM turns`).Scan(&n)
	if sh, err := a.S.Turn(ctx, n); err == nil {
		for _, p := range sh.Parts {
			if p.Kind == core.PartAgent || p.Kind == core.PartCall {
				w = append(append(w, ' '), p.Text...)
			}
		}
	}
	return w
}

// openRedline renders an open redline as spans (TP-T3, TP-07: an open redline is a
// reading with first claim on the spotlight): the call that failed, byte for byte from its
// turn, then the reading it failed with, from the turn that holds it, whole or as its
// first fragment and a gap marker when the whole does not fit; the caller takes the first
// that fits. While the reading is still the inbound beside this spotlight (its turn not
// yet sealed) the call rides alone. Nil when the store holds no such call.
func (a *Assembler) openRedline(ctx context.Context, opened, callTurn int64, callID string) []string {
	sh, err := a.S.Turn(ctx, callTurn)
	if err != nil {
		return nil
	}
	var call *core.Part
	for i := range sh.Parts {
		if p := &sh.Parts[i]; p.Kind == core.PartCall && strings.HasPrefix(p.Meta, callID+" ") {
			call = p
			break
		}
	}
	if call == nil {
		return nil
	}
	_, tool, _ := strings.Cut(call.Meta, " ")
	head := fmt.Sprintf("<open kind=\"redline\" turn=\"%d\" tool=\"%s\">%s</open>\n", callTurn, tool, call.Text)
	readTurn, reading := a.R.FailedReading(ctx, opened, callTurn, callID)
	if reading == nil {
		return []string{head}
	}
	red := func(r string) string { return head + fmt.Sprintf("<redline turn=\"%d\">%s</redline>\n", readTurn, r) }
	alts := []string{red(string(reading))}
	if frs := grammar.Fragments(reading); len(frs) > 1 {
		alts = append(alts, red(string(reading[frs[0][0]:frs[0][1]])+"\n"+Gap(len(frs)-1)))
	}
	return alts
}

// allIn reports fragments that are all in view (none is not).
func allIn(ids []int64, inView map[int64]bool) bool {
	for _, id := range ids {
		if !inView[id] {
			return false
		}
	}
	return len(ids) > 0
}
