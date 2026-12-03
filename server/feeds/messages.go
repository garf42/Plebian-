package feeds

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"go.mau.fi/util/exhttp"
	"google.golang.org/protobuf/proto"

	"go.mau.fi/mautrix-gmessages/pkg/libgm"
	"go.mau.fi/mautrix-gmessages/pkg/libgm/events"
	"go.mau.fi/mautrix-gmessages/pkg/libgm/gmproto"

	"plebian/server/config"
)

const textsSecret = "texts" // the link's session (libgm's AuthData): keys, token, cookies

// Messages is the texts link through libgm, in process: Google Messages' linked-device
// protocol, paired from a Google sign-in's cookies and the emoji the owner taps on the
// phone, as mautrix-gmessages' own Google login does (pkg/connector/login.go).
type Messages struct {
	Secrets *config.Secrets
	// Source stands in for every Google host (tests: a fake Google Messages); empty
	// is Google itself.
	Source string
	Life   context.Context // the server's lifetime: a pairing outlives the request that began it
	Log    *log.Logger
	// Changed is called when the link's state changes (pairing started, done or
	// refused; the session ended).
	Changed func()

	mu     sync.Mutex
	state  string // the card's status while not paired: signing in, pairing, emoji …, or why it stopped
	cancel context.CancelFunc
	cli    *libgm.Client // the streaming client, for sends
	convs  map[string]*gmproto.Conversation
}

func (m *Messages) logger() zerolog.Logger {
	if m.Log == nil {
		return zerolog.Nop()
	}
	return zerolog.New(m.Log.Writer()).Level(zerolog.WarnLevel).With().Str("feed", "texts").Logger()
}

// settings is libgm's HTTP: the box's own transport, every Google host mapped to
// Source when one is set, and the long poll re-framed one payload per read.
func (m *Messages) settings() exhttp.ClientSettings {
	cs := exhttp.SensibleClientSettings
	var to *url.URL
	if m.Source != "" {
		to, _ = url.Parse(m.Source)
	}
	cs.TransportOverride = func(cs exhttp.ClientSettings) http.RoundTripper {
		return framed{rt: cs.Configure(http.DefaultTransport.(*http.Transport).Clone()), to: to}
	}
	return cs
}

type framed struct {
	rt http.RoundTripper
	to *url.URL
}

func (f framed) RoundTrip(r *http.Request) (*http.Response, error) {
	if f.to != nil {
		r = r.Clone(r.Context())
		r.URL.Scheme, r.URL.Host, r.Host = f.to.Scheme, f.to.Host, ""
	}
	resp, err := f.rt.RoundTrip(r)
	if err == nil && strings.HasSuffix(r.URL.Path, "/ReceiveMessages") {
		resp.Body = &payloads{r: bufio.NewReader(resp.Body), c: resp.Body}
	}
	return resp, err
}

// payloads re-frames the long poll so each read holds one payload: libgm's reader
// (longpoll.go readLongPoll) parses a read, or reads it accumulates, as one JSON
// value, and two payloads that arrive together in one read never parse.
type payloads struct {
	r     *bufio.Reader
	c     io.Closer
	rest  []byte // what the caller's buffer could not take
	begun bool
}

func (p *payloads) Close() error { return p.c.Close() }

func (p *payloads) Read(b []byte) (int, error) {
	if len(p.rest) == 0 {
		v, err := p.next()
		if len(v) == 0 {
			return 0, err
		}
		p.rest = v
	}
	n := copy(b, p.rest)
	p.rest = p.rest[n:]
	return n, nil
}

// next is the stream's next piece: its opening "[[", one payload, or its closing "]]".
func (p *payloads) next() ([]byte, error) {
	if !p.begun {
		p.begun = true
		var open []byte
		for len(open) < 2 {
			c, err := p.r.ReadByte()
			if err != nil {
				return open, err
			}
			open = append(open, c)
		}
		return open, nil
	}
	for {
		c, err := p.r.ReadByte()
		if err != nil {
			return nil, err
		}
		switch c {
		case ',', ' ', '\n', '\r', '\t':
			continue
		case ']':
			_, err := p.r.ReadByte()
			return []byte("]]"), err
		}
		// One JSON value: an array, counted to its close, strings skipped.
		v := []byte{c}
		depth, str, esc := 0, false, false
		if c == '[' || c == '{' {
			depth = 1
		}
		for depth > 0 {
			c, err := p.r.ReadByte()
			if err != nil {
				return v, err
			}
			v = append(v, c)
			switch {
			case esc:
				esc = false
			case str && c == '\\':
				esc = true
			case c == '"':
				str = !str
			case str:
			case c == '[' || c == '{':
				depth++
			case c == ']' || c == '}':
				depth--
			}
		}
		return v, nil
	}
}

// SignIn is where the owner signs into Google for the link, and the cookies the link
// needs (name → domain), as mautrix-gmessages' login asks for them.
func (m *Messages) SignIn() (string, map[string]string, []string) {
	required := []string{"SID", "HSID", "OSID", "SSID", "APISID", "SAPISID"}
	if m.Source != "" {
		u, _ := url.Parse(m.Source)
		want := map[string]string{}
		for _, c := range required {
			want[c] = u.Hostname()
		}
		return m.Source + "/AccountChooser?continue=" + url.QueryEscape(m.Source+"/web/config"), want, required
	}
	return "https://accounts.google.com/AccountChooser?continue=https://messages.google.com/web/config",
		map[string]string{"OSID": "messages.google.com", "SID": ".google.com", "HSID": ".google.com", "SSID": ".google.com",
			"APISID": ".google.com", "SAPISID": ".google.com", "__Secure-1PSIDTS": ".google.com"}, required
}

func (m *Messages) set(state string) {
	m.mu.Lock()
	same := m.state == state
	m.state = state
	m.mu.Unlock()
	if !same && m.Changed != nil {
		m.Changed()
	}
}

// State is the link's status while it is not paired ("" when nothing is under way).
func (m *Messages) State() string { m.mu.Lock(); defer m.mu.Unlock(); return m.state }

// SigningIn marks the owner signing into Google in the browser.
func (m *Messages) SigningIn(on bool) {
	if on {
		m.set("signing in")
	} else if m.State() == "signing in" {
		m.set("")
	}
}

func (m *Messages) session() *libgm.AuthData {
	s := m.Secrets.Get(textsSecret)
	if s == "" {
		return nil
	}
	ad := libgm.NewAuthData()
	if json.Unmarshal([]byte(s), ad) != nil {
		return nil
	}
	return ad
}

func (m *Messages) save(ad *libgm.AuthData) error {
	b, err := json.Marshal(ad)
	if err != nil {
		return err
	}
	return m.Secrets.Set(textsSecret, string(b))
}

// why is the card's word for a pairing or session that stopped.
func why(err error) string {
	switch {
	case errors.Is(err, libgm.ErrIncorrectEmoji):
		return "wrong emoji"
	case errors.Is(err, libgm.ErrPairingCancelled):
		return "cancelled on the phone"
	case errors.Is(err, libgm.ErrPairingTimeout):
		return "timed out"
	case errors.Is(err, libgm.ErrPhoneInactive):
		return "phone inactive"
	case errors.Is(err, libgm.ErrPairingInitTimeout):
		return "phone not responding"
	case errors.Is(err, libgm.ErrNoDevicesFound), errors.Is(err, libgm.ErrPhoneNotFound):
		return "no phone"
	case errors.Is(err, events.ErrCallerNoPermission):
		return "account refused"
	case errors.Is(err, errSignedOut):
		return "signed out"
	}
	return "refused"
}

var errSignedOut = errors.New("Google Messages signed this link out")

// signedOut is an error that ends the link's session, as the bridge reads a connect or
// a fatal long-poll error (handlegmessages.go invalidateSessionIfCredentialError): the
// pairing gone, bad credentials, or the long poll answered 401.
func signedOut(err error) bool {
	var he events.HTTPError
	return errors.Is(err, events.ErrRequestedEntityNotFound) || errors.Is(err, events.ErrInvalidCredentials) ||
		errors.As(err, &he) && he.Action == "polling" && he.Resp != nil && he.Resp.StatusCode == http.StatusUnauthorized
}

// Pair starts pairing from a Google session's cookies and returns the emoji the phone
// will offer; the pairing finishes when the owner taps it (or the phone refuses).
func (m *Messages) Pair(ctx context.Context, cookies map[string]string) (string, error) {
	m.set("pairing")
	ad := libgm.NewAuthData()
	ad.Cookies = cookies
	cli := libgm.NewClient(ad, nil, m.logger(), m.settings())
	cli.SetEventHandler(func(any) {})
	fail := func(err error) (string, error) {
		cli.Disconnect()
		m.set(why(err))
		return "", err
	}
	if err := cli.FetchConfig(ctx); err != nil {
		return fail(err)
	}
	life := m.Life
	if life == nil {
		life = context.Background()
	}
	bg, cancel := context.WithCancel(life)
	emoji, ps, err := cli.StartGaiaPairing(ctx, bg)
	if err != nil {
		cancel()
		return fail(err)
	}
	m.mu.Lock()
	if m.cancel != nil {
		m.cancel() // a newer pairing replaces one still waiting
	}
	m.cancel = cancel
	m.mu.Unlock()
	m.set("emoji " + emoji)
	go func() {
		defer cancel()
		_, err := cli.FinishGaiaPairing(bg, ps)
		cli.Disconnect()
		if bg.Err() != nil {
			return
		}
		if err == nil {
			// The pairing is saved and the emoji cleared under one lock: State waits on it,
			// so whoever reads Paired then State never sees a saved pairing still waiting
			// on its emoji.
			m.mu.Lock()
			if err = m.save(cli.AuthData); err == nil {
				m.state = ""
			}
			m.mu.Unlock()
		}
		if err != nil {
			m.set(why(err))
			return
		}
		if m.Changed != nil {
			m.Changed()
		}
	}()
	return emoji, nil
}

// Paired reports a saved pairing.
func (m *Messages) Paired(context.Context) (bool, error) {
	ad := m.session()
	return ad != nil && ad.Browser != nil && ad.PairingID != uuid.Nil && ad.TachyonAuthToken != nil, nil
}

// unpair forgets the pairing (the cookies stay, as the bridge keeps them for a repair).
func (m *Messages) unpair(ad *libgm.AuthData, err error) error {
	ad.ClearPairing()
	m.save(ad)
	m.set(why(err))
	return err
}

// events is the client's events in order: libgm's handler must not block, so this
// queue has no bound.
type evq struct {
	mu   sync.Mutex
	q    []any
	more chan struct{}
}

func (e *evq) push(v any) {
	e.mu.Lock()
	e.q = append(e.q, v)
	e.mu.Unlock()
	select {
	case e.more <- struct{}{}:
	default:
	}
}

func (e *evq) take() []any {
	e.mu.Lock()
	defer e.mu.Unlock()
	q := e.q
	e.q = nil
	return q
}

// Stream connects with the saved session and hands over each text that reaches the
// owner (incoming, as received: the decrypted event bytes) until the link drops. Each
// time the phone makes the link's session the active one, the texts that reached the
// phone after since are read back from it beside the stream (catchUp), and covered is
// handed the phone's stamp that read-back covered, where the next one starts; one that
// fails leaves since where it was.
func (m *Messages) Stream(ctx context.Context, since time.Time, fn func(raw []byte, t Text) error, covered func(time.Time) error) error {
	ad := m.session()
	if ok, _ := m.Paired(ctx); !ok {
		return errors.New("the texts link is not paired")
	}
	cli := libgm.NewClient(ad, nil, m.logger(), m.settings())
	q := &evq{more: make(chan struct{}, 1)}
	// A refreshed token is saved by the goroutine that refreshed it, before libgm goes on
	// (refreshAuthToken triggers AuthTokenRefreshed once it holds the new token, client.go):
	// a refresh still in flight or queued when the stream stops is saved all the same.
	cli.SetEventHandler(func(e any) {
		if _, ok := e.(*events.AuthTokenRefreshed); ok {
			if err := m.save(cli.AuthData); err != nil {
				q.push(fmt.Errorf("saving the refreshed token: %w", err))
			}
			return
		}
		q.push(e)
	})
	if err := cli.FetchConfig(ctx); err == nil && cli.Config.GetDeviceInfo().GetEmail() == "" {
		return m.unpair(ad, errSignedOut) // the cookies no longer sign in (bridge: GMLoggedOutNoEmailInConfig)
	}
	// The stream's end reaches libgm only through Disconnect, which retires the long
	// poll's listen id before closing it. On the stream's own context the poll's read
	// would fail first and libgm's loop (longpoll.go doLongPoll) would go round once
	// more, refreshing the token after this link's last save: a restart then presents a
	// token Google has replaced and is signed out (CI server run 46741707998).
	if err := cli.Connect(context.WithoutCancel(ctx)); err != nil {
		if signedOut(err) {
			return m.unpair(ad, errSignedOut)
		}
		return err
	}
	m.mu.Lock()
	m.cli, m.convs = cli, map[string]*gmproto.Conversation{}
	m.mu.Unlock()
	m.set("")
	// A read-back runs beside the stream, as the bridge's resync does (handlegmessages.go:
	// go syncMissedEvents): texts pushed while it waits on the phone land at once, and one
	// that fails leaves the stream up and the cursor where it was, for the next
	// BROWSER_ACTIVE to read back from. What it read comes back to this loop, the only one
	// that lands, so a text both pushed and read back lands once.
	reads, stopReads := context.WithCancel(ctx)
	defer func() {
		stopReads()
		m.mu.Lock()
		m.cli = nil
		m.mu.Unlock()
		cli.Disconnect()
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-q.more:
		}
		for _, e := range q.take() {
			switch e := e.(type) {
			case error:
				return e
			case *libgm.WrappedMessage:
				if t, ok := m.text(ctx, cli, e.Message); ok {
					if err := fn(e.Data, t); err != nil {
						return err
					}
				}
			case *gmproto.UserAlertEvent:
				if e.GetAlertType() == gmproto.AlertType_BROWSER_ACTIVE {
					go func(since time.Time) {
						r := &readBack{}
						r.texts, r.through, r.err = m.catchUp(reads, cli, since)
						q.push(r)
					}(since)
				}
			case *readBack:
				if e.err != nil {
					if m.Log != nil && reads.Err() == nil {
						m.Log.Printf("texts: a read-back failed; the next BROWSER_ACTIVE reads back from %s: %v", since.Format(time.RFC3339Nano), e.err)
					}
					continue
				}
				for _, x := range e.texts {
					if err := fn(x.raw, x.t); err != nil {
						return err
					}
				}
				if e.through.After(since) { // read-backs may overlap: the cursor only moves on
					if err := covered(e.through); err != nil {
						return err
					}
					since = e.through
				}
			case *events.ListenFatalError:
				if signedOut(e.Error) {
					return m.unpair(ad, errSignedOut)
				}
				return e.Error
			case *events.GaiaLoggedOut, *gmproto.RevokePairData:
				return m.unpair(ad, errSignedOut)
			case *events.PingFailed:
				if errors.Is(e.Error, events.ErrRequestedEntityNotFound) {
					return m.unpair(ad, errSignedOut)
				}
			}
		}
	}
}

// text is a message as it lands, read the same way whether the phone pushed it or the
// link read it back, so a message seen both ways lands once (Lander keys it by its ext
// and lands nothing for the same row bytes). Incoming only (100–199, as the bridge
// splits them): what the owner sent and tombstones are not someone else's words.
func (m *Messages) text(ctx context.Context, cli *libgm.Client, e *gmproto.Message) (Text, bool) {
	if st := e.GetMessageStatus().GetStatus(); st < 100 || st >= 200 {
		return Text{}, false
	}
	var lines []string
	for _, i := range e.GetMessageInfo() {
		if c := i.GetMessageContent().GetContent(); c != "" {
			lines = append(lines, c)
		}
	}
	return Text{ConversationID: e.GetConversationID(), MessageID: e.GetMessageID(), Text: strings.Join(lines, "\n"),
		Sender: m.sender(ctx, cli, e.GetConversationID(), e.GetParticipantID()), At: time.UnixMicro(e.GetTimestamp()).UTC()}, true
}

// The bridge's own sizes for reading back what a restart missed: the conversations it
// syncs (example-config.yaml initial_chat_sync_count: 25) and the texts it catches up
// per conversation (mautrix bridgev2 example-config.yaml max_catchup_messages: 500).
const (
	catchUpConversations = 25
	catchUpTexts         = 500
)

// readBack is what a read-back found: the texts, oldest first, and the phone's stamp it
// covered; or why it failed.
type readBack struct {
	texts   []caught
	through time.Time
	err     error
}

// caught is one text a read-back found, with the message as the phone answered it.
type caught struct {
	raw []byte
	t   Text
}

// catchUp reads back from the phone the texts that reached it after since, as the bridge
// does when its session becomes the active one (handlegmessages.go handleUserAlert,
// syncMissedEvents): what the phone pushed while no session of this link was listening
// may never be pushed again (libgm longpoll.go: "events the phone sent while the
// connection was down may not be redelivered"). It returns them oldest first.
//
// It returns the phone's stamp the read-back covered: the newest last-text stamp of the
// conversations it listed, as the bridge moves its marker over what a sync covered
// (chatsync.go SyncConversations). since and every stamp it meets are the phone's own,
// never the server's clock. A zero since (no read-back yet) finds no text and only that
// stamp: what the phone held before the link first streamed is not read back, and an
// empty phone covers up to the epoch.
// shortcut: one page of each at the bridge's sizes; more conversations or texts than
// those while the link is down wait for paging with the responses' cursors.
func (m *Messages) catchUp(ctx context.Context, cli *libgm.Client, since time.Time) ([]caught, time.Time, error) {
	convs, err := cli.ListConversations(ctx, &gmproto.ListConversationsRequest{Count: catchUpConversations, Folder: gmproto.ListConversationsRequest_INBOX})
	if err != nil {
		return nil, since, err
	}
	through := since
	if since.IsZero() {
		through = time.UnixMicro(0)
	}
	var missed []*gmproto.Message
	for _, c := range convs.GetConversations() {
		last := time.UnixMicro(c.GetLastMessageTimestamp())
		if !last.After(since) {
			continue
		}
		if last.After(through) {
			through = last
		}
		if since.IsZero() {
			continue
		}
		msgs, err := cli.FetchMessages(ctx, c.GetConversationID(), catchUpTexts, nil)
		if err != nil {
			return nil, since, err
		}
		for _, x := range msgs.GetMessages() {
			if time.UnixMicro(x.GetTimestamp()).After(since) {
				missed = append(missed, x)
			}
		}
	}
	slices.SortStableFunc(missed, func(a, b *gmproto.Message) int { return cmp.Compare(a.GetTimestamp(), b.GetTimestamp()) })
	var out []caught
	for _, x := range missed {
		t, ok := m.text(ctx, cli, x)
		if !ok {
			continue
		}
		raw, err := proto.Marshal(x) // the message as the phone answered it
		if err != nil {
			return nil, since, err
		}
		out = append(out, caught{raw, t})
	}
	return out, through, nil
}

func (m *Messages) conversation(ctx context.Context, cli *libgm.Client, id string) *gmproto.Conversation {
	m.mu.Lock()
	c := m.convs[id]
	m.mu.Unlock()
	if c != nil {
		return c
	}
	c, err := cli.GetConversation(ctx, id)
	if err != nil || c == nil {
		return nil
	}
	m.mu.Lock()
	m.convs[id] = c
	m.mu.Unlock()
	return c
}

// sender names a participant as the phone's contacts do: the contact's name, else the
// number; the participant id when the phone does not answer.
func (m *Messages) sender(ctx context.Context, cli *libgm.Client, conv, participant string) string {
	for _, p := range m.conversation(ctx, cli, conv).GetParticipants() {
		if p.GetID().GetParticipantID() != participant {
			continue
		}
		for _, s := range []string{p.GetFullName(), p.GetFormattedNumber(), p.GetID().GetNumber()} {
			if s != "" {
				return s
			}
		}
	}
	return participant
}

// Send sends a text in a conversation through the phone, as the bridge builds one
// (handlematrix.go ConvertMatrixMessage): the conversation's outgoing participant and
// SIM, one text part.
func (m *Messages) Send(ctx context.Context, conv, text string) (string, error) {
	m.mu.Lock()
	cli := m.cli
	m.mu.Unlock()
	if cli == nil {
		return "", errors.New("the texts link is not connected")
	}
	c := m.conversation(ctx, cli, conv)
	if c == nil {
		return "", fmt.Errorf("the phone has no conversation %s", conv)
	}
	tmp := uuid.NewString()
	resp, err := cli.SendMessage(ctx, &gmproto.SendMessageRequest{ConversationID: conv, TmpID: tmp,
		SIMPayload: c.GetSimCard().GetSIMData().GetSIMPayload(),
		MessagePayload: &gmproto.MessagePayload{TmpID: tmp, TmpID2: tmp, ConversationID: conv, ParticipantID: c.GetDefaultOutgoingID(),
			MessageInfo: []*gmproto.MessageInfo{{Data: &gmproto.MessageInfo_MessageContent{MessageContent: &gmproto.MessageContent{Content: text}}}}}})
	if err != nil {
		return "", err
	}
	if resp.GetStatus() != gmproto.SendMessageResponse_SUCCESS {
		return "", fmt.Errorf("the phone did not send it (%s)", resp.GetStatus())
	}
	return tmp, nil
}
