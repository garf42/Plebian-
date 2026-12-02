# node: n.recall

spec: TP-01 (S, L, τ, λ), TP-02 (step 9, signature check), TP-04 (what followed), TP-07, TP-09; TP-T5, TP-T6, TP-T7, TP-T10, TP-T11, TP-T15, TP-T16, TP-T17; Plebian bindings (outside readings)

## assume
[BINDING] origin: specified
- in: n.grammar — uses with d fixed, labels per fragment, retraced shares, parent candidates
- in: n.loop — outcomes (exit codes, readings, owner messages, draft answers, redos) each naming the call it settles, and the ids in view for each action, and a clock turn's window runs (the turns of the step's counted runs in the window the clock found)
- in: n.underlay — the newest heard row at or before now by wall time, read through underlay.Parse as what followed's cue for a short owner message

## guarantee
[BINDING] origin: specified
- out: for turn n — S, L, τ and v per reachable fragment; λ and the lit fragments with their latest exchange per beam; strikes; open loops and kept orders; held-call decisions; signature-check recalls; what-followed tallies; per-body use counts for the inbound's rarest words
- rendering a fragment adds no ink; a tool repeating a reading adds none; no reading is ranked for the strata
- heard rows write no use, cover or outcome on a sheet
- only outcome records write trust; readings carry none; a line written in a turn heard words opened holds ½ until an owner message retraces it
- slot classes are never read when charging outcomes or closing loops
- a struck call repeated word for word in answer to its own failure is held once; issued again it runs; a non-identical call is never held
- elapsed wall-clock time changes no value; ten minutes idle and ten days idle leave identical stores after a sleep pass
- computing v for a turn's reach takes no longer on a million-turn store than on a thousand-turn store, within noise
- on a synthetic year-long thread the agent draws fewer re-tells and fewer repeats of a struck step than under a plain recent window of the same B

## oracle
type: differential
risk: semantic
reference: a naive implementation (every sum taken over every use, every cover recomputed) used only on small fixtures; `tests/recall/`; TP-03 worked example (port 8080's record 0.33 after its one call failed); MR-1…MR-4

## metamorphic relations
[BINDING] origin: specified
- MR-1: insert any wall-clock gap between turns ⇒ identical S, L, τ, v
- MR-2: render any set of fragments any number of times ⇒ identical S
- MR-3: a tool repeats a reading ⇒ the older reading's L drops; no S rises
- MR-4: run in two separate processes ⇒ identical values to the last bit

## demons
- D1: ink summed over every use of a label — values correct, per-turn cost grows with history (the probe saw a 9× slower label lookup at 1M turns)
  kill_test: tests/recall/test_flat_per_turn
  negative_check: seen red (re-run 2026-11-27) — recall_test.go:178: the test panicked
  status: killed
- D2: trust bumped whenever a line is repeated
  kill_test: tests/recall/test_repetition_never_moves_trust
  negative_check: seen red (re-run 2026-11-27) — recall_test.go:101: trust moved 0.7100 → 0.9770 by repetition
  status: killed
- D3: heard lines counted as uses on the sheets
  kill_test: tests/underlay/underlay_test.go TestHeardWritesNoUse
  negative_check: seen red (re-run 2026-11-27) — underlay_test.go:183: heard talk wrote 162 uses on the sheets (0 without a turn)
  status: killed
- D4: decay driven by the wall clock
  kill_test: tests/recall/test_idle_is_free
  negative_check: seen red (re-run 2026-11-27) — recall_test.go:118: ink depends on wall time: 0.4604157117345865 vs 0.44543756968426973
  status: killed
- D5: holds near-repeats of a struck call, not only exact ones
  kill_test: tests/loop/loop_test.go TestHeldOnce
  negative_check: seen red (re-run 2026-11-27) — loop_test.go:199: held 2, open redlines 1
  status: killed
- D6: the ink fold keeps a bucket per use whenever d varies between neighbouring uses (time buckets held to one mean d), so an irregularly used label's lookup is a sum over nearly every use
  kill_test: tests/recall/recall_test.go TestFlatPerTurn
  negative_check: seen red (2026-12-01, the bucket fold restored) — recall_test.go:201: ink with a use in 100% of turns: 89315 ns at 200K uses vs 37567 ns at 10K (at 70% of turns it held 8,159 buckets at 10K uses)
  status: killed
- D7: the lamp counts N by scanning every thread fragment
  kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn
  negative_check: seen red (2026-12-01, the lamp's N as COUNT(*) over thread fragments, on a copy of the million-turn store TP-T16 wrote) — flat_test.go:141: assemble: median 113.236378ms on the million-turn store past the thousand-turn store's largest 28.73295ms; event: median 320.455128ms on the million-turn store past the thousand-turn store's largest 152.929501ms
  status: killed
- D8: a word's first and last turns are read by walking every use of it
  kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn
  negative_check: seen red (2026-12-01, MIN(turn) and MAX(turn) over the word's thread uses, on a copy of the million-turn store TP-T16 wrote) — flat_test.go:141: assemble: median 39.363869ms on the million-turn store past the thousand-turn store's largest 17.046722ms; event: median 135.524661ms on the million-turn store past the thousand-turn store's largest 105.024904ms
  status: killed
- D9: the lamp ranks lit lines by v alone, dropping λ, so an old line the cue pins loses to fresher lines sharing a common word
  kill_test: tests/recall/recall_test.go TestCuePinsOld
  negative_check: seen red (2026-12-01) — recall_test.go:157: the cue that pins the fact 1698 turns back lit ["the code for shed 2198 is fine" (λ 7.2, v 3.2368) "the code for shed 2197 is fine" (λ 7.2, v 3.1959) "the code for shed 2196 is fine" (λ 7.2, v 3.1741) "the ferry reservation code is QX7M2" (λ 295.7, v 1.2227)]. TestTP17Remembers stays green with it installed: the tracer paper drew 19 re-tells and 19 repeats of a struck step in 202 calls (9 and 11 in 194 without it) against the plain window's 68 and 71, the strata holding what the lamp lost
  status: killed
- D10: nothing resamples the covering zero point, so it stays 0 and every later line that retraces so much as a common word darkens an old line
  kill_test: tests/recall/recall_test.go TestCoverZeroedAtMedian
  negative_check: seen red (2026-12-02, local amd64, wf/r5-cover c5644a1 and again on 54883ee, ResampleCover a no-op) — recall_test.go:177: a shed line sharing the fact's common words darkened it to 0.8339 (zero point ); recall_test.go:154: the cue that pins the fact 1698 turns back lit ["the code for shed 2198 is fine" (λ 7.2, v 3.2368) "the code for shed 2197 is fine" (λ 7.2, v 1.8628) "the code for shed 2196 is fine" (λ 7.2, v 1.0783) "the ferry reservation code is QX7M2" (λ 295.7, v 0.0000)], the shed lines of the fact's first SleepTurns turns having covered it. Under a reach of one (D27) TestCuePinsOld stayed green with D10 installed, so the zero point's clause names TestCoverZeroedAtMedian, which is red under either reach
  status: killed
- D11: a coarser rate grid: the fastest rate four e-folds below what a use's d needs (ink.Top 1 → −3)
  kill_test: tests/recall/recall_test.go TestInkKernel, TestInkRankMatchesReference
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — recall_test.go:263: the kernel is off by 100.00% at d=12.84, age 1; recall_test.go:202: labels 33 and 28 ranked against the reference by 6.9% (fold 3.0291 2.9264, exact 3.0834 3.3127)
  status: killed
- D12: what followed counts every past exchange the cue reaches, whatever share of its information they hold
  kill_test: tests/assemble/followed_test.go TestWhatFollowed
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — followed_test.go:62: the gravel order, sharing only "the", came back: <followed tool="order" n="1" worked="1" of="3" season="1" turn="3">{"x":"gravel"}</followed>
  status: killed
- D13: what followed holds every match in one context, the season ignored
  kill_test: tests/assemble/followed_test.go TestWhatFollowed
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — followed_test.go:62: the spring meter counted in season: <followed tool="gauge" n="2" worked="2" of="3" season="1" turn="5">…<followed tool="meter" n="1" worked="1" of="3" season="1" turn="7">
  status: killed
- D14: a tool's result reads what followed with the steps its exchange already ran
  kill_test: tests/assemble/followed_test.go TestWhatFollowed
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — followed_test.go:66: what followed, once the gauge was read in this exchange, still brought the gauge back
  status: killed
- D15: nothing keeps the store's median word (the setting stays 0), so struck wording as common as any word brings its failed call back
  kill_test: tests/assemble/signature_test.go TestSignatureCheck
  negative_check: seen red (2026-12-01, local amd64, wf/recall, the median word read as 0) — signature_test.go:101: pump, as common as the median word, brought back the failed call
  status: killed
- D16: the median word taken over the store's distinct words, not its tokens, so it is a word used once and no struck word is rarer
  kill_test: tests/assemble/signature_test.go TestSignatureCheck
  negative_check: seen red (2026-12-01, local amd64, wf/recall, the median over word types) — signature_test.go:91: writing port 8080 again did not bring back the failed call struck beside its redline
  status: killed
- D17: the signature check reads only the agent's words, so the owner's new writing reusing struck wording brings nothing back
  kill_test: tests/assemble/signature_test.go TestSignatureCheck
  negative_check: seen red (2026-12-01, local amd64, wf/recall, the owner's words left out of the writing) — signature_test.go:105: the owner's words reusing 8080 did not bring back the failed call
  status: killed
- D18: the signature check brings back an open redline too, beside the open loop that already carries it
  kill_test: tests/assemble/signature_test.go TestSignatureCheck
  negative_check: seen red (2026-12-01, local amd64, wf/recall, open redlines not skipped) — signature_test.go:77: with the redline open, the signature check brought it back besides the open loop
  status: killed
- D19: what was last heard is read by landing order, so offline audio that syncs late stands in for what was heard since
  kill_test: tests/assemble/readthrough_test.go TestFollowedThroughHeard
  negative_check: seen red (2026-12-01, local amd64, wf/recall, the newest heard row by id) — readthrough_test.go:67: what followed "do it", read through what was last heard: <followed tool="hose" n="1" worked="1" of="1" season="1" turn="3">{"x":"garden hose"}</followed>
  status: killed
- D20: a clock turn is read through every run of its step, not only its window's
  kill_test: tests/assemble/readthrough_test.go TestFollowedOnClockTurn
  negative_check: seen red (2026-12-01, local amd64, wf/recall, clockRuns returning all of the step's counted runs) — readthrough_test.go:110: what followed the clock turn, read through the window's past runs: … <followed tool="alert" n="1" worked="1" of="3" season="1" turn="5">{"x":"meter high"}</followed>
  status: killed
- D21: a step that waited for the owner shows the owner's first two replies, not the last two
  kill_test: tests/assemble/readthrough_test.go TestFollowedWaitedShowsReplies
  negative_check: seen red (2026-12-01, local amd64, wf/recall, the first two kept) — readthrough_test.go:141: the question's followed line does not show the owner's last two replies
  status: killed
- D22: a struck call shows the step's newest later call, not the one that redid it
  kill_test: tests/assemble/readthrough_test.go TestFollowedRedoneAs
  negative_check: seen red (2026-12-01, local amd64, wf/recall, every later call of the step read, newest first) — readthrough_test.go:197: the struck call does not show what it was redone as
  status: killed
- D23: what followed never reads a drafted step's tally from the standing table, so the owner sees a draft with no count of how its step's drafts went (TP-07)
  kill_test: tests/assemble/readthrough_test.go TestFollowedDraftTally
  negative_check: seen red (2026-12-01, go test ./tests/assemble locally on the merged round-4 tree, the standing read skipped for a drafted run) — readthrough_test.go:170: the draft's followed line does not carry its step's tally
  status: killed
- D28: the strike reads the failures a frozen band was built with (redlines up to its newest loop id) instead of those charged after it, so a line the band shows unstruck stays unstruck until the band is rebuilt
  kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild
  negative_check: seen red (2026-12-02, go test ./tests/assemble locally on 3d7b51e, StruckLines reading redlines with id <= the band's loop id) — strike_test.go:119: after the failure the spotlight carries the strike 0 times
  status: killed
- D24: the cover reaches past a sleep pass's span: at the widest each symbol's newest 32 earlier holders however old (the cap before L0162), so a young store, whose labels hold fewer than 32 fragments, covers less per turn than an old one, whose labels all fill the cap, and cover's work grows with history until the cap; at the narrowest one turn more (a holder laid exactly SleepTurns turns back)
  kill_test: tests/recall/recall_test.go TestCoverUntilConsolidated
  negative_check: seen red (2026-12-02, local amd64, wf/r5-cover 54883ee; first on c5644a1 at recall_test.go:210) — the newest 32 holders of every symbol in Cover's reach: recall_test.go:248: the version told 1001 turns back, beneath newer ones, lost light under the newest (0.0016 → 0.0002): the cover reached a line a sleep pass's span (500 turns) or more back; the window one turn wider (`c.turn < since`): recall_test.go:248: the version told 500 turns back, beneath newer ones, lost light under the newest (0.0156 → 0.0023)
  status: killed
- D25: a label's first sighting never holds it on the (symbol, fragment) index, so at the second sighting the label reaches no earlier fragment and a line told again after each of its words was written alone gets no parent
  kill_test: tests/recall/recall_test.go TestFirstSightingHoldsItsLabel, TestCoverUntilConsolidated, TestLayPastAFailedRebuild (n.grammar D8 is the same fault, held at the grammar)
  negative_check: seen red (2026-12-02, local amd64, wf/r5-cover, Index's first-sighting holders skipped; again on c5644a1 and on 54883ee) — recall_test.go:275: told again after each of its words, the line's parent is 0, not its first telling 1; recall_test.go:235: restated 502 turns later, linked only by its labels, the gate line kept its light 0.8455 (was 0.8455) and the restatement's parent is turn 503, not it (turn 3); with holders' filter inverted (only fragments holding none of the labels respelled) the same two lines; again on 56eab2b with TestLayPastAFailedRebuild red as well: recall_test.go:304: laid over a turn that no longer rebuilds, the error is <nil>, not the rebuild's
  status: killed
- D26: the cover's reach takes holders in the new sheet's own turn (turn ≤ n), so each symbol's newest holder is the line itself, a line is its own parent, and under a reach of one nothing earlier is covered
  kill_test: tests/recall/recall_test.go TestCoverUntilConsolidated, TestFirstSightingHoldsItsLabel, TestLayPastAFailedRebuild
  negative_check: seen red (2026-12-02, local amd64, wf/r5-cover 54883ee, `fr.turn <= ?` in Cover's reach; first on c5644a1) — recall_test.go:224: the version told 501 turns back, past a sleep pass's span, kept its light 0.7725 under the next version, which lies directly over it; recall_test.go:275: told again after each of its words, the line's parent is 8, not its first telling 1; recall_test.go:311: past turn 1 failing to rebuild, the gravel line kept its light 0.1779 (was 1.0000) and the new line's parent is turn 14, not it (turn 2)
  status: killed
- D27: the cover's window narrower than a sleep pass's span, at the narrowest a reach of one (each symbol's newest earlier holder only): flat, but a line takes one cover per label however much is laid over it, so repeated wording never habituates (the synthetic year at day 100: 72% of fragments above 5% light, against 19% under the cap of 32) and TP-T17 drew 38 re-tells and 43 repeats of a struck step in 228 calls against the plain window's 68 and 70 in 255 (wf/r5-cover 33df5cb, local amd64, shared cores; the cap of 32 drew 9 and 11)
  kill_test: tests/recall/recall_test.go TestCoverUntilConsolidated
  negative_check: seen red (2026-12-02, local amd64, wf/r5-cover 54883ee; first on c5644a1 at recall_test.go:214) — every symbol's reach stopped after its newest holder: recall_test.go:253: the version told 499 turns back kept its light 0.1111 under a line retracing it: the cover fell short of a sleep pass's span (500 turns); the window fifty times narrower (SleepTurns/50, 10 turns) and one turn narrower (SleepTurns − 1): the same line
  status: killed
- D29: past a sleep pass's span a label reaches nothing: each label reaches only its holders inside the span, not its newest holder however old, so a restatement linked to an older line by its labels alone (each word's newest holder a line since) neither covers it nor takes it as parent, and the budget controller misses the re-tell
  kill_test: tests/recall/recall_test.go TestCoverUntilConsolidated
  negative_check: seen red (2026-12-02, local amd64, wf/r5-cover 56eab2b, `(n > 0 && !label) || (label && c.turn <= since)` in Cover's reach) — recall_test.go:235: restated 502 turns later, linked only by its labels, the gate line kept its light 0.8455 (was 0.8455) and the restatement's parent is turn 503, not it (turn 3)
  status: killed
- D30: a word or mark reaches nothing, not even its newest earlier holder, so past a sleep pass's span a one-word line repeated whole gets no parent; with D29 as well nothing past the span is reached at all
  kill_test: tests/recall/recall_test.go TestCoverUntilConsolidated
  negative_check: seen red (2026-12-02, local amd64, wf/r5-cover 56eab2b, `!label || (n > 0 && c.turn <= since)`) — recall_test.go:231: a one-word line told again 502 turns later has parent turn 0, not its first telling (turn 2): its word reached nothing past the span; with D29 too (`!label || c.turn <= since`): recall_test.go:224: the version told 501 turns back, past a sleep pass's span, kept its light 0.7725 under the next version, which lies directly over it
  status: killed
- D31: an earlier turn that no longer rebuilds stops the lay: Index returns at the first first-sighting turn whose holders fail, or the turn's covers are skipped whenever Index errs, so the turn's other first sightings hold nothing, its covers and parent are lost and the budget controller misses its re-tells
  kill_test: tests/recall/recall_test.go TestLayPastAFailedRebuild
  negative_check: seen red (2026-12-02, local amd64, wf/r5-cover 56eab2b) — Index returning at the first holders error: recall_test.go:311: past turn 1 failing to rebuild, the gravel line kept its light 1.0000 (was 1.0000) and the new line's parent is turn 0, not it (turn 2); Lay returning before Cover when Index errs: the same line
  status: killed
- D32: the lamp, what followed and the signature check reach each cue word's newest 64 holders however old (the Reach before G183 closed): a young store fills 64 only for common words and an old one for every word, so their work grows with history until the cap (memory run 46861627136: assemble's median on the million-turn store about twice the thousand-turn store's on both arches; on a 200,000-turn store what followed took 12.1 ms a task against 3.6 and the lamp 5.3 against 2.3, reaching 221 lines against 96), and on a store of any age the cap reaches past a sleep pass's span
  kill_test: tests/recall/recall_test.go TestLampUntilConsolidated, TestFollowedUntilConsolidated
  negative_check: seen red (2026-12-02, local amd64, wf/r6-lamp c86add8, reach stopping at its 64th holder) — recall_test.go:375: ferry lit the line laid 499 turns back: true, and the one laid 500 turns back, beneath newer ones: true: the lamp's reach is not a sleep pass's span (500 turns); recall_test.go:378: past the span reservation lit its newest holder (turn 2): true, and the one before it (turn 1): true; recall_test.go:390: "shed code", no rarer than the median word, lit the line laid 10 turns back, not the newest holder of any of its words (and "the" the same); recall_test.go:451: asked again, the photos step counts in 4 exchanges, not 2; recall_test.go:454: asked again, the logs step, done only past the span, counts in 2 exchanges, not 1 (its newest asking)
  status: killed
- D33: the reach's span a turn off a sleep pass's: one turn wider (a holder laid exactly SleepTurns turns back, beneath newer ones, is reached), one turn narrower, at the narrowest a reach of one (each word's newest holder only, so the lamp lights one line per cue word and what followed counts one exchange)
  kill_test: tests/recall/recall_test.go TestLampUntilConsolidated, TestFollowedUntilConsolidated
  negative_check: seen red (2026-12-02, local amd64, wf/r6-lamp c86add8) — one turn wider (`c.turn < since`): recall_test.go:375: ferry lit the line laid 499 turns back: true, and the one laid 500 turns back, beneath newer ones: true; recall_test.go:451: the photos step counts in 3 exchanges, not 2; one turn narrower (`c.turn <= since+1`): recall_test.go:375: ferry lit the line laid 499 turns back: false; recall_test.go:451: the photos step counts in 1 exchanges, not 2; a reach of one: the same two lines and recall_test.go:386: fine, one use rarer than the median word, did not light the line laid 10 turns back
  status: killed
- D34: the median word's bound off: a word as common as the median word reaches the span (ties taken as rarer), or every word does (the median ignored), so common words' span holders are read (988 holders of "the" in the last 500 turns of the 200,000-turn year; the lamp reached 763 lines a task and what followed took 10.6 ms against 3.6 on the young store); or the bound a bit narrower, so a word just rarer than the median word reaches only its newest holder
  kill_test: tests/recall/recall_test.go TestLampUntilConsolidated
  negative_check: seen red (2026-12-02, local amd64, wf/r6-lamp c86add8) — ties taken as rarer (`>= median`): recall_test.go:390: "shed code", no rarer than the median word, lit the line laid 10 turns back, not the newest holder of any of its words; the median ignored: the same line and recall_test.go:390: "the", no rarer than the median word, lit the line laid 10 turns back; a bit narrower (`> median+1`): recall_test.go:386: fine, one use rarer than the median word, did not light the line laid 10 turns back
  status: killed
- D35: past the span a word reaches nothing (a word rarer than the median word reaches only its holders in the span, not its newest however old), or the newest holder is counted while in view, so a cue whose word's newest line the request already shows reaches nothing older: an old fact the cue pins is lost to the lamp, a step done only before the span to what followed
  kill_test: tests/recall/recall_test.go TestLampUntilConsolidated, TestFollowedUntilConsolidated
  negative_check: seen red (2026-12-02, local amd64, wf/r6-lamp c86add8) — nothing past the span: recall_test.go:378: past the span reservation lit its newest holder (turn 2): false, and the one before it (turn 1): false; recall_test.go:383: with its newest holder in view, reservation lit map[], not the holder before it (turn 1); recall_test.go:454: asked again, the logs step, done only past the span, counts in 0 exchanges, not 1 (its newest asking); the newest counted in view: recall_test.go:383: the same line
  status: killed

## clauses
- [BINDING] origin: derived — ink is never a sum over every use: age^−d is a sum of exponentials on one fixed grid of decay rates (½ apart in ln rate, from e^−4/2^53 to e × the fastest a use's d needs; d past log2(1/deadband) + α·53 folds as that cap), each label keeping one decaying accumulator per rate, so a use and a lookup cost the same whatever the history's length or regularity; the kernel stays within half the deadband at every age to 2^53 and each coarser grid breaks that, and on every fixture the ranking equals the exact sum's except where two values lie within the deadband (ledger: L0001, L0012, and the entry this round proposes) (kill_test: tests/recall/recall_test.go TestInkKernel, TestFlatPerTurn, TestInkRankMatchesReference)
- [BINDING] origin: derived — the reads v needs for a turn's reach are bounded by what the turn reaches: the lamp's and the cover's candidates come newest-first off the store's (symbol, fragment) index, N off the count the store keeps, a word's first and last turns off the (symbol, turn) index, and a label's ink is computed once per lookup however many reached fragments hold it (kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn)
- [BINDING] origin: derived — a line takes covers from every later sheet within a sleep pass's span of turns and after it only from a sheet lying directly over it (TP-01 L): each label a new thread fragment holds reaches every earlier thread fragment holding it, not open, laid fewer than SleepTurns turns before (the most a line waits for a sleep pass when the agent never idles), and the newest one however old (the line a restatement lies directly over); a word or mark reaches only its newest earlier holder, since a lone shared word retraces nothing; so a version laid exactly SleepTurns turns back beneath newer ones keeps its light while one laid a turn later takes the cover, and past the span a restatement linked by a label alone, or a one-word line repeated whole, still covers the line it lies over and takes it as parent; the cover and the parent read only what the reach holds, so a store older than SleepTurns turns already fills it and the cover's work does not grow with history; a label exists only once seen twice and its first sighting holds it from the second on (n.grammar's Index adds the labels formed over the first sighting's fragments to the (symbol, fragment) index), so every label reaches the line it repeats; it respells only the first sighting's fragments whose text holds a label first seen there (ledger: L0162) (kill_test: tests/recall/recall_test.go TestCoverUntilConsolidated, TestFirstSightingHoldsItsLabel)
- [BINDING] origin: derived — the lamp, what followed and the signature check reach a cue word's earlier thread fragments newest first off the (symbol, fragment) index, among those laid before the turn they serve (the turn being assembled; for what followed, the exchange's first turn) and not in view: its newest one however old (a cue that pins a fragment outweighs any age gap, TP-01 λ) and, when the word holds more information than the store's median word (median_word, kept by the sleep pass; 0 until the first pass), every one laid fewer than SleepTurns turns before that turn, a sleep pass's span, the cover's; a word as common as the median word or more pins nothing and reaches only its newest; holders in view are stepped past, at most what the request shows; so a store older than the span already fills the reach, a thousand turns old or a million, and the three stages' work does not grow with history; one function (reach) serves all three (ledger: L0162, L0227, the entry this round proposes) (kill_test: tests/recall/recall_test.go TestLampUntilConsolidated, TestFollowedUntilConsolidated)
- [BINDING] origin: derived — a sealed turn is laid (indexed, then covered) even when an earlier turn holding one of its first sightings no longer rebuilds: Index runs every first-sighting turn's holders past one that fails and returns the turn's fragments with the errors joined, and Lay covers what Index returned and hands the errors to the loop's log, so the turn's other covers and its parent stand and the budget controller still counts its re-tells (kill_test: tests/recall/recall_test.go TestLayPastAFailedRebuild)
- [BINDING] origin: derived — the sleep pass ends with recall's part: the covering zero point is the median share a later thread fragment retraces of an earlier one over random pairs from different turns, as many as the cold start's sample count (20), drawn from a source seeded by the store's fragment count so a store resamples the same in any process; 0 until the first pass (kill_test: tests/recall/recall_test.go TestCoverZeroedAtMedian)
- [BINDING] origin: derived — τ moves only when an outcome is charged; each word is weighted by its ordinary-English information and read from the innermost symbol around it that has a record (ledger: L0013) (kill_test: tests/recall/test_repetition_never_moves_trust)
- [BINDING] origin: derived — what followed (TP-04): past exchanges before this one where the owner's words share at least FollowedShare of the information both hold (each word once, weighted by its thread information) bring back the steps called in that exchange, each tallied by the exchanges it followed in and those in which it worked, with its newest wording; an owner message shorter than the median line is read through the agent's last words, matched against the agent's past words, the steps taken from the exchange the owner's next message opened; one that matches nothing that way is read through what was last heard (the words of the newest heard row at or before now by wall time, its lines without the row's header; a cue only, nothing heard is rendered or charged), matched as the owner's words are; a tool's result reads the exchange's opening words again, less the steps it has run; a clock turn is read through its window's past runs (the step's runs the clock counts before its inbound, in the window the clock found then), each run's exchange a match; matches are in season within Season of today's date in any year; a step the season saw ranks c/(n+q) over the season's n tallies of q steps, any other the escape q/(n+q) (1 when the season matched nothing) times its share of the tallies left (PPM method C with exclusion); a draft run as drafted counts as worked; matches are reached through the cue's words as the lamp's reach reaches lines, from the exchange's first turn (kill_test: tests/assemble/followed_test.go TestWhatFollowed, tests/assemble/readthrough_test.go TestFollowedThroughHeard, TestFollowedOnClockTurn)
- [BINDING] origin: derived — beside a step what followed brings back (TP-04): when its newest call waited for the owner's reply (an ask, or a call drafted), the owner's last two replies to it across the matches (each the owner's words in the next turn an owner's message opened after the call), oldest first; when it was drafted, its step's tally from the standing table (as drafted, changed, turned down); when its wording is under the strike line, what it was redone as: the first later call of its step with other words, in its own exchange or the one the owner's next message opened (kill_test: tests/assemble/readthrough_test.go TestFollowedWaitedShowsReplies, TestFollowedDraftTally, TestFollowedRedoneAs)
- [BINDING] origin: derived — the signature check (TP-02 step 9, TP-07): each word of new writing (the owner's words that opened the exchange, the newest sealed sheet's words and calls) whose record, read as τ reads it, is under the strike line and whose information is more than the store's median word's brings back the newest call that failed with it (a call fragment the lamp's reach reaches from the turn being assembled, with a redline), struck, next to its redline (the reading it failed with, in the turn after the redline's opened turn, under its call's or its job's id), unless the redline is still open (it rides as an open loop) or the call is in the tail; the redline is found off the (call_turn, call_id) index, and a call's sheet is rebuilt only when a call of its turn failed (kill_test: tests/assemble/signature_test.go TestSignatureCheck)
- [BINDING] origin: derived — the sleep pass keeps the store's median word (setting median_word): the thread's words by use count, most used first, the first at which their uses reach half of all their uses, kept as its information in bits; counts come off the (symbol, turn) index; 0 until the first pass, as the covering zero point is (kill_test: tests/assemble/signature_test.go TestSignatureCheck)
- [BINDING] origin: derived — strikes (TP-07): a line a frozen band shows unstruck is struck once a failure charged after the band was built reaches its words and its wording's τ is under the strike line; only the calls of redlines newer than the band's newest loop id are read, so the work is bounded by the failures since the rebuild; the owner's own lines are never struck (kill_test: tests/assemble/strike_test.go TestStrikeRidesUntilRebuild)
- [ADVISORY] origin: derived — the ink grid's step is the coarsest that keeps the kernel within half the deadband (TestInkKernel); the ranking test alone stays green at twice and four times the step (Step 1, 2) and goes red at twelve times it (Step 6: labels 39 and 33 out of order by 9.2%) or four e-folds less on top (D11)
- [ADVISORY] origin: derived — TP-T16 as run (2026-12-01, amd64, four cores shared with other builds, the final code): the million-turn store (999,000 turns of the synthetic year written at the grammar and use-table level in 25–31 min, 1,000 lived through the loop; 2,000,000 fragments, 559,327 inked labels, 33.4M uses, 6.4 GB) against the thousand-turn store over 20 task events, medians 1M / 1K (1K largest): assemble 9.2 / 6.7 ms (24.5), index 8.2 / 8.8 (40.7), cover 16.9 / 10.6 (18.8), event 75.1 / 68.0 (134.6). The big store does more of the same work, not work that grows: each label the lamp or the cover reaches gives its newest 64 or 32 fragments, caps the big store fills and the young one does not (a profile of the 20 tasks: 3.5× the lamp's candidates). Across that run, the first and five demon runs, stages a demon did not touch ran at 1.4–2.0× the young median for cover and 1.4–1.7× for assemble, clearing the young store's largest by as little as 0.7%, and once (assemble, 12.3 ms past 11.8 ms, before the reach queries were fused) not at all; without its one outlier (24.5 ms) the final run's young assemble largest is 9.3 ms against the big median 9.2. With the signature check and what followed's read-throughs (wf/recall 49f829f, local amd64, shared cores, the deep past in 25m2s, 2,000,016 fragments): medians 1M / 1K (1K largest) assemble 43.1 / 28.4 ms (47.6), index 16.4 / 12.7 (60.7), cover 29.2 / 18.2 (30.9), event 224.3 / 195.8 (266.8), green with assemble 9% inside its bound; on a thousand-turn store over the same 20 tasks the signature check took 0.12 ms and what followed 1.3 ms of an opening's 27 ms, so the slower absolute times than the run above are the machine's, not the new sections
- [ADVISORY] origin: derived — TP-T17 as run (2026-12-01): the synthetic year (19,825 owner messages, 116 probes, 84 tellings; both lives at B = 32K): tracer paper 9 re-tells and 11 repeats of a struck step in 194 calls; the plain recent window 68 re-tells and 71 repeats in 254 calls; 26–33 min for both lives on one machine; the same counts to the turn on the fused reach queries (the year is deterministic); with strikes and what followed in the spotlight and a third retraced closing a failure (wf/recall2 b8dd4de, local amd64, shared cores): tracer paper 8 re-tells and 10 repeats of a struck step in 194 calls, the plain window 68 and 70 in 255, 40 min for both lives; with the signature check and what followed's read-throughs (wf/recall cd20505, the same server code as d6f4845 for this year, which lands no heard rows; local amd64, shared cores): tracer paper 7 re-tells and 10 repeats of a struck step in 194 calls, the plain window 68 and 70 in 255, 47.6 min for both lives
- [ADVISORY] origin: derived — the cover's reach as run (2026-12-02, wf/r5-cover, local amd64, four cores shared with four other builds, load 6–14, so absolute times are the machine's): the consolidation span (c5644a1): TP-T16 green, deep past in 26m17s, 2,000,016 fragments; medians 1M / 1K (1K largest) assemble 42.7 / 36.0 ms (114.6), index 17.3 / 16.3 (47.5), cover 42.0 / 37.7 (87.6), event 291.8 / 220.3 (452.1); cover's two samples share their range (1K 23.5–87.6 ms, 1M 8.9–92.4) and a rank test finds no shift (Mann–Whitney U 183.5 of 400 toward the big store, z −0.45), where the cap of 32 shifted on both arches (memory run 46741707961: U 319 and 315, z 3.2 and 3.1); TP-T17 green, tracer paper 2 re-tells and 0 repeats of a struck step in 185 calls, the plain window 68 and 70 in 255, 51 min for both lives. The reach of one (33df5cb, D27): TP-T16 cover 7.9 / 7.4 ms (44.0), z −0.32; TP-T17 38 re-tells and 43 repeats in 228 calls. The synthetic year lived by the tracer paper alone (no sleep pass, zero point 0): at day 100 the cap of 32 read 1.90M reached fragments and left 81% of fragments under 5% light, 0 re-tells; the reach of one read 67K, 28%, 4 re-tells; at day 150 the span read 7.66M (before reached lines were read once per sheet), 95%, 0 re-tells; a whole repeat leaving the copy beneath as it was, or zeroing it, drew 7 re-tells by day 150 under the span (4 and 6 under the reach of one), so the reset to full light stands; the review's TP-T16 on 5abe4a7 (amd64, load 1.5–4, deep past 25m7s, 2,000,016 fragments): green, medians 1M / 1K (1K largest) cover 32.3 / 43.6 ms (85.9), Mann–Whitney U 121.5 of 400 toward the big store (z −2.12, no shift upward), assemble 45.8 / 37.8 (64.5), index 16.5 / 23.5 (71.1), event 299.6 / 252.1 (438.6); TP-T17 on 57127e8 (first-sighting holders respelling only the fragments holding a label's text, the lay past a failed rebuild; local amd64, shared cores): the same counts to the call as on c5644a1, tracer paper 2 re-tells and 0 repeats of a struck step in 185 calls, the plain window 68 and 70 in 255, 52 min for both lives
- [ADVISORY] origin: derived — the cover's work is what its labels hold in a sleep pass's span, about 2.7 times what the cap of 32 read on the synthetic year (462 reached fragments per fragment against 172, before the per-sheet read), and the TP-T16 cover medians above are about five times the reach of one's on the same machine: flat, but the largest share of a turn's memory work after the event's own; where wording repeats inside the span the bound is wide: 600 lines all sharing "the code for shed N is fine" took 19.1 ms of cover a line against 1.9 ms under the cap of 32 on the same store, and 23.3 against 4.1 ms with 12,000 heard fragments interleaved, since heard holders are stepped past on the (symbol, fragment) index until heard lines are indexed apart (the review of 5abe4a7, amd64); a Pi's numbers come from the memory workflow's arm64 run

## open gaps
- G001 — default parameters are conventions awaiting refit
- G002 — Remembers on a real year-long thread
