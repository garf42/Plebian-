# node: n.assemble

spec: TP-04, TP-05, TP-06, TP-08 (merges, sleep pass, no turn blows the budget); TP-T3, TP-T4, TP-T13, TP-T16 (MR-3); AG-02 (caching, thinking)

## assume
[BINDING] origin: specified
- in: n.recall — v, λ, strikes, loops, kept orders, what-followed tallies and lit exchanges for the current inbound
- in: n.underlay — heard lines lit past chance, each with the talk or thread around it, speaker or sender, and time
- in: n.models — token count of any text for the target model, the model's context limit, and its cache mode (explicit breakpoints or automatic prefix)

## guarantee
[BINDING] origin: specified
- out: one request per turn — tool band (a line per tool), fixed system rules, deep strata, recent strata, tail, one user turn holding the inbound with the spotlight quoted beside it, and a cache plan (breakpoints with lifetimes where the provider uses them)
- every request is counted before it is sent; one that opens an exchange never exceeds B; none exceeds the ceiling
- every rendered line is a byte-exact span of a sealed turn or heard stretch, a gap marker, or a computed count marked as the harness's own
- consecutive requests diverge only at band boundaries
- heard rows appear only in the user turn, never in a band or the tail
- the tail folds only as an exchange opens and never folds the newest sheet; within an exchange the request only grows
- the model's thinking is never stored and leaves when the exchange closes
- B per model: starts 32K, floor 16K, ceiling 200K, each capped at the model's context limit; moves per TP-06; restarts at 32K on a model change
- the sleep pass never runs on the reply path

## oracle
type: relational
risk: semantic,reproducibility
fixtures: `tests/assemble/` (TP-04 drawing at turn 48: 6K / 4.4K / 6.7K / 4.8K / 2.6K at B = 32K); MR-1…MR-3

## metamorphic relations
[BINDING] origin: specified
- MR-1: assemble the same turn in two separate processes ⇒ byte-identical request
- MR-2: swap the target provider's wire format ⇒ identical content in identical order; only breakpoint markup differs
- MR-3: assemble on a 1K-turn and a 1M-turn store with the same recent history ⇒ the same time within noise

## demons
- D1: checks the budget only after the spotlight is added mid-exchange, so an opening request passes B
  kill_test: tests/assemble/test_budget_on_opening
  negative_check: seen red (re-run 2026-11-27) — assemble_test.go:60: opening request 25 counted 16016 tokens, B is 16000
  status: killed
- D2: places a lit heard line into the tail so it rides later requests
  kill_test: tests/assemble/test_heard_user_turn_only
  negative_check: seen red (re-run 2026-11-27) — assemble_test.go:183: a heard line rode into a later exchange's request
  status: killed
- D3: rewrites a band mid-exchange when a rank changes
  kill_test: tests/assemble/test_cache_breaks_on_boundaries
  negative_check: seen red (re-run 2026-11-27) — assemble_test.go:156: request 2 changed message 0 inside the tail
  status: killed
- D4: stores the model's thinking with the sheet
  kill_test: tests/assemble/test_no_thinking_stored
  negative_check: seen red (re-run 2026-11-27) — assemble_test.go:121: turn 1 holds the model's thinking
  status: killed
- D5: what the memory brings never reaches the model: the frozen strata and the spotlight are built and left out of the request, while merges still fold the tail
  kill_test: tests/recall/remembers_test.go TestTP17Remembers
  negative_check: seen red (2026-12-01, Build clearing Deep, Recent and Spots) — remembers_test.go:99: tracer paper drew no fewer re-tells and repeats of a struck step than a plain window of the same B (87 vs 68 re-tells, 146 vs 71 repeats); tests/assemble went red on it too (assemble_test.go:67 the tail never folded into recent strata; :105 no strata lines rendered; :180 the lit heard line never reached the request it was lit for)
  status: killed
- D19: the spotlight carries no strike: a line a frozen band shows unstruck stays unstruck in view after a failure strikes it
  kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — strike_test.go:86: after the failure the spotlight carries the strike 0 times
  status: killed
- D20: a struck line renders in a rebuilt band like any other (the strike hidden)
  kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — strike_test.go:91: the rebuilt recent band does not render the line struck
  status: killed
- D21: one rebuild record for both bands, so a strike stops riding when the recent band is rebuilt while the deep band still shows the line unstruck
  kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — strike_test.go:96: with the deep band still frozen the spotlight carries the strike 0 times
  status: killed
- D22: a line both bands show is struck in the spotlight once per band
  kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild
  negative_check: seen red (2026-12-01, local amd64, wf/recall2, the first build of this round) — strike_test.go:86: after the failure the spotlight carries the strike 2 times
  status: killed
- D23: what followed is tallied and left out of the spotlight
  kill_test: tests/assemble/followed_test.go TestWhatFollowed
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — followed_test.go:62: what followed the owner's words: the spotlight holds no <followed> line
  status: killed

## clauses
- [BINDING] origin: derived — MR-3 as built: the opening request's spotlight (with the ids in view), bands, build and count, on a million-turn store living the same recent history as a thousand-turn store, take no longer than the small store's largest time for the same twenty task events (kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn)
- [BINDING] origin: derived — TP-04, TP-07: a line under the strike line renders struck (struck="1", the line's bytes unchanged) in the band built after its τ fell; each band keeps the lines it shows unstruck and the newest loop id at its build, and a line of either that a later failure strikes rides in the spotlight once, as <struck turn who>its bytes</struck>, after the open loops, until every band showing it unstruck is rebuilt (the deep band only at a promotion); what followed comes next, a <followed> line per step with its tallies and its newest call's bytes, until the spotlight cap (kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild, tests/assemble/followed_test.go TestWhatFollowed)
- [ADVISORY] origin: derived — the open-loop and kept-order reads go through a partial index on open loops; the synthetic year opens too few loops (a redline per step's first run) for TP-T16 to see a scan of every loop ever opened, so no demon is claimed for it

## open gaps
- G001 — default parameters are conventions awaiting refit
