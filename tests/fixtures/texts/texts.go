// Package texts is a fake Google Messages at the boundary libgm speaks: Messages for
// web's config, the Tachyon registration and
// messaging endpoints (pblite over HTTP, the long poll included) and the phone behind
// them. Pairing runs UKEY2 as the phone does: the emoji comes from the handshake, and
// the owner's tap on the phone must pick that same emoji. Every Google host maps onto
// this one server (the texts link's transport rewrites them in tests), so paths are
// the real ones.
//
// Control endpoints stand in for the owner's phone and the people texting:
//
//	POST /control/phone      {"online","pairable"} the phone's state (both true at start)
//	POST /control/phone_tap  {"emoji"} the owner taps an emoji on the phone -> {"paired"}
//	POST /control/cookies    a session signed in elsewhere (a private window) -> the cookie map
//	POST /control/inject     {"conversation_id","message_id","sender","name","text","ts_ms","quiet","own"} a text arrives (quiet: the phone keeps it and pushes it to no session; own: the owner sent it from the phone to the sender)
//	POST /control/token_ttl  {"seconds"} the lifetime of tokens issued from now on
//	POST /control/refresh    {"hold"} whether token refreshes wait (held) before Google answers them; false lets the held ones through
//	POST /control/sign_out   {"web"} the account signs Messages out on the phone (GaiaLoggedOut); web: the Google session the cookies came from ends with it
//	POST /control/cookies_end Google ends the session the cookies came from: config names no account, SignInGaia and the long poll answer 401
//	POST /control/phone_replaced the account's phone is replaced by another (a new registration): the paired one is gone
//	POST /control/revoke     the owner removes the link from the phone's device pairing: the phone sends the pair event that revokes it (RevokePairData) and Google forgets the pairing
//	POST /control/gone       Google forgets the link's pairing: its token refresh, long poll and messages answer 404 (Requested entity was not found) until a new sign-in registers a key
//	POST /control/tap_ttl    {"seconds"} how long the phone waits for the owner's tap from now on before it answers that the verification timed out (0: the request's own TTL)
//	POST /control/fail_active {"count"} Google answers the link's next count GET_UPDATES (the request that makes its session the active one) with 400, which libgm does not retry
//	POST /control/alert      {"type"} the phone tells the active session a user alert (gmproto.AlertType name, e.g. BROWSER_INACTIVE)
//	POST /control/poll       {"status"} Google ends the open long polls and answers new ones with this status (0: as usual)
//	POST /control/redeliver  {"on"} whether a long poll opened later is handed what was pushed while none was open (on at start)
//	POST /control/browser_active  the phone tells the active session again that it is the active one
//	POST /control/fail_lists {"count","silent"} the phone fails its next count ListConversations: it answers what the link cannot read, or (silent) nothing
//	POST /control/hold_lists {"count"} the phone holds its answers to its next count ListConversations, each listing the conversations as they stood when asked; count 0 sends those it holds
//	GET  /control/state      {"signed_in","pairing","paired","listeners","refreshes","holding","emoji","reads","lists","failed","lists_held","failed_active"}
//	GET  /control/requests   every request, byte-exact
//
// The phone keeps every conversation's texts and answers the link's reads of them
// (ListConversations, ListMessages, newest first); it tells a session it is the active
// one (BROWSER_ACTIVE) when the session asks for its updates (GET_UPDATES, which libgm
// also sends after a long-poll gap and after hours without data: longpoll.go).
package texts

import (
	"bytes"
	"cmp"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.mau.fi/mautrix-gmessages/pkg/libgm/crypto"
	"go.mau.fi/mautrix-gmessages/pkg/libgm/gmproto"
	pbliteLib "go.mau.fi/util/pblite"
	"google.golang.org/protobuf/proto"

	"plebian/tests/fixtures"
)

// Cookies is what a Google sign-in leaves, by name, as mautrix-gmessages lists them
// (pkg/connector/login.go): the ones libgm needs for Messages' Google-account pairing.
var Cookies = []string{"SID", "HSID", "SSID", "APISID", "SAPISID", "OSID"}

// Message is one text as the control API takes it.
type Message struct {
	ConversationID string `json:"conversation_id"`
	MessageID      string `json:"message_id"`
	Sender         string `json:"sender"` // the sender's number
	Name           string `json:"name"`   // the sender's contact name, if any
	Text           string `json:"text"`
	TsMs           int64  `json:"ts_ms"`
	Quiet          bool   `json:"quiet"` // the phone keeps it and pushes it to no session (a push Google lost)
	Own            bool   `json:"own"`   // the owner sent it from the phone: the phone reports it as its own outgoing text
}

type phone struct {
	online, pairable bool
	regID            uuid.UUID
	ts               uint64 // the phone's registration stamp, libgm's DestPhoneID
}

// pairing is one Gaia pairing attempt the phone is answering.
type pairing struct {
	key          *ecdh.PrivateKey
	commitment   []byte
	clientInit   []byte // the Ukey2Message bytes of CLIENT_INIT
	serverInit   []byte // the Ukey2Message bytes of SERVER_INIT
	emoji        string // derived once CLIENT_FINISH arrives
	keys         *crypto.AESCTRHelper
	finishID     string        // the request waiting for the owner's tap
	tapped       chan string   // the emoji the owner tapped
	deadline     time.Time     // the request's TTL
	done         chan struct{} // closed when the attempt ends
	verification int32
}

type conversation struct {
	c    *gmproto.Conversation
	msgs []*gmproto.Message // oldest first
}

// GM is the fake's state.
type GM struct {
	User string

	mu         sync.Mutex
	cookies    map[string]string // the signed-in session; nil before a sign-in
	refreshKey *ecdsa.PublicKey  // the browser's key, sent with SignInGaia
	token      []byte            // the only token accepted
	ttl        time.Duration
	refreshes  int
	hold       chan struct{} // while set, a refresh waits for it to close
	holding    int           // refreshes waiting
	browser    *gmproto.Device
	phone      phone
	pair       *pairing
	keys       *crypto.AESCTRHelper // after pairing
	session    string               // the active session (GET_UPDATES)
	held       []*gmproto.OutgoingRPCData
	convs      map[string]*conversation
	waiting    []*gmproto.Message // texts the phone has not pushed yet
	out        [][]byte           // long-poll payloads, in order
	delivered  int                // payloads some listener has taken
	listeners  int
	poll       int  // the long poll's answer while not 0
	gone       bool // Google has forgotten the pairing: 404 until a new sign-in
	tapTTL     time.Duration
	failActive int  // GET_UPDATES Google fails from now on
	activeFail int  // GET_UPDATES Google failed
	redeliver  bool // a long poll opened later is handed what no open one took
	reads      int  // ListMessages the phone answered
	lists      int  // ListConversations the phone answered
	failLists  int  // ListConversations the phone fails from now on
	failSilent bool // failing, the phone answers nothing (else what the link cannot read)
	failed     int  // ListConversations the phone failed
	changed    chan struct{}
	seq        int
	log        *fixtures.Log
	holdLists  int      // ListConversations whose answers the phone holds from now on
	listsHeld  []func() // the answers it holds, each sent by calling it (g.mu held)
}

// New returns a Google account (user) with a phone that is online and has account
// pairing turned on.
func New(user string) *GM {
	return &GM{User: user, ttl: 24 * time.Hour, changed: make(chan struct{}), log: fixtures.NewLog(), redeliver: true,
		phone: phone{online: true, pairable: true, regID: uuid.New(), ts: uint64(time.Now().UnixMicro())},
		convs: map[string]*conversation{}}
}

func (g *GM) notify() { close(g.changed); g.changed = make(chan struct{}) }

const contentPBLite = "application/json+protobuf"

func writePB(w http.ResponseWriter, status int, m proto.Message) {
	b, err := pbliteMarshal(m)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", contentPBLite)
	w.WriteHeader(status)
	w.Write(b)
}

var pbliteMarshal = func(m proto.Message) ([]byte, error) { return pbliteLib.Marshal(m) }

func readPB(r *http.Request, m proto.Message) error {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	return pbliteLib.Unmarshal(b, m)
}

// unauthorized is Google's answer to a stale token or missing cookies (libgm's
// events.ErrInvalidCredentials).
func unauthorized(w http.ResponseWriter) {
	writePB(w, 401, &gmproto.ErrorResponse{Type: 16, Message: "Request had invalid authentication credentials. Expected OAuth 2 access token, login cookie or other valid authentication credential. See https://developers.google.com/identity/sign-in/web/devconsole-project."})
}

// signedIn checks the request carries the signed-in session's cookies, and its
// SAPISIDHASH when the request carries one.
func (g *GM) signedIn(r *http.Request) bool {
	g.mu.Lock()
	want := g.cookies
	g.mu.Unlock()
	if want == nil {
		return false
	}
	for _, name := range Cookies {
		c, err := r.Cookie(name)
		if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(want[name])) != 1 {
			return false
		}
	}
	if a := r.Header.Get("Authorization"); strings.HasPrefix(a, "SAPISIDHASH ") {
		ts, sum, ok := strings.Cut(strings.TrimPrefix(a, "SAPISIDHASH "), "_")
		h := sha1.Sum([]byte(ts + " " + want["SAPISID"] + " https://messages.google.com"))
		if !ok || sum != hex.EncodeToString(h[:]) {
			return false
		}
	}
	return true
}

func (g *GM) tokenOK(t []byte) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.token != nil && subtle.ConstantTimeCompare(t, g.token) == 1
}

func (g *GM) newToken() *gmproto.TokenData {
	g.token = make([]byte, 32)
	rand.Read(g.token)
	return &gmproto.TokenData{TachyonAuthToken: g.token, TTL: g.ttl.Microseconds()}
}

// issue signs the account in: a fresh cookie set.
func (g *GM) issue() map[string]string {
	c := map[string]string{}
	for _, name := range Cookies {
		c[name] = fixtures.Secret(16)
	}
	g.mu.Lock()
	g.cookies = c
	g.mu.Unlock()
	return c
}

// Handler serves the Google hosts and the control API.
func (g *GM) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /web/config", g.config)
	mux.HandleFunc("POST /control/phone", func(w http.ResponseWriter, r *http.Request) {
		var x struct{ Online, Pairable *bool }
		if !fixtures.ReadJSON(w, r, &x) {
			return
		}
		g.mu.Lock()
		if x.Pairable != nil {
			g.phone.pairable = *x.Pairable
		}
		var held []*gmproto.OutgoingRPCData
		if x.Online != nil {
			g.phone.online = *x.Online
			if g.phone.online {
				held, g.held = g.held, nil
			}
		}
		g.mu.Unlock()
		for _, d := range held {
			g.handle(d, 0)
		}
		g.push()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/phone_tap", func(w http.ResponseWriter, r *http.Request) {
		var x struct{ Emoji string }
		if !fixtures.ReadJSON(w, r, &x) {
			return
		}
		g.mu.Lock()
		p := g.pair
		g.mu.Unlock()
		if p == nil || p.finishID == "" {
			fixtures.WriteJSON(w, 409, map[string]string{"error": "no pairing is waiting for a tap"})
			return
		}
		select {
		case p.tapped <- x.Emoji:
		case <-p.done:
		}
		<-p.done
		fixtures.WriteJSON(w, 200, map[string]bool{"paired": x.Emoji == p.emoji})
	})
	mux.HandleFunc("POST /control/cookies", func(w http.ResponseWriter, r *http.Request) {
		fixtures.WriteJSON(w, 200, g.issue())
	})
	mux.HandleFunc("POST /control/inject", func(w http.ResponseWriter, r *http.Request) {
		var m Message
		if !fixtures.ReadJSON(w, r, &m) {
			return
		}
		if m.ConversationID == "" || m.Sender == "" || m.Text == "" {
			fixtures.WriteJSON(w, 400, map[string]string{"error": "conversation_id, sender and text are required"})
			return
		}
		fixtures.WriteJSON(w, 200, g.Inject(m))
	})
	mux.HandleFunc("POST /control/token_ttl", func(w http.ResponseWriter, r *http.Request) {
		var x struct{ Seconds int64 }
		if !fixtures.ReadJSON(w, r, &x) {
			return
		}
		g.mu.Lock()
		g.ttl = time.Duration(x.Seconds) * time.Second
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/refresh", func(w http.ResponseWriter, r *http.Request) {
		var x struct{ Hold bool }
		if !fixtures.ReadJSON(w, r, &x) {
			return
		}
		g.mu.Lock()
		if x.Hold && g.hold == nil {
			g.hold = make(chan struct{})
		} else if !x.Hold && g.hold != nil {
			close(g.hold)
			g.hold = nil
		}
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/browser_active", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		if g.keys != nil && g.session != "" {
			g.update(&gmproto.UpdateEvents{Event: &gmproto.UpdateEvents_UserAlertEvent{UserAlertEvent: &gmproto.UserAlertEvent{AlertType: gmproto.AlertType_BROWSER_ACTIVE}}})
		}
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/fail_lists", func(w http.ResponseWriter, r *http.Request) {
		var x struct {
			Count  int
			Silent bool
		}
		if !fixtures.ReadJSON(w, r, &x) {
			return
		}
		g.mu.Lock()
		g.failLists, g.failSilent = x.Count, x.Silent
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/hold_lists", func(w http.ResponseWriter, r *http.Request) {
		var x struct{ Count int }
		if !fixtures.ReadJSON(w, r, &x) {
			return
		}
		g.mu.Lock()
		if g.holdLists = x.Count; x.Count == 0 {
			for _, send := range g.listsHeld {
				send()
			}
			g.listsHeld = nil
		}
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/sign_out", func(w http.ResponseWriter, r *http.Request) {
		var x struct{ Web bool }
		json.NewDecoder(r.Body).Decode(&x) // no body: the phone alone
		g.mu.Lock()
		session := g.session
		g.token, g.keys, g.session = nil, nil, ""
		// libgm reads a GET_UPDATES event holding only these bytes as the account signed out.
		g.emit(&gmproto.RPCMessageData{SessionID: session, Action: gmproto.ActionType_GET_UPDATES, UnencryptedData: []byte{0x72, 0x00}})
		if x.Web {
			g.cookies = nil
		}
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/cookies_end", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.cookies = nil
		g.notify() // the open long polls end; the next is answered 401
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/phone_replaced", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.phone.regID, g.phone.ts = uuid.New(), uint64(time.Now().UnixMicro())
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/revoke", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		data, _ := proto.Marshal(&gmproto.RPCPairData{Event: &gmproto.RPCPairData_Revoked{Revoked: &gmproto.RevokePairData{RevokedDevice: g.browserOrEmpty()}}})
		g.emitRoute(gmproto.BugleRoute_PairEvent, data)
		g.token, g.keys, g.session = nil, nil, ""
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/gone", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.gone, g.keys, g.session = true, nil, ""
		g.notify() // the open long polls end; the next is answered 404
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/tap_ttl", func(w http.ResponseWriter, r *http.Request) {
		var x struct{ Seconds int64 }
		if !fixtures.ReadJSON(w, r, &x) {
			return
		}
		g.mu.Lock()
		g.tapTTL = time.Duration(x.Seconds) * time.Second
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/fail_active", func(w http.ResponseWriter, r *http.Request) {
		var x struct{ Count int }
		if !fixtures.ReadJSON(w, r, &x) {
			return
		}
		g.mu.Lock()
		g.failActive = x.Count
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/alert", func(w http.ResponseWriter, r *http.Request) {
		var x struct{ Type string }
		if !fixtures.ReadJSON(w, r, &x) {
			return
		}
		a, ok := gmproto.AlertType_value[x.Type]
		if !ok {
			fixtures.WriteJSON(w, 400, map[string]string{"error": "no such alert type"})
			return
		}
		g.mu.Lock()
		if g.keys != nil && g.session != "" {
			g.update(&gmproto.UpdateEvents{Event: &gmproto.UpdateEvents_UserAlertEvent{UserAlertEvent: &gmproto.UserAlertEvent{AlertType: gmproto.AlertType(a)}}})
		}
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/poll", func(w http.ResponseWriter, r *http.Request) {
		var x struct{ Status int }
		if !fixtures.ReadJSON(w, r, &x) {
			return
		}
		g.mu.Lock()
		g.poll = x.Status
		g.notify()
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /control/redeliver", func(w http.ResponseWriter, r *http.Request) {
		var x struct{ On bool }
		if !fixtures.ReadJSON(w, r, &x) {
			return
		}
		g.mu.Lock()
		g.redeliver = x.On
		g.mu.Unlock()
		fixtures.WriteJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /control/state", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		emoji := ""
		if g.pair != nil {
			emoji = g.pair.emoji
		}
		fixtures.WriteJSON(w, 200, map[string]any{"signed_in": g.cookies != nil, "pairing": g.pair != nil, "paired": g.keys != nil,
			"listeners": g.listeners, "refreshes": g.refreshes, "holding": g.holding, "emoji": emoji, "reads": g.reads, "lists": g.lists, "failed": g.failed, "lists_held": len(g.listsHeld),
			"failed_active": g.activeFail})
	})
	mux.HandleFunc("GET /control/requests", func(w http.ResponseWriter, r *http.Request) {
		fixtures.WriteJSON(w, 200, g.log.List())
	})
	rpc := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case r.Method != "POST":
			http.NotFound(w, r)
		case strings.HasSuffix(p, ".Registration/SignInGaia"):
			g.signInGaia(w, r)
		case strings.HasSuffix(p, ".Registration/RegisterRefresh"):
			g.registerRefresh(w, r)
		case strings.HasSuffix(p, ".Messaging/ReceiveMessages"):
			g.receive(w, r)
		case strings.HasSuffix(p, ".Messaging/SendMessage"):
			g.sendMessage(w, r)
		case strings.HasSuffix(p, ".Messaging/AckMessages"):
			var x gmproto.AckMessageRequest
			if readPB(r, &x) != nil || !g.tokenOK(x.GetAuthData().GetTachyonAuthToken()) {
				unauthorized(w)
				return
			}
			writePB(w, 200, &gmproto.OutgoingRPCResponse{})
		default:
			http.NotFound(w, r)
		}
	})
	root := http.NewServeMux()
	root.Handle("/control/", mux)
	root.Handle("/", g.log.Recording(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/$rpc/") {
			rpc.ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})))
	return root
}

// config is Messages for web's config: the account's email only for a signed-in session.
func (g *GM) config(w http.ResponseWriter, r *http.Request) {
	info := &gmproto.Config_DeviceInfo{}
	if g.signedIn(r) {
		info = &gmproto.Config_DeviceInfo{Email: g.User, DeviceID: uuid.NewString()}
	}
	writePB(w, 200, &gmproto.Config{ClientVersion: "2026090200", ServerVersion: "fixture", DeviceInfo: info})
}

func (g *GM) signInGaia(w http.ResponseWriter, r *http.Request) {
	var x gmproto.SignInGaiaRequest
	if err := readPB(r, &x); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if !g.signedIn(r) {
		unauthorized(w)
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	resp := &gmproto.SignInGaiaResponse{Header: &gmproto.SignInGaiaResponse_Header{UnknownInt2: 1, UnknownTimestamp: time.Now().UnixMicro()}}
	if key := x.GetInner().GetSomeData().GetSomeData(); key != nil {
		pub, err := x509.ParsePKIXPublicKey(key)
		ek, ok := pub.(*ecdsa.PublicKey)
		if err != nil || !ok {
			http.Error(w, "bad key", 400)
			return
		}
		g.refreshKey = ek
		g.gone = false
		resp.TokenData = g.newToken()
		g.browser = &gmproto.Device{UserID: 1, SourceID: strings.ToUpper(uuid.NewString()), Network: "GDitto"}
		resp.DeviceData = &gmproto.SignInGaiaResponse_DeviceData{DeviceWrapper: &gmproto.SignInGaiaResponse_DeviceData_DeviceWrapper{Device: g.browser}}
		if g.phone.pairable {
			reg := g.phone.regID.String()
			resp.DeviceData.UnknownItems2 = []*gmproto.RPCGaiaData_UnknownContainer_Item2_Item1{{DestOrSourceUUID: reg, UnknownInt4: 1, LanguageCode: "en", UnknownBigInt7: g.phone.ts}}
			resp.DeviceData.UnknownItems3 = []*gmproto.RPCGaiaData_UnknownContainer_Item4{{DestOrSourceUUID: reg, UnknownInt3: 1, UnknownInt4: 6,
				UnknownTimestampMicroseconds: time.Now().UnixMicro(), Item8: &gmproto.RPCGaiaData_UnknownContainer_Item4_Item8{UnknownInt1: 1, UnknownTimestamp: g.phone.ts}}}
		}
	}
	writePB(w, 200, resp)
}

func (g *GM) registerRefresh(w http.ResponseWriter, r *http.Request) {
	var x gmproto.RegisterRefreshRequest
	if err := readPB(r, &x); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if g.forgotten(w) {
		return
	}
	if !g.tokenOK(x.GetMessageAuth().GetTachyonAuthToken()) {
		unauthorized(w)
		return
	}
	g.mu.Lock()
	hold := g.hold
	if hold != nil {
		g.holding++
	}
	g.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-r.Context().Done():
		}
		g.mu.Lock()
		g.holding--
		g.mu.Unlock()
		if r.Context().Err() != nil {
			return
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", x.GetMessageAuth().GetRequestID(), x.GetUnixTimestamp())))
	if g.refreshKey == nil || !ecdsa.VerifyASN1(g.refreshKey, sum[:], x.GetSignature()) {
		unauthorized(w)
		return
	}
	g.refreshes++
	writePB(w, 200, &gmproto.RegisterRefreshResponse{TokenData: g.newToken()})
}

// receive is the long poll: "[[" at once, then one payload per event (a heartbeat
// while nothing happens, within libgm's one-minute read timeout), as Google streams it.
func (g *GM) receive(w http.ResponseWriter, r *http.Request) {
	var x gmproto.ReceiveMessagesRequest
	if err := readPB(r, &x); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if g.forgotten(w) {
		return
	}
	if !g.tokenOK(x.GetAuth().GetTachyonAuthToken()) || !g.signedIn(r) {
		unauthorized(w)
		return
	}
	g.mu.Lock()
	status := g.poll
	g.mu.Unlock()
	switch status {
	case 0:
	case 401:
		unauthorized(w)
		return
	case 403: // libgm's events.ErrCallerNoPermission
		writePB(w, 403, &gmproto.ErrorResponse{Type: 7, Message: "The caller does not have permission"})
		return
	default:
		http.Error(w, http.StatusText(status), status)
		return
	}
	// The stream's place is taken before it opens: what is pushed once the link reads
	// the opening is this stream's.
	g.mu.Lock()
	g.listeners++
	next := g.delivered
	if !g.redeliver { // libgm longpoll.go: events sent while the connection was down may not be redelivered
		next = len(g.out)
	}
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.listeners--
		g.mu.Unlock()
	}()
	f, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", contentPBLite)
	w.WriteHeader(200)
	io.WriteString(w, "[[")
	if f != nil {
		f.Flush()
	}
	heartbeat := time.NewTicker(30 * time.Second) // half libgm's read timeout (longpoll.go)
	defer heartbeat.Stop()
	first := true
	write := func(b []byte) bool {
		if !first {
			b = append([]byte{','}, b...)
		}
		first = false
		if _, err := w.Write(b); err != nil {
			return false
		}
		if f != nil {
			f.Flush()
		}
		return true
	}
	for {
		g.mu.Lock()
		if g.poll != 0 {
			g.mu.Unlock()
			return
		}
		batch, wait := g.out[next:], g.changed
		next = len(g.out)
		if next > g.delivered {
			g.delivered = next
		}
		g.mu.Unlock()
		for _, p := range batch {
			if !write(p) {
				return
			}
		}
		g.mu.Lock()
		ended := g.cookies == nil // the Google session ended: this poll's last payloads are out
		g.mu.Unlock()
		if ended {
			return
		}
		select {
		case <-wait:
		case <-heartbeat.C:
			b, _ := pbliteMarshal(&gmproto.LongPollingPayload{Heartbeat: &gmproto.EmptyArr{}})
			if !write(b) {
				return
			}
		case <-r.Context().Done():
			return
		}
	}
}

// emit queues one data event for the long poll; the caller holds g.mu.
func (g *GM) emit(d *gmproto.RPCMessageData) {
	d.Timestamp = time.Now().UnixMicro()
	data, _ := proto.Marshal(d)
	g.emitRoute(gmproto.BugleRoute_DataEvent, data)
}

// emitRoute pushes one long-poll payload on route; the caller holds g.mu.
func (g *GM) emitRoute(route gmproto.BugleRoute, data []byte) {
	mobile := proto.Clone(g.browserOrEmpty()).(*gmproto.Device)
	mobile.SourceID = strings.ToLower(mobile.SourceID)
	b, _ := pbliteMarshal(&gmproto.LongPollingPayload{Data: &gmproto.IncomingRPCMessage{
		ResponseID: uuid.NewString(), BugleRoute: route, MessageType: gmproto.MessageType_BUGLE_MESSAGE,
		Mobile: mobile, Browser: g.browserOrEmpty(), MessageData: data}})
	g.out = append(g.out, b)
	g.notify()
}

// forgotten answers 404 while Google has forgotten the pairing (libgm's
// events.ErrRequestedEntityNotFound).
func (g *GM) forgotten(w http.ResponseWriter) bool {
	g.mu.Lock()
	gone := g.gone
	g.mu.Unlock()
	if gone {
		writePB(w, 404, &gmproto.ErrorResponse{Type: 5, Message: "Requested entity was not found."})
	}
	return gone
}

func (g *GM) browserOrEmpty() *gmproto.Device {
	if g.browser == nil {
		return &gmproto.Device{}
	}
	return g.browser
}

// respond answers one request on the long poll, encrypted with the pairing's keys.
func (g *GM) respond(req *gmproto.OutgoingRPCData, m proto.Message) {
	b, _ := proto.Marshal(m)
	enc, err := g.keys.Encrypt(b)
	if err != nil {
		return
	}
	g.emit(&gmproto.RPCMessageData{SessionID: req.RequestID, Action: req.Action, EncryptedData: enc})
}

func (g *GM) sendMessage(w http.ResponseWriter, r *http.Request) {
	var x gmproto.OutgoingRPCMessage
	if err := readPB(r, &x); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if g.forgotten(w) {
		return
	}
	if !g.tokenOK(x.GetAuth().GetTachyonAuthToken()) {
		unauthorized(w)
		return
	}
	var d gmproto.OutgoingRPCData
	if err := proto.Unmarshal(x.GetData().GetMessageData(), &d); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	g.mu.Lock()
	fail := d.Action == gmproto.ActionType_GET_UPDATES && g.failActive > 0
	if fail {
		g.failActive--
		g.activeFail++
	}
	g.mu.Unlock()
	if fail {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	writePB(w, 200, &gmproto.OutgoingRPCResponse{Timestamp: proto.String(strconv.FormatInt(time.Now().UnixMicro(), 10))})
	g.mu.Lock()
	ours := false
	for _, id := range x.GetDestRegistrationIDs() {
		ours = ours || id == g.phone.regID.String()
	}
	online := g.phone.online
	if ours && !online {
		g.held = append(g.held, &d) // the phone gets it when it comes back
	}
	g.mu.Unlock()
	if ours && online {
		go g.handle(&d, time.Duration(x.GetTTL())*time.Microsecond)
	}
}

// handle is the phone answering one request.
func (g *GM) handle(d *gmproto.OutgoingRPCData, ttl time.Duration) {
	switch d.Action {
	case gmproto.ActionType_CREATE_GAIA_PAIRING_CLIENT_INIT:
		g.clientInit(d)
	case gmproto.ActionType_CREATE_GAIA_PAIRING_CLIENT_FINISHED:
		g.clientFinished(d, ttl)
	case gmproto.ActionType_CANCEL_GAIA_PAIRING:
		g.mu.Lock()
		if p := g.pair; p != nil && p.finishID == "" {
			g.pair = nil
		}
		g.mu.Unlock()
	default:
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.keys == nil {
			return
		}
		var plain []byte
		if d.EncryptedProtoData != nil {
			var err error
			if plain, err = g.keys.Decrypt(d.EncryptedProtoData); err != nil {
				return
			}
		}
		switch d.Action {
		case gmproto.ActionType_GET_UPDATES:
			g.session = d.SessionID
			g.update(&gmproto.UpdateEvents{Event: &gmproto.UpdateEvents_UserAlertEvent{UserAlertEvent: &gmproto.UserAlertEvent{AlertType: gmproto.AlertType_BROWSER_ACTIVE}}})
			g.flushWaiting()
		case gmproto.ActionType_LIST_CONVERSATIONS:
			if g.failLists > 0 {
				g.failLists--
				g.failed++
				if !g.failSilent { // the request's answer as another action's: libgm reads the wrong type
					g.respond(&gmproto.OutgoingRPCData{RequestID: d.RequestID, Action: gmproto.ActionType_LIST_MESSAGES}, &gmproto.ListMessagesResponse{})
				}
				return
			}
			var q gmproto.ListConversationsRequest
			proto.Unmarshal(plain, &q)
			var cs []*gmproto.Conversation
			for _, c := range g.convs {
				cs = append(cs, c.c)
			}
			slices.SortFunc(cs, func(a, b *gmproto.Conversation) int {
				return cmp.Compare(b.LastMessageTimestamp, a.LastMessageTimestamp)
			})
			answer := proto.Clone(&gmproto.ListConversationsResponse{Conversations: cs[:min(len(cs), int(q.Count))]}) // as they stand now
			send := func() {
				g.lists++
				g.respond(d, answer)
			}
			if g.holdLists > 0 {
				g.holdLists--
				g.listsHeld = append(g.listsHeld, send)
				return
			}
			send()
		case gmproto.ActionType_LIST_MESSAGES:
			var q gmproto.ListMessagesRequest
			proto.Unmarshal(plain, &q)
			var ms []*gmproto.Message
			if c := g.convs[q.ConversationID]; c != nil {
				for i := len(c.msgs) - 1; i >= 0 && len(ms) < int(q.Count); i-- {
					ms = append(ms, c.msgs[i])
				}
				g.reads++
				g.respond(d, &gmproto.ListMessagesResponse{Messages: ms, TotalMessages: int64(len(c.msgs))})
			}
		case gmproto.ActionType_IS_BUGLE_DEFAULT:
			g.respond(d, &gmproto.IsBugleDefaultResponse{Success: true})
		case gmproto.ActionType_NOTIFY_DITTO_ACTIVITY:
			g.respond(d, &gmproto.NotifyDittoActivityResponse{})
		case gmproto.ActionType_GET_CONVERSATION:
			var q gmproto.GetConversationRequest
			proto.Unmarshal(plain, &q)
			if c := g.convs[q.ConversationID]; c != nil {
				g.respond(d, &gmproto.GetConversationResponse{Conversation: c.c})
			}
		}
	}
}

func (g *GM) clientInit(d *gmproto.OutgoingRPCData) {
	var c gmproto.GaiaPairingRequestContainer
	var m gmproto.Ukey2Message
	var ci gmproto.Ukey2ClientInit
	if proto.Unmarshal(d.UnencryptedProtoData, &c) != nil || proto.Unmarshal(c.Data, &m) != nil ||
		m.MessageType != gmproto.Ukey2Message_CLIENT_INIT || proto.Unmarshal(m.MessageData, &ci) != nil || len(ci.CipherCommitments) == 0 {
		return
	}
	key, _ := ecdh.P256().GenerateKey(rand.Reader)
	pub := key.PublicKey().Bytes() // 0x04 || X || Y
	random := make([]byte, 32)
	rand.Read(random)
	si, _ := proto.Marshal(&gmproto.Ukey2ServerInit{Version: 1, Random: random, HandshakeCipher: gmproto.Ukey2HandshakeCipher_P256_SHA512,
		PublicKey: &gmproto.GenericPublicKey{Type: gmproto.PublicKeyType_EC_P256, PublicKey: &gmproto.GenericPublicKey_EcP256PublicKey{
			EcP256PublicKey: &gmproto.EcP256PublicKey{X: append([]byte{0}, pub[1:33]...), Y: append([]byte{0}, pub[33:]...)}}}})
	serverInit, _ := proto.Marshal(&gmproto.Ukey2Message{MessageType: gmproto.Ukey2Message_SERVER_INIT, MessageData: si})
	resp, _ := proto.Marshal(&gmproto.GaiaPairingResponseContainer{UnknownInt3: 1, SessionUUID: c.PairingAttemptID, Data: serverInit,
		ConfirmedVerificationCodeVersion: 1, ConfirmedKeyDerivationVersion: 1})
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pair = &pairing{key: key, commitment: ci.CipherCommitments[0].Commitment, clientInit: c.Data, serverInit: serverInit,
		tapped: make(chan string), done: make(chan struct{}), verification: 1}
	g.emit(&gmproto.RPCMessageData{SessionID: d.RequestID, Action: d.Action, UnencryptedData: resp})
}

func (g *GM) clientFinished(d *gmproto.OutgoingRPCData, ttl time.Duration) {
	g.mu.Lock()
	p := g.pair
	g.mu.Unlock()
	var c gmproto.GaiaPairingRequestContainer
	var m gmproto.Ukey2Message
	var cf gmproto.Ukey2ClientFinished
	if p == nil || proto.Unmarshal(d.UnencryptedProtoData, &c) != nil || proto.Unmarshal(c.Data, &m) != nil ||
		m.MessageType != gmproto.Ukey2Message_CLIENT_FINISH || proto.Unmarshal(m.MessageData, &cf) != nil {
		return
	}
	answer := func(code gmproto.GaiaPairingErrorCode) {
		r := &gmproto.GaiaPairingResponseContainer{}
		if code != gmproto.GaiaPairingErrorCode_NONE {
			r.FinishErrorType, r.FinishErrorCode = 1, code
		}
		b, _ := proto.Marshal(r)
		g.mu.Lock()
		g.emit(&gmproto.RPCMessageData{SessionID: d.RequestID, Action: d.Action, UnencryptedData: b})
		if code != gmproto.GaiaPairingErrorCode_NONE {
			g.pair = nil
		}
		g.mu.Unlock()
		close(p.done)
	}
	sum := sha512.Sum512(c.Data)
	k := cf.GetPublicKey().GetEcP256PublicKey()
	x, y := bytes.TrimLeft(k.GetX(), "\x00"), bytes.TrimLeft(k.GetY(), "\x00")
	raw := make([]byte, 65)
	raw[0] = 4
	copy(raw[33-len(x):33], x)
	copy(raw[65-len(y):], y)
	clientPub, err := ecdh.P256().NewPublicKey(raw)
	if err != nil || !bytes.Equal(sum[:], p.commitment) {
		answer(gmproto.GaiaPairingErrorCode_UKEY2_HANDSHAKE_ERROR)
		return
	}
	emoji, keys, err := derive(p, clientPub)
	if err != nil {
		answer(gmproto.GaiaPairingErrorCode_UKEY2_HANDSHAKE_ERROR)
		return
	}
	g.mu.Lock()
	p.emoji, p.keys, p.finishID = emoji, keys, d.RequestID
	g.mu.Unlock()
	g.mu.Lock()
	if g.tapTTL > 0 {
		ttl = g.tapTTL
	}
	g.mu.Unlock()
	timeout := time.After(ttl)
	select {
	case tapped := <-p.tapped:
		if tapped != emoji {
			answer(gmproto.GaiaPairingErrorCode_WRONG_VERIFICATION_CODE_SELECTED)
			return
		}
		g.mu.Lock()
		g.keys = keys
		g.mu.Unlock()
		answer(gmproto.GaiaPairingErrorCode_NONE)
	case <-timeout:
		answer(gmproto.GaiaPairingErrorCode_VERIFICATION_TIMED_OUT)
	}
}

// Inject delivers a text from someone to the owner's phone, or (Own) one the owner sent
// from the phone, which the phone reports as its own outgoing text; the phone pushes it to
// the linked browser once that browser has an active session.
func (g *GM) Inject(m Message) Message {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.seq++
	if m.MessageID == "" {
		m.MessageID = fmt.Sprintf("in-%d", g.seq)
	}
	if m.TsMs == 0 {
		m.TsMs = time.Now().UnixMilli()
	}
	pid := "p-" + m.Sender
	c := g.convs[m.ConversationID]
	if c == nil {
		c = &conversation{c: &gmproto.Conversation{ConversationID: m.ConversationID, Name: m.Name, DefaultOutgoingID: "1", Type: gmproto.ConversationType_SMS,
			Participants: []*gmproto.Participant{
				{ID: &gmproto.SmallInfo{Type: gmproto.IdentifierType_PHONE, Number: m.Sender, ParticipantID: pid}, FullName: m.Name, FormattedNumber: m.Sender, IsVisible: true},
				{ID: &gmproto.SmallInfo{ParticipantID: "1"}, IsMe: true, IsVisible: true}},
			SimCard: &gmproto.SIMCard{SIMData: &gmproto.SIMData{SIMPayload: &gmproto.SIMPayload{Two: 1, SIMNumber: 1}}}}}
		if m.Name == "" {
			c.c.Name = m.Sender
		}
		g.convs[m.ConversationID] = c
	}
	c.c.LastMessageTimestamp = m.TsMs * 1000
	c.c.LatestMessageID = m.MessageID
	status := gmproto.MessageStatusType_INCOMING_COMPLETE
	if m.Own {
		pid, status = "1", gmproto.MessageStatusType_OUTGOING_COMPLETE
	}
	msg := &gmproto.Message{MessageID: m.MessageID, ConversationID: m.ConversationID, ParticipantID: pid, Type: 1,
		MessageStatus: &gmproto.MessageStatus{Status: status}, Timestamp: m.TsMs * 1000,
		MessageInfo: []*gmproto.MessageInfo{{Data: &gmproto.MessageInfo_MessageContent{MessageContent: &gmproto.MessageContent{Content: m.Text}}}}}
	c.msgs = append(c.msgs, msg)
	if !m.Quiet {
		g.waiting = append(g.waiting, msg)
		g.flushWaiting()
	}
	return m
}

// push hands what the phone holds to the link, now that it may be able to.
func (g *GM) push() {
	g.mu.Lock()
	g.flushWaiting()
	g.mu.Unlock()
}

// flushWaiting pushes the texts the phone holds, one event each, once the phone is
// online, paired and the link has an active session; the caller holds g.mu.
func (g *GM) flushWaiting() {
	if !g.phone.online || g.keys == nil || g.session == "" {
		return
	}
	for _, m := range g.waiting {
		g.update(&gmproto.UpdateEvents{Event: &gmproto.UpdateEvents_MessageEvent{MessageEvent: &gmproto.MessageEvent{Data: []*gmproto.Message{m}}}})
	}
	g.waiting = nil
}

// update pushes one event to the active session; the caller holds g.mu.
func (g *GM) update(ev *gmproto.UpdateEvents) {
	b, _ := proto.Marshal(ev)
	if enc, err := g.keys.Encrypt(b); err == nil {
		g.emit(&gmproto.RPCMessageData{SessionID: g.session, Action: gmproto.ActionType_GET_UPDATES, EncryptedData: enc})
	}
}

// derive is the phone's half of UKEY2 v1 as libgm's pair_google.go computes the
// browser's: the shared secret, the emoji (verification code version 1) and the
// request keys (key derivation version 1).
func derive(p *pairing, clientPub *ecdh.PublicKey) (string, *crypto.AESCTRHelper, error) {
	dh, err := p.key.ECDH(clientPub)
	if err != nil {
		return "", nil, err
	}
	shared := sha256.Sum256(dh)
	info := string(append(append([]byte{}, p.clientInit...), p.serverInit...))
	auth, _ := hkdf.Key(sha256.New, shared[:], []byte("UKEY2 v1 auth"), info, 32)
	next, _ := hkdf.Key(sha256.New, shared[:], []byte("UKEY2 v1 next"), info, 32)
	emoji := emojisV1[int(binary.BigEndian.Uint32(auth))%len(emojisV1)]
	client, _ := hkdf.Key(sha256.New, next, encryptionKeyInfo, "client", 32)
	server, _ := hkdf.Key(sha256.New, next, encryptionKeyInfo, "server", 32)
	both := append([]byte{}, encryptionKeyInfo...)
	if byteHash(client) < byteHash(server) {
		both = append(append(both, client...), server...)
	} else {
		both = append(append(both, server...), client...)
	}
	h := sha256.Sum256(both)
	aes, _ := hkdf.Key(sha256.New, h[:], []byte("Ditto salt 1"), "Ditto info 1", 32)
	mac, _ := hkdf.Key(sha256.New, h[:], []byte("Ditto salt 2"), "Ditto info 2", 32)
	return emoji, &crypto.AESCTRHelper{AESKey: aes, HMACKey: mac}, nil
}

func byteHash(b []byte) (out int32) {
	out = 1
	for _, x := range b {
		out = 31*out + int32(int8(x))
	}
	return out
}
