package acceptance

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

// DoorRevision is the MCP revision the door client speaks. Claude's connector does not
// document which revision it negotiates; this is the newest the door serves that uses
// initialize (G297), and tests/door's golden pins every revision the door serves.
const DoorRevision = "2025-11-25"

// DoorAccept is the Accept header of every request a Streamable HTTP client sends (MCP
// 2025-03-26 and later, "Sending Messages to the Server").
const DoorAccept = "application/json, text/event-stream"

// Door is the door's client as Claude's custom connector is one (n.proof D101): every request
// a POST to the door's /mcp with the bearer token in Authorization and DoorAccept; initialize
// and its initialized notification before any other request; no session id ever sent (the
// door is stateless, and a client sends only an id the server issued); no GET stream.
type Door struct {
	URL, Token string
	HTTP       *http.Client
}

// DoorCall is a tools/call of message as the caller reads it.
type DoorCall struct {
	Texts   []string // the result's text content items, in order
	IsError bool
	Raw     []byte // the JSON-RPC response message
}

// rpc posts one JSON-RPC message and returns the response message (the one carrying id; a
// notification's answer has none) and the HTTP status. An answer as text/event-stream is read
// event by event; progress notifications before the response are skipped.
func (d *Door) rpc(body string, initialized bool) (int, []byte, error) {
	req, err := http.NewRequest("POST", d.URL, strings.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", DoorAccept)
	req.Header.Set("Authorization", "Bearer "+d.Token)
	if initialized {
		req.Header.Set("MCP-Protocol-Version", DoorRevision)
	}
	c := d.HTTP
	if c == nil {
		// A tools/call waits for its exchange: Claude ends its wait at 240 s (src.door).
		c = &http.Client{Timeout: 240 * time.Second}
	}
	resp, err := c.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	var id struct {
		ID json.RawMessage `json:"id"`
	}
	json.Unmarshal([]byte(body), &id)
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		b, err := io.ReadAll(resp.Body)
		return resp.StatusCode, bytes.TrimSpace(b), err
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		data, ok := bytes.CutPrefix(sc.Bytes(), []byte("data: "))
		if !ok {
			continue
		}
		var m struct {
			ID json.RawMessage `json:"id"`
		}
		if json.Unmarshal(data, &m) == nil && len(id.ID) > 0 && bytes.Equal(m.ID, id.ID) {
			return resp.StatusCode, append([]byte(nil), data...), nil
		}
	}
	return resp.StatusCode, nil, fmt.Errorf("no response to %s in the stream: %v", id.ID, sc.Err())
}

// begin is the connector's opening: initialize, then the initialized notification. It
// returns initialize's response message.
func (d *Door) begin() ([]byte, error) {
	st, init, err := d.rpc(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"`+DoorRevision+`","capabilities":{},"clientInfo":{"name":"claude","version":"1"}}}`, false)
	if err != nil || st != 200 {
		return nil, fmt.Errorf("initialize: %d %v", st, err)
	}
	if st, _, err := d.rpc(`{"jsonrpc":"2.0","method":"notifications/initialized"}`, true); err != nil || st != 202 {
		return nil, fmt.Errorf("notifications/initialized: %d %v", st, err)
	}
	return init, nil
}

// Connect is what Claude does on connecting: initialize, initialized, tools/list. It returns
// the bytes of initialize's and tools/list's response messages.
func (d *Door) Connect() (init, list []byte, err error) {
	if init, err = d.begin(); err != nil {
		return nil, nil, err
	}
	st, list, err := d.rpc(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, true)
	if err != nil || st != 200 {
		return nil, nil, fmt.Errorf("tools/list: %d %v", st, err)
	}
	return init, list, nil
}

// Message is one use of the door's tool: initialize, initialized, tools/call of message.
func (d *Door) Message(text string) (DoorCall, error) {
	if _, err := d.begin(); err != nil {
		return DoorCall{}, err
	}
	args, _ := json.Marshal(map[string]any{"name": "message", "arguments": map[string]string{"text": text}})
	st, raw, err := d.rpc(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":`+string(args)+`}`, true)
	if err != nil || st != 200 {
		return DoorCall{Raw: raw}, fmt.Errorf("tools/call: %d %v", st, err)
	}
	var r struct {
		Result struct {
			Content []struct{ Type, Text string }
			IsError bool `json:"isError"`
		}
		Error json.RawMessage
	}
	if err := json.Unmarshal(raw, &r); err != nil || len(r.Error) > 0 {
		return DoorCall{Raw: raw}, fmt.Errorf("tools/call answered %s (%v)", raw, err)
	}
	c := DoorCall{IsError: r.Result.IsError, Raw: raw}
	for _, x := range r.Result.Content {
		if x.Type == "text" {
			c.Texts = append(c.Texts, x.Text)
		}
	}
	return c, nil
}

// Wire sends req as written to addr and returns every byte the server sent before it closed
// the connection or the deadline passed: none is "no HTTP response at all" (AG-10), whether
// the connection was aborted, refused or never answered.
func Wire(addr, req string) []byte {
	c, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return nil
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	io.WriteString(c, req)
	b, _ := io.ReadAll(c)
	return b
}

// WireRequest is an HTTP/1.1 request as written: method, path, the bearer (none when ""),
// and a JSON body.
func WireRequest(host, method, path, bearer, body string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nAccept: %s\r\nContent-Length: %d\r\nConnection: close\r\n", method, path, host, DoorAccept, len(body))
	if bearer != "" {
		b.WriteString("Authorization: Bearer " + bearer + "\r\n")
	}
	b.WriteString("\r\n" + body)
	return b.String()
}

// DoorInitialize is an initialize request's body, as Claude's connector sends it.
const DoorInitialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"` + DoorRevision + `","capabilities":{},"clientInfo":{"name":"claude","version":"1"}}}`

// OpenDoor opens the door with a signed action from the paired device (AG-10) and returns
// its client, or the status the open answered.
func (h *H) OpenDoor() (*Door, int) {
	st := h.Signed("/v1/admin/door", map[string]any{"door": "open"})
	var r struct{ URL, Token string }
	json.Unmarshal(h.LastBody, &r)
	if st != 200 || r.URL == "" || r.Token == "" {
		return nil, st
	}
	return &Door{URL: r.URL, Token: r.Token}, st
}

// DoorURL is the door's URL as the server wrote it to run/api.json ("" while no door listens).
func (h *H) DoorURL() string {
	b, err := readRoot(filepath.Join(h.Root, "run", "api.json"))
	if err != nil {
		return ""
	}
	var a struct{ Door string }
	json.Unmarshal(b, &a)
	return a.Door
}

// Follow points d at the door the server serves now (a restart picks a new free port, PL-07)
// once its listener answers d's token, and reports whether it did within w.
func (h *H) Follow(d *Door, w time.Duration) bool {
	return Until(w, func() bool {
		u := h.DoorURL()
		if u == "" {
			return false
		}
		d.URL = u
		_, _, err := d.Connect()
		return err == nil
	})
}

// DoorAddr is the host:port of a door URL.
func DoorAddr(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return ""
	}
	return p.Host
}

// Thread reads the thread's newest thousand events (the API's own bound), oldest first.
func (h *H) Thread() []map[string]any {
	var r struct{ Events []map[string]any }
	h.Do("GET", "/v1/thread?limit=1000", nil, &r, true)
	return r.Events
}

// ViaDoor reports whether events hold an owner message reading text that came through the
// door, and an agent message after it reading reply that also did.
func ViaDoor(events []map[string]any, text, reply string) (owner, agent bool) {
	for _, e := range events {
		if e["type"] != "message" || e["via"] != "door" {
			continue
		}
		switch {
		case e["from"] == "owner" && e["text"] == text:
			owner = true
		case e["from"] == "agent" && owner && e["text"] == reply:
			agent = true
		}
	}
	return owner, agent
}
