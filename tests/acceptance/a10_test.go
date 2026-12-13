package acceptance

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func init() {
	type a10 struct {
		sources       map[string]int
		emoji         string
		signedIn      bool   // the owner signed into Google in the live view
		passwordFound string // where the Google password turned up under the root, if anywhere
	}
	var st *a10
	register(Scenario{
		ID: "A10",
		Setup: func(t testing.TB) *H {
			st = &a10{sources: map[string]int{}}
			// Google Messages and the Google sign-in are the texts fixture's (every Google host
			// maps to it); the sign-in runs in the box's browser.
			tf := StartFixture(t, "texts", "-user", "owner@example.com")
			h := install(t, "none", "--browser-from", os.Getenv("PLEBIAN_BROWSER_FROM"), "--texts-source", tf.URL(""))
			h.Fixtures["texts"] = tf
			h.Model("anthropic", nil)
			return h
		},
		Drive: func(h *H) {
			tf := h.Fixtures["texts"]
			now := h.Now()
			// A text, once the owner has signed into Google in the live view and tapped on the
			// phone the emoji the Texts card shows.
			pw := fmt.Sprint(tf.Info["key"])
			st.signedIn = h.SignInTexts(fmt.Sprint(tf.Info["user"]), pw)
			st.emoji = h.TextsEmoji()
			if !TapEmoji(h, tf, st.emoji) {
				h.T.Logf("texts: the phone did not pair on %q (status %q)", st.emoji, h.TextsStatus())
			}
			out, _ := sudo("grep", "-r", "-l", "-F", pw, filepath.Join(h.Root, "data")).Output()
			st.passwordFound = strings.TrimSpace(string(out))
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
			}
		},
		Assert: func(h *H, c *C) {
			c.Check("text_landed", st.sources["text"] >= 1 && st.emoji != "" && st.signedIn, "text rows %d (emoji %q, signed in live %v)", st.sources["text"], st.emoji, st.signedIn)
			c.Check("google_password_nowhere", st.signedIn && st.passwordFound == "", "the Google password is in %s", st.passwordFound)
		},
	})
}

