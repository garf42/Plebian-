// Package api is n.api: the app's only surface (API.md). An unpaired client receives
// nothing and changes nothing; admin actions need a paired device key's signature.
package api

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"plebian/server/clock"
	"plebian/server/door"
	"plebian/server/store"
	"plebian/server/watch"
)

// Commit, Version and Source are set at build time (-ldflags -X); Source is the
// repository the release was built in.
var (
	Commit  = "unknown"
	Version = "dev"
	Source  = ""
)

// Hooks are what other nodes plug in; each is optional.
type Hooks struct {
	Wake       func()                                                      // the loop looks for inbounds
	AudioLive  func(w http.ResponseWriter, r *http.Request, device string) // /v1/audio/live
	AudioFile  func(w http.ResponseWriter, r *http.Request, device string) // /v1/audio/files
	OmiState   func(ctx context.Context, device string, body []byte) error // /v1/omi/state
	Admin      func(ctx context.Context, action string, body []byte) error // signed actions
	Setup      func(w http.ResponseWriter, r *http.Request, card string)   // /v1/setup/{card}
	Week       func(ctx context.Context) (any, error)
	Ask        func(ctx context.Context, text string) error // a question code raises (the phone's notification)
	Decided    func()                                       // a signed decision on a brief item was recorded (This week acts on it)
	SetupCards func(ctx context.Context) (any, error)
}

type Server struct {
	DataDir string // the data drive's directory, for space and days left
	// FirmwareDir holds the Omi firmware package the release carries, if any (n.firmware).
	FirmwareDir string
	S           *store.Store
	Clock       clock.Clock
	Hooks       Hooks
	Log         *log.Logger
	// Door is the door's handler and its open and close (n.door); nil, no door. OnDoorURL is
	// told its URL as its listener opens, and "" as it closes.
	Door      *door.Door
	OnDoorURL func(url string)
	// Node is the box's tailnet node (nil: the tailnet is off, and the door listens on
	// localhost); it answers nil until the node is up. The door's Funnel listener, its
	// certificate and the tailnet keys' expiry are read from it.
	Node   func() Node
	doorMu sync.Mutex
	// doorSyncMu: one doorSync opens a listener at a time (door.go).
	doorSyncMu sync.Mutex
	door       doorPort
	keysMu     sync.Mutex
	seen       sync.Map // device id → the address its last request came from (the phone's node, G303)
}

const maxBody = store.MaxBody

func (a *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"commit": Commit, "version": Version})
	})
	mux.HandleFunc("POST /v1/pair", a.pair)
	auth := func(h func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			dev, ok := a.device(r)
			if !ok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
				a.seen.Store(dev, ap.Addr().Unmap())
			}
			h(w, r, dev)
		}
	}
	mux.HandleFunc("POST /v1/messages", auth(a.postMessage))
	mux.HandleFunc("GET /v1/thread", auth(a.thread))
	mux.HandleFunc("GET /v1/events", auth(a.events))
	mux.HandleFunc("GET /v1/days", auth(a.days))
	mux.HandleFunc("GET /v1/days/{date}", auth(a.day))
	mux.HandleFunc("GET /v1/today", auth(a.today))
	mux.HandleFunc("GET /v1/taps", auth(a.taps))
	mux.HandleFunc("GET /v1/taps/{id}", auth(a.tap))
	mux.HandleFunc("POST /v1/taps", auth(a.postTap))
	mux.HandleFunc("PATCH /v1/taps/{id}", auth(a.patchTap))
	mux.HandleFunc("GET /v1/open", auth(a.open))
	mux.HandleFunc("GET /v1/search", auth(a.search))
	mux.HandleFunc("GET /v1/blobs/{sha}", auth(a.blob))
	mux.HandleFunc("GET /v1/audio/live", auth(func(w http.ResponseWriter, r *http.Request, d string) { a.hook(a.Hooks.AudioLive, w, r, d) }))
	mux.HandleFunc("POST /v1/audio/files", auth(func(w http.ResponseWriter, r *http.Request, d string) { a.hook(a.Hooks.AudioFile, w, r, d) }))
	mux.HandleFunc("POST /v1/omi/state", auth(a.omiState))
	mux.HandleFunc("GET /v1/firmware", auth(a.firmware))
	mux.HandleFunc("GET /v1/firmware/images/{n}", auth(a.firmwareImage))
	mux.HandleFunc("GET /v1/week", auth(a.week))
	mux.HandleFunc("GET /v1/setup", auth(a.setupCards))
	mux.HandleFunc("POST /v1/setup/{card...}", auth(func(w http.ResponseWriter, r *http.Request, d string) {
		// A card the server lacks (one an older app still posts to) answers as any unknown route.
		card := r.PathValue("card")
		fields, ok := cardFields[card]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if a.Hooks.Setup == nil {
			http.Error(w, "", http.StatusNotImplemented)
			return
		}
		if fields != nil {
			b, err := store.ReadAllLimit(r.Body, maxBody)
			if err == nil {
				err = fieldsOnly(b, fields...)
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(b))
		}
		a.Hooks.Setup(w, r, card)
	}))
	mux.HandleFunc("POST /v1/admin/{action}", auth(a.admin))
	return mux
}

func (a *Server) hook(h func(http.ResponseWriter, *http.Request, string), w http.ResponseWriter, r *http.Request, d string) {
	if h == nil {
		http.Error(w, "", http.StatusNotImplemented)
		return
	}
	h(w, r, d)
}

// strictJSON reads one JSON body into v, refusing a field v does not have: a body that
// drifted from API.md is refused whole, never half-taken.
func strictJSON(r io.Reader, v any) error {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// fieldsOnly refuses a JSON object naming a field outside fields.
func fieldsOnly(b []byte, fields ...string) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	for k := range m {
		if !slices.Contains(fields, k) {
			return fmt.Errorf("unknown field %q", k)
		}
	}
	return nil
}

// cardFields are the server's setup cards and the fields each card's body names (API.md),
// checked before the card's own handler reads it. The Texts card reads its own (its cookies,
// an object or a pasted header).
// shortcut: the names live here and in each card's handler, so a field added to a handler
// alone is refused (the app's seam driver goes red); upgrade when the handlers move into
// this package: each decodes its own struct with strictJSON and this table goes.
var cardFields = map[string][]string{
	"model":        {"base_url", "api_key"},
	"model/select": {"provider_id", "model", "role"},
	"storage":      {"bucket"},
	"backups":      {"second_disk", "offsite"},
	"updates":      {"github_token", "mechanic"},
	"texts":        nil,
}

// adminFields are the fields each signed action's body names (API.md).
var adminFields = map[string][]string{
	"approve": {"item", "nonce", "at"},
	"skip":    {"item", "nonce", "at"},
	"deploy":  {"item", "candidate", "nonce", "at"},
	"door":    {"door", "nonce", "at"},
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("content-type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (a *Server) now() string { return a.Clock.Now().UTC().Format(time.RFC3339Nano) }

func tokenHash(t string) []byte { h := sha256.Sum256([]byte(t)); return h[:] }

// device returns the paired device a bearer token belongs to.
func (a *Server) device(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	tok, ok := strings.CutPrefix(h, "Bearer ")
	if !ok || tok == "" {
		// WebSocket clients that can't set headers pass the token as a query parameter.
		tok = r.URL.Query().Get("token")
		if tok == "" {
			return "", false
		}
	}
	var id string
	if err := a.S.DB.QueryRowContext(r.Context(), `SELECT id FROM devices WHERE token_hash=?`, tokenHash(tok)).Scan(&id); err != nil {
		return "", false
	}
	return id, true
}

func random(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return strings.TrimRight(base32.StdEncoding.EncodeToString(b), "=")
}

// NewPairCode makes a one-time pairing code: 128 random bits (the 128-bit security level).
func NewPairCode(ctx context.Context, s *store.Store, at string) (string, error) {
	code := random(16)
	_, err := s.DB.ExecContext(ctx, `INSERT INTO pair_codes(code_hash, created_at) VALUES(?,?)`, tokenHash(code), at)
	return code, err
}

func (a *Server) pair(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code      string `json:"code"`
		PublicKey string `json:"public_key"`
		Name      string `json:"name"`
	}
	if err := strictJSON(io.LimitReader(r.Body, maxBody), &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Code == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	der, err := base64.StdEncoding.DecodeString(req.PublicKey)
	if err != nil {
		http.Error(w, "bad public key", http.StatusBadRequest)
		return
	}
	pk, err := x509.ParsePKIXPublicKey(der)
	if _, ok := pk.(*ecdsa.PublicKey); err != nil || !ok {
		http.Error(w, "bad public key", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	tx, err := a.S.DB.BeginTx(ctx, nil)
	if err != nil {
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE pair_codes SET used_at=? WHERE code_hash=? AND used_at IS NULL`, a.now(), tokenHash(strings.ToUpper(strings.TrimSpace(req.Code))))
	if n, _ := res.RowsAffected(); err != nil || n != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, tok := random(10), random(32)
	if _, err := tx.ExecContext(ctx, `INSERT INTO devices(id, name, public_key, token_hash, paired_at) VALUES(?,?,?,?,?)`, id, req.Name, der, tokenHash(tok), a.now()); err != nil {
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"device_id": id, "token": tok})
}

func (a *Server) postMessage(w http.ResponseWriter, r *http.Request, dev string) {
	var m struct {
		ClientMsgID string          `json:"client_msg_id"`
		Text        string          `json:"text"`
		SentAt      string          `json:"sent_at"`
		Quote       json.RawMessage `json:"quote"`
	}
	if err := strictJSON(io.LimitReader(r.Body, maxBody), &m); err != nil || strings.TrimSpace(m.Text) == "" || m.ClientMsgID == "" {
		http.Error(w, "bad message", http.StatusBadRequest)
		return
	}
	if _, err := time.Parse(time.RFC3339Nano, m.SentAt); err != nil {
		m.SentAt = a.now()
	}
	quote, q, ok := quoteOf(m.Quote)
	if !ok {
		http.Error(w, "bad quote", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	var shown any
	if q != nil {
		shown = q
	}
	// The one way an owner message is written, the phone's here and the door's (n.loop).
	id, fresh, err := a.S.OwnerMessage(ctx, dev, m.ClientMsgID, m.Text, quote, shown, m.SentAt, a.now())
	if err != nil && !fresh {
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	if fresh && a.Hooks.Wake != nil {
		a.Hooks.Wake()
	}
	writeJSON(w, map[string]any{"id": fmt.Sprint(id)})
}

// Quote is what an owner message answers: the item's kind and id, and as the owner saw
// it, who said it, when, its words and its colour (a box kind).
type Quote struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Who  string `json:"who,omitempty"`
	When string `json:"when,omitempty"`
	Text string `json:"text,omitempty"`
	Tone string `json:"tone,omitempty"`
}

var (
	quoteKinds = map[string]bool{"heard": true, "draft": true, "question": true, "tap": true, "line": true}
	quoteTones = map[string]bool{"": true, "clear": true, "orange": true, "blue": true, "green": true, "yellow": true, "red": true}
)

// quoteOf reads a message's quote: absent or null is no quote; anything else must be a
// Quote naming a known kind and an id. It returns the quote as stored and as emitted.
func quoteOf(raw json.RawMessage) (string, *Quote, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil, true
	}
	var q Quote
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil || !quoteKinds[q.Kind] || q.ID == "" || !quoteTones[q.Tone] {
		return "", nil, false
	}
	b, _ := json.Marshal(q)
	return string(b), &q, true
}

// decisions is the owner's last signed word on each brief item: approved or skipped.
func (a *Server) decisions(ctx context.Context) map[string]string {
	out := map[string]string{}
	rows, err := a.S.DB.QueryContext(ctx, `SELECT body FROM events WHERE type='decision' ORDER BY id`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var body string
		var d struct{ Item, State string }
		rows.Scan(&body)
		if json.Unmarshal([]byte(body), &d) == nil {
			out[d.Item] = d.State
		}
	}
	return out
}

// decide records a decision on a brief item as an event: the brief shows the item in
// its decided state, which the archive lists.
func (a *Server) decide(ctx context.Context, item, state, dev string) error {
	_, err := a.S.Emit(ctx, a.now(), "decision", map[string]any{"item": item, "state": state, "device": dev}, 0)
	return err
}

func (a *Server) admin(w http.ResponseWriter, r *http.Request, dev string) {
	body, err := store.ReadAllLimit(r.Body, maxBody)
	if err != nil {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	sig, err := base64.StdEncoding.DecodeString(r.Header.Get("X-Plebian-Signature"))
	if err != nil || len(sig) == 0 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var der []byte
	if err := a.S.DB.QueryRowContext(r.Context(), `SELECT public_key FROM devices WHERE id=?`, dev).Scan(&der); err != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	pk, err := x509.ParsePKIXPublicKey(der)
	epk, ok := pk.(*ecdsa.PublicKey)
	if err != nil || !ok {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	h := sha256.Sum256(body)
	if !ecdsa.VerifyASN1(epk, h[:], sig) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var v struct {
		Nonce string `json:"nonce"`
		At    string `json:"at"`
	}
	if json.Unmarshal(body, &v) != nil || v.Nonce == "" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	action := r.PathValue("action")
	if fields, ok := adminFields[action]; ok {
		if err := fieldsOnly(body, fields...); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	var act struct {
		Door string `json:"door"`
	}
	if action == "door" {
		if json.Unmarshal(body, &act) != nil || act.Door != "open" && act.Door != "close" {
			http.Error(w, `door is "open" or "close"`, http.StatusBadRequest)
			return
		}
	}
	if _, err := a.S.DB.ExecContext(r.Context(), `INSERT INTO nonces(device, nonce) VALUES(?,?)`, dev, v.Nonce); err != nil {
		w.WriteHeader(http.StatusForbidden) // a replayed nonce
		return
	}
	if action == "door" {
		a.doorAct(w, r, act.Door, dev)
		return
	}
	var it struct {
		Item string `json:"item"`
	}
	json.Unmarshal(body, &it)
	// Approve and skip are the owner's word on a brief item (PL-06), kept as data; what
	// an approved item sets going reads these decisions.
	if state, ok := map[string]string{"approve": "approved", "skip": "skipped"}[action]; ok {
		if it.Item == "" {
			http.Error(w, "an item is required", http.StatusBadRequest)
			return
		}
		if err := a.decide(r.Context(), it.Item, state, dev); err != nil {
			http.Error(w, "", http.StatusInternalServerError)
			return
		}
		if a.Hooks.Decided != nil {
			a.Hooks.Decided()
		}
		writeJSON(w, map[string]bool{"ok": true})
		return
	}
	if a.Hooks.Admin == nil {
		http.Error(w, "", http.StatusNotImplemented)
		return
	}
	if err := a.Hooks.Admin(r.Context(), action, body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// omiReport is POST /v1/omi/state's body as API.md names it, every field required: what the
// Omi said of itself at the link, which the agent reads back as the Omi's live state. The
// model and firmware are the Omi's Device Information strings, GATT attribute values of at
// most 512 octets (Bluetooth Core Vol 3 Part F 3.2.9), so at most 512 characters however the
// app decoded them; the battery is the Battery Service's level, 0 to 100 percent (Zephyr's
// bt_bas_set_battery_level refuses more), or -1 before the app has read one. Charging is the
// Omi's charging status characteristic (omi@2fd0a9d transport.c, one byte, 1 = charging) as
// true or false, or null when none is known; json.RawMessage keeps an absent field apart from
// a null one.
type omiReport struct {
	Connected     *bool           `json:"connected"`
	Battery       *int            `json:"battery"`
	Charging      json.RawMessage `json:"charging"`
	Model         *string         `json:"model"`
	Firmware      *string         `json:"firmware"`
	ClockOffsetMs *int64          `json:"clock_offset_ms"`
	WaitingFiles  *int            `json:"waiting_files"`
}

const gattMaxValue = 512

func readOmiReport(b []byte) error {
	var o omiReport
	if err := strictJSON(bytes.NewReader(b), &o); err != nil {
		return err
	}
	switch {
	case o.Connected == nil || o.Battery == nil || o.Charging == nil || o.Model == nil || o.Firmware == nil || o.ClockOffsetMs == nil || o.WaitingFiles == nil:
		return errors.New("a field is missing")
	case json.Unmarshal(o.Charging, new(*bool)) != nil:
		return errors.New("charging is not true, false or null")
	case *o.Battery < -1 || *o.Battery > 100 || *o.WaitingFiles < 0:
		return errors.New("a count out of range")
	case utf8.RuneCountInString(*o.Model) > gattMaxValue || utf8.RuneCountInString(*o.Firmware) > gattMaxValue:
		return errors.New("a Device Information string longer than a GATT value")
	}
	return nil
}

func (a *Server) omiState(w http.ResponseWriter, r *http.Request, dev string) {
	b, err := store.ReadAllLimit(r.Body, maxBody)
	if err == nil {
		err = readOmiReport(b)
	}
	if err != nil {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	if a.Hooks.OmiState != nil {
		if err := a.Hooks.OmiState(r.Context(), dev, b); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	// The kept state answers, so the app has it whether or not this report changed anything.
	// shortcut: the kept state is compared and written (audio OmiState) and read back here as
	// separate steps, so two reports at once can each be answered with the other's; the app
	// sends one at a time (link.dart postOmiState). One transaction if a second reporter appears.
	var kept any
	json.Unmarshal([]byte(a.S.Setting(r.Context(), "omi_state")), &kept)
	writeJSON(w, kept)
}

func (a *Server) week(w http.ResponseWriter, r *http.Request, _ string) {
	if a.Hooks.Week == nil {
		writeJSON(w, map[string]any{"brief": []any{}, "health": a.health(r.Context()), "spend": a.spend(r.Context())})
		return
	}
	v, err := a.Hooks.Week(r.Context())
	if err != nil {
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	// Each brief item reads the owner's last decision on it; decided items stay in the
	// brief, so the archive can list them.
	var wk map[string]any
	if b, err := json.Marshal(v); err == nil && json.Unmarshal(b, &wk) == nil {
		ds := a.decisions(r.Context())
		if brief, ok := wk["brief"].([]any); ok {
			for _, x := range brief {
				if item, ok := x.(map[string]any); ok {
					if st, ok := ds[fmt.Sprint(item["id"])]; ok {
						item["state"] = st
					}
				}
			}
		}
		if _, ok := wk["health"]; !ok {
			wk["health"] = a.health(r.Context())
		}
		if _, ok := wk["spend"]; !ok {
			wk["spend"] = a.spend(r.Context())
		}
		writeJSON(w, wk)
		return
	}
	writeJSON(w, v)
}

// health is This week's health: each landing feed's last landing, the model's last answer and
// last failure, disk space and days left at the last week's rate, and the last backup.
func (a *Server) health(ctx context.Context) map[string]any {
	feeds := []map[string]any{}
	if rows, err := a.S.DB.QueryContext(ctx, `SELECT feed, COALESCE(last_landing,'') FROM feeds ORDER BY feed`); err == nil {
		for rows.Next() {
			var f, l string
			rows.Scan(&f, &l)
			if slices.Contains(watch.Landing, f) {
				feeds = append(feeds, map[string]any{"feed": f, "last_landing": l})
			}
		}
		rows.Close()
	}
	var lastReply, lastFail, failWhy string
	a.S.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(at),'') FROM turns`).Scan(&lastReply)
	a.S.DB.QueryRowContext(ctx, `SELECT at, body FROM events WHERE type='step' AND json_extract(body,'$.tool')='model' AND json_extract(body,'$.state')='failed' ORDER BY id DESC LIMIT 1`).Scan(&lastFail, &failWhy)
	out := map[string]any{"feeds": feeds, "model": map[string]any{"last_answer": lastReply, "last_failure": lastFail},
		"backup": a.S.Setting(ctx, "backups_status"), "restore_drill": a.S.Setting(ctx, "restore_drill")}
	if a.DataDir != "" {
		var fs syscall.Statfs_t
		if syscall.Statfs(a.DataDir, &fs) == nil {
			free := int64(fs.Bavail) * int64(fs.Bsize)
			week := a.Clock.Now().Add(-7 * 24 * time.Hour)
			var grew int64
			filepath.Walk(a.DataDir, func(_ string, fi os.FileInfo, err error) error {
				if err == nil && !fi.IsDir() && fi.ModTime().After(week) {
					grew += fi.Size()
				}
				return nil
			})
			disk := map[string]any{"free_bytes": free, "written_last_7_days": grew}
			if grew > 0 {
				disk["days_left"] = free / (grew/7 + 1)
			}
			out["disk"] = disk
		}
	}
	return out
}

func (a *Server) spend(ctx context.Context) []map[string]any {
	rows, err := a.S.DB.QueryContext(ctx, `SELECT model, day, tokens_in, tokens_out, tokens_cached FROM spend ORDER BY day DESC, model`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var m, d string
		var i, o, c int
		rows.Scan(&m, &d, &i, &o, &c)
		out = append(out, map[string]any{"model": m, "day": d, "in": i, "out": o, "cached": c})
	}
	return out
}

func (a *Server) setupCards(w http.ResponseWriter, r *http.Request, _ string) {
	var v any = map[string]any{"cards": []any{}}
	if a.Hooks.SetupCards != nil {
		var err error
		if v, err = a.Hooks.SetupCards(r.Context()); err != nil {
			http.Error(w, "", http.StatusInternalServerError)
			return
		}
	}
	writeJSON(w, a.withDoorCard(r.Context(), v))
}

func (a *Server) blob(w http.ResponseWriter, r *http.Request, _ string) {
	b, err := a.S.Blobs.Get(r.Context(), r.PathValue("sha"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, "", time.Time{}, strings.NewReader(string(b)))
}

var errNotFound = errors.New("not found")
