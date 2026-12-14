package feeds

import (
	"context"
	"encoding/json"
	"errors"
	"io"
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
	fail := func(msg string) { http.Error(w, msg, http.StatusBadRequest) }
	switch r.PathValue("card") {
	case "texts":
		// The Google session's cookies, from a sign-in in a browser elsewhere (G304); none
		// given (the app's field sent empty) asks for a re-pair from the saved ones.
		var x struct {
			Cookies json.RawMessage `json:"cookies"`
		}
		if err := dec.Decode(&x); err != nil && !errors.Is(err, io.EOF) { // an empty body gives none
			fail(err.Error())
			return true
		}
		var cookies map[string]string
		if given := len(x.Cookies) > 0 && string(x.Cookies) != "null" && string(x.Cookies) != `""`; given {
			cookies = CookieMap(x.Cookies)
			// The ones mautrix-gmessages' Google login requires, named when missing: without
			// them the sign-in fails at Google with no word of which was left out.
			if err := missingCookies(cookies); err != nil {
				fail(err.Error())
				return true
			}
		}
		emoji, err := s.Texts.Connect(ctx, cookies)
		switch {
		case errors.Is(err, errNoCookies):
			fail(missingCookies(nil).Error())
			return true
		case err != nil:
			fail(why(err)) // the card's words for it
			return true
		}
		writeJSON(w, map[string]string{"emoji": emoji})
	default:
		return false
	}
	return true
}

// missingCookies names the required cookies cookies lacks; nil when it lacks none.
func missingCookies(cookies map[string]string) error {
	var missing []string
	for _, name := range Required {
		if cookies[name] == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return errors.New("missing cookies: " + strings.Join(missing, ", "))
}

var cookiePair = regexp.MustCompile(`([A-Za-z0-9_-]+)=([^;\s'"]+)`)

// CookieMap reads Google's cookies as the owner gives them, as mautrix-gmessages' cookie
// step takes them: a JSON object, a cookie extension's JSON export (an array of
// {"name", "value", …}), or text holding name=value pairs (a Cookie header, a cURL command
// copied from the browser's developer tools), each value URL-decoded when it decodes, as
// the bridge's cookie step does (bridgev2 commands/login.go: url.PathUnescape,
// maybeURLDecodeCookie). Only the cookies the texts link signs in with are kept.
func CookieMap(raw json.RawMessage) map[string]string {
	m, ok := cookieJSON(raw)
	if !ok {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil
		}
		if m, ok = cookieJSON([]byte(strings.TrimSpace(s))); !ok {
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

// cookieJSON reads cookies given as a JSON object of name to value, or as an array of
// {"name", "value"} (the other fields of each are not read).
func cookieJSON(raw []byte) (map[string]string, bool) {
	var m map[string]string
	if json.Unmarshal(raw, &m) == nil {
		return m, true
	}
	var list []struct{ Name, Value string }
	if json.Unmarshal(raw, &list) != nil {
		return nil, false
	}
	m = map[string]string{}
	for _, c := range list {
		m[c.Name] = c.Value
	}
	return m, true
}

// Cards is the Texts card: its status (the link's own, or its last landing), and the
// emoji to tap while it waits on the tap.
func (s *Setup) Cards(ctx context.Context) []map[string]any {
	c := s.Texts.Card(ctx)
	c["required"] = false
	return []map[string]any{c}
}
