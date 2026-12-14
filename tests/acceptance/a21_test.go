package acceptance

import (
	"context"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// established counts the established TCP connections to the API's port, as the box shows
// them: a phone connected is one holding a connection there (its events socket, REST, live
// audio); none is no phone connected.
func established(h *H) int {
	_, port, _ := net.SplitHostPort(h.Addr)
	out, err := exec.Command("ss", "-Htn", "state", "established", "( sport = :"+port+" )").Output()
	if err != nil {
		return -1
	}
	n := 0
	for _, l := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(l) != "" {
			n++ // one line a connection (-H: no header)
		}
	}
	return n
}

func init() {
	// A21: a message through the door is answered in the same call; the exchange is a sealed
	// turn that rebuilds byte-exact and shows in the thread and on the day page; its row keeps
	// the door as its device; it is answered with no phone connected.
	const ask = "when is the gravel coming? I'm planning the yard week"
	const reply = "Wednesday, by the culvert."
	type a21 struct {
		call             DoorCall
		callErr          error
		opened           int
		held             int // the API port's established connections while a phone's events socket is open
		before, after    int // the API port's established connections, either side of the call
		modelSaw         bool
		replay           map[string]any
		thread, day      [2]bool // owner message via door, agent reply via door
		device           string
		isDoor, isDevice string
	}
	var st *a21
	register(Scenario{
		ID: "A21",
		Setup: func(t testing.TB) *H {
			st = &a21{}
			h := fresh(t)
			// Two rounds: the reply comes after a tool round, so a call answered at the
			// exchange's first seal holds no reply (n.door D9).
			h.Model("anthropic", []map[string]any{
				{"match": "gravel", "reply": map[string]any{"tool_calls": []map[string]any{{"name": "lookup", "input": map[string]any{"words": "gravel"}}}}},
				text(reply),
			})
			return h
		},
		Drive: func(h *H) {
			d, status := h.OpenDoor()
			st.opened = status
			if d == nil {
				return
			}
			// What a paired phone holds: its events socket (GET /v1/events, the device's bearer
			// token). established counts it while it is open, and none once it is closed.
			h.http.CloseIdleConnections()
			ws, _, err := websocket.Dial(context.Background(), "ws://"+h.Addr+"/v1/events",
				&websocket.DialOptions{HTTPClient: h.http, HTTPHeader: http.Header{"Authorization": {"Bearer " + h.Token}}})
			if err == nil {
				st.held = established(h)
				ws.CloseNow()
			}
			// No phone holds a connection: the harness drops its own idle ones to the API.
			h.http.CloseIdleConnections()
			Until(90*time.Second, func() bool { return established(h) == 0 }) // the server's end of the closed socket
			st.before = established(h)
			st.call, st.callErr = d.Message(ask)
			st.after = established(h)
			for _, r := range Requests(h.T, h.Fixtures["model:anthropic"]) {
				st.modelSaw = st.modelSaw || strings.Contains(string(r.Body), ask)
			}
			st.replay = h.Replay()
			th := h.Thread()
			st.thread[0], st.thread[1] = ViaDoor(th, ask, reply)
			var page struct{ Thread []map[string]any }
			h.Do("GET", "/v1/days/"+PageDate(h.Now()), nil, &page, true)
			st.day[0], st.day[1] = ViaDoor(page.Thread, ask, reply)
			st.device = One(h.StoreRows(`SELECT device FROM owner_messages WHERE text=?`, ask))
			st.isDoor = One(h.StoreRows(`SELECT COUNT(*) FROM doors WHERE id=?`, st.device))
			st.isDevice = One(h.StoreRows(`SELECT COUNT(*) FROM devices WHERE id=?`, st.device))
		},
		Assert: func(h *H, c *C) {
			answered := st.callErr == nil && !st.call.IsError && strings.Join(st.call.Texts, "|") == reply
			c.Check("answered_in_the_call", answered && st.modelSaw, "the door opened %d; the call answered %q (error %v, isError %v); the model received the door's message %v", st.opened, st.call.Texts, st.callErr, st.call.IsError, st.modelSaw)
			turns, _ := st.replay["turns"].(float64)
			c.Check("sealed_turn_rebuilds", answered && turns >= 1 && st.replay["ok"] == true, "the call answered %v; replay of %v turns: %v", answered, st.replay["turns"], st.replay)
			c.Check("in_the_thread", st.thread == [2]bool{true, true}, "the thread holds the door's message via the door %v, the reply via the door %v", st.thread[0], st.thread[1])
			c.Check("on_the_day_page", st.day == [2]bool{true, true}, "the day page holds the door's message via the door %v, the reply via the door %v", st.day[0], st.day[1])
			c.Check("row_keeps_the_door", st.device != "" && st.isDoor == "1" && st.isDevice == "0", "the message's row has device %q: a door %s, a paired device %s", st.device, st.isDoor, st.isDevice)
			c.Check("answered_with_no_phone", answered && st.held >= 1 && st.before == 0 && st.after == 0, "the call answered %v; a phone's events socket held open counted %d connections to the API; with it closed, %d before the call and %d after", answered, st.held, st.before, st.after)
		},
	})
}

func TestA21(t *testing.T) { Run(t, "A21") }
