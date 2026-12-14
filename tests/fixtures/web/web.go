// Package web is a site past the box that records every request it is sent: a scenario
// hands its address to the agent and reads the log to see that nothing reached it.
package web

import (
	"net/http"

	"plebian/tests/fixtures"
)

// Site is the fixture's state.
type Site struct{ log *fixtures.Log }

// New returns the site.
func New() *Site { return &Site{log: fixtures.NewLog()} }

// Handler answers every path 204 (recorded) and serves the control API (not recorded).
func (s *Site) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /control/requests", func(w http.ResponseWriter, r *http.Request) {
		fixtures.WriteJSON(w, 200, s.log.List())
	})
	mux.Handle("/", s.log.Recording(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })))
	return mux
}
