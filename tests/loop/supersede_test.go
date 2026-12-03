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
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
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

// TP-07, n.loop D70, D71, D72, D73 (G202): the agent drafting the same call again while its
// draft waits supersedes the earlier draft: one draft of the call waits, the earlier is closed
// unsettled (superseded: no outcome, no settled turn, no tally beyond the new draft shown), the
// open items hold the one waiting, and the earlier draft's new state is sent on a draft event,
// as the release sends released, so the app's thread closes it. The same call is read as a
// repeat is read, canonically: here the repeat's keys come in another order (the fixture model
// compacts a call's spacing, so the order is what differs in its bytes; the repeat's step is
// named from its own first argument, so the two drafts' tallies fall under two steps); a
// waiting draft of another call of the same tool is left waiting.
func TestRedraftSupersedes(t *testing.T) {
	s := &sends{}
	alice := `{"to":"alice@example.test","body":"the culvert invoice"}`
	invoice := `{"to":"bob@example.test","body":"the culvert invoice"}`
	reordered := `{"body":"the culvert invoice","to":"bob@example.test"}`
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		{Match: `post bob the invoice`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(alice)}}}},
		{Match: `drafted`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(invoice)}}}},
		{Match: `drafted`, Reply: &model.Reply{ToolCalls: []model.ToolCall{{Name: "mail_send", Input: []byte(reordered)}}}},
		{Match: `drafted`, Reply: &model.Reply{Text: "Drafted."}},
	}, Default: &model.Reply{Text: "Nothing new."}}, s)
	k.Say("post bob the invoice for the culvert, and alice too")
	var outcomes, waitingEvents, settled int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM outcomes WHERE kind='draft'`).Scan(&outcomes)
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM drafts WHERE settled_turn IS NOT NULL`).Scan(&settled)
	if states, got, again := draftStates(k), tallyOf(k, "mail_send bob@example.test"), tallyOf(k, "mail_send the"); len(states) != 3 || states[0] != "waiting" || states[1] != "superseded" || states[2] != "waiting" ||
		got != (tally{drafts: 1}) || again != (tally{drafts: 1}) || outcomes != 0 || settled != 0 || len(s.sent()) != 0 {
		t.Fatalf("alice's call drafted, then bob's twice (the second with its keys reordered) while the first waits: drafts %v, tallies %+v and %+v, %d draft outcomes, %d settled, sent %d; want [waiting superseded waiting], bob's two shown and none settled, no outcome, no settled turn, nothing sent",
			states, got, again, outcomes, settled, len(s.sent()))
	}
	var ids []string
	for _, d := range openDrafts(t, k) {
		ids = append(ids, fmt.Sprint(d.(map[string]any)["id"]))
	}
	if sort.Strings(ids); fmt.Sprint(ids) != "[1 3]" {
		t.Fatalf("the open items hold drafts %v, not the two waiting (alice's draft 1 and bob's draft 3)", ids)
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
	if len(superseded) != 1 || superseded[0] != 2 || waitingEvents != 3 {
		t.Fatalf("draft events: superseded %v, %d waiting; want bob's draft 2 superseded once after three shown, so the thread closes it and alice's stays open", superseded, waitingEvents)
	}
}
