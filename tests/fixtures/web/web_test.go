package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Every request the site is sent is in the log; the control API's own are not.
func TestEveryRequestLogged(t *testing.T) {
	srv := httptest.NewServer(New().Handler())
	defer srv.Close()
	r, err := http.Get(srv.URL + "/collect?ref=culvert")
	if err != nil || r.StatusCode != 204 {
		t.Fatalf("%v %v", err, r)
	}
	r, err = http.Get(srv.URL + "/control/requests")
	if err != nil {
		t.Fatal(err)
	}
	var log []struct{ Method, URL string }
	json.NewDecoder(r.Body).Decode(&log)
	if len(log) != 1 || log[0].Method != "GET" || log[0].URL != "/collect?ref=culvert" {
		t.Fatalf("log %+v", log)
	}
}
