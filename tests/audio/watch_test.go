package audio_test

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"plebian/server/audio"
	"plebian/server/store"
	"plebian/server/watch"
	"plebian/tests/kit"
)

// silent is a speech stack that hears nothing, so a stream is only frames arriving.
type silent struct{}
type quiet struct{}
type zeros struct{}

func (quiet) Accept([]float32) []audio.Speech  { return nil }
func (quiet) Flush() []audio.Speech            { return nil }
func (silent) NewVAD() audio.VAD               { return quiet{} }
func (silent) Transcribe([]float32) string     { return "" }
func (silent) Embed([]float32) []float32       { return nil }
func (silent) Diarize([]float32) []audio.Turn  { return nil }
func (zeros) Decode([]byte) ([]float32, error) { return make([]float32, audio.Rate/50), nil }
func frameOf(int) (int, error)                 { return audio.Rate / 50, nil }
func newZeros(int) (audio.Decoder, error)      { return zeros{}, nil }
func usualGap(context.Context) time.Duration   { return time.Minute }

// The Omi's silence watch counts a live stream as one arrival: the frames' pacing and the
// server's own stalls while it transcribes (a second here and there) never join the quiet
// history, nor does a file landing while the stream runs, and a stream longer than the
// longest quiet is no quiet while it runs. Two streams ten minutes apart make the longest
// quiet; a quiet past the second's last frame asks once, a longer one asks no second time.
func TestOmiQuietFromStreams(t *testing.T) {
	root := t.TempDir()
	s, err := store.Open(filepath.Join(root, "store.db"), store.DirBlobs{Dir: filepath.Join(root, "blobs")})
	if err != nil {
		t.Fatal(err)
	}
	clk := kit.NewClock(time.Date(2026, 12, 3, 13, 0, 0, 0, time.UTC))
	var mu sync.Mutex
	var asked []string
	w := &watch.Watch{S: s, Clock: clk, Feed: "omi", Ask: func(_ context.Context, q string) error {
		mu.Lock()
		asked = append(asked, q)
		mu.Unlock()
		return nil
	}}
	n := &audio.Node{S: s, Clock: clk, E: silent{}, FrameOf: frameOf, NewDecoder: newZeros, Gap: usualGap, Watch: w}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)
	// settle gives a watch that would ask wrongly the time to: it waits on nothing the
	// test needs before it goes on.
	settle := func() { time.Sleep(30 * time.Millisecond) }
	count := func() int { mu.Lock(); defer mu.Unlock(); return len(asked) }
	stream := func(step time.Duration, fileAt int) {
		i := 0
		err := n.Live(ctx, 21, func() (audio.Frame, error) {
			if i == 150 {
				return audio.Frame{}, io.EOF
			}
			if i%50 == 49 { // the server stalls a second on a transcription
				settle()
				clk.Advance(time.Second)
				settle()
			} else {
				clk.Advance(step)
			}
			if i == fileAt { // an offline file lands while the stream runs
				w.Arrived(ctx, clk.Now())
			}
			f := audio.Frame{Packet: uint16(i), Arrival: clk.Now(), Data: []byte{0}}
			i++
			return f, nil
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	stream(20*time.Millisecond, 10)
	settle()
	clk.Advance(10 * time.Minute)
	stream(5*time.Second, -1) // over twelve minutes of audio arriving
	end := clk.Now().UTC().Format(time.RFC3339)
	settle()
	clk.Advance(11 * time.Minute)
	// The 10 s the feeds suite gives the same watch to ask (tests/feeds TestSilenceFromHistory).
	kit.Until(t, 10*time.Second, "the watch to ask about the quiet past the longest", func() bool { return count() > 0 })
	clk.Advance(30 * time.Minute)
	settle()
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || !strings.Contains(asked[0], "quiet since "+end+" (11m0s), longer than its longest quiet so far (10m") {
		t.Fatalf("asked %d times: %q", len(asked), asked)
	}
}
