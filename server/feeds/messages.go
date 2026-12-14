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
	"unicode"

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
	// Changed is called when the card's status moves (a pairing started, done or refused;
	// the session ended; a condition the library reports while the stream is up). It tells
	// the app and never wakes the feed: a wake on every move would reconnect a stream
	// Google ends at once and without end.
	Changed func()

	mu    sync.Mutex
	state string            // the card's status from a pairing or the stream's end: emoji, or why it stopped
	emoji string            // the emoji to tap while state is "emoji"
	live  map[string]string // what the library reports while the stream is up, by what clears it
	wait  *waiting          // a pairing waiting on the phone's answer
	run   *stream           // the running Stream
	convs map[string]*gmproto.Conversation

	saving sync.Mutex // one save at a time, each writing the session as it stands when it runs
	// gen is the saved session's generation, moved on by every change that makes it a newer
	// session (a pairing saved, the pairing or the cookies dropped): a stream writes its
	// session back only while the generation it started from holds, so nothing it saves
	// late (its last save, a token it refreshed) lands over a newer one. Guarded by saving.
	gen uint64
}

// waiting is a pairing waiting on the phone's answer; auto marks the feed's own re-pair,
// which gives way to a pairing the owner started.
type waiting struct {
	cancel context.CancelFunc
	auto   bool
}

// stream is a running Stream: the session generation it streams, and how to stop it and
// know it has stopped.
type stream struct {
	gen  uint64
	stop context.CancelFunc
	done chan struct{}
}

// The conditions the library reports while the stream is up, by the event that clears
// each, in the order the card shows them.
const (
	liveListen  = "listen"  // ListenTemporaryError until ListenRecovered
	liveBrowser = "browser" // BROWSER_INACTIVE… until BROWSER_ACTIVE
	livePhone   = "phone"   // PhoneNotResponding or PingFailed until PhoneRespondingAgain or BROWSER_ACTIVE
)

var liveOrder = []string{liveListen, liveBrowser, livePhone}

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

// Cookies are the Google cookies the link signs in with, as mautrix-gmessages' login
// asks for them (pkg/connector/login.go loginStepCookies); Required are the ones it
// requires (requiredCookies), and __Secure-1PSIDTS is taken when given.
var (
	Cookies  = []string{"SID", "HSID", "OSID", "SSID", "APISID", "SAPISID", "__Secure-1PSIDTS"}
	Required = Cookies[:6]
)

// errUnpaired ends a stream whose pairing Google ended (the pairing gone, revoked, or
// the account signed Messages out): the pairing is forgotten and the cookies kept for a
// re-pair. errCookiesEnded ends one whose cookies Google refused: they are dropped and
// the pairing kept, as mautrix-gmessages does (handlegmessages.go invalidateSession).
var (
	errUnpaired     = errors.New("the pairing ended")
	errCookiesEnded = errors.New("the cookies ended")
	errNoCookies    = errors.New("no saved cookies")
	// errReplaced ends a stream or an automatic re-pair that a newer pairing took over.
	errReplaced = errors.New("a newer pairing took over")
	// errNoEmail is a config that names no account: the cookies no longer sign in
	// (mautrix-gmessages client.go: "No email in config", GMLoggedOutNoEmailInConfig).
	errNoEmail = errors.New("no email in config")
)

func (m *Messages) changed(same bool) {
	if !same && m.Changed != nil {
		m.Changed()
	}
}

func (m *Messages) set(state, emoji string) {
	m.mu.Lock()
	same := m.state == state && m.emoji == emoji
	m.state, m.emoji = state, emoji
	m.mu.Unlock()
	m.changed(same)
}

// setLive records (word) or clears ("") a condition the library reports while the stream
// is up.
func (m *Messages) setLive(key, word string) {
	m.mu.Lock()
	same := m.live[key] == word
	if m.live == nil {
		m.live = map[string]string{}
	}
	m.live[key] = word
	m.mu.Unlock()
	m.changed(same)
}

// streaming clears what a stream reported and the status a pairing or the last stream's
// end left: the link is up.
func (m *Messages) streaming() {
	m.mu.Lock()
	same := m.state == "" && m.emoji == "" && !slices.ContainsFunc(liveOrder, func(k string) bool { return m.live[k] != "" })
	m.state, m.emoji, m.live = "", "", nil
	m.mu.Unlock()
	m.changed(same)
}

// State is the card's status while the link is not simply up, and the emoji to tap while
// it is "emoji": a pairing's step or why it stopped, why the stream last ended, what the
// library reports while it is up, or saved cookies Google refused ("cookies ended", read
// from the saved session, so it holds across a restart). "" when none of these holds.
func (m *Messages) State() (status, emoji string) {
	m.mu.Lock()
	status, emoji = m.state, m.emoji
	for _, k := range liveOrder {
		if status == "" {
			status = m.live[k]
		}
	}
	m.mu.Unlock()
	if ad := m.session(); status == "" && ad != nil && ad.IsGoogleAccount() && len(ad.Cookies) == 0 {
		status = "cookies ended"
	}
	return status, emoji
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

// current is the saved session and its generation, read together.
func (m *Messages) current() (*libgm.AuthData, uint64) {
	m.saving.Lock()
	defer m.saving.Unlock()
	return m.session(), m.gen
}

func (m *Messages) write(ad *libgm.AuthData) error {
	b, err := json.Marshal(ad)
	if err != nil {
		return err
	}
	return m.Secrets.Set(textsSecret, string(b))
}

// save is a stream's save of its session as it stands when the save runs, written only
// while the generation the stream started from holds: saves from libgm's handler (a
// refreshed token) and from the stream's end take turns, so the last one written holds
// the newest token and cookies.
func (m *Messages) save(gen uint64, ad *libgm.AuthData) error {
	m.saving.Lock()
	defer m.saving.Unlock()
	if gen != m.gen {
		return nil
	}
	return m.write(ad)
}

// replace saves a new pairing's session as a newer generation and returns that generation.
func (m *Messages) replace(ad *libgm.AuthData) (uint64, error) {
	m.saving.Lock()
	defer m.saving.Unlock()
	m.gen++
	return m.gen, m.write(ad)
}

// amend changes the saved session (as saved: never a running client's own, which libgm's
// goroutines still read) into a newer generation while gen is still its generation; it
// reports false, changing nothing, once a newer pairing has taken its place.
func (m *Messages) amend(gen uint64, change func(*libgm.AuthData)) (bool, error) {
	m.saving.Lock()
	defer m.saving.Unlock()
	ad := m.session()
	if gen != m.gen || ad == nil {
		return false, nil
	}
	change(ad)
	m.gen++
	return true, m.write(ad)
}

// why is the card's words for a reason the library gives, its own words shortened by one
// rule: Google's message when Google answered with one (events.RequestError), else the
// text of an HTTP answer that carried none (events.HTTPError: the status and the action),
// else the innermost error the library wrapped (the last of two, as libgm's "%w (%w)" puts
// the refinement second); cut to its first sentence, in lower case.
func why(err error) string {
	for {
		if re, ok := err.(events.RequestError); ok && re.Data.GetMessage() != "" {
			err = errors.New(re.Data.GetMessage())
			break
		}
		if _, ok := err.(events.HTTPError); ok {
			break
		}
		var next error
		switch u := err.(type) {
		case interface{ Unwrap() []error }:
			if es := u.Unwrap(); len(es) > 0 {
				next = es[len(es)-1]
			}
		case interface{ Unwrap() error }:
			next = u.Unwrap()
		}
		if next == nil {
			break
		}
		err = next
	}
	s, _, _ := strings.Cut(err.Error(), ". ")
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
}

// words is a library event's or alert's name as lower-case words: PhoneNotResponding is
// "phone not responding", BROWSER_INACTIVE "browser inactive".
func words(name string) string {
	var b strings.Builder
	for i, r := range strings.ReplaceAll(name, "_", " ") {
		if i > 0 && unicode.IsUpper(r) && !unicode.IsUpper(rune(name[i-1])) && name[i-1] != '_' {
			b.WriteByte(' ')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// event is the name of a library event's type.
func event(e any) string {
	n := fmt.Sprintf("%T", e)
	return n[strings.LastIndexByte(n, '.')+1:]
}

// Pair starts pairing from the cookies the owner pasted and returns the emoji the phone
// will offer; the pairing finishes when the owner taps it (or the phone refuses), and
// paired is called once it is saved. With no cookies it pairs again from the saved
// session's cookies and phone, as the owner asks (errNoCookies when none are saved).
func (m *Messages) Pair(ctx context.Context, cookies map[string]string, paired func()) (string, error) {
	var emoji string
	var finish func() error
	var err error
	if len(cookies) == 0 {
		emoji, finish, err = m.again(ctx, false)
	} else {
		ad := libgm.NewAuthData()
		ad.Cookies = cookies
		emoji, finish, err = m.start(ctx, ad, false, false)
	}
	if err != nil {
		return "", err
	}
	go func() {
		if finish() == nil && paired != nil {
			paired()
		}
	}()
	return emoji, nil
}

// Repair pairs again from the saved session's cookies and the phone it was paired with,
// handing asked the emoji to tap, and returns once the pairing is saved or refused. It
// gives way to a pairing the owner started (errReplaced).
func (m *Messages) Repair(ctx context.Context, asked func(emoji string)) error {
	emoji, finish, err := m.again(ctx, true)
	if err != nil {
		return err
	}
	asked(emoji)
	return finish()
}

// again starts a pairing from the saved session's cookies and the phone it was paired with
// (libgm's CopyForRepair, mautrix-gmessages' re-pair with existing cookies, login.go
// StartWithOverride). Cookies Google no longer takes end here (errCookiesEnded): they are
// dropped from the session, so nothing tries them again.
func (m *Messages) again(ctx context.Context, auto bool) (string, func() error, error) {
	saved, gen := m.current()
	if !saved.HasCookies() {
		return "", nil, errNoCookies
	}
	emoji, finish, err := m.start(ctx, saved.CopyForRepair(), true, auto)
	if err != nil && cookiesRefused(err) {
		return "", nil, m.endCookies(gen, err)
	}
	return emoji, finish, err
}

// start signs in with ad's cookies, finds the phone and runs the pairing handshake up to
// the emoji; finish waits for the phone's answer and saves the pairing. A newer pairing
// replaces one still waiting (finish then returns context.Canceled), except that the feed's
// own re-pair (auto) gives way to a pairing the owner started (errReplaced).
func (m *Messages) start(ctx context.Context, ad *libgm.AuthData, repair, auto bool) (string, func() error, error) {
	if auto && m.waiting() {
		return "", nil, errReplaced
	}
	cli := libgm.NewClient(ad, nil, m.logger(), m.settings())
	cli.SetEventHandler(func(any) {})
	fail := func(err error) (string, func() error, error) {
		cli.Disconnect()
		if !repair || !cookiesRefused(err) { // those end the cookies (again)
			m.set(why(err), "")
		}
		return "", nil, err
	}
	if err := cli.FetchConfig(ctx); err != nil {
		return fail(err)
	}
	if repair && cli.Config.GetDeviceInfo().GetEmail() == "" {
		return fail(errNoEmail) // as the bridge's re-pair: "can't re-pair with existing cookies"
	}
	// The owner's pairing outlives the request that began it; the feed's own re-pair lives
	// as long as the feed that started it.
	life := m.Life
	switch {
	case auto:
		life = ctx
	case life == nil:
		life = context.Background()
	}
	bg, cancel := context.WithCancel(life)
	emoji, ps, err := cli.StartGaiaPairing(ctx, bg)
	if err != nil {
		cancel()
		return fail(err)
	}
	w := &waiting{cancel: cancel, auto: auto}
	m.mu.Lock()
	if auto && m.wait != nil {
		m.mu.Unlock()
		cancel()
		cli.Disconnect()
		return "", nil, errReplaced
	}
	if m.wait != nil {
		m.wait.cancel() // a newer pairing replaces one still waiting
	}
	m.wait = w
	m.mu.Unlock()
	m.set("emoji", emoji)
	return emoji, func() error {
		defer func() {
			cancel()
			m.mu.Lock()
			if m.wait == w {
				m.wait = nil
			}
			m.mu.Unlock()
		}()
		_, err := cli.FinishGaiaPairing(bg, ps)
		cli.Disconnect()
		if bg.Err() != nil {
			return bg.Err()
		}
		if err == nil {
			// The link the new pairing replaces stops before the new session is saved, as
			// bridgev2's NewLogin disconnects the existing client first (userlogin.go).
			m.stopStream(^uint64(0))
			// The pairing is saved and the emoji cleared under one lock: State waits on it,
			// so whoever reads Paired then State never sees a saved pairing still waiting
			// on its emoji.
			var gen uint64
			m.mu.Lock()
			if gen, err = m.replace(cli.AuthData); err == nil {
				m.state, m.emoji, m.live = "", "", nil
			}
			m.mu.Unlock()
			m.stopStream(gen) // one the feed started meanwhile on the session replaced
		}
		if err != nil {
			m.set(why(err), "")
			return err
		}
		m.changed(false)
		return nil
	}, nil
}

// waiting reports a pairing waiting on the phone's answer.
func (m *Messages) waiting() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.wait != nil
}

// stopStream stops the running stream when the generation it streams is older than
// before, and returns once it has stopped.
func (m *Messages) stopStream(before uint64) {
	m.mu.Lock()
	r := m.run
	m.mu.Unlock()
	if r != nil && r.gen < before {
		r.stop()
		<-r.done
	}
}

// Paired reports a saved pairing the link can stream with: a Google-account link needs
// its cookies too (mautrix-gmessages client.go Connect: GMNotLoggedInCanReauth).
func (m *Messages) Paired(context.Context) (bool, error) { return paired(m.session()), nil }

func paired(ad *libgm.AuthData) bool {
	return ad != nil && ad.Browser != nil && ad.PairingID != uuid.Nil && ad.TachyonAuthToken != nil && len(ad.Cookies) > 0
}

// cookiesRefused is an error that means Google no longer takes the cookies, as the bridge
// reads it (handlegmessages.go invalidateSessionIfCredentialError, deleteCookies): bad
// credentials, the long poll answered 401, or a config that names no account.
func cookiesRefused(err error) bool {
	var he events.HTTPError
	return errors.Is(err, events.ErrInvalidCredentials) || errors.Is(err, errNoEmail) ||
		errors.As(err, &he) && he.Action == "polling" && he.Resp != nil && he.Resp.StatusCode == http.StatusUnauthorized
}

// ended reads an error that ended the stream as the bridge does
// (handlegmessages.go invalidateSessionIfCredentialError): the pairing gone (404) is
// forgotten and the cookies kept for a re-pair; cookies Google refused are dropped and the
// pairing kept; anything else keeps both and is the card's status until the next connect.
func (m *Messages) ended(gen uint64, cli *libgm.Client, err error) error {
	switch {
	case errors.Is(err, events.ErrRequestedEntityNotFound):
		return m.unpair(gen, cli, why(err))
	case cookiesRefused(err):
		return m.endCookies(gen, err)
	}
	m.set(why(err), "")
	return err
}

// unpair forgets the pairing Google ended and keeps the cookies, as the stream's client
// last held them, for the re-pair.
func (m *Messages) unpair(gen uint64, cli *libgm.Client, cause string) error {
	cookies := cli.AuthData.CopyForRepair().Cookies // copied under libgm's cookie lock
	ok, err := m.amend(gen, func(ad *libgm.AuthData) {
		ad.ClearPairing()
		ad.SetCookies(cookies)
	})
	if err != nil || !ok {
		return cmp.Or(err, errReplaced)
	}
	m.set(cause, "")
	return fmt.Errorf("%w: %s", errUnpaired, cause)
}

// endCookies drops the cookies Google refused from the saved session of generation gen
// and keeps whatever pairing it holds, so nothing tries those cookies again; the card
// reads "cookies ended" until the owner pastes new ones.
func (m *Messages) endCookies(gen uint64, cause error) error {
	ok, err := m.amend(gen, func(ad *libgm.AuthData) { ad.SetCookies(nil) })
	if err != nil || !ok {
		return cmp.Or(err, errReplaced)
	}
	m.set("cookies ended", "")
	return fmt.Errorf("%w: %s", errCookiesEnded, why(cause))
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
func (m *Messages) Stream(parent context.Context, since time.Time, fn func(raw []byte, t Text) error, covered func(time.Time) error) error {
	ad, gen := m.current()
	if !paired(ad) {
		return errors.New("the texts link is not paired")
	}
	// A pairing the owner makes stops this stream (stopStream) before its session is saved.
	ctx, stop := context.WithCancel(parent)
	self := &stream{gen: gen, stop: stop, done: make(chan struct{})}
	m.mu.Lock()
	m.run = self
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		if m.run == self {
			m.run = nil
		}
		m.mu.Unlock()
		stop()
		close(self.done)
	}()
	cli := libgm.NewClient(ad, nil, m.logger(), m.settings())
	q := &evq{more: make(chan struct{}, 1)}
	// A refreshed token is saved by the goroutine that refreshed it, before libgm goes on
	// (refreshAuthToken triggers AuthTokenRefreshed once it holds the new token, client.go):
	// a refresh still in flight or queued when the stream stops is saved all the same.
	cli.SetEventHandler(func(e any) {
		if _, ok := e.(*events.AuthTokenRefreshed); ok {
			if err := m.save(gen, cli.AuthData); err != nil {
				q.push(fmt.Errorf("saving the refreshed token: %w", err))
			}
			return
		}
		q.push(e)
	})
	// A config that fails to load is passed over, as the bridge does (client.go Connect);
	// one that names no account means the cookies no longer sign in.
	if err := cli.FetchConfig(ctx); err == nil && cli.Config.GetDeviceInfo().GetEmail() == "" {
		return m.endCookies(gen, errNoEmail)
	}
	// The stream's end reaches libgm only through Disconnect, which retires the long
	// poll's listen id before closing it. On the stream's own context the poll's read
	// would fail first and libgm's loop (longpoll.go doLongPoll) would go round once
	// more, refreshing the token after this link's last save: a restart then presents a
	// token Google has replaced and is signed out (CI server run 46741707998).
	if err := cli.Connect(context.WithoutCancel(ctx)); err != nil {
		return m.ended(gen, cli, err)
	}
	m.mu.Lock()
	m.convs = map[string]*gmproto.Conversation{}
	m.mu.Unlock()
	m.streaming()
	// A read-back runs beside the stream, as the bridge's resync does (handlegmessages.go:
	// go syncMissedEvents): texts pushed while it waits on the phone land at once, and one
	// that fails leaves the stream up and the cursor where it was, for the next
	// BROWSER_ACTIVE to read back from. What it read comes back to this loop, the only one
	// that lands, so a text both pushed and read back lands once.
	reads, stopReads := context.WithCancel(ctx)
	// The session is saved once more as the stream stops: libgm takes the cookies Google
	// sets on every answer (UpdateCookiesFromResponse), and the next start presents them.
	defer func() {
		stopReads()
		cli.Disconnect()
		if err := m.save(gen, cli.AuthData); err != nil && m.Log != nil {
			m.Log.Printf("texts: saving the session: %v", err)
		}
	}()
	for {
		select {
		case <-ctx.Done():
			if parent.Err() == nil {
				return errReplaced
			}
			return ctx.Err()
		case <-q.more:
		}
		for _, e := range q.take() {
			switch e := e.(type) {
			case error:
				return m.ended(gen, cli, e)
			case *libgm.WrappedMessage:
				if t, ok := m.text(ctx, cli, e.Message); ok {
					if err := fn(e.Data, t); err != nil {
						return err
					}
				}
			case *gmproto.UserAlertEvent:
				switch a := e.GetAlertType(); a {
				case gmproto.AlertType_BROWSER_INACTIVE, gmproto.AlertType_BROWSER_INACTIVE_FROM_TIMEOUT, gmproto.AlertType_BROWSER_INACTIVE_FROM_INACTIVITY:
					// Another Messages for web session is the active one: Google pushes it, not
					// this link, until the phone makes this session the active one again.
					m.setLive(liveBrowser, words(a.String()))
				case gmproto.AlertType_BROWSER_ACTIVE:
					m.setLive(liveBrowser, "")
					m.setLive(livePhone, "")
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
			case *events.ListenFatalError: // libgm's long poll has stopped
				return m.ended(gen, cli, e.Error)
			case *events.GaiaLoggedOut, *gmproto.RevokePairData:
				return m.unpair(gen, cli, words(event(e)))
			case *events.PingFailed:
				if errors.Is(e.Error, events.ErrRequestedEntityNotFound) {
					return m.unpair(gen, cli, why(e.Error))
				}
				// A ping that fails once is not shown, as the bridge sends no state for it
				// (handlegmessages.go: ErrorCount > 1); libgm counts only the pings it sends
				// (longpoll.go sendFails), so one shown is cleared by PhoneRespondingAgain.
				if e.ErrorCount > 1 {
					m.setLive(livePhone, why(e.Error))
				}
			case *events.PhoneNotResponding:
				m.setLive(livePhone, words(event(e)))
			case *events.PhoneRespondingAgain:
				m.setLive(livePhone, "")
			case *events.ListenTemporaryError: // libgm's long poll tries again by itself
				m.setLive(liveListen, why(e.Error))
			case *events.ListenRecovered:
				m.setLive(liveListen, "")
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
