package ops_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plebian/server/api"
	"plebian/server/config"
	"plebian/server/core"
	"plebian/server/grammar"
	"plebian/server/ops"
	"plebian/server/recall"
	"plebian/server/store"
	"plebian/server/underlay"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// v013 is what tests/fixtures/v013/manifest.json says of the box v0.1.3's own code wrote.
type v013 struct {
	Device struct{ ID, Token string }
	Clock  struct{ End string }
	Counts map[string]int
	Turns  []struct {
		ID     int64
		SHA256 string `json:"sha256"`
	}
	HeardRows []struct {
		ID     int64
		Source string
		At     string
		SHA256 string `json:"sha256"`
	} `json:"heard_rows"`
	HeardIDsBySource map[string][]int64 `json:"heard_ids_by_source"`
	DraftIDsByTool   map[string][]int64 `json:"draft_ids_by_tool"`
	Days             []string
	MailWithPDF      struct {
		Row      int64
		Blob     string
		Original string
	} `json:"mail_with_pdf"`
	OutsideFile string   `json:"outside_file"`
	SecretNames []string `json:"secret_names"`
	Cue         struct {
		Words string
		Lit   int64 `json:"lights_heard_row"`
		Line  string
	}
}

// unpackV013 lays the fixture's state under a fresh root (tests/fixtures/v013: written by
// v0.1.3's own serve(), runner and pairing at 5f04db9) and reads its manifest.
func unpackV013(t *testing.T) (ops.Root, v013) {
	t.Helper()
	dir := filepath.Join("..", "fixtures", "v013")
	var m v013
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil || json.Unmarshal(b, &m) != nil {
		t.Fatalf("the v0.1.3 fixture's manifest: %v", err)
	}
	f, err := os.Open(filepath.Join(dir, "state.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	root := ops.Root(t.TempDir())
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Clean(h.Name)
		if filepath.IsAbs(name) || strings.HasPrefix(name, "..") {
			t.Fatalf("the fixture's tar names %q", h.Name)
		}
		p := root.P(name)
		switch h.Typeflag {
		case tar.TypeDir:
			os.MkdirAll(p, 0o700)
		case tar.TypeReg:
			os.MkdirAll(filepath.Dir(p), 0o700)
			b, _ := io.ReadAll(tr)
			if err := os.WriteFile(p, b, os.FileMode(h.Mode)&0o700|0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root, m
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// TestV013StoreRebuildsAsSealed (G306, A28 off the box): v0.1.3's store opens under this
// program (its migrations applied over schema 17), and every turn v0.1.3 sealed and every
// key heard row it landed rebuilds to the bytes v0.1.3 rebuilt, as replay --verify checks
// each against its seal.
func TestV013StoreRebuildsAsSealed(t *testing.T) {
	root, m := unpackV013(t)
	ctx := context.Background()
	s, err := store.Open(root.Store(), store.DirBlobs{Dir: root.Blobs()})
	if err != nil {
		t.Fatalf("this program opens v0.1.3's store: %v", err)
	}
	defer s.Close()
	g, err := grammar.Open(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	s.SetSpeller(g)
	turns, heard, err := s.Verify(ctx)
	if err != nil || turns != m.Counts["turns"] || heard != m.Counts["heard"] {
		t.Fatalf("replay --verify on v0.1.3's store: %d turns, %d heard rows, %v; v0.1.3 sealed %d and landed %d", turns, heard, err, m.Counts["turns"], m.Counts["heard"])
	}
	if len(m.Turns) != m.Counts["turns"] || len(m.HeardRows) == 0 {
		t.Fatalf("the manifest lists %d turn digests of %d turns and %d heard rows", len(m.Turns), m.Counts["turns"], len(m.HeardRows))
	}
	for _, tr := range m.Turns {
		b, err := s.TurnBytes(ctx, tr.ID)
		if got := sum(b); err != nil || got != tr.SHA256 {
			t.Errorf("turn %d rebuilds to %s (%v); v0.1.3 rebuilt %s", tr.ID, got, err, tr.SHA256)
		}
	}
	for _, h := range m.HeardRows {
		b, err := s.HeardBytes(ctx, h.ID)
		if got := sum(b); err != nil || got != h.SHA256 {
			t.Errorf("heard row %d (%s) rebuilds to %s (%v); v0.1.3 rebuilt %s", h.ID, h.Source, got, err, h.SHA256)
		}
	}
}

// TestOlderProgramOpensNewerStore (G306, G314): a program opens a store whose schema is
// ahead of its own (a newer release's migration applied, then that release rolled back):
// migrations are additive and the store never refuses a schema ahead of its program, so a
// failed start rolls back to a program that reads the store the newer one migrated. The
// rule is store.Open's at v0.1.3 (server/store unchanged since 5f04db9; the same store,
// a table and schema version 18 added, read by the v0.1.3 program's replay --verify:
// {"heard":54,"ok":true,"turns":17}).
func TestOlderProgramOpensNewerStore(t *testing.T) {
	root, m := unpackV013(t)
	s, err := store.Open(root.Store(), store.DirBlobs{Dir: root.Blobs()})
	if err != nil {
		t.Fatal(err)
	}
	var mine int
	s.DB.QueryRow(`SELECT MAX(v) FROM schema_version`).Scan(&mine)
	if _, err := s.DB.Exec(`CREATE TABLE later(x TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`INSERT INTO later(x) VALUES('a newer release wrote this'); INSERT INTO schema_version(v) VALUES(?)`, mine+1); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = store.Open(root.Store(), store.DirBlobs{Dir: root.Blobs()})
	if err != nil {
		t.Fatalf("a store at schema %d (this program's %d) refused: %v", mine+1, mine, err)
	}
	defer s.Close()
	var v, later, turns int
	s.DB.QueryRow(`SELECT MAX(v) FROM schema_version`).Scan(&v)
	s.DB.QueryRow(`SELECT COUNT(*) FROM later`).Scan(&later)
	s.DB.QueryRow(`SELECT COUNT(*) FROM turns`).Scan(&turns)
	if v != mine+1 || later != 1 || turns != m.Counts["turns"] {
		t.Fatalf("after opening a newer store: schema %d (want %d), the newer table's rows %d, turns %d of %d", v, mine+1, later, turns, m.Counts["turns"])
	}
}

// TestV013SettledOnFirstStart (G306, A28 off the box): v0.1.3's root on this program's first
// start, settled by ops.Settle as serve runs it once its start is confirmed. The device v0.1.3
// paired reads with its token; every past page is served and the landed mail, calendar and
// text rows stay on their pages, the invoice's original through /v1/blobs and its put-out copy
// in the outside folder; the waiting drafts of the pulled tools (mail_send, text_send,
// browser_send) are released and never run, an owner's word afterwards included; the mail
// and calendar secrets leave the secrets file and the rest stay; the browser directory is
// emptied; the health lists only the feeds that still land, their rows kept; no row of
// v0.1.3's is gone; and a cue lights the landed mail row it lit at v0.1.3, in the request the
// owner's next exchange sends the model.
func TestV013SettledOnFirstStart(t *testing.T) {
	root, m := unpackV013(t)
	ctx := context.Background()
	k := kit.NewIn(t, root.P("data"), "anthropic", model.Script{Default: &model.Reply{Text: "ok"}}, nil)
	end, _ := time.Parse(time.RFC3339, m.Clock.End)
	k.Clock.Advance(end.Add(time.Hour).Sub(k.Clock.Now()))
	secrets := &config.Secrets{Path: root.Secrets()}
	pulled := []int64{}
	for _, tool := range []string{"mail_send", "text_send", "browser_send"} {
		pulled = append(pulled, m.DraftIDsByTool[tool]...)
	}
	calls := func() (n int) {
		k.S.DB.QueryRow(`SELECT COUNT(*) FROM calls WHERE tool IN ('mail_send','text_send','browser_send')`).Scan(&n)
		return
	}
	callsBefore := calls()
	if len(pulled) != 3 || secrets.Get("mail") == "" || secrets.Get("calendar") == "" {
		t.Fatalf("the fixture holds pulled drafts %v, mail secret %v, calendar secret %v", pulled, secrets.Get("mail") != "", secrets.Get("calendar") != "")
	}
	released := func(when string) {
		for _, id := range pulled {
			var state string
			k.S.DB.QueryRow(`SELECT state FROM drafts WHERE id=?`, id).Scan(&state)
			if state != "released" {
				t.Errorf("pulled draft %d is %q %s; want released", id, state, when)
			}
		}
	}
	for start := 1; start <= 2; start++ {
		if _, err := ops.Settle(ctx, root, k.L, secrets); err != nil {
			t.Fatalf("start %d: %v", start, err)
		}
		released(fmt.Sprintf("after start %d", start))
	}
	rc := &recall.R{S: k.S, G: k.G, P: core.Defaults}
	u := &underlay.U{S: k.S, G: k.G, P: core.Defaults, Info: func(ctx context.Context, sym int64) float64 { return rc.Info(ctx, sym, grammar.Thread) }}
	heard := fmt.Sprintf(`<heard id="%d" source="mail">`, m.Cue.Lit)
	if got := string(u.Lit(ctx, []byte(m.Cue.Words))); !strings.Contains(got, heard) || !strings.Contains(got, m.Cue.Line) {
		t.Errorf("the cue %q lit %q, not heard row %d", m.Cue.Words, got, m.Cue.Lit)
	}
	k.L.Heard = u.Lit // as serve wires the loop to the underlay
	k.Say(m.Cue.Words)
	cued := len(k.Requests())
	k.Say("send the mail and the texts you drafted")

	released("after an owner's word")
	if n := calls(); n != callsBefore {
		t.Errorf("a pulled tool ran: %d calls of mail_send, text_send or browser_send, %d before", n, callsBefore)
	}
	var keys map[string]string
	b, _ := os.ReadFile(root.Secrets())
	json.Unmarshal(b, &keys)
	for _, name := range m.SecretNames {
		_, has := keys[name]
		if gone := name == "mail" || name == "calendar"; has == gone {
			t.Errorf("secret %q in the secrets file: %v", name, has)
		}
	}
	if left, err := os.ReadDir(root.P("browser")); err != nil || len(left) != 0 {
		t.Errorf("the browser directory holds %d entries (%v)", len(left), err)
	}
	if _, err := os.Stat(root.P(m.OutsideFile)); err != nil {
		t.Errorf("the put-out attachment %s: %v", m.OutsideFile, err)
	}

	// A cue lights the landed mail row in the request its exchange sent the model: in the
	// message that opens it (the turns before it, turn 4's light among them, ride earlier).
	lit := false
	for _, r := range k.Requests()[:cued] {
		var req struct{ Messages []json.RawMessage }
		json.Unmarshal(r, &req)
		var last struct{ Content []struct{ Text string } }
		if len(req.Messages) > 0 {
			json.Unmarshal(req.Messages[len(req.Messages)-1], &last)
		}
		for _, c := range last.Content {
			lit = lit || strings.Contains(c.Text, heard) && strings.Contains(c.Text, m.Cue.Line)
		}
	}
	if !lit {
		t.Errorf("no request opening the cue's exchange carried %s with %q in its last message (%d requests)", heard, m.Cue.Line, cued)
	}

	// The device v0.1.3 paired reads, through the API as the app reaches it.
	srv := httptest.NewServer((&api.Server{S: k.S, Clock: k.Clock, DataDir: root.P("data")}).Handler())
	defer srv.Close()
	get := func(path, token string) (int, []byte) {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}
	if st, b := get("/v1/thread?limit=1000", m.Device.Token); st != 200 || !bytes.Contains(b, []byte(`"from":"owner"`)) {
		t.Errorf("the device's token reads the thread: %d %.200s", st, b)
	}
	if st, _ := get("/v1/thread", "not-"+m.Device.Token); st == 200 {
		t.Errorf("a token never paired reads the thread")
	}
	for _, d := range m.Days {
		if st, _ := get("/v1/days/"+d, m.Device.Token); st != 200 {
			t.Errorf("page %s: %d", d, st)
		}
	}
	for _, h := range m.HeardRows {
		if h.ID != m.Cue.Lit && h.Source != "calendar" && h.Source != "text" {
			continue
		}
		var hb []byte
		hb, _ = k.S.HeardBytes(ctx, h.ID)
		lines := append(strings.Split(string(hb), "\n"), "", "", "", "")
		if st, b := get("/v1/days/"+h.At[:10], m.Device.Token); st != 200 || lines[3] == "" || !bytes.Contains(b, []byte(lines[3])) {
			t.Errorf("the %s row %d's first line %q is not on its page %s (%d)", h.Source, h.ID, lines[3], h.At[:10], st)
		}
	}
	orig, _ := os.ReadFile(root.P(m.MailWithPDF.Original))
	if st, b := get("/v1/blobs/"+m.MailWithPDF.Blob, m.Device.Token); st != 200 || len(orig) == 0 || !bytes.Equal(b, orig) {
		t.Errorf("the invoice's original through /v1/blobs: %d, %d bytes (%d on disk)", st, len(b), len(orig))
	}
	var week struct {
		Health struct{ Feeds []struct{ Feed string } }
	}
	_, wb := get("/v1/week", m.Device.Token)
	json.Unmarshal(wb, &week)
	var listed []string
	for _, f := range week.Health.Feeds {
		listed = append(listed, f.Feed)
	}
	if strings.Join(listed, " ") != "texts" {
		t.Errorf("the health lists feeds %v; of v0.1.3's (calendar, mail, texts) only texts still lands", listed)
	}

	// No row of v0.1.3's is gone.
	for table, n := range m.Counts {
		var now int
		if err := k.S.DB.QueryRow(`SELECT COUNT(*) FROM "` + table + `"`).Scan(&now); err == nil && now < n {
			t.Errorf("table %s holds %d rows; v0.1.3 left %d", table, now, n)
		}
	}
	for src, ids := range m.HeardIDsBySource {
		for _, id := range ids {
			var n int
			k.S.DB.QueryRow(`SELECT COUNT(*) FROM heard WHERE id=?`, id).Scan(&n)
			if n != 1 {
				t.Errorf("the %s row %d is gone", src, id)
			}
		}
	}
}
