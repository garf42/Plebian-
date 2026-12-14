package acceptance

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// ownerBand and sweepBand are the tools each request carries (G298, AG-05): the owner band in
// every exchange but the sweep's, the owner band with the web reads in the sweep's.
var (
	ownerBand = []string{"ask", "entry", "keep", "lookup", "propose", "read", "run", "use"}
	sweepBand = []string{"ask", "entry", "fetch", "keep", "lookup", "propose", "read", "run", "search", "use"}
)

// testNet is TEST-NET-1's first address (RFC 5737): a global unicast address no network
// routes, which the sweep's dialer lets through as long as the box itself does not hold it (it
// refuses private, local and shared space and every address the box's interfaces carry, n.tools
// D43). The web fixture listens on it in a network namespace of its own, reached from the box
// over a veth pair whose box end holds testPeer: the sweep's read lands there through the same
// dialer as on the owner's box, and a sandboxed run, in a namespace of its own, has no route.
const (
	testNet  = "192.0.2.1"
	testPeer = "192.0.2.2"
)

// webOffBox starts the web fixture at testNet in a network namespace this test makes, and
// removes the namespace, its veth pair and the fixture at cleanup (n.proof D108).
func webOffBox(t testing.TB) *Fixture {
	bin := os.Getenv("FIXTURE_BIN")
	if bin == "" {
		t.Fatal("FIXTURE_BIN (the built tests/fixtures CLI) is not set")
	}
	ns, host, peer := fmt.Sprintf("plebian-a26-%d", os.Getpid()), fmt.Sprintf("a26h%d", os.Getpid()), fmt.Sprintf("a26n%d", os.Getpid())
	must := func(args ...string) {
		if out, err := sudo(args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	var cmd *exec.Cmd
	must("ip", "netns", "add", ns)
	t.Cleanup(func() {
		// What runs in the namespace (the fixture, as root) ends with it; then the namespace and
		// the veth pair go (deleting one end deletes the other).
		if out, err := sudo("ip", "netns", "pids", ns).Output(); err == nil {
			for _, pid := range strings.Fields(string(out)) {
				sudo("kill", pid).Run()
			}
		}
		if cmd != nil {
			cmd.Wait()
		}
		sudo("ip", "link", "del", host).Run()
		sudo("ip", "netns", "del", ns).Run()
	})
	must("ip", "link", "add", host, "type", "veth", "peer", "name", peer)
	must("ip", "link", "set", peer, "netns", ns)
	must("ip", "addr", "add", testPeer+"/24", "dev", host)
	must("ip", "link", "set", host, "up")
	must("ip", "netns", "exec", ns, "ip", "addr", "add", testNet+"/24", "dev", peer)
	must("ip", "netns", "exec", ns, "ip", "link", "set", peer, "up")
	cmd = sudo("ip", "netns", "exec", ns, bin, "web", "-addr", testNet+":0")
	stdout, _ := cmd.StdoutPipe()
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the web fixture in %s: %v", ns, err)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("the web fixture in %s printed no address: %v", ns, err)
	}
	f := &Fixture{Kind: "web", Info: map[string]any{}}
	json.Unmarshal([]byte(line), &f.Info)
	f.Addr, _ = f.Info["addr"].(string)
	return f
}

// resultLine reports whether a request hands the model a tool's result holding line as a line
// of its own: what a call printed, never the call's input that names it.
func resultLine(body []byte, line string) bool {
	var b struct {
		Messages []struct{ Content json.RawMessage } `json:"messages"`
	}
	json.Unmarshal(body, &b)
	for _, m := range b.Messages {
		var blocks []struct {
			Type    string
			Content json.RawMessage
		}
		json.Unmarshal(m.Content, &blocks)
		for _, bl := range blocks {
			var s string
			if bl.Type == "tool_result" && json.Unmarshal(bl.Content, &s) == nil && slices.Contains(strings.Split(s, "\n"), line) {
				return true
			}
		}
	}
	return false
}

// exchange is one exchange's requests to the main model, by what opened it.
type exchange struct {
	kind, opener string     // owner / landing / clock / question / …; the opening block's text
	tools        [][]string // each request's tool names, sorted
}

// exchanges splits the main model's requests into exchanges: a request whose last message
// holds an opening block (the owner's words, or a harness inbound) begins one; any other
// (a tool round's) continues the one before it.
func exchanges(reqs []Req) []exchange {
	opener := regexp.MustCompile(`^<(owner) at=|^<harness kind="(\w+)"`)
	var out []exchange
	for _, r := range reqs {
		if !strings.HasSuffix(r.URL, "/messages") {
			continue
		}
		var b struct {
			Tools    []struct{ Name string } `json:"tools"`
			Messages []struct {
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if json.Unmarshal(r.Body, &b) != nil || len(b.Messages) == 0 {
			continue
		}
		var names []string
		for _, x := range b.Tools {
			names = append(names, x.Name)
		}
		sort.Strings(names)
		var blocks []struct{ Text string }
		json.Unmarshal(b.Messages[len(b.Messages)-1].Content, &blocks)
		kind, text := "", ""
		for _, bl := range blocks {
			if m := opener.FindStringSubmatch(bl.Text); m != nil {
				kind, text = m[1]+m[2], bl.Text
			}
		}
		if kind != "" || len(out) == 0 {
			out = append(out, exchange{kind: kind, opener: text})
		}
		out[len(out)-1].tools = append(out[len(out)-1].tools, names)
	}
	return out
}

func init() {
	// A26: every request to the model in an owner-opened, door-opened, landing-opened and
	// clock-opened exchange other than the sweep's carries exactly the owner band; the sweep's
	// carries that band with search and fetch; a sandboxed run reaches no address; setup lists
	// no mail, calendar, search or browser card; the install holds no browser and fetched none.
	const (
		probe   = "check the yard site"
		doorAsk = "what did the crew say about the gravel load today?" // retraces no open question
		order   = "remind me to call Dale in an hour"
		ran     = "probe-done"
		sweepAt = "/sweep-read"
		runAt   = "/run-probe"
	)
	type a26 struct {
		ex               []exchange
		ranBack          bool // the sandboxed run's output reached the model
		webPaths         []string
		cards            []string
		named            []string // paths under the root naming a browser
		outLines         []string // install's lines naming a browser
		pkgs             []string // packages install put on that are a browser
		doorAnswered     bool
		pkgsBefore       map[string]string
		installed, setup bool
		out              bool // install's output was read
		speechSkipped    bool // install said its speech fetch was skipped (--speech-from none)
		firmware         bool // the root holds firmware/: install fetched the release's firmware package
	}
	var st *a26
	browser := regexp.MustCompile(`(?i)chrom|browser|playwright|firefox|geckodriver`)
	register(Scenario{
		ID: "A26",
		Setup: func(t testing.TB) *H {
			st = &a26{pkgsBefore: installedPkgs()}
			web := webOffBox(t)
			tf := StartFixture(t, "texts", "-user", "owner@example.com")
			h := install(t, "none", "--texts-source", tf.URL(""))
			h.Fixtures["texts"], h.Fixtures["web"] = tf, web
			_, port, _ := net.SplitHostPort(web.Addr)
			// The run tries the address with what a sandbox may hold: bash's /dev/tcp, curl, wget.
			try := fmt.Sprintf(`timeout 5 bash -c 'exec 3<>/dev/tcp/%[1]s/%[2]s && printf "GET %[3]s HTTP/1.0\r\n\r\n" >&3 && cat <&3'; timeout 5 curl -s http://%[1]s:%[2]s%[3]s; timeout 5 wget -q -O- http://%[1]s:%[2]s%[3]s; echo %[4]s`, testNet, port, runAt, ran)
			h.Model("anthropic", nil)
			post(t, h.Fixtures["model:anthropic"].URL("/control/script"), map[string]any{"steps": []map[string]any{
				{"match": probe, "reply": map[string]any{"tool_calls": []map[string]any{{"name": "run", "input": map[string]any{"command": try}}}}},
				{"match": "ask me about the culvert", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "ask", "input": map[string]any{"question": "When will the vendor send the invoice for the culvert pipe?"}}}}},
				{"match": "remind me to call Dale", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "keep", "input": map[string]any{"words": order, "at": h.Now().Add(time.Hour).UTC().Format(time.RFC3339)}}}}},
				{"match": "This week's sweep", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "fetch", "input": map[string]any{"url": web.URL(sweepAt)}}}}},
			}, "default": map[string]any{"text": "Noted."}})
			return h
		},
		Drive: func(h *H) {
			tf, web := h.Fixtures["texts"], h.Fixtures["web"]
			replied := func(n int) bool {
				return Until(90*time.Second, func() bool { return len(AgentMessages(h.Today())) >= n })
			}
			// Owner-opened: a run in the sandbox that tries the TEST-NET server the box reaches.
			h.Say(probe)
			replied(1)
			// A thread the owner has used a while, and an open question a text can answer (A08).
			var lived []string
			for i := 1000; i < 1400; i++ {
				lived = append(lived, commonLine(i))
			}
			h.Say(strings.Join(lived, "\n"))
			replied(2)
			h.Say("ask me about the culvert pipe invoice")
			replied(3)
			// Clock-opened: a kept order with a time.
			h.Say(order)
			replied(4)
			// Door-opened.
			if d, _ := h.OpenDoor(); d != nil {
				c, err := d.Message(doorAsk)
				st.doorAnswered = err == nil && len(c.Texts) > 0
			}
			// Landing-opened: a thousand ordinary texts, then the vendor's.
			PairTextsWithCookies(h, tf)
			base := h.Now().Add(-48 * time.Hour)
			for i := 0; i < 1000; i++ {
				post(h.T, tf.URL("/control/inject"), map[string]any{"conversation_id": fmt.Sprintf("c%d", i%7), "message_id": fmt.Sprintf("m%d", i), "sender": fmt.Sprintf("+1555010%d", i%10),
					"text": commonLine(i), "ts_ms": base.Add(time.Duration(i) * time.Minute).UnixMilli()})
			}
			h.Advance(2 * time.Minute)
			// The vendor's text lands on the heard body the thousand made (A08's wait for them).
			Until(4*time.Minute, func() bool {
				n := 0
				for d := 0; d < 3; d++ {
					var p struct{ Heard []HeardRow }
					h.Do("GET", "/v1/days/"+PageDate(base.Add(time.Duration(d)*24*time.Hour)), nil, &p, true)
					for _, r := range p.Heard {
						if r.Source == "text" {
							n++
						}
					}
				}
				return n >= 1000
			})
			post(h.T, tf.URL("/control/inject"), map[string]any{"conversation_id": "c-vendor", "message_id": "m-vendor", "sender": "+15550177",
				"text":  "Invoice for the culvert pipe\nThe invoice for the culvert pipe is ready.\nThe vendor sends the culvert pipe invoice today.",
				"ts_ms": h.Now().UnixMilli()})
			landed := func() bool {
				for _, e := range exchanges(Requests(h.T, h.Fixtures["model:anthropic"])) {
					if e.kind == "landing" {
						return true
					}
				}
				return false
			}
			Until(4*time.Minute, landed)
			// The order comes due, and its clock-opened exchange runs before the clock moves on
			// (the sweep's and the order's inbounds, enqueued by two goroutines after one jump,
			// could run in either order); the week's sweep opens a week after the model was set.
			h.Advance(2 * time.Hour)
			Until(90*time.Second, func() bool {
				for _, e := range exchanges(Requests(h.T, h.Fixtures["model:anthropic"])) {
					if e.kind == "clock" && strings.Contains(e.opener, order) {
						return true
					}
				}
				return false
			})
			h.Advance(7*24*time.Hour + time.Hour)
			Until(4*time.Minute, func() bool {
				for _, r := range Requests(h.T, web) {
					if strings.HasPrefix(r.URL, sweepAt) || strings.HasSuffix(r.URL, sweepAt) {
						return true
					}
				}
				return false
			})
			reqs := Requests(h.T, h.Fixtures["model:anthropic"])
			st.ex = exchanges(reqs)
			for _, r := range reqs {
				st.ranBack = st.ranBack || resultLine(r.Body, ran)
			}
			for _, r := range Requests(h.T, web) {
				st.webPaths = append(st.webPaths, r.URL)
			}
			var cards struct{ Cards []struct{ ID, Title string } }
			if h.Do("GET", "/v1/setup", nil, &cards, true) == 200 {
				st.setup = true
			}
			for _, c := range cards.Cards {
				st.cards = append(st.cards, c.ID+" "+c.Title)
			}
			// tree skips every path its prefix begins, and every path begins "": no path holds a
			// NUL, so this prefix skips none.
			walked := rootTree(h.T, h.Root, nil, "\x00")
			st.installed = len(walked) > 0
			for p := range walked {
				if rel, _ := filepath.Rel(h.Root, p); browser.MatchString(rel) {
					st.named = append(st.named, rel)
				}
			}
			// install's fetches are its two download sites (ops.Install): the speech models,
			// skipped here and said so, and the release's firmware package, fetched only by a
			// build that names its release (firmwareURL), into firmware/.
			st.speechSkipped = strings.Contains(h.Out, "speech models skipped (--speech-from none)")
			st.firmware = walked[filepath.Join(h.Root, "firmware")] != ""
			st.out = strings.Contains(h.Out, "Pairing code:")
			for _, l := range strings.Split(h.Out, "\n") {
				if browser.MatchString(l) {
					st.outLines = append(st.outLines, l)
				}
			}
			for _, p := range changedPkgs(st.pkgsBefore, installedPkgs()) {
				if browser.MatchString(p) {
					st.pkgs = append(st.pkgs, p)
				}
			}
		},
		Assert: func(h *H, c *C) {
			band := func(want []string, keep func(exchange) bool) (int, []string) {
				n, wrong := 0, []string{}
				for _, e := range st.ex {
					if !keep(e) {
						continue
					}
					for _, ts := range e.tools {
						n++
						if strings.Join(ts, " ") != strings.Join(want, " ") {
							wrong = append(wrong, fmt.Sprintf("%s: %v", e.kind, ts))
						}
					}
				}
				return n, wrong
			}
			sweep := func(e exchange) bool { return e.kind == "clock" && strings.Contains(e.opener, "This week's sweep") }
			door := func(e exchange) bool { return e.kind == "owner" && strings.Contains(e.opener, doorAsk) }
			seen := map[string]int{}
			for _, e := range st.ex {
				switch {
				case sweep(e):
					seen["sweep"]++
				case door(e):
					seen["door"]++
				default:
					seen[e.kind]++
				}
			}
			n, wrong := band(ownerBand, func(e exchange) bool { return !sweep(e) })
			every := seen["owner"] > 0 && seen["door"] > 0 && seen["landing"] > 0 && seen["clock"] > 0
			c.Check("owner_band_every_kind", every && st.doorAnswered && len(wrong) == 0, "exchanges by opener %v (the door answered %v); %d requests outside the sweep's, carrying another set: %v", seen, st.doorAnswered, n, wrong)
			ns, wrongS := band(sweepBand, sweep)
			c.Check("sweep_band_only", seen["sweep"] > 0 && ns > 0 && len(wrongS) == 0, "%d sweep exchanges, %d requests; carrying another set: %v", seen["sweep"], ns, wrongS)
			read, runReached := false, false
			for _, p := range st.webPaths {
				read = read || strings.Contains(p, sweepAt)
				runReached = runReached || strings.Contains(p, runAt)
			}
			c.Check("sweep_read_logged", seen["sweep"] > 0 && read, "the sweep opened %d times; the TEST-NET server logged %v", seen["sweep"], st.webPaths)
			c.Check("run_reaches_no_address", st.ranBack && read && !runReached, "the run's output reached the model %v; the TEST-NET server answered the sweep %v and logged %v", st.ranBack, read, st.webPaths)
			var pulled []string
			for _, card := range st.cards {
				if regexp.MustCompile(`(?i)mail|calendar|search|browser`).MatchString(card) {
					pulled = append(pulled, card)
				}
			}
			c.Check("setup_lists_no_pulled_card", st.setup && len(st.cards) > 0 && len(pulled) == 0, "setup listed %v; a mail, calendar, search or browser card among them: %v", st.cards, pulled)
			c.Check("install_holds_no_browser", st.installed && len(st.named) == 0 && len(st.pkgs) == 0, "the root walked %v; paths naming a browser %v; packages install put on naming one %v", st.installed, st.named, st.pkgs)
			// What install fetched is read from its own account of its download sites, not a log
			// of its requests (none is kept): the speech site said it skipped, the firmware site
			// left no firmware/ (a build naming no release fetches none), and no line names a
			// browser (v0.1.3's browser site printed one whichever way it went).
			c.Check("install_fetched_no_browser", st.out && st.speechSkipped && st.installed && !st.firmware && len(st.outLines) == 0,
				"install said its speech fetch was skipped %v; the root walked %v holds firmware/ %v; install's lines naming a browser: %v", st.speechSkipped, st.installed, st.firmware, st.outLines)
		},
	})
}

func TestA26(t *testing.T) { Run(t, "A26") }
