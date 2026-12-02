package recall_test

import (
	"os"
	"strconv"
	"testing"
	"time"

	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/recall"
	"plebian/tests/fixtures/year"
)

// SCRATCH: not committed.
func TestScratchYear(t *testing.T) {
	k, _ := strconv.Atoi(os.Getenv("COVER_REACH"))
	recall.CoverReach = k
	recall.CoverWindow, _ = strconv.Atoi(os.Getenv("COVER_WINDOW"))
	t0 := time.Now()
	days, _ := strconv.Atoi(os.Getenv("DAYS"))
	events := year.Year(1)
	l := newLife(t, t.TempDir(), true, false)
	dumped := 0
	resample := os.Getenv("RESAMPLE") != ""
	slept := 0
	for _, e := range events {
		if resample && l.k.Turns()/core.Defaults.SleepTurns > slept {
			slept = l.k.Turns() / core.Defaults.SleepTurns
			if err := l.k.R.ResampleCover(ctx); err != nil {
				t.Fatal(err)
			}
			if err := l.k.R.KeepMedianWord(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if e.Day >= days {
			break
		}
		before := l.retells
		if e.Kind == year.Probe && dumped < 3 {
			now := float64(l.k.Turns() + 1)
			lit := l.k.R.Lamp(ctx, []byte(e.Text+" "), now, nil)
			l.live(e)
			if l.retells > before {
				dumped++
				t.Logf("RETELL day %d %q (fact %q)", e.Day, e.Text, e.Fact.Tellings[0])
				for i, x := range lit {
					if i < 8 {
						t.Logf("   lit %d: %q λ %.1f v %.4f", i, x.Text, x.Lambda, x.V)
					}
				}
				rows, _ := l.k.S.DB.Query(`SELECT id, turn, light, writer, start, stop FROM fragments WHERE turn IS NOT NULL ORDER BY id`)
				type fr struct {
					id, turn    int64
					light       float64
					w           string
					start, stop int
				}
				var all []fr
				for rows.Next() {
					var x fr
					rows.Scan(&x.id, &x.turn, &x.light, &x.w, &x.start, &x.stop)
					all = append(all, x)
				}
				rows.Close()
				for _, x := range all {
					b, _ := l.k.S.TurnBytes(ctx, x.turn)
					txt := string(b[x.start:x.stop])
					if txt == e.Fact.Tellings[0] || txt == e.Fact.Tellings[1] {
						t.Logf("   fact frag %d turn %d light %.4f ink %.4f %s", x.id, x.turn, x.light, l.k.R.Ink(ctx, []byte(txt), grammar.Thread, now), x.w)
					}
				}
			}
			continue
		}
		l.live(e)
		if l.retells > before {
			t.Logf("retell day %d %q", e.Day, e.Text)
		}
	}
	rep, calls := struckRepeats(t, l.k.S)
	var lights []float64
	rows, _ := l.k.S.DB.Query(`SELECT light FROM fragments WHERE turn IS NOT NULL`)
	for rows.Next() {
		var x float64
		rows.Scan(&x)
		lights = append(lights, x)
	}
	rows.Close()
	var dark int
	for _, x := range lights {
		if x < 0.05 {
			dark++
		}
	}
	t.Logf("window %d cands %d in %v; zero %s K=%d days %d: %d turns, %d re-tells, %d repeats in %d calls; %d of %d fragments under 5%% light", recall.CoverWindow, recall.CoverCands, time.Since(t0), l.k.S.Setting(ctx, "cover_zero"), k, days, l.k.Turns(), l.retells, rep, calls, dark, len(lights))
}
