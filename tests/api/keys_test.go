package api_test

import (
	"context"
	"net/netip"
	"strings"
	"testing"
	"time"

	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"

	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// n.api D30: a finite tailnet key expiry, the box's or the paired phone's node's, is raised
// once (a question code raises, the phone's notification), stays raised across passes and a
// restart while the expiry is there, and clears when the expiry is gone; a later expiry is
// raised again. The box's is on the pair card while finite. The phone's node is the peer a
// paired device's requests come from; a peer no device's request came from is not raised.
func TestKeyExpiryRaisedOnce(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{})
	n := funnelNode()
	box := time.Now().Add(180 * 24 * time.Hour).Round(time.Second).UTC()
	phone := time.Now().Add(90 * 24 * time.Hour).Round(time.Second).UTC()
	other := time.Now().Add(30 * 24 * time.Hour).Round(time.Second).UTC()
	n.st.Self.KeyExpiry = &box
	n.st.Peer = map[key.NodePublic]*ipnstate.PeerStatus{
		key.NewNode().Public(): {ID: "PHONE", TailscaleIPs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}, KeyExpiry: &phone},
		key.NewNode().Public(): {ID: "OTHER", TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.9")}, KeyExpiry: &other},
	}
	ns := newNodeServer(t, k, n)
	ns.pair()
	ctx := context.Background()
	ns.a.NodeChanged(ctx)
	if q := ns.questions(); len(q) != 1 || !strings.Contains(q[0], "box") {
		t.Fatalf("before any device request: questions %q", q)
	}
	if got := ns.pairCard()["box_key_expires"]; got != box.Format(time.RFC3339) { // a device request: the phone is seen
		t.Fatalf("the pair card's box_key_expires is %v, want %s", got, box.Format(time.RFC3339))
	}
	for range 3 {
		ns.a.NodeChanged(ctx)
		ns.a.Renew(ctx)
	}
	q := ns.questions()
	if len(q) != 2 || !strings.Contains(q[1], "phone") || !strings.Contains(q[1], phone.Format(time.RFC3339)) {
		t.Fatalf("after passes with both expiries there: questions %q", q)
	}
	again := newNodeServer(t, k, n) // a restart while both are there
	again.token = ns.token
	again.pairCard()
	again.a.NodeChanged(ctx)
	if q := again.questions(); len(q) != 0 {
		t.Fatalf("a restart raised them again: %q", q)
	}
	n.set(func(st *ipnstate.Status) { st.Self.KeyExpiry = nil }) // the owner turned the box's expiry off
	ns.a.NodeChanged(ctx)
	if c := ns.pairCard(); c["box_key_expires"] != nil || len(ns.questions()) != 2 {
		t.Fatalf("with the box's expiry gone: pair card %v, questions %q", c, ns.questions())
	}
	later := box.Add(time.Hour)
	n.set(func(st *ipnstate.Status) { st.Self.KeyExpiry = &later }) // and on again
	ns.a.NodeChanged(ctx)
	ns.a.NodeChanged(ctx)
	if q := ns.questions(); len(q) != 3 || !strings.Contains(q[2], "box") {
		t.Fatalf("a new expiry after it was gone: questions %q", q)
	}
}
