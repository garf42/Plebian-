package acceptance

import (
	"strings"
	"testing"
	"time"
)

func init() {
	type a10 struct {
		sources map[string]int
		paired  bool
		own     int // heard rows holding the owner's own sent text
	}
	var st *a10
	register(Scenario{
		ID: "A10",
		Setup: func(t testing.TB) *H {
			st = &a10{sources: map[string]int{}}
			// Google Messages is the texts fixture's (every Google host maps to it).
			tf := StartFixture(t, "texts", "-user", "owner@example.com")
			h := install(t, "none", "--texts-source", tf.URL(""))
			h.Fixtures["texts"] = tf
			h.Model("anthropic", nil)
			return h
		},
		Drive: func(h *H) {
			tf := h.Fixtures["texts"]
			now := h.Now()
			// A text, once the owner has pasted the Google session's cookies and tapped on the
			// phone the emoji the Texts card shows.
			st.paired = PairTextsWithCookies(h, tf)
			if !st.paired {
				h.T.Logf("texts: the phone did not pair (status %q)", h.TextsStatus())
			}
			// The owner's own sent text first, then Dale's: once Dale's has landed, the owner's
			// had its turn on the stream and stayed out.
			const own = "leaving the yard now"
			post(h.T, tf.URL("/control/inject"), map[string]any{"conversation_id": "c-dale", "message_id": "o1", "sender": "+15550104", "own": true, "text": own, "ts_ms": now.Add(-6 * time.Minute).UnixMilli()})
			post(h.T, tf.URL("/control/inject"), map[string]any{"conversation_id": "c-dale", "message_id": "m1", "sender": "+15550104", "text": "running late, there by 10", "ts_ms": now.Add(-5 * time.Minute).UnixMilli()})
			h.Advance(2 * time.Minute) // past the texts feed's retry after the unpaired first look
			rowsOf := func() []HeardRow { return h.HeardBetween(now.Add(-50*time.Minute), now.Add(90*time.Minute)) }
			Until(90*time.Second, func() bool {
				for _, r := range rowsOf() {
					if r.Source == "text" {
						return true
					}
				}
				return false
			})
			for _, r := range rowsOf() {
				st.sources[r.Source]++
				if strings.Contains(r.Text(), own) {
					st.own++
				}
			}
		},
		Assert: func(h *H, c *C) {
			c.Check("text_landed", st.sources["text"] >= 1 && st.paired, "text rows %d (paired %v)", st.sources["text"], st.paired)
			// Counted only once a text has landed, so a feed that lands nothing passes nothing.
			c.Check("own_text_stays_out", st.sources["text"] >= 1 && st.own == 0, "text rows %d, %d holding the owner's own sent text", st.sources["text"], st.own)
		},
	})
}
