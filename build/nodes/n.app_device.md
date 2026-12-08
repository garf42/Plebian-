# node: n.app_device

spec: PL-02, PL-04; constitution src.omi; Omi app device code (MIT) `app/lib/services/devices/` (UUIDs in `models.dart`, `connectors/omi_connection.dart`), Omi firmware `button.c`, `haptic.c`, docs.omi.me/doc/developer/Protocol; at Omi_CV1_v3.0.26 `omi/firmware/docs/gatt-map.md` ("Installed bootloader identity"), `omi/firmware/bootloader/cv1-bootloader-policy.json`, `app/lib/utils/bootloader_fingerprint.dart`

## assume
[BINDING] origin: specified
- in: src.omi — the Omi over BLE: audio service 19B10000-E8F2-537E-4F6C-D104768A1214 (data …0001, codec …0002), button 23BA7924-0000-1000-7450-346EAC492E92 (trigger …7925), storage 30295780-4301-EABD-2904-2849ADFEAE43 (data …5781, control …5782), time sync 19B10030-… (write …0031, read …0032), haptic CAB1AB95-2EA5-4F4D-BB56-874B72CFC984 (…AB96), settings 19B10010-… (charging status …0013), battery 0x180F, device information 0x180A
- in: n.app — the server's sha256 acknowledgement of each offline file
- in: n.firmware — the Omi firmware package, through the server: GET /v1/firmware?bootloader=<the linked Omi's measured digest> (tag, DIS model, firmware revision, the tag's approved bootloader digests, image hashes; answered only for a digest the package names) and the image bytes, offered only to an Omi of the package's model and revision whose measured bootloader the tag approves

## guarantee
[BINDING] origin: specified
- out: to the app — audio frames (Opus, reassembled across MTU fragments, with packet numbers and arrival times), offline files (index, device timestamp, bytes), button events, battery level, charging status (null from a firmware that serves none), firmware revision; to the Omi — time sync at connect, haptic level, delete of an offline file
- the protocol layer is ported from Omi's MIT device code with attribution; it makes no call to Omi's servers and carries no analytics
- the transport sits behind one interface; the Omi simulator implements it, and everything above the transport (parsing, reassembly, codec, buttons, storage sync) runs the same code in tests as on the phone
- a background service keeps the Omi link and the server link alive with the app closed
- an offline file is deleted from the Omi only after the server confirms its hash
- a double-tap while connected produces a tap and haptic level 1 (100 ms)
- packet numbers wrap at 65535 without dropping audio

## oracle
type: relational
risk: semantic
fixtures: the Omi simulator (`tests/fixtures/omi`) replaying synthetic speech as Opus packets, taps and offline files; Omi's protocol test vectors where available

## metamorphic relations
[BINDING] origin: specified
- MR-1: start the packet counter just below 65535 ⇒ the same audio arrives in order
- MR-2: change the negotiated MTU ⇒ identical reassembled frames

## demons
- D1: deletes the offline file as soon as it is read, before the server has it
  kill_test: app/test/app_device/test_delete_after_confirm_test.dart
  negative_check: seen red (2026-11-27, flutter test, reported by the app agent) — Expected: not contains 'device write 18' / Actual: ['device write 16', 'device write 17', 'device write 18']
  status: killed
- D2: drops the packet after a counter wrap
  kill_test: app/test/app_device/test_u16_wrap_test.dart
  negative_check: seen red (2026-11-27, flutter test, reported by the app agent and reproduced by the coordinator with `packet != _last + 1`) — Which: at location [0][0] is <31> instead of <0>
  status: killed
- D3: the simulator injects parsed frames above the parser, so the real parsing code never runs in tests
  kill_test: app/test/app_device/test_simulator_drives_parser_test.dart
  negative_check: seen red (2026-11-27, flutter test, reported by the app agent) — Which: at location [0][1] is <0> instead of <1>
  status: killed
- D4: takes the clock offset after the time sync has set the device clock, so audio stored on a skewed Omi lands at the skewed time
  kill_test: app/test/app_device/test_clock_offset_before_sync_test.dart; app/test/support/seam_scenario.dart a06OutOfRange against `fixture omi` (clock 37 minutes ahead while recording)
  negative_check: seen red (2026-12-01, flutter test, write before read) — Expected: <-2220000> Actual: <0>; against the simulator — Expected: a value less than or equal to <2000> Actual: <2220711>
  status: killed
- D5: asks Android for a second connection while one is open (universal_ble registers the new GATT client without closing the old)
  kill_test: app/test/app_device/test_ble_one_ask_test.dart (first test)
  negative_check: seen red (2026-12-01, flutter test, every connect asks) — Expected: [false, true] Actual: [false, true, true, true]
  status: killed
- D6: announces a link before its services are discovered, so the CCC writes after it fail and the link carries no audio
  kill_test: app/test/app_device/test_ble_one_ask_test.dart (second test)
  negative_check: seen red (2026-12-01, flutter test, link-up before discovery) — Expected: [true] Actual: [false, true, true]
  status: killed
- D7: the link does not come back by itself (no new ask after a failed first connect; a re-link without the MTU, CCC writes and time sync; a second pendant paired beside the first)
  kill_test: app/test/app_device/test_relink_test.dart
  negative_check: seen red (2026-12-01, flutter test, three demons) — no ask after a failed first connect: Expected: true Actual: <false>; re-link without setup: Expected: contains all of [audio data, button] Actual: [] ; attach without detach: Expected: length of <1> Which: has length of <2>
  status: killed
- D8: after Bluetooth is switched off and on, the Omi is not asked for again until something next calls connect
  kill_test: app/test/app_device/test_ble_one_ask_test.dart (third test)
  negative_check: seen red (2026-12-01, flutter test, ask on power-on only when a connect waits) — Expected: [false, true] Actual: [false]
  status: killed
- D9: a double-tap the Omi notifies while the link is still being set up (the button subscribed, the clock not yet synced) is dropped as if out of range (app run 46648072800 on the emulator: "a double-tap posts a tap")
  kill_test: app/test/app_device/test_relink_test.dart "a double-tap while the link is still being set up (the button already subscribed) makes a tap" (tests/demons/n.app_device-D9.patch)
  negative_check: seen red (2026-12-01, the tap guarded on the link's setup being done) — Expected: true Actual: <false> "the tap is posted before the time sync ends"; that guard is now tests/demons/n.app_device-D9.patch (the button listener in app/lib/link.dart returns while !omiConnected), installed by app.yml's demons step (red n.app_device-D9, flutter test test/app_device/test_relink_test.dart --plain-name on this test alone) on every app run; checked by reading on a box without Flutter (2026-12-03: git apply --check clean, the closure whole, omiConnected false until the held time read completes, so the 5 s until() returns false and only this test's expectation fails); seen red on the runner with the patch installed (app run 47042973062 on 10c8a4e, the demons step: test/app_device/test_relink_test.dart 90:5 "the tap is posted before the time sync ends")
  status: killed
- D10: the Omi's charging status goes unread (not read at the link, not subscribed, or its notifications not taken), so the page shows the dock's held level as the battery's and nothing says the Omi charges (issue 3); the firmware notifies it on a change and from the CCC's changed handler (omi@2fd0a9d transport.c notify_charging_status, charging_status_ccc_config_changed_handler), which a subscribe that leaves the CCC's value as it was does not reach, so the link reads it too, as Omi's app reads it before it listens (omi@2fd0a9d app/lib/providers/device_provider.dart initiateChargingStatusListener)
  kill_test: app/test/app_device/test_omi_report_test.dart ("the report carries the Omi's charging status, read at the link and sent again at each change"; "the charging status is read at the link, not waited for (as Omi's app reads it before it listens)"; "a firmware without the charging status reports none")
  negative_check: seen red (2026-12-04, flutter test on a whole-tree copy, each alone in app/lib/device/omi_device.dart, MemTransport answering a subscribe to the charging status with it as the firmware does, the read held by a transport whose subscribe is not answered) — no read at the link: test_omi_report_test.dart 60:5: Expected: (contains pair 'connected' => <true> and contains pair 'charging' => <true>) Actual: {'connected': true, 'battery': 80, …}; not subscribed: 42:5: Expected: contains '19b10013-e8f2-537e-4f6c-d104768a1214'; its notifications not taken: 45:5: Expected: contains pair 'charging' => <false>; seen red before (2026-12-04, the same, MemTransport not answering a subscribe) — no read at the link: test_omi_report_test.dart 39:5: Expected: (contains pair 'connected' => <true> and contains pair 'charging' => <true>) Which: contains key 'charging' but with value is <null> "read at the link"; its notifications not taken: 43:5: Expected: contains pair 'charging' => <false> Which: contains key 'charging' but with value is <true> "a change the Omi notifies is reported"; not subscribed: 40:5: Expected: contains '19b10013-e8f2-537e-4f6c-d104768a1214' Which: does not contain … "the Omi notifies a change only to a phone subscribed to it"; and before the fix (no characteristic in the device layer): Which: doesn't contain key 'charging' (both tests)
  status: killed
- D11: the button parser reads the double tap's marker as its code: at the pin a double tap is twelve bytes, the words (2, 0) and then a little-endian u32 marker, 0x10000 | an audio packet number (button.c send_tap, end_checkpoint.h), so a parser reading bytes 8–11 turns every double tap into no tap while eight-byte gestures still parse
  kill_test: app/test/app_device/device_test.dart ("a double-tap while connected (the pinned firmware's 12 bytes, marked) makes one tap (how omi) and writes haptic level 1"); app/test/app_device/fixture_seam_test.dart (against the Omi simulator, which sends the twelve bytes)
  negative_check: seen red (2026-12-08, TZ=UTC flutter test test/app_device/device_test.dart in a copy of app/, parseButton reading getInt32(v.length >= 12 ? 8 : 0)) — device_test.dart 55:5: Expected: an object with length of <1> Actual: [] Which: has length of <0>; the same parser against the simulator (TZ=UTC flutter test test/app_device/fixture_seam_test.dart with the server and fixtures CLI built from this tree): four A05 RESULT lines red, app_tap_written "a double-tap wrote no tap on the server", app_one_tap "0 taps written for one double-tap", app_tap_from_omi "the newest tap came by null", app_buzzes_100ms "no 100 ms haptic written to the Omi"; both green unmutated
  status: killed
- D12: the offer ignores the bootloader: a linked Omi of the package's model and revision is offered the package whatever loader it runs, so a pendant on a loader the pin's policy does not approve (cv1-bootloader-policy.json approved_boot_sha256), on which an uploaded image can be erased instead of installed (Omi_CV1_v3.0.26 omi/firmware/docs/cv1-bootloader.md), gets the install circle
  kill_test: app/test/app_device/test_firmware_update_test.dart ("the card offers the package only to an Omi on a bootloader the package's tag approves")
  negative_check: seen red (2026-12-08, TZ=UTC flutter test test/app_device/test_firmware_update_test.dart test/app_device/test_bootloader_identity_test.dart in a copy of the tree, checkFirmware's two bootloader conditions replaced by true) — test_firmware_update_test.dart 74:5: Expected: null Actual: <Instance of 'FirmwareOffer'> "a loader the policy does not approve"; green unmutated; seen red again (2026-12-08, the condition now in Link.firmware, the predicate the card and the install read: its `f.bootloaders.contains(omi?.bootloader)` clause removed) — test_firmware_update_test.dart 74:5 the same line, test_firmware_offer_link_test.dart 69:5: Expected: null Actual: <Instance of 'FirmwareOffer'> "A's answer is not B's offer", 163:5: Expected: empty "a loader the offer does not name"; green unmutated
  status: killed
- D13: the parser accepts a bootloader identity that fails a client check (gatt-map.md "Installed bootloader identity": schema, status, algorithm, reserved byte, range, 44 bytes) and uses its digest
  kill_test: app/test/app_device/test_bootloader_identity_test.dart
  negative_check: seen red (2026-12-08, TZ=UTC flutter test test/app_device/test_firmware_update_test.dart test/app_device/test_bootloader_identity_test.dart in a copy of the tree, each mutant of parseBootloaderSha256 alone) — status not checked: test_bootloader_identity_test.dart 36:7: Expected: null Actual: '0000000000000000000000000000000000000000000000000000000000000000' "status 0", and 67:7 (the link's read of a not-ready identity) Expected: <null> Actual: '0000…0000'; length taken from 12 bytes up: 44:7: Expected: null Actual: '' "length 12", and 67:7 Expected: <null> Actual: '6cfd4a70a715c8885dd86db96eb97286590852dd4b0f28d9f7374faa' (a 40-byte value's digest); start and length not checked: 49:7: Expected: null Actual: '6cfd4a70a715c8885dd86db96eb97286590852dd4b0f28d9f7374faad235cad1' "start (byte 4)"; green unmutated
  status: killed
- D14: an offer outlives the Omi it was made for: attaching another pendant keeps the last one's offer until the new link's check answers, so the circle installs on an Omi whose loader was never checked
  kill_test: app/test/app_device/test_firmware_offer_link_test.dart ("another Omi attached on an approved loader has no offer until its own link's check answers"); app/test/app_device/test_firmware_update_test.dart ("an offer is the attached Omi's: attaching another withdraws it until that one's own link offers")
  negative_check: seen red (2026-12-08, TZ=UTC flutter test test/app_device/test_firmware_update_test.dart in a copy of the tree, `firmware = null` taken out of Link._detachOmi) — test_firmware_update_test.dart 98:5: Expected: null Actual: <Instance of 'FirmwareOffer'> "the offer went with the Omi it was made for"; green unmutated; with the offer bound to its link (C7) that removal alone stays green, the new link's count withdrawing it; seen red (2026-12-08, TZ=UTC flutter test test/app_device/test_firmware_offer_link_test.dart test/app_device/test_firmware_update_test.dart, `_offer = null` taken out of Link._detachOmi and Link.firmware's `f.link == _links` clause removed) — test_firmware_offer_link_test.dart 88:5: Expected: null Actual: <Instance of 'FirmwareOffer'> "A's offer is not B's", and 131:5 "the new link's check has not answered"; green unmutated
  status: killed
- D15: a check begun for one Omi writes its offer after another Omi is attached and linked, the loader judged on the first Omi when the answer came (the code before the offer was bound to its link: checkFirmware writes whoever is linked, and the card and the install read the stored offer), so the install circle uploads to a pendant on a loader the package does not name (Omi's app checks its device session across every await: Omi_CV1_v3.0.26 app/lib/services/devices/firmware_device_session.dart isCurrent)
  kill_test: app/test/app_device/test_firmware_offer_link_test.dart ("a check begun for one Omi offers nothing to another attached and linked before it answers")
  negative_check: seen red (2026-12-08, TZ=UTC flutter test test/app_device/test_firmware_offer_link_test.dart on wf/fix-srv's app/lib/link.dart, before the fix) — test_firmware_offer_link_test.dart 70:5: Expected: null Actual: <Instance of 'FirmwareOffer'> "A's answer is not B's offer"; seen red again on the fixed tree with that code put back (Link.firmware reading only omiConnected, checkFirmware's write guard reduced to _installing, the loader judged in checkFirmware): 69:5 the same line; green unmutated
  status: killed
- D16: an offer outlives the link it was made on: after a drop the card keeps it, and a new link, the same Omi on whatever loader it now reports, shows the last link's offer until its own check answers, so the circle installs on a loader that link never measured
  kill_test: app/test/app_device/test_firmware_offer_link_test.dart ("a drop withdraws the offer; the next link has none until its own check answers")
  negative_check: seen red (2026-12-08, TZ=UTC flutter test test/app_device/test_firmware_offer_link_test.dart on wf/fix-srv's app/lib/link.dart, before the fix) — test_firmware_offer_link_test.dart 87:5: Expected: null Actual: <Instance of 'FirmwareOffer'> "the offer was made on the link that dropped"; seen red on the fixed tree with Link.firmware's `f.link == _links` clause removed, and again with `_links++` taken out of Link._link: 131:5: Expected: null Actual: <Instance of 'FirmwareOffer'> "the new link's check has not answered"; with omiConnected taken out of Link.firmware: 124:5 "the offer was made on the link that dropped"; seen red (2026-12-08, the same test, which now holds the server down across the drop, with `_changed.add(null)` taken out of Link._lost) — test_firmware_offer_link_test.dart 135: "the drop told no one, so the card stays drawn"; green unmutated
  status: killed
- D17: the install trusts the offer's loader check from when the offer was made: the bootloader the link measures is not compared with the package's list at the moment the install starts
  kill_test: app/test/app_device/test_firmware_offer_link_test.dart ("the install checks the link's measured bootloader against the offer's list as it starts")
  negative_check: seen red (2026-12-08, TZ=UTC flutter test test/app_device/test_firmware_offer_link_test.dart on wf/fix-srv's app/lib/link.dart, before the fix) — test_firmware_offer_link_test.dart 125:5: Expected: empty Actual: [params, list, upload 0, …] "a loader the offer does not name"; seen red on the fixed tree with Link.firmware's bootloader clause moved into checkFirmware (judged when the answer comes): 163:5 the same line; green unmutated
  status: killed
- D18: the phone asks for the package without the bootloader its link measured, or asks with none measured, so the server (which answers only a digest the package names, n.api) gives it no package for an approved loader, or is asked for an Omi it must not be offered to (Omi_CV1_v3.0.26 app/lib/backend/http/api/device.dart sends bootloader_sha256 only when it is valid)
  kill_test: app/test/app_device/test_firmware_update_test.dart ("the phone asks for the package with the bootloader its link measured, and without one asks nothing"); app/test/seams/test_app_to_api_test.dart ("every call the screens made, sent to the real server as formed, is taken")
  negative_check: seen red (2026-12-08, TZ=UTC flutter test, each alone in app/lib/link.dart) — GET /v1/firmware with no query: test_firmware_update_test.dart 94:5: Expected: {…} Actual: <null> Which: expected a map; asked with no measured loader: 97:7: Expected: not contains '/v1/firmware' Actual: ['/v1/firmware', '/v1/firmware'] "an unknown loader: null"; the app before the fix against wf/fix-srv's server (PLEBIAN_BIN, FIXTURE_BIN, SPEECH_DIR, RESTIC_BIN set, flutter test, whole suite): test/seams/test_app_to_api_test.dart 234:5: Expected: empty Actual: ['GET /v1/firmware → 404']; green unmutated
  status: killed
- D19: after a failed update the card keeps an offer made on the link before the Omi restarted, which no install can start from, or drops the failure: nothing installs until the app restarts, or a retry shows no failure
  kill_test: app/test/app_device/test_firmware_update_test.dart ("an update the Omi does not come back on is not counted installed")
  negative_check: seen red (2026-12-08, TZ=UTC flutter test test/app_device/test_firmware_update_test.dart, each alone in app/lib/link.dart) — no check after a failed install: test_firmware_update_test.dart 161:5: Expected: true Actual: <null>; the offer that follows not carrying the failure: 161:5: Expected: true Actual: <false>; green unmutated
  status: killed
- D20: a pendant that never answers the bootloader identity read holds the link's setup until the platform's command timeout (universal_ble's 10 s) or forever, where Omi's app waits 3 s (Omi_CV1_v3.0.26 app/lib/utils/bootloader_fingerprint.dart readBootloaderSha256)
  kill_test: app/test/app_device/test_bootloader_identity_test.dart ("an identity the Omi never answers is unknown after Omi's app's 3 s, and the link is set up")
  negative_check: seen red (2026-12-08, TZ=UTC flutter test test/app_device/test_bootloader_identity_test.dart, each alone) — no bound on the read: test_bootloader_identity_test.dart line 88: Expected: true Actual: <false> "the read ended at 3 s"; bootloaderReadWait 10 s (the test pumping 3 s): the same line; green unmutated
  status: killed
- D21: a check asked on a link gone since replaces the present link's offer with its own answer, so a pendant the package is for shows no card until its next link
  kill_test: app/test/app_device/test_firmware_offer_link_test.dart ("a check's answer for a link gone since does not replace the present link's offer")
  negative_check: seen red (2026-12-08, TZ=UTC flutter test test/app_device/test_firmware_offer_link_test.dart, checkFirmware's write guard reduced to _installing) — test_firmware_offer_link_test.dart 110:5: Expected: not null Actual: <null> "B's own offer stands"; green unmutated
  status: killed
- D22: the install checks its offer once, as it starts, then waits on the server for the images: the link the offer was made on drops and another comes up meanwhile, measuring no bootloader or one the offer does not name, and the upload begins on it
  kill_test: app/test/app_device/test_firmware_offer_link_test.dart ("nothing goes up when the link drops while the images come and the next measures", its two rows: no bootloader, one the offer does not name)
  negative_check: seen red (2026-12-08, TZ=UTC flutter test test/app_device/test_firmware_offer_link_test.dart on the tree of wf/fix-app, before installFirmware asked Link._stands again once the images had come) — test_firmware_offer_link_test.dart 209:7, both rows: Expected: empty Actual: ['upload 0', 'upload 2404', 'upload 4852', 'upload 7300', 'upload 9748'] "the upload began on a link the offer was not made on"; green with the check
  status: killed

## clauses
- [BINDING] origin: derived — C1: wall time of stored audio = X-Omi-File-Timestamp + X-Omi-Clock-Offset-Ms, the offset read from the device clock before the time sync writes the phone's (D4) kill_test: app/test/app_device/test_clock_offset_before_sync_test.dart
- [BINDING] origin: derived — C2: the phone's transport keeps at most one connection ask open per Omi: the first direct, later ones a single autoConnect Android holds through drops (D5) kill_test: app/test/app_device/test_ble_one_ask_test.dart
- [BINDING] origin: derived — C3: a link is announced only after service discovery; a link whose discovery fails is retired, and one whose audio notifications cannot be turned on is not counted as connected (D6) kill_test: app/test/app_device/test_ble_one_ask_test.dart
- [BINDING] origin: derived — C4: every link, the first included, gets the same setup (firmware revision and storage layout, codec, battery, MTU, CCC writes, time sync), and the link is asked for again until it is up, at once when Bluetooth comes back on (D7, D8) kill_test: app/test/app_device/test_relink_test.dart

- [BINDING] origin: derived — C6: every link reads the diagnostics service's installed-bootloader identity (19B10040/19B10043, Omi_CV1_v3.0.26 gatt-map.md "Installed bootloader identity"); its digest is used only when the value is 44 bytes of schema 1, status 1 (measured), algorithm 1, reserved 0, start 0 and length 65536 (Omi's app's BootloaderFingerprint.parse); anything else, no characteristic or a failed read is unknown and the link is set up all the same; a read not answered within 3 s is unknown (Omi's app's readBootloaderSha256); the phone asks GET /v1/firmware?bootloader=<the digest> and, with no digest, asks nothing; the firmware package is offered only to the attached Omi when its digest, as 64 lowercase hex, is in GET /v1/firmware's "bootloaders" (the pin's policy's approved_boot_sha256), and an offer goes with the Omi it was made for (D12, D13, D14, D18, D20) kill_test: app/test/app_device/test_firmware_update_test.dart; app/test/app_device/test_bootloader_identity_test.dart

- [BINDING] origin: derived — C7: an offer is bound to the link it was made on (a count each link set up advances, whichever Omi): Link.firmware, the one predicate the card shows and the install starts from, yields it only while that link is up and the bootloader that link measured is in the offer's "bootloaders", checked when read, and the offer being installed while the Omi restarts; the install asks the same predicate again once the images have come, before anything goes up; a drop tells the page at once; a check writes its answer only if the link it began on is still up; after a failed install the card's offer is the present link's own check's answer, marked failed (D15, D16, D17, D19, D21, D22) kill_test: app/test/app_device/test_firmware_offer_link_test.dart; app/test/app_device/test_firmware_update_test.dart

- [BINDING] origin: derived — C5: every link reads the settings service's charging status (19B10010/19B10013, one byte, 1 while charging; Omi's app's readChargingStatus) and subscribes to it in the tolerant list; an empty or failed read is null (a firmware without it), and each notification sets it and goes out to the app (D10) kill_test: app/test/app_device/test_omi_report_test.dart

## open gaps
- G003 — Omi offline storage protocol by firmware version
- G282 — the Omi simulator serves no settings service: the charging status crosses only in-memory transports
- G283 — whether the owner's firmware serves the charging status is not verified; null is tolerated
