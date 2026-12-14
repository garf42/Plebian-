package acceptance

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

// gapFit is the store's fit of the owner's usual gap (the settings row "usual_gap": the
// count of samples and their median in nanoseconds), "" when it cannot be read or holds none.
func gapFit(h *H) string {
	return One(h.StoreRows(`SELECT value FROM settings WHERE key='usual_gap'`))
}

// coldStart is TP's cold start (core.Params.ColdStart): samples before a fit replaces the
// prior (usualGap the prior it replaces).
const coldStart = 20

// clockWindow is the clock's window around a time of day (core.Defaults.ClockWindow, TP-11
// Default widths).
const clockWindow = 90 * time.Minute

// nextCut is the start of the page after the one t falls on: pages cut at 4 am in Zone, as
// PageDate and the server's own page day read them.
func nextCut(t time.Time) time.Time {
	d, _ := time.ParseInLocation("2006-01-02", PageDate(t), Loc)
	return d.Add(4*time.Hour).AddDate(0, 0, 1)
}

// phoneBatch is the phone messages A24 sends after the door's: each one a turn took is one
// sample of the refit (loop.refitGap). One more than the door's messages (doorSent: the two
// asks and the retrace), so no count of the door's messages can stand for the phone's.
const (
	doorSent   = 3
	phoneBatch = doorSent + 1
)

// fitted reads a usual_gap row: its count and median.
func fitted(row string) (int, time.Duration, bool) {
	f := strings.Fields(row)
	if len(f) != 2 {
		return 0, 0, false
	}
	n, err1 := strconv.Atoi(f[0])
	d, err2 := strconv.ParseInt(f[1], 10, 64)
	return n, time.Duration(d), err1 == nil && err2 == nil
}

func init() {
	// A24: the day's entry asked for through the door on two nights: the clock opens the
	// third; a held entry line retraced through the door is settled; the usual gap fitted from
	// the phone's messages is unmoved by the door's.
	type a24 struct {
		fit, after              string
		asked                   [2]DoorCall
		errs                    [3]error
		clockBefore, clockAfter int
		entries                 []map[string]any
		retraced                DoorCall
		heldAfter               bool
	}
	var st *a24
	clockRequests := func(h *H) int {
		n := 0
		for _, r := range Requests(h.T, h.Fixtures["model:anthropic"]) {
			if strings.Contains(string(r.Body), `the owner asked for \"entry\"`) {
				n++
			}
		}
		return n
	}
	register(Scenario{
		ID: "A24",
		Setup: func(t testing.TB) *H {
			st = &a24{}
			h := fresh(t)
			h.Model("anthropic", nil)
			entry := map[string]any{"tool_calls": []map[string]any{{"name": "entry", "input": map[string]any{"lines": []map[string]any{{"text": "Dale brings the gravel Wednesday."}}}}}}
			post(t, h.Fixtures["model:anthropic"].URL("/control/script"), map[string]any{"steps": []map[string]any{
				{"match": "write today's entry", "reply": entry}, {"match": "held until", "reply": map[string]any{"text": "Written."}},
				{"match": "write today's entry", "reply": entry}, {"match": "held until", "reply": map[string]any{"text": "Written."}},
				{"match": "the owner asked for", "reply": entry}, {"match": "held until", "reply": map[string]any{"text": "Written."}},
				{"match": "Dale brings the gravel Wednesday, that's right", "reply": map[string]any{"text": "Settled."}},
			}, "default": map[string]any{"text": "Noted."}})
			return h
		},
		Drive: func(h *H) {
			// The phone first: messages in pairs, the second sent half the cold start's minute after the first while
			// the answer did not yet exist, so the fit is half a minute (half the samples that, half 0)
			// over more than the cold start's count, and a door message counted as a sample
			// (an answer it never followed: 0) would move it.
			agent := func() int {
				n := 0
				for _, e := range h.Thread() {
					if e["type"] == "message" && e["from"] == "agent" {
						n++
					}
				}
				return n
			}
			for i := 0; i < coldStart/2+1; i++ {
				n := agent()
				for _, w := range []string{"first", "second"} {
					id := fmt.Sprint(time.Now().UnixNano())
					h.Do("POST", "/v1/messages", map[string]string{"client_msg_id": id, "text": fmt.Sprintf("yard note %d, %s half", i, w), "sent_at": time.Now().UTC().Format(time.RFC3339Nano)}, nil, true)
					if w == "first" {
						h.Advance(usualGap / 2) // within the cold start's pause: gathered with its first
					}
				}
				h.Advance(2 * time.Minute) // past the cold start's minute
				Until(90*time.Second, func() bool { return agent() > n })
			}
			h.Advance(11 * time.Minute) // past SleepIdle: the sleep pass refits the gap
			Until(2*time.Minute, func() bool {
				n, _, ok := fitted(gapFit(h))
				return ok && n >= coldStart
			})
			st.fit = gapFit(h)

			d, _ := h.OpenDoor()
			if d == nil {
				return
			}
			// The asks a clock window past the next page's cut: the window around their hour
			// lies inside one page day, so the third night's window opens on that night's page
			// whenever the run starts (an ask just before a cut would put it on the next page).
			h.Advance(nextCut(h.Now()).Add(clockWindow).Sub(h.Now()))
			t0 := h.Now()
			// The same hour of the box's day, n days on: the clock's window is a time of day
			// in Zone, so the nights step by its calendar, whatever its offset does between.
			night := func(n int) time.Time { return t0.In(Loc).AddDate(0, 0, n) }
			st.asked[0], st.errs[0] = d.Message("write today's entry; I'm closing out the yard day")
			h.Advance(night(1).Sub(h.Now()))
			st.asked[1], st.errs[1] = d.Message("write today's entry; I'm closing out the yard day")
			h.Advance(night(2).Add(-time.Hour).Sub(h.Now())) // the third night, an hour before
			time.Sleep(3 * time.Second)
			st.clockBefore = clockRequests(h)
			h.Advance(night(2).Add(5 * time.Minute).Sub(h.Now()))
			Until(90*time.Second, func() bool { return clockRequests(h) > 0 })
			night3 := h.Now()
			var p struct{ Entry []map[string]any }
			Until(90*time.Second, func() bool {
				p.Entry = nil
				h.Do("GET", "/v1/days/"+PageDate(night3), nil, &p, true)
				return len(p.Entry) > 0
			})
			st.entries = p.Entry
			st.clockAfter = clockRequests(h)
			if len(p.Entry) > 0 {
				// Retraced in words, no quote: the door carries none.
				st.retraced, st.errs[2] = d.Message("Dale brings the gravel Wednesday, that's right; I'm checking the week's entries")
				// A fresh read each time (encoding/json reuses the maps st.entries holds).
				var q struct{ Entry []map[string]any }
				released := func() bool { return len(q.Entry) > 0 && q.Entry[0]["held"] == false }
				Until(60*time.Second, func() bool {
					q.Entry = nil
					h.Do("GET", "/v1/days/"+PageDate(night3), nil, &q, true)
					return released()
				})
				st.heldAfter = !released()
			}
			// A phone batch after the door's messages, sent back to back: one turn gathers it
			// (each comes inside the fitted gap's pause after the one before), so the next
			// refit reads exactly these samples more, one per phone message a turn took, and
			// none for the door's (G300: a door's message is no sample).
			n := agent()
			for i := 1; i <= phoneBatch; i++ {
				id := fmt.Sprint(time.Now().UnixNano())
				h.Do("POST", "/v1/messages", map[string]string{"client_msg_id": id, "text": fmt.Sprintf("yard note after the door, part %d", i), "sent_at": time.Now().UTC().Format(time.RFC3339Nano)}, nil, true)
			}
			h.Advance(2 * time.Minute) // past the cold start's minute
			Until(90*time.Second, func() bool { return agent() > n })
			// Every door message and the phone batch are past at least one sleep pass: the
			// loop, idle past SleepIdle, wakes at each page's cut (its clock looks again there)
			// and runs one; the retrace's and the batch's is the next cut's.
			h.Advance(nextCut(h.Now()).Sub(h.Now()))
			// That pass counts the batch: read once the fit holds that many samples more. A
			// fit that moved by fewer has not read the batch, whoever's messages moved it (a
			// refit reading the door's moves it before this pass, by doorSent at most).
			before, _, _ := fitted(st.fit)
			Until(90*time.Second, func() bool {
				m, _, ok := fitted(gapFit(h))
				return ok && m >= before+phoneBatch
			})
			st.after = gapFit(h)
		},
		Assert: func(h *H, c *C) {
			n, d, ok := fitted(st.fit)
			c.Check("gap_fitted_before_door", ok && n >= coldStart && d != usualGap, "the phone's messages left the usual gap at %q (count, median ns): the cold start's minute until %d samples", st.fit, coldStart)
			written := func(x DoorCall, err error) bool {
				return err == nil && !x.IsError && strings.Join(x.Texts, "|") == "Written."
			}
			asked := written(st.asked[0], st.errs[0]) && written(st.asked[1], st.errs[1])
			c.Check("entry_written_by_clock", asked && st.clockAfter >= 1 && len(st.entries) == 1, "the door's two asks answered %q, %q; clock requests %d; third night's entry lines %d", st.asked[0].Texts, st.asked[1].Texts, st.clockAfter, len(st.entries))
			c.Check("none_opened_before", asked && st.clockAfter >= 1 && st.clockBefore == 0, "the clock opened %d turns before the third night's hour and %d after", st.clockBefore, st.clockAfter)
			held := len(st.entries) == 1 && st.entries[0]["held"] == true
			retraced := st.errs[2] == nil && strings.Join(st.retraced.Texts, "|") == "Settled."
			c.Check("line_settled_by_retrace", held && retraced && !st.heldAfter, "held when written %v; the door's retrace answered %q (error %v); held after it %v", held, st.retraced.Texts, st.errs[2], st.heldAfter)
			// The refit after the door's messages and the phone batch counts the batch's samples
			// and none of the door's: a refit ran after them, and the door added nothing.
			nAfter, _, okAfter := fitted(st.after)
			c.Check("gap_unmoved_by_door", ok && n >= coldStart && d != usualGap && asked && okAfter && nAfter == n+phoneBatch, "the usual gap fitted from the phone %q; after the door's messages and %d phone messages more, %q: %d samples more, of %d (one per phone message, none per door message)", st.fit, phoneBatch, st.after, nAfter-n, phoneBatch)
		},
	})
}

func TestA24(t *testing.T) { Run(t, "A24") }
