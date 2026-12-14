package acceptance

import (
	"strings"
	"testing"
	"time"
)

// a10Reply is the agent's answer, through the door, to a question the landed text answers.
const a10Reply = "Dale is running late; he said he'd be there by 10."

func init() {
	type a10 struct {
		sources map[string]int
		paired  bool
		own     int // heard rows holding the owner's own sent text
		// the text's line (who, at); the door's answer to a question about it; the line the
		// model's requests quoted it with
		speaker, lineAt string
		answer          DoorCall
		answerErr       error
		quoted          string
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
			// A question through the door, answered from the landed text (A10's door clause).
			h.Model("anthropic", []map[string]any{
				{"match": "when is Dale", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "lookup", "input": map[string]any{"words": "running late"}}}}},
				text(a10Reply),
			})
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
				for _, l := range r.Lines {
					if r.Source == "text" && strings.Contains(strings.ToLower(l.Text), "running late") {
						st.speaker, st.lineAt = l.Speaker, l.At
					}
				}
			}
			if d, _ := h.OpenDoor(); d != nil && st.speaker != "" {
				st.answer, st.answerErr = d.Message("when is Dale getting here?")
				st.quoted = quotedLine(h, "running late")
			}
		},
		Assert: func(h *H, c *C) {
			c.Check("text_landed", st.sources["text"] >= 1 && st.paired, "text rows %d (paired %v)", st.sources["text"], st.paired)
			// Counted only once a text has landed, so a feed that lands nothing passes nothing.
			answered := st.answerErr == nil && !st.answer.IsError && strings.Join(st.answer.Texts, "|") == a10Reply
			c.Check("door_question_from_text", answered && st.speaker != "" && st.lineAt != "" && strings.Contains(st.quoted, st.speaker+" · "+st.lineAt),
				"the door's call answered %q (error %v); the text's line is %s at %s; the request quoted %q", st.answer.Texts, st.answerErr, st.speaker, st.lineAt, st.quoted)
			c.Check("own_text_stays_out", st.sources["text"] >= 1 && st.own == 0, "text rows %d, %d holding the owner's own sent text", st.sources["text"], st.own)
		},
	})
}
