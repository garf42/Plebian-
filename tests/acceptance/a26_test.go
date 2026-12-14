package acceptance

import (
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"regexp"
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
// routes, which the sweep's dialer lets through (it refuses only private, local and
// shared space). Bound on the box's loopback interface, a server on it is one only this box
// reaches: the sweep's read lands there, and a sandboxed run has no route to it.
const testNet = "192.0.2.1"

// bindTestNet puts testNet on lo for the test (n.proof D108), leaving it if the box had it.
func bindTestNet(t testing.TB) {
	out, err := sudo("ip", "addr", "add", testNet+"/32", "dev", "lo").CombinedOutput()
	if err != nil && !strings.Contains(string(out), "File exists") {
		t.Fatalf("binding %s on lo: %v %s", testNet, err, out)
	}
	if err == nil {
		t.Cleanup(func() { sudo("ip", "addr", "del", testNet+"/32", "dev", "lo").Run() })
	}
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
		doorAsk = "what did the vendor say about the culvert pipe?"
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
	}
	var st *a26
	browser := regexp.MustCompile(`(?i)chrom|browser|playwright|firefox|geckodriver`)
	register(Scenario{
		ID: "A26",
		Setup: func(t testing.TB) *H {
			st = &a26{pkgsBefore: installedPkgs()}
			bindTestNet(t)
			web := StartFixture(t, "web", "-addr", testNet+":0") // the later -addr wins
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
			// Owner-opened: a run in the sandbox that tries the box's own TEST-NET server.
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
			time.Sleep(30 * time.Second)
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
			// The order comes due; the week's sweep opens a week after the model was set.
			h.Advance(2 * time.Hour)
			time.Sleep(30 * time.Second)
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
				st.ranBack = st.ranBack || strings.Contains(string(r.Body), ran)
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
			walked := rootTree(h.T, h.Root, nil, "")
			st.installed = len(walked) > 0
			for p := range walked {
				if rel, _ := filepath.Rel(h.Root, p); browser.MatchString(rel) {
					st.named = append(st.named, rel)
				}
			}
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
			c.Check("install_fetched_no_browser", st.out && len(st.outLines) == 0, "install's lines naming a browser: %v", st.outLines)
		},
	})
}

func TestA26(t *testing.T) { Run(t, "A26") }
