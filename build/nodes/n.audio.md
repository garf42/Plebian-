# node: n.audio

spec: PL-02, PL-04, PL-07 (sizes, transcription); Plebian bindings (taps, sources, questions code raises); AG-03 (`keep`); AG decision D6

## assume
[BINDING] origin: specified
- in: n.api — Opus frames with the Omi's packet numbers and arrival times; offline files with the Omi's file timestamps; the device-clock offset taken at connect; double-tap events with arrival times; taps pressed in the app
- in: n.store — the blob store (a directory or the owner's bucket), addressed by sha256: audio originals go there and nowhere else
- in: n.loop — keep calls naming a voice: its id and the span of the owner's words that names it, or names it as the owner's own

## guarantee
[BINDING] origin: specified
- out: stretches — conversations bounded by a pause longer than the usual gap in speech — as lines per speaker (a name, or an unknown-voice id), with wall times and a pointer to the audio original (Ogg Opus) in the blob store; taps with their times resolved to stretches; speech seconds per minute as audio arrives; each offline file's sha256 once durable; questions for unnamed voices and for the Omi gone silent
- transcription runs as audio arrives; a stretch lands when its conversation ends
- a voice heard in a second stretch with no name raises one question (a voice heard once raises none); once a keep call names it with the owner's words, later stretches carry the name (the owner's own voice is named the same way), and relabeling an earlier stretch is a newer reading that covers it
- speech seconds per minute go out as audio arrives (the ribbon's live fill) and are kept with the stretch when it lands, so the ribbon does not change when a conversation lands
- a gap in arriving audio longer than any the Omi has had raises one question (its silence watch)
- audio recorded out of range lands at its true wall time (device time plus offset), however late it syncs
- on a Pi 5-class board, transcription keeps pace with live audio
- audio originals are kept byte for byte

## oracle
type: relational
risk: semantic,reproducibility
fixtures: synthetic two-voice conversations with known words and speakers (`tests/fixtures/speech`, generated at test time); probe `tests/probes/speech`; MR-1…MR-3

## metamorphic relations
[BINDING] origin: specified
- MR-1: transcribe the same audio in two separate processes ⇒ identical words and speaker labels
- MR-2: shift the device clock and its offset together ⇒ identical wall times
- MR-3: lengthen the silences between turns (staying under the stretch-ending pause) ⇒ the same words

## demons
- D1: uses device time as wall time, ignoring the offset
  kill_test: tests/acceptance A06 (tests/demons/n.audio-D1.patch)
  negative_check: seen red (2026-11-27, demons run 45982484950) — true_wall_time: rows at [08:08:35 08:28:35 UTC] for files recorded at [07:31:35 07:51:35 UTC]
  status: killed
- D2: speaker ids are stable within a stretch but shuffle between stretches
  kill_test: tests/acceptance A07 (tests/demons/n.audio-D2.patch)
  negative_check: seen red (2026-11-27, demons run 45982484950) — one_question: the harness asked 0 times; 0 questions open (no voice heard twice)
  status: killed
- D3: transcribes only after the day ends, so nothing is live
  kill_test: tests/acceptance A05 (tests/demons/n.audio-D3.patch)
  negative_check: seen red (2026-11-27, demons run 45982484950) — ribbon_fills_live: no speech message while the stream was open (0 messages)
  status: killed
- D4: every live frame is an arrival, stamped when the server processes it, so the frames' pacing and the server's own stalls while transcribing fill the Omi's quiet history and each new record stall asks again
  kill_test: tests/audio/watch_test.go TestOmiQuietFromStreams (and A16 silent_feed_asks_once)
  negative_check: seen red (2026-12-03, wf/r8k-sleeps, seen red again after the wait moved its line, Live calling Watch.Arrived for its first frame and each after in place of Opened, More and Closed) — watch_test.go:100: asked 3 times: ["feed omi has been quiet since 2026-12-03T13:00:00Z (1s), longer than its longest quiet so far (0s)" …]; CI run 46552062050 A16: asked about 3 times
  status: killed
- D5: an offline file landing while a live stream runs ends a quiet, so the stream's pacing joins the history
  kill_test: tests/audio/watch_test.go TestOmiQuietFromStreams
  negative_check: seen red (2026-12-03, wf/r8k-sleeps, seen red again after the wait moved its line, Watch.Arrived recording while a stream is open) — watch_test.go:100: asked 2 times: ["feed omi has been quiet since 2026-12-03T13:00:00Z (1s), longer than its longest quiet so far (0s)" …]
  status: killed
- D6: a stream's frames after its first are not kept, so the quiet runs from the stream's start and a stream longer than the longest quiet asks while it runs
  kill_test: tests/audio/watch_test.go TestOmiQuietFromStreams
  negative_check: seen red (2026-12-03, wf/r8k-sleeps, seen red again after the wait moved its line, Watch.More a no-op) — watch_test.go:100: asked 1 times: ["feed omi has been quiet since 2026-12-03T13:10:10Z (10m12s), longer than its longest quiet so far (10m11s)"] (mid-stream, from the stream's first frame)
  status: killed
- D7: a stretch's taps and ribbon minutes are picked by comparing kept times as text with its start and end written as RFC3339Nano writes them; kept times drop trailing zeros and end in 'Z', which sorts after every digit and '.', so a tap just inside the start ("…T10:00:30.52Z" against "…T10:00:30.5Z") is left out, one just past the end ("…T10:04:00.32Z" against "…T10:04:00.3Z") is put in, and the minute holding a fractional end (minute "…T10:04:00Z") keeps no stretch
  kill_test: tests/audio/resolve_test.go TestResolveKeepsItsSpan
  negative_check: seen red (2026-12-03, go test ./tests/audio locally on a38ba29's comparisons, Resolve's taps compared as `at >= ? AND at <= ?` and its minutes `minute <= ?` with RFC3339Nano bounds, as land did) — resolve_test.go:53: the stretch 2026-12-03T10:00:30.5Z to 2026-12-03T10:04:00.3Z kept the wrong ones: [minute 2026-12-03T10:04:00Z kept=false tap 2026-12-03T10:00:30.52Z kept=false tap 2026-12-03T10:04:00.32Z kept=true tap 2026-12-03T10:04:00Z kept=false]; the taps' end strict (`<`): [tap 2026-12-03T10:04:00.3Z kept=false]; the minutes' start untruncated: [minute 2026-12-03T10:00:00Z kept=false]
  status: killed

## clauses
- [ADVISORY] origin: derived — probe (two espeak-ng voices, Parakeet-TDT 0.6B v2 int8, pyannote segmentation 3.0, TitaNet-small): two speakers found, labels and words identical across two runs; real-time factor 0.09 for ASR and 0.08 for diarization on two x86 cores; numbers come out as digits ("340") (ledger: L0002, L0005)
- [BINDING] origin: derived — a stretch keeps the taps from its start to its end inclusive, to the nanosecond, and the ribbon minutes from its start's minute to its end's: taps are compared without their 'Z' (rtrim(at,'Z') against underlay.Sortable), minutes as whole minutes written alike (audio.Resolve, D7) (kill_test: tests/audio/resolve_test.go TestResolveKeepsItsSpan)

## open gaps
- G003 — Omi offline storage protocol by firmware version
- G014 — similarity at which a voice is already named
- G244 — kept times differ in width; compared as text they misorder within a second
