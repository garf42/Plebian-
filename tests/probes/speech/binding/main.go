// Probe: the speech stack as the box runs it, through server/speech: the sherpa-onnx Go
// binding (github.com/k2-fsa/sherpa-onnx-go-linux, with its bundled onnxruntime), Silero
// VAD streaming, Parakeet-TDT, pyannote + TitaNet diarization, TitaNet embeddings, and the
// statically linked libopus decoding the Omi's frames.
//
// Audio: probe_speech.py's two espeak-ng voices and four lines, each followed by its
// 0.8 s pause, encoded as the Omi encodes (codec 21, tests/fixtures/speech). The stages run
// as server/audio runs them: frames decoded one at a time and fed to the streaming VAD,
// each detected span transcribed, the spans diarized as one buffer with VADSilence between
// them, one embedding per diarized speaker. Run twice; everything but the timings must
// match (the "same" hash covers it).
//
//	go run ./tests/probes/speech/binding <models-dir>
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"

	"plebian/server/audio"
	"plebian/server/speech"
	fspeech "plebian/tests/fixtures/speech"
)

// lines are probe_speech.py's LINES with its 0.8 s pause after each.
var lines = []fspeech.Line{
	{Speaker: "a", Text: "the twenty foot culvert pipe is three forty and the thirty foot is four ninety", PauseMs: 800},
	{Speaker: "b", Text: "have them dump the gravel down by the culvert not at the top of the drive", PauseMs: 800},
	{Speaker: "a", Text: "so about that gravel delivery I can bring it wednesday", PauseMs: 800},
	{Speaker: "b", Text: "fifteen yards should do it", PauseMs: 800},
}

type span struct {
	StartS  float64 `json:"start_s"`
	EndS    float64 `json:"end_s"`
	Speaker int     `json:"speaker"`
	Text    string  `json:"text"`
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: binding <models-dir>")
		os.Exit(2)
	}
	t0 := time.Now()
	eng, err := speech.Load(speech.Models{Dir: os.Args[1]})
	if err != nil {
		fail(err)
	}
	load := time.Since(t0)
	frames, truth, err := fspeech.Frames(lines, fspeech.Codec21)
	if err != nil {
		fail(err)
	}
	dec, err := speech.NewDecoder(21)
	if err != nil {
		fail(err)
	}

	// Decode and detect, frame by frame, as a live session does.
	var spans []speech.Speech
	var samples int
	var tDec, tVAD time.Duration
	vad := eng.NewVAD()
	for _, f := range frames {
		t := time.Now()
		pcm, err := dec.Decode(f)
		if err != nil {
			fail(err)
		}
		tDec += time.Since(t)
		samples += len(pcm)
		t = time.Now()
		spans = append(spans, vad.Accept(pcm)...)
		tVAD += time.Since(t)
	}
	t := time.Now()
	spans = append(spans, vad.Flush()...)
	tVAD += time.Since(t)
	dur := float64(samples) / speech.Rate

	// Each span transcribed as it ends.
	t = time.Now()
	texts := make([]string, len(spans))
	for i, sp := range spans {
		texts[i] = strings.TrimSpace(eng.Transcribe(sp.Samples))
	}
	tASR := time.Since(t)

	// The stretch diarized as one buffer, spans apart by the detector's silence.
	var buf []float32
	offs := make([]int, len(spans))
	for i, sp := range spans {
		if i > 0 {
			buf = append(buf, make([]float32, audio.VADSilence)...)
		}
		offs[i] = len(buf)
		buf = append(buf, sp.Samples...)
	}
	t = time.Now()
	turns := eng.Diarize(buf)
	tDZ := time.Since(t)
	out := make([]span, len(spans))
	bySpeaker := map[int][]float32{}
	for i, sp := range spans {
		ov := map[int]int{}
		best, bestOv := 0, -1
		for _, tu := range turns {
			if a, b := max(tu.Start, offs[i]), min(tu.End, offs[i]+len(sp.Samples)); b > a {
				ov[tu.Speaker] += b - a
			}
		}
		for s, o := range ov {
			if o > bestOv || (o == bestOv && s < best) {
				best, bestOv = s, o
			}
		}
		out[i] = span{round(float64(sp.Start)/speech.Rate, 2), round(float64(sp.Start+len(sp.Samples))/speech.Rate, 2), best, texts[i]}
		bySpeaker[best] = append(bySpeaker[best], sp.Samples...)
	}

	// One embedding per speaker, and per span, against the voice-match threshold.
	t = time.Now()
	emb := map[int][]float32{}
	for s, pcm := range bySpeaker {
		emb[s] = eng.Embed(pcm)
	}
	tEmb := time.Since(t)
	spanEmb := make([][]float32, len(spans))
	for i, sp := range spans {
		spanEmb[i] = eng.Embed(sp.Samples)
	}
	// Same voice in the truth: cosine of its two lines; different voices: across them.
	who := func(i int) string {
		if i < len(truth) {
			return truth[i].Speaker
		}
		return "?"
	}
	same, cross := 1.0, -1.0
	for i := range spans {
		for j := i + 1; j < len(spans); j++ {
			c := cosine(spanEmb[i], spanEmb[j])
			if who(i) == who(j) {
				same = math.Min(same, c)
			} else {
				cross = math.Max(cross, c)
			}
		}
	}

	var ref, hyp []string
	for _, l := range lines {
		ref = append(ref, words(l.Text)...)
	}
	for _, s := range out {
		hyp = append(hyp, words(s.Text)...)
	}
	speakers := map[int]bool{}
	for _, s := range out {
		speakers[s.Speaker] = true
	}
	dims := 0
	for _, e := range emb {
		dims = len(e)
	}
	det := map[string]any{"spans": out, "speakers_found": len(speakers), "embedding_dims": dims,
		"min_same_voice_cosine": round(same, 3), "max_cross_voice_cosine": round(cross, 3)}
	b, _ := json.Marshal(det)
	h := sha256.Sum256(b)
	det["audio_s"] = round(dur, 1)
	det["frames"] = len(frames)
	det["vad_spans"] = len(spans)
	det["lines"] = len(lines)
	det["wer"] = round(wer(ref, hyp), 3)
	det["match_threshold"] = audio.MatchThreshold
	det["voices_apart"] = cross < audio.MatchThreshold && same >= audio.MatchThreshold
	det["threads"] = speech.Threads
	det["arch"] = runtime.GOARCH
	det["load_s"] = round(load.Seconds(), 2)
	det["rtf_opus"] = round(tDec.Seconds()/dur, 4)
	det["rtf_vad"] = round(tVAD.Seconds()/dur, 4)
	det["rtf_asr"] = round(tASR.Seconds()/dur, 3)
	det["rtf_diarize"] = round(tDZ.Seconds()/dur, 3)
	det["rtf_embed"] = round(tEmb.Seconds()/dur, 3)
	det["same"] = hex.EncodeToString(h[:8])
	j, _ := json.Marshal(det)
	fmt.Println(string(j))
	if len(spans) != len(lines) || len(speakers) != 2 {
		fmt.Fprintf(os.Stderr, "probe: %d spans for %d lines, %d speakers for 2 voices\n", len(spans), len(lines), len(speakers))
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "probe:", err)
	os.Exit(1)
}

func round(x float64, d int) float64 {
	p := math.Pow(10, float64(d))
	return math.Round(x*p) / p
}

var nonWord = regexp.MustCompile(`[^a-z0-9 ]`)

// words is probe_speech.py's norm.
func words(s string) []string {
	return strings.Fields(nonWord.ReplaceAllString(strings.ToLower(s), ""))
}

// wer is word-level edit distance over the reference length.
func wer(ref, hyp []string) float64 {
	d := make([]int, len(hyp)+1)
	for j := range d {
		d[j] = j
	}
	for i := 1; i <= len(ref); i++ {
		prev := d[0]
		d[0] = i
		for j := 1; j <= len(hyp); j++ {
			cur := d[j]
			c := 1
			if ref[i-1] == hyp[j-1] {
				c = 0
			}
			d[j] = min(d[j]+1, d[j-1]+1, prev+c)
			prev = cur
		}
	}
	return float64(d[len(hyp)]) / float64(len(ref))
}

func cosine(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var ab, aa, bb float64
	for i := range a {
		ab += float64(a[i]) * float64(b[i])
		aa += float64(a[i]) * float64(a[i])
		bb += float64(b[i]) * float64(b[i])
	}
	return ab / math.Sqrt(aa*bb)
}
