package acceptance

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// TextsStatus is the Texts card's status (GET /v1/setup).
func (h *H) TextsStatus() string {
	var s struct {
		Cards []struct{ ID, Status string }
	}
	h.Do("GET", "/v1/setup", nil, &s, true)
	for _, c := range s.Cards {
		if c.ID == "texts" {
			return c.Status
		}
	}
	return ""
}

// TapEmoji is the owner tapping the emoji on the phone, once the phone offers it.
func TapEmoji(h *H, tf *Fixture, emoji string) bool {
	paired := false
	Until(60*time.Second, func() bool {
		b, _ := json.Marshal(map[string]string{"emoji": emoji})
		resp, err := http.Post(tf.URL("/control/phone_tap"), "application/json", strings.NewReader(string(b)))
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		var r struct{ Paired bool }
		json.NewDecoder(resp.Body).Decode(&r)
		paired = r.Paired
		return resp.StatusCode == 200
	})
	return paired && Until(60*time.Second, func() bool { s := h.TextsStatus(); return s == "connected" || strings.HasPrefix(s, "last landing") })
}

// PairTextsWithCookies pairs the texts link from a session signed in elsewhere (G304).
func PairTextsWithCookies(h *H, tf *Fixture) bool {
	var cookies map[string]string
	json.Unmarshal(post(h.T, tf.URL("/control/cookies"), map[string]any{}), &cookies)
	var r struct{ Emoji string }
	if c := h.Do("POST", "/v1/setup/texts", map[string]any{"cookies": cookies}, &r, true); c != 200 {
		h.T.Logf("texts setup: %d %s", c, h.LastBody)
		return false
	}
	return r.Emoji != "" && TapEmoji(h, tf, r.Emoji)
}
