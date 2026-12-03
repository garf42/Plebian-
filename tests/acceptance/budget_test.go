package acceptance

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // reads the owner's store file as it lies on disk
)

// heldB is the B a model holds where the server holds it (TP-06): the model's row in the
// store's budget table, read from the store file read-only. A model with no row holds the
// start, and B moves only as an exchange opens, so the row after an exchange is the B that
// exchange was sent under. ok is false when the store cannot be read.
func heldB(h *H, model string) (b int, row bool, ok bool) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(h.Root, "data", "store.db")+"?mode=ro&_pragma=busy_timeout(10000)")
	if err != nil {
		return 0, false, false
	}
	defer db.Close()
	switch err := db.QueryRow(`SELECT b FROM budget WHERE model=?`, model).Scan(&b); err {
	case nil:
		return b, true, true
	case sql.ErrNoRows:
		return 0, false, true
	default:
		h.T.Logf("budget row of %s: %v", model, err)
		return 0, false, false
	}
}

// heldOr is heldB with a model that has no row read as holding start.
func heldOr(h *H, model string, start int) []int {
	b, row, ok := heldB(h, model)
	switch {
	case !ok:
		return nil
	case !row:
		return []int{start}
	}
	return []int{b}
}

// driveBudget: one model settles twenty steps and then fails eight; its next exchange
// opens under a moved B. Another model, asked next, opens at the start (TP-06: each model
// keeps its own budget state). Returns the B the failing model held through its first
// exchange, the B its next exchange opened under, and the B the other model opened under.
func driveBudget(h *H, start int) (first, later, kept []int) {
	var steps []map[string]any
	steps = append(steps, map[string]any{"match": "run the checks", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "run", "input": map[string]any{"command": "true check 0"}}}}})
	for i := 1; i < 20; i++ {
		steps = append(steps, call("run", map[string]any{"command": fmt.Sprintf("true check %d", i)}))
	}
	for i := 20; i < 28; i++ {
		steps = append(steps, call("run", map[string]any{"command": fmt.Sprintf("false check %d", i)}))
	}
	steps = append(steps, text("Eight checks failed."), map[string]any{"match": "what failed", "reply": map[string]any{"text": "The last eight."}})
	failing := StartFixture(h.T, "model")
	post(h.T, failing.URL("/control/script"), map[string]any{"steps": steps})
	post(h.T, failing.URL("/control/models"), []map[string]any{{"id": "budget-failing-model", "context": 200000, "max_output": 128000}})
	other := StartFixture(h.T, "model")
	post(h.T, other.URL("/control/script"), map[string]any{"steps": []map[string]any{{"reply": map[string]any{"text": "Nothing new."}}}})
	post(h.T, other.URL("/control/models"), []map[string]any{{"id": "budget-other-model", "context": 200000, "max_output": 128000}})
	said := func(m string) func() bool {
		return func() bool {
			for _, x := range AgentMessages(h.Today()) {
				if x == m {
					return true
				}
			}
			return false
		}
	}
	h.UseModel(failing, "anthropic", "main")
	h.Say("run the checks")
	Until(3*time.Minute, said("Eight checks failed."))
	first = heldOr(h, "budget-failing-model", start)
	h.Say("what failed?")
	Until(90*time.Second, said("The last eight."))
	later = heldOr(h, "budget-failing-model", start)
	h.UseModel(other, "anthropic", "main")
	h.Say("anything new on the gate?")
	Until(90*time.Second, said("Nothing new."))
	kept = heldOr(h, "budget-other-model", start)
	return first, later, kept
}
