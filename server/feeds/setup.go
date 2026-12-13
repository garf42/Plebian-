package feeds

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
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
		// The ones mautrix-gmessages' Google login requires, named when missing: without
		// them the sign-in fails at Google with no word of which was left out.
		var missing []string
		for _, name := range Required {
			if cookies[name] == "" {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			fail(errors.New("missing cookies: " + strings.Join(missing, ", ")))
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
// cURL command copied from the browser's developer tools), each value URL-decoded when it
// decodes, as the bridge's cookie step does (bridgev2 commands/login.go: url.PathUnescape,
// maybeURLDecodeCookie). Only the cookies the texts link signs in with are kept.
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
		if d, err := url.PathUnescape(v); err == nil {
			v = d
		}
		if slices.Contains(Cookies, name) && v != "" {
			out[name] = v
		}
	}
	return out
}

// Cards is the Texts card: its status (the link's own, or its last landing), and the
// emoji to tap while it waits on the tap.
func (s *Setup) Cards(ctx context.Context) []map[string]any {
	c := s.Texts.Card(ctx)
	c["required"] = false
	return []map[string]any{c}
}
