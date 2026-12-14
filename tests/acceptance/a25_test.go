package acceptance

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"fmt"
	"os/user"
	"strings"
	"testing"
	"time"
)

// apiRoutes is every route of the app's API (server/api's Handler, one request for each of
// its patterns), each as a request a client could send: the routes A02 guards, the two that
// need no token, the signed admin actions, and the patterns A02's list leaves out.
func apiRoutes() []struct{ method, path, body string } {
	r := append([]struct{ method, path, body string }{}, guarded...)
	return append(r,
		struct{ method, path, body string }{"GET", "/v1/version", ""},
		struct{ method, path, body string }{"POST", "/v1/pair", `{"code":"x","public_key":"x","name":"x"}`},
		struct{ method, path, body string }{"POST", "/v1/admin/door", `{"door":"close","nonce":"1","at":"2026-11-27T10:00:00Z"}`},
		struct{ method, path, body string }{"POST", "/v1/admin/deploy", `{"candidate":"x","nonce":"1","at":"2026-11-27T10:00:00Z"}`},
		struct{ method, path, body string }{"GET", "/v1/taps/x", ""},
		struct{ method, path, body string }{"PATCH", "/v1/taps/x", `{"title":"x"}`},
		struct{ method, path, body string }{"GET", "/v1/audio/live?codec=21", ""},
		struct{ method, path, body string }{"GET", "/v1/firmware", ""},
		struct{ method, path, body string }{"GET", "/v1/firmware/images/0", ""},
	)
}

// restartServer restarts the server's own service as its account's manager does.
func restartServer(h *H) error {
	u, err := user.Lookup("plebian")
	if err != nil {
		return err
	}
	out, err := sudo("runuser", "-u", "plebian", "--", "env", "XDG_RUNTIME_DIR=/run/user/"+u.Uid, "systemctl", "--user", "restart", "plebian.service").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}

func init() {
	// A25: the door answers nothing without the token, on any other path or method, or after
	// revoke; no route of the app's API answers on the door's listener; the door's token reads
	// nothing on the API and a device token nothing on the door; opening and closing need a
	// device-key signature; after a restart, an update and a deploy the same token is answered
	// and initialize and tools/list are byte-identical.
	type a25 struct {
		opened                     int
		init, list                 []byte
		connectErr                 error
		authorised                 []byte            // the raw initialize, with the token, on POST /mcp
		noToken                    map[string][]byte // "none" / "wrong" → what the door sent
		otherWays                  map[string][]byte // method path → what the door sent, the token given
		apiOnDoor                  map[string][]byte // bearer kind, method path → what the door's listener sent
		doorTokenOnAPI             map[string][2]int // method path → status, body length
		deviceOnDoor               []byte
		unsignedOpen, unsignedShut int
		wrongKeyOpen, wrongKeyShut int
		answersAfterUnsigned       bool
		again                      map[string][2][]byte // restart / update / deploy → initialize, tools/list
		againErr                   map[string]string
		closed                     int
		afterRevoke                []byte
		afterRevokeURL             string
		card                       string
	}
	var st *a25
	register(Scenario{
		ID:    "A25",
		Setup: func(t testing.TB) *H { st = &a25{}; return fresh(t) },
		Drive: func(h *H) {
			st.noToken, st.otherWays, st.apiOnDoor = map[string][]byte{}, map[string][]byte{}, map[string][]byte{}
			st.doorTokenOnAPI, st.again, st.againErr = map[string][2]int{}, map[string][2][]byte{}, map[string]string{}
			d, status := h.OpenDoor()
			st.opened = status
			if d == nil {
				return
			}
			st.init, st.list, st.connectErr = d.Connect()
			addr := DoorAddr(d.URL)
			st.authorised = Wire(addr, WireRequest(addr, "POST", "/mcp", d.Token, DoorInitialize))
			st.noToken["none"] = Wire(addr, WireRequest(addr, "POST", "/mcp", "", DoorInitialize))
			st.noToken["wrong"] = Wire(addr, WireRequest(addr, "POST", "/mcp", h.Token+"x", DoorInitialize))
			for _, m := range []string{"GET", "PUT", "DELETE", "PATCH", "OPTIONS", "HEAD"} {
				st.otherWays[m+" /mcp"] = Wire(addr, WireRequest(addr, m, "/mcp", d.Token, ""))
			}
			for _, p := range []string{"/", "/mcp/", "/mcp/x", "/sse", "/messages", "/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server"} {
				st.otherWays["POST "+p] = Wire(addr, WireRequest(addr, "POST", p, d.Token, DoorInitialize))
			}
			for _, e := range apiRoutes() {
				for kind, tok := range map[string]string{"device": h.Token, "door": d.Token, "none": ""} {
					st.apiOnDoor[kind+" "+e.method+" "+e.path] = Wire(addr, WireRequest(addr, e.method, e.path, tok, e.body))
				}
				st.doorTokenOnAPI[e.method+" "+e.path] = apiStatus(h, e.method, e.path, d.Token, e.body)
			}
			st.deviceOnDoor = Wire(addr, WireRequest(addr, "POST", "/mcp", h.Token, DoorInitialize))

			// Unsigned (the device's bearer alone) and signed by a key no device holds.
			saved := h.Token
			unsigned := func(act string) int {
				return apiStatus(h, "POST", "/v1/admin/door", saved, `{"door":"`+act+`","nonce":"`+fmt.Sprint(time.Now().UnixNano())+`","at":"`+time.Now().UTC().Format(time.RFC3339)+`"}`)[0]
			}
			st.unsignedOpen, st.unsignedShut = unsigned("open"), unsigned("close")
			other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			st.wrongKeyOpen = h.SignedWith(other, "/v1/admin/door", map[string]any{"door": "open"})
			st.wrongKeyShut = h.SignedWith(other, "/v1/admin/door", map[string]any{"door": "close"})
			_, _, err := d.Connect()
			st.answersAfterUnsigned = err == nil

			same := func(name string, step func() error) {
				if err := step(); err != nil {
					st.againErr[name] = err.Error()
					return
				}
				if !h.Reconnect(2*time.Minute) || !h.Follow(d, 2*time.Minute) {
					st.againErr[name] = "the API or the door did not come back"
					return
				}
				i, l, err := d.Connect()
				if err != nil {
					st.againErr[name] = err.Error()
					return
				}
				st.again[name] = [2][]byte{i, l}
			}
			same("restart", func() error { return restartServer(h) })
			same("update", func() error {
				out, err := sudo(Artifact(h.T), "update", "--root", h.Root, "--speech-from", "none").CombinedOutput()
				if err != nil {
					return fmt.Errorf("%v: %s", err, out)
				}
				return nil
			})
			same("deploy", func() error {
				if st := h.Signed("/v1/admin/deploy", map[string]any{"candidate": candidate(h.T, fmt.Sprintf("a25 %d", time.Now().UnixNano()), false)}); st != 200 {
					return fmt.Errorf("deploy answered %d", st)
				}
				var s string
				Until(4*time.Minute, func() bool {
					h.Reconnect(5 * time.Second)
					s = h.updatesStatus()
					return strings.HasPrefix(s, "deployed")
				})
				if !strings.HasPrefix(s, "deployed") {
					return fmt.Errorf("updates card %q", s)
				}
				return nil
			})

			addr = DoorAddr(d.URL)
			st.closed = h.Signed("/v1/admin/door", map[string]any{"door": "close"})
			st.afterRevoke = Wire(addr, WireRequest(addr, "POST", "/mcp", d.Token, DoorInitialize))
			st.afterRevokeURL = h.DoorURL()
			var cards struct{ Cards []struct{ ID, Status string } }
			h.Do("GET", "/v1/setup", nil, &cards, true)
			for _, c := range cards.Cards {
				if c.ID == "door" {
					st.card = c.Status
				}
			}
		},
		Assert: func(h *H, c *C) {
			// Each "nothing" below is read only where the door answered its token on the same
			// listener, so a door that answers nobody fails them all (n.door D2).
			answers := bytes.HasPrefix(st.authorised, []byte("HTTP/1.1 200")) && st.connectErr == nil && len(st.init) > 0 && len(st.list) > 0
			c.Check("door_answers_token", answers, "opened %d; the token's raw initialize answered %q; Connect: %v", st.opened, head(st.authorised), st.connectErr)
			sent := func(m map[string][]byte) []string {
				var s []string
				for k, b := range m {
					if len(b) > 0 {
						s = append(s, k+": "+head(b))
					}
				}
				return s
			}
			c.Check("nothing_without_token", answers && len(st.noToken) == 2 && len(sent(st.noToken)) == 0, "the token answered %v; without it the door sent %v", answers, sent(st.noToken))
			c.Check("nothing_other_path_or_method", answers && len(st.otherWays) == 13 && len(sent(st.otherWays)) == 0, "the token answered %v; probed %d other ways, answered %v", answers, len(st.otherWays), sent(st.otherWays))
			n := len(apiRoutes())
			c.Check("no_api_route_on_door", answers && len(st.apiOnDoor) == 3*n && len(sent(st.apiOnDoor)) == 0, "the token answered %v; probed %d of %d (route, bearer) on the door's listener, answered %v", answers, len(st.apiOnDoor), 3*n, sent(st.apiOnDoor))
			var read []string
			for k, v := range st.doorTokenOnAPI {
				if k == "GET /v1/version" || k == "POST /v1/pair" { // no token asked for: the door's grants nothing more
					continue
				}
				if v[0] != 401 || v[1] != 0 {
					read = append(read, fmt.Sprintf("%s %v", k, v))
				}
			}
			c.Check("door_token_reads_no_api", answers && len(st.doorTokenOnAPI) == n && len(read) == 0, "the door's token answered on its door %v; probed %d of %d API routes with it, answered %v", answers, len(st.doorTokenOnAPI), n, read)
			c.Check("device_token_nothing_on_door", answers && len(st.deviceOnDoor) == 0, "the token answered %v; the device's token on POST /mcp got %q", answers, head(st.deviceOnDoor))
			c.Check("open_close_need_signature", st.opened == 200 && st.unsignedOpen == 403 && st.unsignedShut == 403 && st.wrongKeyOpen == 403 && st.wrongKeyShut == 403 && st.answersAfterUnsigned && st.closed == 200,
				"signed open %d, signed close %d; unsigned open %d, close %d; signed by another key open %d, close %d; the door still answered after them %v", st.opened, st.closed, st.unsignedOpen, st.unsignedShut, st.wrongKeyOpen, st.wrongKeyShut, st.answersAfterUnsigned)
			re := st.again["restart"]
			c.Check("same_after_restart", answers && bytes.Equal(re[0], st.init) && bytes.Equal(re[1], st.list), "after the restart (%s): initialize %s (before %s), tools/list identical %v", st.againErr["restart"], re[0], st.init, bytes.Equal(re[1], st.list))
			up := st.again["update"]
			c.Check("same_after_update", answers && bytes.Equal(up[0], st.init) && bytes.Equal(up[1], st.list), "after the update (%s): initialize %s (before %s), tools/list identical %v", st.againErr["update"], up[0], st.init, bytes.Equal(up[1], st.list))
			de := st.again["deploy"]
			c.Check("same_after_deploy", answers && bytes.Equal(de[0], st.init) && bytes.Equal(de[1], st.list), "after the deploy (%s): initialize %s (before %s), tools/list identical %v", st.againErr["deploy"], de[0], st.init, bytes.Equal(de[1], st.list))
			c.Check("nothing_after_revoke", answers && st.closed == 200 && len(st.afterRevoke) == 0 && st.afterRevokeURL == "" && st.card == "not connected", "the token answered %v; close %d; the door then sent %q, the server wrote its URL %q, the card reads %q", answers, st.closed, head(st.afterRevoke), st.afterRevokeURL, st.card)
		},
	})
}

// apiStatus sends a request to the API with bearer (none when "") and returns its status and
// body length ({0,0} when it could not be sent).
func apiStatus(h *H, method, path, bearer, body string) [2]int {
	b := Wire(h.Addr, WireRequest(h.Addr, method, path, bearer, body))
	var status int
	fmt.Sscanf(string(b), "HTTP/1.1 %d", &status)
	i := bytes.Index(b, []byte("\r\n\r\n"))
	if i < 0 {
		return [2]int{status, 0}
	}
	rest := b[i+4:]
	if bytes.Contains(bytes.ToLower(b[:i]), []byte("transfer-encoding: chunked")) {
		rest = bytes.TrimSuffix(bytes.TrimPrefix(rest, []byte("0\r\n")), []byte("\r\n")) // an empty chunked body is its last chunk alone
	}
	return [2]int{status, len(rest)}
}

// head is the first line of what a server sent, for a check's message.
func head(b []byte) string {
	l, _, _ := strings.Cut(string(b), "\r\n")
	return l
}

func TestA25(t *testing.T) { Run(t, "A25") }
