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
	"sync"
	"testing"
	"time"

	"plebian/server/core"
	"plebian/server/models"
	"plebian/server/ops"
	"plebian/server/store"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// D41, D43, D46, D47 (n.ops), PL-06: the update replay rebuilds every request since the
// last deploy from the store, as the owner lived it. Each exchange's opening request,
// rebuilt from the store alone (Loop.Lived), is byte for byte the body the model received,
// its reply's room aside: with the spotlight it carried (D41), with a reading it filled to
// the line (D43) and with the tool band it carried though a tool came since (D47).
// Loop.Requests prints those openings' shas, the lines both programs of an update print:
// each the sha of the request as rebuilt, never the sha kept at seal, and marked as not
// lived when the two differ (D46).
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
	// A tool registered since: the openings' requests carried the band as it was.
	k.L.Tools.Add(tools.Func{D: models.Tool{Name: "since", Description: "Came after.", Schema: tools.Schema(nil, map[string][2]string{})}, C: tools.Read, R: true})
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
	// The record of the last opening names another tool band than it carried: its rebuild
	// is no longer the request the owner lived, and its line says so beside the kept sha.
	last := strings.Fields(want[len(want)-1])
	var n int64
	fmt.Sscan(last[1], &n)
	var raw string
	k.S.DB.QueryRow(`SELECT bands FROM turns WHERE id=?`, n).Scan(&raw)
	var rec map[string]any
	json.Unmarshal([]byte(raw), &rec)
	other, err := k.S.Kept().Put(ctx, []byte(`[]`))
	if err != nil {
		t.Fatal(err)
	}
	rec["tools"] = other
	b, _ := json.Marshal(rec)
	k.S.DB.Exec(`UPDATE turns SET bands=? WHERE id=?`, string(b), n)
	got, err = k.L.Requests(ctx, k.Clock.Now().AddDate(0, 0, -1))
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Fields(got[len(got)-1])
	if len(f) != 5 || f[1] != last[1] || f[2] == last[2] || f[3] != "lived" || f[4] != last[2] {
		t.Fatalf("turn %d rebuilt with a tool band it did not carry prints %q; want its rebuild's sha, then \"lived %s\"", n, got[len(got)-1], last[2])
	}
}

// D48 (n.ops), PL-06: the replay's requests are every exchange opened since the day's
// start: one opened exactly at it, one opened within its second (a wall time with a
// fraction, which as RFC 3339 text sorts before the start's whole second), and one sealed
// before its opening's record was kept ('[]'), which prints its rebuild's sha unmarked.
func TestRequestsSinceTheDayStart(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Default: &model.Reply{Text: "noted"}})
	k.Clock.Advance(500 * time.Millisecond)
	k.Say("the culvert pipe under the north gate is cracked")
	k.Say("the gravel comes Wednesday")
	k.Say("ask Marisol whether the coupler shipped")
	if k.Turns() != 3 {
		t.Fatalf("%d turns for three messages", k.Turns())
	}
	at := func(n int) time.Time {
		var a string
		k.S.DB.QueryRow(`SELECT at FROM turns WHERE id=?`, n).Scan(&a)
		tm, err := time.Parse(time.RFC3339Nano, a)
		if err != nil || tm.Nanosecond() == 0 {
			t.Fatalf("turn %d at %q: the test needs a wall time with a fraction", n, a)
		}
		return tm
	}
	k.S.DB.Exec(`UPDATE turns SET bands='[]' WHERE id=2`)
	for _, c := range []struct {
		since time.Time
		want  []int
	}{
		{at(1).Truncate(time.Second), []int{1, 2, 3}}, // the start's second, the turn within it
		{at(2), []int{2, 3}},                          // a turn opened exactly at the start
		{at(2).Add(time.Nanosecond), []int{3}},
	} {
		got, err := k.L.Requests(ctx, c.since)
		if err != nil {
			t.Fatal(err)
		}
		var ns []int
		for _, l := range got {
			f := strings.Fields(l)
			var n int
			fmt.Sscan(f[1], &n)
			ns = append(ns, n)
			if len(f) != 3 {
				t.Errorf("since %s: %q is marked, though nothing differs from what was kept", c.since.Format(time.RFC3339Nano), l)
			}
		}
		if fmt.Sprint(ns) != fmt.Sprint(c.want) {
			t.Fatalf("since %s: request lines for turns %v, want %v (turns at %s, %s, %s; turn 2 sealed before its record was kept)",
				c.since.Format(time.RFC3339Nano), ns, c.want, at(1).Format(time.RFC3339Nano), at(2).Format(time.RFC3339Nano), at(3).Format(time.RFC3339Nano))
		}
	}
}

// D42, D44, D45, D46 (n.ops), PL-06: an update's replay compares requests as well as
// pages. A candidate that renders every page as the running program does but rebuilds one
// opening request otherwise (D42), prints one the running program does not (D44) or leaves
// one out (D45) is not ready: that request is the difference shown. So is a request the
// running program marks as not the one the owner lived, though the candidate prints the
// same (D46).
func TestCandidateRequestDiffers(t *testing.T) {
	side := func(reqs string) string {
		return "#!/bin/sh\ncase \"$1\" in\nversion) echo \"plebian 0123456789abcdef\";;\nreplay) echo \"2026-12-02 page\"; printf '" + reqs + "';;\nesac\n"
	}
	const lived = "turn 1 aaaa\\nturn 2 bbbb\\n"
	r := ops.Root(t.TempDir())
	for _, d := range []string{"bin", "lib", "data/blobs", "run"} {
		os.MkdirAll(r.P(d), 0o755)
	}
	s := open(t, r)
	defer s.Close()
	sh := core.Sheet{Opener: core.ByOwner, Parts: []core.Part{{Kind: core.PartOwner, Writer: core.Owner, At: "2026-12-02T09:00:00Z", Text: []byte("the culvert pipe")}}}
	if _, err := s.Seal(ctx, sh, store.TurnMeta{At: "2026-12-02T09:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		now, req string
		same     int
		differ   string
	}{
		{lived, lived, 3, ""},
		{lived, "turn 1 aaaa\\nturn 2 cccc\\n", 2, "turn 2"},
		{lived, lived + "turn 3 dddd\\n", 3, "turn 3"},
		{lived, "turn 1 aaaa\\n", 2, "turn 2"},
		{"turn 1 aaaa\\nturn 2 bbbb lived eeee\\n", "turn 1 aaaa\\nturn 2 bbbb lived eeee\\n", 2, "turn 2"},
	} {
		os.WriteFile(r.Bin(), []byte(side(c.now)), 0o755)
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
			t.Fatalf("the running program printing %q, a candidate printing %q: %d pages and requests the same, these differ %q; want %d, %q", c.now, c.req, same, differ, c.same, c.differ)
		}
	}
}

// bucket is a blob store standing in for the owner's bucket: what was put in it.
type bucket struct{ m sync.Map }

func (b *bucket) Put(_ context.Context, p []byte) (string, error) {
	h := sha256.Sum256(p)
	sha := hex.EncodeToString(h[:])
	b.m.Store(sha, p)
	return sha, nil
}

func (b *bucket) Get(_ context.Context, sha string) ([]byte, error) {
	if v, ok := b.m.Load(sha); ok {
		return v.([]byte), nil
	}
	return nil, os.ErrNotExist
}

func (b *bucket) Has(_ context.Context, sha string) (bool, error) {
	_, ok := b.m.Load(sha)
	return ok, nil
}

// D49 (n.ops), PL-07: with a bucket configured, audio and originals live in the bucket and
// nothing else changes: the update replay's record of each opening (its spotlight, its
// readings filled to the line, its tool band) stays in the box's kept blobs, which a move
// of the originals to the bucket leaves and a backup of the blob directory carries; each
// opening still rebuilds as the owner lived it.
func TestReplayRecordStaysOnTheBox(t *testing.T) {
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
	dir := k.S.Blobs.(store.DirBlobs)
	b := &bucket{}
	sw := store.NewSwitchBlobs(dir)
	sw.Use(b)
	k.S.Blobs = sw
	k.S.DB.Exec(`INSERT INTO budget(model, b) VALUES(?, 8000)`, k.Route.Model.ID)
	k.Say("the culvert pipe under the north gate is cracked")
	k.Say("dump the log")
	k.Say("anything odd in it about the north gate culvert")
	sent := k.Requests()
	listed, err := dir.List()
	if err != nil {
		t.Fatal(err)
	}
	moved := map[string]bool{}
	for _, sha := range listed {
		moved[sha] = true
	}
	var kept, cuts int
	for n := int64(1); n <= int64(k.Turns()); n++ {
		var raw string
		k.S.DB.QueryRow(`SELECT bands FROM turns WHERE id=?`, n).Scan(&raw)
		var c struct{ Spot, Cuts, Tools string }
		json.Unmarshal([]byte(raw), &c)
		for what, sha := range map[string]string{"spotlight": c.Spot, "readings filled to the line": c.Cuts, "tool band": c.Tools} {
			if sha == "" {
				continue
			}
			kept++
			if ok, _ := b.Has(ctx, sha); ok {
				t.Errorf("turn %d's %s went to the owner's bucket", n, what)
			}
			if moved[sha] {
				t.Errorf("turn %d's %s is among the originals a move to the bucket takes", n, what)
			}
		}
		if c.Cuts != "" {
			cuts++
		}
		if c.Tools == "" {
			continue
		}
		req, _, err := k.L.Lived(ctx, n)
		if err != nil {
			t.Fatal(err)
		}
		var lived struct {
			MaxTokens int `json:"max_tokens"`
		}
		json.Unmarshal(sent[n-1], &lived)
		req.MaxTokens = lived.MaxTokens
		if body, _ := k.Route.Provider.Body(req); !bytes.Equal(body, sent[n-1]) {
			t.Errorf("turn %d's opening request, rebuilt with a bucket configured, is not the request the owner lived", n)
		}
	}
	if kept == 0 || cuts == 0 {
		t.Fatalf("the openings kept %d blobs, %d with readings filled to the line: the test reaches nothing", kept, cuts)
	}
}
