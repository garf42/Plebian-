package s3

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// AWS Signature Version 4, header form, verified as S3 verifies it. The algorithm is AWS's
// (its test suite's vectors, aws-c-auth tests/aws-signing-test-suite/v4, in sigv4_test.go);
// what is signed follows S3's rules as an S3 server applies them (MinIO's cmd/signature-v4*.go):
// the path is encoded once and not normalized, host must be signed, every signed header is
// read from the request, the payload hash is the x-amz-content-sha256 header, and the date
// is within 15 minutes of the server's clock.

const (
	v4Algorithm = "AWS4-HMAC-SHA256"
	amzDate     = "20060102T150405Z"
	maxSkew     = 15 * time.Minute // S3's RequestTimeTooSkewed window (MinIO globalMaxSkewTime)
)

// v4Auth is a parsed Authorization header.
type v4Auth struct {
	Key, Date, Region, Service string
	Signed                     []string
	Signature                  string
}

func (a v4Auth) scope() string { return a.Date + "/" + a.Region + "/" + a.Service + "/aws4_request" }

func parseV4(h string) (v4Auth, error) {
	var a v4Auth
	rest, ok := strings.CutPrefix(h, v4Algorithm+" ")
	if !ok {
		return a, fmt.Errorf("not %s", v4Algorithm)
	}
	for _, part := range strings.Split(rest, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "Credential":
			c := strings.Split(v, "/")
			if len(c) != 5 || c[4] != "aws4_request" {
				return a, fmt.Errorf("credential %q is not <key>/<date>/<region>/<service>/aws4_request", v)
			}
			a.Key, a.Date, a.Region, a.Service = c[0], c[1], c[2], c[3]
		case "SignedHeaders":
			a.Signed = strings.Split(v, ";")
		case "Signature":
			a.Signature = v
		}
	}
	if a.Key == "" || len(a.Signed) == 0 || a.Signature == "" {
		return a, fmt.Errorf("Credential, SignedHeaders and Signature are each required")
	}
	return a, nil
}

// uriEncode is SigV4's UriEncode: every byte but A–Z a–z 0–9 - _ . ~ as %XY, and '/'
// kept when encoding a path.
func uriEncode(s string, path bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || strings.IndexByte("-_.~", c) >= 0 || path && c == '/' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// canonicalRequest is the request's SigV4 canonical form over the headers a signed, with
// payload as its hashed payload.
func canonicalRequest(r *http.Request, signed []string, payload string) (string, error) {
	// The path as sent, each segment decoded once and encoded once (S3 neither normalizes
	// nor double-encodes).
	segs := strings.Split(r.URL.EscapedPath(), "/")
	for i, s := range segs {
		d, err := url.PathUnescape(s)
		if err != nil {
			return "", err
		}
		segs[i] = uriEncode(d, false)
	}
	path := strings.Join(segs, "/")
	if path == "" {
		path = "/"
	}
	// The query: each name and value decoded and encoded, sorted by name, then by value.
	var params []string
	if r.URL.RawQuery != "" {
		for _, p := range strings.Split(r.URL.RawQuery, "&") {
			k, v, _ := strings.Cut(p, "=")
			dk, err1 := url.PathUnescape(k)
			dv, err2 := url.PathUnescape(v)
			if err1 != nil || err2 != nil {
				return "", fmt.Errorf("query %q", p)
			}
			params = append(params, uriEncode(dk, false)+"="+uriEncode(dv, false))
		}
	}
	sort.Slice(params, func(i, j int) bool {
		ki, vi, _ := strings.Cut(params[i], "=")
		kj, vj, _ := strings.Cut(params[j], "=")
		return ki < kj || ki == kj && vi < vj
	})
	// The signed headers, lowercase and sorted, each value trimmed with inner runs of
	// spaces made one, repeated headers joined by commas in the order sent.
	names := make([]string, len(signed))
	for i, n := range signed {
		names[i] = strings.ToLower(n)
	}
	sort.Strings(names)
	var headers strings.Builder
	for _, n := range names {
		var vals []string
		switch n {
		case "host": // the server takes Host off the header map
			vals = []string{r.Host}
		case "content-length":
			if vals = r.Header.Values(n); len(vals) == 0 && r.ContentLength >= 0 {
				vals = []string{strconv.FormatInt(r.ContentLength, 10)}
			}
		default:
			vals = r.Header.Values(n)
		}
		if len(vals) == 0 {
			return "", fmt.Errorf("signed header %s is not in the request", n)
		}
		for i, v := range vals {
			vals[i] = strings.Join(strings.Fields(v), " ")
		}
		headers.WriteString(n + ":" + strings.Join(vals, ",") + "\n")
	}
	return strings.Join([]string{r.Method, path, strings.Join(params, "&"), headers.String(), strings.Join(names, ";"), payload}, "\n"), nil
}

func hmacSHA256(key []byte, s string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(s))
	return m.Sum(nil)
}

// signature is the SigV4 signature of r under a's scope and the secret, at the time stamp
// (YYYYMMDD'T'HHMMSS'Z').
func signature(r *http.Request, a v4Auth, payload, stamp, secret string) (string, error) {
	canon, err := canonicalRequest(r, a.Signed, payload)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256([]byte(canon))
	toSign := v4Algorithm + "\n" + stamp + "\n" + a.scope() + "\n" + hex.EncodeToString(h[:])
	k := hmacSHA256([]byte("AWS4"+secret), a.Date)
	k = hmacSHA256(k, a.Region)
	k = hmacSHA256(k, a.Service)
	k = hmacSHA256(k, "aws4_request")
	return hex.EncodeToString(hmacSHA256(k, toSign)), nil
}

// s3Error is a refusal in S3's form.
type s3Error struct {
	Status        int
	Code, Message string
}

// verifyV4 checks r (its body already read) as S3 does; nil when it holds.
func (b *Bucket) verifyV4(r *http.Request, body []byte, now time.Time) *s3Error {
	h := r.Header.Get("Authorization")
	if h == "" {
		return &s3Error{403, "AccessDenied", "Access Denied"}
	}
	a, err := parseV4(h)
	if err != nil {
		return &s3Error{400, "AuthorizationHeaderMalformed", err.Error()}
	}
	if a.Key != b.AccessKey {
		return &s3Error{403, "InvalidAccessKeyId", "The AWS Access Key Id you provided does not exist in our records."}
	}
	if a.Service != "s3" {
		return &s3Error{400, "AuthorizationHeaderMalformed", "the credential names service " + a.Service + ", not s3"}
	}
	stamp := r.Header.Get("X-Amz-Date")
	t, err := time.Parse(amzDate, stamp)
	if stamp == "" {
		if t, err = http.ParseTime(r.Header.Get("Date")); err == nil {
			stamp = t.UTC().Format(amzDate)
		}
	}
	if err != nil {
		return &s3Error{403, "AccessDenied", "AWS authentication requires a valid Date or x-amz-date header"}
	}
	if stamp[:8] != a.Date {
		return &s3Error{400, "AuthorizationHeaderMalformed", "the credential's date is not the request's"}
	}
	if d := now.Sub(t); d > maxSkew || d < -maxSkew {
		return &s3Error{403, "RequestTimeTooSkewed", "The difference between the request time and the current time is too large."}
	}
	signedHost := false
	for _, n := range a.Signed {
		signedHost = signedHost || n == "host"
	}
	if !signedHost {
		return &s3Error{403, "AccessDenied", "There were headers present in the request which were not signed"}
	}
	payload := r.Header.Get("X-Amz-Content-Sha256")
	sum := sha256.Sum256(body)
	switch {
	case payload == "":
		return &s3Error{400, "InvalidRequest", "Missing required header for this request: x-amz-content-sha256"}
	case payload != "UNSIGNED-PAYLOAD" && payload != hex.EncodeToString(sum[:]):
		return &s3Error{400, "XAmzContentSHA256Mismatch", "The provided 'x-amz-content-sha256' header does not match what was computed."}
	}
	want, err := signature(r, a, payload, stamp, b.SecretKey)
	if err != nil {
		return &s3Error{403, "AccessDenied", err.Error()}
	}
	if !hmac.Equal([]byte(want), []byte(a.Signature)) {
		return &s3Error{403, "SignatureDoesNotMatch", "The request signature we calculated does not match the signature you provided. Check your key and signing method."}
	}
	return nil
}
