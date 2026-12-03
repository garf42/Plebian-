# node: n.underlay

spec: TP-01 (underlay lamp), TP-02 step 8 (lookup), TP-03 (`heard`), TP-07 (heard wake, kept orders, calendar entries), TP-08; Plebian bindings (taps, sources, questions code raises); TP-T5, TP-T7; PL-02 steps 5–7

## assume
[BINDING] origin: specified
- in: n.grammar — the round trip per source, on each source's own edit costs
- in: n.audio — stretches: lines per speaker (named or an unknown-voice id), wall times, a pointer to the audio original; newer readings of the same audio; taps (wall time, made on the Omi or in the app, the owner's note); questions it raises (an unnamed voice heard twice, the Omi gone silent)
- in: n.feeds — messages and calendar entries as received, with sender, wall time and a pointer to the original; questions from its silence watch
- in: n.store — heard rows and heard_symbols: a heard line's words indexed apart from the thread's fragment_symbols, each index refusing the other's lines (migration 12); loops open and closed; the decoy record (migration 14: each landing's best decoy score and when it landed, indexed by score)

## guarantee
[BINDING] origin: specified
- out: heard rows (one per stretch, message or entry; exact; hashed; pointing to the original); landings (one heard row each) naming the loops and kept orders each lit; lookup results as row ids; tap pointer rows; per-source counts, medians and frequencies
- a landing opens at most one turn however much it holds, and none when it lights nothing
- a landing is one heard row (Land takes one row id; n.audio's stretch, n.feeds' message, entry and entry come due each land as a row of their own, through server/audio/audio.go and server/feeds/land.go, wired in server/cmd/plebian/main.go), and a row lands once: landed again, its lines already paged (one look-up on fragments(heard)), it pages, uses, records and opens nothing; a row whose lines hold no words is paged, scores nothing and records no decoy
- a heard line lights a loop only as one of three lines of a landing (WakeLines), each lit by the loop's words past the underlay lamp's line (TP-01: 14 bits with one word past 10), together past the decoy line of TP-07 (where closed loops light about once in WakeDecoyEvery, read off the landings' own decoy record; the lamp's line on three lines until that record holds ColdStart landings over a WakeDecoyEvery); background talk sharing common words lights nothing
- nothing heard settles a line, closes a loop, gives an order or counts as a re-tell
- lookup returns ids; the rows it found are quoted for that request only and never copied into the stack; given a message's row id, lookup puts that message's attachments, as files, in the tools' outside folder, and its reading lists what it put there; the body stays a heard row and is never put out
- a row that arrives late or out of order lands at its wall time; a later transcript of the same audio, or an edit to a message or entry, covers the earlier row
- a calendar entry lands when written and again as it comes due, early by the owner's usual time to answer the agent
- a tap keeps how it was made and resolves to the stretch around its time once that stretch lands
- questions raised upstream go to the loop as inbounds of their own, never inside a landing, so each wakes the agent once and lights nothing

## oracle
type: relational
risk: semantic
fixtures: `tests/underlay/` scripted moments (two spoken answers, an overheard go-ahead, someone else addressing the agent, near misses, background talk, a misheard number against a typed one, an oblique answer); MR-1…MR-3 (MR-1 and MR-2 in split_test.go); a row landed twice (split_test.go TestRowLandsOnce)

## metamorphic relations
[BINDING] origin: specified
- MR-1: permute the arrival order of a day's landings ⇒ identical heard rows (bytes, wall times), pages (each row's lines: offsets, words, writer) and uses of each word once the day has landed; each landing is scored on the heard body the landings before it in arrival left (their uses, and the rules the grammar induced from them in that order), so the loops a landing lights stay the same only where its lit lines clear the lamp's and the wake's lines by more than that body moves them (kill_test: tests/underlay/split_test.go TestPermuteDay: rows, pages, uses, and each landing's turns and lit loops; each of its landings is one row, so a split's rows are MR-2's test)
- MR-2: cut one stretch into two rows at a line boundary, landed one after the other (the split that happens: a landing is one row) ⇒ the same lines (text, words, writer) and uses of each word once both have landed, the rows' bytes and line offsets apart; at most one turn each; the first row, scored on the body and the decoy line the one row was scored on, lights exactly the loops of which it holds WakeLines or more of the one row's lit lines carrying the line, each line scored to the bit as the one row scored it, where no word's 256 newest heard lines (the window each word is read in) are crowded by the one row's later lines (past a crowded window the first row can light a loop the one row did not); a loop whose lit lines the cut parts lights in the first row only if it holds WakeLines of them; the second row is scored on the body with the first's uses and against a decoy record holding the first's score where the first scored open loops while a closed loop existed, so it lights a loop only on WakeLines of its own lines holding the loop's words or stand-ins (a loop scoring 0 lights nothing whatever the line, D20), and otherwise as that body sets; the decoy record gains a score per row that scored open loops while a closed loop existed. Cut inside a line instead, the line's halves are two lines, one ending the first row and one opening the second, each paged and scored on its own words (a label spanning the cut is in neither): a loop the cut line was lit for gains a lit line from it only where a half alone carries the lamp's line. No landing holds two rows, so none is related here (kill_test: tests/underlay/split_test.go TestSplitLanding; the line at 0, tests/underlay/decoy_test.go TestDecoyLineFromClosedLoops)
- MR-3: add background talk with none of a loop's rare words ⇒ no new turn

## demons
- D1: every landing opens a turn whether or not it lit anything (model cost grows with everything heard)
  kill_test: tests/underlay/underlay_test.go TestLandingOpensOnlyWhenLit
  negative_check: seen red (re-run 2026-11-27) — underlay_test.go:108: background talk opened 300 turns: [rows: 1
  status: killed
- D2: lookup returns row text into the sheet, so heard words enter the stack
  kill_test: tests/underlay/underlay_test.go TestLookupReturnsIds
  negative_check: seen red (re-run 2026-11-27) — underlay_test.go:157: lookup's reading copies heard text: "rows: 1\n1\n<heard id=\"1\" source=\"talk\">..."
  status: killed
- D3: a heard answer closes the question it answers
  kill_test: tests/underlay/underlay_test.go TestHeardClosesNothing
  negative_check: seen red (re-run 2026-11-27) — underlay_test.go:130: a heard answer closed the question (0 open)
  status: killed
- D4: lookup puts an attachment where a call that didn't ask for the outside folder can read it
  kill_test: tests/underlay/putout_test.go TestAttachmentsLandOutsideOnly
  negative_check: seen red (re-run 2026-11-27) — putout_test.go:65: an attachment landed outside the outside folder: /tmp/TestAttachmentsLandOutsideOnly3630181143/002/workspace/1/invoice.pdf
  status: killed
- D5: lookup puts out the whole message, so a `read` copies its heard body into the stack
  kill_test: tests/underlay/putout_test.go TestAttachmentsLandOutsideOnly
  negative_check: seen red (re-run 2026-11-27) — putout_test.go:54: put out [outside/1/invoice.pdf outside/1/message.txt]
  status: killed
- D6: stand-ins reach the inbound's heard lamp (Lit) as well as the heard wake, so a heard line lights on a word the owner never said
  kill_test: tests/underlay/standin_test.go TestStandInsStayOffTheHeardLamp
  negative_check: seen red (2026-12-01, Lit passing stand-ins) — standin_test.go:53: a stand-in reached the heard lamp
  status: killed
- D7: one lit line of a landing wakes a loop (the wake's three lines dropped)
  kill_test: tests/underlay/standin_test.go TestStandInsReachTheWake
  negative_check: seen red (2026-12-02, local amd64 go test on wf/r7-contracts 6c443b1, Land waking on any one lit line) — standin_test.go:29: stand-in row written false: the landing opened 1 turns, want 0; with the wake line alone dropped (wakeLine 0) every underlay test stays green: each lit line already carries the lamp's LampBits, so three lit lines always reach LampBits × WakeLines and the line adds nothing to the three lines; again with the decoy line built (2026-12-03, local amd64 go test on wf/r7c-contracts, a loop's score counting one lit line) — standin_test.go:50: a landing lighting the order on 2 lines opened 1 turns, want 0; and the two-line mutant (WakeLines-1 lines score) — standin_test.go:50: a landing lighting the order on 2 lines opened 1 turns, want 0
  status: killed
- D8: the wake's line never rises above the lamp's, whatever the closed loops score
  kill_test: tests/underlay/decoy_test.go TestDecoyLineFromClosedLoops
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7c-contracts, wakeLine returning the lamp's line) — the decoy line never rose: a landing scoring 99.2, under the second best decoy of eight days (198.3), opened 1 turns (recorded there at decoy_test.go:62; the line was :94); re-run on wf/r7d-contracts with the test's new cases — decoy_test.go:121: the same message
  status: killed
- D9: the line is the best decoy score ever recorded, so one decoy that scored high shuts the wake
  kill_test: tests/underlay/decoy_test.go TestDecoyLineFromClosedLoops
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7c-contracts, the k-th score read at rank 1) — the decoy line shut the wake: with the second best decoy of eight days at 42, a landing scoring 99.2 on three lines opened 0 turns, want 1 (recorded there at decoy_test.go:67; the line was :99); re-run on wf/r7d-contracts — decoy_test.go:126: the same message
  status: killed
- D10: a landing records its decoys unscored, so the record holds nothing the line can rise on
  kill_test: tests/underlay/decoy_test.go TestDecoyLineFromClosedLoops
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7c-contracts, each decoy's score 0) — the landing recorded 1 decoy scores, the last 0.0: a closed loop worded as the lit open loop scores as it does (past 42) (recorded there at decoy_test.go:58; the line was :90); re-run on wf/r7d-contracts — decoy_test.go:114: the same message
  status: killed

- D11: the wake's line reads the decoy record's two ends in one statement (MIN and MAX together), which SQLite answers by walking every row, so each landing walks every landing ever recorded
  kill_test: tests/underlay/decoy_test.go TestDecoyLineFlat
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7c-contracts, its first form) — decoy_test.go:39: a landing's decoy line read 5280.0 pages at 1000000, past 1258.0 (629.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D12: the decoy line is read off a record of fewer than ColdStart landings, the cold start's gate dropped
  kill_test: tests/underlay/decoy_test.go TestDecoyLineFromClosedLoops
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7d-contracts, the verifier's m2e: `if first == 0 {`) — decoy_test.go:131: a record of 19 landings over eight days, short of the cold start's 20, set the line: the landing opened 0 turns, want 1
  status: killed
- D13: a landing records its decoy score at the time it is scored, not when its rows landed, so a late or out-of-order landing stretches or shrinks the record's span
  kill_test: tests/underlay/decoy_test.go TestDecoyLineFromClosedLoops
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7d-contracts, the verifier's m2d: the record's at the wall clock's now) — decoy_test.go:117: the landing recorded its decoy score at 2026-12-03T02:49:32.753227523Z; its row landed at 2026-11-27T14:01:00Z
  status: killed
- D14: the decoys are the oldest closed loops, not the newest
  kill_test: tests/underlay/decoy_test.go TestDecoyLineFromClosedLoops
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7d-contracts, the verifier's m2g: `ORDER BY id ASC LIMIT ?`) — decoy_test.go:136: with one loop open, the landing scored a closed loop older than the newest: it recorded 99.2, want 0 (the newest, "invoice the gravel yard for the Wednesday load", lights nothing)
  status: killed
- D15: a landing scores one closed loop however many open loops it scored
  kill_test: tests/underlay/decoy_test.go TestDecoyLineFromClosedLoops
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r7d-contracts, the verifier's `LIMIT ?` given 1) — decoy_test.go:140: with two loops open, the landing recorded 0.0, want 99.2: as many of the newest closed loops as open loops, the older worded as the lit loop
  status: killed
- D16: a landing opens a turn for each loop it lit, so the whole and each part of a split open as many turns as loops
  kill_test: tests/underlay/split_test.go TestSplitLanding, TestPermuteDay
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r8-underlay, Land calling Open once per lit loop) — split_test.go:122: the whole landing opened ["rows: 301 302\nlit: order 1" "rows: 301 302\nlit: order 2" "rows: 301 302\nlit: order 3"], want one turn lighting A, B and C; again on wf/r8-underlay-fix (the verifier's MB2: the first lit loop's turn and one more per other lit loop) — split_test.go:122: the whole landing opened ["rows:\nlit: order 2" "rows:\nlit: order 3" "rows: 301 302\nlit: order 1"], want one turn lighting A, B and C; split_test.go:186: the day's landings opened [["lit: order 2" "lit: order 1"] [] [] []] in order, [["lit: order 2" "lit: order 1"] [] [] []] reversed; want [["lit: order 1, order 2"] [] [] []] in both: one turn for A and B by the first, none by the others (C's lit lines parted two and one, the second and the fourth); again on wf/r8b-underlay (a landing one row, TestSplitLanding's stretch as one row) — split_test.go:163: the stretch as one row opened ["rows: 301\nlit: order 1" "rows: 301\nlit: order 2" "rows: 301\nlit: order 3"], want one turn lighting A, B and C; split_test.go:238: the day's landings opened [["lit: order 1" "lit: order 2"] [] [] []] in order, [["lit: order 1" "lit: order 2"] [] [] []] reversed; want [["lit: order 1, order 2"] [] [] []] in both: one turn for A and B by the first, none by the others (C's lit lines parted two and one, the second and the fourth)
  status: killed
- D17: a landing records its uses before it is scored, so its own words count toward their own chance and a part is not scored on the body the whole was
  kill_test: tests/underlay/split_test.go TestSplitLanding, TestPermuteDay
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r8-underlay-fix, the deferred uses moved ahead of the scoring) — split_test.go:122: the whole landing opened [], want one turn lighting A, B and C; split_test.go:186: the day's landings opened [[] [] [] []] in order, [[] [] [] []] reversed; want [["lit: order 1, order 2"] [] [] []] in both: one turn for A and B by the first, none by the others (C's lit lines parted two and one, the second and the fourth); again on wf/r8b-underlay — split_test.go:163: the stretch as one row opened [], want one turn lighting A, B and C; split_test.go:238: the day's landings opened [[] [] [] []] in order, [[] [] [] []] reversed; want [["lit: order 1, order 2"] [] [] []] in both: one turn for A and B by the first, none by the others (C's lit lines parted two and one, the second and the fourth)
  status: killed
- D18: a row's line fragments are numbered on from the lines paged before it (across a landing's rows, while a landing held several), so a row's pages depend on what landed before it
  kill_test: tests/underlay/split_test.go TestPermuteDay
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r8-underlay-fix, each row's parts shifted by the lines of the rows before it in the landing) — split_test.go:142: the split left other heard rows, pages or uses: [summary of the dump that follows: the whole's 10:01 row paged as parts 5 to 8, the split's as 0 to 3, offsets and words equal]; since wf/r8b-underlay a landing is one row (Land takes one row id), so the demon is a row's parts numbered on from the lines paged before it: on b8e0289's Land (2026-12-03, local amd64 go test -overlay on wf/r8h-audit, part = the heard lines already paged + i) — split_test.go:234 (TestPermuteDay): the day landed in another order left other heard rows, pages or uses; TestSplitLanding passes it (its lines print no part number)
  status: killed
- D19: a row landing after a row of a later wall time is taken as already landed and its lines are never paged
  kill_test: tests/underlay/split_test.go TestPermuteDay
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r8-underlay-fix, Land skipping a row older than the newest paged row) — split_test.go:182: the day landed in another order left other heard rows, pages or uses: [summary of the dump that follows: the 08:00 row's pages, parts 0 to 6, in order only, and its words' uses unrecorded reversed]; again on b8e0289's Land (2026-12-03, local amd64 go test -overlay on wf/r8h-audit, Land returning for a row whose wall time is older than a paged row's) — split_test.go:234: the day landed in another order left other heard rows, pages or uses
  status: killed
- D20: a loop scoring 0 (fewer than WakeLines lit lines) lights when the decoy line is 0, as it is once most decoys of the record light nothing, so every open loop lights on any landing
  kill_test: tests/underlay/decoy_test.go TestDecoyLineFromClosedLoops
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r8-underlay-fix, Land lighting on `score(l) >= line` alone, as 6b0a7e0 did) — decoy_test.go:139: with every decoy of eight days at 0, a landing ["the game was good" "okay great" "coffee later" "yeah"] opened 1 turns, want 0: fewer than 3 lit lines wake nothing whatever the line; again with tests/demons/n.underlay-D20.patch installed (2026-12-03, local amd64, the row demons.yml runs) at decoy_test.go:144, the same words, and on the runner (demons run 47067048566 on 4820be5), the same line
  status: killed
- D21: a loop's lit lines are counted across landings (every heard line, or each loop's lit lines carried from landing to landing), so lines parted between landings wake it
  kill_test: tests/underlay/split_test.go TestSplitLanding, TestPermuteDay
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r8-underlay-fix, the verifier's MA: a loop scored on every heard line, not the landing's) — split_test.go:136: the split landing's parts opened ["rows: 301\nlit: order 1" "rows: 302\nlit: order 2, order 3"], want one turn each: A, then B; C, its lit lines parted two and one, in neither; split_test.go:186: the day's landings opened [["lit: order 1, order 2"] [] [] ["lit: order 3"]] in order, [["lit: order 1, order 2"] ["lit: order 3"] [] []] reversed; want [["lit: order 1, order 2"] [] [] []] in both: one turn for A and B by the first, none by the others (C's lit lines parted two and one, the second and the fourth); and the verifier's MA2 (each loop's lit lines carried across Land calls) red at both, TestPermuteDay's line being split_test.go:183 before its message was reworded; again on wf/r8b-underlay, the stretch cut between lines into two rows — split_test.go:177: the stretch cut between lines into two rows opened ["rows: 301\nlit: order 1" "rows: 302\nlit: order 2, order 3"], want one turn each: A, then B; C, its lit lines parted two and one, in neither; split_test.go:238: the day's landings opened [["lit: order 1, order 2"] [] [] ["lit: order 3"]] in order, [["lit: order 1, order 2"] ["lit: order 3"] [] []] reversed; want [["lit: order 1, order 2"] [] [] []] in both: one turn for A and B by the first, none by the others (C's lit lines parted two and one, the second and the fourth)
  status: killed
- D22: the decoy line is read off a record held over less than one WakeDecoyEvery (k taken as 1), so the cold start's 20 landings in a day set the line off their best decoy
  kill_test: tests/underlay/decoy_test.go TestDecoyLineFromClosedLoops
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r8b-underlay, the skeptic's W4: `if k < 1 { k = 1 }`) — decoy_test.go:156: a record of the cold start's 20 landings over 95h59m59s, short of 96h0m0s, set the line: the landing opened 0 turns, want 1
  status: killed
- D23: a row landed again is paged, used and scored again, so a retried or replayed landing doubles its lines, its words' uses and its decoy score
  kill_test: tests/underlay/split_test.go TestRowLandsOnce
  negative_check: seen red (2026-12-03, local amd64 go test on wf/r8b-underlay, Land without its paged look-up) — split_test.go:265: the row landed twice left more than once: once heard lines 1204, decoy records 1, heard uses 15003, turns ["rows: 301\nlit: order 1"]; twice heard lines 1208, decoy records 2, heard uses 15038, turns ["rows: 301\nlit: order 1"]
  status: killed
- D24: lookup's from and to are the model's strings compared with kept times as text; kept times drop trailing zeros and end in 'Z', so from a whole second ("…T10:00:00Z") misses a row made in that second ("…T10:00:00.038Z", A09's stretch at the 4 am cut), to that second takes it in, a bound in another zone is read as its digits, and a bound that is not a time filters by its letters
  kill_test: tests/underlay/underlay_test.go TestLookupBoundsAtTheirSecond; tests/underlay/span_test.go TestLookupEveryWidth
  negative_check: seen red (2026-12-03, go test ./tests/underlay locally on a38ba29's comparisons, Find's bounds `at >= ?` and `at < ?` written as RFC3339Nano) — underlay_test.go:219: a row at 2026-12-03T10:00:00.038Z: lookup from 2026-12-03T10:00:00Z found [], want [1]; to 2026-12-03T10:00:00Z found [1], want none; Sortable without UTC() — underlay_test.go:230: lookup from 11:00 at +01:00 (10:00Z) read "rows: 0\n", want row 1; …; an unparseable bound taken as none — underlay_test.go:230: lookup from 11:00 at +01:00 (10:00Z) read "rows: 1\n1\n", want row 1; to "Wednesday" exited 0 ("rows: 1\n1\n"), want 2; the comparison moved to underlay.Within (server/underlay/lookup.go), seen red again there (2026-12-03, local amd64 go test -overlay on wf/r8k-times): Within comparing the column as text with RFC3339Nano bounds (`at >= ?`, `at < ?`) — underlay_test.go:219: a row at 2026-12-03T10:00:00.038Z: lookup from 2026-12-03T10:00:00Z found [], want [1]; to 2026-12-03T10:00:00Z found [1], want none; span_test.go:53: 21294 of the lookups' rows found wrong, the first: [from 2026-12-03T10:00:30Z to 2026-12-03T10:00:30.4Z: row at 2026-12-03T10:00:30Z found=false …]; its bounds written without UTC() — underlay_test.go:230: lookup from 11:00 at +01:00 (10:00Z) read "rows: 0\n", want row 1; Within's range alone, without its rtrim(at,'Z') cut inside the edge seconds — underlay_test.go:219: … lookup from 2026-12-03T10:00:00Z found [1], want [1]; to 2026-12-03T10:00:00Z found [1], want none; span_test.go:53: 41440 of the lookups' rows found wrong, the first: [from 2026-12-03T10:00:30Z to 2026-12-03T10:00:30Z: row at 2026-12-03T10:00:30.44444Z found=true …]; its upper end at to's second written with Z, untruncated — span_test.go:53: 5517 of the lookups' rows found wrong, the first: [from 2026-12-03T10:00:30Z to 2026-12-03T10:00:30.4Z: row at 2026-12-03T10:00:30Z found=false …]
  status: killed
- D25: a bounded lookup compares every heard row's time: its bounds compared with the column wrapped (rtrim(at,'Z') alone, exact but no range heard_at serves, as at e89c7f0), its range open above (to's `at <= ?` dropped, the rtrim filter alone), or, given a source, its rows taken off heard_source_tick, it walks all of heard's rows after from, or all of the source's, however narrow its bounds
  kill_test: tests/underlay/span_test.go TestBoundedLookupFlat
  negative_check: seen red (2026-12-03, local amd64 go test -overlay on wf/r8k-times, underlay.Within writing `rtrim(at,'Z') >= ?` and `rtrim(at,'Z') < ?` alone) — span_test.go:82: a bounded lookup read 10996.0 pages at 1000000, past 34.0 (17.0 at 1000, times ln 1000000 / ln 1000); the test's filler put on both sides of the bounds and a lookup given source "talk" added, seen red again (2026-12-03, local amd64 go test -overlay on wf/r8k-times): rtrim alone — span_test.go:87: a bounded lookup of source "" read 10935.0 pages at 1000000, past 34.0 (17.0 at 1000, times ln 1000000 / ln 1000); to's `at <= ?` dropped — span_test.go:87: a bounded lookup of source "" read 5505.0 pages at 1000000, past 24.0 (12.0 at 1000, times ln 1000000 / ln 1000); Find without INDEXED BY heard_at — span_test.go:87: a bounded lookup of source "talk" read 16928.0 pages at 1000000, past 48.0 (24.0 at 1000, times ln 1000000 / ln 1000); the test's filler given newer readings, seen red again (2026-12-03, local amd64 go test -overlay on wf/r9-lookup): Find without INDEXED BY heard_at — span_test.go:109: a lookup of source "talk" (bounded true) read 17451.0 pages at 1000000, past 56.0 (28.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D26: Find leaves out the rows a newer reading covers by an uncorrelated `id NOT IN (SELECT covers FROM heard WHERE covers IS NOT NULL)`, which reads every newer reading on every call, so a lookup's pages grow with the count of newer readings (naming a voice and a feed's edits make them)
  kill_test: tests/underlay/span_test.go TestBoundedLookupFlat
  negative_check: seen red (2026-12-03, local amd64 go test -overlay on wf/r9-lookup, Find's filter written `id NOT IN (SELECT covers FROM heard WHERE covers IS NOT NULL)`) — span_test.go:109: a lookup of source "" (bounded true) read 1684.0 pages at 1000000, past 24.0 (12.0 at 1000, times ln 1000000 / ln 1000); span_test.go:109: a lookup of source "talk" (bounded true) read 1683.0 pages at 1000000, past 22.0 (11.0 at 1000, times ln 1000000 / ln 1000); span_test.go:109: a lookup of source "mail" (bounded false) read 1682.0 pages at 1000000, past 22.0 (11.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D27: an unbounded lookup of a source takes its rows off heard_at (INDEXED BY heard_at whatever the bounds), so it walks every source's rows to find one source's
  kill_test: tests/underlay/span_test.go TestBoundedLookupFlat
  negative_check: seen red (2026-12-03, local amd64 go test -overlay on wf/r9-lookup, Find's unbounded INDEXED BY heard_source_tick written INDEXED BY heard_at) — span_test.go:109: a lookup of source "mail" (bounded false) read 2010938.0 pages at 1000000, past 2040.0 (1020.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D28: lookup returns a row a newer reading covers beside its newer reading (the covers filter dropped)
  kill_test: tests/underlay/lookup_test.go TestLookupFilters; tests/underlay/span_test.go TestBoundedLookupFlat
  negative_check: seen red (2026-12-03, local amd64 go test -overlay on wf/r9-lookup, Find's covers filter written `WHERE 1`) — lookup_test.go:101: 32 of 490 lookups found wrong, the first: [words "" who "" source "" from 00:00:00: found [1 2 3 4 5 6], want [1 3 4 5 6] …]; span_test.go:104: at 1000 rows a lookup of source "" (bounded true) of rows at 2026-12-02T09:00:02.5Z found [1001 1002 1003] (<nil>), want [1002 1003]
  status: killed
- D29: a lookup of a source returns other sources' rows (the source filter dropped)
  kill_test: tests/underlay/lookup_test.go TestLookupFilters; tests/underlay/span_test.go TestBoundedLookupFlat
  negative_check: seen red (2026-12-03, local amd64 go test -overlay on wf/r9-lookup, Find's `AND source=?` dropped) — lookup_test.go:101: 144 of 490 lookups found wrong, the first: [words "" who "" source "talk" from 00:00:00: found [1 3 4 5 6], want [1 3] …]; span_test.go:104: at 1000 rows a lookup of source "talk" (bounded true) of rows at 2026-12-02T09:00:02.5Z found [1002 1003] (<nil>), want [1002]
  status: killed
- D30: a lookup's who matches only in the case the speaker was written in, or, once the speaker spoke in a row, counts the words of every line of it, or is not matched at all
  kill_test: tests/underlay/lookup_test.go TestLookupFilters; tests/underlay/underlay_test.go TestLookupAcrossLines
  negative_check: seen red (2026-12-03, local amd64 go test -overlay on wf/r9-lookup): who compared `l.Speaker != who` — lookup_test.go:101: 68 of 490 lookups found wrong, the first: [words "" who "ana" source "" from 00:00:00: found [], want [1 3 4 5 6] …]; every line counted once the speaker spoke — lookup_test.go:101: 44 of 490 lookups found wrong, the first: [words "gravel" who "ana" source "" from 00:00:00: found [1 3 4 5 6], want [3 4 6] …], underlay_test.go:200: lookup by one speaker matched words only the other said: [1]; who not matched — lookup_test.go:101: 181 of 490 lookups found wrong, the first: [words "" who "Voice 1" source "" from 00:00:00: found [1 3 4 5 6], want [1] …], underlay_test.go:200: lookup by one speaker matched words only the other said: [1]
  status: killed
- D31: a lookup's words match only in the case the row was written in, or any one of them is enough, or all of them must fall in one line
  kill_test: tests/underlay/lookup_test.go TestLookupFilters; tests/underlay/underlay_test.go TestLookupAcrossLines
  negative_check: seen red (2026-12-03, local amd64 go test -overlay on wf/r9-lookup): the row's text not lowered — lookup_test.go:101: 50 of 490 lookups found wrong, the first: [words "gravel" who "" source "" from 00:00:00: found [3 5 6], want [1 3 4 5 6] …]; any word enough — lookup_test.go:101: 63 of 490 lookups found wrong, the first: [words "GRAVEL wednesday" who "" source "" from 00:00:00: found [1 3 4 5 6], want [1 5] …], underlay_test.go:200: lookup by one speaker matched words only the other said: [1]; all words in one line — lookup_test.go:101: 8 of 490 lookups found wrong, the first: [words "GRAVEL wednesday" who "" source "" from 00:00:00: found [5], want [1 5] …], underlay_test.go:197: lookup for words split across a stretch's lines found [] (<nil>)
  status: killed
## clauses
- [BINDING] origin: specified — TP-07 heard wake: a landing lights an open loop or kept order when three of its lines (WakeLines) are each lit by the loop's words past the lamp's line (LampBits with one word past LampWordBits, stand-ins at half weight); WakeLines-1 lit lines wake nothing whatever they carry, at any decoy line, 0 included (kill_test: tests/underlay/standin_test.go TestStandInsReachTheWake; tests/underlay/decoy_test.go TestDecoyLineFromClosedLoops)
- [BINDING] origin: specified — TP-07 decoy line (target–decoy, Elias & Gygi 2007): each landing that scores open loops scores as many of the newest closed loops the same way (a loop's score: what its lit lines carry when they are WakeLines or more, else 0) and records the best with the time the landing's rows landed; the line is the k-th best recorded score, k the record's span over WakeDecoyEvery, so about one decoy lights per WakeDecoyEvery; until the record holds ColdStart landings and k ≥ 1 the lamp's line on WakeLines lines (LampBits × WakeLines) stands in; a loop scoring 0 lights nothing whatever the line, and a scoring loop's WakeLines lines each carry LampBits, so a decoy line below the lamp's on WakeLines lines (0 once most decoys light nothing) wakes on WakeLines lit lines and nothing less, and nothing holds the line at the lamp's (TP-07 asks for none); the line's reads stay flat (the record's ends by id, each its own statement, the k-th score off its index) (kill_test: tests/underlay/decoy_test.go TestDecoyLineFromClosedLoops, TestDecoyLineFlat)
- [BINDING] origin: specified — TP-08 landings: a landing is one heard row and lands once; landed again it changes nothing (kill_test: tests/underlay/split_test.go TestRowLandsOnce)
- [BINDING] origin: derived — lookup's from and to are RFC 3339 times in any zone (the lookup tool refuses anything else, exit 2) and bound rows by the time they are, a row made in a bound's own second included, to the nanosecond for kept times and bounds of every width: kept times are compared through underlay.Within, rtrim(at,'Z') sorting them as text in time order (D24) (kill_test: tests/underlay/underlay_test.go TestLookupBoundsAtTheirSecond; tests/underlay/span_test.go TestLookupEveryWidth)
- [BINDING] origin: derived — a bounded lookup, with a source or without, reads pages flat in heard's size and in the count of newer readings, rows heard before and after its bounds alike: underlay.Within gives its bounds as a range heard_at serves, closed at both ends (every kept time of one second sorts as text from that second written without its Z to it written with Z), the exact comparison a filter on what that range returns, and Find takes a bounded lookup's rows INDEXED BY heard_at (D25); an unbounded lookup of a source reads pages flat in the other sources' rows, its rows INDEXED BY heard_source_tick (D27); each leaves out the rows a newer reading covers by one probe of heard_covers per row it takes (NOT EXISTS, correlated), never a read of every newer reading (D26) (kill_test: tests/underlay/span_test.go TestBoundedLookupFlat)
- [BINDING] origin: derived — TP-02 step 8 lookup by words, who, source and time, a later reading covering the earlier row: a row a newer reading covers is never found, its newer reading in its place (D28); a source's lookup finds that source's rows alone (D29); given who, a row in which that speaker, in any case, spoke, the words counted in that speaker's lines alone (D30); every word, in any case, in some line of the row, the lines of one row together (D31) (kill_test: tests/underlay/lookup_test.go TestLookupFilters)

## open gaps
- G001 — default parameters are conventions awaiting refit (the lamp's line on three lines stands in for the decoy line until the decoy record holds a cold start's worth)
- G005 — calendar feed refresh delay
- G229 — three lit lines are counted within one landing
- G230 — a landing is scored in arrival order
- G238 — a landing is not one transaction; a row cut part-way is not landed again
- G244 — kept times differ in width; compared as text they misorder within a second
