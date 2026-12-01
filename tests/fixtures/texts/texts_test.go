package texts

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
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

// The sign-in page leaves the session's cookies; Messages for web adds its own.
func TestSignInCookies(t *testing.T) {
	g := New("owner@example.com", "pw-google")
	srv := httptest.NewServer(g.Handler())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	resp, err := c.Get(srv.URL + "/AccountChooser?continue=" + url.QueryEscape(srv.URL+"/web/config"))
	if err != nil || resp.StatusCode != 200 {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp, _ = c.PostForm(srv.URL+"/signin", url.Values{"identifier": {"owner@example.com"}, "password": {"wrong"}}); resp.StatusCode != 401 {
		t.Fatalf("a wrong password: %d", resp.StatusCode)
	}
	resp, err = c.PostForm(srv.URL+"/signin", url.Values{"identifier": {"owner@example.com"}, "password": {"pw-google"}, "continue": {srv.URL + "/web/config"}})
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("sign-in: %v", err)
	}
	resp.Body.Close()
	u, _ := url.Parse(srv.URL)
	got := map[string]bool{}
	for _, k := range jar.Cookies(u) {
		got[k.Name] = true
	}
	for _, name := range Cookies {
		if !got[name] {
			t.Fatalf("no %s after the sign-in and Messages' config: %v", name, got)
		}
	}
}

// libgm itself pairs against the fake, receives a text and sends one.
func TestLibgmPairReceiveSend(t *testing.T) {
	g := New("owner@example.com", "pw-google")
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
