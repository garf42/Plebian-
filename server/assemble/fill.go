package assemble

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strings"

	"plebian/server/grammar"
)

// Gap marks fragments of a reading a request leaves out: a count the harness computed.
func Gap(n int) string { return fmt.Sprintf("<harness kind=\"gap\" fragments=\"%d\"/>\n", n) }

// FillReadings renders readings filled to the line (TP-08: an oversized tool result is
// cut into fragments when written; inside the tail those fragments fill to the line like
// everything else). Each reading is cut as the grammar cut it when it was written; the
// fragments of all of them are ranked by v (ink; a reading's trust sits at 1, and a line
// lighter than the median line is scaled down by its share of it, as in the strata) and
// taken until room is spent. Each reading renders its taken fragments in their own order,
// byte for byte, with a gap marker counting the fragments left out at each place.
func (a *Assembler) FillReadings(ctx context.Context, model string, texts [][]byte, room int, now float64) [][]byte {
	type frag struct {
		r, i   int
		v      float64
		tokens int
	}
	spans := make([][][2]int, len(texts))
	take := make([][]bool, len(texts))
	var fs []frag
	for r, t := range texts {
		spans[r] = grammar.Fragments(t)
		take[r] = make([]bool, len(spans[r]))
		for i, sp := range spans[r] {
			text := t[sp[0]:sp[1]]
			v := a.R.Ink(ctx, text, grammar.Thread, now)
			if w := len(strings.Fields(string(text))); w < a.P.MedianLineWords {
				v *= float64(w) / float64(a.P.MedianLineWords)
			}
			fs = append(fs, frag{r: r, i: i, v: v, tokens: a.Counter.CountText(model, text)})
		}
	}
	sort.SliceStable(fs, func(i, j int) bool { return fs[i].v > fs[j].v })
	used := 0
	for _, f := range fs {
		if used+f.tokens > room {
			continue
		}
		take[f.r][f.i] = true
		used += f.tokens
	}
	out := make([][]byte, len(texts))
	for r, t := range texts {
		var b bytes.Buffer
		gap := func(n int) {
			if b.Len() > 0 && !bytes.HasSuffix(b.Bytes(), []byte("\n")) {
				b.WriteByte('\n')
			}
			b.WriteString(Gap(n))
		}
		left := 0
		for i := 0; i < len(spans[r]); {
			if !take[r][i] {
				left++
				i++
				continue
			}
			if left > 0 {
				gap(left)
				left = 0
			}
			j := i
			for j+1 < len(spans[r]) && take[r][j+1] {
				j++
			}
			b.Write(t[spans[r][i][0]:spans[r][j][1]])
			i = j + 1
		}
		if left > 0 {
			gap(left)
		}
		out[r] = b.Bytes()
	}
	return out
}
