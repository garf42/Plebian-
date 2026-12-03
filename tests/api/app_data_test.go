package api_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"plebian/server/api"
	"plebian/server/store"
	"plebian/server/underlay"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// paired is a test server with one paired device: its token and its key.
type paired struct {
	t     *testing.T
	k     *kit.Kit
	url   string
	token string
	key   *ecdsa.PrivateKey
}

func pairedServer(t *testing.T, hooks api.Hooks) *paired {
	k := kit.New(t, "anthropic", model.Script{})
	a := &api.Server{S: k.S, Clock: k.Clock, Hooks: hooks}
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	code, err := api.NewPairCode(context.Background(), k.S, "2026-11-27T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	pb, _ := json.Marshal(map[string]string{"code": code, "public_key": base64.StdEncoding.EncodeToString(der), "name": "phone"})
	resp, err := http.Post(srv.URL+"/v1/pair", "application/json", bytes.NewReader(pb))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("pair: %v %v", err, resp)
	}
	var p struct{ Token string }
	json.NewDecoder(resp.Body).Decode(&p)
	resp.Body.Close()
	return &paired{t: t, k: k, url: srv.URL, token: p.Token, key: key}
}

// do sends body to path, signed by the device's key when sign is set; it returns the
// status and the decoded answer.
func (p *paired) do(method, path, body string, sign bool) (int, map[string]any) {
	req, _ := http.NewRequest(method, p.url+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+p.token)
	if sign {
		h := sha256.Sum256([]byte(body))
		sig, _ := ecdsa.SignASN1(rand.Reader, p.key, h[:])
		req.Header.Set("X-Plebian-Signature", base64.StdEncoding.EncodeToString(sig))
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer r.Body.Close()
	var out map[string]any
	json.NewDecoder(r.Body).Decode(&out)
	return r.StatusCode, out
}

func (p *paired) emit(at, typ string, body any) {
	if _, err := p.k.S.Emit(context.Background(), at, typ, body, 0); err != nil {
		p.t.Fatal(err)
	}
}

// A day's row carries its line: the first line of the day's entry, else the title of
// its first titled tap; a day with neither has none.
func TestDaysCarryTheirLine(t *testing.T) {
	p := pairedServer(t, api.Hooks{})
	ctx := context.Background()
	p.emit("2026-11-15T15:00:00Z", "message", map[string]any{"from": "agent", "text": "Morning."})
	p.emit("2026-11-16T03:00:00Z", "entry", []map[string]any{{"text": "Dale quoted the culvert pipe."}, {"text": "Propane is still open."}})
	p.emit("2026-11-14T15:00:00Z", "message", map[string]any{"from": "agent", "text": "Afternoon."})
	p.emit("2026-11-13T15:00:00Z", "message", map[string]any{"from": "agent", "text": "Evening."})
	for _, q := range []string{
		`INSERT INTO taps(at, how, title) VALUES('2026-11-15T19:09:00Z', 'omi', 'a tap the entry outranks')`,
		`INSERT INTO taps(at, how, title) VALUES('2026-11-14T14:31:00Z', 'app', '')`,
		`INSERT INTO taps(at, how, title) VALUES('2026-11-14T14:40:00Z', 'omi', 'Marcus: get the 3-inch deck screws.')`,
	} {
		if _, err := p.k.S.DB.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	code, out := p.do("GET", "/v1/days", "", false)
	if code != 200 {
		t.Fatalf("days answered %d", code)
	}
	got := map[string]any{}
	for _, d := range out["days"].([]any) {
		d := d.(map[string]any)
		got[d["date"].(string)] = d["line"]
	}
	want := map[string]any{"2026-11-15": "Dale quoted the culvert pipe.", "2026-11-14": "Marcus: get the 3-inch deck screws.", "2026-11-13": ""}
	for d, l := range want {
		if got[d] != l {
			t.Fatalf("%s: line %q, want %q (all: %v)", d, got[d], l, got)
		}
	}
}

// The owner's message event carries the quote it answered, as the owner saw it; a
// quote that names no known kind and id is refused with the message, nothing stored.
func TestOwnerMessageCarriesItsQuote(t *testing.T) {
	p := pairedServer(t, api.Hooks{})
	quote := `{"kind":"line","id":"7.0","who":"heard · dale","text":"Dale quoted the culvert pipe.","tone":"yellow"}`
	if code, _ := p.do("POST", "/v1/messages", `{"client_msg_id":"c1","text":"he said fifty","sent_at":"2026-11-15T20:00:00Z","quote":`+quote+`}`, false); code != 200 {
		t.Fatalf("a quoted message answered %d", code)
	}
	for _, bad := range []string{`{"kind":"order","id":"1"}`, `{"kind":"line","id":""}`, `{"kind":"line","id":"1","tone":"vivid"}`, `{"kind":"line","id":"1","extra":1}`, `"line"`} {
		if code, _ := p.do("POST", "/v1/messages", `{"client_msg_id":"c2","text":"x","quote":`+bad+`}`, false); code != 400 {
			t.Fatalf("quote %s answered %d", bad, code)
		}
	}
	code, out := p.do("GET", "/v1/thread", "", false)
	evs := out["events"].([]any)
	if code != 200 || len(evs) != 1 {
		t.Fatalf("thread %d: %v", code, evs)
	}
	q, _ := json.Marshal(evs[0].(map[string]any)["quote"])
	if string(q) != `{"id":"7.0","kind":"line","text":"Dale quoted the culvert pipe.","tone":"yellow","who":"heard · dale"}` {
		t.Fatalf("the message event's quote: %s", q)
	}
	// Answering an entry line still settles it: the stored quote names its kind and id.
	var n int
	p.k.S.DB.QueryRow(`SELECT COUNT(*) FROM owner_messages WHERE json_extract(quote,'$.kind')='line' AND json_extract(quote,'$.id')='7.0'`).Scan(&n)
	if n != 1 {
		t.Fatalf("stored quotes naming the line: %d", n)
	}
}

// Search finds taps by their title or note, beside what was said and heard.
func TestSearchFindsTaps(t *testing.T) {
	p := pairedServer(t, api.Hooks{})
	p.k.S.DB.Exec(`INSERT INTO taps(at, how, title, note) VALUES('2026-11-15T19:09:00Z', 'omi', 'Dale quoted the culvert pipe', ''), ('2026-11-14T14:31:00Z', 'app', '', 'ask about the culvert'), ('2026-11-13T09:00:00Z', 'app', 'Propane', '')`)
	code, out := p.do("GET", "/v1/search?q=culvert", "", false)
	taps := out["taps"].(map[string]any)
	if code != 200 || taps["count"] != float64(2) {
		t.Fatalf("search %d: taps %v", code, taps)
	}
	hits := taps["hits"].([]any)
	if h := hits[0].(map[string]any); h["kind"] != "tap" || h["text"] != "ask about the culvert" || h["who"] != "app" {
		t.Fatalf("first tap hit: %v", h)
	}
	if h := hits[1].(map[string]any); h["text"] != "Dale quoted the culvert pipe" || h["at"] != "2026-11-15T19:09:00Z" {
		t.Fatalf("second tap hit: %v", h)
	}
}

// Approve and skip are signed decisions on a brief item: a bearer token alone changes
// nothing; signed, the brief reads the item approved or skipped and keeps it listed, whole:
// an approved change's hands-on link (PL-06, n.ops) reaches the archive's open circle.
func TestBriefDecisionsAreSigned(t *testing.T) {
	const link = "https://claude.ai/code/session_01ABC?from=cli"
	brief := []map[string]any{{"id": "b1", "lane": "breakage", "text": "x", "state": "proposed", "link": link}, {"id": "p1", "lane": "security", "text": "y", "state": "proposed"}, {"id": "s1", "lane": "standing", "text": "z", "state": "offered"}}
	var granted []string
	p := pairedServer(t, api.Hooks{
		Week: func(context.Context) (any, error) {
			return map[string]any{"brief": brief, "health": map[string]any{}, "spend": []any{}}, nil
		},
		Admin: func(_ context.Context, _, action string, body []byte) error {
			granted = append(granted, action)
			return nil
		},
	})
	states := func() map[string]any {
		_, out := p.do("GET", "/v1/week", "", false)
		s := map[string]any{}
		for _, b := range out["brief"].([]any) {
			s[b.(map[string]any)["id"].(string)] = b.(map[string]any)["state"]
		}
		return s
	}
	if code, _ := p.do("POST", "/v1/admin/skip", `{"item":"p1","nonce":"n0","at":"2026-11-15T20:00:00Z"}`, false); code != 403 {
		t.Fatalf("an unsigned skip answered %d", code)
	}
	if s := states(); s["p1"] != "proposed" {
		t.Fatalf("an unsigned skip changed the brief: %v", s)
	}
	for _, c := range []struct{ path, body string }{
		{"/v1/admin/skip", `{"item":"p1","nonce":"n1","at":"2026-11-15T20:00:00Z"}`},
		{"/v1/admin/approve", `{"item":"b1","nonce":"n2","at":"2026-11-15T20:00:01Z"}`},
		{"/v1/admin/grant", `{"step":"s1","nonce":"n3","at":"2026-11-15T20:00:02Z"}`},
	} {
		if code, _ := p.do("POST", c.path, c.body, true); code != 200 {
			t.Fatalf("%s answered %d", c.path, code)
		}
	}
	if code, _ := p.do("POST", "/v1/admin/skip", `{"nonce":"n4","at":"2026-11-15T20:00:03Z"}`, true); code != 400 {
		t.Fatalf("a skip naming no item answered %d", code)
	}
	if s := states(); s["p1"] != "skipped" || s["b1"] != "approved" || s["s1"] != "granted" || len(s) != 3 {
		t.Fatalf("brief after the decisions: %v", s)
	}
	_, out := p.do("GET", "/v1/week", "", false)
	if b1 := out["brief"].([]any)[0].(map[string]any); b1["link"] != link {
		t.Fatalf("the approved change's hands-on link did not reach the app: %v", b1)
	}
	if len(granted) != 1 || granted[0] != "grant" {
		t.Fatalf("the admin hook ran %v; approve and skip are data, grant is the loop's", granted)
	}
}

// The model card names each role's model and lists what the connected endpoints
// offer; choosing a fallback again replaces the one there is.
func TestModelCardNamesRolesAndListing(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{})
	ctx := context.Background()
	k.S.SetSetting(ctx, "providers", `{"p2":{"provider":{"id":"p2","format":"openai"},"models":[{"id":"small","context":8000}]},"p1":{"provider":{"id":"p1","format":"anthropic"},"models":[{"id":"big","context":200000},{"id":"mid","context":100000}]}}`)
	k.S.SetSetting(ctx, "routes", `[{"provider":{"id":"p1"},"model":{"id":"big"}}]`)
	k.S.SetSetting(ctx, "route:sub", `{"provider":{"id":"p1"},"model":{"id":"mid"}}`)
	ms := &api.ModelSetup{A: &api.Server{S: k.S, Clock: k.Clock}}
	sel := func(model, role string) {
		r := httptest.NewRequest("POST", "/v1/setup/model/select", strings.NewReader(`{"provider_id":"p2","model":"`+model+`","role":"`+role+`"}`))
		r.SetPathValue("card", "model/select")
		w := httptest.NewRecorder()
		if !ms.Handle(w, r) || w.Code != 200 {
			t.Fatalf("select %s as %s: %d %s", model, role, w.Code, w.Body)
		}
	}
	sel("small", "fallback")
	sel("small", "fallback")
	card := func() map[string]any {
		for _, c := range ms.Cards(ctx) {
			if c["id"] == "model" {
				b, _ := json.Marshal(c)
				var out map[string]any
				json.Unmarshal(b, &out)
				return out
			}
		}
		t.Fatal("no model card")
		return nil
	}
	c := card()
	roles, _ := json.Marshal(c["roles"])
	if string(roles) != `{"fallback":"small","main":"big","sub":"mid"}` {
		t.Fatalf("roles %s", roles)
	}
	listing, _ := json.Marshal(c["models"])
	if string(listing) != `[{"context":200000,"id":"big","provider_id":"p1"},{"context":100000,"id":"mid","provider_id":"p1"},{"context":8000,"id":"small","provider_id":"p2"}]` {
		t.Fatalf("listing %s", listing)
	}
	if c["status"] != "big + 1 fallback" {
		t.Fatalf("a second fallback choice added a route: %v", c["status"])
	}
}

// D7 (n.api): a body naming a field the server does not read is refused and nothing of it
// is taken, so a field renamed on one side of the seam is never silently dropped.
func TestBodyNamingAnUnreadFieldIsRefused(t *testing.T) {
	var reached []string
	p := pairedServer(t, api.Hooks{
		Admin: func(_ context.Context, _, action string, _ []byte) error {
			reached = append(reached, action)
			return nil
		},
		OmiState: func(context.Context, string, []byte) error { reached = append(reached, "omi"); return nil },
		Setup: func(w http.ResponseWriter, _ *http.Request, card string) {
			reached = append(reached, card)
			w.Write([]byte(`{"ok":true}`))
		},
	})
	for i, c := range []struct {
		method, path, body string
		sign               bool
	}{
		{"POST", "/v1/messages", `{"client_msg_id":"c1","text":"hi","sent_at":"2026-11-15T20:00:00Z","quote":null,"x":1}`, false},
		{"POST", "/v1/taps", `{"at":"2026-11-15T20:00:00Z","how":"app","line":null,"x":1}`, false},
		{"POST", "/v1/taps", `{"at":"2026-11-15T20:00:00Z","how":"app","line":{"kind":"heard","id":"1","x":1}}`, false},
		{"PATCH", "/v1/taps/1", `{"note":"n","x":1}`, false},
		{"POST", "/v1/omi/state", `{"connected":true,"battery":80,"firmware":"3.0.24","clock_offset_ms":0,"waiting_files":0,"x":1}`, false},
		{"POST", "/v1/admin/approve", `{"item":"c1","nonce":"n1","at":"2026-11-15T20:00:00Z","x":1}`, true},
		{"POST", "/v1/admin/skip", `{"item":"c1","nonce":"n2","at":"2026-11-15T20:00:00Z","x":1}`, true},
		{"POST", "/v1/admin/grant", `{"step":"mail_send dale","nonce":"n3","at":"2026-11-15T20:00:00Z","x":1}`, true},
		{"POST", "/v1/admin/deploy", `{"item":"u1","nonce":"n4","at":"2026-11-15T20:00:00Z","x":1}`, true},
		{"POST", "/v1/setup/model", `{"base_url":"","api_key":"k","x":1}`, false},
		{"POST", "/v1/setup/model/select", `{"provider_id":"p","model":"m","role":"main","x":1}`, false},
		{"POST", "/v1/setup/mail", `{"imap":"a:1","smtp":"b:2","user":"c","password":"d","x":1}`, false},
		{"POST", "/v1/setup/calendar", `{"url":"https://example.com/c.ics","x":1}`, false},
		{"POST", "/v1/setup/storage", `{"bucket":null,"x":1}`, false},
		{"POST", "/v1/setup/backups", `{"second_disk":"/d","offsite":"","x":1}`, false},
		{"POST", "/v1/setup/updates", `{"github_token":"","mechanic":"","x":1}`, false},
	} {
		if code, _ := p.do(c.method, c.path, c.body, c.sign); code != 400 {
			t.Errorf("%d: %s %s with a field the server does not read answered %d", i, c.method, c.path, code)
		}
	}
	var evs, taps int
	p.k.S.DB.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&evs)
	p.k.S.DB.QueryRow(`SELECT COUNT(*) FROM taps`).Scan(&taps)
	if len(reached) > 0 || evs > 0 || taps > 0 {
		t.Fatalf("refused bodies were taken: reached %v, %d events, %d taps", reached, evs, taps)
	}
	// Pairing too: a code is spent only by a body that names what pairing reads.
	code, _ := api.NewPairCode(context.Background(), p.k.S, "2026-11-27T00:00:00Z")
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	pb, _ := json.Marshal(map[string]string{"code": code, "public_key": base64.StdEncoding.EncodeToString(der), "name": "phone", "device": "x"})
	if r, err := http.Post(p.url+"/v1/pair", "application/json", bytes.NewReader(pb)); err != nil || r.StatusCode != 400 {
		t.Fatalf("a pairing body with a field pairing does not read: %v %v", err, r)
	}
}

// D5 (n.api): a tap carries the stretch it was made in, whatever its start's precision.
// The stretch's start is kept to the nanosecond the audio arrived, and RFC 3339 drops
// trailing zeros, so a lookup by a time range compared as text misses it.
func TestTapCarriesItsStretch(t *testing.T) {
	p := pairedServer(t, api.Hooks{})
	ctx := context.Background()
	at := "2026-11-15T19:09:00.5Z"
	r := underlay.Row{Source: "talk", Lines: []underlay.Line{{Speaker: "voice 1", At: at, Text: "the twenty foot culvert pipe is three forty"}}}
	id, err := p.k.S.AddHeard(ctx, store.HeardRow{Source: "talk", At: at, End: "2026-11-15T19:09:04.25Z", Bytes: r.Bytes(), Blob: strings.Repeat("ab", 32), Landed: at})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.k.S.DB.ExecContext(ctx, `INSERT INTO taps(at, how, stretch) VALUES('2026-11-15T19:09:02Z', 'omi', ?)`, id); err != nil {
		t.Fatal(err)
	}
	code, out := p.do("GET", "/v1/taps/1", "", false)
	st, _ := out["stretch"].(map[string]any)
	if code != 200 || st == nil || st["id"] != fmt.Sprint(id) || st["at"] != at || len(st["lines"].([]any)) != 1 {
		t.Fatalf("the tap answered %d without its stretch %d: %v", code, id, out)
	}
}

// n.api D12: GET /v1/open answers 500 when a projection query fails, never an empty list:
// the waiting drafts are read off their index by name (G198), so with the index gone the
// drafts waiting for the owner's word would drop out of the open items with nothing
// reporting it.
func TestOpenFailsLoudly(t *testing.T) {
	p := pairedServer(t, api.Hooks{})
	if _, err := p.k.S.DB.Exec(`INSERT INTO drafts(turn, call_id, step, tool, call, payload, shown, state, shown_at) VALUES(1, 'toolu_1', 'mail_send bob@example.test', 'mail_send', '{}', '{}', 'to bob: the culvert invoice', 'waiting', '2026-11-27T10:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if code, out := p.do("GET", "/v1/open", "", false); code != 200 || len(out["drafts"].([]any)) != 1 {
		t.Fatalf("with its index, the open items: %d %v, want the one waiting draft", code, out)
	}
	if _, err := p.k.S.DB.Exec(`DROP INDEX drafts_waiting`); err != nil {
		t.Fatal(err)
	}
	if code, out := p.do("GET", "/v1/open", "", false); code != 500 {
		t.Fatalf("with the drafts' index gone the open items answered %d %v, want 500", code, out)
	}
}
