package loop_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"plebian/server/api"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// openDrafts is what the app's Tasks reads: GET /v1/open's drafts, over a paired device.
func openDrafts(t *testing.T, k *kit.Kit) []any {
	t.Helper()
	srv := httptest.NewServer((&api.Server{S: k.S, Clock: k.Clock}).Handler())
	defer srv.Close()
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
	req, _ := http.NewRequest("GET", srv.URL+"/v1/open", nil)
	req.Header.Set("Authorization", "Bearer "+p.Token)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("open items: %v %v", err, resp)
	}
	defer resp.Body.Close()
	var out struct{ Drafts []any }
	json.NewDecoder(resp.Body).Decode(&out)
	return out.Drafts
}

// TP-07, n.loop D70, D71 (G202): the agent drafting the same call again while its draft
// waits supersedes the earlier draft: one draft waits, the earlier is closed unsettled
// (superseded: no outcome, no tally beyond the new draft shown), the open items hold one,
// and the earlier draft's new state is sent on a draft event, as the release sends
// released, so the app's thread closes it.
func TestRedraftSupersedes(t *testing.T) {
	s := &sends{}
	invoice := `{"to":"bob@example.test","body":"the culvert invoice"}`
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `post bob the invoice`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(invoice)}}}},
		{Match: `drafted`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(invoice)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted."}},
	}, Default: &model.Reply{Text: "Nothing new."}}, s)
	k.Say("post bob the invoice for the culvert")
	var outcomes, waitingEvents int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM outcomes WHERE kind='draft'`).Scan(&outcomes)
	if states, got := draftStates(k), tallyOf(k, "mail_send bob@example.test"); len(states) != 2 || states[0] != "superseded" || states[1] != "waiting" ||
		got != (tally{drafts: 2}) || outcomes != 0 || len(s.sent()) != 0 {
		t.Fatalf("the same call drafted twice while the first waits: drafts %v, tally %+v, %d draft outcomes, sent %d; want [superseded waiting], two shown and none settled, no outcome, nothing sent",
			states, got, outcomes, len(s.sent()))
	}
	if open := openDrafts(t, k); len(open) != 1 || open[0].(map[string]any)["id"] != "2" {
		t.Fatalf("the open items hold drafts %v, not the one waiting (draft 2)", open)
	}
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE type='draft' AND json_extract(body, '$.state')='waiting'`).Scan(&waitingEvents)
	var superseded []int64
	rows, err := k.S.DB.Query(`SELECT json_extract(body, '$.draft_id') FROM events WHERE type='draft' AND json_extract(body, '$.state')='superseded' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		superseded = append(superseded, id)
	}
	rows.Close()
	if len(superseded) != 1 || superseded[0] != 1 || waitingEvents != 2 {
		t.Fatalf("draft events: superseded %v, %d waiting; want draft 1 superseded once after two shown, so the thread closes it", superseded, waitingEvents)
	}
}
