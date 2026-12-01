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
- every request is counted before it is sent; one that opens an exchange never exceeds B; none exceeds the ceiling (an exchange that reaches it folds what came before it)
- every rendered line is a byte-exact span of a sealed turn or heard stretch, a gap marker, or a computed count marked as the harness's own
- consecutive requests diverge only at band boundaries
- heard rows appear only in the user turn, never in a band or the tail
- the tail folds only as an exchange opens, or as an exchange reaches the ceiling, and never folds the newest sheet; within an exchange the request only grows until it reaches the ceiling; an oversized tool result fills to the line inside the tail like everything else (TP-08)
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
- D6: B never moves: the controller reads no outcomes, so failures past the start rate leave B at 32K
  kill_test: tests/assemble/budget_test.go TestBudgetShrinksOnCUSUM
  negative_check: seen red (2026-12-01, local go test, Open skipping every outcome) — budget_test.go:83: after 20 successes and 8 failures the next exchange opened under B 32000, want 24000
  status: killed
- D7: one controller state for every model: each outcome is charged to one shared row
  kill_test: tests/assemble/budget_test.go TestBudgetPerModel
  negative_check: seen red (2026-12-01, local go test, outcomes charged to one row) — budget_test.go:137: model-a's failures left B at 32000 for model-a and 32000 for model-b
  status: killed
- D8: a shrink ignores the floor
  kill_test: tests/assemble/budget_test.go TestBudgetFloorAndCeiling
  negative_check: seen red (2026-12-01, local go test, the floor dropped from the shrink) — budget_test.go:149: after 400 failures B is 0, want the floor 16000
  status: killed
- D9: B grows on every re-tell one step up, not at most once per 20 outcomes
  kill_test: tests/assemble/budget_test.go TestBudgetGrowsOncePer20
  negative_check: seen red (2026-12-01, local go test, the outcome count since the last growth unread) — budget_test.go:187: B grew again within 20 outcomes: 48000
  status: killed
- D10: the CUSUM's threshold is picked, not tuned to one false alarm per 1,000 outcomes
  kill_test: tests/assemble/budget_test.go TestCUSUMTuned
  negative_check: seen red (2026-12-01, local go test, threshold capped at 5) — budget_test.go:212: p0 0.05: h 5 is not the least threshold with a run length of 1000
  status: killed
- D11: a re-tell of a line that was in view is read as the lamp's miss
  kill_test: tests/assemble/budget_test.go TestRetellsRead, TestRetellInViewIsMissed
  negative_check: seen red (2026-12-01, local go test, the in-view case removed) — budget_test.go:265: re-tells read as 0 missed and 1 one step up, want 1 and 1; budget_test.go:278: the re-tell of a line in the tail was not read as a miss
  status: killed
- D12: the controller counts a correction of a line written in a turn overheard words opened (TP-T7)
  kill_test: tests/assemble/budget_test.go TestRetellsRead
  negative_check: seen red (2026-12-01, local go test, the heard_opened filter dropped) — budget_test.go:265: re-tells read as 2 missed and 1 one step up, want 1 and 1
  status: killed
- D13: a fold records no margin, so no re-tell is ever one step up and B never grows
  kill_test: tests/assemble/budget_test.go TestRetellOneStepUpGrows
  negative_check: seen red (2026-12-01, local go test, the folded sheets left out of the margin) — budget_test.go:319: the gate card's line 3 is not one step up after the first fold
  status: killed
- D14: the budget controller reads the underlay (TP-T7)
  kill_test: tests/assemble/budget_test.go TestControllerReadsNoUnderlay
  negative_check: seen red (2026-12-01, local go test, a count of heard rows read in Open) — budget_test.go:361: ../../server/budget/budget.go names "heardRows"
  status: killed
- D15: an opening request whose newest sheet holds an oversized reading is sent whole, past B
  kill_test: tests/assemble/budget_test.go TestOversizedNewestSheetFillsToLine
  negative_check: seen red (2026-12-01, local go test, the opening fill removed; again on 62f309f + the single opening count) — budget_test.go:431: the opening request after the oversized reading counted 12296 tokens, B is 8000
  status: killed
- D16: an exchange that reaches the ceiling is refused instead of folding what came before it
  kill_test: tests/assemble/budget_test.go TestExchangeAtCeilingFolds
  negative_check: seen red (2026-12-01, local go test, the ceiling fold skipped) — kit.go:209: loop: past the ceiling: request of 15611 tokens passes the ceiling 15000
  status: killed
- D17: a turn records as shown every line the lamp lit, including those the spotlight's cap left out of the request
  kill_test: tests/assemble/budget_test.go TestShownIsWritten
  negative_check: seen red (2026-12-01, local go test, lit lines recorded as shown when lit) — budget_test.go:362: turn 61 records line 65 as shown, but its request carries no such lit line
  status: killed
- D18: no line gets a parent (TP-02 step 5's "the one it retraces most becomes its parent" unwritten), so no re-tell is ever read
  kill_test: tests/assemble/budget_test.go TestRetellInViewIsMissed, TestRetellOneStepUpGrows
  negative_check: seen red (2026-12-01, local go test, recall's Cover writing no parent) — budget_test.go:278: the re-tell of a line in the tail was not read as a miss; budget_test.go:324: a re-tell one step up left B at 16000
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
- D32: the signature check's recall renders the redline without its struck call
  kill_test: tests/assemble/signature_test.go TestSignatureCheck
  negative_check: seen red (2026-12-01, local amd64, wf/recall, the <struck> line dropped) — signature_test.go:91: writing port 8080 again did not bring back the failed call struck beside its redline
  status: killed
- D33: a drafted step's followed line carries no tally
  kill_test: tests/assemble/readthrough_test.go TestFollowedDraftTally
  negative_check: seen red (2026-12-01, local amd64, wf/recall, the tally attributes dropped) — readthrough_test.go:167: the draft's followed line does not carry its step's tally
  status: killed
- D34: the owner's replies are kept across followed lines, so a step that never waited shows another step's replies
  kill_test: tests/assemble/readthrough_test.go TestFollowedWaitedShowsReplies
  negative_check: seen red (2026-12-01, local amd64, wf/recall, the replies not reset per line) — readthrough_test.go:145: a step that never waited shows replies
  status: killed
- D35: what a struck call was redone as is kept across followed lines, so a step whose wording is not struck shows a redo
  kill_test: tests/assemble/readthrough_test.go TestFollowedRedoneAs
  negative_check: seen red (2026-12-01, local amd64, wf/recall, the redo not reset per line) — readthrough_test.go:197: a step whose wording is not struck shows a redo
  status: killed

## clauses
- [BINDING] origin: derived — TP-06 as built (server/budget): each model's B and controller state sit in its own budget row; B moves only as an exchange opens, from the outcomes settled since the last opening (in the order settled, each charged to the model that wrote the call it settles) and the re-tells found since; failures, redos and in-view re-tells feed a Bernoulli CUSUM against the model's rate while its B was at the start (rule of succession, counted before each outcome, from the cold start's 20 samples on), tuned so its in-control run length is the least at or past 1,000 outcomes; a crossing shrinks B by a quarter, never below the floor; a re-tell one step up grows B 8K, at most once per 20 outcomes, never past the ceiling; floor, start and ceiling are each capped at the model's context limit (kill_test: tests/assemble/budget_test.go TestBudgetShrinksOnCUSUM, TestBudgetPerModel, TestBudgetFloorAndCeiling, TestBudgetGrowsOncePer20, TestCUSUMTuned)
- [BINDING] origin: derived — a re-tell is an owner's line whose parent (the earlier line it retraces most or repeats whole, TP-02 step 5) the owner wrote or a tool read, in a turn no overheard words opened; it is read against the request the owner answered: in view (its strata lines, its tail, its exchange's written spotlight lines) is a miss; one step up (the lines the strata fill would add at B + 8K, and the folded sheets when the fold would not have been needed there, as of the last fold) grows B; any other is the lamp's miss (kill_test: tests/assemble/budget_test.go TestRetellsRead, TestRetellInViewIsMissed, TestRetellOneStepUpGrows)
- [BINDING] origin: derived — TP-T7 for the controller: server/budget imports nothing that holds the underlay and names no overheard table or column but the thread's heard_opened mark (kill_test: tests/assemble/budget_test.go TestControllerReadsNoUnderlay)
- [BINDING] origin: derived — TP-08 as built: an opening request that still passes B after the fold keeps the newest sheet; the readings in it and in the inbound (tool results, job results, the wheel's page), cut into fragments as the grammar cut them when written, fill the tail's share of B (the half of what B leaves after the tool list, system prompt and spotlight cap) less the tail's other parts, never past B, ranked by v (ink, trust 1, lines lighter than the median line scaled down); each renders its taken fragments byte for byte with a harness gap marker counting what it left out, for the rest of the exchange; the owner's and the agent's words are never cut (kill_test: tests/assemble/budget_test.go TestOversizedNewestSheetFillsToLine)
- [BINDING] origin: derived — TP-T4 at the ceiling: a request within an exchange that would pass the ceiling (200K, or the model's context limit) folds the sheets that came before the exchange; if the exchange alone still passes it, its readings fill to the line as at an opening, and the exchange goes on (kill_test: tests/assemble/budget_test.go TestExchangeAtCeilingFolds)
- [ADVISORY] origin: derived — an opening request whose owner's or agent's words alone pass B goes out past B, within the ceiling: no owner words are cut (proposed gap: B clause vs owner words)
- [BINDING] origin: derived — a turn's shown list is the spotlight lines its request carries, never a lit line the cap left out (kill_test: tests/assemble/budget_test.go TestShownIsWritten)
- [BINDING] origin: derived — MR-3 as built: the opening request's spotlight (with the ids in view), bands, build and count, on a million-turn store living the same recent history as a thousand-turn store, take no longer than the small store's largest time for the same twenty task events (kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn)
- [BINDING] origin: derived — TP-04, TP-07: a line under the strike line renders struck (struck="1", the line's bytes unchanged) in the band built after its τ fell; each band keeps the lines it shows unstruck and the newest loop id at its build, and a line of either that a later failure strikes rides in the spotlight once, as <struck turn who>its bytes</struck>, after the open loops, until every band showing it unstruck is rebuilt (the deep band only at a promotion); what followed comes next, a <followed> line per step with its tallies and its newest call's bytes, until the spotlight cap (kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild, tests/assemble/followed_test.go TestWhatFollowed)
- [ADVISORY] origin: derived — the open-loop and kept-order reads go through a partial index on open loops; the synthetic year opens too few loops (a redline per step's first run) for TP-T16 to see a scan of every loop ever opened, so no demon is claimed for it
- [BINDING] origin: derived — TP-02 step 9, TP-04, TP-07 in the spotlight: after the frozen bands' strikes, each signature-check recall rides once, as <struck turn who="agent" tool>the call's bytes</struck> then <redline turn closed>the reading the call failed with, byte for byte from the turn named (its first fragment and a gap marker when the whole does not fit)</redline>, its call fragment in the turn's shown list; each <followed> line carries its own step's annotations and no other's: as_drafted, changed and turned_down attributes on a drafted step, a <reply turn> line per owner's reply (its bytes) under a step that waited, a <redone turn> line (the call's bytes) under a struck step; the system rules name each tag (kill_test: tests/assemble/signature_test.go TestSignatureCheck, tests/assemble/readthrough_test.go TestFollowedDraftTally, TestFollowedWaitedShowsReplies, TestFollowedRedoneAs)

## open gaps
- G001 — default parameters are conventions awaiting refit
