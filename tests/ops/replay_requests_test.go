package ops_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plebian/server/core"
	"plebian/server/models"
	"plebian/server/ops"
	"plebian/server/store"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// D41, D43 (n.ops), PL-06: the update replay rebuilds every request since the last deploy
// from the store, as the owner lived it. Each exchange's opening request, rebuilt from the
// store alone (Loop.Lived), is byte for byte the body the model received, its reply's room
// aside: with the spotlight it carried (D41) and with a reading it filled to the line (D43).
// Loop.Requests prints those openings' shas, the lines both programs of an update print.
func TestRequestsRebuiltAsLived(t *testing.T) {
	var big bytes.Buffer
	for i := 0; i < 700; i++ {
		fmt.Fprintf(&big, "log line %d: the pump at station %d reported pressure nominal\n", i, i%37)
	}
	dump := tools.Func{
		D: models.Tool{Name: "dump", Description: "Dump the log.", Schema: tools.Schema(nil, map[string][2]string{})},
		C: tools.Read, R: true,
		RunFunc: func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Reading: big.Bytes()}, nil
		},
	}
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: "dump the log", Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "dump", Input: json.RawMessage(`{}`)}}}},
		{Reply: &model.Reply{Text: "The pumps are nominal."}},
	}, Default: &model.Reply{Text: "noted"}}, dump)
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 8000)`, k.Route.Model.ID)
	k.Say("the culvert pipe under the north gate is cracked")
	k.Say("order a new culvert pipe for the north gate")
	k.Say("dump the log")
	k.Say("anything odd in it about the north gate culvert")
	sent := k.Requests()
	if len(sent) != k.Turns() {
		t.Fatalf("%d requests for %d turns", len(sent), k.Turns())
	}
	var spots, cuts, openings int
	var want []string
	for n := int64(1); n <= int64(k.Turns()); n++ {
		var raw string
		k.S.DB.QueryRow(`SELECT bands FROM turns WHERE id=?`, n).Scan(&raw)
		var c struct {
			Spot, Cuts string
			Req        []byte
		}
		json.Unmarshal([]byte(raw), &c)
		if c.Req == nil {
			continue // not an opening
		}
		openings++
		if c.Spot != "" {
			spots++
		}
		if c.Cuts != "" {
			cuts++
		}
		req, kept, err := k.L.Lived(ctx, n)
		if err != nil {
			t.Fatal(err)
		}
		var lived struct {
			MaxTokens int `json:"max_tokens"`
		}
		json.Unmarshal(sent[n-1], &lived)
		req.MaxTokens = lived.MaxTokens
		body, err := k.Route.Provider.Body(req)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(body, sent[n-1]) {
			t.Errorf("turn %d's opening request, rebuilt from the store, is not the request the owner lived (spotlight kept %v, readings filled to the line kept %v):\nrebuilt %d bytes, lived %d bytes", n, c.Spot != "", c.Cuts != "", len(body), len(sent[n-1]))
		}
		req.MaxTokens = 0
		b, _ := json.Marshal(req)
		h := sha256.Sum256(b)
		if !bytes.Equal(h[:], kept) {
			t.Errorf("turn %d's rebuilt request does not hash to the sha kept at seal", n)
		}
		want = append(want, fmt.Sprintf("turn %d %x", n, h))
	}
	if openings < 4 || spots == 0 || cuts == 0 {
		t.Fatalf("the exchanges kept %d openings, %d with a spotlight, %d with readings filled to the line: the test reaches neither", openings, spots, cuts)
	}
	got, err := k.L.Requests(ctx, k.Clock.Now().AddDate(0, 0, -1))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("the replay's request lines:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// D42 (n.ops), PL-06: an update's replay compares requests as well as pages. A candidate
// that renders every page as the running program does but rebuilds one opening request
// otherwise is not ready: that request is the difference shown.
func TestCandidateRequestDiffers(t *testing.T) {
	side := func(req string) string {
		return "#!/bin/sh\ncase \"$1\" in\nversion) echo \"plebian 0123456789abcdef\";;\nreplay) echo \"2026-12-02 page\"; echo \"turn 1 aaaa\"; echo \"turn 2 " + req + "\";;\nesac\n"
	}
	r := ops.Root(t.TempDir())
	for _, d := range []string{"bin", "lib", "data/blobs", "run"} {
		os.MkdirAll(r.P(d), 0o755)
	}
	os.WriteFile(r.Bin(), []byte(side("bbbb")), 0o755)
	s := open(t, r)
	defer s.Close()
	sh := core.Sheet{Opener: core.ByOwner, Parts: []core.Part{{Kind: core.PartOwner, Writer: core.Owner, At: "2026-12-02T09:00:00Z", Text: []byte("the culvert pipe")}}}
	if _, err := s.Seal(ctx, sh, store.TurnMeta{At: "2026-12-02T09:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		req    string
		same   int
		differ string
	}{{"bbbb", 3, ""}, {"cccc", 2, "turn 2"}} {
		tgz := bundle(t, map[string]string{"plebian/bin/plebian": side(c.req)})
		cand := filepath.Join(t.TempDir(), "plebian-linux-amd64.tar.gz")
		os.WriteFile(cand, tgz, 0o644)
		sum := sha256.Sum256(tgz)
		os.WriteFile(cand+".sha256", []byte(hex.EncodeToString(sum[:])+"  plebian-linux-amd64.tar.gz\n"), 0o644)
		_, _, same, differ, err := ops.Prepare(ctx, r, s, cand, "2026-12-01")
		if err != nil {
			t.Fatal(err)
		}
		if same != c.same || strings.Join(differ, "; ") != c.differ {
			t.Fatalf("a candidate rebuilding turn 2's request as %s: %d pages and requests the same, these differ %q; want %d, %q", c.req, same, differ, c.same, c.differ)
		}
	}
}
