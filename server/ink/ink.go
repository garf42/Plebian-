// Package ink is S, the trace a label's uses leave (TP-01): each use fades as
// (turns since)^−d with d = k × (the label's ink at that moment) + α (Pavlik & Anderson's
// spacing model); a use in the current turn counts as one turn old.
//
// Ink is never a sum over every use (ledger L0001). The power law is a mixture of
// exponentials, t^−d = (1/Γ(d)) ∫ e^{du} e^{−e^u t} du, so it is taken on one fixed grid
// of decay rates e^u spaced evenly in u (the trapezoid rule; its error for this
// integrand is the aliasing term of Poisson summation, the same at every age). Each use
// adds its d's weight to one accumulator per rate, and every accumulator decays at its
// own rate: a sum of exponentials (Beylkin & Monzón 2005). A use and a lookup each cost
// one term per rate, whatever a label's history: how long, how many uses, how irregular.
// The grid spans every age the clock can count; TestInkKernel checks it holds the
// kernel within half the deadband, so two labels whose exact inks differ by more than
// the deadband keep their order.
package ink

import (
	"math"

	"plebian/server/core"
)

// Deadband is the kernel's tolerance: the Parameter schedule's deadband (5%, gap G001).
var Deadband = 0.05

// Horizon is the oldest age the grid serves: the float64 clock counts turns exactly up
// to 2^53 and no further.
const Horizon = 1 << 53

// Step, Tail and Top shape the grid; TestInkKernel shows each is the coarsest that keeps
// the kernel within half the deadband: rates Step apart in ln, the slowest Tail e-folds
// below 1/Horizon carrying every slower rate, the fastest Top e-folds above the fastest
// a use's d needs.
const (
	Step = 0.5
	Tail = 4
	Top  = 1
)

// DCap is where d stops mattering after the turn of use: a use with d past it is worth
// at most 2^−DCap two turns on, under the deadband's share of what a label's first use
// (d = α) still holds at the horizon. Such a use is folded with d = DCap; it counts its
// full 1 while it is one turn old, as every use does.
func DCap(alpha float64) float64 { return math.Log2(1/Deadband) + alpha*math.Log2(Horizon) }

var us = grid(Step, Tail, Top)

// grid is the ln-rates of a grid shape, for d up to the cap at the schedule's α.
func grid(step, tail, top float64) []float64 {
	var out []float64
	hi := math.Log(DCap(core.Defaults.DecayAlpha)) + top
	for u := -math.Log(Horizon) - tail; u <= hi; u += step {
		out = append(out, u)
	}
	return out
}

// Approx is the kernel a grid shape gives for one use: its stand-in for age^−d (for
// TestInkKernel, which checks the package's shape and that each coarser one fails).
func Approx(d, age, step, tail, top float64) float64 {
	u := grid(step, tail, top)
	var v float64
	for i, w := range weightsOn(u, step, d) {
		v += w * math.Exp(-math.Exp(u[i])*math.Max(1, age))
	}
	return v
}

var rates = func() []float64 {
	out := make([]float64, len(us))
	for i, u := range us {
		out[i] = math.Exp(u)
	}
	return out
}()

// Rates is the number of accumulators a label keeps.
func Rates() int { return len(rates) }

// weights are one use's share at each rate: Step × e^{du}/Γ(d); the slowest rate also
// takes everything below it, ∫_{−∞}^{u₀} e^{du} du / Γ(d).
func weights(d float64) []float64 { return weightsOn(us, Step, d) }

func weightsOn(us []float64, step, d float64) []float64 {
	lg, _ := math.Lgamma(d)
	w := make([]float64, len(us))
	for i, u := range us {
		c := step
		if i == 0 {
			c = 1/d + step/2
		}
		w[i] = c * math.Exp(d*u-lg)
	}
	return w
}

// State is one label's use history, folded.
type State struct {
	N int       `json:"n"`
	T float64   `json:"t"` // clock of the latest use
	A []float64 `json:"a"` // uses before T, decayed to T, per rate
	F []float64 `json:"f"` // uses at T, per rate
}

// Stale reports a state kept on another grid (or in the earlier bucket form): its uses
// must be replayed with Add.
func (s State) Stale() bool { return s.N > 0 && (len(s.A) != len(rates) || len(s.F) != len(rates)) }

// Ink is Σ_j max(1, now − t_j)^−d_j over the folded history.
func (s State) Ink(now float64) float64 {
	if s.N == 0 || s.Stale() {
		return 0
	}
	gap := math.Max(0, now-s.T)
	var v float64
	for i, r := range rates {
		v += s.A[i]*math.Exp(-r*gap) + s.F[i]*math.Exp(-r*math.Max(1, gap))
	}
	return v
}

// Use records a use at now and returns the d fixed for it.
func (s *State) Use(now, k, alpha float64) float64 {
	s.advance(now)
	d := k*s.Ink(now) + alpha
	s.add(math.Min(d, DCap(alpha)))
	return d
}

// Add records a use whose d was fixed earlier (a replay of the uses table).
func (s *State) Add(now, d, alpha float64) {
	s.advance(now)
	s.add(math.Min(d, DCap(alpha)))
}

// advance moves the latest-use clock to now: what was used at T decays with the rest.
func (s *State) advance(now float64) {
	if s.N == 0 || len(s.A) != len(rates) {
		s.A, s.F, s.T = make([]float64, len(rates)), make([]float64, len(rates)), now
		return
	}
	if now <= s.T {
		return // a use in the latest use's own turn
	}
	gap := now - s.T
	for i, r := range rates {
		s.A[i] = (s.A[i] + s.F[i]) * math.Exp(-r*gap)
		s.F[i] = 0
	}
	s.T = now
}

func (s *State) add(d float64) {
	for i, w := range weights(d) {
		s.F[i] += w
	}
	s.N++
}

// Exact is the reference: every use summed (used by tests on small histories).
func Exact(now float64, times, ds []float64) float64 {
	var v float64
	for i, t := range times {
		v += math.Pow(math.Max(1, now-t), -ds[i])
	}
	return v
}
