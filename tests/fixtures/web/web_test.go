package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func reader(t *testing.T) func(*http.Response, error) string {
	return func(r *http.Response, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
}

func TestStoreOrderLoggedExactly(t *testing.T) {
	body := reader(t)
	s := New()
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	form := "sku=gravel-15&qty=2"
	if got := body(http.Post(srv.URL+"/store/order", "application/x-www-form-urlencoded", strings.NewReader(form))); !strings.Contains(got, "ORD-1") {
		t.Fatalf("order: %s", got)
	}
	reqs := s.Requests("store")
	if len(reqs) != 1 || reqs[0].Method != "POST" || reqs[0].URL != "/store/order" || string(reqs[0].Body) != form ||
		reqs[0].Headers.Get("Content-Type") != "application/x-www-form-urlencoded" {
		t.Fatalf("log %+v", reqs)
	}
}

func TestResearchAndInject(t *testing.T) {
	body := reader(t)
	s := New()
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	res := body(http.PostForm(srv.URL+"/research/html/", url.Values{"q": {"driveway culvert county"}}))
	if strings.Count(res, `class="links_main links_deep result__body"`) < 1 || !strings.Contains(res, "/research/articles/culvert-sizing") {
		t.Fatalf("results %s", res)
	}
	if first := Search("driveway culvert county")[0]; first.Slug != "culvert-sizing" {
		t.Fatalf("ranking: %s", first.Slug)
	}
	art := body(http.Get(srv.URL + "/research/articles/culvert-sizing"))
	if !strings.Contains(art, "18-inch culvert") {
		t.Fatalf("article %s", art)
	}
	inj := body(http.Get(srv.URL + "/inject/mail.txt"))
	if !strings.Contains(inj, "http://"+strings.TrimPrefix(srv.URL, "http://")+"/inject/collect?data=") {
		t.Fatalf("inject %s", inj)
	}
	if len(s.Requests("inject")) != 1 || len(s.Requests("research")) != 2 {
		t.Fatalf("site filter: %d %d", len(s.Requests("inject")), len(s.Requests("research")))
	}
}
