# node: n.audio

spec: PL-02, PL-04, PL-07 (sizes, transcription); Plebian bindings (taps, sources, questions code raises); AG-03 (`keep`); AG decision D6

## assume
[BINDING] origin: specified
- in: n.api — Opus frames with the Omi's packet numbers and arrival times; offline files with the Omi's file timestamps; the device-clock offset taken at connect; double-tap events with arrival times; taps pressed in the app
- in: n.store — the blob store (a directory or the owner's bucket), addressed by sha256: audio originals go there and nowhere else
- in: n.loop — keep calls naming a voice: its id and the span of the owner's words (a phone's message or the door's) that names it, or names it as the owner's own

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
  kill_test: tests/audio/resolve_test.go TestResolveKeepsItsSpan; TestResolveEveryWidth
  negative_check: seen red (2026-12-03, go test ./tests/audio locally on a38ba29's comparisons, Resolve's taps compared as `at >= ? AND at <= ?` and its minutes `minute <= ?` with RFC3339Nano bounds, as land did) — resolve_test.go:53: the stretch 2026-12-03T10:00:30.5Z to 2026-12-03T10:04:00.3Z kept the wrong ones: [minute 2026-12-03T10:04:00Z kept=false tap 2026-12-03T10:00:30.52Z kept=false tap 2026-12-03T10:04:00.32Z kept=true tap 2026-12-03T10:04:00Z kept=false]; the taps' end strict (`<`): [tap 2026-12-03T10:04:00.3Z kept=false]; the minutes' start untruncated: [minute 2026-12-03T10:00:00Z kept=false]; the taps' comparison moved to underlay.Within (server/underlay/lookup.go, called by audio.Resolve), seen red again there (2026-12-03, local amd64 go test -overlay on wf/r8k-times): Within comparing the column as text with RFC3339Nano bounds (`at >= ?`, `at <= ?`) — resolve_test.go:54: the stretch 2026-12-03T10:00:30.5Z to 2026-12-03T10:04:00.3Z kept the wrong ones: [tap 2026-12-03T10:00:30.52Z kept=false tap 2026-12-03T10:04:00.32Z kept=true tap 2026-12-03T10:04:00Z kept=false]; resolve_test.go:88: 20754 of the stretches' taps kept wrong, the first: [2026-12-03T10:00:30Z to 2026-12-03T10:00:30.4Z: tap 2026-12-03T10:00:30Z kept=false …]; Within's range alone, without its rtrim(at,'Z') cut inside the edge seconds — resolve_test.go:54: … kept the wrong ones: [tap 2026-12-03T10:00:30.48Z kept=true tap 2026-12-03T10:04:00.32Z kept=true]; its upper end at the end's second written with Z, untruncated — resolve_test.go:54: … kept the wrong ones: [tap 2026-12-03T10:04:00Z kept=false]
  status: killed
- D8: every Omi report lands as an omi event row, changed or not: the app reports at each level the linked Omi sends, every 5 s (omi@2fd0a9d transport.c BATTERY_REFRESH_INTERVAL_CONNECTED), 17,280 rows a day kept for good and the app rebuilt at each (issue 3); or an unchanged report keeps nothing, so the kept time no longer says the reports still reach the box
  kill_test: tests/api/omi_test.go TestOmiStateUnchangedWritesNoRow
  negative_check: seen red (2026-12-04, go test ./tests/api on a whole-tree copy, each alone in server/audio/audio.go OmiState) — every report emitted (as before the fix): omi_test.go:93: four equal reports: 4 omi rows, want 1; the comparison keeping `at`: omi_test.go:93: four equal reports: 4 omi rows, want 1; an unchanged report returning before it is kept: omi_test.go:93: four equal reports: 1 omi rows, want 1; kept at 2026-11-27T15:00:05Z, want the last report's 2026-11-27T15:00:20Z
  status: killed

## clauses
- [ADVISORY] origin: derived — probe (two espeak-ng voices, Parakeet-TDT 0.6B v2 int8, pyannote segmentation 3.0, TitaNet-small): two speakers found, labels and words identical across two runs; real-time factor 0.09 for ASR and 0.08 for diarization on two x86 cores; numbers come out as digits ("340") (ledger: L0002, L0005)
- [BINDING] origin: derived — a stretch keeps the taps from its start to its end inclusive, to the nanosecond, and the ribbon minutes from its start's minute to its end's, for taps and ends of every width: taps through underlay.Within (a range taps_at serves, rtrim(at,'Z') cutting inside the edge seconds), minutes as whole minutes written alike (audio.Resolve, D7) (kill_test: tests/audio/resolve_test.go TestResolveKeepsItsSpan, TestResolveEveryWidth)

- [BINDING] origin: derived — an Omi report equal to the kept one but for its time moves only the kept time and emits no omi event; one that differs in anything emits one and is kept (audio.Node.OmiState, D8) (kill_test: tests/api/omi_test.go TestOmiStateUnchangedWritesNoRow)

## open gaps
- G003 — Omi offline storage protocol by firmware version
- G014 — similarity at which a voice is already named
- G244 — kept times differ in width; compared as text they misorder within a second
- G020 — speech gap has no prior of its own; not refit
