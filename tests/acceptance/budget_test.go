package acceptance

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite" // reads the owner's store file as it lies on disk
)

// heldB is the B a model holds where the server holds it (TP-06): the model's row in the
// store's budget table. A model with no row holds the start, and B moves only as an
// exchange opens, so the row after an exchange is the B that exchange was sent under. ok is
// false when the store cannot be read.
func heldB(h *H, model string) (b int, row bool, ok bool) {
	return budgetRow(h.T, filepath.Join(h.Root, "data", "store.db"), model)
}

// budgetStoreEnv and budgetModelEnv carry a budget row read to this test binary run again
// as root (TestMain): the store is its owner's alone (n.store D2), and the scenarios run as
// a user that is not, with sudo -n for what only root may do (n.proof D47).
const budgetStoreEnv, budgetModelEnv = "PLEBIAN_ACC_BUDGET_STORE", "PLEBIAN_ACC_BUDGET_MODEL"

// budgetRow reads model's row of the budget table in the store file at store, through this
// binary run again under sudo. A read that fails is ok false, never "no row".
func budgetRow(t testing.TB, store, model string) (b int, row bool, ok bool) {
	self, err := os.Executable()
	if err != nil {
		t.Logf("budget row of %s: %v", model, err)
		return 0, false, false
	}
	out, err := sudo("env", budgetStoreEnv+"="+store, budgetModelEnv+"="+model, self).Output()
	var r struct {
		B   int
		Row bool
	}
	if err == nil {
		err = json.Unmarshal(out, &r)
	}
	if err != nil {
		var x *exec.ExitError
		if errors.As(err, &x) {
			err = fmt.Errorf("%v: %s", err, x.Stderr)
		}
		t.Logf("budget row of %s: %v", model, err)
		return 0, false, false
	}
	return r.B, r.Row, true
}

// readBudgetRow is budgetRow's other half, in the binary run as root: the row read from the
// live store read-only (WAL: a reader sees the last committed state), printed as JSON.
func readBudgetRow(store, model string) error {
	db, err := sql.Open("sqlite", "file:"+store+"?mode=ro&_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	defer db.Close()
	var r struct {
		B   int
		Row bool
	}
	switch err := db.QueryRow(`SELECT b FROM budget WHERE model=?`, model).Scan(&r.B); err {
	case nil:
		r.Row = true
	case sql.ErrNoRows:
	default:
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(r)
}

func TestMain(m *testing.M) {
	if store := os.Getenv(budgetStoreEnv); store != "" {
		if err := readBudgetRow(store, os.Getenv(budgetModelEnv)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// n.proof D47: the install's files only root can read are read by a test process that is not
// root, as CI's runner runs the scenarios: a budget row from the store (the row a model
// holds, no row for a model that holds none, and a store that cannot be read is no read at
// all, never "no row"), and run/api.json.
func TestReadsTheOwnersFiles(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("the read under test is a user's that is not root: run as one with sudo -n, as CI's runner does")
	}
	data := filepath.Join(t.TempDir(), "data")
	store := filepath.Join(data, "store.db")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+store+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close(); sudo("rm", "-rf", data).Run() })
	if _, err := db.Exec(`CREATE TABLE budget(model TEXT PRIMARY KEY, b INTEGER NOT NULL, state TEXT NOT NULL DEFAULT '{}'); INSERT INTO budget(model, b) VALUES ('held', 40960)`); err != nil {
		t.Fatal(err)
	}
	api := filepath.Join(data, "api.json")
	if err := os.WriteFile(api, []byte(`{"addr":"127.0.0.1:1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// As an install lays them: the store's directory and files another's (here root's), 0700,
	// the server holding the store open in WAL mode; api.json another's, 0600.
	runOut(t, sudo("chown", "-R", "root:root", data))
	if _, err := os.ReadFile(store); err == nil {
		t.Fatalf("this process, uid %d, still reads %s", os.Geteuid(), store)
	}
	if b, err := readRoot(api); string(b) != `{"addr":"127.0.0.1:1"}` {
		t.Errorf("api.json, the server's alone, read as %q: %v", b, err)
	}
	if b, row, ok := budgetRow(t, store, "held"); !ok || !row || b != 40960 {
		t.Errorf("the row of a model holding 40960 read as b %d, row %v, ok %v", b, row, ok)
	}
	if b, row, ok := budgetRow(t, store, "other"); !ok || row {
		t.Errorf("a model with no row read as b %d, row %v, ok %v", b, row, ok)
	}
	if _, row, ok := budgetRow(t, filepath.Join(data, "absent.db"), "held"); ok || row {
		t.Errorf("a store that cannot be opened read as ok %v, row %v", ok, row)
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
