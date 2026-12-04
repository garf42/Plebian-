package feeds_test

import (
	"context"
	"testing"

	"plebian/server/feeds"
)

// The texts card says whether the live view's sign-in can open (API.md GET /v1/setup):
// on a box without the browser it cannot, and the app offers the pasted cookies alone.
func TestTextsCardSignIn(t *testing.T) {
	e := newEnv(t)
	for _, can := range []bool{true, false} {
		s := &feeds.Setup{Mail: &feeds.Mail{L: e.l, Secrets: e.sec}, Cal: &feeds.Calendar{L: e.l, Secrets: e.sec},
			Texts: &feeds.Texts{L: e.l, Link: pairedLink{}}, SignIn: func() bool { return can }}
		var texts map[string]any
		for _, c := range s.Cards(context.Background()) {
			if c["id"] == "texts" {
				texts = c
			}
		}
		if texts["sign_in"] != can {
			t.Fatalf("the browser on the box %v: the texts card's sign_in is %v", can, texts["sign_in"])
		}
	}
}
