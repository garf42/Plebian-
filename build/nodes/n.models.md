# node: n.models

spec: AG-02; TP-04 (cache lifetimes); TP-06 (one budget state per model)

## assume
[BINDING] origin: specified
- in: src.models — providers speaking the Anthropic Messages API or the OpenAI-compatible Chat Completions API, each with a model listing endpoint

## guarantee
[BINDING] origin: specified
- out: for a request — streamed text and tool calls, usage (input, output, cached tokens), an error class; the token count of any text before sending; per model: context limit, cache mode, tool-calling support
- both wire formats carry the same request content in the same order; only breakpoint markup and field names differ
- a failed call is retried as the provider's Retry-After directs while the wait stays within the owner's usual time to answer; past that, the next provider in the owner's list takes the turn
- no model name is built in; models come from each provider's own listing, and a provider's wire format is the one whose listing call it answers
- token counts come from the provider's own counter where it has one, else from that model's highest tokens per byte in its usage reports (its first request measures it), a token per byte before any report: a request no denser than the densest the model has reported never counts short; a request denser than every report counts short once, and its own report raises the ratio
- per model: the context limit is the listing's, lowered by what the provider's 400 names (the limit, or the model's own count of the request it refused) or by a runtime that read no more of a longer request than of a shorter one earlier in the exchange; the output cap is the listing's, lowered by a cap a 400 names; the reply's room is the most output tokens one reply has taken (one before any), within the cap; a request may count at most the context limit less that room
- thinking blocks are passed back within a tool round where the provider requires it and are never returned for storage
- a scripted fixture provider speaking both wire formats records every request byte for byte for tests

## oracle
type: differential
risk: reproducibility
reference: the fixture provider's request log; MR-1, MR-2

## metamorphic relations
[BINDING] origin: specified
- MR-1: the same request through each wire format ⇒ identical message content and order in the fixture log
- MR-2: the same request in two separate processes ⇒ byte-identical request bodies

## demons
- D1: puts cache breakpoints anywhere that fits, not on band boundaries
  kill_test: tests/assemble/assemble_test.go TestBreakpointsOnBands
  negative_check: seen red (re-run 2026-11-27) — assemble_test.go:228: request 0: a breakpoint on the newest inbound
  status: killed
- D2: switches provider on the first 429 regardless of Retry-After
  kill_test: tests/models/retry_test.go TestRetryWindow
  negative_check: seen red (re-run 2026-11-27) — retry_test.go:48: Retry-After 7s within 1m0s: same provider answered false (err model retry (429): {"error":{"message":"fixture: scripted error","type":"rate_limit_error"},"request_id":"req_fixture_1"
  status: killed
- D3: counts every model's tokens with one generic tokenizer, so a request that fits B on paper overflows another model or is silently cut by a runtime that truncates
  kill_test: tests/models/count_test.go TestCountsNeverShort
  negative_check: seen red (2026-11-27) — count_test.go:24: before any report a 4528-byte request counted 1132 tokens: a token covers at least one byte
  status: killed
- D4: the count reads a report other than the model's highest: the newest, so a request as dense as an earlier denser report counts short after sparser ones; or the first, so a request denser than every report counts short again after its own report
  kill_test: tests/models/count_test.go TestCountsByHighestReport
  negative_check: seen red (2026-12-03, go test ./tests/models locally on wf/r7b-room, two installs in Counter.Observe) — the newest report (r > 0): count_test.go:82: a request as dense as the densest reported, which the model reads as 2289 tokens, counted 790 after sparser reports; the first report (Ratio set only while 0): count_test.go:93: after its own report the 4185-byte request the model reads as 4047 tokens counted 3050
  status: killed
- D5: a provider's 400 is read for its class alone, so an overflow teaches a limit one below the count however the provider names its limit, the model's own count of the request is never read, and an output cap a 400 names is never learned
  kill_test: tests/models/room_test.go TestRefusalTeachesWhatItNames
  negative_check: seen red (2026-12-03, go test ./tests/models locally on wf/r7b-room, classify not reading named numbers) — room_test.go:66: "This model's maximum context length is 32768 tokens. However, you requested 40000 tokens (10000 in the messages, 30000 in the completion). …" (class overflow): learned true, limit 11999 (want 32768), cap 0 (want 0)
  status: killed
- D6: a truncating runtime's limit is read from any report that is not higher than the one before it, so a fold (fewer bytes, fewer tokens) or a longer request read as more tokens teaches a limit
  kill_test: tests/models/room_test.go TestTruncationTeachesLimit
  negative_check: seen red (2026-12-03, go test ./tests/models locally on wf/r7b-room, two installs in Counter.Observe) — the bytes not compared: room_test.go:84: a request of fewer bytes read as fewer tokens taught a limit of 4000; a report up to twice the one before read as a cut: room_test.go:89: a longer request read as more tokens taught a limit of 7500
  status: killed
- D7: the ceiling a request may reach leaves its reply no room, so a request filled to the context limit is sent with nothing left for the reply
  kill_test: tests/models/room_test.go TestReplyRoom
  negative_check: seen red (2026-12-03, go test ./tests/models locally on wf/r7b-room, Ceiling ignoring Room) — room_test.go:120: unlisted after a reply of 0: a request of 200000 (ceiling 200000) leaves its reply 0 of a room of 1 within 200000
  status: killed
- D8: a reply's room is all the context limit leaves, past the model's output cap, so the provider refuses max_tokens over its cap
  kill_test: tests/models/room_test.go TestReplyRoom; tests/loop/room_test.go TestReplyRoomWithinCap
  negative_check: seen red (2026-12-03, go test ./tests/models and ./tests/loop locally on wf/r7b-room, MaxTokens not capped) — room_test.go:120: big after a reply of 0: a request of 1 (ceiling 199999) leaves its reply 999999 of a room of 1 within 1000000; tests/loop room_test.go:74: request 0 gave its reply 998770 tokens; the model takes 128000 and its context leaves more
  status: killed

## clauses
- [BINDING] origin: derived — AG-02 counting as built (server/models Counter): a provider without a counter of its own has each request counted at the model's highest tokens per byte in its usage reports, its own count in a 400 that names one (the request's input tokens) read as a report; before any report a byte is a token (byte-level BPE builds every token from one or more byte symbols, Radford et al. 2019); a span counts by the same ratio (kill_test: tests/models/count_test.go TestCountsNeverShort, TestCountsByHighestReport)
- [BINDING] origin: derived — a 400 or 413 is read for the numbers it names, in the wordings of the Anthropic Messages API, OpenAI Chat Completions and vLLM: the context limit, the model's own count of the request, the output cap; an overflow naming no limit teaches one below the model's own count, else below the request's count; Counter.Refused reports whether a retry would be sent differently (kill_test: tests/models/room_test.go TestRefusalTeachesWhatItNames)
- [BINDING] origin: derived — Counter.Observe takes the exchange's previous report for the same model: a request of more bytes whose report reads no more input tokens than that previous report teaches that report's input tokens as the limit (a runtime that truncates keeps what its window holds); a report lower than a count is no cut, counts being estimates (kill_test: tests/models/room_test.go TestTruncationTeachesLimit)
- [BINDING] origin: derived — the reply's room (Counter.Room) is the most output tokens one of the model's replies took (usage reports, one before any), within the output cap; Usable is the context limit less the room; Ceiling is the budget ceiling less the room, never past Usable; MaxTokens for a request of n is the context limit (the ceiling while it is unknown) less n, within the output cap, so a request within Ceiling leaves its reply at least the room (kill_test: tests/models/room_test.go TestReplyRoom)
- [ADVISORY] origin: derived — what the counter learned (ratios, limits, longest reply, caps) is kept in the settings row "counter" and read back at start (MarshalState, LoadState)

## open gaps
- G012 — sub-agent model default
- G124 — the reply's room
- G150 — an overflow error caused by the completion's room is read as the input passing the window
