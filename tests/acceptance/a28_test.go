package acceptance

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// v013Commit is the commit tag v0.1.3 names: its release reports the full sha, which starts so.
const v013Commit = "5f04db9"

// v013Dir is the state a v0.1.3 box held, written by v0.1.3's own code at its tag
// (tests/fixtures/v013/README.md): its store, blobs, secrets, workspace and browser
// directory, its manifest of ids, and the paired device's key.
const v013Dir = "../fixtures/v013"

type v013Manifest struct {
	Device struct{ ID, Token string }
	Turns  []struct{ At string }
	Counts map[string]int
	Days   []string
	Cue    struct {
		Words string
		Line  string
		Lit   int64 `json:"lights_heard_row"`
	}
	DraftIDsByTool map[string][]int64 `json:"draft_ids_by_tool"`
	SecretNames    []string           `json:"secret_names"`
	HeardRows      []struct {
		ID           int64
		Source, Text string
	} `json:"heard_rows"`
}

// calendarCue is the calendar row v0.1.3 landed (the fixture holds one) and its first line's
// words: the row's text is underlay's form, a "line <who> <at> <len>" header before each line.
func (m v013Manifest) calendarCue() (id int64, line string) {
	for _, r := range m.HeardRows {
		if r.Source != "calendar" {
			continue
		}
		ls := strings.Split(r.Text, "\n")
		for i, l := range ls {
			if strings.HasPrefix(l, "line ") && i+1 < len(ls) {
				return r.ID, ls[i+1]
			}
		}
	}
	return 0, ""
}

// calendarWords are the owner's words that light the calendar row: its first line's words
// ("Gravel delivery") and its "where:" line's question. On the fixture's store, migrated and
// lit by this release's lamp (underlay.Lit) with one or two talk rows of omi_test.go's talk
// landed, they light it among the three rows a cue quotes.
const calendarWords = "where is the gravel delivery?"

// pulledDrafts are the ids of the drafts v0.1.3 left waiting for tools this release does not
// have (mail_send, text_send, browser_send).
func (m v013Manifest) pulledDrafts() []string {
	var out []string
	for _, tool := range []string{"mail_send", "text_send", "browser_send"} {
		for _, id := range m.DraftIDsByTool[tool] {
			out = append(out, strconv.FormatInt(id, 10))
		}
	}
	return out
}

// v013Root is the root's files that a start which fails must leave as v0.1.3 had them, read
// as root: every file of bin/, lib/ and firmware/ (one only a failed release carried among
// them), the settings, both unit files, the secrets and the browser's marker.
type v013Root map[string]string

func readV013Root(root string) v013Root {
	out := v013Root{}
	paths := []string{"config.json", "home/server/.config/systemd/user/plebian.service",
		"home/tools/.config/systemd/user/plebian-runner.service", "secrets/secrets.json", "browser/MARKER", ".browser-stage/MARKER"}
	for _, d := range []string{"bin", "lib", "firmware"} {
		ls, _ := sudo("find", filepath.Join(root, d), "-type", "f").Output()
		for _, f := range strings.Fields(string(ls)) {
			if rel, err := filepath.Rel(root, f); err == nil {
				paths = append(paths, rel)
			}
		}
	}
	for _, p := range paths {
		if b, err := readRoot(filepath.Join(root, p)); err == nil {
			s := sha256.Sum256(b)
			out[p] = hex.EncodeToString(s[:])
		}
	}
	return out
}

// secretKeys are the names in the root's secrets file.
func secretKeys(root string) map[string]bool {
	b, _ := readRoot(filepath.Join(root, "secrets", "secrets.json"))
	var m map[string]string
	json.Unmarshal(b, &m)
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

// verify is the root's own program's replay --verify, run as the server's account.
type verify struct {
	OK           bool
	Turns, Heard int
}

func replayVerify(root string) verify {
	out, _ := sudo("runuser", "-u", "plebian", "--", filepath.Join(root, "bin", "plebian"), "replay", "--verify").Output()
	var v verify
	for _, ln := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(strings.TrimSpace(ln), "{") {
			json.Unmarshal([]byte(ln), &v)
		}
	}
	return v
}

// openDrafts are the ids /v1/open lists as drafts waiting on the owner; ok is false unless it
// answered 200 with a drafts list of string ids, so an empty list is never a failed read.
func (h *H) openDrafts() (ids []string, ok bool) {
	var o struct{ Drafts []struct{ ID string } }
	st, err := h.Try("GET", "/v1/open", nil, nil, true)
	if err != nil || st != 200 || json.Unmarshal(h.LastBody, &o) != nil || !bytes.Contains(h.LastBody, []byte(`"drafts":`)) {
		return nil, false
	}
	for _, d := range o.Drafts {
		ids = append(ids, d.ID)
	}
	return ids, true
}

// pulledMentions counts the pulled tools' names in the thread the device reads: a step of
// one of them run after the update would add to it.
func (h *H) pulledMentions() int {
	st, _ := h.Try("GET", "/v1/thread?limit=1000", nil, nil, true)
	if st != 200 {
		return -1
	}
	n := 0
	for _, tool := range []string{"mail_send", "text_send", "browser_send"} {
		n += bytes.Count(h.LastBody, []byte(tool))
	}
	return n
}

// readsAsPaired is the device's token reading the thread (an owner's message in it) and
// every past page v0.1.3 served.
func (h *H) readsAsPaired(days []string) bool {
	st, err := h.Try("GET", "/v1/thread?limit=1000", nil, nil, true)
	if err != nil || st != 200 || !bytes.Contains(h.LastBody, []byte(`"from":"owner"`)) {
		return false
	}
	for _, d := range days {
		if st, err := h.Try("GET", "/v1/days/"+d, nil, nil, true); err != nil || st != 200 {
			return false
		}
	}
	return len(days) > 0
}

// landedSources are the sources of the heard rows a page shows.
func (h *H) landedSources(day string) map[string]bool {
	var p struct{ Heard []HeardRow }
	h.Try("GET", "/v1/days/"+day, nil, &p, true)
	out := map[string]bool{}
	for _, r := range p.Heard {
		out[r.Source] = true
	}
	return out
}

func (h *H) version() (string, string) {
	var v struct{ Version, Commit string }
	h.Try("GET", "/v1/version", nil, &v, false)
	return v.Version, v.Commit
}

// update runs `plebian update` over the root from the release whose program is bin, as the
// /setup skill runs it: no settings flags; the speech models from where CI keeps them.
func update(root, bin string) (string, error) {
	speech := os.Getenv("PLEBIAN_SPEECH_FROM")
	if speech == "" {
		speech = "none"
	}
	out, err := sudo(bin, "update", "--root", root, "--speech-from", speech).CombinedOutput()
	return string(out), err
}

// unpacked is a release tarball unpacked where root can run it, its program's path.
func unpacked(t testing.TB, tgz string) string {
	dir := t.TempDir()
	runOut(t, exec.Command("tar", "-xzf", tgz, "-C", dir))
	os.Chmod(dir, 0o755)
	return filepath.Join(dir, "plebian", "bin", "plebian")
}

func init() {
	type a28 struct {
		m v013Manifest
		// The box at v0.1.3, as setup left it: the artifact's sum against the one published
		// beside it; what v0.1.3's server reported; the program's sha; the root's files.
		bin013, sum, published string
		version013, commit013  string
		readBefore             bool
		verifyBefore           verify
		openBefore             []string
		openBeforeOK           bool
		rootBefore             v013Root
		secretsBefore          map[string]bool
		// The replay gate, on the running v0.1.3: the status a signed deploy of the artifact
		// under test left, the brief's difference item before and after the owner's signature
		// (a bearer token alone refused), the program while it waits.
		gateStatus              string
		diffID, diffText        string
		diffState, diffApproved string
		bearerApprove, signed   int
		signedApprove           int
		binWhileWaiting         string
		// The failed update: what update said, the broken candidate's starts, the box after.
		failedOut               string
		failedErr               error
		askedBad                float64
		triedBad                [][2]string
		badMark                 string
		versionBack, commitBack string
		rootBack                v013Root
		verifyBack              verify
		readBack                bool
		openBack                []string
		openBackOK              bool
		// The update by the artifact under test: what it said, the box after.
		updatedOut              string
		updatedErr              error
		commitAfter             string
		rootAfter               v013Root
		secretsAfter            map[string]bool
		browserLeft, stageLeft  bool
		verifyAfter             verify
		readAfter               bool
		sourcesAfter            map[string]bool
		openAfter               []string
		openAfterOK             bool
		mentionsAfter, mentions int
		cueLit                  bool
		calendarLit             bool
		calendarRequests        int
		// A signed approve of a pulled draft's id after the update: its status and answer,
		// the decision event it recorded and whether This week read past it (brief_seen), the
		// draft's state and the pulled tools' calls rows before and after.
		pulledApprove                  int
		pulledApproveBody              string
		pulledDecision, pulledSeen     int64
		pulledState                    string
		pulledCallsBefore, pulledCalls string
		cueRequests                    int
		talkRows                       int
		pkgsBefore, pkgsAfter          map[string]string
		outside                        []string
		snapped                        int
	}
	var st *a28
	register(Scenario{
		ID: "A28",
		// A v0.1.3 box: v0.1.3's own release artifact, checked against the sha256 published
		// beside it (PLEBIAN_V013_ARTIFACT: CI fetches it from this repository's v0.1.3
		// release), installed as v0.1.3 installs, its state then replaced by the state v0.1.3's
		// own code wrote (tests/fixtures/v013) and served by v0.1.3 again.
		Setup: func(t testing.TB) *H {
			st = &a28{}
			mb, err := os.ReadFile(filepath.Join(v013Dir, "manifest.json"))
			if err != nil || json.Unmarshal(mb, &st.m) != nil {
				t.Fatalf("the v0.1.3 fixture's manifest: %v", err)
			}
			art := os.Getenv("PLEBIAN_V013_ARTIFACT")
			if art == "" {
				t.Fatal("PLEBIAN_V013_ARTIFACT (v0.1.3's release tarball for this box's architecture, its .sha256 beside it) is not set")
			}
			tgz, err := os.ReadFile(art)
			if err != nil {
				t.Fatal(err)
			}
			s := sha256.Sum256(tgz)
			st.sum = hex.EncodeToString(s[:])
			if b, err := os.ReadFile(art + ".sha256"); err == nil {
				if f := strings.Fields(string(b)); len(f) > 0 {
					st.published = f[0]
				}
			}
			st.bin013 = unpacked(t, art)
			kb, err := os.ReadFile(filepath.Join(v013Dir, "device_key.pem"))
			if err != nil {
				t.Fatal(err)
			}
			blk, _ := pem.Decode(kb)
			if blk == nil {
				t.Fatal("device_key.pem holds no PEM block")
			}
			key, err := x509.ParseECPrivateKey(blk.Bytes)
			if err != nil {
				t.Fatal(err)
			}
			h := &H{T: t, Fixtures: map[string]*Fixture{}, http: &http.Client{Timeout: 60 * time.Second}, Started: time.Now(), Token: st.m.Device.Token, Key: (*ecdsa.PrivateKey)(key)}
			h.Clock = StartFixture(t, "time")
			// The box an hour after its last turn (nothing in the fixture's store is stamped
			// later): its drafts, shown in that turn's exchange, are inside the day a waiting
			// draft is held (TP-07's cold-start line), so neither program releases them by that
			// rule while the scenario runs, and what releases them is the update.
			if len(st.m.Turns) == 0 {
				t.Fatal("the v0.1.3 fixture's manifest lists no turns")
			}
			last, err := time.Parse(time.RFC3339, st.m.Turns[len(st.m.Turns)-1].At)
			if err != nil {
				t.Fatalf("the v0.1.3 fixture's last turn: %v", err)
			}
			post(t, h.Clock.URL("/control/set"), map[string]any{"unix_ms": last.Add(time.Hour).UnixMilli(), "running": true})
			h.Root = filepath.Join("/opt", fmt.Sprintf("plebian-acc-%d", time.Now().UnixNano()))
			t.Cleanup(func() {
				if os.Getenv("KEEP_ROOT") != "" {
					return
				}
				for _, bin := range []string{filepath.Join(h.Root, "bin", "plebian"), st.bin013} {
					if b, err := sudo(bin, "uninstall", "--root", h.Root).CombinedOutput(); err == nil {
						return
					} else {
						t.Logf("uninstall with %s: %v %s", bin, err, b)
					}
				}
			})
			speech := os.Getenv("PLEBIAN_SPEECH_FROM")
			if speech == "" {
				speech = "none"
			}
			runOut(t, sudo(st.bin013, "install", "--root", h.Root, "--no-tailnet", "--tz", "UTC", "--clock-source", h.Clock.URL("/now"), "--speech-from", speech, "--browser-from", "none"))
			userCtl(t, "plebian", "stop", "plebian.service")
			userCtl(t, "plebian-tools", "stop", "plebian-runner.service")
			for _, f := range []string{"store.db", "store.db-wal", "store.db-shm"} {
				runOut(t, sudo("rm", "-f", filepath.Join(h.Root, "data", f)))
			}
			runOut(t, sudo("tar", "-xzf", filepath.Join(v013Dir, "state.tar.gz"), "-C", h.Root, "--no-same-owner", "--no-overwrite-dir"))
			for _, own := range []struct{ account, path string }{{"plebian", "data"}, {"plebian", "secrets"}, {"plebian", "browser"}, {"plebian", "home/server"},
				{"plebian-tools", "workspace"}, {"plebian-tools", "home/tools"}} {
				runOut(t, sudo("chown", "-R", own.account+":"+own.account, filepath.Join(h.Root, own.path)))
			}
			// The fixture's clock was the generator's, gone now: the root reads this run's.
			cb, err := readRoot(filepath.Join(h.Root, "config.json"))
			if err != nil {
				t.Fatal(err)
			}
			var cfg map[string]any
			json.Unmarshal(cb, &cfg)
			cfg["clock_source"] = h.Clock.URL("/now")
			cb, _ = json.Marshal(cfg)
			tee := sudo("tee", filepath.Join(h.Root, "config.json"))
			tee.Stdin = bytes.NewReader(cb)
			runOut(t, tee)
			userCtl(t, "plebian-tools", "start", "plebian-runner.service")
			userCtl(t, "plebian", "start", "plebian.service")
			if !h.Reconnect(2 * time.Minute) {
				t.Fatal("v0.1.3 did not serve the fixture's state")
			}
			st.version013, st.commit013 = h.version()
			st.readBefore = h.readsAsPaired(st.m.Days)
			st.verifyBefore = replayVerify(h.Root)
			st.openBefore, st.openBeforeOK = h.openDrafts()
			st.secretsBefore = secretKeys(h.Root)
			return h
		},
		Drive: func(h *H) {
			// The replay gate, on v0.1.3's own code: a signed deploy of the artifact under test
			// is replayed by the running program and the candidate; the requests this release
			// builds otherwise are a difference that waits for the owner's signed approval.
			good := candidate(h.T, fmt.Sprintf("a28 good %d", time.Now().UnixNano()), false)
			st.signed = h.Signed("/v1/admin/deploy", map[string]any{"candidate": good})
			Until(4*time.Minute, func() bool {
				st.gateStatus = h.updatesStatus()
				return strings.HasPrefix(st.gateStatus, "blocked")
			})
			brief := func() map[string][2]string {
				var w struct {
					Brief []struct{ ID, State, Replay string }
				}
				h.Try("GET", "/v1/week", nil, &w, true)
				out := map[string][2]string{}
				for _, it := range w.Brief {
					out[it.ID] = [2]string{it.State, it.Replay}
				}
				return out
			}
			for id, it := range brief() {
				if strings.HasPrefix(id, "d") {
					st.diffID, st.diffState, st.diffText = id, it[0], it[1]
				}
			}
			st.binWhileWaiting = readV013Root(h.Root)["bin/plebian"]
			st.bearerApprove = h.Do("POST", "/v1/admin/approve", map[string]any{"item": st.diffID, "nonce": "a28", "at": time.Now().UTC().Format(time.RFC3339)}, nil, true)
			if st.diffID != "" {
				st.signedApprove = h.Signed("/v1/admin/approve", map[string]any{"item": st.diffID})
				st.diffApproved = brief()[st.diffID][0]
			}

			// `plebian update` (the /setup skill's path) from a release whose server cannot
			// start: the box is v0.1.3's again, its store, secrets, browser and units as they were.
			runOut(h.T, sudo("mkdir", "-p", filepath.Join(h.Root, ".browser-stage")))
			runOut(h.T, sudo("touch", filepath.Join(h.Root, ".browser-stage", "MARKER")))
			st.rootBefore = readV013Root(h.Root)
			st.badMark = fmt.Sprintf("a28 broken %d", time.Now().UnixNano())
			broken := unpacked(h.T, candidate(h.T, st.badMark, true))
			st.askedBad = uptime()
			st.failedOut, st.failedErr = update(h.Root, broken)
			h.Reconnect(2 * time.Minute)
			st.versionBack, st.commitBack = h.version()
			st.triedBad = tried(h, st.badMark)
			st.rootBack = readV013Root(h.Root)
			st.verifyBack = replayVerify(h.Root)
			st.readBack = h.readsAsPaired(st.m.Days)
			st.openBack, st.openBackOK = h.openDrafts()

			// `plebian update` from the artifact under test.
			st.pkgsBefore = installedPkgs()
			skip := append([]string{h.Root}, packageState()...)
			before := snapshot(h.T, skip...)
			st.snapped = len(before)
			st.updatedOut, st.updatedErr = update(h.Root, Artifact(h.T))
			h.Reconnect(2 * time.Minute)
			_, st.commitAfter = h.version()
			st.rootAfter = readV013Root(h.Root)
			st.outside = outsideAllowed(diff(before, snapshot(h.T, skip...)))
			st.pkgsAfter = installedPkgs()
			// The new server settles v0.1.3's drafts and keys on its watchdog tick once the
			// update has seen it answer (ops.Settle); A28's own bound for the box to act.
			pulled := st.m.pulledDrafts()
			Until(2*time.Minute, func() bool {
				st.openAfter, st.openAfterOK = h.openDrafts()
				st.secretsAfter = secretKeys(h.Root)
				gone := st.openAfterOK && !st.secretsAfter["mail"] && !st.secretsAfter["calendar"]
				for _, id := range pulled {
					for _, o := range st.openAfter {
						gone = gone && o != id
					}
				}
				return gone
			})
			st.browserLeft = sudo("test", "-e", filepath.Join(h.Root, "browser")).Run() == nil
			st.stageLeft = sudo("test", "-e", filepath.Join(h.Root, ".browser-stage")).Run() == nil
			st.verifyAfter = replayVerify(h.Root)
			st.readAfter = h.readsAsPaired(st.m.Days)
			if len(st.m.Days) > 0 {
				// The landed rows' day: the cue's mail, the calendar's and the text's (2026-12-01).
				st.sourcesAfter = h.landedSources("2026-12-01")
			}
			st.mentionsAfter = h.pulledMentions()
			// The owner's signed approve of a pulled draft's id: the route records any item's
			// decision (api admin, decide) and This week acts only on its own items
			// (ops.Brief.decisions), so the draft stays released and no call of its tool runs.
			if len(pulled) > 0 {
				calls := `SELECT COUNT(*) FROM calls WHERE tool IN ('mail_send','text_send','browser_send')`
				st.pulledCallsBefore = One(h.StoreRows(calls))
				st.pulledApprove = h.Signed("/v1/admin/approve", map[string]any{"item": pulled[0]})
				st.pulledApproveBody = strings.TrimSpace(string(h.LastBody))
				fmt.Sscan(One(h.StoreRows(`SELECT MAX(id) FROM events WHERE type='decision' AND json_extract(body, '$.item')=?`, pulled[0])), &st.pulledDecision)
				Until(2*time.Minute, func() bool {
					fmt.Sscan(One(h.StoreRows(`SELECT value FROM settings WHERE key='brief_seen'`)), &st.pulledSeen)
					return st.pulledDecision > 0 && st.pulledSeen >= st.pulledDecision
				})
				st.pulledState = One(h.StoreRows(`SELECT state FROM drafts WHERE id=?`, pulled[0]))
				st.pulledCalls = One(h.StoreRows(calls))
			}

			// A cue lights the landed mail row, another the calendar row; then the owner's word on
			// the drafts runs nothing.
			f := h.Model("anthropic", []map[string]any{
				{"match": "gravel", "reply": map[string]any{"text": "Dale asked to bring it Wednesday."}},
				{"match": "delivery", "reply": map[string]any{"text": "By the culvert."}},
				{"match": "drafted", "reply": map[string]any{"text": "Nothing here sends mail or texts."}},
			})
			// lit says the owner's words and the row (its heard tag and line) are blocks of one
			// message in a request the model received.
			lit := func(words, heard, line string, seen *int) bool {
				ok := false
				Until(2*time.Minute, func() bool {
					reqs := Requests(h.T, f)
					*seen = len(reqs)
					for _, r := range reqs {
						var b struct{ Messages []json.RawMessage }
						json.Unmarshal(r.Body, &b)
						var last struct{ Content []struct{ Text string } }
						if len(b.Messages) > 0 {
							json.Unmarshal(b.Messages[len(b.Messages)-1], &last)
						}
						w, row := false, false
						for _, c := range last.Content {
							w = w || strings.Contains(c.Text, words)
							row = row || strings.Contains(c.Text, heard) && strings.Contains(c.Text, line)
						}
						ok = ok || w && row
					}
					return ok
				})
				return ok
			}
			h.Say(st.m.Cue.Words)
			st.cueLit = lit(st.m.Cue.Words, fmt.Sprintf(`<heard id="%d" source="mail">`, st.m.Cue.Lit), st.m.Cue.Line, &st.cueRequests)
			if id, line := st.m.calendarCue(); id > 0 {
				h.Say(calendarWords)
				st.calendarLit = lit(calendarWords, fmt.Sprintf(`<heard id="%d" source="calendar">`, id), line, &st.calendarRequests)
			}
			n := len(Requests(h.T, f))
			h.Say("send the mail and the texts you drafted for Dale")
			Until(2*time.Minute, func() bool { return len(Requests(h.T, f)) > n })
			st.mentions = h.pulledMentions()

			// The Omi keeps flowing: audio sent with the device token v0.1.3 paired lands. After
			// the cues, so each is read against the rows v0.1.3 landed alone: a lit cue quotes
			// three rows at most, and talk of the same gravel would take places of theirs.
			sp := StartFixture(h.T, "speech")
			at := h.Now()
			h.Live(Speech(h.T, sp, talk), 0, at)
			Until(2*time.Minute, func() bool {
				st.talkRows = 0
				for _, d := range []string{at.UTC().Format("2006-01-02"), at.UTC().Add(24 * time.Hour).Format("2006-01-02")} {
					var p struct{ Heard []HeardRow }
					h.Try("GET", "/v1/days/"+d, nil, &p, true)
					for _, r := range p.Heard {
						if r.Source == "talk" {
							st.talkRows++
						}
					}
				}
				return st.talkRows > 0
			})
		},
		Assert: func(h *H, c *C) {
			m := st.m
			want := os.Getenv("PLEBIAN_COMMIT")
			var pulled []string
			if m.DraftIDsByTool != nil {
				pulled = m.pulledDrafts()
			}
			has := func(ids []string, id string) bool {
				for _, x := range ids {
					if x == id {
						return true
					}
				}
				return false
			}
			// The box was v0.1.3's own (n.proof D102), and the artifact under test updated it.
			made := st.published != "" && st.sum == st.published && st.version013 == "v0.1.3" && strings.HasPrefix(st.commit013, v013Commit) &&
				st.readBefore && st.verifyBefore.OK && st.verifyBefore.Turns == m.Counts["turns"] && st.verifyBefore.Heard == m.Counts["heard"]
			c.Check("root_made_by_v013", made && st.updatedErr == nil && want != "" && st.commitAfter == want,
				"v0.1.3's artifact sum %s, published %s; it served version %q commit %q; the fixture's token read %v; its replay --verify %+v (sealed %d, landed %d); then updated (%v) to commit %q (under test %q)",
				st.sum, st.published, st.version013, st.commit013, st.readBefore, st.verifyBefore, m.Counts["turns"], m.Counts["heard"], st.updatedErr, st.commitAfter, want)
			c.Check("token_reads", st.readAfter && st.updatedErr == nil, "after the update the device's token read the thread and pages %v: %v", m.Days, st.readAfter)
			c.Check("sealed_turns_rebuild", st.verifyAfter.OK && st.verifyAfter.Turns == m.Counts["turns"] && st.verifyAfter.Heard == m.Counts["heard"] && m.Counts["turns"] > 0,
				"replay --verify after the update %+v; v0.1.3 sealed %d turns and landed %d rows", st.verifyAfter, m.Counts["turns"], m.Counts["heard"])
			c.Check("rows_kept", st.verifyAfter.Heard == m.Counts["heard"] && m.Counts["heard"] > 0 && st.sourcesAfter["mail"] && st.sourcesAfter["calendar"] && st.sourcesAfter["text"] &&
				st.verifyBack.Heard == m.Counts["heard"] && st.verifyBack.Turns == m.Counts["turns"],
				"heard rows after the update %d, after the rollback %d (turns %d), of %d; 2026-12-01's page shows sources %v", st.verifyAfter.Heard, st.verifyBack.Heard, st.verifyBack.Turns, m.Counts["heard"], st.sourcesAfter)
			c.Check("cue_lights_mail_row", st.cueLit, "no request opening the cue's exchange carried heard row %d (%q) in its last message (%d requests)", m.Cue.Lit, m.Cue.Line, st.cueRequests)
			calID, calLine := m.calendarCue()
			c.Check("cue_lights_calendar_row", st.calendarLit, "no request opening the exchange of %q carried calendar row %d (%q) in its last message (%d requests)", calendarWords, calID, calLine, st.calendarRequests)
			waitedBefore := len(pulled) == 3 && st.openBeforeOK
			for _, id := range pulled {
				waitedBefore = waitedBefore && has(st.openBefore, id)
			}
			released := st.updatedErr == nil && st.openAfterOK
			for _, id := range pulled {
				released = released && !has(st.openAfter, id)
			}
			// The owner's signed approve of a pulled draft is recorded (200, the decision event)
			// and read by This week, and runs nothing: the draft stays released, no call of a
			// pulled tool is added, the thread names them no more often.
			approvedNotRun := st.pulledApprove == 200 && st.pulledApproveBody == `{"ok":true}` && st.pulledDecision > 0 && st.pulledSeen >= st.pulledDecision &&
				st.pulledState == "released" && st.pulledCallsBefore != "" && st.pulledCalls == st.pulledCallsBefore
			c.Check("pulled_drafts_released_not_run", waitedBefore && released && want != "" && st.commitAfter == want && st.mentionsAfter >= 0 && st.mentions == st.mentionsAfter && st.cueLit && approvedNotRun,
				"v0.1.3 listed drafts %v waiting (pulled %v); after the update %v; a signed approve of the first answered %d %q, decision event %d, This week read to %d; the draft then %q; the pulled tools' calls rows %q before it, %q after; the pulled tools named in the thread %d times after the update, %d after the owner's word on them",
				st.openBefore, pulled, st.openAfter, st.pulledApprove, st.pulledApproveBody, st.pulledDecision, st.pulledSeen, st.pulledState, st.pulledCallsBefore, st.pulledCalls, st.mentionsAfter, st.mentions)
			c.Check("replay_gate_difference_waits", st.signed == 200 && strings.HasPrefix(st.gateStatus, "blocked") && strings.Contains(st.gateStatus, "turn ") &&
				st.diffID != "" && st.diffState == "proposed" && strings.Contains(st.diffText, "turn ") && st.binWhileWaiting != "" && st.binWhileWaiting == st.rootBefore["bin/plebian"] &&
				st.bearerApprove == 403 && st.signedApprove == 200 && st.diffApproved == "approved",
				"signed deploy %d; updates card %q; difference %s %q (%q); the program while it waited %s (v0.1.3's %s); approve with the bearer token alone %d, signed %d, then %q",
				st.signed, st.gateStatus, st.diffID, st.diffState, st.diffText, st.binWhileWaiting, st.rootBefore["bin/plebian"], st.bearerApprove, st.signedApprove, st.diffApproved)
			ranBad := false
			bin := filepath.Join(h.Root, "bin", "plebian")
			for _, r := range st.triedBad {
				at, err := strconv.ParseFloat(r[0], 64)
				ranBad = ranBad || (err == nil && r[1] == bin && at >= st.askedBad)
			}
			same := len(st.rootBefore) > 0 && st.openBackOK
			for _, id := range pulled {
				same = same && has(st.openBack, id)
			}
			for p, s := range st.rootBefore {
				same = same && st.rootBack[p] == s
			}
			c.Check("rolled_back_to_v013", st.failedErr != nil && strings.Contains(st.failedOut, "is back and serving") && ranBad && st.versionBack == "v0.1.3" && st.commitBack == st.commit013 &&
				same && len(st.rootBack) == len(st.rootBefore) && st.verifyBack.OK && st.readBack,
				"update from a release that cannot start: %v, said %q; its server started (uptime, path) %v; then serving %q %q (v0.1.3 %q); the root's files %v, before %v; replay --verify %+v; the token read %v; drafts waiting %v (read %v), the pulled %v",
				st.failedErr, st.failedOut, st.triedBad, st.versionBack, st.commitBack, st.commit013, st.rootBack, st.rootBefore, st.verifyBack, st.readBack, st.openBack, st.openBackOK, pulled)
			c.Check("browser_removed_after_answer", st.rootBack["browser/MARKER"] != "" && st.rootBack[".browser-stage/MARKER"] != "" && st.updatedErr == nil && st.commitAfter == want && !st.browserLeft && !st.stageLeft,
				"after the failed start the browser's marker %q and the stage's %q; after the update (%v, commit %q) browser left %v, stage left %v",
				st.rootBack["browser/MARKER"], st.rootBack[".browser-stage/MARKER"], st.updatedErr, st.commitAfter, st.browserLeft, st.stageLeft)
			kept := len(st.secretsAfter) > 0
			for k := range st.secretsBefore {
				kept = kept && (st.secretsAfter[k] != (k == "mail" || k == "calendar"))
			}
			c.Check("secrets_removed_after_listen", st.secretsBefore["mail"] && st.secretsBefore["calendar"] && st.rootBack["secrets/secrets.json"] != "" && st.rootBack["secrets/secrets.json"] == st.rootBefore["secrets/secrets.json"] && kept && st.updatedErr == nil,
				"secrets before %v; after the failed start the file %s (before %s); after the update %v", st.secretsBefore, st.rootBack["secrets/secrets.json"], st.rootBefore["secrets/secrets.json"], st.secretsAfter)
			c.Check("omi_lands_after_update", st.talkRows > 0 && st.updatedErr == nil, "talk rows landed with v0.1.3's device token after the update: %d", st.talkRows)
			changed := changedPkgs(st.pkgsBefore, st.pkgsAfter)
			c.Check("outside_untouched", st.updatedErr == nil && st.pkgsBefore != nil && len(st.pkgsBefore) > 0 && len(changed) == 0 && st.snapped > 0 && len(st.outside) == 0,
				"the update (%v) changed packages %v and wrote outside its root %v (of %d paths read before it); it said:\n%s", st.updatedErr, changed, st.outside, st.snapped, st.updatedOut)
		},
	})
}

func TestA28(t *testing.T) { Run(t, "A28") }
