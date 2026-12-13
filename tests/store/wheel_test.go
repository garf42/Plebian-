package store_test

import (
	"encoding/hex"
	"encoding/json"
	"testing"

	"plebian/server/assemble"
	"plebian/server/core"
	"plebian/server/store"
)

// G306: a turn v0.1.3 sealed when the owner handed the browser wheel back (opener wheel,
// one wheel part as v0.1.3's loop wrote it) still rebuilds byte-exact, parses to what was
// sealed, and renders as v0.1.3 rendered it. The two shas are v0.1.3's (ef1d7d3) for this
// sheet: its bytes, and its inbound blocks as a request carries them.
func TestWheelTurnKept(t *testing.T) {
	const sheetSha, blocksSha = "4d98f5297e2724fa426d8ff1c9cccbe745000ab93719db5d4ced756a09d58a84", "d7c8eb5f9351609aa00bcfe04e3dc478d91ef017d6b41591e75abef0a35701b1"
	sh := core.Sheet{Opener: core.ByWheel, Parts: []core.Part{{Kind: core.PartWheel, Writer: core.Tool, At: "2025-01-01T09:00:00Z", Meta: "- 0 read 1 -",
		Text: []byte("page: https://shop.example/account\ntitle: Your account")}}}
	s, _ := open(t, t.TempDir())
	n, err := s.Seal(ctx, sh, store.TurnMeta{At: "2025-01-01T09:00:00Z", Shown: "[]", OutsideInView: true})
	if err != nil {
		t.Fatal(err)
	}
	if turns, _, err := s.Verify(ctx); err != nil || turns != 1 {
		t.Fatalf("verify: %d turns, %v", turns, err)
	}
	b, err := s.TurnBytes(ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	h := core.Hash(b)
	got, err := s.Turn(ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	blocks, _ := json.Marshal(assemble.InboundBlocks(got.Parts, nil))
	hb := core.Hash(blocks)
	if hex.EncodeToString(h[:]) != sheetSha || got.Opener != core.ByWheel || len(got.Parts) != 1 || got.Parts[0].Kind != core.PartWheel {
		t.Fatalf("the wheel turn rebuilt otherwise: sha %x, opener %q, parts %+v", h, got.Opener, got.Parts)
	}
	if hex.EncodeToString(hb[:]) != blocksSha {
		t.Fatalf("the wheel turn renders otherwise than v0.1.3 did: %s", blocks)
	}
}
