// Package s3 is an in-memory S3-compatible server (gofakes3) that takes requests signed
// with its one key pair (AWS Signature Version 4, verified in sigv4.go) and records every
// request it serves.
package s3

import (
	"bytes"
	"encoding/xml"
	"io"
	"net/http"
	"time"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"

	"plebian/tests/fixtures"
)

// Bucket is the fixture's state.
type Bucket struct {
	AccessKey, SecretKey string
	log                  *fixtures.Log
}

// New returns a server taking requests signed with accessKey and secretKey; buckets are
// created on first use.
func New(accessKey, secretKey string) *Bucket {
	return &Bucket{AccessKey: accessKey, SecretKey: secretKey, log: fixtures.NewLog("Authorization")}
}

// Requests returns every S3 request received, bodies exact.
func (b *Bucket) Requests() []fixtures.Request { return b.log.List() }

// Handler serves S3 and the control API.
func (b *Bucket) Handler() http.Handler {
	s3 := gofakes3.New(s3mem.New(), gofakes3.WithAutoBucket(true)).Server()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /control/requests", func(w http.ResponseWriter, r *http.Request) {
		fixtures.WriteJSON(w, 200, b.log.List())
	})
	mux.Handle("/", b.log.Recording(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body) // the log has read it already
		r.Body = io.NopCloser(bytes.NewReader(body))
		if e := b.verifyV4(r, body, time.Now()); e != nil {
			out, _ := xml.Marshal(struct {
				XMLName       xml.Name `xml:"Error"`
				Code, Message string
			}{Code: e.Code, Message: e.Message})
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(e.Status)
			_, _ = w.Write(append([]byte(xml.Header), out...))
			return
		}
		s3.ServeHTTP(w, r)
	})))
	return mux
}
