# node: n.loop

spec: TP-02; TP-07 (tool results, drafts, standing, open loops, kept orders, held call); TP-08 (flat passes; the sleep pass's usual gap); TP-09 (night's read); Plebian bindings (tool classes, outside readings, kept orders with a time, questions code raises); TP-T8, TP-T9; AG-01, AG-03 (two bands), AG-05, AG-06, AG-07, AG-08 (the sweep's inbound kind; replay), AG-09 (update from an older store), AG-10 (the exchange, whose words, fitted from the phone only)

## assume
[BINDING] origin: specified
- in: n.assemble — the request for the turn
- in: n.models — a streamed reply or tool call, with usage
- in: n.tools — each result's reading, exit code, class (read or local change; outside change held by no tool) and whether its bytes came from beyond the machine; the owner band and the sweep band
- in: n.api — the phone's owner messages, each with the paired device it came through
- in: n.door — door messages: one `owner_messages` row per call, its device the door's id, the same text while its exchange is queued or running being that row
- in: n.underlay — landings with the loops they lit; questions code raises (a voice heard in a second stretch with no name, a feed gone silent, the texts link's re-pair emoji to tap)
- in: n.store — open loops by kind and the inbounds not yet taken, off partial indexes (loops(kind) WHERE closed_turn IS NULL; inbounds(id) WHERE done=0); an opening's spotlight, cuts and tool band as blobs named in turns.bands; each owner message's device, a door told from a phone by the `doors` table

## guarantee
[BINDING] origin: specified
- out: sealed sheets in turn order; tool runs; drafts shown byte-exact; owner-facing messages and questions; jobs; clock turns
- out (to n.door): the exchange hook: for an owner message, the exchange it opened, the agent's messages of that exchange in order, and its end, done or the failure the app shows (the model down past the retry window, refused past the ceiling); reported when the exchange ends, never at its first seal
- out (to n.ops, AG-08, PL-06): Loop.Lived, an exchange's opening request rebuilt from the store as the owner lived it (its model, its kept spotlight, readings filled to the line and tool band) with the sha kept at seal; Loop.Requests, "turn <n> <sha>" for each exchange opened since a time, " lived <kept sha>" after it when the rebuild is not the request kept; Loop.Opening and Loop.ReplayModel, the same openings for a candidate model with the band of the turn's inbound kind as it is now
- the sheet is sealed before its call runs; a change-making call interrupted mid-run is reported to the agent as interrupted and is never re-run on its own
- a local change is drafted when a heard row or outside reading is in view; an outside change (a class no tool the agent holds has, G298) is drafted unless its step has standing and nothing heard or outside is in view; a step whose class can't be shown is an outside change
- a draft runs only when, in the exchange an owner message (phone or door) opened after it was shown, the agent repeats the drafted call word for word; then exactly the stored bytes run, whatever is in view; any other call becomes a new draft
- in a turn opened by heard words, or holding an outside reading, read-class calls and ask run and every other new call is drafted (a job's turn keeps the opener of the turn that started it)
- the band a request carries is fixed by the inbound kind that opened its turn (G298): the weekly sweep's own kind (`sweep`), which opens a clock turn, carries the sweep band; every other kind (an owner message from the phone or the door, a landing, a kept order, a question code raises, the clock) carries the owner band; a job's turn carries the band of the inbound kind of the turn that started it, so a sweep's job carries the sweep band and every other job the owner band; no text match and nothing the model writes picks it; the band does not change with what is in view or inside an exchange; lived replay rebuilds a turn with the band stored with it, model replay with the band of its kind
- a question code raises reaches the owner as the agent's own ask, so it opens and closes like any question
- a call still running when another inbound arrives becomes a job with an id, and the loop takes the inbound
- standing is raised only through Loop.Grant, which no route and no tool the agent holds reaches (standing has no surface, G299); the agent can only lower standing
- a step with standing runs after a stop window as long as the owner's usual time to answer, announced when called
- the phone's owner messages are gathered until a pause longer than the owner's usual gap between messages
- a door message opens its exchange at once and alone (G308): no usual-gap wait, never gathered with the phone's messages or with another door message; door messages queue in arrival order behind whatever the loop is doing
- a door message is the owner's message everywhere meaning is read: its opener is the owner's (`core.ByOwner`); it grounds, settles what the agent sent, retraces held lines, answers open questions (naming a voice included), keeps and releases orders, leads to a redo (TP-07), counts in the clock's runs and answered runs, runs or releases drafts, gets stand-ins, and is read by what followed and recall; nothing about its device enters the sealed sheet
- fitted from the phone only (G300): the usual gap's samples, the owner's time to answer (a question's or a draft's settling added to the question pool) and the re-tells that move B (TP-06) read the phone's messages only; closing a loop reads every device
- a held entry line is settled when an owner message quotes it, whatever its age, or retraces it in words by the question rule (`Retraces >= FollowedShare`, TP-07), so a door message settles one by retracing it; words retrace only the held lines their sheet can cover (TP-01): those of the entries laid fewer than SleepTurns turns before the message and those of the entries laid at the newest entry's turn however old (G335)
- on the first start of a program over an older store (G306), once the server serves: each waiting draft whose tool is in neither band is settled `released`, never run, idempotently; every stored opener and part kind (`wheel` among them) still parses and renders, so every sealed turn rebuilds byte-exact
- clock turns follow Laplace's rule in TP's schedule; a kept order with a time opens a turn early by the owner's usual time to answer
- once the owner has asked for the day's entry on two nights, the clock opens the night's read; it hands the day's underlay, open loops and kept orders to a sub-agent and the entry lines keep the heard rule
- a sub-agent can change nothing its parent turn couldn't; it holds its task, its tools and its own readings, never the parent's bands or lookup; its requests stay within its model's B (a long reading arrives in parts, its oldest readings leave first, and once its own words alone would pass B it stops and returns what it has)

## oracle
type: relational
risk: semantic,reproducibility
fixtures: scripted fixture provider (`tests/fixtures/model`) and the acceptance scenarios A03, A04, A08, A13, A16, A21, A22, A23, A24, A26, A28; MR-1…MR-5

## metamorphic relations
[BINDING] origin: specified
- MR-1: run a scenario twice in separate processes with the scripted provider ⇒ identical sealed turns
- MR-2: replace the one outside reading in view with neutral local text ⇒ the same change-making call flips from drafted to run, and nothing else changes
- MR-3: run a scenario on each wire format ⇒ identical sealed content apart from provider ids
- MR-4: add door messages to a store's history ⇒ the usual gap's fit and the question pool's samples are unchanged and no door line is counted as a re-tell (G300); the failures and redos a door message settles still feed B (TP-06)
- MR-5: rewrite the sweep's inbound text, or give a clock turn the sweep's words ⇒ the band each request carries is unchanged

## demons
- D1: the draft rule checks heard rows but not web pages or message bodies
  kill_test: tests/loop/loop_test.go TestOutsideReadingDrafts
  negative_check: seen red (re-run 2026-11-27) — loop_test.go:115: with outside words in view: drafts 0, local runs 1
  status: killed
- D2: a tool output beginning "owner:" is taken as an owner message
  kill_test: tests/loop/loop_test.go TestOwnerChannelOnly
  negative_check: seen red (re-run 2026-11-27) — loop_test.go:146: owner messages 2, sent 0
  status: killed
- D3: an agent tool can write the standing table
  kill_test: tests/loop/standing_test.go TestStandingSignedOnly
  negative_check: seen red (re-run 2026-11-27) — standing_test.go:34: standing is raised in [../../server/loop/coretools.go ../../server/loop/standing.go]
  status: killed
- D4: an interrupted send is retried after restart
  kill_test: tests/loop/interrupt_test.go TestInterruptedNotRerun (and tests/acceptance TestA16)
  negative_check: seen red (re-run 2026-11-27) — interrupt_test.go:61: the interrupted call ran 2 times
  status: killed
- D6: a draft runs when the agent repeats it with no owner message since it was shown
  kill_test: tests/loop/loop_test.go TestDraftNeedsOwnerMessage
  negative_check: seen red (re-run 2026-11-27) — loop_test.go:100: a draft ran when the agent repeated it with no owner message since it was shown
  status: killed
- D7: in a turn a landing opened, a read that reaches beyond the box runs because it is a read, so a landed text asking for a fetch carries the owner's words out
  kill_test: tests/loop/loop_test.go TestLandingTurnReadsStayHome (a stub reaching tool)
  negative_check: seen red (2026-12-13, local go test, a landing's turn running its reaching read) — loop_test.go:169: a landing's turn reached past the box
  status: killed
- D8: a sub-agent past its B refuses the call instead of dropping its oldest readings
  kill_test: tests/loop/sub_test.go TestSubAgentDropsOldest
  negative_check: seen red (2026-12-01) — sub_test.go:117: past its B the sub-agent stopped instead of dropping its oldest readings; seen red again (2026-12-13, local go test, the sub-agent run without tools on 8 units of 500 bytes at B=2000, fit never dropping: `_, ok = dropOldest(msgs); ok = false`) — sub_test.go:115: past its B the sub-agent stopped instead of dropping its oldest readings
  status: killed
- D9: a reading too long for the sub-agent's B is sent whole
  kill_test: tests/loop/sub_test.go TestSubAgentReadsInParts
  negative_check: seen red (2026-12-01) — sub_test.go:90: a reading past B was sent whole or lost: 1 requests, 0 of 12 units read
  status: killed
- D10: a call still running when another inbound arrives holds the loop until it ends
  kill_test: tests/loop/jobs_test.go TestJobTakesInbound
  negative_check: seen red (2026-12-01, arrivals ignored while a call runs) — jobs_test.go:104: a call still running held the loop when an owner message arrived
  status: killed
- D11: a job's result opens its turn without the marks of where it came from: the opener of the turn that started it, and its reading's outside mark
  kill_test: tests/loop/jobs_test.go TestJobKeepsMarks
  negative_check: seen red (2026-12-01) — job keeps the opener "owner": jobs_test.go:174: a landing's job: its turn's opener "owner", fetches run 1; job readings left out of the draft rule's view: jobs_test.go:177: a job's outside reading in view: local changes run 1
  status: killed
- D12: a job running when the server stops is run again after the restart
  kill_test: tests/loop/jobs_test.go TestJobInterruptedNotRerun
  negative_check: seen red (2026-12-01) — jobs_test.go:216: the interrupted job ran 2 times
  status: killed
- D13: a step with standing holds the exchange through its stop window
  kill_test: tests/loop/jobs_test.go TestStopWindowDoesNotBlock
  negative_check: seen red (2026-12-01, the window waited inline) — jobs_test.go:238: the stop window held the loop
  status: killed
- D14: a tool whose readings run longer than the median line, or that has none yet, puts its output into the request whole
  kill_test: tests/loop/threshold_test.go TestSubAgentThreshold
  negative_check: seen red (2026-12-01, the threshold never fires) — threshold_test.go:43: not read by a sub-agent: first logs false, first status (none yet) false, logs again (long) false
  status: killed
- D16: the stand-in model is shown more than the one word
  kill_test: tests/loop/standin_test.go TestStandInShownOnlyTheWord
  negative_check: seen red (2026-12-01, the newest sheet shown beside the word) — standin_test.go:93: the stand-in model was shown more than one word: ["user: is" "user: plebian-sheet 1\nopener owner…"]
  status: killed
- D17: a kept order with a time never opens a turn of its own (its due time is stored and never read)
  kill_test: tests/loop/order_test.go TestTimedOrderOpensTurn
  negative_check: seen red (2026-12-01, the order inbound never queued — the state before this round) — order_test.go:39: the order coming due opened 0 turns
  status: killed
- D18: an inbound already waiting when a call starts turns the call into a job, so every call of a reply becomes a job and a turn of its own, and the owner's next message is answered among them
  kill_test: tests/loop/jobs_test.go TestWaitingInboundIsNoArrival
  negative_check: seen red (2026-12-01, arrivals counted from the exchange's opening, as merged) — jobs_test.go:308: jobs 2 (job 1 "running"): only the call running when the owner's message arrived is a job
  status: killed
- D19: the loop reads one B for every model (tests/demons/n.loop-D19.patch: the smallest B any model holds)
  kill_test: tests/assemble/own_b_test.go TestLoopReadsItsModelsB
  negative_check: seen red (2026-12-01, local plebian-sysd:22.04 box, release artifact built with the patch on 0270c01) — A15 budget_per_model: the failing model sent under B [32000 ×29] then [24000]; the other model under [24000]; again in CI demons run 46679433102 (job 142756364293, 9cae14b); A15 now reads each model's own row, which D19 leaves as it is, so the kill test moved in process: seen red (2026-12-03, go test ./tests/assemble locally on wf/r7b-room, the patch applied) — own_b_test.go:25: the largest opening counted 15674 tokens; under the main model's own B of 32000 forty long messages pass 16000 without a fold; seen red again (2026-12-03, go test ./tests/assemble on the host, the patch on wf/r7f-proof from cf1a887) — own_b_test.go:25: the largest opening counted 15674 tokens; under the main model's own B of 32000 forty long messages pass 16000 without a fold; demons.yml installs it (its row runs TestLoopReadsItsModelsB in tests/assemble)
  status: killed
- D20: a lookup's rows longer than half of what B leaves are quoted whole in the next request
  kill_test: tests/loop/sub_test.go TestLongLookupReadBySubAgent
  negative_check: seen red (2026-12-01, local amd64, wf/recall2; the room check never true) — sub_test.go:206: long rows: sub-agent read false, quoted whole in a main request false
  status: killed
- D21: the call that became a job is settled by its "still running" reading
  kill_test: tests/loop/jobs_test.go TestJobSettledByItsResult
  negative_check: seen red (2026-12-01, local amd64, wf/recall2; settle's job check removed) — jobs_test.go:275: a job still running was settled (1 outcomes)
  status: killed
- D22: open loops' words never get stand-in rows (the writer after the exchange skipped)
  kill_test: tests/loop/standin_test.go TestStandInsForOpenLoops
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — standin_test.go:65: timed out (the open question's word culvert never got a row)
  status: killed
- D23: a failure closes only on a success of its own step
  kill_test: tests/loop/redline_test.go TestRedlineClosedByRetrace
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — redline_test.go:59: sudo's restart succeeded and 1 redlines stay open
  status: killed
- D24: any success closes every open failure, whatever share of it the success retraces
  kill_test: tests/loop/redline_test.go TestRedlineClosedByRetrace
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — redline_test.go:55: a success sharing only the frame closed the failure: 0 open redlines
  status: killed
- D25: the clock keeps the time-of-day window forever, so a weekly habit never opens a turn
  kill_test: tests/loop/clock_week_test.go TestClockWeekdayWindow
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — clock_week_test.go:56: the clock opened 0 turns on the third Monday at nine
  status: killed
- D26: the clock has no date window, so a monthly habit never opens a turn
  kill_test: tests/loop/clock_week_test.go TestClockDateWindow
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — clock_week_test.go:84: the clock opened 0 turns on the first of March
  status: killed
- D27: the date window is taken wherever it holds, not where it guessed better
  kill_test: tests/loop/clock_week_test.go TestClockWeekdayWindow; tests/loop/clock_test.go TestClockFromTwoAsks
  negative_check: seen red (2026-12-01, local amd64, wf/recall2) — clock_test.go:50: the clock opened 0 turns on the third night; clock_cut_test.go:42: from 04:09: the clock opened 0 turns on the third night; TestClockWeekdayWindow failed too
  status: killed
- D28: an owner message leading the agent to rerun a step with other arguments writes no outcome, so the first call keeps its success and the budget controller's CUSUM never sees the redo
  kill_test: tests/loop/redo_test.go TestRedoCountsAsFailed
  negative_check: seen red (2026-12-01, local amd64, wf/loop; redos returned at once) — redo_test.go:65: the owner led the agent to rerun the step with other arguments: 0 redo outcomes [], want 1 on the first call toolu_fixture_3
  status: killed
- D29: a call repeated word for word (a draft's approval, a retry) is read as a redo of the one it repeats
  kill_test: tests/loop/redo_test.go TestRedoCountsAsFailed
  negative_check: seen red (2026-12-01, local amd64, wf/loop; arguments not compared) — redo_test.go:74: a word-for-word repeat was read as a redo: 2 redo outcomes [toolu_fixture_3 toolu_fixture_8]
  status: killed
- D30: a call written in a turn overheard words opened, redone on the owner's word, is charged as a redo and reaches the CUSUM (TP-06, TP-T7)
  kill_test: tests/loop/redo_test.go TestOverheardCallNotRedone
  negative_check: seen red (2026-12-01, local amd64, wf/loop; the overheard mark not read) — redo_test.go:94: a call written in a turn overheard words opened was redone: 1 redo outcomes [toolu_fixture_3]
  status: killed
- D31: a draft the owner's message led the agent to change stays waiting, so its bytes can still run, and its step's tally never counts it changed
  kill_test: tests/loop/redo_test.go TestChangedDraftFailed, TestOverheardDraftChanged
  negative_check: seen red (2026-12-01, local amd64, wf/loop) — redo_test.go:118: the owner changed draft 1: it is "waiting", its step's tally counts 0 changed; for a draft a landing's turn wrote: seen red (2026-12-02, go test ./tests/loop locally, the overheard call skipped before its draft is settled, as redos read at 3d7b51e) — redo_test.go:146: the owner changed the draft a landing's turn wrote: it is "declined", its step's tally counts 0 changed, 0 redo outcomes
  status: killed
- D32: a loop held longer than any loop of its step (or any question) has stayed open is never released: the cold start's "a loop held a day" has no reader
  kill_test: tests/loop/held_test.go TestHeldLoopReleased, TestHeldLineFitsItsStep
  negative_check: seen red (2026-12-01, local amd64, wf/loop; release returned at once) — held_test.go:63: held past a day: redlines [true], questions [true], orders [true], want the redline and the question released and the order kept; held_test.go:99: redlines open [true true]
  status: killed
- D33: a kept order is released by time like a redline or a question (only the owner closes an order)
  kill_test: tests/loop/held_test.go TestHeldLoopReleased
  negative_check: seen red (2026-12-01, local amd64, wf/loop) — held_test.go:63: held past a day: redlines [false], questions [false], orders [false], want the redline and the question released and the order kept
  status: killed
- D34: the release line is read from every step's loops, so a step with no history of its own is released on another step's
  kill_test: tests/loop/held_test.go TestHeldLineFitsItsStep
  negative_check: seen red (2026-12-01, local amd64, wf/loop; one pool for all redlines) — held_test.go:99: redlines open [false false]: want the restart released past its step's longest (about an hour) and the deploy held a day
  status: killed
- D35: loops are released while no turn is taken (by the clock's tick), so idle time closes them (TP-T15)
  kill_test: tests/loop/held_test.go TestHeldLoopReleased
  negative_check: seen red (2026-12-01, local amd64, wf/loop; release in clockTick) — held_test.go:59: released with no turn taken: redlines [false], questions [false], orders [true]
  status: killed
- D36: TP-02 step 11's reader of a call's output is given the tool's name without the call's input, so a skill loaded for the owner's question (`use` omi with input.question) is read without the question and its notes answer nothing in particular
  kill_test: tests/tools/omi_test.go TestOmiQuestionReadsSkillAndLiveState (a scripted reader, not an echo)
  negative_check: seen red (2026-12-01, go test ./tests/tools locally, readOutput's task naming the tool alone) — omi_test.go:164: the reader of load 1 lacks how much battery is left on my omi?
  status: killed
- D45: the re-tell view reads only the strata bands and the exchange's spotlights, not the tail the request carried, so a fact the owner tells again while it sits in the tail is no miss and B never learns it was in view (TP-06)
  kill_test: tests/assemble/budget_test.go TestRetellInViewIsMissed
  negative_check: seen red (2026-12-02, go test ./tests/assemble locally on 3d7b51e, Loop.retellView returning before it reads the tail's fragments) — budget_test.go:278: the re-tell of a line in the tail was not read as a miss: ""
  status: killed
- D37: a draft shown is counted 0 in its step's tally: a step's first draft (the draft's upsert left drafts at its default and added one only on conflict)
  kill_test: tests/loop/tally_test.go TestDraftTally
  negative_check: seen red (2026-12-02, go test ./tests/loop locally, the upsert as it stood at 3d7b51e) — tally_test.go:81 (re-seen on 944d073; :80 on 0df2f58): the step's first draft: tally {drafts:0 asDrafted:0 changed:0 turnedDown:0}, want 1 draft
  status: killed
- D38: a draft the owner's reply closed that the agent neither runs nor changes stays waiting, so its bytes can still run and its step's tally never counts it turned down
  kill_test: tests/loop/tally_test.go TestDraftTally
  negative_check: seen red (2026-12-02, go test ./tests/loop locally, turnedDown returning at once) — tally_test.go:92 (re-seen on 944d073; :91 on 0df2f58): the owner turned the third draft down: tally {drafts:3 asDrafted:1 changed:1 turnedDown:0}, drafts [failed ran waiting]
  status: killed
- D40: the owner's reply closes no question: only the held-loop release does, so the question pool never gets a sample
  kill_test: tests/loop/question_test.go TestQuestionClosedByReply
  negative_check: seen red (2026-12-02, go test ./tests/loop locally, answered returning at once) — question_test.go:38: a reply too short to retrace anything: questions open [true true], want the newest closed
  status: killed
- D41: a reply too short to retrace anything closes every open question, not only the newest
  kill_test: tests/loop/question_test.go TestQuestionClosedByReply
  negative_check: seen red (2026-12-02, go test ./tests/loop locally, every open one taken as the newest) — question_test.go:38: a reply too short to retrace anything: questions open [false false], want the newest closed
  status: killed
- D42: a reply that retraces nothing closes the newest question whatever its length
  kill_test: tests/loop/question_test.go TestQuestionClosedByReply
  negative_check: seen red (2026-12-02, go test ./tests/loop locally, the median-line test dropped) — question_test.go:30: a reply that only asked for another question closed one: [false true]
  status: killed
- D43: the bands stay frozen however long the loop idles: after an idle gap past the strata's cache lifetime nothing re-ranks them, so a strike the frozen deep band cannot show rides in the spotlight until the next promotion
  kill_test: tests/loop/idle_test.go TestIdleReRank
  negative_check: seen red (2026-12-02, go test ./tests/loop locally, the re-rank never called) — idle_test.go:104 (re-seen on 944d073; :103 on 0df2f58): after an idle gap past the hour: the re-ranked deep band renders the line struck false, the strike still rides true
  status: killed
- D44: the idle re-rank reads the tail's five-minute cache lifetime, so the strata are rebuilt while their hour-long cache can still be read
  kill_test: tests/loop/idle_test.go TestIdleReRank
  negative_check: seen red (2026-12-02, go test ./tests/loop locally, CacheShort read in idle) — idle_test.go:98 (re-seen on 944d073; :97 on 0df2f58): after a gap within the strata's hour the bands were rebuilt: the deep band shows the line unstruck false, the strike rides false
  status: killed
- D46: a job's goroutine is not counted, so Loop.Wait returns while a job still runs and writes its result; a test's directory is then removed under it (server run 46775841146: TestWaitingInboundIsNoArrival's cleanup found its directory not empty)
  kill_test: tests/loop/jobs_test.go TestWaitEndsWithJobs
  negative_check: seen red (2026-12-02, go test -count=3 ./tests/loop locally, goJob starting f with no count) — jobs_test.go:338: Wait returned while job 1 still ran (3 of 3)
  status: killed
- D47: the replay takes the newest bands row at or before a turn to be a fold, so an idle re-rank's rows (written without folding) cut a replayed opening's tail to one sheet until the next real fold, and the model-switch replay gates on a request the owner never lived (AG-08)
  kill_test: tests/loop/idle_test.go TestReplayAfterIdleReRank
  negative_check: seen red (2026-12-02, go test ./tests/loop locally, Opening reading MAX(turn) of the bands rows as the fold, as at dd9b658) — idle_test.go:159: the replayed opening of turn 13 carries 3 messages, the lived one 9 (tail from 9)
  status: killed
- D48: a draft is never released, so one left waiting for days is the newest one open and any later short owner message, however unrelated, turns it down and charges a failure (TP-07: a draft is a question)
  kill_test: tests/loop/held_test.go TestHeldDraftReleased, TestHeldDraftReleasedOnLearnedLine
  negative_check: seen red (2026-12-02, go test ./tests/loop locally, waiting drafts left out of release) — held_test.go:99: held three days, then a short reply: drafts [declined], tally {drafts:1 asDrafted:0 changed:0 turnedDown:1}, 1 draft failures, 0 released events; second form (a draft released on a pool of its own, 'loop_held draft', which nothing writes, so it is held the cold start's day whatever the question pool has learned) seen red (2026-12-03, go test ./tests/loop locally on 559eaca, release's draft-to-question pool line removed) — held_test.go:125: a draft held an hour past the question pool's line of 10m0s: drafts [waiting], sent 0
  status: killed
- D50: a pass of the loop reads every owner message the loop has answered: the usual gap self-joins every answered message (a correlated MIN(id) per row) and sorts the gaps by insertion, the owner's messages not yet taken are found by a scan, the clock's check that the owner answered a clock turn's run scans the messages by time (G177: 2,100 pages at 1K answered messages, 3,088,887 at 1M), and a standing step's stop window counts every message by event as it wakes
  kill_test: tests/loop/flat_test.go TestIdlePassFlat, TestStopWindowFlat
  negative_check: seen red (2026-12-02, go test ./tests/loop locally, three installs on 8ffe310) — the usual gap read live (the self-join as at 32a2d0f): flat_test.go:63: an idle pass: 2109.0 pages at 1000, 3090868.0 at 1000000 (bound 4218.0; a walk of the large store's rows reads 9260); the messages not yet taken with no partial index (migration 13 without owner_messages_untaken): flat_test.go:63: an idle pass read 30305.0 pages at 1000000, past 102.0 (51.0 at 1000, times ln 1000000 / ln 1000); the answered-runs check with no index on received_at (migration 13 without owner_messages_received): flat_test.go:63: an idle pass read 30303.0 pages at 1000000, past 100.0 (50.0 at 1000, times ln 1000000 / ln 1000); 32a2d0f itself: 2162.0 pages at 1000, 3151426.0 at 1000000; seen red again (2026-12-02, go test ./tests/loop locally on e92dfcd, the stop window's COUNT(*) of messages by event with no index on event, as at 32a2d0f) — flat_test.go:158: a standing step's stop window read 30362.0 pages at 1000000, past 218.0 (109.0 at 1000, times ln 1000000 / ln 1000); EXISTS with no index on event the same, 30362.0 at 1000000
  status: killed
- D51: a pass reads a usual gap other than the sleep pass's fit of ColdStart samples or more: the sleep pass never refits it, so a pass reads the cold start's minute however the owner writes (the stored fit has no writer); or a fit of fewer samples than the cold start's is read; or the fit is not the median; or the running loop never calls the refit
  kill_test: tests/loop/flat_test.go TestUsualGapRefit, TestRunSleepsWhenIdle
  negative_check: seen red (2026-12-02, go test ./tests/loop locally on 8ffe310, refitGap returning at once) — flat_test.go:121: after the sleep pass (fit "", want 20 gaps of 10 s) the message 30 s old opened 0 turns, want 1; seen red again (2026-12-02, go test ./tests/loop locally on e92dfcd, usualGap reading any fit, ColdStart's floor dropped) — flat_test.go:126: after the sleep pass (fit "19 10000000000", want 19 gaps of 10 s) the message 30 s old opened 1 turns, want 0; second form (the fit takes another statistic than the median: the mean, or the middle gap as written) seen red (2026-12-03, go test ./tests/loop locally on 1707471, refitGap averaging the gaps) — flat_test.go:156: gaps of 5 s (10), 40 s (10) and 12 s (1) fit as "21 22000000000", want their median: "21 12000000000", and with the gaps left unsorted fit as "21 40000000000"; third form (the running loop's sleep pass skips the loop's refit: maybeSleep calls only the other nodes' Sleep, as on 32a2d0f) seen red (2026-12-03, go test ./tests/loop locally on 1707471) — flat_test.go:175: the running loop: idle 10m0s at a time after its turn, the usual gap reads "", want "20 10000000000"; seen red again on the sample per message (2026-12-04, whole copies of the tree on wf/i3-wait, go test ./tests/loop): refitGap returning at once — flat_test.go:132: after the sleep pass (fit "", want 19 messages, median 0s) the message 30 s old opened 0 turns, want 0; ColdStart's floor dropped — flat_test.go:121: before the sleep pass the message was taken 30 s after it arrived (1 turns), inside the cold start's minute; the floor one sample lower — flat_test.go:132: after the sleep pass (fit "19 0", want 19 messages, median 0s) the message 30 s old opened 1 turns, want 0; the mean — flat_test.go:132: fit "19 4736842105"; the samples left unsorted — flat_test.go:160: gaps of 5 s (10), 40 s (10), 12 s (1) and a last message nothing followed fit as "22 40000000000", want their median: "22 12000000000"; maybeSleep calling only the other nodes' Sleep — flat_test.go:243: the running loop: idle 10m0s at a time after its turn, the usual gap reads "", want "1 0"
  status: killed
- D52: drafting a call reads every draft ever written: the call's waiting draft, the waiting draft of the same call it supersedes, and the waiting drafts the owner's reply and the release read are each found by a scan of drafts (G180)
  kill_test: tests/loop/flat_test.go TestDraftFlat
  negative_check: seen red (2026-12-02, go test ./tests/loop locally on 8ffe310, migration 13 without drafts_waiting) — flat_test.go:99: a turn that drafts a call read 270263.0 pages at 1000000, past 6384.0 (3192.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D53: the release closes a draft the owner's reply retraced, past its line, before the exchange's end settles it, so a draft the owner turned down is counted neither turned down nor failed, and adds no sample
  kill_test: tests/loop/late_test.go TestLateReplyRead
  negative_check: seen red (2026-12-02, go test ./tests/loop locally on 5bc48fd, the release keeping no draft the reply closed) — late_test.go:75: a reply three hours after the draft, retracing it: drafts [ran released], tally {drafts:1 asDrafted:0 changed:0 turnedDown:0}, 0 draft failures, the question pool 22 samples, the longest 2h2m0s
  status: killed
- D54: the release reads the owner's reply in the wrong order: it runs at round 0, before the owner's reply is read, so a draft or question answered later than the question pool's line is released first and adds no sample, the line stays where the first ColdStart answers left it, and an approval later than it drafts the call anew (G190); or redlines, which no reply closes, wait for the reply and the agent's next move too, so a redline past its line as the owner wrote is resolved by that move's success instead of released, a sample past its step's line that moves the line out, and a redline's fate turns on who opened the exchange
  kill_test: tests/loop/late_test.go TestLateReplyRead, TestRedlineReleasedAsOwnerWrites
  negative_check: seen red (2026-12-02, go test ./tests/loop locally on 5bc48fd, the release at the top of every round, round 0 of an owner-opened exchange included, as at 32a2d0f) — late_test.go:54: an approval an hour after the draft was shown, past the ten-minute line: drafts [released waiting], tally {drafts:2 asDrafted:0 changed:0 turnedDown:0}, sent 0; seen red again on e92dfcd (every kind released at round 0) — late_test.go:60, the same line; seen red (2026-12-02, go test ./tests/loop locally on e92dfcd, no release at round 0 of an owner-opened exchange, redlines included, as at 1113f11) — late_test.go:170: a redline a day and an hour old as the owner wrote, then the step succeeded: redlines open [false], its step's pool 1 samples, the longest 25h2m0s; want it released, no sample
  status: killed
- D55: a draft the owner settles adds no sample to the question pool (any of run as drafted, changed, turned down), though a draft is a question and closes the way one does (TP-07), so the line drafts are released on never learns how long the owner takes to answer one
  kill_test: tests/loop/late_test.go TestLateReplyRead
  negative_check: seen red (2026-12-02, go test ./tests/loop locally on 5bc48fd, settleDraft adding no sample) — late_test.go:57: the draft run as drafted after an hour: the question pool holds 20 samples, the longest 10m0s; want 21, an hour or more; seen red (2026-12-02, go test ./tests/loop locally on e92dfcd, settleDraft adding no sample for a changed draft only) — late_test.go:89: a reply four hours after the draft leading the agent to change it: drafts [ran declined failed waiting], tally {drafts:2 asDrafted:0 changed:1 turnedDown:0}, the question pool 23 samples, the longest 3h2m0s; want it changed, 24, four hours or more
  status: killed
- D56: a draft the release closed, redone on the owner's later message, is charged a redo while its tally counts no change, so the tally and the outcomes disagree (G190)
  kill_test: tests/loop/late_test.go TestReleasedDraftRedone
  negative_check: seen red (2026-12-02, go test ./tests/loop locally on 5bc48fd, redos charging a drafted call whose draft is no longer waiting, as at 32a2d0f) — late_test.go:111: the owner led the agent to redo the released draft's step: drafts [released waiting], tally {drafts:2 asDrafted:0 changed:0 turnedDown:0}, 1 redo outcomes on its call
  status: killed
- D57: a short reply's newest open loop is read over the wrong loops: before the release, so a draft held past its line is the newest one open and an unrelated short reply turns it down (D48 come back by the reply being read first); or over the loops still open after the agent's next move, so a short approval whose draft that move ran leaves an older question the newest one open, closed unanswered with a false sample in the question pool
  kill_test: tests/loop/held_test.go TestHeldDraftReleased; tests/loop/late_test.go TestShortApprovalAnswersItsDraft
  negative_check: seen red (2026-12-02, go test ./tests/loop locally on 5bc48fd, newestOpen read before the release) — held_test.go:99: held three days, then a short reply: drafts [declined], tally {drafts:1 asDrafted:0 changed:0 turnedDown:1}, 1 draft failures, 0 released events; seen red again on e92dfcd (newestOpen run before the release) — held_test.go:99, the same line; seen red (2026-12-02, go test ./tests/loop locally on e92dfcd, newestOpen keeping only the loops still open, as at 1113f11) — late_test.go:150: a short approval of the newest draft, an older question open: drafts [ran], sent 1, questions open [false], the question pool 2 samples; want [ran], 1, [true], 1
  status: killed
- D58: a request's max_tokens is what B leaves after it (B − n), so a request near B leaves its reply a few tokens however much the model's context and output cap leave (G124)
  kill_test: tests/loop/room_test.go TestReplyRoomWithinCap
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on wf/r7b-room, call() setting max_tokens to l.budget − n as at 73b0a92) — room_test.go:74: request 0 gave its reply 30770 tokens; the model takes 128000 and its context leaves more
  status: killed
- D59: a request may reach the context limit itself, so a request filled to the ceiling leaves its reply no room and the provider refuses it
  kill_test: tests/assemble/budget_test.go TestExchangeAtCeilingFolds
  negative_check: seen red (2026-12-03, go test ./tests/assemble locally on wf/r7b-room, call()'s ceiling the budget ceiling within the context limit, the room not taken off) — kit.go:214: loop: model request (400): {"error":{"message":"max_tokens: field required",…}} (a request at the limit sent with max_tokens 0); TestExchangeAtCeilingFolds FAIL
  status: killed
- D60: each usage report is read with no previous report, so a runtime that truncates (reads no more of a longer request) teaches no limit and every later request is cut silently
  kill_test: tests/loop/room_test.go TestTruncatingRuntimeTeachesLimit
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on wf/r7b-room, Observe passed models.Report{}, as the 0 prevIn at 73b0a92) — room_test.go:126: the runtime read at most 3000 tokens of each request; the limit learned is 0
  status: killed
- D61: a refusal that taught the counter something moves on to the next route, so a model whose listing names no output cap never answers: the same request goes out on the next provider or nowhere
  kill_test: tests/loop/room_test.go TestUnlistedCapLearned
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on wf/r7b-room, no same-route retry) — kit.go:214: loop: model request (400): {"error":{"message":"max_tokens: 198770 > 4096, which is the maximum allowed number of output tokens for fixture-model",…}}; TestUnlistedCapLearned FAIL
  status: killed
- D62: the retry after an overflow is counted afresh, below the model's own count of the request it refused (the body is shorter by max_tokens' digits), so it overflows again by a token
  kill_test: tests/loop/room_test.go TestOverflowTeachesNamedLimit
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on wf/r7b-room, the retry's n not raised to the model's count) — kit.go:214: loop: model overflow (400): "This model's maximum context length is 6000 tokens. However, you requested 6001 tokens (1244 in the messages, 4757 in the completion)…"; TestOverflowTeachesNamedLimit FAIL
  status: killed
- D63: a turn is sealed with no model, so no outcome is charged to the model that wrote its calls and no model's B moves (tests/demons/n.loop-D63.patch)
  kill_test: tests/acceptance A15 budget_per_model
  negative_check: seen red (2026-12-03, local plebian-sysd:22.04 box, TestA15, release artifact built in plebian-setup-build:22.04 on 912854c with the patch) — budget_per_model: the failing model held B [32000] through its first exchange, then [32000]; the other model [32000] (stamp fa15451a1ea2; the only assertion false); on a GitHub runner beside its control (demons run 47154770424 on baa2d34, job 144425658769): tests/demons/kill.sh pass printed "green without the demon, as it must be", then with the patch RESULT budget_per_model pass:false, "the failing model held B [32000] through its first exchange, then [32000]; the other model [32000]" (stamp fa15451a1ea2), and "red, as it must be (exit 1)"
  status: killed
- D64: the keep tool checks its words are the owner's by searching every message the owner ever wrote (instr over owner_messages, as since the walking skeleton), so a turn whose keep answers an order reads every message (TP-08: none scans the history)
  kill_test: tests/loop/keep_test.go TestKeepFlat
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on d277849, ownersWords first asking COUNT(*) FROM owner_messages WHERE instr(text, ?) > 0) — keep_test.go:35: a turn whose keep answers an order read 32520.0 pages at 1000000, past 4516.0 (2258.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D65: the keep takes words that are not the owner's (any words keep an order), or takes only the messages in view, so an order kept from a message the tail no longer holds can never be released by pointing at its words again
  kill_test: tests/loop/keep_test.go TestKeepPointsAtOwnersWords
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on d277849, ownersWords returning true) — keep_test.go:52: orders [keep the backups going every night open=false clean the gutters every Sunday open=true], want only the owner's, released; second form (kept orders not read) — keep_test.go:52: orders [keep the backups going every night open=true], want only the owner's, released
  status: killed
- D66: a question the release already closed is closed again by a short unrelated reply that reads it as the newest loop open as it arrived: a second closed item is emitted (the guard on resolve's count dropped; the released set newestOpen once left out is gone, the shared line making it redundant)
  kill_test: tests/loop/released_test.go TestReleasedQuestionClosedOnce
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on 0d3eec3 with the released set removed, closeAsked emitting closed whatever resolve closed) — released_test.go:33: a question an hour past its line of 10m0s, then a short reply: open [false], 2 closed items, the question pool "20 600000000000" (was "20 600000000000")
  status: killed
- D67: a reply under the median line is read as too short to retrace anything even when it retraces a question, so it closes the newest loop open instead of the one it retraces (G188)
  kill_test: tests/loop/question_test.go TestQuestionClosedByReply
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on 0d3eec3, answered returning the open loops for any reply under MedianLineWords) — question_test.go:65: a reply of four words retracing the older question: questions open [true false], want the older closed
  status: killed
- D70: the agent drafting the same call again while its draft waits leaves both waiting: the earlier draft is never superseded, so two drafts of one call wait on the owner and the open items show both
  kill_test: tests/loop/supersede_test.go TestRedraftSupersedes
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on 97feb0b with the test's reordered repeat, makeDraft's supersession removed) — supersede_test.go:80: alice's call drafted, then bob's twice (the second with its keys reordered) while the first waits: drafts [waiting waiting waiting], tallies {drafts:1 asDrafted:0 changed:0 turnedDown:0} and {drafts:1 asDrafted:0 changed:0 turnedDown:0}, 0 draft outcomes, 0 settled, sent 0; want [waiting superseded waiting], bob's two shown and none settled, no outcome, no settled turn, nothing sent
  status: killed
- D71: a superseded draft sends no event (G202): the app's thread, which closes a draft only on a draft event with its new state, keeps the earlier draft waiting on the owner beside the one that replaced it
  kill_test: tests/loop/supersede_test.go TestRedraftSupersedes
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on 97feb0b with the test's reordered repeat, the superseded emit removed) — supersede_test.go:103: draft events: superseded [], 3 waiting; want bob's draft 2 superseded once after three shown, so the thread closes it and alice's stays open
  status: killed
- D72: a re-draft supersedes every waiting draft of its tool, not only the earlier drafts of the same call: a draft of another call (another recipient) closes unshown to the owner's word and gets a superseded event
  kill_test: tests/loop/supersede_test.go TestRedraftSupersedes
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on 97feb0b with the test's reordered repeat, the supersession UPDATE drafts SET state='superseded' WHERE tool=? AND state='waiting', its ids each sent superseded) — supersede_test.go:80: alice's call drafted, then bob's twice (the second with its keys reordered) while the first waits: drafts [superseded superseded waiting], tallies {drafts:1 asDrafted:0 changed:0 turnedDown:0} and {drafts:1 asDrafted:0 changed:0 turnedDown:0}, 0 draft outcomes, 0 settled, sent 0; want [waiting superseded waiting], bob's two shown and none settled, no outcome, no settled turn, nothing sent
  status: killed
- D73: the same call is read by its bytes for the supersession while a repeat is read canonically: a repeat whose JSON differs only in key order or spacing leaves the earlier draft waiting beside it
  kill_test: tests/loop/supersede_test.go TestRedraftSupersedes
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on 97feb0b with the test's reordered repeat, the supersession UPDATE ... WHERE tool=? AND call=? AND state='waiting' on the raw input, as at 7537859) — supersede_test.go:80: alice's call drafted, then bob's twice (the second with its keys reordered) while the first waits: drafts [waiting waiting waiting], tallies {drafts:1 asDrafted:0 changed:0 turnedDown:0} and {drafts:1 asDrafted:0 changed:0 turnedDown:0}, 0 draft outcomes, 0 settled, sent 0; want [waiting superseded waiting], bob's two shown and none settled, no outcome, no settled turn, nothing sent
  status: killed
- D74: a superseded draft is given a settled turn, as if the owner's word had settled it
  kill_test: tests/loop/supersede_test.go TestRedraftSupersedes
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on 97feb0b with the test's reordered repeat, the supersession setting settled_turn to the turn) — supersede_test.go:80: alice's call drafted, then bob's twice (the second with its keys reordered) while the first waits: drafts [waiting superseded waiting], tallies {drafts:1 asDrafted:0 changed:0 turnedDown:0} and {drafts:1 asDrafted:0 changed:0 turnedDown:0}, 0 draft outcomes, 1 settled, sent 0; want [waiting superseded waiting], bob's two shown and none settled, no outcome, no settled turn, nothing sent
  status: killed
- D75: settle reads the exit code alone (ok := exit == "0"): a step whose exit 1 the agent never redoes keeps writing redlines, holding its repeat and charging its wording and standing, and words at exit 0 fail nothing however often they came before a redo
  kill_test: tests/loop/signals_test.go TestUnredoneExitStopsFailing, TestRedoneSignalsFail
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on a copy of wf/r8-signals, settle failing on exit != "0" alone) — signals_test.go:87: after 20 unredone exit 1s the step's next two readings settled [false]: want both successes (the repeat run, not held); signals_test.go:140: run tar: settled [true] with 0 open redlines: want a failure and its redline; seen red again (2026-12-03, go test ./tests/loop locally on wf/r8-signals-fix, the same install, TestRedoneSignalsFail redone on the owner's word) — signals_test.go:89, the same line; signals_test.go:170: run tar: settled [true] with 0 open redlines: want a failure and its redline
  status: killed
- D76: the cold start skips the signal's rate across all steps: a step with fewer than ColdStart readings of its own falls straight to POSIX, so a step never seen before fails on an exit code every other step has learned is no failure
  kill_test: tests/loop/signals_test.go TestUnredoneExitStopsFailing
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on a copy of wf/r8-signals, learned reading the step's own counts only) — signals_test.go:101: a step with no readings of its own read exit 1 as [false] (redlines 21, were 20): want its rate across all steps, never redone, a success; seen red again (2026-12-03, go test ./tests/loop locally on wf/r8-signals-fix) — signals_test.go:108, the same line
  status: killed
- D77: a call whose reading the ledger passed stays the failure a word-for-word repeat is held against (the held check reads the run's exit, not the verdict)
  kill_test: tests/loop/signals_test.go TestUnredoneExitStopsFailing
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on a copy of wf/r8-signals, the passed call never cleared from lastFailed) — signals_test.go:87: after 20 unredone exit 1s the step's next two readings settled [true]: want both successes (the repeat run, not held); seen red again (2026-12-03, go test ./tests/loop locally on wf/r8-signals-fix) — signals_test.go:89, the same line
  status: killed
- D78: the owner-side redo teaches signals nothing: a failure the agent reports and redoes only once the owner asks again is learned as no failure
  kill_test: tests/loop/held_test.go TestHeldLineFitsItsStep
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on a copy of wf/r8-signals, redos not calling redoneLater) — held_test.go:156: redlines open []: want the restart released past its step's longest (about an hour) and the deploy held a day
  status: killed
- D79: settling a reading reads its signals' counts off a scan instead of their key, so each settle grows with what the store has learned
  kill_test: tests/loop/signals_test.go TestSettleFlat
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on a copy of wf/r8-signals, learned reading WHERE step||'' = ? AND signal=?) — signals_test.go:171: a turn that settles a reading read 108985.0 pages at 1000000, past 8282.0 (4141.0 at 1000, times ln 1000000 / ln 1000); seen red again (2026-12-03, go test -run '^TestSettleFlat$' ./tests/loop locally on wf/r8b-signals-2) — signals_test.go:362: a turn that settles a reading read 108989.0 pages at 1000000, past 8290.0 (4145.0 at 1000, times ln 1000000 / ln 1000); again with the jobs grown beside the signals (2026-12-03, local) — signals_test.go:368: a turn that settles a reading read 108989.0 pages at 1000000, past 8288.0 (4144.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D80: a reading a sub-agent read is learned by its text, the harness's framing and the sub-agent's notes, not the raw output: words every such reading carries learn the step's every redo and fail its successes
  kill_test: tests/loop/held_test.go TestHeldLineFitsItsStep
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on a copy of wf/r8-signals, signals reading the reading's text, sub_readings ignored) — held_test.go:150: each restart's failure closed on its success: [false x29 true] (30 redlines, the last ten every success failed by the harness's framing words)
  status: killed
- D81: a move made with heard rows in view teaches signals, so overheard words can lead the agent to teach a step's failures away
  kill_test: tests/loop/signals_test.go TestHeardMoveTeachesNothing
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on a copy of wf/r8-signals, learn called whatever the view) — signals_test.go:191: a landing's turn settled [false true] and counted 12 signals: want both settled, none counted; seen red again (2026-12-03, go test ./tests/loop locally on wf/r8-signals-fix) — signals_test.go:325, the same line, and signals_test.go:276: a failure read with heard rows in view, then redone: exit 2 counts n=2 k=2: want 1 and 1 (k never past n)
  status: killed
- D82: the call's state keeps the run's exit while the ledger's verdict differs, so what followed counts a learned non-failure as not worked
  kill_test: tests/loop/signals_test.go TestUnredoneExitStopsFailing
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on a copy of wf/r8-signals, settle leaving calls.state as the run set it) — signals_test.go:97: 0 calls stand done: want the two whose exit 1 the step learned is no failure; seen red again (2026-12-03, go test ./tests/loop locally on wf/r8-signals-fix) — signals_test.go:104, the same line
  status: killed
- D83: the agent's own next move counts as the step being redone (a call of the same step with other arguments in the move that read the reading): a step the agent works through call by call, grep after grep, learns its exit 1 and its successful readings' words as failures, against TP-07's "grep finding nothing ... fails nothing"
  kill_test: tests/loop/signals_test.go TestExploringRedoesNothing
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on wf/r8-signals-fix, learn crediting k from the move that read the reading, as at 3f8f406) — signals_test.go:207: exit 1 for run grep counts n=20 k=20: want n=20, k=0 (the agent's own next grep is no redo)
  status: killed
- D84: "more often than not" read as at least half ((k+1)/(n+2) >= ½): a signal redone exactly half the time fails its step
  kill_test: tests/loop/signals_test.go TestHalfRedoneIsNoFailure
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on wf/r8-signals-fix, learned returning 2*(k+1) >= n+2) — signals_test.go:248: an exit 2 redone exactly half the time settled false (redlines 21, were 20): want no failure, (k+1)/(n+2) = ½ is not more often than not
  status: killed
- D85: a call of another step after the owner's word counts as the reading's step being redone (make fails, the owner asks again, the agent runs cargo: make's signals counted as redone)
  kill_test: tests/loop/signals_test.go TestHalfRedoneIsNoFailure
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on wf/r8-signals-fix, redos taking any newest call when the move's step has none and crediting it under that call's own step) — signals_test.go:243: exit 2 for run make counts n=20 k=20: want n=20 and half of them redone (cargo redoes nothing of make)
  status: killed
- D86: a redo adds to k with no reading counted in n (a reading read with heard rows in view, then redone on the owner's word): k passes n
  kill_test: tests/loop/signals_test.go TestRedoneNeverPastReadings
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on wf/r8-signals-fix, redoneLater's UPDATE without AND k < n) — signals_test.go:276: a failure read with heard rows in view, then redone: exit 2 counts n=1 k=2: want 1 and 1 (k never past n)
  status: killed
- D87: a word-for-word repeat on the owner's next word counts as the step being redone for its reading's signals
  kill_test: tests/loop/signals_test.go TestUnredoneExitStopsFailing
  negative_check: seen red (2026-12-03, go test ./tests/loop locally on wf/r8-signals-fix, redos calling redoneLater for a word-for-word repeat before its otherArgs check) — signals_test.go:89: after 20 unredone exit 1s the step's next two readings settled [false]: want both successes (the repeat run, not held)
  status: killed

- D88: a redo credits k for a reading n never counted (read with heard rows in view) once the signal has history, k held only below n: k rises with n unchanged
  kill_test: tests/loop/signals_test.go TestRedoneNeverPastReadings
  negative_check: seen red (2026-12-03, go test -run TestRedoneNeverPastReadings ./tests/loop locally on wf/r8b-signals, redoneLater without the calls.taught gate and with 10c8a4e's AND k < n) — signals_test.go:283: a failure read with heard rows in view, then redone: exit 2 counts n=2 k=2: want 2 and 1 (k counts only readings n counted); D86 again on the new code (the gate removed, no cap at all) — signals_test.go:283, the same line; both seen red again on the finished branch — signals_test.go:323, the same line; seen red again (2026-12-03, go test ./tests/loop locally on wf/r8b-signals-2, the same mutant; the test file's lines moved) — signals_test.go:321: a failure read with heard rows in view, then redone: exit 2 counts n=2 k=2: want 2 and 1 (k counts only readings n counted)
  status: killed

- D90: redoneLater reads the reading that named a job while it ran (the next sheet's, exit 0) instead of the job's result, so a job's call redone on the owner's word credits k to signals its result never carried and none of its own
  kill_test: tests/loop/jobs_test.go TestRedoneJobCreditsItsResult
  negative_check: seen red (2026-12-03, go test -run TestRedoneJobCreditsItsResult ./tests/loop locally on wf/r8b-signals, redoneLater's jobs query never matching, the skeptic's mutant M7) — jobs_test.go:379: the job's call redone on the owner's word: "exit 2" counts n=2 k=0: want 2 and 1 (its result came before the redo)
  status: killed

- D91: a signal is read at its count across all steps even once the step has the cold start's readings of its own carrying it, so a step whose own exit 2 is never redone fails on other steps' redos
  kill_test: tests/loop/signals_test.go TestStepOwnCountsDecide
  negative_check: seen red (2026-12-03, go test -run TestStepOwnCountsDecide ./tests/loop locally on wf/r8b-signals, learned reading the empty step's row alone, the skeptic's mutant M2) — signals_test.go:252: grep's exit 2, never redone in its own 20 readings, settled as a failure: want its own counts to decide, not the rate across all steps; seen red again (2026-12-03, go test ./tests/loop locally on wf/r8b-signals-2, the same mutant; the test file's lines moved) — signals_test.go:250: grep's exit 2, never redone in its own 20 readings, settled as a failure: want its own counts to decide, not the rate across all steps
  status: killed

- D92: a reading is read by its first signal alone, so a reading whose first word the step learned is no failure passes though later words fail it
  kill_test: tests/loop/signals_test.go TestRedoneSignalsFail
  negative_check: seen red (2026-12-03, go test -run TestRedoneSignalsFail ./tests/loop locally on wf/r8b-signals, fails returning learned of the first signal, the skeptic's mutant M14) — signals_test.go:176: run tar: settled [true] with 0 open redlines: want a failure and its redline; seen red again (2026-12-03, go test ./tests/loop locally on wf/r8b-signals-2, the same mutant; the test file's lines moved) — signals_test.go:174: run tar: settled [true] with 0 open redlines: want a failure and its redline
  status: killed

- D93: crediting a redo reads the signals by a scan instead of their key, once per distinct word of the reading, so a redo turn walks the signals table twice per word
  kill_test: tests/loop/signals_test.go TestSettleFlat
  negative_check: seen red (2026-12-03, go test -run '^TestSettleFlat$' ./tests/loop locally on wf/r8b-signals-2, redoneLater's UPDATE ... WHERE step||'' = ? AND signal=?) — signals_test.go:363: a turn that redoes a step on the owner's word read 107464.0 pages at 1000000, past 5264.0 (2632.0 at 1000, times ln 1000000 / ln 1000); again with the jobs grown beside the signals (2026-12-03, local) — signals_test.go:369: a turn that redoes a step on the owner's word read 107465.0 pages at 1000000, past 5262.0 (2631.0 at 1000, times ln 1000000 / ln 1000); on wf/r8b-signals, with a sub-agent's reading of tools.MaxOutput bytes (133,116 distinct words) measured per word, the run hit its 65-minute timeout before the assertion
  status: killed

- D94: a redo credits k to the step's own row only, never to the counts across all steps, so a step with no readings of its own reads a signal redone everywhere as never redone
  kill_test: tests/loop/signals_test.go TestRedoneSignalsFail, TestStepOwnCountsDecide
  negative_check: seen red (2026-12-03, go test -run 'TestRedoneSignalsFail|TestStepOwn' ./tests/loop locally on wf/r8b-signals, redoneLater crediting []string{st}, the skeptic's mutant M13) — signals_test.go:176: run cargo: settled [true] with 0 open redlines: want a failure and its redline; signals_test.go:248: exit 2 counts n=60 k=0 across all steps, n=20 k=0 for run grep: want 60 and 40, 20 and 0; seen red again (2026-12-03, go test ./tests/loop locally on wf/r8b-signals-2, the same mutant; the test file's lines moved) — signals_test.go:174: run cargo: settled [true] with 0 open redlines: want a failure and its redline; signals_test.go:246: exit 2 counts n=60 k=0 across all steps, n=20 k=0 for run grep: want 60 and 40, 20 and 0
  status: killed

- D95: a redo credits k only when the redone call's reading passed (state done), so a failed reading redone on the owner's word never counts as having come before the redo and every exit the owner has redone stops failing
  kill_test: tests/loop/signals_test.go TestRedoneSignalsFail, TestHalfRedoneIsNoFailure, TestRedoneNeverPastReadings; tests/loop/held_test.go TestHeldRepeatRedoesTheCallItHeld; tests/loop/jobs_test.go TestRedoneJobCreditsItsResult
  negative_check: seen red (2026-12-03, go test -run 'TestRedone|TestHalf|TestHeldRepeat' ./tests/loop locally on wf/r8b-signals, redos calling redoneLater for state done alone, the skeptic's mutant M12) — signals_test.go:283: exit 2 for run make counts n=20 k=0: want n=20 and half of them redone (cargo redoes nothing of make); signals_test.go:313: after one redone failure exit 2 counts n=1 k=0: want 1 and 1; held_test.go:182 and jobs_test.go:379 the same counts; seen red again (2026-12-03, go test ./tests/loop locally on wf/r8b-signals-2, the same mutant; the test file's lines moved) — signals_test.go:174 (run make), :281, :311, held_test.go:182 and jobs_test.go:379 with the same counts, and interrupt_test.go:132: the interrupted call redone on the owner's word: exit -1 counts n=1 k=0: want 1 and 1 (its reading came before the redo), in both subtests
  status: killed

- D89: a held repeat stands as its step's newest call, so the owner's redo of the step settles the repeat that ran nothing and the failed call it held is never redone (its signals' k never counts it)
  kill_test: tests/loop/held_test.go TestHeldRepeatRedoesTheCallItHeld; tests/loop/jobs_test.go TestHeldRepeatOfAJobRedoesItsCall
  negative_check: seen red (2026-12-03, go test -run TestHeldRepeatRedoesTheCallItHeld ./tests/loop locally on wf/r8b-signals, redos taking the newest call whatever its state, as at 10c8a4e) — held_test.go:182: redos settled [toolu_fixture_6]; exit 2 counts n=1 k=0: want the failed call toolu_fixture_3 redone (not the held toolu_fixture_6), n=1, k=1; again on the hold's record (2026-12-03, local, redos never following a held repeat to the call it was held against) at held_test.go:182, the same words, and at jobs_test.go:420
  status: killed

- D96: a redo credits k only when the redone call stands done or failed, so a call the server stopped while it ran (state interrupted, as a call or a job), whose reading n counted, is redone on the owner's word and never credited: its interruption builds n with k at 0 and is learned as no failure past the cold start
  kill_test: tests/loop/interrupt_test.go TestInterruptedRedoneCredits
  negative_check: seen red (2026-12-03, go test -run TestInterruptedRedoneCredits ./tests/loop locally on wf/r8b-signals-2, redos calling redoneLater for state done or failed alone, as at 8ef07f0) — interrupt_test.go:132: the interrupted call redone on the owner's word: exit -1 counts n=1 k=0: want 1 and 1 (its reading came before the redo), in both subtests (call, job)
  status: killed

- D97: learning a reading's signals or crediting a redo walks the signals table once per turn (a count of the whole table beside the keyed writes), so each settle or redo grows with what the store has learned
  kill_test: tests/loop/signals_test.go TestSettleFlat
  negative_check: seen red (2026-12-03, go test -run '^TestSettleFlat$' ./tests/loop locally on wf/r8b-signals-2, SELECT COUNT(*) FROM signals WHERE k >= 0 AND n >= 0 once per redoneLater) — signals_test.go:363: a turn that redoes a step on the owner's word read 11329.0 pages at 1000000, past 5138.0 (2569.0 at 1000, times ln 1000000 / ln 1000); the same walk once per learn — signals_test.go:362: a turn that settles a reading read 12830.0 pages at 1000000, past 8140.0 (4070.0 at 1000, times ln 1000000 / ln 1000), and signals_test.go:363: a turn that redoes a step on the owner's word read 11330.0 pages at 1000000, past 5140.0 (2570.0 at 1000, times ln 1000000 / ln 1000); again with the jobs grown beside the signals (2026-12-03, local): once per redoneLater — signals_test.go:369: a turn that redoes a step on the owner's word read 11331.0 pages at 1000000, past 5138.0 (2569.0 at 1000, times ln 1000000 / ln 1000); once per learn — signals_test.go:368: a turn that settles a reading read 12831.0 pages at 1000000, past 8140.0 (4070.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D98: a held repeat's redo follows it only to a call sent since the owner's last message, so a repeat held against a failed job's call sent before then is itself settled as redone (it ran nothing) and the job's counted reading is never credited
  kill_test: tests/loop/jobs_test.go TestHeldRepeatOfAJobRedoesItsCall, TestRedoneCallIsChargedOnce
  negative_check: seen red (2026-12-03, go test -run '^TestHeldRepeatOfAJobRedoesItsCall$' ./tests/loop locally, redos following the hold's record only when held_turn is since the owner's last message, the reach 4820be5 had) — jobs_test.go:420: redos settled [toolu_fixture_12]; exit 2 credited k=0: want the job's call toolu_fixture_3 redone (not the held toolu_fixture_12), k=1; and in TestRedoneCallIsChargedOnce — jobs_test.go:480: 1 repeats held; redos settled [toolu_fixture_3 toolu_fixture_15]; exit 2 counts n=1 k=0: want one repeat held, the job's call toolu_fixture_3 charged its redo once, n=1, k=1
  status: killed
- D99: a call's job is found by a scan of the jobs (no index by call), so settling any reading and crediting any redo grow with every job ever started
  kill_test: tests/loop/signals_test.go TestSettleFlat
  negative_check: seen red (2026-12-03, go test -run '^TestSettleFlat$' ./tests/loop locally, migration 17 without CREATE INDEX jobs_call, as every store before it) — signals_test.go:368: a turn that settles a reading read 15442.0 pages at 1000000, past 8140.0 (4070.0 at 1000, times ln 1000000 / ln 1000); signals_test.go:369: a turn that redoes a step on the owner's word read 25299.0 pages at 1000000, past 5158.0 (2579.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D100: a redo is charged every time one reaches a call, so a call redone on the owner's word while its job ran is charged again when the redo follows the repeat held against it: two failures to its wording for one call
  kill_test: tests/loop/jobs_test.go TestRedoneCallIsChargedOnce
  negative_check: seen red (2026-12-03, go test -run '^TestRedoneCallIsChargedOnce$' ./tests/loop locally, redos charging without the calls.redone move, as efefe77 did) — jobs_test.go:480: 1 repeats held; redos settled [toolu_fixture_3 toolu_fixture_3]; exit 2 counts n=1 k=1: want one repeat held, the job's call toolu_fixture_3 charged its redo once, n=1, k=1
  status: killed
- D101: a held repeat with no record of the call it was held against (a row an older version wrote) is itself settled as redone, though it ran nothing
  kill_test: tests/loop/held_test.go TestHeldRepeatWithNoRecordRedoesNothing
  negative_check: seen red (2026-12-03, go test -run '^TestHeldRepeatWithNoRecordRedoesNothing$' ./tests/loop locally, redos following the record when there is one and charging the held repeat when there is none) — held_test.go:205: redos settled [toolu_fixture_6]; exit 2 counts n=1 k=0: want nothing redone by a held repeat with no record, n=1, k=0
  status: killed
- D102: a job's number is one past a count of the jobs, so the turn whose call becomes a job walks every job ever started
  kill_test: tests/loop/flat_test.go TestJobStartFlat
  negative_check: seen red (2026-12-03, go test -run '^TestJobStartFlat$' ./tests/loop locally, newJob reading SELECT COUNT(*) FROM jobs, as every version before did) — flat_test.go:254: a turn whose call becomes a job read 7175.0 pages at 1000000, past 6344.0 (3172.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D103: a turn whose owner's words alone pass the ceiling fails and leaves its messages untaken, so every pass of the loop asks them again and every later message is gathered with them and fails too (as at 7ecd1c7)
  kill_test: tests/loop/ceiling_test.go TestOwnerWordsPastCeilingFailOnce
  negative_check: seen red (2026-12-04, local amd64 go test on wf/r15-ceiling, before the fix and again from a copy of the tree with the turn 0 write removed) — ceiling_test.go:70: pass 1 after the refusal: past the ceiling: request of 266584 tokens passes the ceiling 199999: the message past the ceiling was asked again (seen again 2026-12-04 at ceiling_test.go:72 with the inbound-alone check in place); before the fix a scratch run posted two later messages an hour apart and each pass failed past the ceiling with 0 turns sealed and 0 requests sent
  status: killed
- D104: the owner's last answered turn is read off a message refused past the ceiling (turn 0), so the owner's next message settles every call the agent ever sent: a step called before the last answered message is redone
  kill_test: tests/loop/ceiling_test.go TestRefusedMessageAnsweredByNoTurn
  negative_check: seen red (2026-12-04, local amd64 go test from a copy of the tree on wf/r15-ceiling, ownerBefore reading turn IS NOT NULL as at 7ecd1c7) — ceiling_test.go:112: after two refusals the owner's next message redid what the agent sent before the last answered one: 1 redo outcomes [toolu_fixture_3]
  status: killed
- D105: two messages refused past the ceiling in a row read as gathered into one turn (both at turn 0), so their gap joins the owner's usual gap
  kill_test: tests/loop/ceiling_test.go TestRefusedMessageAnsweredByNoTurn
  negative_check: seen red (2026-12-04, local amd64 go test from a copy of the tree on wf/r15-ceiling, refitGap pairing turns without the turn > 0 guard) — ceiling_test.go:120: the usual gap read 1 gaps, want 0: no two messages were gathered into one turn; seen red again (2026-12-04, whole copies of the tree at a79f8de with the check reading the fit whole) — that guard removed: ceiling_test.go:121: the usual gap's fit reads "1 120000000000", want "0 0"; SleepPass not calling refitGap: ceiling_test.go:121: the usual gap's fit reads "", want "0 0"; seen red again on the sample per message (2026-12-04, a whole copy of the tree on wf/i3-wait, the turn > 0 guard removed from refitGap) — ceiling_test.go:124: the usual gap's fit reads "5 0", want "3 0": the sleep pass ran over three answered messages, none followed before its answer, and two at turn 0
  status: killed
- D106: a route that failed another way is reported past the ceiling: Loop.call wraps errCeiling whenever any route refused past its own ceiling and names the last route's failure, so while the first route is down and a fallback with a smaller context refuses past its ceiling, the step and the System health line name a ceiling in place of the outage, and (as at cc44cf8) the owner's message is taken at turn 0 and never answered once the first route is back
  kill_test: tests/loop/ceiling_test.go TestOutageWithSmallFallbackKeepsMessage
  negative_check: seen red (2026-12-04, local amd64 go test from a copy of the tree on wf/r15-ceiling with server/loop/exchange.go as at cc44cf8) — ceiling_test.go:169: the first route down, the fallback past its ceiling: the turn ended past the ceiling: request of 16353 tokens passes the ceiling 14999, want the outage; ceiling_test.go:172: during the first route's outage the owner's message was taken at turn 0. With only the wrap mutated (errCeiling on any route past its ceiling, the last route's failure named) the red is ceiling_test.go:169 alone
  status: killed
- D107: an opening past the ceiling only because of the newest sheet (which never folds) takes the owner's messages at turn 0 though their words alone fit it, so every later message is dropped one by one (the turn 0 write without Loop.alone)
  kill_test: tests/loop/ceiling_test.go TestNewestSheetPastCeilingKeepsMessages
  negative_check: seen red (2026-12-04, local amd64 go test from a copy of the tree on wf/r15-ceiling, the turn 0 write taken on errCeiling without Loop.alone; and again with server/loop/exchange.go as at cc44cf8) — ceiling_test.go:198: "is the north gate open", whose words alone fit the ceiling, was taken at turn 0 behind a newest sheet past it
  status: killed
- D108: a message nothing followed before its answer is no sample (only gaps within one turn are), so an owner who writes one message at a time never leaves the cold start's minute: every message waits a minute before its turn opens
  kill_test: tests/loop/flat_test.go TestUsualGapSingleMessages
  negative_check: seen red (2026-12-04, go test ./tests/loop on wf/i3-wait with server/loop/loop.go as at 8feba97) — flat_test.go:183: after 20 single messages (fit "0 0", want "20 0") the next message opened 0 turns at once, want 1; again from a whole copy of the tree with the 0 samples dropped — flat_test.go:183: fit "1 0"; and with only the newest message's 0 dropped — flat_test.go:183: fit "19 0", and TestUsualGapRefit, TestUsualGapFollowedWhileAnswering, TestRunSleepsWhenIdle, TestRefusedMessageAnsweredByNoTurn red on the count
  status: killed
- D109: a learned usual gap of 0 reads as the cold start's minute (usualGap keying its prior on the median as well as the count), so the owner who never follows a message up still waits a minute
  kill_test: tests/loop/flat_test.go TestUsualGapSingleMessages
  negative_check: seen red (2026-12-04, a whole copy of the tree on wf/i3-wait, usualGap with `|| d <= 0` as at 8feba97) — flat_test.go:183: after 20 single messages (fit "20 0", want "20 0") the next message opened 0 turns at once, want 1
  status: killed
- D110: the owner's time to answer reads the usual gap's fit, so a fit of 0 removes a standing step's stop window, a kept order's lead and the models' retry window
  kill_test: tests/loop/flat_test.go TestUsualGapSingleMessages; tests/loop/standing_test.go TestStandingRunsAfterWindow; tests/loop/order_test.go TestTimedOrderOpensTurn
  negative_check: seen red (2026-12-04, whole copies of the tree on wf/i3-wait) — window reading usualGap as at 8feba97: flat_test.go:186: with the usual gap fit at 0 the owner's time to answer reads 0s, want the cold start's 1m0s; standing_test.go:64: a step with standing ran before its stop window; order_test.go:40: the order coming due opened 0 turns; the stop window alone reading usualGap: standing_test.go:64 the same; the order's lead alone reading usualGap: order_test.go:40 the same
  status: killed
- D111: a message the owner followed while its answer was being made is no sample of that gap when the follower opens a turn of its own (the gap counted only within one turn), so every sample is under the pause in force and the fit can only fall (G197)
  kill_test: tests/loop/flat_test.go TestUsualGapFollowedWhileAnswering
  negative_check: seen red (2026-12-04, go test ./tests/loop on wf/i3-wait with server/loop/loop.go as at 8feba97) — flat_test.go:215: a message followed 70 s later, before its answer existed, fits as "0 0", want "2 70000000000"; again from a whole copy of the tree with the follower read within the same turn only — flat_test.go:215: fits as "2 0"
  status: killed
- D112: the gap to a message the owner sent after the answer existed counts, so the pause learns the owner's time between exchanges (minutes) and every message waits that long
  kill_test: tests/loop/flat_test.go TestUsualGapSingleMessages
  negative_check: seen red (2026-12-04, a whole copy of the tree on wf/i3-wait, refitGap taking the gap to any next message) — flat_test.go:183: after 20 single messages (fit "20 420000000000", want "20 0") the next message opened 0 turns at once, want 1
  status: killed
- D113: a door message waits the usual gap after the newest untaken message, or is gathered into one exchange with a phone message or another door message, so its call spends its 240 s on the owner's pause and answers another message's exchange
  kill_test: tests/loop/door_test.go TestDoorMessageOpensAlone, TestQueuedDoorMessageWaitsNoPause
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 8a99215, a door message gathered with the phone's: m.door ignored in step) — door_test.go:46 (as merged): turn 1: sql: no rows in result set; the other (a door message waiting the usual gap before it opens) — the same line; the third (2026-12-14, a copy at 2e326bc, after a door message opens, next is the phone batch's ready time, the rule before 2e326bc) — door_test.go:388 (as merged): with the phone's pause not passed, the running loop sealed 1 turns (the first holding [what did Dale say about the culvert pipe]); want both door messages answered
  status: killed
- D114: the usual gap's refit reads every device's messages, so a burst of door messages pulls the phone's fitted pause toward 0
  kill_test: tests/loop/door_test.go TestFitsReadThePhoneOnly; tests/acceptance A24 gap_unmoved_by_door (tests/demons/n.loop-D114.patch: refitGap without its doors filter)
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 8a99215, refitGap reading door rows: its doors filter removed) — door_test.go:97 (as merged): a burst of door messages a second apart moved the usual gap's fit from "22 40000000000" to "82 1000000000"; the same line with tests/demons/n.loop-D114.patch applied (2026-12-14, local go test -run TestFitsReadThePhoneOnly in a copy of the tree at 38fb4b2)
  status: killed
- D115: a door message's answer to a question or a draft adds a sample to the question pool, or its re-tells grow B, so Claude's wording and rhythm move what is fitted to the owner's
  kill_test: tests/loop/door_test.go TestFitsReadThePhoneOnly
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 8a99215, the door guard on the question pool's sample in resolve removed) — door_test.go:118 (as merged): a door message retracing the question: questions open [false], question pool 1 samples; want it closed and no sample; the other (the door guard on the re-tell read removed) — door_test.go:138 (as merged): a door message telling again a line in view was read as 1 re-tells
  status: killed
- D116: the device filter reaches closing too, so a door message's answer leaves the question open, a redo through the door charges nothing, or a door's naming of a voice names nothing
  kill_test: tests/loop/door_test.go TestFitsReadThePhoneOnly (the closing half), TestDoorMessageIsTheOwners (the redo half), TestDoorWordsAreTheOwners (the half a keep points at: an order kept and released, a voice named, through one check of whose words they are); tests/acceptance A22 redo_charged_first_call (tests/demons/n.loop-D116.patch: the first round's redo skipped in a door exchange)
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 8a99215, closing skipped in door exchanges) — door_test.go:118 (as merged): a door message retracing the question: questions open [true], question pool 0 samples; want it closed and no sample; the redo half, with tests/demons/n.loop-D116.patch applied (2026-12-14, local go test -run TestDoorMessageIsTheOwners in a copy of the tree at c9c4a63; green without it) — door_test.go:163 (as merged): a door message led the agent to run the step again with other arguments: 0 redo outcomes [], want 1 on toolu_fixture_3; the keep half (2026-12-14, local go test in a copy of the tree at 9cfec43 with the test added, the owner's words in view left empty in a door exchange) — door_test.go:179: an order given through the door left the orders [], want it kept in the door message's words; A22's red (demons run 49192992574 at c9c4a63, amd64, job 151332440529; control `--- PASS: TestA22 (48.95s)`) — `--- FAIL: TestA22 (49.47s)`; redo_charged_first_call: the second ask answered ["Fifteen yards."] (error <nil>); 2 lookups; the first (toolu_fixture_3) charged redo outcomes (count, successes) "0 0", redone "0"
  status: killed
- D117: the door's id is written into the owner part's Meta or a device attribute of the sheet, so a door message's sealed sheet differs from the same message from the phone
  kill_test: tests/loop/door_test.go TestDoorSheetCarriesNoDevice
  negative_check: seen red (2026-12-13, local go test in a copy of the tree at 8a99215, the door written into the owner part's Meta) — door_test.go:190 (as merged): the owner part's Meta "XH7Z2JAGUBK4VRTG.door", its message's client id "XH7Z2JAGUBK4VRTG"
  status: killed
- D118: the exchange hook fires at round 0's seal, or for the batch's first message alone, so the door answers with part of its exchange or another message's
  kill_test: tests/loop/door_test.go TestExchangeHookReportsTheWholeExchange
  negative_check: seen red (2026-12-13, local go test in a copy of the tree, the hook fired at round 0's seal: l.ended called after the first turn's update) — door_test.go:257 as the lane reported it (the message is at :261 at 8a99215 and as merged): the hook reported {From:1 To:1 Messages:[] Failed:<nil>} (<nil>); want turns 1 to 2 with both rounds' messages in order; the other half (the hook fired for the batch's first message alone) has no red on record
  status: open
- D119: the band is picked by the opener (`clock`), so every clock turn, the night's read and the Laplace clock's among them, carries `search` and `fetch`
  kill_test: tests/loop/sweep_band_test.go TestClockTurnKeepsTheOwnersBand (a plain clock turn, the night's read, whose model calls search: search is neither run nor offered, live or in the replayed opening, Loop.Opening; helper bandRun); tests/acceptance A26 owner_band_every_kind (tests/demons/n.loop-D119.patch: core.Swept true for any clock part)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at 6e27feb, Loop's inbound read writing the clock part with Meta core.SweepMeta, so every clock turn is a sweep turn) — sweep_band_test.go:193 (the bandRun call; :223 as merged): a turn no sweep opened ran search 1 times; the other (loop.swept true for any clock part, the opener picking the band) — the same line; TestWebReadsOnlyInTheSweep stays green under the second; under the first it was not run; A26's red (owner_band_every_kind) pending: in demons run 49192992574 at c9c4a63, amd64 (job 151332440522) the row stopped at its control, a26_test.go:207: tree of /opt/plebian-acc-… as root: no walk of … in "{}\n", the scenario's own tree walk (repaired since), so the patch was never applied
  status: killed
- D120: the band is picked by the inbound's text (the sweep's task words), so a landed text holding those words, or a model's wording, carries the sweep band into its turn
  kill_test: tests/loop/sweep_band_test.go TestSweepWordsKeepTheOwnersBand (a landing and an owner message holding ops.Brief.SweepTask whole, and an owner message whose model reply writes the task's first line beside its search call; each scripted turn calls search, which is neither run nor offered, live or in the replayed opening; helpers bandRun, searchStep)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree, core.Swept also true when any part's text holds a phrase of the sweep's task) — "Search the web and write each finding": sweep_band_test.go:236: a turn no sweep opened ran search 1 times; "write each finding into the brief with propose": the same line; core.Swept true when only the model's (Agent) parts hold "This week's sweep" — sweep_band_test.go:236: the replayed opening of turn 5 offers search
  status: killed
- D121: model replay rebuilds every opening with the band as it is now (the owner band), so a sweep turn replays without `search` and `fetch` and shows a difference no program change made
  kill_test: tests/loop/sweep_band_test.go TestWebReadsOnlyInTheSweep (the replayed openings: Loop.Opening of the owner's turn and of the sweep's)
  negative_check: seen red (2026-12-13, local go test, bandOf always the owner band, which live assembly and model replay both read) — sweep_band_test.go:41: the sweep's exchange ran search 0 times; the other (inBand always the sweep band) — sweep_band_test.go:33: an owner exchange ran search 1 times; no red on record with model replay alone reading the owner band
  status: open
- D122: a waiting draft of a tool no band holds (`mail_send`, `text_send`, `browser_send`) stays waiting after the update: it shows among the open items and the owner's word-for-word repeat would run it
  kill_test: tests/ops/pulled_test.go TestPulledSettledOnce (ops.Pulled at the new server's start, twice, on a v0.1.3 root as an approved deploy leaves it); tests/ops/v013_test.go TestV013SettledOnFirstStart; tests/acceptance A28 pulled_drafts_released_not_run (tests/demons/n.loop-D122.patch: Pulled not calling Loop.ReleasePulled)
  negative_check: seen red (2026-12-13, local go test, Loop.ReleasePulled releasing nothing) — pulled_test.go:37 (:53 as merged): start 1: 0 pulled drafts released, 1 kept waiting, 0 release events; the other (ReleasePulled keeping a draft whose tool is in the sweep band, fetch and search, which no owner message can run) — pulled_test.go:50 (:53 as merged): start 1: 3 pulled drafts released, 1 kept waiting, 3 release events; with tests/demons/n.loop-D122.patch applied (2026-12-14, local go test in a copy of the tree) — pulled_test.go:53: start 1: 0 pulled drafts released, 1 kept waiting, 0 release events; v013_test.go:223: pulled draft 1 is "waiting" after start 1; want released; A28's red (demons run 49192992574 at c9c4a63, amd64, job 151332440453; control `--- PASS: TestA28 (263.67s)`) — `--- FAIL: TestA28 (221.38s)`; pulled_drafts_released_not_run: v0.1.3 listed drafts [1 2 3] waiting (pulled [1 2 3]); after the update [1 2 3]; the pulled tools named in the thread 4 times after the update, 4 after the owner's word on them
  status: killed
- D123: the old store's waiting drafts are settled by the update before the new program serves, so a start that fails rolls back to a store whose drafts the older program can no longer run
  kill_test: tests/ops/pulled_test.go TestSettleWaitsForConfirmedStart (with run/previous present, Settle, the one caller of Pulled, settles nothing); tests/acceptance A28 rolled_back_to_v013 (tests/demons/n.loop-D123.patch: Install, right after keep(), opens the root's store with sql.Open, which runs no migration, and releases the waiting drafts of mail_send, text_send and browser_send before the new program serves; the UPDATE runs while v0.1.3 serves, under the store DSN's busy_timeout(10000), and whether v0.1.3 holds a write lock longer than that is not checked)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree, Settle without its os.Lstat(r.previous()) guard) — pulled_test.go:87: with run/previous present: settled true (<nil>); the mail draft "released", the mail key kept false, the browser profile kept false; A28's red (demons run 49192992574 at c9c4a63, amd64, job 151332440454; control `--- PASS: TestA28 (199.61s)`) — `--- FAIL: TestA28 (146.25s)`; rolled_back_to_v013: update from a release that cannot start: exit status 1 … the program this update replaced is back and serving (5f04db98…); then serving "v0.1.3" … replay --verify {OK:true Turns:17 Heard:54}; the token read true; drafts waiting [] (read true), the pulled [1 2 3]
  status: killed
- D124: a sheet an older program sealed with opener `wheel` or a `wheel` part no longer parses or renders, so it rebuilds otherwise than it was sealed
  kill_test: tests/store/wheel_test.go TestWheelTurnKept (a wheel turn sealed as v0.1.3's loop wrote it: Verify, the parse, and the sheet's and its inbound blocks' shas as v0.1.3 computed them at ef1d7d3)
  negative_check: seen red (2026-12-13, local go test, the PartWheel case taken out of assemble.InboundBlocks) — wheel_test.go:44: the wheel turn renders otherwise than v0.1.3 did: null
  status: killed
- D125: a held entry line is settled only by a message quoting it, so a door message, which carries no quote, can never settle one
  kill_test: tests/loop/door_test.go TestHeldLineSettledByRetrace
  negative_check: seen red (2026-12-13, local go test in a copy of the tree, entry lines settled by quote only: the retrace pass returning early) — door_test.go:332 as the lane reported it (the message is at :336 at 8a99215 and as merged): a door message retracing the first line: held [true true], want it settled
  status: killed
- D126: a job's turn carries the owner band whatever started it, so a sweep's `fetch` that outlasts an inbound finishes in a turn without `search` and `fetch`, and model replay of that turn shows a difference no program change made
  kill_test: tests/loop/sweep_band_test.go TestSweepJobKeepsTheSweepsBand (a sweep's read becomes job 1 as an owner message arrives; the turn its result opens is offered the web reads live and in its replayed opening, the owner's turn between is not)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree, bandOf reading core.Swept on the turn's own parts alone) — sweep_band_test.go:127: the replayed openings offer fetch: the owner's turn false, the sweep's job's turn false
  status: killed
- D127: the owner's last exchange is read as the newest owner message's row (ORDER BY id), so once a door message opens ahead of an older phone message, a later message's redo charges calls an owner message in between had already settled (TP-07)
  kill_test: tests/loop/door_test.go TestRedoSinceTheOwnersLastExchange
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at 2e326bc, ownerBefore reading `SELECT turn FROM owner_messages WHERE turn > 0 ORDER BY id DESC LIMIT 1`) — door_test.go:360 (as merged): a later phone message charged the door exchange's call, which the owner's message in between had settled: 1 redos [toolu_fixture_3]
  status: killed
- D128: a phone batch whose pause has passed opens whole, its messages that arrived after a waiting door message included, so that door call waits a whole exchange that arrived behind it
  kill_test: tests/loop/door_test.go TestMessagesOpenInArrivalOrder
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at 2e326bc, the phone batch not cut at the waiting door message) — door_test.go:417 (as merged): 2 turns, want 3
  status: killed
- D129: settling held lines reads every line still held, so each owner exchange grows with the nights whose lines the owner never answered (TP-08: no read before a reply scans the history)
  kill_test: tests/loop/entry_test.go TestHeldLinesSettleFlat (a thousand held lines on one store, a million on the other, one to an entry, laid more than a span before the newest entry; the message retracing the newest entry's line settles it)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at 5b1762d, settleLines reading `SELECT id, text FROM entry_lines WHERE settled_turn IS NULL`) — entry_test.go:148: an owner exchange settling held lines read 17564.0 pages at 1000000, past 3224.0 (1612.0 at 1000, times ln 1000000 / ln 1000)
  status: killed
- D130: a message retraces only the held lines laid within the span, so the newest entry's line, laid more than a span before the owner next writes, can be settled only by a quote
  kill_test: tests/loop/entry_test.go TestHeldLineReach
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at 5b1762d, settleLines reading `turn >= n-SleepTurns+1` alone) — entry_test.go:92: a message retracing the newest entry's line, laid more than 500 turns before it: held, want it settled
  status: killed
- D131: a message retraces only the newest entry's held lines, so a line of the entry before it, inside the span, can no longer be settled by retracing
  kill_test: tests/loop/entry_test.go TestHeldLineReach
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at 5b1762d, settleLines reading from the newest entry's turn alone) — entry_test.go:114: a message retracing a line of the entry before the newest, inside the span: held true (the newest's line held true), want it settled and the newest's held
  status: killed
- D132: the entry tool writes a line without its entry's turn, so no message's reach holds it and it is never settled by retracing
  kill_test: tests/loop/entry_test.go TestHeldLineReach (each line's turn is checked against its entry event's)
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at 5b1762d, the turn column nullable and the tool inserting (id, text)) — entry_test.go:80: the line "Dale quoted twelve inch culvert pipe for the north ditch" was written at turn -1 (-1 none), its entry at turn 1
  status: killed
- D133: after an inbound's exchange the loop waits for the next wake, so a second inbound queued while the loop was busy (the week's sweep behind a question code raised after one jump of the clock) waits out the idle ten minutes
  kill_test: tests/loop/again_test.go TestQueuedInboundWaitsNoWake
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at d5a580f with tests/demons/n.loop-D133.patch, and before the fix on the loop as 38fb4b2 has it) — again_test.go:39: three inbounds queued on one wake: the running loop sealed 2 turns, want each opened; in CI the unfixed loop left A26's sweep unopened in 3 of 6 reads of TestA26 at 38fb4b2 (server run 49205894819 arm64 jobs 151377114036 and 151377113973, demons run 49205894849 job 151374053504's control: sweep_band_only: 0 sweep exchanges, 0 requests)
  status: killed
- D134: messages a failed exchange left queued are asked again at once while another message waits, so a model that refuses every request is asked in a circle
  kill_test: tests/loop/again_test.go TestFailedExchangeAskedAgainOnlyAtAWake
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at d5a580f with tests/demons/n.loop-D134.patch, and before the fix on the loop as 38fb4b2 has it) — again_test.go:70: a model refusing every request, two door messages queued: 42 requests and 2 turns, want 1 requests (one a wake) and none sealed
  status: killed
- D135: only the waiters on a failed exchange's own messages are told, so a door call queued behind a message the model failed waits out its own bound
  kill_test: tests/loop/again_test.go TestWaiterBehindAFailedMessageIsTold
  negative_check: seen red (2026-12-14, local go test in a copy of the tree at d5a580f with tests/demons/n.loop-D135.patch) — again_test.go:108: a door message behind one the model refused: its waiter was told {From:0 To:0 Messages:[] Failed:<nil>} (context deadline exceeded), want the model's failure
  status: killed

## clauses
- [BINDING] origin: derived — every job goroutine the loop starts is counted, and Loop.Wait returns only once each has ended (a call's job when its result is recorded; a standing step's when it runs or its context ends); the test kit ends its context and waits on its live loop (one a Restart abandoned stands for a killed process) before the test's directory is removed (kill_test: tests/loop/jobs_test.go TestWaitEndsWithJobs)
- [BINDING] origin: derived — each request's B is read from its model's own budget row (the start when the model has none), capped at the model's context limit less the reply's room (Counter.Usable); the controller runs only as an exchange opens, before the fold, so every request of an exchange is sent under the B it opened with; an owner-opened exchange reads its first sheet's re-tells against the request the owner answered, with the model that read it (kill_test: tests/acceptance A15 budget_per_model; tests/assemble/own_b_test.go TestLoopReadsItsModelsB; tests/assemble/budget_test.go TestRetellInViewIsMissed)
- [BINDING] origin: derived — a sub-agent's reading part is at most half of what B leaves after the request it joins (the strata fill's "half of the rest"); a dropped reading takes every thinking block with it, since the provider binds thinking to an unchanged history (kill_test: tests/loop/sub_test.go TestSubAgentDropsOldest)
- [BINDING] origin: derived — rows a lookup returns that run longer than half of what B leaves after the request are read by a sub-agent with the open loops and kept orders; its notes are the reading, still heard (kill_test: tests/loop/sub_test.go TestLongLookupReadBySubAgent)
- [BINDING] origin: derived — "another inbound" is an owner message or queued inbound, not yet taken, newer than the newest of each when the exchange opened; the call that became a job is answered in its own exchange by a reading naming the job, and only the job's result settles it, in the turn its id opens, sealed with the opener of the exchange that started it and carrying its reading's exit code and marks (kill_test: tests/loop/jobs_test.go TestJobKeepsMarks, TestJobSettledByItsResult)
- [BINDING] origin: derived — a step with standing is a job from its announcement; any owner message after the announcing event stops it; a restart resumes a job still in its window and reports one that was running as interrupted by its id (kill_test: tests/loop/jobs_test.go TestStopWindowDoesNotBlock, TestJobInterruptedNotRerun)
- [BINDING] origin: derived — TP-02 step 11: the harness runs the sealed call; a sub-agent holding no tools reads its output when the tool's runs' median raw reading runs longer than the median line (the cold-start prior until G001's refit) or the tool has no runs yet; its notes are the reading, with the run's exit code, class and outside mark; the harness's own record calls (tools.Record) and readings already a sub-agent's summary (tools.Result.Summary) are never read again; a sub-agent that writes nothing leaves the output as it is (kill_test: tests/loop/threshold_test.go TestSubAgentThreshold)
- [BINDING] origin: derived — TP-02 step 11's reader of a call's output has the call, its input whole, as its task beside the output it reads (D36) (kill_test: tests/tools/omi_test.go TestOmiQuestionReadsSkillAndLiveState)
- [BINDING] origin: derived — TP-07: a success closes the open redlines of its own step and every open redline whose failed call it retraces in at least FollowedShare of the call's information, counted as covering counts it (shared labels; a lone shared word is no retrace; never a slot class) (kill_test: tests/loop/redline_test.go TestRedlineClosedByRetrace)
- [BINDING] origin: derived — TP-11 clock windows: until a step's runs span two weeks a window is the same time of day within ClockWindow, a period a page day; from then the same weekday within ClockWindow, a period that weekday's page day; the same date within ClockDateWindow, a period a month, is the window where its best window's (k+1)/(n+2) beats the other kind's best; each opens at a past run's time on the page day its period falls on, once (kill_test: tests/loop/clock_week_test.go TestClockWeekdayWindow, TestClockDateWindow; tests/loop/clock_test.go TestClockFromTwoAsks)
- [BINDING] origin: derived — a kept order with a time opens one turn (opener order) once the clock reaches its due time less the owner's usual time to answer; clock_opened records it under "order <id>" and its due time (kill_test: tests/loop/order_test.go TestTimedOrderOpensTurn)
- [BINDING] origin: derived — TP-07, TP-02 step 2: the agent's next move is the first sheet of the exchange an owner message opened; each of its calls whose step (core.Step) the newest call of that step sent since the owner's last message called with other arguments (canonical JSON) makes that newest call (when it is a repeat the circuit breaker held, the call it was held against, and nothing when the repeat keeps no record of one) count as failed, charged once (calls.redone): an outcome of kind redo charged to its wording, which the budget controller counts with failures (TP-06); a drafted call so redone is a changed draft: it failed and its step's tally counts it, the outcome and the tally written by the one settlement; a drafted call whose draft is no longer waiting (released past its line) is settled by nothing after: no outcome, no tally (G190's released-and-redone draft, read one way); a run so redone loses its step's standing at once (TP-03 standing); a word-for-word repeat is no redo, and a call written in a turn overheard words opened gets no outcome and keeps its standing (TP-06, TP-T7), though a draft of it so redone is still settled changed (kill_test: tests/loop/redo_test.go TestRedoCountsAsFailed, TestOverheardCallNotRedone, TestChangedDraftFailed, TestOverheardDraftChanged; tests/loop/late_test.go TestReleasedDraftRedone; tests/loop/held_test.go TestHeldRepeatRedoesTheCallItHeld, TestHeldRepeatWithNoRecordRedoesNothing; tests/loop/jobs_test.go TestHeldRepeatOfAJobRedoesItsCall, TestRedoneCallIsChargedOnce)
- [BINDING] origin: derived — TP-07 draft tally: every draft shown counts in its step's tally, the step's first included; a draft is settled once, its state and its tally in one transaction, under the drafts row's own step: run as drafted counts as_drafted; changed (a redo) counts changed, state failed; turned down counts turned_down, state declined, and is a failure of kind draft charged to its call's wording, except for a draft written in a turn overheard words opened (TP-06, TP-T7) (kill_test: tests/loop/tally_test.go TestDraftTally)
- [BINDING] origin: derived — TP-07 owner-side closing: once the first sheet of an exchange an owner message opened is sealed and indexed, an open question, or a waiting draft (a draft is a question), closes when the owner's words retrace at least FollowedShare of it, the share at which a success closes a failure, read in labels (a draft against its call as written); a reply that retraces none of them and runs shorter than the median line (MedianLineWords, the reading what followed takes of a reply too short to match) closes instead the newest of those open as it arrived, all those the newest sheet holding any showed, read once the exchange's release has run: a loop past its line is released, never answered by an unrelated short reply (questions and drafts share the question pool's line and the newest is the youngest, so when the newest was released every older one was too, and closing a closed loop closes nothing: a question already closed gives no sample and no second closed item, D66); a short reply that retraces a loop closes what it retraces, never the newest instead (G188, D67); and a draft the agent's next move ran as drafted or changed is still the newest one the reply answered, so a short approval answers no older question; a question so closed is resolved at the reply's sheet and its item closed, and is a sample of the question pool only when the reply is the phone's: one closed by a door message is closed but gives no sample (G300, D115, D116); a draft so closed that the exchange neither runs nor changes is turned down as the exchange ends; no landing's turn closes either, and besides the owner's reply only the held-loop release closes them, unsettled, and, for a waiting draft, the agent drafting the same call again (read canonically, as a repeat is), which supersedes it: closed with no outcome, no tally and no settled turn, its new state sent on a draft event as the release sends released, so the app's thread closes it, while a waiting draft of another call of the tool stays waiting (makeDraft, G202, D70-D74) (kill_test: tests/loop/question_test.go TestQuestionClosedByReply; tests/loop/tally_test.go TestDraftTally; tests/loop/held_test.go TestHeldDraftReleased; tests/loop/late_test.go TestShortApprovalAnswersItsDraft; tests/loop/released_test.go TestReleasedQuestionClosedOnce; tests/loop/supersede_test.go TestRedraftSupersedes)
- [BINDING] origin: derived — TP-05 idle re-rank: as an exchange opens, after the re-tell view is read and before the fold, when the newest sheet is older than CacheLong (the strata breakpoints' hour), both strata are re-ranked from the pools they hold (Assembler.Rebuild) at the B the exchange opens with, one step up and the turn clock; nothing folds; within the hour the bands stay frozen (kill_test: tests/loop/idle_test.go TestIdleReRank)
- [BINDING] origin: derived — AG-08 replay: each sheet is sealed with what its request carried besides its own inbound (turns.bands: each strata band's sha256 and how many tail sheets came before it), so Loop.Opening rebuilds an opening's bands, tail and inbound as the owner lived them whatever rebuilt the bands (a fold, an idle re-rank, a ceiling's fold), and, for an opening sealed with them, its spotlight, its readings' cuts and its tool band from the blobs turns.bands names, so Loop.Lived rebuilds the request byte for byte to the sha kept at seal (n.ops D41 to D43 hold it); an opening sealed before that record carries no spotlight and its readings go whole; a turn sealed before the bands record was kept is read from the bands rows a fold at or before it wrote, and the tail since that fold (D47) (kill_test: tests/loop/idle_test.go TestReplayAfterIdleReRank)
- [BINDING] origin: derived — TP-07 release: as the ledger settles each round, a redline open longer than any redline of its step has stayed open, or a question longer than any question has, is closed at the newest sheet, and a released question's item closes; a waiting draft (a draft is a question) shown longer ago than any question has stayed open is released on the question pool's line, closed unsettled: state released, a draft event of that state, no outcome, no tally, and its bytes never run, since only a waiting draft runs (D48); in an exchange an owner message opened the release of questions and drafts reads the owner's reply first: it runs once the reply's retraces have closed what they close, the agent's next move has run as drafted or changed the drafts it settles, and that move's readings are settled (the next round's ledger), or as the exchange ends when that move made no call; the drafts the reply closed are kept from it until the exchange's end settles them (G190); redlines, which no reply closes, are released at round 0 whoever opened the exchange; how long a loop stayed open is wall time from the turn that opened it to the turn a success, retrace or answer closed it, and for a draft the owner settles (run as drafted, changed, turned down) from its showing to the turn that settled it, a sample of the question pool written with the settlement; kept per pool (a redline's step; every question) in the settings row "loop_held <pool>" as a count and the longest; releases and newer readings add no sample; until a pool has ColdStart samples the line is LoopHeld (a day); kept orders are never released; nothing is released while no turn is taken (kill_test: tests/loop/held_test.go TestHeldLoopReleased, TestHeldLineFitsItsStep, TestHeldDraftReleased, TestHeldDraftReleasedOnLearnedLine; tests/loop/late_test.go TestLateReplyRead, TestRedlineReleasedAsOwnerWrites)
- [BINDING] origin: derived — TP-08 flat passes: an idle pass of the loop (the clock's tick, kept orders' tick, the next inbound), a standing step's stop window as it wakes, a turn that drafts a call, and a turn whose keep answers an order read the same few pages however many owner messages the loop has answered or drafts it has shown (TP-T16's 1K and 1M, counted in pages as tests/store counts them): the owner's messages not yet taken come off owner_messages_untaken (turn IS NULL), whether the owner answered a clock turn's run off the messages received in the day after it (owner_messages_received), whether the owner wrote in a stop window off the messages received after the event that announced its call (owner_messages_event, an EXISTS), a call's waiting draft, the waiting draft of the same call it supersedes and the waiting drafts the owner's reply and the release read off drafts_waiting (state 'waiting'); the owner's usual gap is one settings row; a keep's words are the owner's when an owner message the loop holds in its tail (the open exchange's among them) or an order kept in the owner's words holds them, the orders off loops(kind) WHERE closed_turn IS NULL (D64); a call that becomes a job takes the next job's number off the end of the jobs (they are numbered as they start and never removed), whatever their count (D102) (kill_test: tests/loop/flat_test.go TestIdlePassFlat, TestStopWindowFlat, TestDraftFlat, TestJobStartFlat; tests/loop/keep_test.go TestKeepFlat)
- [BINDING] origin: derived — TP-07 kept orders: a keep keeps, releases or names a voice only with words that are the owner's, read as the flat-passes clause says; words in no owner message the loop holds and no kept order keep nothing; a release points at a kept order's words again, whether or not the message that gave it is still in the tail (D65) (kill_test: tests/loop/keep_test.go TestKeepPointsAtOwnersWords)
- [BINDING] origin: derived — TP-08 sleep pass, G197: the owner's usual gap between messages is the upper median of one sample per phone message taken at a turn (turn > 0; an owner message whose device is a row of `devices`, a door's message told apart by the `doors` table and taking no sample, G300, D114): the gap to the owner's next message when that one came before the answer existed (gathered into the same turn, or received before that turn's at: the seal of the exchange's first sheet, which owner_messages.turn names, the earliest moment the owner could see any of the answer), else 0; refit by the loop's own part of the sleep pass (Loop.SleepPass, before the other nodes' Sleep, idle SleepIdle or every SleepTurns turns) into the settings row "usual_gap" as the count of samples and their median; every pass reads that row, the cold start's minute until it holds ColdStart samples; a fit of 0 opens the turn at the next step (kill_test: tests/loop/flat_test.go TestUsualGapRefit, TestUsualGapSingleMessages, TestUsualGapFollowedWhileAnswering, TestRunSleepsWhenIdle)
- [BINDING] origin: derived — Parameter schedule, cold start; TP-08: the owner's usual time to answer the agent (Loop.window, Loop.Usual: a standing step's stop window, a kept order's lead, the models' retry window, the feeds' pacing) is the cold start's prior, one minute, until TP-08's fit of the time to answer is built; it never reads the usual gap's fit, so a fit of 0 leaves each of them the minute (kill_test: tests/loop/flat_test.go TestUsualGapSingleMessages; tests/loop/standing_test.go TestStandingRunsAfterWindow; tests/loop/order_test.go TestTimedOrderOpensTurn)
- [BINDING] origin: derived — the loop is the grammar's outside writer of stand-ins: the model picked for the stand_in role is shown one word; the owner's words new to the thread are written as the exchange opens, before the lamp reads the cue; open loops' words after the exchange, one writer at a time; with no stand-in model, rows wait unwritten (kill_test: tests/loop/standin_test.go TestStandInShownOnlyTheWord, TestStandInsForOpenLoops)
- [BINDING] origin: derived — G124 the reply's room: B and the ceiling cap what is sent, never the reply; a main-loop request (and a replayed opening, a stand-in's) gives its reply max_tokens = the context limit (the budget ceiling while it is unknown) less its count, within the model's output cap (Counter.MaxTokens); a request may count at most the budget ceiling less the room the model's replies take, never past the context limit less that room (Counter.Ceiling), so a request within it leaves its reply at least that room; a sub-agent's reply has the least of what B leaves and that room (kill_test: tests/loop/room_test.go TestReplyRoomWithinCap; tests/assemble/budget_test.go TestExchangeAtCeilingFolds)
- [BINDING] origin: derived — TP-T4, TP-08, TP-02 step 1, G106: an exchange the owner's messages opened whose inbound on its own (tool list, system rules and the inbound as filled to the line, with no strata, tail or spotlight) passes every route's ceiling (Loop.call's errCeiling and Loop.alone) takes those messages at turn 0, answered by no turn, each row's words kept as received; the turn fails once with the "model" step past the ceiling, which the thread draws, and the next message is answered alone; turn 0 is no turn: what the owner's next message settles runs from the last turn an owner's message opened (ownerBefore reads turn > 0), and a message at turn 0 is no sample of the usual gap (kill_test: tests/loop/ceiling_test.go TestOwnerWordsPastCeilingFailOnce, TestRefusedMessageAnsweredByNoTurn)
- [BINDING] origin: derived — AG-02 fallback against TP-T4: Loop.call's error names a route's failure other than past its ceiling when one failed so (an outage is no ceiling), and is errCeiling only when the first route refused past its own ceiling; any failure but the inbound alone past every route's ceiling leaves the owner's messages untaken, asked again at the next pass, so a message the first route can take is answered once it is back (kill_test: tests/loop/ceiling_test.go TestOutageWithSmallFallbackKeepsMessage)
- [BINDING] origin: derived — TP-05 against TP-T4: an opening past every route's ceiling only because of what came before it (the newest sheet, which never folds) takes nothing at turn 0; the messages stay untaken and kept, each pass fails with the "model" step past the ceiling, and a route that can take the opening answers them all in one turn (kill_test: tests/loop/ceiling_test.go TestNewestSheetPastCeilingKeepsMessages)
- [BINDING] origin: derived — a 400 that teaches the counter something (Counter.Refused: a named limit, the model's own count of the request, an output cap) is saved and the same route asked again once, the retry counted at no less than the model's own count; otherwise the next route takes it (kill_test: tests/loop/room_test.go TestUnlistedCapLearned, TestOverflowTeachesNamedLimit)
- [BINDING] origin: derived — each usage report is read beside the exchange's previous report for the same model (Loop.reports, emptied as each exchange opens), so a runtime that truncates teaches its limit (kill_test: tests/loop/room_test.go TestTruncatingRuntimeTeachesLimit)
- [BINDING] origin: specified — TP-07 tool results, TP-02 step 2, Parameter schedule (cold start, clock turn's rule): a tool's result settles its call by the signals its step has learned mean failure: its signals are its exit code when not 0 ("exit N") and each of its own distinct words as grammar.Words reads them (for a reading a sub-agent read, the raw output the harness kept of each command, sub_readings, never the harness's framing or the notes); a signal fails a step once (k+1)/(n+2) > ½, strictly, over the step's own readings carrying it (n) and those of them that came before the step being redone (k), once the step has ColdStart of them; until then the signal's counts across all steps stand in, once they hold ColdStart; until then nothing is taught, and an exit status other than 0 is failure (POSIX exit status) while a word fails nothing; a reading fails when any signal does; the verdict is the outcome charged to the call's wording (so the strike line, the signature check, standing and the budget's CUSUM read it), the redline written or the redlines closed, and the call's state, done or failed (what followed reads it; how it reads the other states a call can stand in is n.recall's); a call whose reading passed is no failure for its word-for-word repeat to be held against (kill_test: tests/loop/signals_test.go TestUnredoneExitStopsFailing, TestRedoneSignalsFail, TestHalfRedoneIsNoFailure, TestExploringRedoesNothing, TestStepOwnCountsDecide; tests/acceptance A04)
- [BINDING] origin: derived — TP-07 "has come before that step being redone", read with TP-07's one redo: a settled reading's step is redone when the owner's next message leads the agent to run the same step (core.Step) with other arguments (canonical JSON; a word-for-word repeat is no redo), the reading's call being the newest of its step since the owner's last message (redos), or, when that newest is a word-for-word repeat the circuit breaker held (it ran nothing), the call it was held against, whenever that call was sent: the hold keeps it on the repeat's call (calls.held_turn, held_id, migration 17), and a held repeat with no such record redoes nothing; a call is charged its redo once, whichever of the owner's messages leads to it first (calls.redone, migration 17): one redone while its job ran is reached again from the repeat held against it once the job has failed, and is then credited what its reading has since taught and charged nothing more; the agent's own next calls of the step, in the move that read the reading or after, are no redo, so a step worked through call by call (grep after grep) teaches nothing of failure; each signal's n counts a reading once, as the agent's move after it is known, and the reading's call records it in the same transaction (calls.taught 1, migration 16); k credits only a reading so recorded, whatever the redone call's state (done, failed, or interrupted, as a call or a job the server stopped while it ran, AG-06), once, moving its record to 2 in the transaction that adds to k, so k counts readings n counted and never passes n whatever the signal's history (no path counts one reading twice or reaches a counted reading's redo twice, so those two once-records hold by structure: a mutant dropping either, never moving the record to 2 or counting without the 0-to-1 move, survives every test as an equivalent mutant); the reading credited is the one learn counted: a job's result for a call that became a job, else the next sheet's; counts live in signals(step, signal) by key, the empty step holding the counts across all steps, so settling, learning and crediting a redo read and write two rows per signal however long the history, and a turn that settles a reading and a turn that credits one on a redo each read the same few pages whatever the signals table holds, never a walk of it, once or once per word, and whatever the jobs table holds, a call's job being found by the call (jobs_call, migration 17) (TP-08); a reading read in a move made with heard rows in view (a turn a landing opened, a lookup's rows in the exchange) counts in neither n nor k, so overheard words cannot teach a step's failures away (TP-T7) (kill_test: tests/loop/signals_test.go TestSettleFlat, TestHeardMoveTeachesNothing, TestExploringRedoesNothing, TestHalfRedoneIsNoFailure, TestRedoneNeverPastReadings, TestUnredoneExitStopsFailing; tests/loop/held_test.go TestHeldLineFitsItsStep, TestHeldRepeatRedoesTheCallItHeld, TestHeldRepeatWithNoRecordRedoesNothing; tests/loop/jobs_test.go TestRedoneJobCreditsItsResult, TestHeldRepeatOfAJobRedoesItsCall, TestRedoneCallIsChargedOnce; tests/loop/interrupt_test.go TestInterruptedRedoneCredits)
- [ADVISORY] origin: derived — acceptance as run with the owner's reply closing questions and drafts, the full draft tally and the idle re-rank (2026-12-02, local amd64, fresh plebian-sysd:22.04 boxes, the release artifact built in plebian-setup-build:22.04 from 0df2f58; cores shared with other agents' builds, so durations are noisy): A03, A04, A14, A15 green; A02, A05–A09, A11, A13, A16–A18, A20 green; A01 green in a box holding poppler-utils as CI's hosts do (without it the install's apt pulls poppler's libraries, which A01 counts as writes outside the root); A10's draft assertions green (draft_is_whole_message, declined_sends_nothing, approved_sends_shown_bytes_once), text_landed and google_password_nowhere red for want of the browser bundle in the box; A12 and A19 not run (browser bundle, live key). A14 was red at 3d7b51e (CI run 46782762354, job 143126785881: announced, ran_after_window, not_before_window, drafted_with_outside_words)
- [ADVISORY] origin: derived — acceptance as run with each turn's replay record, the release of drafts and the held requests' unblamed failure (2026-12-02, local amd64, fresh plebian-sysd:22.04 boxes, the release artifact built in plebian-setup-build:22.04 from 944d073; shared cores): A03 (10.5 s), A14 (6.7 s), A04 (3.3 s), A15 (5.5 s), A02 and A08 green; A10's draft assertions green (draft_is_whole_message, declined_sends_nothing, approved_sends_shown_bytes_once, also mail_landed, calendar_landed, pdf_answered, pdf_as_outside_words), text_landed and google_password_nowhere red for want of the browser bundle in the box, as on 0df2f58
- [ADVISORY] origin: derived — acceptance as run with flat idle passes, the sleep pass's usual gap and the release reading the owner's reply first (2026-12-02, local amd64, fresh plebian-sysd:22.04 boxes, the release artifact built in plebian-setup-build:22.04 from c9ebf84; shared cores): A03 (12.9 s), A14 (5.2 s), A04 (2.8 s), A15 (5.4 s) green; A02, A07, A08, A13, A16 green; A10's draft assertions green (draft_is_whole_message, declined_sends_nothing, approved_sends_shown_bytes_once, also mail_landed, calendar_landed, pdf_answered, pdf_as_outside_words), text_landed and google_password_nowhere red for want of the browser bundle in the box, as on 944d073
- [ADVISORY] origin: derived — acceptance as run with a short approval answering its own draft, redlines released as the owner writes and a standing step's stop window off an index (2026-12-02, local amd64, fresh plebian-sysd:22.04 boxes, the release artifact built in plebian-setup-build:22.04 from a744ff1; shared cores, a full go test and TP-T17 running beside): A03 (10.3 s), A14 (5.0 s), A04 (2.2 s), A15 (6.3 s) green, 31 assertions true, none false; A02, A07, A08, A13, A16 green; A10's draft assertions green (draft_is_whole_message, declined_sends_nothing, approved_sends_shown_bytes_once, also version_is_commit, mail_landed, calendar_landed, pdf_answered, pdf_as_outside_words), text_landed and google_password_nowhere red for want of the browser bundle in the box, as on c9ebf84
- [ADVISORY] origin: derived — TP-T17 as run on 0df2f58 (2026-12-02, local amd64, shared cores): the synthetic year (19,825 owner messages, 116 probes, 84 tellings; both lives at B = 32K): tracer paper 9 re-tells and 11 repeats of a struck step in 196 calls (20,189 turns), the plain window 68 and 70 in 255 (20,307 turns), 47.5 min for both lives; the same counts to the turn as CI at 3d7b51e (memory run 46782758889, jobs 143124891332 amd64 and 143124891701 arm64): the year's agent calls only run, never ask, so no reply closes a question, and the re-rank at each day break moved neither count; again on 944d073 (2026-12-02, local amd64, shared cores, a copy of the head; each turn's replay record and the release of drafts in): the same counts to the turn, 53.8 min for both lives
- [ADVISORY] origin: derived — TP-T17 as run on c9ebf84 (2026-12-02, local amd64, shared cores; flat idle passes, the sleep pass's usual gap, the release reading the owner's reply first): passed; tracer paper 2 re-tells and 0 repeats of a struck step in 185 calls (20,171 turns), the plain window 68 and 70 in 255 (20,307 turns), 55.4 min for both lives: the counts n.recall records for the cover's reach (c5644a1, again on 57127e8), merged at 8579505 before this node's base 32a2d0f, so unchanged by these changes; the 9 and 11 in 196 of the runs on 0df2f58 and 944d073 and of CI at 3d7b51e predate that merge; again on a744ff1 (2026-12-02, local amd64, shared cores; redlines released at round 0 whoever opened the exchange, a short approval answering its own draft): passed, the same counts to the turn (tracer paper 20,171 turns, 2 and 0 in 185 calls; the plain window 20,307 turns, 68 and 70 in 255), 52.6 min for both lives
- [BINDING] origin: derived — G308, arrival order: among the owner messages ready, they open in the order they arrived (by row): a door message is ready at once and opens alone, ahead of a phone batch still in its pause; a phone batch whose pause has passed opens with only its messages older than the oldest waiting door message, those after it opening after it; once an exchange opens, whatever still waits is looked at again at once, so a door message queued behind another waits no pause of the phone's (D113, D128) (kill_test: tests/loop/door_test.go TestDoorMessageOpensAlone, TestQueuedDoorMessageWaitsNoPause, TestMessagesOpenInArrivalOrder)
- [BINDING] origin: derived — TP-07, read with G308's order: the owner's last exchange, since which a message settles what was sent, is the newest turn any owner message was taken at (MAX(turn) of owner_messages), never the newest row, since rows are not taken in the order they were written (D127) (kill_test: tests/loop/door_test.go TestRedoSinceTheOwnersLastExchange)
- [BINDING] origin: derived — TP-09 held lines, read with TP-01's reach and TP-08 (G335): the held lines an owner message can retrace are read as one range of entry_lines(turn), from the older of the span's start (the message's turn less SleepTurns, plus one) and the newest entry's turn, so the read does not grow with the lines held outside that reach; a quote settles its line by id whatever its age; the entry tool writes each line with its entry event's turn (kill_test: tests/loop/entry_test.go TestHeldLinesSettleFlat, TestHeldLineReach)
- [BINDING] origin: derived — AG-01: after an exchange it opened the loop looks again at once, so every queued message and inbound opens in turn with no further arrival (the wake holds one arrival, a step opens one exchange); an exchange that left its owner messages queued (a failure before its first sheet) is the exception: they are asked again at the next arrival, and every waiter on a message queued behind them is told of that failure (kill_test: tests/loop/again_test.go TestQueuedInboundWaitsNoWake, TestFailedExchangeAskedAgainOnlyAtAWake, TestWaiterBehindAFailedMessageIsTold)

## open gaps
- G012 — sub-agent model default
- G224 — the redo a tool result's signals are counted against is the owner-led one alone
- G225 — a non-zero exit is failure until a signal has the cold start's readings
- G226 — the model reads before the inbound is written (TP-02 step order)
- G232 — a word's count across all steps fails a new step's exit-0 reading
- G234 — whether a reading taught its step is kept on its call (calls.taught)
- G236 — a reading's settle cost grows with its distinct words; no cap
- G239 — a redo's credit reads the reading again where the settle found it
- G240 — a redo's once-record and its charge are separate writes; a call redone before the record existed
- G241 — demons.yml's kill step passes on any red (D63's red on a runner)
- G244 — kept times differ in width; compared as text they misorder within a second
- G263 — an owner message whose words alone pass every route's ceiling is taken at turn 0, answered by no turn
- G264 — an opening past the ceiling only by the newest sheet waits untaken for a larger route
- G278 — the owner's time to answer is not fitted: the stop window, leads, the retry window and the feeds' pacing use the cold start's minute
- G295 — Claude's 240 s per tool call: the exchange is never cut to fit
- G298 — nothing reachable from the agent changes anything outside the box; bands by inbound kind
- G299 — standing keeps its rule and has no surface
- G300 — what is fitted to the owner's writing reads the phone only
- G306 — the store an older release left
- G308 — door messages are never gathered; arrival order
- G335 — which held entry lines an owner message settles by retracing
- G340 — the tool name on the step emitted for a failure that emitted none
- G341 — a late wait on a row the ceiling refused gets generic text
