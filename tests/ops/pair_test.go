package ops_test

import (
	"os"
	"strings"
	"testing"

	"plebian/server/ops"
)

func layRoot(t *testing.T, config, api string) ops.Root {
	r := ops.Root(t.TempDir())
	os.MkdirAll(r.Run(), 0o755)
	os.WriteFile(r.Config(), []byte(config), 0o644)
	if api != "" {
		os.WriteFile(r.APIFile(), []byte(api), 0o644)
	}
	return r
}

// D5 (n.ops): a pairing link names an address the phone reaches. With the tailnet on,
// that is the tailnet address only; before the box has joined there is no link to give.
func TestPairLinkReachesThePhone(t *testing.T) {
	r := layRoot(t, `{"tz":"UTC","tailnet":true}`, `{"addr":"127.0.0.1:40401","tailnet":"","login":""}`)
	if a, err := r.PairAddr(); err == nil {
		t.Fatalf("tailnet on, not joined: pairing named %q", a)
	}
	r = layRoot(t, `{"tz":"UTC","tailnet":true}`, `{"addr":"127.0.0.1:40401","tailnet":"","login":"https://login.tailscale.com/a/x"}`)
	if _, err := r.PairAddr(); err == nil || !strings.Contains(err.Error(), "https://login.tailscale.com/a/x") {
		t.Fatalf("tailnet on, waiting for sign-in: %v", err)
	}
	r = layRoot(t, `{"tz":"UTC","tailnet":true}`, `{"addr":"127.0.0.1:40401","tailnet":"100.64.0.7:80","login":""}`)
	if a, err := r.PairAddr(); err != nil || a != "100.64.0.7:80" {
		t.Fatalf("tailnet on and joined: %q, %v", a, err)
	}
	r = layRoot(t, `{"tz":"UTC","tailnet":false}`, `{"addr":"127.0.0.1:40401","tailnet":"","login":""}`)
	if a, err := r.PairAddr(); err != nil || a != "127.0.0.1:40401" {
		t.Fatalf("tailnet off: %q, %v", a, err)
	}
	r = layRoot(t, `{"tz":"UTC","tailnet":true}`, "")
	if _, err := r.PairAddr(); err == nil {
		t.Fatalf("no running server: a pairing address was named")
	}
}
