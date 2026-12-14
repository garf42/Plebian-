package acceptance

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// TestDoorClientSpeaksAsConnector (n.proof D101): the door client A21–A26 drive the door with
// speaks as Claude's custom connector does: every request a POST to /mcp with the bearer token
// and Accept: application/json, text/event-stream; initialize and its initialized notification
// before tools/list or tools/call; no session id, even one the server sends; no GET. The
// server here answers as a stateful one would (it issues a session id) and as the door does
// (event streams, a progress notification before a result), so a client that echoes the id,
// skips initialize or reads the first event as the result is seen. Runs without a box.
func TestDoorClientSpeaksAsConnector(t *testing.T) {
	type seen struct {
		method, path, auth, accept, session, version, rpc string
	}
	var mu sync.Mutex
	var got []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m struct {
			ID     json.RawMessage
			Method string
		}
		json.Unmarshal(b, &m)
		mu.Lock()
		got = append(got, seen{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Accept"), r.Header.Get("Mcp-Session-Id"), r.Header.Get("MCP-Protocol-Version"), m.Method})
		mu.Unlock()
		if m.ID == nil {
			w.WriteHeader(202)
			return
		}
		result := `{}`
		switch m.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "issued-by-a-stateful-server")
			result = `{"protocolVersion":"` + DoorRevision + `","capabilities":{"tools":{}},"serverInfo":{"name":"plebian","version":"1"}}`
		case "tools/list":
			result = `{"tools":[{"name":"message","inputSchema":{"type":"object"}}]}`
		case "tools/call":
			result = `{"content":[{"type":"text","text":"first"},{"type":"text","text":"second"}],"isError":false}`
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\",\"params\":{\"progressToken\":1,\"progress\":1}}\n\n")
		fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%s,\"result\":%s}\n\n", m.ID, result)
	}))
	defer srv.Close()
	d := &Door{URL: srv.URL + "/mcp", Token: "tok"}
	init, list, err := d.Connect()
	if err != nil || !strings.Contains(string(init), `"serverInfo"`) || !strings.Contains(string(list), `"message"`) {
		t.Fatalf("connect: %v\n%s\n%s", err, init, list)
	}
	call, err := d.Message("hello")
	if err != nil || strings.Join(call.Texts, "|") != "first|second" || call.IsError {
		t.Fatalf("message: %+v %v", call, err)
	}
	var rpcs []string
	for i, s := range got {
		rpcs = append(rpcs, s.rpc)
		if s.method != "POST" || s.path != "/mcp" || s.auth != "Bearer tok" || s.accept != DoorAccept || s.session != "" {
			t.Errorf("request %d (%s): %s %s, Authorization %q, Accept %q, Mcp-Session-Id %q", i, s.rpc, s.method, s.path, s.auth, s.accept, s.session)
		}
		if (s.rpc == "initialize") == (s.version != "") {
			t.Errorf("request %d (%s) carries MCP-Protocol-Version %q: after initialize every request names the revision, initialize none", i, s.rpc, s.version)
		}
	}
	if want := "initialize notifications/initialized tools/list initialize notifications/initialized tools/call"; strings.Join(rpcs, " ") != want {
		t.Errorf("the client sent %v, want %s", rpcs, want)
	}
}

// TestWireReadsNoResponseAsNothing: Wire, which A25 reads "no HTTP response at all" from,
// returns nothing for a connection the server aborts and for one refused, and every byte of
// an answer. Runs without a box.
func TestWireReadsNoResponseAsNothing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" {
			panic(http.ErrAbortHandler)
		}
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	if b := Wire(host, WireRequest(host, "POST", "/x", "", "{}")); len(b) != 0 {
		t.Errorf("an aborted request read as %q", b)
	}
	if b := Wire(host, WireRequest(host, "POST", "/mcp", "t", "{}")); !strings.HasPrefix(string(b), "HTTP/1.1 200") {
		t.Errorf("an answer read as %q", b)
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := ln.Addr().String()
	ln.Close()
	if b := Wire(closed, WireRequest(closed, "POST", "/mcp", "t", "{}")); len(b) != 0 {
		t.Errorf("a refused connection read as %q", b)
	}
}

// TestNoReadIsNoRows (n.proof D47): a store read root did not print whole is no read, never no
// rows. Runs without a box.
func TestNoReadIsNoRows(t *testing.T) {
	for _, c := range []struct {
		out string
		err error
	}{{"", errors.New("exit status 1")}, {"null", nil}, {"{}", nil}, {`{"Rows":[]}`, nil}, {"unable to open database file", nil}} {
		if r, err := rowsOf([]byte(c.out), c.err); err == nil {
			t.Errorf("root printed %q (%v), read as %v", c.out, c.err, r)
		}
	}
	if r, err := rowsOf([]byte(`{"Rows":[["d1"]],"Read":true}`), nil); err != nil || One(r, err) != "d1" {
		t.Errorf("one row read as %v, %v", r, err)
	}
}
