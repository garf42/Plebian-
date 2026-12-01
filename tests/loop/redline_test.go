package loop_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"plebian/server/models"
	"plebian/server/tools"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// failsOn is a read whose run fails when its input holds a phrase.
type failsOn struct{ name, phrase string }

func (f failsOn) Def() models.Tool {
	return models.Tool{Name: f.name, Description: f.name, Schema: tools.Schema(nil, map[string][2]string{"command": {"string", "command"}})}
}
func (failsOn) Class(json.RawMessage) tools.Class { return tools.Read }
func (failsOn) ReachesOut(json.RawMessage) bool   { return false }
func (f failsOn) Run(_ context.Context, in json.RawMessage) (tools.Result, error) {
	if strings.Contains(string(in), f.phrase) && !strings.Contains(string(in), "sudo") {
		return tools.Result{Reading: []byte("Failed to restart nginx.service: Access denied"), Exit: 1}, nil
	}
	return tools.Result{Reading: []byte("ok")}, nil
}

func openRedlines(k *kit.Kit) int {
	var n int
	k.S.DB.QueryRow(`SELECT COUNT(*) FROM loops WHERE kind='redline' AND closed_turn IS NULL`).Scan(&n)
	return n
}

// TP-07, n.loop: a failure closes when another success retraces at least a third of it,
// not only when a call of its own step succeeds: sudo's restart (step "run sudo") closes
// the failed restart (step "run systemctl"); a success that shares only the command's
// frame (date) leaves it open.
func TestRedlineClosedByRetrace(t *testing.T) {
	k := kit.New(t, "anthropic", model.Script{Steps: []*model.Step{
		call("run", `{"command":"systemctl restart nginx"}`),
		{Match: `Access denied`, Reply: &model.Reply{Text: "It failed."}},
		call("run", `{"command":"date"}`),
		{Match: `ok`, Reply: &model.Reply{Text: "It is late."}},
		call("run", `{"command":"sudo systemctl restart nginx"}`),
		{Match: `ok`, Reply: &model.Reply{Text: "Restarted."}},
	}}, failsOn{name: "run", phrase: "systemctl restart nginx"})
	k.Say("restart the web server")
	if n := openRedlines(k); n != 1 {
		t.Fatalf("after the failed restart: %d open redlines", n)
	}
	k.Say("what time is it")
	if n := openRedlines(k); n != 1 {
		t.Fatalf("a success sharing only the frame closed the failure: %d open redlines", n)
	}
	k.Say("try it with sudo")
	if n := openRedlines(k); n != 0 {
		t.Fatalf("sudo's restart succeeded and %d redlines stay open", n)
	}
}
