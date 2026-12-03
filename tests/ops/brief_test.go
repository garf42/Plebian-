package ops_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"plebian/server/api"
	"plebian/server/config"
	"plebian/server/grammar"
	"plebian/server/models"
	"plebian/server/ops"
	"plebian/server/store"
	"plebian/server/tools"
	"plebian/tests/kit"
)

var bctx = context.Background()

// briefKit is a brief over a fresh store, a fake GitHub and a stand-in replay.
type briefKit struct {
	t        *testing.T
	b        *ops.Brief
	s        *store.Store
	clock    *kit.Clock
	enqueued []string
	gh       *http.ServeMux
	mu       sync.Mutex
	issues   []map[string]string
	differ   []string // what the stand-in replay reports for every candidate
	replays  int
	told     []string // what the brief put to the owner (Ask)
	// ciConclusion is how the fake CI's run on a mechanic's branch ended (ciPasses).
	ciConclusion string
}

func newBrief(t *testing.T) *briefKit {
	dir := t.TempDir()
	r := ops.Root(dir)
	os.MkdirAll(r.P("run"), 0o700)
	s, err := store.Open(filepath.Join(dir, "store.db"), store.DirBlobs{Dir: filepath.Join(dir, "blobs")})
	if err != nil {
		t.Fatal(err)
	}
	g, _ := grammar.Open(bctx, s)
	s.SetSpeller(g)
	t.Cleanup(func() { s.Close() })
	k := &briefKit{t: t, s: s, clock: kit.NewClock(time.Date(2026, 11, 27, 15, 0, 0, 0, time.UTC)), gh: http.NewServeMux()}
	srv := httptest.NewServer(k.gh)
	t.Cleanup(srv.Close)
	k.gh.HandleFunc("POST /repos/owner/plebian/issues", func(w http.ResponseWriter, r *http.Request) {
		var v map[string]string
		json.NewDecoder(r.Body).Decode(&v)
		if r.Header.Get("Authorization") != "Bearer gh-token-123" {
			w.WriteHeader(401)
			return
		}
		k.mu.Lock()
		k.issues = append(k.issues, v)
		n := len(k.issues)
		k.mu.Unlock()
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]any{"number": 40 + n, "html_url": srv.URL + "/owner/plebian/issues/" + string(rune('0'+n))})
	})
	sec := &config.Secrets{Path: filepath.Join(dir, "secrets.json")}
	k.b = &ops.Brief{S: s, Root: r, Clock: k.clock, Secrets: sec, Repo: "https://github.com/owner/plebian", API: srv.URL, HTTP: srv.Client(),
		Enqueue: func(_ context.Context, kind, body string) error {
			k.enqueued = append(k.enqueued, kind+": "+body)
			return nil
		},
		Ask: func(_ context.Context, text string) error {
			k.mu.Lock()
			k.told = append(k.told, text)
			k.mu.Unlock()
			return nil
		}}
	ops.Replay = func(_ context.Context, cand string) (string, string, int, []string, error) {
		k.replays++
		return filepath.Dir(cand), "abcdef0123456789", 12 - len(k.differ), append([]string(nil), k.differ...), nil
	}
	t.Cleanup(func() { ops.Replay = nil })
	return k
}

func (k *briefKit) decide(item, state string) {
	k.s.Emit(bctx, k.clock.Now().UTC().Format(time.RFC3339Nano), "decision", map[string]any{"item": item, "state": state, "device": "d1"}, 0)
}

func (k *briefKit) week() map[string]ops.Item {
	v, err := k.b.Week(bctx)
	if err != nil {
		k.t.Fatal(err)
	}
	out := map[string]ops.Item{}
	for _, it := range v.(map[string]any)["brief"].([]ops.Item) {
		out[it.ID] = it
	}
	return out
}

// PL-06: the sweep opens weekly as a clock turn (a word to go out on), the first a week
// after a model is connected, naming what Plebian runs and what broke.
func TestSweepWeekly(t *testing.T) {
	k := newBrief(t)
	k.b.Step(bctx)
	if len(k.enqueued) != 0 {
		t.Fatal("a sweep opened with no model connected")
	}
	k.s.SetSetting(bctx, "routes", `[{"model":{"id":"m"}}]`)
	k.b.Step(bctx)
	k.clock.Advance(ops.SweepEvery - time.Minute)
	k.b.Step(bctx)
	if len(k.enqueued) != 0 {
		t.Fatal("a sweep opened within the model's first week")
	}
	k.clock.Advance(time.Minute)
	k.b.Step(bctx)
	k.b.Step(bctx)
	if len(k.enqueued) != 1 || !strings.HasPrefix(k.enqueued[0], "clock: This week's sweep.") || !strings.Contains(k.enqueued[0], "modernc.org/sqlite") || !strings.Contains(k.enqueued[0], "Claude Duet") {
		t.Fatalf("sweeps %d: %.300q", len(k.enqueued), k.enqueued)
	}
	k.clock.Advance(ops.SweepEvery - time.Minute)
	k.b.Step(bctx)
	k.clock.Advance(time.Minute)
	k.b.Step(bctx)
	if len(k.enqueued) != 2 {
		t.Fatalf("after a week: %d sweeps", len(k.enqueued))
	}
}

// D22 (n.ops), PL-06, G076: the sweep is weekly by default and the clock can learn another
// cadence: the sweep's work asked for in the same window on two days (propose run on the
// owner's word) opens the sweep in that window on the third, once, before the week is up.
func TestSweepLearnsCadence(t *testing.T) {
	k := newBrief(t)
	k.s.SetSetting(bctx, "tz", "UTC")
	k.s.SetSetting(bctx, "routes", `[{"model":{"id":"m"}}]`)
	k.b.Step(bctx) // the week starts with the model (15:00, Nov 27)
	day := func(d, h, m int) time.Time { return time.Date(2026, 11, 27+d, h, m, 0, 0, time.UTC) }
	for d := 1; d <= 2; d++ {
		k.s.DB.Exec(`INSERT INTO step_runs(step, tool, at, opener, turn) VALUES('propose security','propose',?,'owner',0)`, day(d, 9, 0).Format(time.RFC3339Nano))
	}
	k.clock.Advance(day(3, 8, 0).Sub(k.clock.Now()))
	k.b.Step(bctx)
	if len(k.enqueued) != 0 {
		t.Fatalf("a sweep before the learned window: %d", len(k.enqueued))
	}
	k.clock.Advance(day(3, 9, 5).Sub(k.clock.Now()))
	k.b.Step(bctx)
	k.b.Step(bctx)
	if len(k.enqueued) != 1 || !strings.HasPrefix(k.enqueued[0], "clock: This week's sweep.") {
		t.Fatalf("on the third morning, four days before the week is up: %d sweeps", len(k.enqueued))
	}
	k.clock.Advance(day(3, 12, 0).Sub(k.clock.Now()))
	k.b.Step(bctx)
	if len(k.enqueued) != 1 {
		t.Fatalf("the learned window swept %d times in one day", len(k.enqueued))
	}
}

// D14 (n.ops), PL-06: an approved change goes on: with no mechanic configured it becomes
// an issue on the repository, once; a skipped one goes nowhere.
func TestApprovedChangeBecomesIssue(t *testing.T) {
	k := newBrief(t)
	p := k.b.Propose()
	for _, in := range []string{`{"lane":"security","text":"Update golang.org/x/net to 0.64.0\nCVE-2026-1234 in http2."}`, `{"lane":"ideas","text":"A morning look, as Claude Duet's brief."}`} {
		if r, _ := p.Run(bctx, json.RawMessage(in)); r.Exit != 0 {
			t.Fatalf("propose: %s", r.Reading)
		}
	}
	if r, _ := p.Run(bctx, json.RawMessage(`{"lane":"standing","text":"x"}`)); r.Exit == 0 {
		t.Fatal("propose took the standing lane, which only records fill")
	}
	w := k.week()
	if w["c1"].State != "proposed" || w["c1"].Lane != "security" || w["c2"].Lane != "ideas" {
		t.Fatalf("brief %+v", w)
	}
	k.b.Secrets.Set(ops.GitHubTokenSecret, "gh-token-123")
	k.decide("c1", "approved")
	k.decide("c2", "skipped")
	k.b.Step(bctx)
	k.b.Step(bctx)
	if len(k.issues) != 1 || k.issues[0]["title"] != "Update golang.org/x/net to 0.64.0" || !strings.Contains(k.issues[0]["body"], "CVE-2026-1234") {
		t.Fatalf("issues filed: %v", k.issues)
	}
	if w := k.week(); w["c1"].Replay != "issue #41" {
		t.Fatalf("c1 after its issue: %+v", w["c1"])
	}
}

// fakeRunner answers runner jobs on a socket, keeping each.
func fakeRunner(t *testing.T, exit int) (tools.Client, *[]tools.Job) {
	sock := filepath.Join(t.TempDir(), "r.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var jobs []tools.Job
	var mu sync.Mutex
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			var j tools.Job
			json.NewDecoder(c).Decode(&j)
			mu.Lock()
			jobs = append(jobs, j)
			mu.Unlock()
			json.NewEncoder(c).Encode(tools.Done{Exit: exit})
			c.Close()
		}
	}()
	return tools.Client{Socket: sock}, &jobs
}

// D15 (n.ops), PL-06: with a mechanic configured, an approved change runs it once, headless,
// as the tools user with the network, on its own branch that it pushes; a restart while
// it runs never runs it again.
func TestMechanicRunsOnceOnBranch(t *testing.T) {
	k := newBrief(t)
	runner, jobs := fakeRunner(t, 0)
	k.b.Runner = runner
	k.b.Secrets.Set(ops.GitHubTokenSecret, "gh-token-123")
	k.s.SetSetting(bctx, "mechanic", `claude -p "$PLEBIAN_TASK"`)
	k.b.Propose().Run(bctx, json.RawMessage(`{"lane":"breakage","text":"fetch fails on gzip pages"}`))
	k.decide("c1", "approved")
	k.b.Step(bctx)
	deadline := time.Now().Add(5 * time.Second)
	for {
		var st string
		k.s.DB.QueryRow(`SELECT state FROM brief WHERE id='c1'`).Scan(&st)
		if st == "building" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("c1 is %q", st)
		}
		time.Sleep(20 * time.Millisecond)
	}
	j := (*jobs)[0]
	if !j.Network || !j.Write || j.Env["PLEBIAN_TASK"] != "fetch fails on gzip pages" || j.Env[ops.GitHubTokenSecret] != "gh-token-123" ||
		!strings.Contains(j.Command, "git checkout -b plebian/brief-c1") || !strings.Contains(j.Command, `claude -p "$PLEBIAN_TASK"`) ||
		!strings.Contains(j.Command, "git push -q origin plebian/brief-c1") || strings.Contains(j.Command, "gh-token-123") {
		t.Fatalf("mechanic job %+v", j)
	}
	// A restart with an item mid-run: it is never run again on its own.
	k.s.DB.Exec(`UPDATE brief SET state='running' WHERE id='c1'`)
	b2 := *k.b
	go b2.Run(ctxTimeout(t, 300*time.Millisecond))
	time.Sleep(400 * time.Millisecond)
	if len(*jobs) != 1 {
		t.Fatalf("the mechanic ran %d times", len(*jobs))
	}
}

func ctxTimeout(t *testing.T, d time.Duration) context.Context {
	c, cancel := context.WithTimeout(bctx, d)
	t.Cleanup(cancel)
	return c
}

// PL-06: a pushed branch is followed through CI; once its server workflow passes, the
// run's release artifact for this box is the candidate, replayed, and ready to deploy.
// Another workflow's run on the branch (D33) and the other architecture's artifact (D34)
// are not the candidate.
func TestBranchThroughCIToCandidate(t *testing.T) {
	k := newBrief(t)
	k.b.Secrets.Set(ops.GitHubTokenSecret, "gh-token-123")
	k.b.Propose().Run(bctx, json.RawMessage(`{"lane":"breakage","text":"fetch fails on gzip pages"}`))
	k.decide("c1", "approved")
	k.s.DB.Exec(`UPDATE brief SET state='building', branch='plebian/brief-c1' WHERE id='c1'`)
	tgz := "plebian-linux-" + runtime.GOARCH + ".tar.gz"
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	f, _ := zw.Create(tgz)
	f.Write([]byte("release bytes"))
	f, _ = zw.Create(tgz + ".sha256")
	f.Write([]byte("sum  " + tgz + "\n"))
	zw.Close()
	other := map[string]string{"amd64": "arm64", "arm64": "amd64"}[runtime.GOARCH]
	var ob bytes.Buffer
	ow := zip.NewWriter(&ob)
	f, _ = ow.Create(tgz)
	f.Write([]byte(other + " release bytes"))
	f, _ = ow.Create(tgz + ".sha256")
	f.Write([]byte("sum  " + tgz + "\n"))
	ow.Close()
	status := "in_progress"
	k.gh.HandleFunc("GET /repos/owner/plebian/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("branch") != "plebian/brief-c1" {
			t.Errorf("runs for %q", r.URL.Query().Get("branch"))
		}
		json.NewEncoder(w).Encode(map[string]any{"workflow_runs": []map[string]any{
			{"id": 9, "path": ".github/workflows/app.yml", "status": "completed", "conclusion": "failure"},
			{"id": 7, "path": ".github/workflows/server.yml", "status": status, "conclusion": "success", "head_sha": "abcdef0123456789", "html_url": "u"}}})
	})
	k.gh.HandleFunc("GET /repos/owner/plebian/actions/runs/7/artifacts", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"artifacts": []map[string]any{
			{"name": "build-" + other, "archive_download_url": "http://" + r.Host + "/other", "expired": false},
			{"name": "build-" + runtime.GOARCH, "archive_download_url": "http://" + r.Host + "/zip", "expired": false}}})
	})
	k.gh.HandleFunc("GET /zip", func(w http.ResponseWriter, r *http.Request) { io.Copy(w, bytes.NewReader(zb.Bytes())) })
	k.gh.HandleFunc("GET /other", func(w http.ResponseWriter, r *http.Request) { io.Copy(w, bytes.NewReader(ob.Bytes())) })
	k.b.Step(bctx)
	if w := k.week(); len(w) != 1 || !strings.Contains(w["c1"].Replay, "CI is building abcdef0") {
		t.Fatalf("while CI runs: %+v", w)
	}
	status = "completed"
	k.b.Step(bctx)
	w := k.week()
	if w["u1"].State != "ready" || w["u1"].Replay != "replayed 12 pages and requests identical" || w["u1"].Lane != "breakage" || !strings.Contains(w["u1"].Text, "abcdef0") {
		t.Fatalf("after CI: %+v", w)
	}
	var cand string
	k.s.DB.QueryRow(`SELECT candidate FROM brief WHERE id='u1'`).Scan(&cand)
	if b, err := os.ReadFile(cand); err != nil || string(b) != "release bytes" {
		t.Fatalf("candidate %s: %q %v", cand, b, err)
	}
}

// D13 (n.ops), PL-06: a candidate whose replayed pages differ from what the owner lived
// does not deploy; the difference waits in the brief, and only the owner's approval of
// exactly that difference lets the deploy go. A new difference blocks it again.
func TestDifferenceNeedsApproval(t *testing.T) {
	k := newBrief(t)
	var deployed []string
	deploy := func(dir, commit string, same int) error { deployed = append(deployed, commit); return nil }
	k.differ = []string{"2026-11-20", "2026-11-21"}
	if err := k.b.Deploy(bctx, "", "/var/tmp/cand.tar.gz", deploy); err != nil {
		t.Fatal(err)
	}
	if len(deployed) != 0 {
		t.Fatal("a candidate whose pages differ deployed without the owner's approval")
	}
	w := k.week()
	if w["d1"].State != "proposed" || !strings.Contains(w["d1"].Replay, "2026-11-20 2026-11-21") {
		t.Fatalf("the difference in the brief: %+v", w)
	}
	if err := k.b.Deploy(bctx, "d1", "", deploy); err == nil || len(deployed) != 0 {
		t.Fatalf("the difference item itself deployed: %v", err)
	}
	k.decide("d1", "approved")
	k.b.Step(bctx)
	w = k.week()
	if w["u1"].State != "ready" {
		t.Fatalf("after approving the difference: %+v", w)
	}
	k.differ = []string{"2026-11-20", "2026-11-21", "2026-11-22"}
	k.b.Deploy(bctx, "u1", "", deploy)
	if len(deployed) != 0 || k.week()["d2"].State != "proposed" {
		t.Fatalf("a difference the owner did not approve: deployed %v, brief %+v", deployed, k.week())
	}
	k.differ = []string{"2026-11-20", "2026-11-21"}
	k.b.Deploy(bctx, "u1", "", deploy)
	if len(deployed) != 1 || k.week()["u1"].State != "deployed" {
		t.Fatalf("the approved difference: deployed %v, u1 %+v", deployed, k.week()["u1"])
	}
	k.differ = nil
	k.b.Deploy(bctx, "", "/var/tmp/other.tar.gz", deploy)
	if len(deployed) != 2 || k.replays != 4 {
		t.Fatalf("an identical replay: deployed %v after %d replays", deployed, k.replays)
	}
}

// TP-07: the standing lane ranks steps by record; once a step of a tool has standing,
// that tool's other steps are offered only when their record reaches the owner's line.
func TestStandingOffersByRecord(t *testing.T) {
	k := newBrief(t)
	tau := map[string]float64{"mail_send dana@example.com": 0.7, "mail_send lee@example.com": 0.5, "mail_send kim@example.com": 0.8, "text_send c1": 0.6}
	k.b.Trust = func(_ context.Context, step string) float64 { return tau[step] }
	for st := range tau {
		k.s.DB.Exec(`INSERT INTO standing(step, drafts, as_drafted) VALUES(?, 2, 1)`, st)
	}
	order := func() []string {
		v, _ := k.b.Week(bctx)
		var ids []string
		for _, it := range v.(map[string]any)["brief"].([]ops.Item) {
			if it.Lane == "standing" && it.State == "offered" {
				ids = append(ids, it.ID)
			}
		}
		return ids
	}
	if got := strings.Join(order(), ","); got != "mail_send kim@example.com,mail_send dana@example.com,text_send c1,mail_send lee@example.com" {
		t.Fatalf("ranked: %s", got)
	}
	k.s.DB.Exec(`UPDATE standing SET has_standing=1, granted_tau=0.7 WHERE step='mail_send dana@example.com'`)
	if got := strings.Join(order(), ","); got != "mail_send kim@example.com,text_send c1" {
		t.Fatalf("after a grant at 0.7: %s", got)
	}
}

// ciPasses answers the fake GitHub for item c<n>'s branch: its server workflow run
// completed with the given conclusion, and on success its build artifact.
func (k *briefKit) ciPasses(item, conclusion string) {
	k.s.DB.Exec(`UPDATE brief SET state='building', branch=? WHERE id=?`, ops.Branch(item), item)
	k.mu.Lock()
	first := k.ciConclusion == ""
	k.ciConclusion = conclusion
	k.mu.Unlock()
	if !first {
		return
	}
	tgz := "plebian-linux-" + runtime.GOARCH + ".tar.gz"
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	f, _ := zw.Create(tgz)
	f.Write([]byte("release bytes"))
	f, _ = zw.Create(tgz + ".sha256")
	f.Write([]byte("sum  " + tgz + "\n"))
	zw.Close()
	k.gh.HandleFunc("GET /repos/owner/plebian/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		k.mu.Lock()
		c := k.ciConclusion
		k.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"workflow_runs": []map[string]any{
			{"id": 7, "path": ".github/workflows/server.yml", "status": "completed", "conclusion": c, "head_sha": "abcdef0123456789", "html_url": "https://github.com/owner/plebian/actions/runs/7"}}})
	})
	k.gh.HandleFunc("GET /repos/owner/plebian/actions/runs/7/artifacts", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"artifacts": []map[string]any{
			{"name": "build-" + runtime.GOARCH, "archive_download_url": "http://" + r.Host + "/zip", "expired": false}}})
	})
	k.gh.HandleFunc("GET /zip", func(w http.ResponseWriter, r *http.Request) { io.Copy(w, bytes.NewReader(zb.Bytes())) })
}

func (k *briefKit) toldAbout(id string) []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	var out []string
	for _, s := range k.told {
		if strings.HasPrefix(s, "brief item "+id+": ") {
			out = append(out, s)
		}
	}
	return out
}

// D20 (n.ops), AG-07, G080: the owner learns, once, as a message the agent starts, when
// the pipeline reaches what the owner acts on: a candidate ready to deploy, a difference
// waiting on approval. What the owner just did in Settings is not told back.
func TestOwnerToldWhatWaits(t *testing.T) {
	k := newBrief(t)
	k.b.Secrets.Set(ops.GitHubTokenSecret, "gh-token-123")
	k.b.Propose().Run(bctx, json.RawMessage(`{"lane":"breakage","text":"fetch fails on gzip pages"}`))
	k.decide("c1", "approved")
	k.ciPasses("c1", "success") // its mechanic has pushed the branch
	k.b.Step(bctx)
	k.b.Step(bctx)
	if got := k.toldAbout("u1"); len(got) != 1 || !strings.Contains(got[0], "ready to deploy") || !strings.Contains(got[0], "Deploy abcdef0: fetch fails on gzip pages") {
		t.Fatalf("a candidate ready to deploy, told: %q (all: %q)", got, k.told)
	}
	// Another change whose candidate's pages differ.
	k.differ = []string{"2026-11-20"}
	k.b.Propose().Run(bctx, json.RawMessage(`{"lane":"security","text":"update x/net"}`))
	k.decide("c2", "approved")
	k.ciPasses("c2", "success")
	k.b.Step(bctx)
	k.b.Step(bctx)
	if got := k.toldAbout("d1"); len(got) != 1 || !strings.Contains(got[0], "waits on the owner's approval") || !strings.Contains(got[0], "these differ: 2026-11-20") {
		t.Fatalf("a difference waiting, told: %q (all: %q)", got, k.told)
	}
	// The owner approves the difference: the ready item it makes is theirs already.
	k.decide("d1", "approved")
	k.b.Step(bctx)
	if w := k.week(); w["u2"].State != "ready" || len(k.toldAbout("u2")) != 0 {
		t.Fatalf("after the owner's own approval: u2 %+v, told %q", w["u2"], k.toldAbout("u2"))
	}
}

// D21 (n.ops), AG-07, G080: an approved change that fails, in the mechanic or in CI, is
// told to the owner once, with why.
func TestOwnerToldWhatFailed(t *testing.T) {
	k := newBrief(t)
	runner, _ := fakeRunnerOut(t, 1, "", "error: the mechanic's own key is missing")
	k.b.Runner = runner
	k.b.Secrets.Set(ops.GitHubTokenSecret, "gh-token-123")
	k.s.SetSetting(bctx, "mechanic", `claude -p "$PLEBIAN_TASK"`)
	k.b.Propose().Run(bctx, json.RawMessage(`{"lane":"breakage","text":"fetch fails on gzip pages"}`))
	k.decide("c1", "approved")
	k.b.Step(bctx)
	if !until(func() bool { return len(k.toldAbout("c1")) > 0 }) {
		t.Fatalf("the mechanic failed and the owner was told nothing: %q", k.told)
	}
	k.b.Step(bctx)
	if got := k.toldAbout("c1"); len(got) != 1 || !strings.Contains(got[0], "the mechanic failed") || !strings.Contains(got[0], "the mechanic's own key is missing") {
		t.Fatalf("told: %q", got)
	}
	k.s.SetSetting(bctx, "mechanic", "")
	k.b.Propose().Run(bctx, json.RawMessage(`{"lane":"security","text":"update x/net"}`))
	k.decide("c2", "approved")
	k.ciPasses("c2", "failure")
	k.b.Step(bctx)
	k.b.Step(bctx)
	if got := k.toldAbout("c2"); len(got) != 1 || !strings.Contains(got[0], "CI ended failure on plebian/brief-c2") || !strings.Contains(got[0], "actions/runs/7") {
		t.Fatalf("CI failed on the branch, told: %q (all: %q)", got, k.told)
	}
}

// PL-06: a mechanic that works in a remote session prints its link; the change keeps it
// as its hands-on link, the owner is told it, and nothing is pushed from the box (the
// session pushes the branch itself).
func TestMechanicSessionLink(t *testing.T) {
	k := newBrief(t)
	runner, jobs := fakeRunnerOut(t, 0, "Created cloud session.\nView: https://claude.ai/code/session_01ABC?from=cli\n", "")
	k.b.Runner = runner
	k.b.Secrets.Set(ops.GitHubTokenSecret, "gh-token-123")
	k.s.SetSetting(bctx, "mechanic", `claude --cloud "$PLEBIAN_TASK Push branch $PLEBIAN_BRANCH."`)
	k.b.Propose().Run(bctx, json.RawMessage(`{"lane":"ideas","text":"a morning look"}`))
	k.decide("c1", "approved")
	k.b.Step(bctx)
	if !until(func() bool { return len(k.toldAbout("c1")) > 0 }) {
		t.Fatalf("no word of the mechanic's session: %q", k.told)
	}
	if w := k.week(); w["c1"].Link != "https://claude.ai/code/session_01ABC?from=cli" {
		t.Fatalf("c1's hands-on link: %+v", w["c1"])
	}
	if got := k.toldAbout("c1"); len(got) != 1 || !strings.Contains(got[0], "https://claude.ai/code/session_01ABC?from=cli") {
		t.Fatalf("told: %q", got)
	}
	if c := (*jobs)[0].Command; !strings.Contains(c, `[ "$(git rev-parse HEAD)" = "$base" ] || git push`) {
		t.Fatalf("the branch is pushed from the box whatever the mechanic did:\n%s", c)
	}
}

func until(f func() bool) bool {
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if f() {
			return true
		}
	}
	return f()
}

// fakeRunnerOut answers runner jobs with an exit code and output, keeping each job.
func fakeRunnerOut(t *testing.T, exit int, stdout, stderr string) (tools.Client, *[]tools.Job) {
	sock := filepath.Join(t.TempDir(), "r.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var jobs []tools.Job
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			var j tools.Job
			json.NewDecoder(c).Decode(&j)
			jobs = append(jobs, j)
			json.NewEncoder(c).Encode(tools.Done{Exit: exit, Stdout: []byte(stdout), Stderr: []byte(stderr)})
			c.Close()
		}
	}()
	return tools.Client{Socket: sock}, &jobs
}

// D24, D25 (n.ops), AG-08: a switch of the main model goes through the brief as a program
// update does: the owner's exchanges since the last deploy are replayed on the model, the
// item is ready only when each took the step lived (else the difference waits on the
// owner's approval), and deploying it makes the model the main one. A model named
// directly, with no replay behind it, does not deploy.
func TestModelSwitchReplayedFirst(t *testing.T) {
	k := newBrief(t)
	k.b.Models = func(context.Context) []string { return []string{"p1 m1", "p1 m2"} }
	type call struct{ provider, model string }
	var replayed, switched []call
	var mu sync.Mutex
	differ := []string(nil)
	k.b.ReplayModel = func(_ context.Context, since time.Time, provider, model string) (int, []string, error) {
		mu.Lock()
		defer mu.Unlock()
		replayed = append(replayed, call{provider, model})
		return 4 - len(differ), differ, nil
	}
	// The switch is main.go's own, api.ModelSwitcher, Settings → Model's call (n.api): main is
	// replaced in place, the fallback kept, and the loop woken.
	k.s.SetSetting(bctx, "providers", `{"p1":{"provider":{"id":"p1","format":"anthropic"},"models":[{"id":"m1","context":200000},{"id":"m2","context":200000}]}}`)
	k.s.SetSetting(bctx, "routes", `[{"provider":{"id":"p1"},"model":{"id":"m1"}},{"provider":{"id":"p2"},"model":{"id":"f"}}]`)
	woken := 0
	sw := api.ModelSwitcher(k.s, func() { woken++ })
	k.b.SwitchModel = func(ctx context.Context, provider, model string) error {
		switched = append(switched, call{provider, model})
		return sw(ctx, provider, model)
	}
	routes := func() string {
		var rs []models.Route
		json.Unmarshal([]byte(k.s.Setting(bctx, "routes")), &rs)
		var out []string
		for _, r := range rs {
			out = append(out, r.Provider.ID+" "+r.Model.ID)
		}
		return strings.Join(out, ", ")
	}
	program := func(dir, commit string, same int) error {
		t.Fatalf("a model switch deployed a program %s", commit)
		return nil
	}
	p := k.b.Propose()
	if r, _ := p.Run(bctx, json.RawMessage(`{"lane":"ideas","text":"m3 is out","model":"p1 m3"}`)); r.Exit == 0 {
		t.Fatal("propose took a model the owner's providers do not list")
	}
	if r, _ := p.Run(bctx, json.RawMessage(`{"lane":"ideas","text":"m2 answers in half the time","model":"p1 m2"}`)); r.Exit != 0 {
		t.Fatalf("propose: %s", r.Reading)
	}
	k.decide("c1", "approved")
	k.b.Step(bctx)
	if !until(func() bool { return k.week()["u1"].State == "ready" }) {
		t.Fatalf("after the replay: %+v", k.week())
	}
	if w := k.week()["u1"]; len(replayed) != 1 || replayed[0] != (call{"p1", "m2"}) || w.Replay != "replayed 4 exchanges, each the step lived" || !strings.HasPrefix(w.Text, "Switch main to m2: ") {
		t.Fatalf("replayed %v; u1 %+v", replayed, w)
	}
	if len(k.issues) != 0 || len(k.toldAbout("u1")) != 1 {
		t.Fatalf("issues %v; told %q", k.issues, k.told)
	}
	if err := k.b.Deploy(bctx, "", "model:p1 m2", program); err == nil || len(switched) != 0 {
		t.Fatalf("a model named directly deployed: %v, switched %v", err, switched)
	}
	if err := k.b.Deploy(bctx, "u1", "", program); err != nil || len(switched) != 1 || switched[0] != (call{"p1", "m2"}) || k.week()["u1"].State != "deployed" {
		t.Fatalf("deploying u1: %v, switched %v, %+v", err, switched, k.week()["u1"])
	}
	if got := routes(); got != "p1 m2, p2 f" || woken != 1 {
		t.Fatalf("after switching main to m2 the routes are %q, want main m2 and the fallback kept; the loop woken %d times", got, woken)
	}
	// A model whose steps differ waits on the owner's approval of exactly that.
	mu.Lock()
	differ = []string{"turn 5: lived reply, the candidate search culvert"}
	mu.Unlock()
	p.Run(bctx, json.RawMessage(`{"lane":"ideas","text":"back to m1","model":"p1 m1"}`))
	k.decide("c2", "approved")
	k.b.Step(bctx)
	if !until(func() bool { return k.week()["d1"].State == "proposed" }) {
		t.Fatalf("after a replay that differs: %+v", k.week())
	}
	if err := k.b.Deploy(bctx, "d1", "", program); err == nil || len(switched) != 1 {
		t.Fatalf("the difference itself deployed: %v", err)
	}
	k.decide("d1", "approved")
	k.b.Step(bctx)
	if w := k.week()["u2"]; w.State != "ready" || !strings.Contains(w.Replay, "turn 5: lived reply, the candidate search culvert") {
		t.Fatalf("after approving the difference: %+v", w)
	}
	if err := k.b.Deploy(bctx, "u2", "", program); err != nil || len(switched) != 2 || switched[1] != (call{"p1", "m1"}) {
		t.Fatalf("deploying u2: %v, switched %v", err, switched)
	}
	if got := routes(); got != "p1 m1, p2 f" {
		t.Fatalf("after switching main back to m1 the routes are %q", got)
	}
}
