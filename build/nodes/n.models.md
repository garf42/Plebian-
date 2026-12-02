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
- token counts come from the provider's own counter where it has one, else from one token per byte of the request, raised to that model's highest tokens per byte in its usage reports where one passes it (a token covers at least one byte), so a request's count never falls short, before any report or after; the context limit comes from the listing where it gives one, else from the provider's overflow error or a usage report counting fewer input tokens than were sent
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
- D4: once a usage report arrives the count drops to the report's tokens per byte, so a later request denser than every report before it (a hex dump after English) counts short, and a runtime that truncates cuts it silently
  kill_test: tests/models/count_test.go TestCountsNeverShortAfterReports
  negative_check: seen red (2026-12-02, local go test on wf/r7-contracts e7c1b4d, Count reading the highest report alone as at 4347602) — count_test.go:82: after 20 reports of at most 0.250 tokens per byte, a 4185-byte request the model reads as 4047 tokens counted 1048; and with CountText alone reading it (Count holding the bound) — count_test.go:85: the 4000-byte dump the model reads as 4000 tokens counted 1001 as a span
  status: killed

## clauses
- [BINDING] origin: derived — AG-02 counting as built (server/models Counter): a provider without a counter of its own has each request counted at one token per byte of its body, raised to the model's highest tokens per byte in its usage reports where one passes one (byte-level BPE builds every token from one or more byte symbols; SentencePiece falls back to bytes), so no report lowers a count below the request's bytes and a later request denser than every report counts at or above what the model reads; a span counts by the same bound, except on a model whose provider counted its requests (Counter.Counted), where a span plans a fill at the highest report and the request's own count holds it to B (kill_test: tests/models/count_test.go TestCountsNeverShortAfterReports)

## open gaps
- G012 — sub-agent model default
