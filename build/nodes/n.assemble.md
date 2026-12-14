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
- every request is counted before it is sent; one that opens an exchange never exceeds B, except one whose owner's and agent's words, which TP-08 never cuts, pass B on their own: it goes out with them whole and its readings filled to the line, within the ceiling (G106); none exceeds the ceiling (an exchange that reaches it folds what came before it); a request whose owner's and agent's words alone pass the ceiling is not sent and nothing in it is cut: its turn fails with the "model" step past the ceiling (G106)
- every rendered line is a byte-exact span of a sealed turn or heard stretch, a gap marker, or a computed count marked as the harness's own
- consecutive requests diverge only at band boundaries
- heard rows appear only in the user turn, never in a band or the tail
- the tail folds only as an exchange opens, or as an exchange reaches the ceiling, and never folds the newest sheet; within an exchange the request only grows until it reaches the ceiling; an oversized tool result fills to the line inside the tail like everything else (TP-08)
- the model's thinking is never stored and leaves when the exchange closes
- B per model: starts 32K, floor 16K, ceiling 200K, each capped at the model's context limit; moves per TP-06; a model with no budget row (new to the agent) starts at 32K, and a model switched back to reads the B its own row holds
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
  kill_test: tests/assemble/assemble_test.go TestBudgetOnOpening
  negative_check: seen red (re-run 2026-11-27) — assemble_test.go:60: opening request 25 counted 16016 tokens, B is 16000
  status: killed
- D2: places a lit heard line into the tail so it rides later requests
  kill_test: tests/assemble/assemble_test.go TestHeardUserTurnOnly
  negative_check: seen red (re-run 2026-11-27) — assemble_test.go:183: a heard line rode into a later exchange's request
  status: killed
- D3: rewrites a band mid-exchange when a rank changes
  kill_test: tests/assemble/assemble_test.go TestCacheBreaksOnBoundaries
  negative_check: seen red (re-run 2026-11-27) — assemble_test.go:156: request 2 changed message 0 inside the tail
  status: killed
- D4: stores the model's thinking with the sheet
  kill_test: tests/assemble/assemble_test.go TestNoThinkingStored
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
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — strike_test.go:86: after the failure the spotlight carries the strike 0 times; again (2026-12-01, local amd64, wf/assemble, the test rewritten for bands that share no line) — strike_test.go:119: after the failure the spotlight carries the strike 0 times
  status: killed
- D20: a struck line renders in a rebuilt band like any other (the strike hidden)
  kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — strike_test.go:91: the rebuilt recent band does not render the line struck; again (2026-12-01, local amd64, wf/assemble, the test rewritten for bands that share no line) — strike_test.go:133: the rebuilt deep band does not render the line struck
  status: killed
- D21: one rebuild record for both bands, so a strike stops riding when the recent band is rebuilt while the deep band still shows the line unstruck
  kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — strike_test.go:96: with the deep band still frozen the spotlight carries the strike 0 times; again (2026-12-01, local amd64, wf/assemble, the deep band's loop id moved at the recent band's rebuild) — strike_test.go:124: with the deep band still frozen the spotlight carries the strike 0 times
  status: killed
- D22: a line both bands show is struck in the spotlight once per band
  kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild
  negative_check: seen red (2026-12-01, local amd64, wf/recall2, the first build of this round) — strike_test.go:86: after the failure the spotlight carries the strike 2 times; no longer seen (2026-12-01, local amd64, wf/assemble): with the spotlight's once-per-line read removed the rewritten test stays green, because no line renders in both bands (D26, D27); again (2026-12-14, local go test in a copy of the tree at 38fb4b2, spotlight.go:94's !struck[l.Fragment] removed; by the lane and by its verifier): tests/assemble all green, since the deep and recent bands' struck lines share no fragment while D26, D27 and D31 hold (strike_test.go:113 and promotion_test.go:42 assert it)
  status: killed by structure (D26, D27, D31: no line renders in both bands, so the guard has nothing to catch; G169)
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
  negative_check: seen red (2026-12-01, local amd64, wf/recall, the tally attributes dropped) — readthrough_test.go:170: the draft's followed line does not carry its step's tally
  status: killed
- D34: the owner's replies are kept across followed lines, so a step that never waited shows another step's replies
  kill_test: tests/assemble/readthrough_test.go TestFollowedWaitedShowsReplies
  negative_check: seen red (2026-12-01, local amd64, wf/recall, the replies not reset per line) — readthrough_test.go:148: a step that never waited shows replies
  status: killed
- D35: what a struck call was redone as is kept across followed lines, so a step whose wording is not struck shows a redo
  kill_test: tests/assemble/readthrough_test.go TestFollowedRedoneAs
  negative_check: seen red (2026-12-01, local amd64, wf/recall, the redo not reset per line) — readthrough_test.go:200: a step whose wording is not struck shows a redo
  status: killed

- D24: the strata fill ignores the deadband: at a rebuild a line the band showed gives its place to one whose v is within the deadband of its own
  kill_test: tests/assemble/deadband_test.go TestDeadbandHoldsTheLine
  negative_check: seen red (2026-12-01, local amd64, wf/assemble, held ranking by v alone) — deadband_test.go:89: turn 65: the spaced line took the massed line's place at r 1.0085 (the rebuild before at 0.9954, 0 rebuilds held it ahead within the deadband); the deadband is 0.05
  status: killed
- D25: the deadband freezes a band: a line it showed keeps its place against one whose v beats its own by more than the deadband
  kill_test: tests/assemble/deadband_test.go TestDeadbandHoldsTheLine
  negative_check: seen red (2026-12-01, local amd64, wf/assemble, a shown line's v held at 1e9 times its own) — deadband_test.go:94: the spaced line never took the massed line's place (r 1.316)
  status: killed
- D26: a promotion draws the deep shortlist from the recent pool with the fold in it and keeps the fold as the new recent pool, so the fold's lines render in both bands
  kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild
  negative_check: seen red (2026-12-01, local amd64, wf/assemble, the fold appended before the promotion and kept after it, as round 3 built it) — strike_test.go:113: a line renders in both bands after the promotion: "4 owner and the hoses"
  status: killed
- D27: a promotion never empties the recent pool, so it grows past four merges of sheets and its lines render in both bands
  kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild
  negative_check: seen red (2026-12-01, local amd64, wf/assemble, the recent pool kept at the promotion) — strike_test.go:113: a line renders in both bands after the promotion: "1 owner the pump in the culvert needs a restart"
  status: killed
- D28: the record of what a band shows drops the struck mark, so a later failure reaching a line the band already renders struck brings its strike into the spotlight
  kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild
  negative_check: seen red (2026-12-01, local amd64, wf/assemble, the band's lines recorded unmarked) — strike_test.go:141: a later failure brought the strike of a line the deep band renders struck 1 times
  status: killed
- D29: the budget controller scans every outcome ever settled at each opening, skipping in code those before its cursor, so an opening's work grows with the history
  kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn
  negative_check: seen red (2026-12-01, local amd64, wf/assemble 49ed4f3, the outcome query unbounded and the cursor applied per row; four cores shared, load average about 4) — flat_test.go:136: assemble: median 73.264043ms on the million-turn store past the thousand-turn store's largest 71.987591ms (the million-turn store's fastest 49.0 ms against the thousand-turn store's median 43.5 ms); green without it on the same code (1M median 40.8 ms, 1K largest 50.1 ms)
  status: killed
- D30: re-tells are read against no strata line (the record of what each band shows read by strikes alone), so a re-tell of a line a band showed is the lamp's miss
  kill_test: tests/assemble/budget_test.go TestRetellInStrataIsMissed
  negative_check: seen red (2026-12-01, local amd64, wf/assemble, View returning no band line) — budget_test.go:305: the re-tell of a line the recent band showed was not read as a miss: "{\"n0\":1,\"k0\":1,\"cusum\":0,\"since\":1,\"grown\":false,\"missed\":0,\"up\":0}"
  status: killed
- D31: a promotion ranks a fragment once for each pool that holds it, so on a store an earlier build left (its recent pool's turns in the deep shortlist too) the deep band renders a line twice
  kill_test: tests/assemble/promotion_test.go TestPromotionRanksEachFragmentOnce
  negative_check: seen red (2026-12-01, local amd64, wf/assemble, before the fix and again with the seen check dropped from rank) — promotion_test.go:42: the deep band renders a line twice: "3 owner and the hoses are cracked"
  status: killed
- D36: Loop.fit cuts the owner's words like a reading to hold an opening to B
  kill_test: tests/assemble/owner_words_test.go TestOwnerWordsPastBGoWhole
  negative_check: seen red (2026-12-02, local amd64 go test on wf/r7-contracts 6c443b1, fit taking owner parts among the readings it fills) — owner_words_test.go:28: the owner's 40022 bytes were cut to hold the opening to B 8000 (it counted 1606 tokens); again with a reading in the tail (2026-12-03, local amd64 go test on wf/r7c-contracts) — owner_words_test.go:50: the owner's 40022 bytes were cut to hold the opening to B 8000 (it counted 4477 tokens); and the readings' half (fit returning with no room, the readings whole) — owner_words_test.go:88: beside the owner's words past B, the tail's 18706-byte reading went whole (18706 bytes), not filled to the line
  status: killed
- D37: an open redline renders the loop's text, the line settle composed (tool, call, ' → ', the reading cut at 400 bytes with no gap marker), as at 4347602
  kill_test: tests/assemble/redline_test.go TestOpenRedlineIsSpans, TestOpenRedlineCutIsFirstFragment
  negative_check: seen red (2026-12-02, local amd64 go test on wf/r7-contracts 6c443b1, the spotlight rendering every open loop's text) — redline_test.go:60: with the failed reading the inbound, the spotlight does not carry the failed call alone, byte for byte from turn 1: … <open kind="redline" turn="1">gatectl {"x":"open north gate 4"} → read by a sub-agent (this tool has no readings yet); its notes: …; the cut's forms (2026-12-03, local amd64 go test on wf/r7c-contracts), the reviewer's M1 (the reading's first 400 bytes and a gap of 1) — redline_test.go:138: the open redline's cut reading is not turn 2's first fragment and a gap of the 405 left out; M7 (no whole option, the second fragment) — redline_test.go:92: the open redline's reading, room to spare, is not turn 2's whole, and redline_test.go:138
  status: killed
- D38: B restarts at 32K on a change of model, so a model switched back to loses the B its row held
  kill_test: tests/assemble/budget_test.go TestBudgetPerModel
  negative_check: seen red (2026-12-02, local amd64 go test on wf/r7-contracts 6c443b1, Controller.Open resetting the row of an opening's first model when it differs from the last opening's) — budget_test.go:151: switched back to model-a after model-b, model-a's B is 32000, want the 24000 its row held
  status: killed
- D43: the readings are filled to more room than the tail's share leaves once the owner's and the agent's words are counted, so beside owner's words past B a reading still takes fragments
  kill_test: tests/assemble/owner_words_test.go TestOwnerWordsPastBGoWhole
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7d-contracts, the verifier's m3c: FillReadings given max(1000, room)) — owner_words_test.go:99: beside the owner's words past B, which leave the readings no room, the tail's reading took "log line 0: the pump at station 0 reported pressure nominal". The verifier's m3d (the owner's words left out of the room's count) stays green and is no defect: fit counts the request after each fill and takes what passes B off the room, so the next fill is the one the owner's words leave (here none)
  status: killed
- D44: an opening whose owner's words alone pass the ceiling is sent anyway (Loop.call's ceiling check removed), so a request past the ceiling reaches the model
  kill_test: tests/assemble/owner_words_test.go TestOwnerWordsPastCeilingRefused
  negative_check: seen red (2026-12-04, local amd64 go test from a copy of the tree on wf/r15-ceiling, the n > ceiling refusal in Loop.call never taken) — owner_words_test.go:145: the owner's words alone past the ceiling 199999: 1 requests sent, the turn ended model request (400): {"type":"error","error":{"type":"invalid_request_error","message":"sent"}}; want none sent
  status: killed
- D45: a door message's line is read as a re-tell, so how Claude restates the owner moves B (G300)
  kill_test: tests/assemble/budget_test.go TestDoorRetellMovesNoBudget; tests/loop/door_test.go TestFitsReadThePhoneOnly
  negative_check: seen red (2026-12-14, local amd64 go test from a copy of the tree on wf/d2-k45 at 2f30ce7, the loop's door guard removed: `!l.exDoor` dropped from server/loop/exchange.go:84's check that reads an owner's message for re-tells, so a door message's lines are read as re-tells; the guard lives in the loop alone, l.exDoor set at exchange.go:40 from doorOpened, server/loop/door.go:197, while budget.Retells, server/budget/budget.go:341, selects by turn and writer and never reads the device) — budget_test.go:378: the door telling again a line in view reached the start rate as 1 misses, want 0; with the in-view half left out of the scratch copy, the one-step-up half (budget_test.go:390 in the committed file): the door telling again a line one step up moved B to 24000, want 16000; the same mutation reddens door_test.go:138 (TestFitsReadThePhoneOnly): a door message telling again a line in view was read as 1 re-tells
  status: killed

## clauses
- [BINDING] origin: derived — TP-06 as built (server/budget): each model's B and controller state sit in its own budget row, which a change of model never resets (a model with no row reads the start); B moves only as an exchange opens, from the outcomes settled since the last opening (in the order settled, each charged to the model that wrote the call it settles) and the re-tells found since; failures, redos and in-view re-tells feed a Bernoulli CUSUM against the model's rate while its B was at the start (rule of succession, counted before each outcome, from the cold start's 20 samples on), tuned so its in-control run length is the least at or past 1,000 outcomes; a crossing shrinks B by a quarter, never below the floor; a re-tell one step up grows B 8K, at most once per 20 outcomes, never past the ceiling; floor, start and ceiling are each capped at the model's context limit (kill_test: tests/assemble/budget_test.go TestBudgetShrinksOnCUSUM, TestBudgetPerModel, TestBudgetFloorAndCeiling, TestBudgetGrowsOncePer20, TestCUSUMTuned)
- [BINDING] origin: derived — a re-tell is an owner's line whose parent (the earlier line it retraces most or repeats whole, TP-02 step 5) the owner wrote or a tool read, in a turn no overheard words opened; it is read against the request the owner answered: in view (its strata lines, its tail, its exchange's written spotlight lines) is a miss; one step up (the lines the strata fill would add at B + 8K, and the folded sheets when the fold would not have been needed there, as of the last fold) grows B; any other is the lamp's miss (kill_test: tests/assemble/budget_test.go TestRetellsRead, TestRetellInViewIsMissed, TestRetellInStrataIsMissed, TestRetellOneStepUpGrows)
- [BINDING] origin: derived — TP-T7 for the controller: server/budget imports nothing that holds the underlay and names no overheard table or column but the thread's heard_opened mark (kill_test: tests/assemble/budget_test.go TestControllerReadsNoUnderlay)
- [BINDING] origin: derived — TP-08 as built: an opening request that still passes B after the fold keeps the newest sheet; the readings in it and in the inbound (tool results, job results, a stored v0.1.3 wheel page), cut into fragments as the grammar cut them when written, fill the tail's share of B (the half of what B leaves after the tool list, system prompt and spotlight cap) less the tail's other parts, never past B, ranked by v (ink, trust 1, lines lighter than the median line scaled down); each renders its taken fragments byte for byte with a harness gap marker counting what it left out, for the rest of the exchange; the owner's and the agent's words are never cut (kill_test: tests/assemble/budget_test.go TestOversizedNewestSheetFillsToLine)
- [BINDING] origin: derived — TP-T4 at the ceiling: a request within an exchange that would pass the ceiling (200K, or the model's context limit) folds the sheets that came before the exchange; if the exchange alone still passes it, its readings fill to the line as at an opening, and the exchange goes on unless its owner's and agent's words alone still pass it (the third case below: Loop.call refuses it and the exchange ends with the "model" step past the ceiling) (kill_test: tests/assemble/budget_test.go TestExchangeAtCeilingFolds)
- [BINDING] origin: derived — TP-08 against TP-T4 (G106): an opening whose owner's and agent's words alone pass B goes out with them whole, its readings filled to the line (the fill leaves them no room), past B and within the ceiling; it is the one opening B does not hold (kill_test: tests/assemble/owner_words_test.go TestOwnerWordsPastBGoWhole)
- [BINDING] origin: derived — TP-08 against TP-T4 (G106), the third case: an opening whose owner's and agent's words alone pass the ceiling (200K, or the model's context limit, each less the reply's room; the API takes a message body up to 1 MiB, past 200K at the fixture model's four bytes a token) is not sent and nothing in it is cut: Loop.call refuses it on every route (errCeiling), the turn fails with the "model" step past the ceiling, and nothing is sealed (kill_test: tests/assemble/owner_words_test.go TestOwnerWordsPastCeilingRefused)
- [BINDING] origin: derived — TP-T3, TP-07 for open loops: an open redline rides the spotlight as spans, <open kind="redline" turn tool> the failed call's bytes from its turn, then <redline turn> the reading it failed with from the turn that holds it, whole where it fits the spotlight's room, else exactly its first grammar fragment and a gap marker counting the fragments left out; while that reading is the inbound beside the spotlight the call rides alone; a redline's loops.text (composed for the heard wake) is never rendered; the system rules name <open> (kill_test: tests/assemble/redline_test.go TestOpenRedlineIsSpans, TestOpenRedlineCutIsFirstFragment)
- [BINDING] origin: derived — a turn's shown list is the spotlight lines its request carries, never a lit line the cap left out (kill_test: tests/assemble/budget_test.go TestShownIsWritten)
- [BINDING] origin: derived — MR-3 as built: the budget controller's read of the outcomes settled since the last opening (the deep past's settled where it ends), and the opening request's spotlight (with the ids in view), bands, build and count, on a million-turn store living the same recent history as a thousand-turn store, take no longer than the small store's largest time for the same twenty task events (kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn)
- [BINDING] origin: derived — TP-04, TP-07: a line under the strike line renders struck (struck="1", the line's bytes unchanged) in the band built after its τ fell; one record per band holds the lines it renders, each marked when it renders struck, and the newest loop id at its build: re-tells are read against its lines (TP-06), and a line it renders unstruck that a later failure strikes rides in the spotlight once, as <struck turn who>its bytes</struck>, after the open loops, until every band showing it unstruck is rebuilt (the deep band only at a promotion); what followed comes next, a <followed> line per step with its tallies and its newest call's bytes, until the spotlight cap (kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild, tests/assemble/followed_test.go TestWhatFollowed)
- [BINDING] origin: derived — TP-05 promotion as an LSM compaction at size ratio 4: every fourth merge the recent pool (the sheets folded since the last promotion) joins the deep pool, the deep shortlist is drawn from the old shortlist and those sheets, and the merge's fold starts the recent pool afresh; no sheet is in both pools, no line renders in both bands, the recent pool holds at most four merges of sheets (TP-08), and the deep band holds nothing before the first promotion; a rank takes each fragment once, so a store an earlier build left with its pools overlapping renders each line once at its next promotion (kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild, tests/assemble/promotion_test.go TestPromotionRanksEachFragmentOnce)
- [BINDING] origin: derived — the deadband (Parameter schedule, 5%): a band's fill, its shortlist's and one step up's keep a line the band showed against one it did not show unless that one's v beats its own by more than the deadband, so a band rebuilt as v drifts keeps its bytes until a line passes the deadband (kill_test: tests/assemble/deadband_test.go TestDeadbandHoldsTheLine)
- [ADVISORY] origin: derived — TP-04's cold rebuild is Assembler.Rebuild: both strata re-ranked from the pools they hold, nothing folded or promoted, the margin's folded sheets kept as of the last fold; TP-05's call after an idle gap past the cache lifetime sits in the loop and is not made yet (proposed gap: TP-05's idle re-rank)
- [ADVISORY] origin: derived — TP-T16 as run (2026-12-01, local amd64, four cores shared with other builds): on wf/assemble c619281 (load average 2–4), deep past 999,000 turns in 26m24s, 2,000,016 fragments; medians 1M / 1K (1K largest) over 20 task events: assemble, with the controller's opening read, 45.8 / 38.8 ms (67.3), index 12.4 / 16.2 (111.7), cover 33.2 / 16.4 (34.7), event 187.9 / 221.9 (581.5); on 02e2403 (load average 2–4), assemble 40.8 / 36.0 (50.1), index 12.8 / 15.3 (60.1), cover 28.6 / 17.5 (35.2), event 189.0 / 206.6 (431.5); against the run n.recall records (made before strikes and what followed rode the spotlight and before the controller existed), assemble is 4.4–5.4× on both stores and the other stages 1.5–3×; cover's million-turn median sits within 5% of the young store's largest (n.recall's, L0162)
- [ADVISORY] origin: derived — TP-T17 as run with promotions as compactions, the deadband and one record per band (2026-12-01, local amd64, wf/assemble c619281, four cores shared, load average 4–9): the synthetic year (19,825 owner messages, 116 probes, 84 tellings; both lives at B = 32K): tracer paper 9 re-tells and 10 repeats of a struck step in 194 calls, the plain window 68 and 70 in 255, 47 min for both lives; n.recall's run before (wf/recall2 b8dd4de) drew 8 and 10 in 194
- [ADVISORY] origin: derived — acceptance as run with open redlines as spans, owner words past B whole and the per-byte count bound (2026-12-02, local amd64, fresh plebian-sysd:22.04 boxes, the release artifact built in plebian-setup-build:22.04 from wf/r7-contracts 0e8b9a2; shared cores): A03 (17.2 s, 6 assertions true), A04 (21.9 s, 6 true: redline_opened counts the open redline's <open kind="redline"> as before), A15 (20.2 s, 11 true: A03 and A04 on the OpenAI-compatible format counted at one token per byte, budget_per_model), A20 green; TP-T17 passed on aa0e50e (2026-12-02, local amd64, shared cores, its stores on tmpfs after the disk filled at the first try): tracer paper 20,171 turns, 2 re-tells and 0 repeats of a struck step in 185 calls, the plain window 20,307 turns, 68 and 70 in 255, 42.3 min for both lives, the same counts to the turn as n.loop records for a744ff1
- [ADVISORY] origin: derived — the open-loop and kept-order reads go through a partial index on open loops; the synthetic year opens too few loops (a redline per step's first run) for TP-T16 to see a scan of every loop ever opened, so no demon is claimed for it
- [BINDING] origin: derived — TP-02 step 9, TP-04, TP-07 in the spotlight: after the frozen bands' strikes, each signature-check recall rides once, as <struck turn who="agent" tool>the call's bytes</struck> then <redline turn closed>the reading the call failed with, byte for byte from the turn named (its first fragment and a gap marker when the whole does not fit)</redline>, its call fragment in the turn's shown list; each <followed> line carries its own step's annotations and no other's: as_drafted, changed and turned_down attributes on a drafted step, a <reply turn> line per owner's reply (its bytes) under a step that waited, a <redone turn> line (the call's bytes) under a struck step; the system rules name each tag (kill_test: tests/assemble/signature_test.go TestSignatureCheck, tests/assemble/readthrough_test.go TestFollowedDraftTally, TestFollowedWaitedShowsReplies, TestFollowedRedoneAs)
- [BINDING] origin: derived — only a line of an owner's message from the phone is read as a re-tell; a door message's line is never one and moves no budget; the guard is the loop's (server/loop/exchange.go reads an owner's message for re-tells only when no door opened the exchange), budget.Retells and the controller holding none of their own (G300) (D45) (kill_test: tests/assemble/budget_test.go TestDoorRetellMovesNoBudget)

## open gaps
- G001 — default parameters are conventions awaiting refit
- G106 — an opening whose owner's words alone pass B goes out past B, within the ceiling; past the ceiling it is not sent
- G218 — at most 8 lit lines per beam, a count no source gives
- G300 — phone-only fits
