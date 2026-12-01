# node: n.recall

spec: TP-01 (S, L, τ, λ), TP-07, TP-09; TP-T5, TP-T6, TP-T7, TP-T10, TP-T11, TP-T15, TP-T16, TP-T17; Plebian bindings (outside readings)

## assume
[BINDING] origin: specified
- in: n.grammar — uses with d fixed, labels per fragment, retraced shares, parent candidates
- in: n.loop — outcomes (exit codes, readings, owner messages, draft answers, redos) each naming the call it settles, and the ids in view for each action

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
  negative_check: pending
  status: live
- D8: a word's first and last turns are read by walking every use of it
  kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn
  negative_check: pending
  status: live
- D9: the lamp ranks lit lines by v alone, dropping λ, so an old line the cue pins loses to fresher lines sharing a common word
  kill_test: tests/recall/remembers_test.go TestTP17Remembers
  negative_check: pending
  status: live

## clauses
- [BINDING] origin: derived — ink is never a sum over every use: age^−d is a sum of exponentials on one fixed grid of decay rates (½ apart in ln rate, from e^−4/2^53 to e × the fastest a use's d needs; d past log2(1/deadband) + α·53 folds as that cap), each label keeping one decaying accumulator per rate, so a use and a lookup cost the same whatever the history's length or regularity; the kernel stays within half the deadband at every age to 2^53 and each coarser grid breaks that, and on every fixture the ranking equals the exact sum's except where two values lie within the deadband (ledger: L0001, L0012, and the entry this round proposes) (kill_test: tests/recall/recall_test.go TestInkKernel, TestFlatPerTurn, TestInkRankMatchesReference)
- [BINDING] origin: derived — the reads v needs for a turn's reach are bounded by what the turn reaches: the lamp's and the cover's candidates come newest-first off the store's (symbol, fragment) index, N off the count the store keeps, a word's first and last turns off the (symbol, turn) index, and a label's ink is computed once per lookup however many reached fragments hold it (kill_test: tests/recall/flat_test.go TestTP16FlatPerTurn)
- [BINDING] origin: derived — τ moves only when an outcome is charged; each word is weighted by its ordinary-English information and read from the innermost symbol around it that has a record (ledger: L0013) (kill_test: tests/recall/test_repetition_never_moves_trust)

## open gaps
- G001 — default parameters are conventions awaiting refit
- G002 — Remembers on a real year-long thread
