package feeds

import (
	"context"
	"errors"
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
	Pair(ctx context.Context, cookies map[string]string) (emoji string, err error)
	Paired(ctx context.Context) (bool, error)
	// Stream also reads back what reached the phone after since (the phone's stamp the
	// last read-back covered; zero before the first) while no session of the link was
	// listening, and hands covered each stamp a read-back covered.
	Stream(ctx context.Context, since time.Time, fn func(raw []byte, t Text) error, covered func(time.Time) error) error
}

// Texts is the texts feed.
type Texts struct {
	L     *Lander
	Watch *watch.Watch
	Link  Link
	Usual func(ctx context.Context) time.Duration
	Log   *log.Logger

	once sync.Once
	kick chan struct{}
}

func (t *Texts) init() { t.once.Do(func() { t.kick = make(chan struct{}, 1) }) }

// Kick wakes the feed (a pairing finished or ended) and tells the app the card moved.
func (t *Texts) Kick() {
	t.init()
	select {
	case t.kick <- struct{}{}:
	default:
	}
	if t.L != nil {
		ctx := context.Background()
		t.L.S.Emit(ctx, t.L.Clock.Now().UTC().Format(time.RFC3339Nano), "setup", map[string]string{"id": "texts", "status": t.Status(ctx)}, 0)
	}
}

// Connect pairs the link from a Google session's cookies and returns the emoji for the
// owner to tap.
func (t *Texts) Connect(ctx context.Context, cookies map[string]string) (string, error) {
	if t.Link == nil {
		return "", errors.New("no texts link")
	}
	return t.Link.Pair(ctx, cookies)
}

// Status is the Texts card's status: the link's own while it pairs or after it
// stopped, then connected and the last landing.
func (t *Texts) Status(ctx context.Context) string {
	if t.Link == nil {
		return "not connected"
	}
	if s, ok := t.Link.(interface{ State() string }); ok && s.State() != "" {
		return s.State()
	}
	if p, _ := t.Link.Paired(ctx); !p {
		return "not connected"
	}
	if last, _ := newest(ctx, t.L.S, "text"); last != "" {
		return "last landing " + last
	}
	return "connected"
}

// Run lands texts while the link is paired.
func (t *Texts) Run(ctx context.Context) {
	t.init()
	for ctx.Err() == nil {
		if p, err := t.Link.Paired(ctx); err == nil && p {
			// The texts cursor is the phone's stamp the link's last read-back covered.
			since, _ := time.Parse(time.RFC3339Nano, cursor(ctx, t.L.S, "texts"))
			err := t.Link.Stream(ctx, since, func(raw []byte, x Text) error {
				row := underlay.Row{Source: "text", Lines: Lines(x.Sender, x.At, x.Text)}
				_, _, err := t.L.Put(ctx, t.Watch, "text", x.ConversationID+"/"+x.MessageID, x.At, x.At, row, raw)
				return err
			}, func(at time.Time) error { return setCursor(ctx, t.L.S, "texts", at.UTC().Format(time.RFC3339Nano)) })
			if err != nil && ctx.Err() == nil && t.Log != nil {
				t.Log.Printf("texts: %v", err)
			}
			if p, _ := t.Link.Paired(ctx); !p {
				t.Kick() // the link signed out: the card says so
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
