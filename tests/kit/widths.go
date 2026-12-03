package kit

import (
	"strings"
	"time"
)

// Widths is each given second with fractions of every width RFC3339Nano writes, 0 to 9
// digits: the whole second, and .4, .5, .6, .44, .55, .66 … to nine of each, so every
// width falls below, on and above another's at each place.
func Widths(secs ...time.Time) []time.Time {
	var out []time.Time
	for _, s := range secs {
		out = append(out, s)
		for w := 1; w <= 9; w++ {
			for _, d := range "456" {
				ns, _ := time.ParseDuration("0." + strings.Repeat(string(d), w) + "s")
				out = append(out, s.Add(ns))
			}
		}
	}
	return out
}
