package acceptance

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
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

// TextsEmoji waits for the Texts card to show the emoji to tap, and returns it.
func (h *H) TextsEmoji() string {
	var emoji string
	Until(90*time.Second, func() bool {
		s := h.TextsStatus()
		emoji = strings.TrimPrefix(s, "emoji ")
		return emoji != s
	})
	return emoji
}

// SignInTexts is the owner signing into Google in the live view of the Texts sign-in:
// typing into the fake Google's page by hand (the wheel is the owner's from the start),
// until the server closes the view with the cookies in hand. It reports a normal close.
func (h *H) SignInTexts(user, password string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws://"+h.Addr+"/v1/browser/live?sign_in=texts", &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + h.Token}}})
	if err != nil {
		h.T.Logf("sign-in view: %v", err)
		return false
	}
	defer c.CloseNow()
	frame, closed := make(chan struct{}, 1), make(chan websocket.StatusCode, 1)
	go func() {
		for {
			typ, _, err := c.Read(ctx)
			if err != nil {
				closed <- websocket.CloseStatus(err)
				return
			}
			if typ == websocket.MessageBinary {
				select {
				case frame <- struct{}{}:
				default:
				}
			}
		}
	}()
	select { // the sign-in page is on view
	case <-frame:
	case <-ctx.Done():
		return false
	}
	for _, in := range []map[string]any{{"type": "key", "key": "Tab"}, {"type": "key", "text": user}, {"type": "key", "key": "Tab"},
		{"type": "key", "text": password}, {"type": "key", "key": "Enter"}} {
		b, _ := json.Marshal(in)
		c.Write(ctx, websocket.MessageText, b)
		time.Sleep(200 * time.Millisecond)
	}
	select {
	case code := <-closed:
		return code == websocket.StatusNormalClosure
	case <-ctx.Done():
		return false
	}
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

// PairTextsWithCookies pairs the texts link from a session signed in elsewhere (G015).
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
