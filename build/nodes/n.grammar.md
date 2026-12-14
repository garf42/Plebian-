# node: n.grammar

spec: TP-02 steps 3–5, 9–10; TP-03A; TP-T1, TP-T3, TP-T10, TP-T12, TP-T14

## assume
[BINDING] origin: specified
- in: n.store — TP-03 tables writable by the server user
- in: n.loop — sheet bytes in turn order, each fragment tagged with its writer (owner, agent, tool, or a heard source with speaker/sender) and, for an owner's message, the device it came from (a phone's or the door) and whether heard or outside words opened its turn

## guarantee
[BINDING] origin: specified
- out: per sheet — its spelling in labels, loose words and changes; new symbols, pairs, uses (with d fixed at the moment of use), frames; near-match records; stand-in requests for words the thread has never used (written as plain rows for an outside writer)
- expanding any spelling yields the sheet's exact bytes, before and after any respelling
- after each sleep pass no pair of symbols appears twice and no label has fewer than two uses
- the round trip runs only on owner text typed on the phone, heard speech and texts (and the mail rows landed before, G306), each on its own edit costs fitted from that source alone; owner text that came through the door, tool output and agent words are indexed exactly as written (G300)
- a real word new to the thread is never recorded as a near-match of a familiar word; a familiar word carrying one of grammar.Endings is that word, not a new one, and is recorded as it plus the ending
- a near-match becomes its own label only when the other writer uses it word for word
- rendered text is never altered by near-matches, slot classes or stand-ins
- the grammar package imports no model client

## oracle
type: derivable
risk: semantic,reproducibility
fixtures: `tests/grammar/` (TP-03A worked examples: A = "copy the prod config", B = A + "to staging"; `confg`; 8080 → 8081; fifty vs fifteen); MR-1…MR-4

## metamorphic relations
[BINDING] origin: specified
- MR-1: index the same sheets in two separate processes ⇒ byte-identical tables
- MR-2: index sheets 1..n in one run vs 1..k, restart, k+1..n ⇒ identical grammar after a sleep pass
- MR-3: respell then expand ⇒ original bytes for every sheet
- MR-4: shift every wall-clock time by a constant ⇒ identical labels, uses and spellings

## demons
- D1: forms labels on the second sighting but never credits the first, so tracing a line forward never darkens the original
  kill_test: tests/grammar/grammar_test.go TestFirstSightingCounts
  negative_check: seen red (re-run 2026-11-27) — grammar_test.go:123: label "culvert " uses at turns [2]: the first sighting was not credited
  status: killed
- D2: the round trip "corrects" a real word into a familiar one (fifteen recorded as a use of fifty)
  kill_test: tests/grammar/grammar_test.go TestRealWordStays
  negative_check: seen red (re-run 2026-11-27) — grammar_test.go:151: card recorded as a use of "cart" (cart→card)
  status: killed
- D3: number words and digits never match, so typed "fifteen" and heard "15" are strangers
  kill_test: tests/grammar/grammar_test.go TestNumberForms
  negative_check: seen red (re-run 2026-11-27) — grammar_test.go:173: fifteen and 15 are strangers
  status: killed
- D4: stand-ins fetched by importing a model client inside the grammar package
  kill_test: tests/grammar/grammar_test.go TestNoModelImports
  negative_check: seen red (re-run 2026-11-27) — grammar_test.go:215: ../../server/grammar/numbers.go imports plebian/server/models
  status: killed

- D5: keeps each sheet's raw bytes beside its spelling and "rebuilds" from the raw copy, so the grammar is never proven to round-trip
  kill_test: tests/grammar/grammar_test.go TestRebuildFromSpellingOnly
  negative_check: seen red (re-run 2026-11-27) — grammar_test.go:74: sheet 1 keeps its raw text beside its spelling
  status: killed
- D6: a written stand-in row changes when it is written again, so a replay reads other rows than the first run did
  kill_test: tests/grammar/standin_test.go TestStandInWrittenOnce
  negative_check: seen red (2026-12-01, the write unguarded) — standin_test.go:26: the row reads [concrete] written at 2026-12-01T11:00:00Z: a written row changed
  status: killed
- D7: NewWords keeps only exact words, so a typo or a word with its ending gets a stand-in row the round trip would never read
  kill_test: tests/grammar/standin_test.go TestNewWords
  negative_check: seen red (2026-12-01, local amd64, wf/recall2; the near-match test dropped) — standin_test.go:42: new words [restarted confg and aggregate]
  status: killed
- D8: a label's second sighting forms it but the fragments of its first sighting never hold it on the (symbol, fragment) index, so the label reaches no earlier line and a line told again after each of its words was written alone gets no parent (n.recall D25); or the turn's fragments are respelled only in part; or, past an earlier first-sighting turn whose holders fail to rebuild, the rest are never respelled (Index returning at the first error, n.recall D31)
  kill_test: tests/grammar/grammar_test.go TestFirstSightingHoldsItsLabel; tests/recall/recall_test.go TestLayPastAFailedRebuild
  negative_check: seen red (2026-12-02, local amd64, wf/r5-cover) — Index's first-sighting holders skipped: grammar_test.go:150: told again, "the north gate code is 4417" forms label " gate", but the line it was first seen in (turn 1) does not hold it; the fragment filter inverted (only fragments holding none of the labels' text respelled): the same line; only the first fragment of the first sighting's turn respelled: grammar_test.go:150: told again, "bring the long ladder" forms label " the ", but the line it was first seen in (turn 1) does not hold it; Index returning at the first holders error: recall_test.go:311: past turn 1 failing to rebuild, the gravel line kept its light 1.0000 (was 1.0000) and the new line's parent is turn 0, not it (turn 2)
  status: killed
- D9: holders respells every fragment of a first sighting's turn, not only those whose text holds a label first seen there, so a fragment holding none of those labels picks up, as a side effect, labels first seen in other turns since (5abe4a7's behaviour) and a long reading is respelled whole whenever one of its lines repeats
  kill_test: tests/grammar/grammar_test.go TestFirstSightingHoldsItsLabel
  negative_check: seen red (2026-12-02, local amd64, wf/r6-lamp, holders' fragment filter short-circuited to true) — grammar_test.go:199: labels ["north " "gate "] first seen in turn 1 formed; "bring the long ladder", in the same turn but holding none of their text, gained ["long ladder"] (formed since over its words: ["long ladder"])
  status: killed
- D10: owner text that came through the door runs the round trip, or is fitted into the phone's typing costs, so Claude's spelling moves the owner's own (G300)
  kill_test: tests/grammar/device_test.go TestDoorTextSkipsTheRoundTrip
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 8a99215, typed := true, so door text runs the round trip) — device_test.go:46 (as merged): the door's words ran the round trip: 1 near-matches of confg
  status: killed

## clauses
- [BINDING] origin: derived — a number written in words and the same number in digits are one symbol for matching; what is rendered stays as written (ledger: L0002) (kill_test: tests/grammar/grammar_test.go TestNumberForms)

- [BINDING] origin: derived — a word the ordinary-English list holds is never recorded as a near-match of a different word (a known word plus one of grammar.Endings is the same word, and is recorded so); for any other word, label + change wins only when it is shorter in bits than the word fresh (ledger: L0011) (kill_test: tests/grammar/grammar_test.go TestRealWordStays)
- [BINDING] origin: derived — a label's first sighting holds it from the second sighting on: Index adds, to each fragment of the first sighting's turn whose text holds a label first seen there, the labels and words its text spells into now, on the (symbol, fragment) index n.recall's cover reaches through; a first-sighting turn that no longer rebuilds does not stop the others or this turn's fragments, which come back with the errors joined (ledger: L0162) (kill_test: tests/grammar/grammar_test.go TestFirstSightingHoldsItsLabel; tests/recall/recall_test.go TestLayPastAFailedRebuild)
- [BINDING] origin: derived — Index respells only the fragments of a first sighting's turn whose text holds a label first seen there (a fragment without a label's text cannot hold it): each such fragment holds the labels first seen there, and a fragment of that turn holding none of their text gains nothing, not even a label formed elsewhere since over its own words (G187) (kill_test: tests/grammar/grammar_test.go TestFirstSightingHoldsItsLabel)
- [ADVISORY] origin: derived — the cost the filter keeps: 40 turns restating lines of one 2,000-line reading, Index median 6.8 ms, largest 60.7, against 510 and 670 ms respelling every fragment (wf/r5-cover, local amd64); TP-T17 drew the same counts to the call
- [BINDING] origin: derived — a stand-in row is requested (empty proposals, no time) for each word the round trip leaves new to the thread (NewWords: the same match the round trip makes, nothing recorded) and for each word of an open loop; it is written once, as a JSON list with the writer's time, and never changes; the grammar reads rows and calls no model (kill_test: tests/grammar/standin_test.go TestStandInWrittenOnce, TestNewWords)
- [BINDING] origin: derived — an owner's message from the door is indexed as written: no round trip, no near-match record, no sample in the typing-cost fit; a phone's message runs the round trip as before (G300) (D10) (kill_test: tests/grammar/device_test.go TestDoorTextSkipsTheRoundTrip)

## open gaps
- G001 — default parameters are conventions awaiting refit
- G300 — phone-only fits
