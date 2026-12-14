package door_test

import (
	"net/url"
	"testing"

	"plebian/tests/fixtures/model"
)

// n.door D1: no route of the app's API answers on the door's listener, whatever token it
// carries (a device's, the door's, none); the door answers its own.
func TestDoorServesNoAPIRoute(t *testing.T) {
	b := newBox(t, model.Script{Default: &model.Reply{Text: "Noted."}}, nil)
	u, tok := b.open()
	if !answered(t, u, tok) {
		t.Fatal("the door does not answer its token")
	}
	pu, _ := url.Parse(u)
	routes := []struct{ method, path, body string }{
		{"GET", "/v1/version", ""}, {"POST", "/v1/pair", `{"code":"x","public_key":"x","name":"x"}`},
		{"GET", "/v1/setup", ""}, {"GET", "/v1/thread", ""}, {"GET", "/v1/events", ""}, {"GET", "/v1/today", ""},
		{"GET", "/v1/week", ""}, {"POST", "/v1/messages", `{"client_msg_id":"c","text":"hello"}`},
		{"POST", "/v1/admin/door", `{"door":"open","nonce":"z","at":"2026-11-27T15:00:00Z"}`},
		{"POST", "/v1/admin/approve", `{"item":"u1","nonce":"y","at":"2026-11-27T15:00:00Z"}`},
		{"POST", "/v1/setup/model", `{}`},
	}
	for _, r := range routes {
		for who, h := range map[string][]string{"a device's token": {"Authorization: Bearer " + b.device}, "the door's token": {"Authorization: Bearer " + tok}, "no token": nil} {
			if ok, got := nothing(t, u, post(pu.Host, r.method, r.path, h, r.body)); !ok {
				t.Errorf("%s %s with %s answered on the door's listener: %q", r.method, r.path, who, got)
			}
		}
	}
}
