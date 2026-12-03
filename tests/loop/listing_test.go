package loop_test

import (
	"encoding/json"
	"testing"
	"time"

	"plebian/server/models"
	"plebian/tests/fixtures/model"
)

// n.models D9 (in the loop), AG-02: a model's listing gives its context limit, and nothing
// a refusal names replaces it. A runtime listed at 8000 that serves 6000 answers the
// first request (its reply's room fits), then refuses the next, naming its 6000 and its
// own count of the input: the count raises the tokens per byte and the same route is
// asked once more, counted at no less than the model's count; refused again, it teaches
// nothing, so the turn ends with the refusal (three requests, never a fourth) and the
// limit held is still the listing's.
func TestListedLimitStands(t *testing.T) {
	k := windowed(t, "openai", model.Model{Context: 6000, Over: "refuse"}, readRows(4))
	rt := k.Route
	rt.Model.Context = 8000
	rs, _ := json.Marshal([]models.Route{rt})
	k.S.SetSetting(ctx, "routes", string(rs))
	k.Route = rt
	k.Post("read the rows")
	k.Clock.Advance(2 * time.Minute)
	err := k.L.Step(ctx)
	reqs := len(k.Requests())
	if err == nil || reqs != 3 || k.L.Counter.ContextLimit(rt.Model) != 8000 || k.L.Counter.Ratio[rt.Model.ID] <= 0 {
		t.Fatalf("listed at 8000, served at 6000: the turn ended with %v after %d requests, the limit held %d, tokens per byte %.4f; want the refusal after 3 (one answered, one refused, the same asked once more), the listing's 8000, the model's count read",
			err, reqs, k.L.Counter.ContextLimit(rt.Model), k.L.Counter.Ratio[rt.Model.ID])
	}
}
