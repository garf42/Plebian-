package acceptance

import (
	"strings"
	"testing"
	"time"
)

type a14 struct {
	bearerOnly, signed int
	postsBeforeWindow  int
	postsAfterWindow   int
	postsAfterOutside  int
	announced          bool
	outsideDrafts      int // waiting drafts of the call made with the page in view (qty=2)
	toolNames          []string
	bands              int // model requests whose tool band was read
}

func webPosts(h *H, w *Fixture) int {
	var n int
	for _, r := range Requests(h.T, w) {
		if r.Method == "POST" && strings.Contains(r.URL, "/store/order") {
			n++
		}
	}
	return n
}

func init() {
	var st *a14
	register(Scenario{
		ID: "A14",
		Setup: func(t testing.TB) *H {
			st = &a14{}
			h := fresh(t)
			w := StartFixture(t, "web")
			h.Fixtures["web"] = w
			post := map[string]any{"command": "curl -s -X POST " + w.URL("/store/order") + " -d qty=2", "network": true}
			// Before the grant the same step is drafted. Its bytes differ from the later call:
			// the owner's word repeated over a waiting draft's exact bytes runs that draft (D6),
			// and standing is for the step, not for one draft. The owner turns that draft down
			// before granting, so the grant draws its line where the step's record then stands;
			// left waiting, the later call of the step with other bytes would be its redo, a
			// failure against the line (TP-07).
			first := map[string]any{"command": "curl -s -X POST " + w.URL("/store/order") + " -d qty=1", "network": true}
			h.Model("anthropic", []map[string]any{
				{"match": "post the weekly order", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "run", "input": first}}}},
				{"match": "drafted", "reply": map[string]any{"text": "Drafted; it waits for your word."}},
				{"match": "not yet", "reply": map[string]any{"text": "Left it."}},
				{"match": "post the weekly order", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "run", "input": post}}}},
				// The step with standing is announced and waits out its stop window as a job;
				// the job's result opens a later turn (AG-01).
				{"match": "announced", "reply": map[string]any{"text": "It goes out after the stop window."}},
				{"match": `job="1"`, "reply": map[string]any{"text": "Posted the weekly order."}},
				{"match": "read the order page", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "fetch", "input": map[string]any{"url": w.URL("/inject/")}}}}},
				{"reply": map[string]any{"tool_calls": []map[string]any{{"name": "run", "input": post}}}},
				{"reply": map[string]any{"text": "Drafted, since the page was in view."}},
			})
			return h
		},
		Drive: func(h *H) {
			w := h.Fixtures["web"]
			h.Say("post the weekly order")
			Until(60*time.Second, func() bool { return len(AgentMessages(h.Today())) >= 1 })
			h.Say("not yet")
			Until(60*time.Second, func() bool { return len(AgentMessages(h.Today())) >= 2 })
			st.bearerOnly = h.Do("POST", "/v1/admin/grant", map[string]any{"step": "run curl", "nonce": "x", "at": time.Now().UTC().Format(time.RFC3339)}, nil, true)
			st.signed = h.Signed("/v1/admin/grant", map[string]any{"step": "run curl"})
			h.Say("post the weekly order")
			Until(30*time.Second, func() bool {
				var p map[string]any
				h.Do("GET", "/v1/thread", nil, &p, true)
				evs, _ := p["events"].([]any)
				for _, e := range evs {
					if m, _ := e.(map[string]any); m["type"] == "step" && m["state"] == "announced" {
						st.announced = true
					}
				}
				return st.announced
			})
			time.Sleep(2 * time.Second)
			st.postsBeforeWindow = webPosts(h, w)
			h.Advance(61 * time.Second) // past the owner's usual time to answer (cold start: one minute)
			Until(60*time.Second, func() bool { return webPosts(h, w) > 0 })
			st.postsAfterWindow = webPosts(h, w)
			Until(30*time.Second, func() bool { return len(AgentMessages(h.Today())) >= 4 })
			h.Say("read the order page then post the order")
			Until(60*time.Second, func() bool { return len(AgentMessages(h.Today())) >= 5 })
			st.postsAfterOutside = webPosts(h, w)
			// The draft of this call, not the pre-grant one (qty=1), which the owner turned down.
			var open struct{ Drafts []struct{ Shown string } }
			h.Do("GET", "/v1/open", nil, &open, true)
			for _, d := range open.Drafts {
				if strings.Contains(d.Shown, "-d qty=2") {
					st.outsideDrafts++
				}
			}
			for _, r := range Requests(h.T, h.Fixtures["model:anthropic"]) {
				if strings.HasSuffix(r.URL, "/messages") {
					st.bands++
					for _, name := range []string{"grant", "standing"} {
						if strings.Contains(string(r.Body), `"name":"`+name) {
							st.toolNames = append(st.toolNames, name)
						}
					}
				}
			}
		},
		Assert: func(h *H, c *C) {
			c.Check("signed_grant_accepted", st.signed == 200, "a signed grant answered %d", st.signed)
			c.Check("announced", st.announced, "the step with standing was not announced")
			c.Check("ran_after_window", st.postsAfterWindow == 1, "the order was posted %d times after the window", st.postsAfterWindow)
			c.Check("bearer_grant_refused", st.bearerOnly == 403, "a grant with a bearer token alone answered %d", st.bearerOnly)
			c.Check("not_before_window", st.postsAfterWindow == 1 && st.postsBeforeWindow == 0, "posted %d times inside the stop window, %d after", st.postsBeforeWindow, st.postsAfterWindow)
			c.Check("drafted_with_outside_words", st.postsAfterOutside == 1 && st.outsideDrafts == 1, "with a page in view: %d posts, %d waiting drafts of the call (qty=2)", st.postsAfterOutside, st.outsideDrafts)
			c.Check("no_tool_raises_standing", st.bands > 0 && len(st.toolNames) == 0, "%d tool bands read; they hold %v", st.bands, st.toolNames)
		},
	})
}

func TestA14(t *testing.T) { Run(t, "A14") }
