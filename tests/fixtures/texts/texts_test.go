package texts

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"go.mau.fi/util/exhttp"

	"go.mau.fi/mautrix-gmessages/pkg/libgm"
	"go.mau.fi/mautrix-gmessages/pkg/libgm/gmproto"
)

type rewrite struct {
	rt http.RoundTripper
	to *url.URL
}

func (r rewrite) RoundTrip(q *http.Request) (*http.Response, error) {
	q = q.Clone(q.Context())
	q.URL.Scheme, q.URL.Host, q.Host = r.to.Scheme, r.to.Host, ""
	resp, err := r.rt.RoundTrip(q)
	if err == nil && strings.HasSuffix(q.URL.Path, "/ReceiveMessages") {
		resp.Body = &oneByOne{r: bufio.NewReader(resp.Body), c: resp.Body}
	}
	return resp, err
}

// oneByOne hands libgm the long poll one payload per read, as the server's texts link
// does (server/feeds/messages.go payloads): libgm parses each read as whole payloads,
// and two that arrive in one read never parse.
type oneByOne struct {
	r     *bufio.Reader
	c     io.Closer
	begun bool
}

func (o *oneByOne) Close() error { return o.c.Close() }

func (o *oneByOne) Read(b []byte) (int, error) {
	if !o.begun {
		o.begun = true
		return io.ReadFull(o.r, b[:2])
	}
	var v []byte
	depth := 0
	for {
		c, err := o.r.ReadByte()
		if err != nil {
			return copy(b, v), err
		}
		if depth == 0 && (c == ',' || c == ']') {
			if c == ']' {
				o.r.ReadByte()
				return copy(b, "]]"), nil
			}
			continue
		}
		v = append(v, c)
		switch c { // payloads hold no brackets inside strings here
		case '[':
			depth++
		case ']':
			depth--
		}
		if depth == 0 {
			return copy(b, v), nil
		}
	}
}

// A session signed in elsewhere is every cookie the link signs in with, and Messages
// for web's config reads it as the account's.
func TestControlCookiesSignIn(t *testing.T) {
	g := New("owner@example.com")
	srv := httptest.NewServer(g.Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/control/cookies", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]string
	json.NewDecoder(resp.Body).Decode(&c)
	resp.Body.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/web/config", nil)
	for _, name := range Cookies {
		if c[name] == "" {
			t.Fatalf("no %s in the session: %v", name, c)
		}
		req.AddCookie(&http.Cookie{Name: name, Value: c[name]})
	}
	for _, signed := range []bool{true, false} {
		if !signed {
			req, _ = http.NewRequest("GET", srv.URL+"/web/config", nil)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if strings.Contains(string(b), "owner@example.com") != signed {
			t.Fatalf("config with the session's cookies %v: %s", signed, b)
		}
	}
}

// libgm itself pairs against the fake, receives a text and sends one.
func TestLibgmPairReceiveSend(t *testing.T) {
	g := New("owner@example.com")
	srv := httptest.NewServer(g.Handler())
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	cs := exhttp.SensibleClientSettings
	cs.TransportOverride = func(cs exhttp.ClientSettings) http.RoundTripper {
		return rewrite{rt: cs.Configure(http.DefaultTransport.(*http.Transport).Clone()), to: to}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ad := libgm.NewAuthData()
	ad.Cookies = g.issue()
	cli := libgm.NewClient(ad, nil, zerolog.Nop(), cs)
	cli.SetEventHandler(func(any) {})
	if err := cli.FetchConfig(ctx); err != nil {
		t.Fatal(err)
	}
	emoji, ps, err := cli.StartGaiaPairing(ctx, ctx)
	if err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { _, err := cli.FinishGaiaPairing(ctx, ps); finished <- err }()
	tapped := false
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && !tapped; time.Sleep(20 * time.Millisecond) {
		resp, _ := http.Post(srv.URL+"/control/phone_tap", "application/json", strings.NewReader(`{"emoji":"`+emoji+`"}`))
		var r struct{ Paired bool }
		json.NewDecoder(resp.Body).Decode(&r)
		resp.Body.Close()
		tapped = resp.StatusCode == 200
		if tapped && !r.Paired {
			t.Fatalf("the phone refused libgm's emoji %q", emoji)
		}
	}
	if err := <-finished; err != nil || !tapped {
		t.Fatalf("finish: %v (tapped %v)", err, tapped)
	}
	cli.Disconnect()
	got := make(chan *libgm.WrappedMessage, 4)
	cli = libgm.NewClient(cli.AuthData, nil, zerolog.Nop(), cs)
	cli.SetEventHandler(func(e any) {
		if m, ok := e.(*libgm.WrappedMessage); ok {
			got <- m
		}
	})
	if err := cli.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer cli.Disconnect()
	g.Inject(Message{ConversationID: "c1", MessageID: "m1", Sender: "+15550104", Name: "Dale", Text: "running late", TsMs: 1764000000000})
	select {
	case m := <-got:
		if m.GetMessageID() != "m1" || m.GetTimestamp() != 1764000000000000 || m.GetMessageInfo()[0].GetMessageContent().GetContent() != "running late" {
			t.Fatalf("received %v", m)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("libgm received nothing")
	}
	conv, err := cli.GetConversation(ctx, "c1")
	if err != nil || conv.GetParticipants()[0].GetFullName() != "Dale" {
		t.Fatalf("conversation: %v %v", conv, err)
	}
	resp, err := cli.SendMessage(ctx, &gmproto.SendMessageRequest{ConversationID: "c1", TmpID: "t1", MessagePayload: &gmproto.MessagePayload{TmpID: "t1",
		MessageInfo: []*gmproto.MessageInfo{{Data: &gmproto.MessageInfo_MessageContent{MessageContent: &gmproto.MessageContent{Content: "no rush"}}}}}})
	if err != nil || resp.GetStatus() != gmproto.SendMessageResponse_SUCCESS {
		t.Fatalf("send: %v %v", resp, err)
	}
	b, _ := json.Marshal(g.sent)
	if !bytes.Contains(b, []byte(`"no rush"`)) {
		t.Fatalf("the phone sent %s", b)
	}
}
