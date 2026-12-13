package main

import (
	"strings"
	"testing"

	"plebian/server/loop"
	"plebian/server/models"
	"plebian/server/ops"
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
