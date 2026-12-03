package s3

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// signed is a request signed as an S3 client signs it (host, x-amz-content-sha256 and
// x-amz-date), with change applied before it is signed or, for after, once it is.
func signed(t *testing.T, method, rawURL, key, secret string, body []byte, at time.Time, before, after func(*http.Request)) *http.Request {
	r, err := http.NewRequest(method, rawURL, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Host = r.URL.Host
	sum := sha256.Sum256(body)
	r.Header.Set("X-Amz-Date", at.UTC().Format(amzDate))
	r.Header.Set("X-Amz-Content-Sha256", hex.EncodeToString(sum[:]))
	a := v4Auth{Key: key, Date: at.UTC().Format("20060102"), Region: "us-east-1", Service: "s3", Signed: []string{"host", "x-amz-content-sha256", "x-amz-date"}}
	if before != nil {
		before(r)
	}
	if a.Signature, err = signature(r, a, r.Header.Get("X-Amz-Content-Sha256"), r.Header.Get("X-Amz-Date"), secret); err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", v4Algorithm+" Credential="+a.Key+"/"+a.scope()+", SignedHeaders="+strings.Join(a.Signed, ";")+", Signature="+a.Signature)
	if after != nil {
		after(r)
	}
	return r
}

// TestSignedRequests: the fixture serves a request signed with its key pair and refuses,
// as S3 does, one signed with another secret or key, one whose body is not the one signed
// for, one dated outside 15 minutes, and one that names no payload hash.
func TestSignedRequests(t *testing.T) {
	b := New("AKFIXTURE", "fixture-secret")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	now := time.Now()
	do := func(r *http.Request) (int, string) {
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(out)
	}
	audio := []byte("OggS fixture audio bytes")
	obj := srv.URL + "/owner-bucket/plebian/blobs/1"
	if st, out := do(signed(t, "PUT", obj, "AKFIXTURE", "fixture-secret", audio, now, nil, nil)); st != 200 {
		t.Fatalf("a signed PUT: %d %s", st, out)
	}
	if st, out := do(signed(t, "GET", obj, "AKFIXTURE", "fixture-secret", nil, now, nil, nil)); st != 200 || out != string(audio) {
		t.Fatalf("a signed GET: %d %q", st, out)
	}
	refused := map[string]struct {
		r    *http.Request
		code string
	}{
		"another secret": {signed(t, "GET", obj, "AKFIXTURE", "another-secret", nil, now, nil, nil), "SignatureDoesNotMatch"},
		"another key":    {signed(t, "GET", obj, "AKOTHER", "fixture-secret", nil, now, nil, nil), "InvalidAccessKeyId"},
		"another path": {signed(t, "GET", obj, "AKFIXTURE", "fixture-secret", nil, now, nil, func(r *http.Request) {
			r.URL.Path += "x"
		}), "SignatureDoesNotMatch"},
		"another body": {signed(t, "PUT", obj, "AKFIXTURE", "fixture-secret", audio, now, nil, func(r *http.Request) {
			r.Body, r.ContentLength = io.NopCloser(bytes.NewReader([]byte("other bytes"))), 11
		}), "XAmzContentSHA256Mismatch"},
		"16 minutes old": {signed(t, "GET", obj, "AKFIXTURE", "fixture-secret", nil, now.Add(-16*time.Minute), nil, nil), "RequestTimeTooSkewed"},
		"no payload hash": {signed(t, "GET", obj, "AKFIXTURE", "fixture-secret", nil, now, nil, func(r *http.Request) {
			r.Header.Del("X-Amz-Content-Sha256")
		}), "InvalidRequest"},
	}
	for name, c := range refused {
		if st, out := do(c.r); st == 200 || !strings.Contains(out, "<Code>"+c.code+"</Code>") {
			t.Errorf("%s: %d %s, want %s", name, st, out, c.code)
		}
	}
	if reqs := b.Requests(); len(reqs) != 2+len(refused) || !bytes.Equal(reqs[0].Body, audio) {
		t.Fatalf("log %d", len(reqs))
	}
}
