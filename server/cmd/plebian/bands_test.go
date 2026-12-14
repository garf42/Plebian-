package main

import (
	"reflect"
	"strings"
	"testing"

	"plebian/server/loop"
	"plebian/server/models"
	"plebian/server/ops"
	"plebian/server/store"
	"plebian/server/tools"
)

// G298, decisions §1 and §5: the owner band is exactly ask, keep, lookup, entry, read, run,
// use and propose; the sweep's is those and search and fetch. Nothing else is in either.
func TestBands(t *testing.T) {
	owner, sweep := bands(loop.CoreTools(nil, nil), tools.Client{}, nil, &tools.Use{}, (&ops.Brief{}).Propose(), nil)
	names := func(b []models.Tool) string {
		var n []string
		for _, t := range b {
			n = append(n, t.Name)
		}
		return strings.Join(n, " ")
	}
	if got := names(owner.Band()); got != "ask entry keep lookup propose read run use" {
		t.Errorf("the owner band: %s", got)
	}
	if got := names(sweep.Band()); got != "ask entry fetch keep lookup propose read run search use" {
		t.Errorf("the sweep's band: %s", got)
	}
}

// n.tools D41: no setting reaches search. tools.Search holds no string of its own (its Run
// builds the URL from tools.DefaultSearch) and bands takes no store, so a URL a settings
// row names is read by nothing.
func TestNoSettingReachesSearch(t *testing.T) {
	s := reflect.TypeOf(tools.Search{})
	for i := 0; i < s.NumField(); i++ {
		if f := s.Field(i); f.Type.Kind() == reflect.String {
			t.Errorf("tools.Search has a string field %s", f.Name)
		}
	}
	b := reflect.TypeOf(bands)
	for i := 0; i < b.NumIn(); i++ {
		if b.In(i) == reflect.TypeOf(&store.Store{}) {
			t.Errorf("bands takes a store (parameter %d)", i)
		}
	}
}
