// Probe: n.models' listing call (models.Detect, which POST /v1/setup/model and A19 run) on
// the owner's provider with the provisioned key: one authenticated listing in each wire
// format until one answers, its models read in that format, every page of it. The key is
// the repository secret PLEBIAN_LIVE_KEY, the endpoint PLEBIAN_LIVE_BASE_URL (Anthropic's
// API when unset), both from the environment; without the key the probe reports
// "blocked: key" and passes, as A19 does. It prints the format, the number of models and
// how many carry a context size and an output limit; never a key, never a model name.
// Run twice; everything but the timings must match.
//
//	PLEBIAN_LIVE_KEY=... go run ./tests/probes/models
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"plebian/server/models"
)

func main() {
	key, base := os.Getenv("PLEBIAN_LIVE_KEY"), os.Getenv("PLEBIAN_LIVE_BASE_URL")
	if key == "" {
		fmt.Println("PROBE blocked: key")
		return
	}
	t0 := time.Now()
	p, ms, err := models.Detect(context.Background(), base, key, http.DefaultClient)
	if err != nil {
		log.Fatalf("PROBE no listing answered: %v", err)
	}
	ctxs, outs := 0, 0
	for _, m := range ms {
		if m.Context > 0 {
			ctxs++
		}
		if m.MaxOut > 0 {
			outs++
		}
	}
	fmt.Printf("PROBE listing answered in the %s format: %d models, %d with a context size, %d with an output limit\n", p.Format, len(ms), ctxs, outs)
	fmt.Printf("TIME listed in %v\n", time.Since(t0).Round(time.Millisecond))
}
