package feeds

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"plebian/server/underlay"
	"plebian/server/watch"
)

// Text is one inbound text as the link delivers it.
type Text struct {
	ConversationID string
	MessageID      string
	Sender         string
	Text           string
	At             time.Time // the phone's stamp
}

// Lines splits a message into heard lines, one per line of text that holds words, each from
// its sender at its wall time: the lamp counts lines, and a message's lines are its own (the
// original keeps every byte).
func Lines(who string, at time.Time, text string) []underlay.Line {
	var out []underlay.Line
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, underlay.Line{Speaker: who, At: at.UTC().Format(time.RFC3339Nano), Text: l})
		}
	}
	if len(out) == 0 {
		out = append(out, underlay.Line{Speaker: who, At: at.UTC().Format(time.RFC3339Nano), Text: ""})
	}
	return out
}

// Link is the texts library's interface: pair from Google cookies plus an emoji the owner
// taps on the phone, and a stream of inbound texts. It reads only: nothing on it sends.
type Link interface {
	// Pair starts a pairing from pasted cookies, or with none from the saved ones and the
	// phone they were paired with; paired is called once it is saved. A pairing saved
	// stops the stream of the one it replaces first.
	Pair(ctx context.Context, cookies map[string]string, paired func()) (emoji string, err error)
	// Repair pairs again from the saved cookies and phone, handing asked the emoji, and
	// returns once the pairing is saved or refused.
	Repair(ctx context.Context, asked func(emoji string)) error
	Paired(ctx context.Context) (bool, error)
	// State is the card's status while the link is not simply up ("" otherwise), and the
	// emoji to tap while it is "emoji".
	State() (status, emoji string)
	// Stream also reads back what reached the phone after since (the phone's stamp the
	// last read-back covered; zero before the first) while no session of the link was
	// listening, and hands covered each stamp a read-back covered. It ends with
	// errUnpaired when Google ended the pairing and errCookiesEnded when Google refused
	// the cookies.
	Stream(ctx context.Context, since time.Time, fn func(raw []byte, t Text) error, covered func(time.Time) error) error
}

// Texts is the texts feed.
type Texts struct {
	L *Lander
	// Watch is the feed's silence watch; its Ask, the questions code raises, also tells the
	// owner of a re-pair's emoji and of cookies Google refused.
	Watch *watch.Watch
	Link  Link
	Usual func(ctx context.Context) time.Duration
	Log   *log.Logger

	once sync.Once
	kick chan struct{}
}

func (t *Texts) init() { t.once.Do(func() { t.kick = make(chan struct{}, 1) }) }

// wake wakes the feed: a pairing the owner started is saved.
func (t *Texts) wake() {
	t.init()
	select {
	case t.kick <- struct{}{}:
	default:
	}
}

// Kick tells the app the Texts card moved (the link's Changed); it never wakes the feed.
func (t *Texts) Kick() {
	if t.L == nil {
		return
	}
	ctx := context.Background()
	t.L.S.Emit(ctx, t.L.Clock.Now().UTC().Format(time.RFC3339Nano), "setup", t.Card(ctx), 0)
}

// Connect pairs the link from a Google session's cookies, or with none from the saved
// ones (the owner asking for a re-pair), and returns the emoji for the owner to tap.
func (t *Texts) Connect(ctx context.Context, cookies map[string]string) (string, error) {
	if t.Link == nil {
		return "", errors.New("no texts link")
	}
	return t.Link.Pair(ctx, cookies, t.wake)
}

// Card is the Texts card: its status (the link's own while a pairing waits on its emoji,
// after it stopped or while the library reports a condition; then connected and the last
// landing) and, while the status is "emoji", the emoji to tap.
func (t *Texts) Card(ctx context.Context) map[string]any {
	c := map[string]any{"id": "texts", "status": "not connected"}
	if t.Link == nil {
		return c
	}
	if s, e := t.Link.State(); s != "" {
		c["status"] = s
		if e != "" {
			c["emoji"] = e
		}
		return c
	}
	if p, _ := t.Link.Paired(ctx); !p {
		return c
	}
	c["status"] = "connected"
	if last, _ := newest(ctx, t.L.S, "text"); last != "" {
		c["status"] = "last landing " + last
	}
	return c
}

// Status is the Texts card's status.
func (t *Texts) Status(ctx context.Context) string { return t.Card(ctx)["status"].(string) }

// ask raises a question code raises, through the silence watch's Ask.
func (t *Texts) ask(ctx context.Context, text string) {
	if t.Watch == nil || t.Watch.Ask == nil {
		return
	}
	if err := t.Watch.Ask(ctx, text); err != nil && t.Log != nil {
		t.Log.Printf("texts: %v", err)
	}
}

// cookiesEnded tells the owner once that Google refused the saved cookies: they are gone
// from the session, so nothing tries them again until the owner pastes new ones.
func (t *Texts) cookiesEnded(ctx context.Context, err error) {
	t.ask(ctx, fmt.Sprintf("texts stopped landing: Google refused the texts link's saved cookies (%v); the owner pastes a new Google session's cookies in the Texts row", err))
}

// repair pairs the link again from the saved cookies once Google ended its pairing, or at
// the start of a link left unpaired with cookies, raising the emoji once as a question; a
// refusal that keeps the cookies is told once, and nothing tries again by itself until the
// next start or the owner asks (the silence watch stays behind it).
func (t *Texts) repair(ctx context.Context, cause error) {
	err := t.Link.Repair(ctx, func(emoji string) {
		t.ask(ctx, fmt.Sprintf("the texts link was unpaired (%v) and is pairing again from the saved cookies: the owner taps %s in Google Messages on the phone", cause, emoji))
	})
	switch {
	case err == nil, ctx.Err() != nil, errors.Is(err, context.Canceled), errors.Is(err, errReplaced), errors.Is(err, errNoCookies):
		// paired again; stopping; a pairing the owner started took over; nothing to pair from
	case errors.Is(err, errCookiesEnded):
		t.cookiesEnded(ctx, err)
	default:
		s, _ := t.Link.State()
		t.ask(ctx, fmt.Sprintf("texts stopped landing: the texts link could not pair again from the saved cookies (%s); the cookies are kept, and the server's next start or the owner's Texts row sent with no cookies pairs again from them", s))
	}
}

// Run lands texts while the link is paired. A link that starts unpaired with saved
// cookies pairs again from them once, as after a drop (mautrix-gmessages offers the
// re-pair whenever the session has cookies: login.go StartWithOverride).
func (t *Texts) Run(ctx context.Context) {
	t.init()
	if p, err := t.Link.Paired(ctx); err == nil && !p {
		t.repair(ctx, errUnpaired)
	}
	for ctx.Err() == nil {
		if p, err := t.Link.Paired(ctx); err == nil && p {
			// The texts cursor is the phone's stamp the link's last read-back covered.
			since, _ := time.Parse(time.RFC3339Nano, cursor(ctx, t.L.S, "texts"))
			err := t.Link.Stream(ctx, since, func(raw []byte, x Text) error {
				row := underlay.Row{Source: "text", Lines: Lines(x.Sender, x.At, x.Text)}
				_, _, err := t.L.Put(ctx, t.Watch, "text", x.ConversationID+"/"+x.MessageID, x.At, x.At, row, raw)
				return err
			}, func(at time.Time) error { return setCursor(ctx, t.L.S, "texts", at.UTC().Format(time.RFC3339Nano)) })
			if ctx.Err() != nil {
				return
			}
			if err != nil && !errors.Is(err, errReplaced) && t.Log != nil {
				t.Log.Printf("texts: %v", err)
			}
			switch {
			case errors.Is(err, errCookiesEnded):
				t.cookiesEnded(ctx, err)
				continue
			case errors.Is(err, errUnpaired):
				t.repair(ctx, err)
				continue
			}
			if p, _ := t.Link.Paired(ctx); !p {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case <-t.kick:
			case <-t.L.Clock.After(t.L.Clock.Now().Add(retry(t.Usual(ctx)))):
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-t.kick:
		}
	}
}
