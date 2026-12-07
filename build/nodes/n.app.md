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
- the look follows `docs/design/conventions.md`, read from one set of tokens (grid, colour meanings, the face's four roles, the cushion shapes, the tuned settings) and the scene's light: the lit floor; every glass box on a page a tower casting its coloured, pixelated shadow through the reference's own shader; the light through the walls of every box (nested ones too) and every slab, blocked by neighbouring towers; the scene reads the clock every 30 s and every frame while the day cycles, and asks for no frame otherwise
- the tuned settings are the design reference's own defaults (App.dc.html data-props), the day cycle on as there: a day in 48 s from 05:00; at noon the floor carries the towers' tinted shadows, drawn pixel for pixel as the reference's WebGL draws them; no frame while the app is off screen, and a cycling frame redraws only the light and the shadows
- every glass box is a body: a page left is blown off by the wind in the direction of travel while the page arrived at curls in like curling stones and rests exactly home; a box on both pages glides; a new item launches from where it was made; a grow bubble's height animates with what is below reflowing; a decided item slides into its door; bodies in the wind collide with what stands; the status sweep and corner morph, pop-in, the nav pill and back run on their events; all with T from the tuned settings; with reduced motion no box leaves its place and pages fade
- every control has a TalkBack label with its actions: a circle's names its action and its object, any other control is read by its words; text follows the system font size
- messages and audio queue while the server is unreachable and send in order when it returns
- setup (Server, Pair, Model, Omi, Mail, Calendar, Texts, Storage, Backups, Updates) lives in Settings and on the Omi page, each showing its status and taking its action; only Server, Pair and Model are required
- every message the agent starts raises an Android notification through the service's own server link (no push service); tapping it opens chat at that message
- the APK installs on Android 10 and later (the first to give a foreground service the connected-device type its Omi and server links run under); the font is bundled with its licence and log

## oracle
type: relational
risk: semantic
fixtures: the seam drivers (app/test/seams) on the host and Flutter integration tests on an emulator, both against the server under test built from the same commit with the fixture provider (tests/seams/serve.sh); screenshots of every screen attached to the CI run for review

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

- D6: a box drawn flat, outside the light (a box casting no shadow, a box or slab not lit through its walls)
  kill_test: app/test/app/test_every_box_lit_test.dart
  negative_check: seen red (2026-12-01, flutter test, with the vivid fields left out of the shadow pass) — Journal: days: "journal:find at Rect.fromLTRB(132.4, 68.0, 397.4, 116.0) casts no shadow"; seen red (2026-12-01, flutter test, with nested boxes left unlit) — Chat: "yellow (nested) at Rect.fromLTRB(101.7, 740.3, 386.4, 797.3) is not lit through its walls"
  status: killed
- D7: a screen that teleports (pages swapped without wind or curling stones, a box on two pages jumping, a new item appearing from nowhere, a grow bubble jumping to its height, a decided item vanishing, boxes passing through each other, boxes moving under reduced motion)
  kill_test: app/test/app/test_boxes_move_as_bodies_test.dart; app/test/app/engine_parity_test.dart (contact in the physics step)
  negative_check: seen red (2026-12-01, flutter test, each demon installed alone in lib/ui/stage.dart, lib/ui/admin.dart or lib/ui/motion.dart) — no wind: "going up the ranking…" (a chat box not in the wind); no stones: "going up the ranking…" (a settings box not past the right edge); reduced motion ignored: "with reduced motion no box is ever drawn away from its place"; no launch: "a sent message leaves the composer and glides into place"; no twin: "a box on both pages glides from where it stood…"; no grow: "a grow bubble's height animates and the boxes below reflow with it, both ways"; consume skipped: "a decided proposal slides into the door and fades…"; no contact: "nothing passes through anything: a box thrown at one standing bounces off it" (frame 0)
  status: killed
- D8: a light frozen at the moment the app opened (the clock never read again, the day cycle standing still)
  kill_test: app/test/app/test_scene_ticks_test.dart
  negative_check: seen red (2026-12-01, flutter test) — the 30 s tick removed: "the tuned scene keeps its light between ticks and takes the clock every 30 s"; the cycle frozen: "with the day cycle on, the sun moves every frame"
  status: killed
- D9: shadows drawn by a shader that has drifted from the reference's
  kill_test: app/test/app/engine_parity_test.dart ("the shader is the reference's, changed only where Flutter needs it"), with the light's, the shadow pass's uniforms', the face and slab light's and the physics' parity against vectors the reference's own functions computed (app/test/app/reference/vectors.js)
  negative_check: seen red (2026-12-01, flutter test, one constant of app/shaders/glass.frag changed, 0.84 → 0.85) — "the shader is the reference's, changed only where Flutter needs it"
  status: killed
- D10: refuses a pairing link at the tailnet's port 80, so a phone can never pair over the tailnet (Dart's Uri drops a scheme's default port, and the check asked for an explicit one)
  kill_test: app/test/app/test_pair_link_test.dart ("a tailnet pairing link at port 80 is taken")
  negative_check: seen red (2026-12-01, flutter test, parsePair requiring base.hasPort) — "the tailnet link was refused"
  status: killed
- D11: a call the app forms that the server does not take, passing every app test because they answer from fixtures (the Deploy circle sending the ready item as a candidate once the brief read it as an item)
  kill_test: app/test/seams/test_app_to_api_test.dart ("every call the screens made, sent to the real server as formed, is taken"; "every endpoint API.md names is one the app calls, and the app calls nothing else")
  negative_check: seen red (2026-12-01, flutter test against the server under test, the Deploy circle sending {'candidate': id}) — Expected: empty / Actual: ['POST /v1/admin/deploy {"candidate":"u1"} → 400']
  status: killed
- D12: the app's fixtures drift from what the server sends, so the screens pass on shapes the server never sends
  kill_test: app/test/seams/test_api_to_app_test.dart ("the app's fixtures are the real server's shapes: every field, every type, nothing invented")
  negative_check: seen red (2026-12-01, flutter test against the server under test, the fixtures as they stood) — "GET /v1/week: the fixture has $.health.disk as string, the server sends map"; "GET /v1/search: the fixture has $.thread.first as string|null, the server sends string"; "events: the server sends $[type=omi].connected, which the fixture never shows"; "GET /v1/taps/{id}: the fixture has $.stretch, which the server never sends"
  status: killed
- D13: the device key is made on every call for it (createKeys replaces the key under the default alias), so a re-pair or any second caller rotates the key the server holds and the phone's grants stop verifying (G125)
  kill_test: app/test/app/test_device_key_once_test.dart
  negative_check: seen red (2026-12-01, flutter test on the host, KeystoreSigner.publicKey skipping its getKeyInfo read, as it stood at 444d524) — "the device key is made once: a re-pair and any other caller read the same key": Expected: ['key 1', 'key 1', 'key 1', 'key 1'] / Actual: ['key 1', 'key 2', 'key 3', 'key 4'] (a second call replaced the key the server holds); "a key the system invalidated is made again": Expected: 'key 2' / Actual: 'key 3'
  status: killed
- D15: the pair field takes a link only from the scanner: a long press on **Code** offers no Paste, so an owner reaching the box over SSH from the phone, with no screen to scan, cannot pair (PL-08)
  kill_test: app/test/app/test_pair_link_test.dart ("a link pasted into Code pairs the phone on first run")
  negative_check: seen red (2026-12-01, flutter test on the host, `enableInteractiveSelection: false` on Field) — a long press on Code offers Paste: Expected: exactly one matching candidate / Actual: Found 0 widgets with text "Paste"
  status: killed
- D16: a link copied from a terminal carries the line breaks and indents its wrap put in, and the app sends the box a code with spaces in it (or refuses the link), so pasting never pairs
  kill_test: app/test/app/test_pair_link_test.dart ("a link the terminal wrapped is taken whole"; "a link pasted into Code pairs the phone on first run")
  negative_check: seen red (2026-12-01, flutter test on the host, parsePair as it stood, trimming the ends only) — the wrapped link was refused: "plebian://pair?addr=100.64.0.1:80&co\nde=MFRGGZDFMZTWQ2LKNNWG23TPOA"; the pasted link reached the box with at location [0]['code'] 'K7QX    ABCD' instead of 'K7QXABCD'
  status: killed
- D19: the app's report of the Omi leaves out the model it read from the Omi, so the agent's live state cannot say which Omi the owner wears
  kill_test: app/test/app_device/test_omi_report_test.dart
  negative_check: seen red (2026-12-01, flutter test locally, 'model' removed from Link.postOmiState) — test_omi_report_test.dart 22:5: Expected: contains pair 'model' => 'Omi CV 1' Which: doesn't contain key 'model'
  status: killed
- D20: a draft that no longer waits drawn as waiting on the owner: draftState mapped any state it did not name to a yellow bubble read as waiting, so a draft the loop released past the question line (n.loop D48) or superseded by the same call drafted again stayed open in the thread (G192); or a state the app does not name given a status word, which the app cannot know is true
  kill_test: app/test/app/test_draft_states_test.dart ("only a waiting draft is open; released and superseded close as clear records"; "the loop closing a waiting draft as $state closes it in the thread", run for released and for superseded; "a state this build does not name is never drawn waiting on the owner")
  negative_check: seen red (2026-12-02, flutter test on the host, draftState as it stood at 32a2d0f, its `_ =>` arm the yellow open status) — "only a waiting draft is open…": mail.send draft superseded: Expected: (Kind.clear, false) / Actual: (Kind.yellow, true); "the loop releasing a waiting draft closes it in the thread": Expected: (Kind.clear, false) / Actual: (Kind.yellow, true); "a state this build does not name…": Expected: (Kind.clear, false) / Actual: (Kind.yellow, true); seen red (2026-12-02, flutter test on the host, draftState's unnamed arm given S.failed) — "a state this build does not name is never drawn waiting on the owner": Expected: null / Actual: 'Failed' (no word: the app cannot know which is true); seen red (2026-12-03, flutter test on the host, draftState mapping superseded to the waiting status, the thread case now run for released and superseded, the first named "the loop releasing a waiting draft…" before) — "the loop closing a waiting draft as superseded closes it in the thread": test_draft_states_test.dart:192: Expected: (Kind.clear, false) / Actual: (Kind.yellow, true)
  status: killed
- D21: a state the server writes to a draft or sends on a draft event that the app does not name, passing every app test because the fixtures never send it (released, written and sent by server/loop loops.go since n.loop D48, named nowhere in the app); or one the test's reading of the server's source misses (set after another column, over more than one line, carried on a draft event only, or from a value the reading cannot resolve)
  kill_test: app/test/app/test_draft_states_test.dart ("every state the server gives a draft is one the app names, and the app names no other")
  negative_check: seen red (2026-12-02, flutter test on the host, released left out of DraftState) — Expected: empty / Actual: Set:['released'] (the server writes these draft states, which the app does not name); seen red (2026-12-02, flutter test on the host, each appended to server/loop/loops.go alone in a function of its own, the reviewer's mutants) — `UPDATE drafts SET settled_turn=0, state='expired' …`: Expected: empty / Actual: Set:['expired'] (the server writes these draft states, which the app does not name); `l.emit(ctx, "draft", map[string]any{"draft_id": id, "state": "lapsed"}, 0)`: Actual: Set:['lapsed'] (the server sends these draft states, which the app does not name); `UPDATE drafts` then on the next line `SET state='withdrawn' …`: Actual: Set:['withdrawn'] (the server writes these draft states…); a draft event with state from a parameter s and one whose body is a variable: Actual: ['../server/loop/loops.go: a draft event with state s, assigned nothing', '../server/loop/loops.go: a draft event whose body is not a map literal'] (every write and every event of a draft state is read)
  status: killed
- D22: the Omi's battery drops below Omi's own app's 20% line and the phone says nothing (G142), says it in other than a label and the level, or its tap opens another page than the Omi's
  kill_test: app/test/app_device/test_battery_low_test.dart ("a drop below 20% notifies once; only a level above the line lets the next drop notify"; "the Omi at 12% raises a notification with no screen built"; "the notification reads a label and the level"; "tapping the notification opens the Omi page")
  negative_check: seen red (2026-12-02, flutter test on the host against `fixture omi` built from this commit, the link's call to Notifier.battery removed) — "a drop below 20%…": Expected: [19, 18] / Actual: []; "the Omi at 12%…": Expected: true / Actual: <false> (the Omi at 12% raised a notification); seen red again (2026-12-02, the same, against the link with the told flag held per attached Omi) — the same two lines, and "an Omi attached in place of one that told its drop tells its own": Expected: true / Actual: <false>; seen red (2026-12-02, flutter test on the host, PhoneNotifier.batteryText's body 'Your Omi is at $level%. Time to charge it.') — "the notification reads a label and the level": Expected: (Omi, Battery 19%) / Actual: (Omi, Your Omi is at 19%. Time to charge it.); seen red (2026-12-02, flutter test on the host, AppModel.opened sending the Omi's payload to the Settings page) — "tapping the notification opens the Omi page": Expected: true / Actual: <false> (the Omi page is on view)
  status: killed
- D23: a battery notification for every level the Omi sends below the line (one every 5 s while linked), none for a second drop after a charge above it, or none for an Omi attached in place of one that already told its drop (the told flag held by the link, not by the Omi)
  kill_test: app/test/app_device/test_battery_low_test.dart ("a drop below 20% notifies once; only a level above the line lets the next drop notify"; "an Omi attached in place of one that told its drop tells its own")
  negative_check: seen red (2026-12-02, flutter test on the host against `fixture omi`) — the told flag not checked: Expected: [19, 18] / Actual: [19, 15, 19, 19, 18]; the flag never cleared above the line: Expected: [19, 18] / Actual: [19]; seen red again (2026-12-02, the same two, against the link with the flag held per attached Omi) — the same two lines; seen red (2026-12-02, flutter test on the host against two `fixture omi`, the told flag a field of Link as it stood at 89f4366) — "an Omi attached in place of one that told its drop tells its own": Expected: [12, 14] / Actual: [12] (the second Omi's drop is its own)
  status: killed
- D24: a pushed page built without the model: Scope sat in MaterialApp's home, below the navigator, so a day, the heard day, a cart, the archive and the browser's live view (the Google sign-in too) threw on AppModel.of while mounting and the release build drew Flutter's grey ErrorWidget in their place; the tests' host() put Scope above MaterialApp, so no widget test saw it
  kill_test: app/test/app/test_pushed_pages_test.dart (every pushed page opened through its control under PlebianApp, as main.dart runs it)
  negative_check: seen red (2026-12-04, flutter test on the host, Scope back in home around the first page, as it stood at 8feba97) — all four cases, test_pushed_pages_test.dart:57: Expected: null / Actual: _TypeError:<Null check operator used on a null value>
  status: killed
- D25: a sent message drawn twice when the event stream's echo reaches the app before the POST's answer, or before the answer to a retry of a POST whose answer was lost (the server answers a replay with no echo): the answer added the message to the awaiting list after the echo had come, nothing removed it, and the unstamped copy stayed below everything for as long as the process lived; while the POST waited, the queued item was drawn beside its echo
  kill_test: app/test/app/test_one_message_once_test.dart
  negative_check: seen red (2026-12-04, flutter test on the host, model.dart as it stood at 8feba97) — the test's first version: test_one_message_once_test.dart:53 and :75 (both orders): Expected: empty / Actual: [(5276b11636476b8020e9b45b39346dad, first, null, null)]; the test as it stands: test_one_message_once_test.dart:52 and :72: Expected: exactly one matching candidate / Actual: Found 2 widgets … Which: is too many; seen red (2026-12-04, the same, only the sent listener's echoed check kept, pending not filtered) — test_one_message_once_test.dart:52: Found 2 widgets (echoed, while its POST waits on the answer)
  status: killed
- D26: one nav label drawn smaller than the others: each label sat in its own fifth of the open pill and scaled down alone when wider (JOURNAL on every phone, TASKS with its dot), where the conventions space LAB labels evenly across the width
  kill_test: app/test/app/screens_test.dart ("the open nav's labels are drawn at one size, the row scaled as one with its gaps", at text scale 1 and 2); the 'Nav open' screen in app/test/support/screens.dart puts the open pill under MR-1 and MR-2
  negative_check: seen red (2026-12-04, flutter test on the host, the per-label Flexible and FittedBox as at 8feba97) — screens_test.dart:253 (:283 since the Omi page's tests above it): Expected: 9.0 (±0.01) / Actual: <5.424970951239299> (Journal at text scale 1.0)
  status: killed
- D27: the Google circle drawn on a box without the browser, so the sign-in it opens cannot open
  kill_test: app/test/app/test_texts_sign_in_test.dart ("a box without its browser offers no Google sign-in, and takes the cookies")
  negative_check: seen red (2026-12-04, flutter test on the host, the circle drawn whatever the card says) — test_texts_sign_in_test.dart:82: Expected: no matching candidates / Actual: Found 1 widget … Which: means one was found but none were expected; seen red again (2026-12-04, from a whole copy of the tracked tree, the same mutant against the test with its shared body) — test_texts_sign_in_test.dart:85: the same words
  status: killed
- D28: the live view's socket ending while its page is disposed pops the navigator from a deactivated element (a sign-in left before the server answered)
  kill_test: app/test/app/test_texts_sign_in_test.dart ("leaving the sign-in before the server answers closes it quietly")
  negative_check: seen red (2026-12-04, flutter test on the host, the page's subscription not cancelled before the socket closes) — test_texts_sign_in_test.dart:94: Looking up a deactivated widget's ancestor is unsafe.; seen red again (2026-12-04, from a whole copy of the tracked tree, the cancel in dispose removed, the test file as it stands) — "leaving the sign-in before the server answers closes it quietly" [E]: Looking up a deactivated widget's ancestor is unsafe.
  status: killed
- D29: a shadow shader that cannot load swallowed without a word, so the floor is drawn plain and nothing in the log says why
  kill_test: app/test/app/test_every_box_lit_test.dart ("a shadow shader that cannot load is reported, not swallowed; the floor stays plain")
  negative_check: seen red (2026-12-04, flutter test on the host, Stage.load's catch (_) {} as at 8feba97) — test_every_box_lit_test.dart:84: Expected: an object with length of <1> / Actual: [] Which: has length of <0>
  status: killed
- D30: the open nav's labels run together at a raised font size: the row scaled as one had no gap of its own, so once its labels' widths filled the pill spaceBetween had nothing to share and the scaled row drew them touching (CHAT, JOURNAL, TASKS 0 px apart at text scale 2 under the dial font, about 1 px at 1.3)
  kill_test: app/test/app/screens_test.dart ("the open nav's labels are drawn at one size, the row scaled as one with its gaps": each item at least G.margin, times the row's scale, past the one before, at text scale 1 and 2)
  negative_check: seen red (2026-12-04, flutter test on the host from a whole copy of the tracked tree, the row's spacing: G.margin removed) — screens_test.dart:261 (:291 since the Omi page's tests above it): Expected: a value greater than or equal to <13.617826181162904> / Actual: <0.0> (gap before item 1 at text scale 1.0)
  status: killed
- D31: the Google circle hidden from a server that does not say whether its sign-in can open (one from before the texts card carried sign_in), where the sign-in opens on a box with the browser
  kill_test: app/test/app/test_texts_sign_in_test.dart ("a texts card without sign_in still offers the Google sign-in")
  negative_check: seen red (2026-12-04, flutter test on the host from a whole copy of the tracked tree, the circle drawn only when sign_in == true) — test_texts_sign_in_test.dart:85: Expected: exactly one matching candidate / Actual: Found 0 widgets … Which: means none were found but one was expected
  status: killed
- D32: the Omi page draws the level the Omi sends on the dock as its battery (the firmware's held level, or after a start on the dock the charging curve's reading of the voltage under charge: omi@2fd0a9d battery.c battery_soc_policy) with nothing saying it charges, the owner's 100 then 66 for a nearly flat pendant (issue 3); or draws a level the Omi never sent (-1) as -1%
  kill_test: app/test/app/screens_test.dart ("the Omi page: charging is a status, with no level; a level only when one was read")
  negative_check: seen red (2026-12-04, flutter test on a whole-tree copy, each alone in app/lib/ui/admin.dart OmiPane) — before the fix: Found 0 widgets with text "LIVE · CHARGING"; the level drawn while charging: Expected: no matching candidates / Actual: Found 1 widget with text "66%"; the status word without charging: Found 0 widgets with text "LIVE · CHARGING"; the range check dropped: Expected: no matching candidates / Actual: Found 1 widget with text "BATTERY" (screens_test.dart line 232, the -1 report)
  status: killed
- D33: a low-battery notification for a level the Omi sends while charging, the dock's held level read as the charge
  kill_test: app/test/app_device/test_battery_low_test.dart ("a level the Omi sends while charging tells nothing")
  negative_check: seen red (2026-12-04, flutter test on a whole-tree copy, the battery listener in app/lib/link.dart without its charging check) — test_battery_low_test.dart 116:5: Expected: empty / Actual: [12]
  status: killed
- D34: the app drops the server's answer to its Omi report, so an app started while nothing about the Omi changed (the server adding no event for an unchanged report, the stream resumed after its last event) shows no Omi state
  kill_test: app/test/app_device/test_omi_report_test.dart ("the server's answer to the report is the app's Omi state, with no omi event (an app started with nothing changed)")
  negative_check: seen red (2026-12-04, flutter test on a whole-tree copy, postOmiState not putting the answer on the events stream, as before the fix) — test_omi_report_test.dart 77:5 (63:5 before the D36 and D10 tests moved it): Expected: not null / Actual: <null> "the server's answer is the Omi's state"
  status: killed
- D35: the link's report leaves out the Omi's charging status, reports a stale one for an Omi out of range (the page and the agent then read an Omi that is gone as charging), or is not sent when only the charging status changes (it is notified on a change alone)
  kill_test: app/test/app_device/test_omi_report_test.dart ("the report carries the Omi's charging status, read at the link and sent again at each change"; "a firmware without the charging status reports none")
  negative_check: seen red (2026-12-04, flutter test on a whole-tree copy, each alone in app/lib/link.dart) — 'charging' left out of postOmiState: test_omi_report_test.dart 39:5: Which: doesn't contain key 'charging' "read at the link"; 55:5: Which: doesn't contain key 'charging'; `'charging': d.charging` out of range too: 46:5: Expected: (contains pair 'connected' => <false> and contains pair 'charging' => <null>) Which: contains key 'charging' but with value is <false> "an Omi out of range: no charging status known"; no report on a charging notification: 43:5: Expected: contains pair 'charging' => <false> Which: contains key 'charging' but with value is <true> "a change the Omi notifies is reported"; seen red again (2026-12-04, the same, MemTransport answering a subscribe to the charging status as the firmware does) — no report on a charging notification: 45:5: Expected: contains pair 'charging' => <false>; `'charging': d.charging` out of range too: 48:5: Expected: (contains pair 'connected' => <false> and contains pair 'charging' => <null>)
  status: killed
- D36: the Omi notifies its charging status as soon as the app subscribes to it (omi@2fd0a9d transport.c charging_status_ccc_config_changed_handler), inside the link's setup and before the link is up, and the link reports that as an Omi out of range: the page reads out of range at every link, and the server keeps and emits out_of_range then live for an Omi that never left (the restart with nothing changed writes two rows), or keeps out_of_range for a linked Omi when the two reports cross
  kill_test: app/test/app_device/test_omi_report_test.dart ("the report carries the Omi's charging status, read at the link and sent again at each change", MemTransport answering a subscribe to the charging status with it, as the firmware does)
  negative_check: seen red (2026-12-04, flutter test on a whole-tree copy, the link's charging listener posting with no link up, as at a206f32) — test_omi_report_test.dart 39:5: Expected: every element(true) Actual: [false, true] Which: has value <false> which doesn't match true at index 0 "the status the Omi notifies on the subscribe, inside the setup, reports no Omi out of range"
  status: killed
- D37: every answer to the Omi report, one every 5 s while linked (transport.c BATTERY_REFRESH_INTERVAL_CONNECTED), bumps the model's revision though only its time moved, so every shown projection refetches every 5 s
  kill_test: app/test/app_device/test_omi_report_test.dart ("an answer that changes nothing but the kept time redraws nothing (one every 5 s while linked)")
  negative_check: seen red (2026-12-04, flutter test on a whole-tree copy, AppModel.on taking every omi event) — test_omi_report_test.dart 90:5: Expected: <1> Actual: <2> "the same level again changes nothing drawn"
  status: killed
- D38: two Omi reports are in flight at once and their answers come back in the other order: a live report's answer that arrives after the out-of-range report's becomes the app's Omi state (and, where the server took them in that order, the state it keeps), and nothing reports again until the next link, so the page and the agent read an Omi that is gone as live
  kill_test: app/test/app_device/test_omi_report_test.dart ("a report asked for while one is in flight goes once that one is answered (the last answer is the last state)", a server holding the first answer until the link has dropped)
  negative_check: seen red (2026-12-04, flutter test on a whole-tree copy, postOmiState sending each report as it is asked, as at 5af92be) — test_omi_report_test.dart 114:5: Which: contains key 'state' but with value is different. Expected: out_of_ran ... Actual: live "a live answer that came back late is not the Omi's state"
  status: killed
- D39: the app's tuned light departs from the design reference's own: a default of Look not its data-prop's (conventions' "day-cycle off" against the artifact's cycleDay true, or any other moved), so the owner never sees the day the artifact shows nor the shadows its daylight casts
  kill_test: app/test/app/look_test.dart ("every tuned value is the design reference's default: every prop, by its name", App.dc.html's data-props read against kit.dart's Look), app/test/app/test_shadows_show_test.dart, app/test/app/test_pushed_pages_test.dart ("the app as main() builds it is lit by the design reference's own look": PlebianApp's default; Stage and root() take the look they are given, no default of their own)
  negative_check: seen red (2026-12-07, flutter test on a whole-tree copy, each alone in app/lib/ui/kit.dart) — cycleDay = false: look_test.dart 59:7: Expected: <true> Actual: <false> "cycleDay: the reference's default is true"; test_shadows_show_test.dart line 41: Expected: a numeric value within <0.000001> of <5> Actual: <5.25> (its floor at noon's frame: 0 tinted past the JND); shadowColor = 0: look_test.dart 59:7: Expected: <40> Actual: <0>; test_shadows_show_test.dart line 44: Expected: a value greater than <0> Actual: <0> "the floor at noon is not plain"; latitude = 0: look_test.dart 59:7: Expected: <1> Actual: <0>; PlebianApp's default Look(cycleDay: false) (2026-12-07, alone, in app/lib/main.dart; every other test passed, as before that test was written): test_pushed_pages_test.dart 69:5: Expected: true Actual: <false>
  status: killed
- D40: the shadow shader does not load on the device, so the floor at noon is plain
  kill_test: app/test/app/test_shadows_show_test.dart, app/integration_test/stage_light_test.dart (on the emulator, tests/seams/emulator.sh)
  negative_check: seen red (2026-12-07, flutter test on a whole-tree copy, Stage.load's asset 'shaders/glas.frag') — test_shadows_show_test.dart line 23: Expected: not null Actual: <null> "the shader loads"; the integration test not run here (no emulator on the build box)
  status: killed
- D41: the shadow pass draws other pixels than the artifact's WebGL for the same scene: the shader, its uniforms or how the app feeds it drifted
  kill_test: app/test/app/engine_parity_test.dart ("the WebGL capture holds one hour in each regime", then "the shadow pass draws the artifact's WebGL pixels at", one hour in each regime of the reference's light(), against app/test/app/reference/webgl/ captured by webgl.js)
  negative_check: seen red (2026-12-07, flutter test on a whole-tree copy, drawShadows feeding uChroma 0 in place of the frame's) — "… at 12.0 h, h >= 6: daylight (h 67.2)": Expected: a value less than or equal to <1> Actual: <19> "every pixel within one 8-bit step of the artifact's WebGL"; webgl.json's shots emptied (2026-12-07, alone): engine_parity_test.dart 159:7: Expected: [0, 5.25, 5.5, 6, 12] Actual: [] (before that test, no pixel test ran and the file passed)
  status: killed
- D42: the day cycles otherwise than the reference's frame(): another rate than 1800 times the clock, another start than 05:00, or the count not started again when the cycle is turned on
  kill_test: app/test/app/test_scene_ticks_test.dart ("a day in 48 s from 05:00, again from 05:00 when the cycle is turned on"), app/test/app/test_shadows_show_test.dart
  negative_check: seen red (2026-12-07, flutter test on a whole-tree copy, each alone in app/lib/ui/light.dart or stage.dart) — 1440 in place of 1800: Expected: a numeric value within <1e-9> of <10.0> Actual: <9.0> "1800 times the clock", and test_shadows_show_test.dart: Expected: … of <12> Actual: <10.6> "a day in 48 s"; from 05:15: Expected: … of <5> Actual: <5.25> "the stage starts the day at 05:00"; the count kept when the cycle is turned on (didUpdateWidget's reset removed): Expected: … of <6.0> Actual: <11.0> "turned on again, the day starts again at 05:00" (the test's first version turned it off after a whole day, 48 s, and passed with the demon installed)
  status: killed
- D43: the cycling stage asks for frames while the app is off screen
  kill_test: app/test/app/test_scene_ticks_test.dart ("while the app is off screen the cycling stage asks for no frame")
  negative_check: seen red (2026-12-07, flutter test on a whole-tree copy, the tick forcing the next frame while the cycle runs) — Expected: false Actual: <true> "paused, nothing asks for a frame"
  status: killed
- D44: a cycling frame builds or lays out what the light does not move (the reference's draw() relights and redraws, nothing more), or lights the faces or draws the shadows more than once
  kill_test: app/test/app/test_scene_ticks_test.dart ("a cycling frame draws the light and the shadow pass once, builds no widget and lays nothing out", counted from the timeline)
  negative_check: seen red (2026-12-07, flutter test on a whole-tree copy, setState in the tick while the cycle runs) — Expected: empty Actual: {'_StageBox': 2, 'CustomPaint': 2, 'SceneScope': 2, 'LightScope': 2, 'Stage': 2}; as the stage stood at 69ac3f3 with the cycle on, the same count read 45 widgets built and 37 render objects laid out a frame (Slab 20, CustomPaint 21)
  status: killed
- D45: the shadow pass is drawn but the frame does not show it: something painted over the ground's shadows, so the owner sees a plain floor however right the pass is
  kill_test: app/test/app/test_shadows_show_test.dart ("the frame shows the shadows' tint as drawn": frame pixels within one step of the pass that are tinted a JND or more off the plain floor, test/support/floor.dart), app/integration_test/stage_light_test.dart (the same on the emulator)
  negative_check: seen red (2026-12-07, flutter test on a whole-tree copy, the plain floor drawn opaque over the shadow image in _Ground.paint) — test_shadows_show_test.dart: "the frame shows 101 as drawn, 4 off the plain floor, 0 tinted past the JND": Expected: a value greater than <0> Actual: <0> "the frame shows the shadows' tint as drawn"; the test's first version asked only for frame pixels off the plain floor and passed with this demon installed (4 chance pixels)
  status: killed
- D46: the sun stands for another meridian than the clock's zone (the reference's longitude, −getTimezoneOffset() ÷ 4, its sign turned), so off UTC the day's light and its shadows come at the wrong hour; the tests run in UTC, where the sign does not show
  kill_test: app/test/app/look_test.dart ("in every time zone the sun stands highest at the clock's noon, to the equation of time": every whole-hour offset UTC−12 to UTC+14 through a clock in that zone)
  negative_check: seen red (2026-12-07, flutter test on a whole-tree copy, astro's longitude −timeZoneOffset ÷ 4 in Light.at) — look_test.dart 88:7: Expected: a value less than or equal to <16.55> Actual: <109> "UTC-11: the sun is highest at 13:49"; before that test, engine_parity, look, test_shadows_show and test_scene_ticks all passed with it installed
  status: killed
- D47: a cycling frame leaves the floor or a slab in the light it was first drawn in: their paint does not listen to the light (without the shadow pass nothing else repaints the ground; a slab whose glow is unchanged is not repainted by it)
  kill_test: app/test/app/test_scene_ticks_test.dart ("a cycling frame relights the floor, the shadow pass aside, and a slab's paint follows the light with its glow as it was")
  negative_check: seen red (2026-12-07, flutter test on a whole-tree copy, each alone) — _Ground repainting on the shadow pass alone: "floor not under a box: 0 pixels in the light of 12:00, 91463 in the light of 05:00": test_scene_ticks_test.dart 130:5: Expected: a value greater than <0> Actual: <0> "the frame shows the floor of its light"; SlabPaint repainting on its glow alone: test_scene_ticks_test.dart 137:5: Expected: <1> Actual: <0> "the slab's gradient is the light's"
  status: killed
- D48: the boxes move otherwise while the day cycles: every test but one holds the cycle (pumpAndSettle cannot settle under its ticker), so motion broken only under the cycle, the light the app ships with, would pass
  kill_test: app/test/app/test_boxes_move_as_bodies_test.dart ("going up the ranking: the page left blows off leftward", at the default Look, settled by frames until no body moves and only the stage's ticker runs)
  negative_check: seen red (2026-12-07, flutter test on a whole-tree copy, the tick stepping no body while the cycle runs) — test_boxes_move_as_bodies_test.dart 57:7: Expected: a value less than <178.87428571428572> Actual: <178.87428571428572> "… is blown leftward"
  status: killed

## clauses
- [BINDING] origin: derived — every call the screens form goes, as formed, to the server built from the same commit and is taken; every endpoint API.md names is called and nothing else is (D11) kill_test: app/test/seams/test_app_to_api_test.dart
- [BINDING] origin: derived — app/test/support/fixtures.dart holds only shapes the server under test sends, checked against its answers in the same CI run (D12) kill_test: app/test/seams/test_api_to_app_test.dart
- [BINDING] origin: derived — the app's report of the Omi (POST /v1/omi/state) carries what the Omi said of itself at the link: its DIS model and firmware revision, its battery, its charging status (null when the Omi serves none or no link is up), the link's state, the clock offset and the recordings waiting; it goes at each link, and at each level, charging change and sync step while the link is up (what the Omi notifies inside the link's setup goes in the link's report, never as an Omi out of range), one report in flight at a time (one asked for meanwhile goes when that one is answered, carrying the Omi's state then), and the server's answer, the state it keeps, goes on the link's events stream as an omi event; an omi event that differs from the model's Omi state only in its time and id changes nothing drawn (D19, D34, D35, D36, D37, D38) (kill_test: app/test/app_device/test_omi_report_test.dart)
- [BINDING] origin: derived — the Omi page's status is the state's word, with `charging` after the conventions' separator while a linked Omi charges; its Battery row is drawn only for a level of 0 to 100 sent while not charging (on the dock the level is the firmware's held one, battery.c battery_soc_policy) (D32) (kill_test: app/test/app/screens_test.dart)
- [BINDING] origin: derived — the first-run page pairs from the `plebian://pair?…` link pasted into **Code** as from a scan; a link holds no whitespace, so parsePair drops all of it before reading the link (Claude Code's changelog records wrapped URLs copied with spaces at their breaks) (kill_test: app/test/app/test_pair_link_test.dart)
- [BINDING] origin: derived — the device key is made once in the Android Keystore and read after (biometric_signature 13.3.0 getKeyInfo, which reads without a prompt), so a re-pair or a second caller registers the key the phone signs with; a key the system invalidated (a fingerprint enrolled since) is made again, since it can sign nothing (D13) (kill_test: app/test/app/test_device_key_once_test.dart)
- [BINDING] origin: derived — a draft is drawn open only while it waits: DraftState names every state the server writes to a draft or sends on a draft event (waiting, ran, failed, declined, superseded, released, read from server/'s source in the test, which fails on any write or event of a draft state it cannot read) and no other, draftState switches over it exhaustively, released and superseded are a closed clear square read Dropped (never ran, turned down by no one), and a state the build does not name is a closed clear square with no word (D20, D21) (kill_test: app/test/app/test_draft_states_test.dart)
- [BINDING] origin: derived — the background link raises one phone notification (Omi; Battery and the level, nothing else) when a level the linked Omi sends is below Omi's app's 20% line (omi@2fd0a9d app/lib/providers/device_provider.dart), and another for that Omi only after a level above it; 20% itself does neither; an Omi attached in its place has its own; tapping it opens the Omi page; a level sent while the Omi charges neither tells nor lets the next drop tell (D22, D23, D33) (kill_test: app/test/app_device/test_battery_low_test.dart)
- [BINDING] origin: derived — the app has one root (main.dart root), which the tests' host() builds too: what pairing needs, the model and the stage sit above the navigator in MaterialApp's builder, so every pushed page has the model as the first page does (D24) (kill_test: app/test/app/test_pushed_pages_test.dart)
- [BINDING] origin: derived — an owner message is drawn once, whatever order its echo, its answer, a retry or a reconnect come in: pending is the messages sent or queued less those whose client_msg_id the thread holds as an owner message (API.md: the echo carries it), and an answer to a message already echoed waits on nothing (D25) (kill_test: app/test/app/test_one_message_once_test.dart)
- [BINDING] origin: derived — the open nav's labels keep LAB's size and share the width evenly, as the reference's space-between row, at least the pill's margin (G.margin, the head's gap to CHAT) apart; at a raised font size the row, gaps and all, scales down as one (G056) (D26, D30) (kill_test: app/test/app/screens_test.dart)
- [BINDING] origin: derived — Texts draws the Google circle unless the texts card's sign_in is false (API.md GET /v1/setup), so a server from before the card carried it still offers it; the pasted-cookies field is always there (G015) (D27, D31) (kill_test: app/test/app/test_texts_sign_in_test.dart)
- [BINDING] origin: derived — a shadow shader that cannot load is reported through FlutterError.reportError and the floor stays plain (D29) (kill_test: app/test/app/test_every_box_lit_test.dart)
- [BINDING] origin: derived — Look's tuned values are the design reference's data-props defaults (docs/design/reference/App.dc.html), every prop by its name and no other: the day cycle on, the hour 5.25 its light when the cycle is held; PlebianApp, as main() builds it, takes Look's default, and Stage and root() take the look they are given, none of their own (D39) (kill_test: app/test/app/look_test.dart, app/test/app/test_pushed_pages_test.dart)
- [BINDING] origin: derived — the day cycles as the reference's frame(): the light's time is midnight + (elapsed × 1800 + 05:00) modulo a day, elapsed counted from the stage's start and from zero again when the cycle is turned on; the stage's frames come from its ticker alone, so none while the platform's frames are off (the app off screen); a cycling frame lights the faces and slabs once and draws the shadow pass once, builds no widget and lays out no render object (the light reaches the paint through a listenable), and the floor and every slab are painted in that frame's light, the shadow pass or the slab's glow aside (D42, D43, D44, D47) (kill_test: app/test/app/test_scene_ticks_test.dart)
- [BINDING] origin: derived — fed the uniforms the app computes for the artifact's own scene, at one hour in each regime of the reference's light() (0, 5.25, 5.5, 6 and 12), the shadow pass draws the pixels the artifact's WebGL draws (Chromium 158, ANGLE on SwiftShader) to one 8-bit step in every channel: both compute the same floats, each rounds them to 8 bits once; the capture holds those five hours and no other (D41) (kill_test: app/test/app/engine_parity_test.dart)
- [BINDING] origin: derived — at the default Look the chat screen's day reaches noon 14 s after the stage starts, and the floor not under a box then carries the shadows' tint: pixels off the same pass drawn without towers, some by OKLab a, b alone a JND (0.02) or more, and the composited frame shows tinted pixels as the pass drew them; on the host's rasteriser and on the emulator's (D39, D40, D42, D45) (kill_test: app/test/app/test_shadows_show_test.dart, app/integration_test/stage_light_test.dart)
- [BINDING] origin: derived — the sun stands for the clock's own zone as the reference places it (longitude = the zone's offset in minutes ÷ 4, −getTimezoneOffset() ÷ 4), so in every zone it is highest at 12:00 on the zone's clock less the equation of time (at most 16 min 33 s) (D46) (kill_test: app/test/app/look_test.dart)
- [BINDING] origin: derived — at the default Look, its day cycling, a page change blows the page left off and curls the page arrived at in to rest exactly home, as with the cycle held (D48) (kill_test: app/test/app/test_boxes_move_as_bodies_test.dart)

## open gaps
- G009 — Android developer verification registration
- G223 — the phone's three plugins are met by no test on a device
- G279 — no battery level is drawn while the Omi charges: the dock's level is the firmware's held one
- G280 — a low level sent while the Omi charges raises no notification, where Omi's app would
- G281 — the charging status is null with no link up
- G284 — the stage's shadows cannot be seen at the tuned light on a phone; which light the app uses is the owner's choice
