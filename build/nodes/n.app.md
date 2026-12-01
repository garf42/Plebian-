# node: n.app

spec: PL-01 … PL-09 (what the app does); `docs/design/conventions.md` (how it looks and moves: the owner's contract), with `docs/design/reference/` holding every value

## assume
[BINDING] origin: specified
- in: n.app_device — audio frames, offline files, button events, battery, firmware revision
- in: n.api — projections, the event stream, pairing, signed-action endpoints
- in: src.owner — taps, typing, keyboard voice input, fingerprint

## guarantee
[BINDING] origin: specified
- out: screens Chat, Journal (days, taps, search), Tasks, Omi (with pendant pairing), Settings (proposals, model, pair, feeds, system, spend), Day page with its taps, Heard day, Cart (a browser draft's full view), Archive (decided proposals), Browser live view, Pair (first run) — each rendering only what the API returns; owner messages; taps and notes; signed admin actions; wheel input; the server's offline-file acknowledgements, passed to the device layer
- every control on every screen does what its label says against the real API; no screen is a placeholder
- the app's own strings are labels, names, times, counts and statuses: no hints, captions, instructions or empty-state sentences on any screen
- nothing in the conversation sends fixed words: drafts, questions, claims, heard lines and taps are answered by the owner typing; discussing quotes the item into the composer in its own colour
- what waits on the owner's word is drawn open and what is settled closed: a held entry line is a claim, a yellow bubble read "heard · speaker"; a heard line is blue, a bubble until its row is settled and a square after; settling sweeps the new colour in and morphs the corners over T
- taps render as vivid marks; the ribbon shows talk density by the hour as hatched bars and the taps on it
- the look follows `docs/design/conventions.md`, read from one set of tokens (grid, colour meanings, the face's four roles, the cushion shapes, the tuned settings) and the lit floor and slabs of the scene's light; the status sweep and corner morph, grow, pop-in, the nav pill and back run on their events with T from the tuned settings; with reduced motion each becomes a fade
- every control has a TalkBack label with its actions: a circle's names its action and its object, any other control is read by its words; text follows the system font size
- messages and audio queue while the server is unreachable and send in order when it returns
- setup (Server, Pair, Model, Omi, Mail, Calendar, Texts, Storage, Backups, Updates) lives in Settings and on the Omi page, each showing its status and taking its action; only Server, Pair and Model are required
- every message the agent starts raises an Android notification through the service's own server link (no push service); tapping it opens chat at that message
- the APK installs on Android 10 and later (the first to give a foreground service the connected-device type its Omi and server links run under); the font is bundled with its licence and log

## oracle
type: relational
risk: semantic
fixtures: Flutter integration tests on an emulator against the server under test with the fixture provider; screenshots of every screen attached to the CI run for review

## metamorphic relations
[BINDING] origin: specified
- MR-1: the same store rendered twice ⇒ identical widget trees
- MR-2: system font scale raised ⇒ no text clipped; every control still reachable

## demons
- D1: a screen whose buttons do nothing (a record button that captures no audio)
  kill_test: app/test/app/test_every_control_has_effect_test.dart
  negative_check: seen red (2026-12-01, flutter test, the kill test opening every section, tap and form first and typing into every field that has its own circle, with a proposal's deny circle emptied) — Settings, open: control "Deny: The transcriber labels speakers differently." changed nothing
  status: killed
- D2: a draft card with a Send button that posts fixed words
  kill_test: app/test/app/test_no_canned_replies_test.dart
  negative_check: seen red (2026-12-01, flutter test, the kill test over chat, the cart page, tasks, taps, search, the day, heard and archive pages, with the cart page's discuss circle sending fixed words) — Cart: "Discuss: lumberyard.example/cart" sent a message the owner did not type
  status: killed
- D3: what waits on the owner's word drawn like what is settled (a held line or an open heard line as a closed square)
  kill_test: app/test/app/test_heard_styling_test.dart
  negative_check: seen red (2026-12-01, flutter test, the kill test with an open heard line drawn closed) — a heard line waiting on the owner stays open: Expected: true / Actual: <false>
  status: killed
- D4: a message the agent starts waits silently in the thread while the app is closed
  kill_test: app/test/app/test_notification_with_app_closed_test.dart
  negative_check: seen red (2026-11-27, flutter test, reported by the app agent) — Expected: ['42'] / Actual: MappedListIterable<Map<String, dynamic>, dynamic>:[]
  status: killed
- D5: an empty screen or section shows a sentence about what will appear there, or a hint about how to use it
  kill_test: app/test/app/test_no_explanatory_strings_test.dart
  negative_check: seen red (2026-12-01, flutter test, the redesign's kill test with an empty-state sentence on Tasks) — Actual: ['lib/ui/tasks.dart: "Nothing waits on you yet."']
  status: killed

## clauses
(none yet)

## open gaps
- G009 — Android developer verification registration
