package ops

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"plebian/server/clock"
	"plebian/server/config"
	"plebian/server/loop"
	"plebian/server/models"
	"plebian/server/store"
	"plebian/server/tools"
)

// This week (PL-06, AG-08): a sweep → the brief → the owner approves item by item → the
// mechanic builds on a branch (or the item becomes an issue) → CI → replay since the last
// deploy → one signed deploy with rollback. The brief's items live in the store's brief
// table; the owner's word on each is a signed decision event (n.api), which this reads.
//
// Item ids name what the owner decides: c<n> a change the sweep proposed (approve sends
// it on), d<n> a candidate whose replay differs from what the owner lived (approve
// accepts that difference), u<n> a candidate ready to deploy (deploy), and a standing
// step's own name (grant).

// SweepEvery is the sweep's cadence: weekly (PL-06).
const SweepEvery = 7 * 24 * time.Hour

// GitHubTokenSecret names the Updates card's token in the secrets file.
const GitHubTokenSecret = "github_token"

// ProposeTool is the sweep's step: the call its findings are written with. Its clock is
// the sweep's (the loop's clock leaves it, Loop.OwnClock).
const ProposeTool = "propose"

// modelPrefix marks a brief item whose candidate is a model ("model:<provider> <model>")
// rather than a program: it is replayed on the owner's exchanges, and deployed by making
// it the main model.
const modelPrefix = "model:"

// modelOf splits a model candidate into its provider and model id.
func modelOf(candidate string) (provider, model string, ok bool) {
	rest, ok := strings.CutPrefix(candidate, modelPrefix)
	if !ok {
		return "", "", false
	}
	return strings.Cut(rest, " ")
}

// Brief runs This week.
type Brief struct {
	S       *store.Store
	Root    Root
	Clock   clock.Clock
	Secrets *config.Secrets
	Runner  tools.Client
	HTTP    *http.Client
	// Repo is the repository the release was built in (its releases, issues and the
	// mechanic's branches); API is GitHub's REST endpoint.
	Repo, API string
	// Enqueue opens a turn (the sweep is a clock turn: a word to go out on); Trust is a
	// step's record τ (n.recall); Usual the owner's usual time to answer; Models lists
	// the owner's connected providers' model ids.
	Enqueue func(ctx context.Context, kind, body string) error
	Trust   func(ctx context.Context, step string) float64
	Usual   func(ctx context.Context) time.Duration
	Models  func(ctx context.Context) []string
	// Ask is how the brief comes to the owner (AG-07): a statement the agent puts to the
	// owner in its own words, a message it starts, which arrives as a notification. The
	// brief says when the pipeline reaches what the owner acts on, as Claude Duet messages
	// its user when something is done or needs a decision: a candidate ready to deploy, a
	// difference waiting on approval, an approved change that failed or that went to an
	// issue, and the mechanic's remote session. Not what the owner just did themselves.
	Ask func(ctx context.Context, text string) error
	// ReplayModel replays every exchange since a time on a model the owner's provider
	// lists (AG-08: the instrument that gates updates, for a model switch), returning how
	// many took the step the owner lived and each that did not; SwitchModel makes a model
	// the main one, as Settings → Model does.
	ReplayModel func(ctx context.Context, since time.Time, provider, model string) (same int, differ []string, err error)
	SwitchModel func(ctx context.Context, provider, model string) error
	Log         *log.Logger

	wake chan struct{}
}

// Item is one line of the brief as the app reads it (API.md: GET /v1/week).
type Item struct {
	ID     string `json:"id"`
	Lane   string `json:"lane"`
	Text   string `json:"text"`
	Replay string `json:"replay"`
	State  string `json:"state"`
	// Link is the hands-on link for an approved change (PL-06): its issue, or the remote
	// session its mechanic printed.
	Link string `json:"link,omitempty"`
}

var lanes = map[string]bool{"breakage": true, "security": true, "ideas": true}

func (b *Brief) now() string { return b.Clock.Now().UTC().Format(time.RFC3339Nano) }

// tell comes to the owner with a statement about item id (Ask). At most once each: it is
// said where the item's state moves, and states only move forward.
func (b *Brief) tell(ctx context.Context, id, text string) {
	if b.Ask == nil {
		return
	}
	if err := b.Ask(ctx, "brief item "+id+": "+text); err != nil {
		b.logf("telling the owner about %s: %v", id, err)
	}
}

func (b *Brief) logf(f string, a ...any) {
	if b.Log != nil {
		b.Log.Printf("brief: "+f, a...)
	}
}

// Wake asks the brief to read new decisions now.
func (b *Brief) Wake() {
	if b.wake == nil {
		return
	}
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

// Propose is `propose`: the sweep writes what it found as brief items. It writes only the
// owner's brief, where every item waits on the owner's signed word (a read, as `entry`).
func (b *Brief) Propose() tools.Tool {
	return tools.Func{
		D: models.Tool{Name: ProposeTool, Description: "Add an item to this week's brief for the owner to approve or skip: what changes and why, in the breakage, security or ideas lane; a switch of the main model names the model.",
			Schema: tools.Schema([]string{"lane", "text"}, map[string][2]string{
				"lane":  {"string", "breakage, security or ideas"},
				"text":  {"string", "what would change and why, with the sources it came from"},
				"model": {"string", "for a switch of the main model only: the provider and model id as the owner's models list them"},
			})},
		C: tools.Read, R: true, // its reading is the item it recorded
		RunFunc: func(ctx context.Context, in json.RawMessage) (tools.Result, error) {
			var x struct{ Lane, Text, Model string }
			if json.Unmarshal(in, &x) != nil || !lanes[x.Lane] || strings.TrimSpace(x.Text) == "" {
				return tools.Result{Reading: []byte("propose needs a lane (breakage, security or ideas) and the text"), Exit: 2}, nil
			}
			candidate := ""
			if x.Model = strings.Join(strings.Fields(x.Model), " "); x.Model != "" {
				listed := false
				if b.Models != nil {
					for _, m := range b.Models(ctx) {
						listed = listed || m == x.Model
					}
				}
				if !listed {
					return tools.Result{Reading: []byte("the model " + x.Model + " is not among the owner's models (provider and model id, as listed)"), Exit: 2}, nil
				}
				candidate = modelPrefix + x.Model
			}
			var turn int64
			var at string // stamped at the sheet that holds this call (the loop's clock)
			b.S.DB.QueryRowContext(ctx, `SELECT id, at FROM turns ORDER BY id DESC LIMIT 1`).Scan(&turn, &at)
			id, err := b.add(ctx, "c", "change", x.Lane, strings.TrimSpace(x.Text), "", "proposed", "", turn, at)
			if err != nil {
				return tools.Result{}, err
			}
			if candidate != "" {
				b.set(ctx, id, "candidate", candidate)
			}
			return tools.Result{Reading: []byte("in this week's brief as " + id + "; it waits on the owner's word")}, nil
		},
	}
}

// add writes an item with the next id of its prefix.
func (b *Brief) add(ctx context.Context, prefix, kind, lane, text, replay, state, origin string, turn int64, at string) (string, error) {
	if at == "" {
		at = b.now()
	}
	var n int
	b.S.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM brief WHERE kind=?`, kind).Scan(&n)
	id := fmt.Sprintf("%s%d", prefix, n+1)
	_, err := b.S.DB.ExecContext(ctx, `INSERT INTO brief(id, kind, lane, text, replay, state, origin, at, turn) VALUES(?,?,?,?,?,?,?,?,?)`,
		id, kind, lane, text, replay, state, origin, at, turn)
	return id, err
}

func (b *Brief) set(ctx context.Context, id string, kv ...string) {
	for i := 0; i+1 < len(kv); i += 2 {
		b.S.DB.ExecContext(ctx, `UPDATE brief SET `+kv[i]+`=? WHERE id=?`, kv[i+1], id)
	}
}

// Week is the brief: the table's items, newest first, then the standing lane's offers
// ranked by record. The API reads the owner's decisions over each item's state.
func (b *Brief) Week(ctx context.Context) (any, error) {
	items := []Item{}
	rows, err := b.S.DB.QueryContext(ctx, `SELECT id, kind, lane, text, replay, state, issue FROM brief ORDER BY at DESC, rowid DESC`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it Item
		var kind string
		rows.Scan(&it.ID, &kind, &it.Lane, &it.Text, &it.Replay, &it.State, &it.Link)
		// The app sees an item waiting (proposed, ready) or decided; the steps an approved
		// change goes through after the owner's word show in its replay line.
		switch {
		case kind == "change" || kind == "difference":
			it.State = "proposed"
		case kind == "update" && it.State != "deployed":
			it.State = "ready"
		}
		items = append(items, it)
	}
	rows.Close()
	return map[string]any{"brief": append(items, b.offers(ctx)...)}, nil
}

// offers is the standing lane (TP-07): the admin brief ranks steps by record τ. Once the
// owner has given a step of one tool standing, that tool's other steps are offered as
// their record reaches the line the owner drew there (the lowest τ granted).
func (b *Brief) offers(ctx context.Context) []Item {
	type st struct {
		step                 string
		tau                  float64
		ran, changed, turned int
	}
	line := map[string]float64{}
	var cands []st
	rows, err := b.S.DB.QueryContext(ctx, `SELECT step, has_standing, COALESCE(granted_tau, -1), as_drafted, changed, turned_down FROM standing WHERE drafts > 0 OR has_standing <> 0`)
	if err != nil {
		return nil
	}
	for rows.Next() {
		var s st
		var has int
		var g float64
		rows.Scan(&s.step, &has, &g, &s.ran, &s.changed, &s.turned)
		tool, _, _ := strings.Cut(s.step, " ")
		if has != 0 {
			if l, ok := line[tool]; !ok || g < l {
				line[tool] = g
			}
			continue
		}
		cands = append(cands, s)
	}
	rows.Close()
	var out []st
	for _, s := range cands {
		s.tau = 0.5
		if b.Trust != nil {
			s.tau = b.Trust(ctx, s.step)
		}
		tool, _, _ := strings.Cut(s.step, " ")
		if l, ok := line[tool]; ok && s.tau < l {
			continue
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].tau > out[j].tau || out[i].tau == out[j].tau && out[i].step < out[j].step
	})
	items := make([]Item, 0, len(out))
	for _, s := range out {
		items = append(items, Item{ID: s.step, Lane: "standing", Text: s.step,
			Replay: fmt.Sprintf("record %.2f: ran as drafted %d, changed %d, turned down %d", s.tau, s.ran, s.changed, s.turned), State: "offered"})
	}
	return items
}

// Run keeps This week going: the weekly sweep, the owner's decisions, the mechanic's
// branches through CI to a replayed candidate.
func (b *Brief) Run(ctx context.Context) {
	b.wake = make(chan struct{}, 1)
	b.recover(ctx)
	for ctx.Err() == nil {
		b.Step(ctx)
		wait := time.Hour
		if b.Usual != nil && b.Usual(ctx) > 0 {
			// CI and the mechanic are looked at no more often than the owner answers.
			wait = b.Usual(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-b.wake:
		case <-b.Clock.After(b.Clock.Now().Add(wait)):
		}
	}
}

// Step does whatever is due now (tests drive it this way).
func (b *Brief) Step(ctx context.Context) {
	b.sweep(ctx)
	b.decisions(ctx)
	b.progress(ctx)
}

// recover marks a mechanic run a restart cut short; it is never re-run on its own (at
// most once for changes): its branch is still looked for in CI.
func (b *Brief) recover(ctx context.Context) {
	b.S.DB.ExecContext(ctx, `UPDATE brief SET state='building', replay=replay || ' (the mechanic was cut short by a restart; its branch is looked for in CI)' WHERE state='running'`)
	// A model replay changes nothing: one a restart cut short runs again.
	b.S.DB.ExecContext(ctx, `UPDATE brief SET state='approved' WHERE state='replaying'`)
}

// sweep opens the sweep's clock turn (PL-06): weekly by default, the first a week after a
// model is first connected; the clock can learn another cadence. The sweep's step is
// `propose`, the call its findings are written with: where it has run (on the owner's
// word, or in a sweep the owner answered) in a window by the clock's rule (loop.Window),
// the sweep opens in that window instead, once, and the week runs from there.
func (b *Brief) sweep(ctx context.Context) {
	if b.Enqueue == nil || b.S.Setting(ctx, "routes") == "" || b.S.Setting(ctx, "routes") == "[]" {
		return
	}
	last, err := time.Parse(time.RFC3339Nano, b.S.Setting(ctx, "sweep_at"))
	if err != nil {
		b.S.SetSetting(ctx, "sweep_at", b.now()) // the week starts with the model
		return
	}
	now := b.Clock.Now()
	due := now.Sub(last) >= SweepEvery
	if at, _, _, ok := loop.Window(b.sweepRuns(ctx), now, b.loc(ctx)); ok {
		due = !now.Before(at) && last.Before(at.Add(-loop.ClockWidth))
	}
	if !due {
		return
	}
	if err := b.Enqueue(ctx, "clock", b.SweepTask(ctx)); err != nil {
		b.logf("sweep: %v", err)
		return
	}
	b.S.SetSetting(ctx, "sweep_at", b.now())
}

// sweepRuns are the times the sweep's step ran as the clock counts runs, oldest first.
func (b *Brief) sweepRuns(ctx context.Context) []time.Time {
	rows, err := b.S.DB.QueryContext(ctx, `SELECT sr.at FROM step_runs sr WHERE sr.tool=? AND `+loop.AnsweredRuns+` ORDER BY sr.at`, ProposeTool)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []time.Time
	for rows.Next() {
		var at string
		rows.Scan(&at)
		if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
			out = append(out, t)
		}
	}
	return out
}

func (b *Brief) loc(ctx context.Context) *time.Location {
	if z, err := time.LoadLocation(b.S.Setting(ctx, "tz")); err == nil {
		return z
	}
	return time.UTC
}

// SweepTask is the sweep's inbound: what it covers (PL-06), with what this box runs and
// what broke since the last sweep, from the store and the program itself.
func (b *Brief) SweepTask(ctx context.Context) string {
	var w strings.Builder
	w.WriteString("This week's sweep. Search the web and write each finding into the brief with propose (lane breakage, security or ideas: what would change and why, with its sources). Cover:\n")
	w.WriteString("- the agent's own breakage: the failed steps below;\n- security notices for everything Plebian runs (listed below);\n- releases of its dependencies and of Omi's firmware and app;\n- new model releases from the owner's providers;\n- ideas from other agents (Claude Duet among them).\n")
	since := b.S.Setting(ctx, "sweep_at")
	w.WriteString("\nFailed steps since the last sweep:\n")
	rows, err := b.S.DB.QueryContext(ctx, `SELECT l.text FROM loops l JOIN turns t ON t.id = l.opened_turn WHERE l.kind='redline' AND t.at > ? ORDER BY l.id`, since)
	n := 0
	if err == nil {
		for rows.Next() {
			var t string
			rows.Scan(&t)
			if len(t) > 300 {
				t = t[:300]
			}
			fmt.Fprintf(&w, "- %s\n", t)
			n++
		}
		rows.Close()
	}
	if n == 0 {
		w.WriteString("- none\n")
	}
	w.WriteString("\nWhat Plebian runs:\n")
	for _, c := range Components() {
		fmt.Fprintf(&w, "- %s\n", c)
	}
	if b.Models != nil {
		w.WriteString("\nThe owner's models:\n")
		for _, m := range b.Models(ctx) {
			fmt.Fprintf(&w, "- %s\n", m)
		}
	}
	return w.String()
}

// Components is what this program is built from (its Go modules, at their versions) and
// what it ships beside it.
func Components() []string {
	out := []string{"Go " + strings.TrimPrefix(runtime.Version(), "go")}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Replace != nil {
				d = d.Replace
			}
			if strings.HasPrefix(d.Path, "plebian/") {
				continue
			}
			out = append(out, d.Path+" "+d.Version)
		}
	}
	return append(out, "restic (bin/restic)", "bubblewrap (bin/bwrap)", "Chromium, Node.js and Playwright MCP (the browser bundle)", "sherpa-onnx speech models")
}

// decisions acts on the owner's word given since it last looked.
func (b *Brief) decisions(ctx context.Context) {
	var seen int64
	fmt.Sscan(b.S.Setting(ctx, "brief_seen"), &seen)
	rows, err := b.S.DB.QueryContext(ctx, `SELECT id, body FROM events WHERE type='decision' AND id > ? ORDER BY id`, seen)
	if err != nil {
		return
	}
	type dec struct {
		id          int64
		item, state string
	}
	var ds []dec
	for rows.Next() {
		var d dec
		var body string
		rows.Scan(&d.id, &body)
		var v struct{ Item, State string }
		json.Unmarshal([]byte(body), &v)
		d.item, d.state = v.Item, v.State
		ds = append(ds, d)
	}
	rows.Close()
	for _, d := range ds {
		if d.state == "approved" {
			var kind, state string
			if b.S.DB.QueryRowContext(ctx, `SELECT kind, state FROM brief WHERE id=?`, d.item).Scan(&kind, &state) == nil {
				switch {
				case kind == "change" && state == "proposed":
					b.set(ctx, d.item, "state", "approved")
				case kind == "difference" && state == "proposed":
					b.acceptDifference(ctx, d.item)
				}
			}
		}
		b.S.SetSetting(ctx, "brief_seen", fmt.Sprint(d.id))
	}
}

// acceptDifference: the owner approved a candidate whose replay differs; the same
// candidate, with that difference, is ready to deploy.
func (b *Brief) acceptDifference(ctx context.Context, id string) {
	var lane, text, candidate, commit, differ, origin string
	b.S.DB.QueryRowContext(ctx, `SELECT lane, text, candidate, commit_sha, differ, origin FROM brief WHERE id=?`, id).Scan(&lane, &text, &candidate, &commit, &differ, &origin)
	b.set(ctx, id, "state", "approved")
	t, r := "Deploy "+short(commit)+": "+firstLineOf(text), "the replay differs, approved in "+id+": "+differ
	if _, m, ok := modelOf(candidate); ok {
		t, r = "Switch main to "+m+": "+firstLineOf(text), "steps differ, approved in "+id+": "+differ
	}
	u, err := b.add(ctx, "u", "update", lane, t, r, "ready", origin, 0, "")
	if err == nil {
		b.set(ctx, u, "candidate", candidate, "commit_sha", commit, "differ", differ)
	}
}

func short(c string) string {
	if len(c) > 7 {
		return c[:7]
	}
	return c
}

func firstLineOf(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return l
}

// repo is the repository's owner/name, from its URL.
func (b *Brief) repo() (string, bool) {
	u, err := url.Parse(b.Repo)
	if err != nil {
		return "", false
	}
	p := strings.Trim(strings.TrimSuffix(u.Path, ".git"), "/")
	if strings.Count(p, "/") != 1 {
		return "", false
	}
	return p, true
}

func (b *Brief) api() string {
	if b.API != "" {
		return strings.TrimRight(b.API, "/")
	}
	return "https://api.github.com"
}

func (b *Brief) github(ctx context.Context, method, path string, body any, out any) (int, error) {
	var rd io.Reader
	if body != nil {
		j, _ := json.Marshal(body)
		rd = bytes.NewReader(j)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.api()+path, rd)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Authorization", "Bearer "+b.Secrets.Get(GitHubTokenSecret))
	hc := b.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, err := store.ReadAllLimit(resp.Body, 64<<20)
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode/100 != 2 {
		return resp.StatusCode, fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw[:min(len(raw), 300)])))
	}
	if out != nil {
		return resp.StatusCode, json.Unmarshal(raw, out)
	}
	return resp.StatusCode, nil
}

// CheckUpdates checks the Updates card: the token reaches the repository.
func (b *Brief) CheckUpdates(ctx context.Context) error {
	r, ok := b.repo()
	if !ok {
		return errors.New("this build names no repository to update from")
	}
	_, err := b.github(ctx, "GET", "/repos/"+r, nil, nil)
	return err
}

// progress takes each approved change on, and follows each branch through CI.
func (b *Brief) progress(ctx context.Context) {
	type row struct{ id, lane, text, state, branch, candidate string }
	var rs []row
	rows, err := b.S.DB.QueryContext(ctx, `SELECT id, lane, text, state, branch, candidate FROM brief WHERE kind='change' AND state IN ('approved','building')`)
	if err != nil {
		return
	}
	for rows.Next() {
		var x row
		rows.Scan(&x.id, &x.lane, &x.text, &x.state, &x.branch, &x.candidate)
		rs = append(rs, x)
	}
	rows.Close()
	// A model switch needs no repository: it is replayed on the owner's exchanges.
	code := rs[:0]
	for _, x := range rs {
		if p, m, ok := modelOf(x.candidate); ok {
			if x.state == "approved" {
				b.replayModel(ctx, x.id, x.lane, x.text, p, m)
			}
			continue
		}
		code = append(code, x)
	}
	if b.Secrets.Get(GitHubTokenSecret) == "" {
		return // Settings → Updates is not set; approved changes to the program wait for it
	}
	r, ok := b.repo()
	if !ok {
		return
	}
	for _, x := range code {
		switch x.state {
		case "approved":
			if b.S.Setting(ctx, "mechanic") == "" {
				b.issue(ctx, r, x.id, x.lane, x.text)
			} else {
				b.mechanic(ctx, r, x.id, x.text)
			}
		case "building":
			b.ci(ctx, r, x.id, x.lane, x.text, x.branch)
		}
	}
}

// issue files an approved change as an issue on the repository, for the owner to hand
// to any agent (no mechanic configured).
func (b *Brief) issue(ctx context.Context, r, id, lane, text string) {
	var out struct {
		Number  int    `json:"number"`
		HTMLURL string `json:"html_url"`
	}
	title := firstLineOf(text)
	if len(title) > 120 {
		title = title[:120]
	}
	body := fmt.Sprintf("%s\n\nLane: %s. Approved in Plebian's brief (%s).", text, lane, id)
	if _, err := b.github(ctx, "POST", "/repos/"+r+"/issues", map[string]any{"title": title, "body": body}, &out); err != nil {
		b.set(ctx, id, "replay", "the issue was not filed: "+err.Error())
		b.logf("issue for %s: %v", id, err)
		return
	}
	b.set(ctx, id, "state", "issue", "issue", out.HTMLURL, "replay", fmt.Sprintf("issue #%d", out.Number))
	b.tell(ctx, id, fmt.Sprintf("the approved change %q is issue #%d on the repository, for the owner to hand to a coding agent (no mechanic is set in Settings → Updates): %s", title, out.Number, out.HTMLURL))
}

// sessionLink is the first https link a mechanic printed: a coding agent that works in a
// remote session prints where to follow it (`claude --cloud` prints its session's).
var sessionLink = regexp.MustCompile(`https://[^\s"'<>]+`)

// Branch is the mechanic's branch for an approved item.
func Branch(id string) string { return "plebian/brief-" + id }

// mechanic runs the owner's coding agent headless on a branch of the repository, as the
// tools user in the sandbox with the network (its writes stay in the outside folder),
// the item's text in PLEBIAN_TASK; the branch is pushed for CI to build. It runs once.
func (b *Brief) mechanic(ctx context.Context, r, id, text string) {
	branch := Branch(id)
	var wasBranch, wasReplay string
	b.S.DB.QueryRowContext(ctx, `SELECT COALESCE(branch,''), COALESCE(replay,'') FROM brief WHERE id=?`, id).Scan(&wasBranch, &wasReplay)
	b.set(ctx, id, "state", "running", "branch", branch, "replay", "the mechanic is working on "+branch)
	go func() {
		dir := "outside/mechanic/" + id
		// A mechanic working here leaves commits or changes in the clone, and the branch is
		// pushed; one working in a remote session (the session pushes $PLEBIAN_BRANCH
		// itself) leaves the clone as it was, and nothing is pushed from here.
		cmd := strings.Join([]string{
			"set -e",
			"rm -rf " + dir,
			"git clone --depth 50 \"https://x-access-token:${" + GitHubTokenSecret + "}@github.com/" + r + ".git\" " + dir,
			"cd " + dir,
			"git checkout -b " + branch,
			"base=$(git rev-parse HEAD)",
			"(" + b.S.Setting(context.WithoutCancel(ctx), "mechanic") + ")",
			"git add -A",
			"git diff --cached --quiet || git -c user.name=plebian -c user.email=plebian@localhost commit -q -m \"$PLEBIAN_TITLE\"",
			"[ \"$(git rev-parse HEAD)\" = \"$base\" ] || git push -q origin " + branch,
		}, "\n")
		title := firstLineOf(text)
		job := tools.Job{Command: cmd, Write: true, Network: true, Timeout: SweepEvery, // a run past the next sweep is stale
			Env: map[string]string{GitHubTokenSecret: b.Secrets.Get(GitHubTokenSecret), "PLEBIAN_TASK": text, "PLEBIAN_TITLE": title, "PLEBIAN_BRANCH": branch}}
		d, err := b.Runner.Do(context.WithoutCancel(ctx), job)
		bctx := context.WithoutCancel(ctx)
		if errors.Is(err, tools.ErrBrowserOpen) {
			// The browser held the loopback gate (G016): nothing ran, and the item stays
			// approved for a later pass, as it was.
			b.set(bctx, id, "state", "approved", "branch", wasBranch, "replay", wasReplay)
			return
		}
		// shortcut: the session's link is read once the mechanic's command exits (a remote
		// session's command exits as the session starts); a local session that keeps the
		// command running shows its link only after. Upgrade: stream the runner's output.
		link := sessionLink.Find(tools.Scrub(d.Stdout, b.Secrets.Values()))
		if link != nil {
			b.set(bctx, id, "issue", string(link))
		}
		if err != nil || d.Exit != 0 {
			why := d.Error
			if err != nil {
				why = err.Error()
			}
			out := tools.Scrub(append(d.Stderr, why...), b.Secrets.Values())
			if len(out) > 300 {
				out = out[len(out)-300:]
			}
			b.set(bctx, id, "state", "failed", "replay", "the mechanic failed: "+strings.TrimSpace(string(out)))
			b.tell(bctx, id, fmt.Sprintf("the mechanic failed on the approved change %q: %s", title, strings.TrimSpace(string(out))))
			return
		}
		b.set(bctx, id, "state", "building", "replay", "waiting for CI on "+branch)
		if link != nil {
			b.tell(bctx, id, fmt.Sprintf("the mechanic is working on the approved change %q in its remote session, where the owner can follow it and work hands-on: %s; its branch %s goes through CI when the session pushes it", title, link, branch))
		}
		b.Wake()
	}()
}

// ci follows a pushed branch: once the server workflow passes, its release artifact for
// this box is the candidate, replayed against every page and request since the last deploy.
func (b *Brief) ci(ctx context.Context, r, id, lane, text, branch string) {
	var runs struct {
		Runs []struct {
			ID         int64  `json:"id"`
			Path       string `json:"path"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			HeadSHA    string `json:"head_sha"`
			HTMLURL    string `json:"html_url"`
		} `json:"workflow_runs"`
	}
	if _, err := b.github(ctx, "GET", "/repos/"+r+"/actions/runs?branch="+url.QueryEscape(branch)+"&event=push", nil, &runs); err != nil {
		b.logf("ci for %s: %v", id, err)
		return
	}
	for _, run := range runs.Runs {
		if !strings.HasSuffix(run.Path, "workflows/server.yml") {
			continue
		}
		if run.Status != "completed" {
			b.set(ctx, id, "replay", "CI is building "+short(run.HeadSHA))
			return
		}
		if run.Conclusion != "success" {
			b.set(ctx, id, "state", "failed", "replay", "CI "+run.Conclusion+": "+run.HTMLURL)
			b.tell(ctx, id, fmt.Sprintf("CI ended %s on %s, the mechanic's branch for the approved change %q: %s", run.Conclusion, branch, firstLineOf(text), run.HTMLURL))
			return
		}
		cand, err := b.artifact(ctx, r, id, run.ID)
		if err != nil {
			b.set(ctx, id, "replay", "the candidate was not fetched: "+err.Error())
			return
		}
		b.set(ctx, id, "state", "built", "replay", "CI passed: "+short(run.HeadSHA))
		b.Candidate(ctx, cand, lane, firstLineOf(text), id)
		return
	}
}

// artifact downloads the run's release artifact for this box's architecture and leaves
// the tarball and its .sha256 under run/candidates/<id>.
func (b *Brief) artifact(ctx context.Context, r, id string, run int64) (string, error) {
	var arts struct {
		Artifacts []struct {
			Name    string `json:"name"`
			URL     string `json:"archive_download_url"`
			Expired bool   `json:"expired"`
		} `json:"artifacts"`
	}
	if _, err := b.github(ctx, "GET", fmt.Sprintf("/repos/%s/actions/runs/%d/artifacts", r, run), nil, &arts); err != nil {
		return "", err
	}
	want := "build-" + runtime.GOARCH
	for _, a := range arts.Artifacts {
		if a.Name != want || a.Expired {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, "GET", a.URL, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("Authorization", "Bearer "+b.Secrets.Get(GitHubTokenSecret))
		hc := b.HTTP
		if hc == nil {
			hc = http.DefaultClient
		}
		resp, err := hc.Do(req)
		if err != nil {
			return "", err
		}
		zb, err := store.ReadAllLimit(resp.Body, 1<<30)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 {
			return "", fmt.Errorf("artifact %s: %d %v", want, resp.StatusCode, err)
		}
		zr, err := zip.NewReader(bytes.NewReader(zb), int64(len(zb)))
		if err != nil {
			return "", err
		}
		dir := b.Root.P("run", "candidates", id)
		os.RemoveAll(dir)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		tgz := "plebian-linux-" + runtime.GOARCH + ".tar.gz"
		for _, f := range zr.File {
			if f.Name != tgz && f.Name != tgz+".sha256" {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			b2, err := store.ReadAllLimit(rc, 1<<30)
			rc.Close()
			if err != nil {
				return "", err
			}
			if err := os.WriteFile(filepath.Join(dir, f.Name), b2, 0o600); err != nil {
				return "", err
			}
		}
		p := filepath.Join(dir, tgz)
		if _, err := os.Stat(p + ".sha256"); err != nil {
			return "", fmt.Errorf("artifact %s holds no %s with its .sha256", want, tgz)
		}
		return p, nil
	}
	return "", fmt.Errorf("the run has no artifact %s", want)
}

// Replayer replays every page and request since the last deploy under a candidate: its
// directory, its commit, how many pages and requests matched and those that differ
// (Prepare).
type Replayer func(ctx context.Context, candidate string) (dir, commit string, same int, differ []string, err error)

// Replay is the replay a candidate goes through (Prepare on this root, since the last
// deploy); tests stand in for it.
var Replay Replayer

// Candidate replays a candidate and puts it in the brief: ready to deploy when every
// page and request matches, else waiting on the owner's approval with the difference shown.
func (b *Brief) Candidate(ctx context.Context, candidate, lane, what, origin string) (string, error) {
	_, commit, same, differ, err := b.replay(ctx, candidate)
	if err != nil {
		if origin != "" {
			b.set(ctx, origin, "replay", "replay failed: "+err.Error())
			b.tell(ctx, origin, fmt.Sprintf("the candidate built for the approved change %q could not be replayed: %v", what, err))
		}
		return "", err
	}
	return b.record(ctx, candidate, commit, same, differ, lane, what, origin)
}

// record puts a replayed candidate in the brief.
func (b *Brief) record(ctx context.Context, candidate, commit string, same int, differ []string, lane, what, origin string) (string, error) {
	if lane == "" {
		lane = "breakage"
	}
	if len(differ) == 0 {
		text, replay := "Deploy "+short(commit)+": "+what, fmt.Sprintf("replayed %d pages and requests identical", same)
		id, err := b.add(ctx, "u", "update", lane, text, replay, "ready", origin, 0, "")
		if err == nil {
			b.set(ctx, id, "candidate", candidate, "commit_sha", commit)
			b.tell(ctx, id, fmt.Sprintf("ready to deploy in Settings → Proposals: %s (%s)", text, replay))
		}
		return id, err
	}
	d := strings.Join(differ, " ")
	text, replay := "Replay differs under "+short(commit)+": "+what, fmt.Sprintf("replayed %d pages and requests identical; these differ: %s", same, d)
	id, err := b.add(ctx, "d", "difference", lane, text, replay, "proposed", origin, 0, "")
	if err == nil {
		b.set(ctx, id, "candidate", candidate, "commit_sha", commit, "differ", d)
		b.tell(ctx, id, fmt.Sprintf("waits on the owner's approval in Settings → Proposals: %s (%s); approved, exactly that difference is ready to deploy", text, replay))
	}
	return id, err
}

// replayModel replays the owner's exchanges since the last deploy on the model an approved
// change names (AG-08), then puts the model in the brief as a program candidate is put:
// ready to deploy when every exchange took the step the owner lived, else the difference
// waits on the owner's approval. The replay calls the model once per exchange, so it runs
// beside the brief's other work; a restart that cuts it short runs it again.
func (b *Brief) replayModel(ctx context.Context, id, lane, text, provider, model string) {
	if b.ReplayModel == nil {
		return
	}
	b.set(ctx, id, "state", "replaying", "replay", "replaying the exchanges since the last deploy on "+model)
	go func() {
		bctx := context.WithoutCancel(ctx)
		same, differ, err := b.ReplayModel(bctx, LastDeployed(b.Root), provider, model)
		if err != nil {
			b.set(bctx, id, "state", "failed", "replay", "replay failed: "+err.Error())
			b.tell(bctx, id, fmt.Sprintf("the owner's exchanges could not be replayed on %s for the approved change %q: %v", model, firstLineOf(text), err))
			return
		}
		b.set(bctx, id, "state", "built", "replay", fmt.Sprintf("replayed %d exchanges on %s", same+len(differ), model))
		candidate := modelPrefix + provider + " " + model
		if len(differ) == 0 {
			t, r := "Switch main to "+model+": "+firstLineOf(text), fmt.Sprintf("replayed %d exchanges, each the step lived", same)
			if u, err := b.add(bctx, "u", "update", lane, t, r, "ready", id, 0, ""); err == nil {
				b.set(bctx, u, "candidate", candidate, "commit_sha", model)
				b.tell(bctx, u, fmt.Sprintf("ready to deploy in Settings → Proposals: %s (%s)", t, r))
			}
			return
		}
		d := strings.Join(differ, "; ")
		t, r := "Steps differ under "+model+": "+firstLineOf(text), fmt.Sprintf("replayed %d exchanges, %d the step lived; these differ: %s", same+len(differ), same, d)
		if dd, err := b.add(bctx, "d", "difference", lane, t, r, "proposed", id, 0, ""); err == nil {
			b.set(bctx, dd, "candidate", candidate, "commit_sha", model, "differ", d)
			b.tell(bctx, dd, fmt.Sprintf("waits on the owner's approval in Settings → Proposals: %s (%s); approved, exactly that difference is ready to deploy", t, r))
		}
	}()
}

func (b *Brief) replay(ctx context.Context, candidate string) (string, string, int, []string, error) {
	if Replay != nil {
		return Replay(ctx, candidate)
	}
	return Prepare(ctx, b.Root, b.S, candidate, b.since(ctx))
}

// since is the first day replayed: the day of the last deploy, else of the first event.
func (b *Brief) since(ctx context.Context) string {
	t := LastDeployed(b.Root)
	if t.IsZero() {
		var first string
		b.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MIN(at),'') FROM events`).Scan(&first)
		t, _ = time.Parse(time.RFC3339Nano, first)
	}
	loc := time.UTC
	if z, err := time.LoadLocation(b.S.Setting(ctx, "tz")); err == nil {
		loc = z
	}
	lt := t.In(loc)
	cut := time.Date(lt.Year(), lt.Month(), lt.Day(), 4, 0, 0, 0, loc)
	if lt.Before(cut) {
		cut = cut.AddDate(0, 0, -1)
	}
	return cut.Format("2006-01-02")
}

// Deploy is the signed deploy: of a ready item (u<n>), or of a candidate named directly.
// The candidate is replayed again on the store as it is now; it is handed over only when
// every page and request matches, or when those that differ are exactly the difference the owner
// approved for it. Any other difference blocks it and waits in the brief for the
// owner's approval. It returns once the deploy is handed over or blocked.
func (b *Brief) Deploy(ctx context.Context, item, candidate string, deploy func(dir, commit string, same int) error) error {
	approved, lane, what := "", "", ""
	if item != "" {
		var kind, state string
		err := b.S.DB.QueryRowContext(ctx, `SELECT kind, state, candidate, differ, lane, text FROM brief WHERE id=?`, item).Scan(&kind, &state, &candidate, &approved, &lane, &what)
		if errors.Is(err, sql.ErrNoRows) || kind != "update" {
			return fmt.Errorf("%s is not a candidate ready to deploy", item)
		}
		if err != nil {
			return err
		}
		if p, m, ok := modelOf(candidate); ok {
			// A model goes on the replay of the owner's exchanges the item carries: each run
			// of it takes its own steps, so it is not replayed again.
			if b.SwitchModel == nil {
				return errors.New("this server switches no models")
			}
			if err := b.SwitchModel(ctx, p, m); err != nil {
				return err
			}
			b.set(ctx, item, "state", "deployed")
			return nil
		}
	} else if _, _, ok := modelOf(candidate); ok {
		return errors.New("a model deploys only from a ready item, after its replay")
	}
	if candidate == "" {
		return errors.New("a deploy names a ready item or a candidate")
	}
	dir, commit, same, differ, err := b.replay(ctx, candidate)
	if err != nil {
		WriteDeploy(b.Root, DeployState{State: "blocked", Detail: err.Error()})
		return nil
	}
	if d := strings.Join(differ, " "); d != "" && d != approved {
		WriteDeploy(b.Root, DeployState{State: "blocked", Version: commit, Detail: "the replay differs under the candidate: " + d + "; the difference waits in the brief"})
		if what == "" {
			what = "the candidate " + filepath.Base(candidate)
		}
		_, err := b.record(ctx, candidate, commit, same, differ, lane, strings.TrimPrefix(what, "Deploy "+short(commit)+": "), "")
		return err
	}
	if item != "" {
		b.set(ctx, item, "state", "deployed")
	}
	if err := deploy(dir, commit, same); err != nil {
		WriteDeploy(b.Root, DeployState{State: "blocked", Version: commit, Detail: err.Error()})
	}
	return nil
}
