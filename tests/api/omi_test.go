package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plebian/server/api"
	"plebian/server/audio"
	"plebian/server/ops"
)

// D8 (n.api): the app's report of the Omi is kept with the Omi's model, the state it means
// and when it came; the agent's live state (the omi skill's) reads it beside the release's
// firmware package, GET /v1/firmware's body. Before any report the Omi is null; a release
// without a package has none.
func TestOmiLiveState(t *testing.T) {
	img, _ := mcuboot([]byte{1, 2, 3})
	dir := filepath.Join(t.TempDir(), "firmware")
	if err := ops.FetchFirmware(context.Background(), release(t, t.TempDir(), img), dir); err != nil {
		t.Fatal(err)
	}
	var an *audio.Node
	p := pairedServer(t, api.Hooks{OmiState: func(ctx context.Context, _ string, b []byte) error { return an.OmiState(ctx, b) }})
	an = &audio.Node{S: p.k.S, Clock: p.k.Clock}
	type state struct {
		Omi *struct {
			State, Model, Firmware, At string
			Battery                    int
			WaitingFiles               int `json:"waiting_files"`
		}
		Package *struct{ Tag, Model, Firmware string } `json:"firmware_package"`
	}
	read := func(dir string) state {
		var s state
		b := (&api.Server{S: p.k.S, FirmwareDir: dir}).Omi(context.Background())
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatalf("live state %s: %v", b, err)
		}
		return s
	}
	if s := read(dir); s.Omi != nil || s.Package == nil || s.Package.Tag != "Omi_CV1_v3.0.24" || s.Package.Model != "Omi CV 1" {
		t.Fatalf("before any report: %+v", s)
	}
	code, _ := p.do("POST", "/v1/omi/state", `{"connected":true,"battery":41,"model":"Omi CV 1","firmware":"3.0.24","clock_offset_ms":-1200,"waiting_files":2}`, false)
	s := read(dir)
	if code != 200 || s.Omi == nil || s.Omi.Model != "Omi CV 1" || s.Omi.Battery != 41 || s.Omi.State != "syncing" || s.Omi.WaitingFiles != 2 ||
		s.Omi.At != p.k.Clock.Now().UTC().Format(time.RFC3339Nano) {
		t.Fatalf("the Omi's report with its model: %d, kept %+v", code, s.Omi)
	}
	if s := read(filepath.Join(t.TempDir(), "none")); s.Package != nil || s.Omi == nil {
		t.Fatalf("a release without a package: %+v", s)
	}
}

// D9 (n.api): POST /v1/omi/state is a trust boundary: its strings come from whatever Bluetooth
// peripheral the owner paired, and the server replays them into the agent's context through
// the omi skill's live block. A body whose values are not the types API.md names, that
// leaves a field out, whose battery is outside the Battery Service's 0 to 100 (or -1, none
// read yet), whose waiting count is negative, or whose Device Information strings run past a
// GATT value's 512 octets is refused whole (400) and keeps nothing; 512 characters is taken.
func TestOmiStateRefusesBadValues(t *testing.T) {
	var an *audio.Node
	p := pairedServer(t, api.Hooks{OmiState: func(ctx context.Context, _ string, b []byte) error { return an.OmiState(ctx, b) }})
	an = &audio.Node{S: p.k.S, Clock: p.k.Clock}
	body := func(battery, model, waiting string) string {
		return fmt.Sprintf(`{"connected":true,"battery":%s,"model":%s,"firmware":"3.0.24","clock_offset_ms":0,"waiting_files":%s}`, battery, model, waiting)
	}
	if code, _ := p.do("POST", "/v1/omi/state", body("41", `"Omi CV 1"`, "0"), false); code != 200 {
		t.Fatalf("a good report: %d", code)
	}
	kept := p.k.S.Setting(context.Background(), "omi_state")
	long := `"` + strings.Repeat("x", 513) + `"`
	for i, b := range []string{
		body(`"41"`, `"Omi CV 1"`, "0"),
		body("101", `"Omi CV 1"`, "0"),
		body("-2", `"Omi CV 1"`, "0"),
		body("41.5", `"Omi CV 1"`, "0"),
		body("41", "7", "0"),
		body("41", long, "0"),
		body("41", `"Omi CV 1"`, "-1"),
		`{"connected":"yes","battery":41,"model":"Omi CV 1","firmware":"3.0.24","clock_offset_ms":0,"waiting_files":0}`,
		`{"connected":true,"battery":41,"firmware":"3.0.24","clock_offset_ms":0,"waiting_files":0}`,
		`{"connected":true,"battery":41,"model":"Omi CV 1","firmware":` + long + `,"clock_offset_ms":0,"waiting_files":0}`,
	} {
		if code, _ := p.do("POST", "/v1/omi/state", b, false); code != 400 {
			t.Errorf("%d: a report the Omi could not have sent answered %d: %.120s", i, code, b)
		}
	}
	if got := p.k.S.Setting(context.Background(), "omi_state"); got != kept {
		t.Fatalf("a refused report was kept: %s", got)
	}
	if code, _ := p.do("POST", "/v1/omi/state", body("-1", `"`+strings.Repeat("x", 512)+`"`, "3"), false); code != 200 {
		t.Fatalf("a report at the bounds (no battery read yet, a 512-character model) answered %d", code)
	}
}
