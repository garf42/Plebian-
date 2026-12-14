package acceptance

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/http"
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
	// revoke, not even what net/http answers by itself to a malformed first request, a request
	// without the token on a connection the token opened, or a malformed request on such a
	// connection after the door is revoked with its listener left up; no route of the app's API answers on the door's listener; the door's token reads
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
		netHTTPOwn                 map[string][]byte // a first request net/http would answer by itself, no token → what the door sent
		untokenedFirst             []byte            // the token's initialize answered on a connection
		untokenedThen              []byte            // what followed on it for a request without the token
		reopened                   int
		revokedFirst               []byte // the token's initialize answered on a connection kept across the next open
		revokedThen                []byte // what followed on it for a malformed request after that open
		newToken                   []byte // after that open, the new door's token on a connection of its own
		oldToken                   []byte // after that open, the token it replaced on a connection of its own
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
			st.netHTTPOwn = map[string][]byte{}
			for name, req := range netHTTPAnswers(addr, "") {
				st.netHTTPOwn[name] = Wire(addr, req)
			}
			kc := keptAlive(addr, d.Token)
			st.untokenedFirst = kc.first
			st.untokenedThen = kc.then(WireRequest(addr, "POST", "/mcp", "", DoorInitialize))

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

			// A revoke that leaves the listener up (the door opened again from the phone): a
			// connection the revoked token opened gets nothing after it, not even what net/http
			// answers by itself to a malformed request.
			addr = DoorAddr(d.URL)
			kc = keptAlive(addr, d.Token)
			st.revokedFirst = kc.first
			d2, reopened := h.OpenDoor()
			st.reopened = reopened
			st.revokedThen = kc.then(netHTTPAnswers(addr, d.Token)["another Expect"])
			// The same revoke on connections of their own: the token that replaced the revoked
			// one answers on the listener, the revoked one gets nothing (n.door D14).
			if d2 != nil {
				st.newToken = Wire(addr, WireRequest(addr, "POST", "/mcp", d2.Token, DoorInitialize))
				st.oldToken = Wire(addr, WireRequest(addr, "POST", "/mcp", d.Token, DoorInitialize))
			}

			st.closed = h.Signed("/v1/admin/door", map[string]any{"door": "close"})
			st.afterRevoke = Wire(addr, WireRequest(addr, "POST", "/mcp", d.Token, DoorInitialize))
			if d2 != nil {
				st.afterRevoke = append(st.afterRevoke, Wire(addr, WireRequest(addr, "POST", "/mcp", d2.Token, DoorInitialize))...)
			}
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
			c.Check("nothing_net_http_answers_itself", answers && len(st.netHTTPOwn) == 5 && len(sent(st.netHTTPOwn)) == 0, "the token answered %v; probed %d first requests net/http answers by itself, the door sent %v", answers, len(st.netHTTPOwn), sent(st.netHTTPOwn))
			// The handler's own refusal: the gate let the connection through on the token's
			// request, so the request without it reaches the handler (n.door D2).
			c.Check("nothing_untokened_on_token_connection", answers && bytes.HasPrefix(st.untokenedFirst, []byte("HTTP/1.1 200")) && len(st.untokenedThen) == 0, "the token answered %v; its initialize on a kept-alive connection answered %q, then a request without the token got %q", answers, head(st.untokenedFirst), head(st.untokenedThen))
			c.Check("nothing_on_revoked_connection", answers && st.reopened == 200 && bytes.HasPrefix(st.revokedFirst, []byte("HTTP/1.1 200")) && len(st.revokedThen) == 0, "the token answered %v; on a connection it opened, its initialize answered %q; opened again %d; then a malformed request on that connection got %q", answers, head(st.revokedFirst), st.reopened, head(st.revokedThen))
			c.Check("nothing_for_replaced_token", answers && st.reopened == 200 && bytes.HasPrefix(st.newToken, []byte("HTTP/1.1 200")) && len(st.oldToken) == 0, "the token answered %v; opened again %d; the new door's token answered %q on a connection of its own; the token it replaced then got %q", answers, st.reopened, head(st.newToken), head(st.oldToken))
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

// netHTTPAnswers are first requests Go's HTTP server answers by itself, before any handler
// runs, each carrying bearer (none when ""): 417 to another Expect, 501 to a transfer coding it
// does not take, 400 to a header name it cannot parse, 505 to another HTTP version, 431 to a
// head past its bound (http.DefaultMaxHeaderBytes).
func netHTTPAnswers(host, bearer string) map[string]string {
	auth := ""
	if bearer != "" {
		auth = "Authorization: Bearer " + bearer + "\r\n"
	}
	return map[string]string{
		"another Expect":        strings.Replace(WireRequest(host, "POST", "/mcp", bearer, DoorInitialize), "\r\n\r\n", "\r\nExpect: something\r\n\r\n", 1),
		"a transfer coding":     "POST /mcp HTTP/1.1\r\nHost: " + host + "\r\n" + auth + "Transfer-Encoding: gzip, chunked\r\nConnection: close\r\n\r\n0\r\n\r\n",
		"a bad header name":     "POST /mcp HTTP/1.1\r\nHost: " + host + "\r\n" + auth + "Bad Name: x\r\nConnection: close\r\n\r\n",
		"another HTTP version":  "POST /mcp HTTP/3.0\r\nHost: " + host + "\r\n" + auth + "Connection: close\r\n\r\n",
		"a head past the bound": "POST /mcp HTTP/1.1\r\nHost: " + host + "\r\n" + auth + "X: " + strings.Repeat("a", 2*http.DefaultMaxHeaderBytes) + "\r\nConnection: close\r\n\r\n",
	}
}

// kept is a connection kept alive past its first answer, as Wire's is not.
type kept struct {
	c     net.Conn
	br    *bufio.Reader
	first []byte // the first answer as sent, head and body ("" for none)
}

// keptAlive sends WireRequest's initialize with bearer to addr, kept alive (no Connection:
// close), and reads its one answer.
func keptAlive(addr, bearer string) *kept {
	k := &kept{}
	c, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return k
	}
	k.c, k.br = c, bufio.NewReader(c)
	c.SetDeadline(time.Now().Add(10 * time.Second))
	io.WriteString(c, strings.Replace(WireRequest(addr, "POST", "/mcp", bearer, DoorInitialize), "Connection: close\r\n", "", 1))
	var raw bytes.Buffer
	r, err := http.ReadResponse(bufio.NewReader(io.TeeReader(k.br, &raw)), nil)
	if err != nil {
		return k
	}
	io.Copy(io.Discard, r.Body)
	r.Body.Close()
	k.first = raw.Bytes()
	return k
}

// then sends req on the kept connection and returns every byte the server sent after the
// first answer until it closed the connection or the deadline passed, then closes it.
func (k *kept) then(req string) []byte {
	if k.c == nil {
		return []byte("no connection")
	}
	defer k.c.Close()
	k.c.SetDeadline(time.Now().Add(10 * time.Second))
	go io.WriteString(k.c, req) // a server that closes before reading it all fails the write
	b, _ := io.ReadAll(k.br)
	return b
}

// head is the first line of what a server sent, for a check's message.
func head(b []byte) string {
	l, _, _ := strings.Cut(string(b), "\r\n")
	return l
}

func TestA25(t *testing.T) { Run(t, "A25") }
