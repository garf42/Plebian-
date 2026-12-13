package feeds

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// Setup serves the Texts card.
type Setup struct {
	Texts *Texts
}

const maxBody = 1 << 20

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// Handle answers POST /v1/setup/texts; it returns false for other cards.
func (s *Setup) Handle(w http.ResponseWriter, r *http.Request) bool {
	ctx := r.Context()
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	fail := func(err error) {
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
	switch r.PathValue("card") {
	case "texts":
		// The Google session's cookies, from a sign-in in a browser elsewhere (G304).
		var x struct {
			Cookies json.RawMessage `json:"cookies"`
		}
		cookies := map[string]string{}
		if dec.Decode(&x) == nil {
			cookies = CookieMap(x.Cookies)
		}
		if len(cookies) == 0 {
			fail(errors.New("the Google cookies are required"))
			return true
		}
		emoji, err := s.Texts.Connect(ctx, cookies)
		if err != nil {
			fail(err)
			return true
		}
		writeJSON(w, map[string]string{"emoji": emoji})
	default:
		return false
	}
	return true
}

var cookiePair = regexp.MustCompile(`([A-Za-z0-9_-]+)=([^;\s'"]+)`)

// CookieMap reads Google's cookies as the owner gives them, as mautrix-gmessages' cookie
// step takes them: a JSON object, or text holding name=value pairs (a Cookie header, a
// cURL command copied from the browser's developer tools). Only the cookies the texts
// link signs in with are kept.
func CookieMap(raw json.RawMessage) map[string]string {
	var m map[string]string
	if json.Unmarshal(raw, &m) != nil {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil
		}
		if json.Unmarshal([]byte(strings.TrimSpace(s)), &m) != nil {
			m = map[string]string{}
			for _, f := range cookiePair.FindAllStringSubmatch(s, -1) {
				m[f[1]] = f[2]
			}
		}
	}
	out := map[string]string{}
	for name, v := range m {
		if slices.Contains(Cookies, name) && v != "" {
			out[name] = v
		}
	}
	return out
}

// Cards is the texts card's status: the link's own, or its last landing.
func (s *Setup) Cards(ctx context.Context) []map[string]any {
	return []map[string]any{{"id": "texts", "status": s.Texts.Status(ctx), "required": false}}
}
