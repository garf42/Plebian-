# node: n.firmware

spec: PL-02 step 2, PL-04, PL-06 (firmware over Bluetooth); Omi firmware `omi/firmware/omi/src/lib/core/button.c`, `src/haptic.c`

## assume
[BINDING] origin: specified
- in: src.omi — Omi's firmware source (MIT) at the release tag matching the owner's device, buildable with its documented toolchain

## guarantee
[BINDING] origin: specified
- out: a DFU package equal to Omi's release at that tag plus one change: a double-tap made with no phone connected plays the 500 ms haptic
- the source diff against the tag touches only the double-tap branch
- a double-tap with a phone connected behaves exactly as in the stock firmware
- the package is built in public CI from the pinned tag and installs from the app over the same DFU path Omi's app uses
- when CI cannot build it, the build ships without it and the app hides the firmware card; nothing else depends on the DFU package

## oracle
type: derivable
risk: semantic
fixtures: the button state machine compiled for the host with a fake haptic and a fake connection flag (`tests/firmware/`: the tag's own `button.c`, `button.h` and `omi.conf`, checked equal to the tag by `firmware/build.sh`, with `host/stubs.h` and `host/harness.c`, which runs the firmware's delayed work (the 40 ms button check, the double-tap's `tap_work`) in time order on its own clock as Zephyr's system work queue does, and streams no audio, as Omi's simulator streams none; tap sequences recorded from Omi's own simulator suite at the tag); the Omi simulator's SMP server and MCUboot (`tests/fixtures/omi/smp.go`) for the app's update

## metamorphic relations
[BINDING] origin: specified
- MR-1: replay a recorded tap sequence with the connection flag on ⇒ identical notifications to the stock firmware

## demons
- D1: plays the long buzz on every double-tap, connected or not
  kill_test: tests/firmware/firmware_test.go TestLongBuzzOnlyDisconnected (and MR-1, TestConnectedTapsMatchStock)
  negative_check: seen red (2026-12-08, go test ./tests/firmware on a copy of the tree at Omi_CV1_v3.0.26, the patch's condition replaced by `if (1)`) — firmware_test.go:148: "a double-tap with a phone connected buzzed long: ["notify 5" "haptic 500" "notify 2" "notify 5"]"; MR-1 — firmware_test.go:174: "double-tap: stock ["notify 5" "notify 2" "notify 5"], patched ["notify 5" "haptic 500" "notify 2" "notify 5"]"
  status: killed
- D2: the patch reaches outside the double-tap branch (a tap window or another branch changed), so the stock firmware's behaviour changes elsewhere
  kill_test: tests/firmware/firmware_test.go TestPatchTouchesOnlyDoubleTapBranch
  negative_check: seen red (2026-12-08, go test ./tests/firmware on a copy of the tree at Omi_CV1_v3.0.26, the patch also moving DOUBLE_TAP_WINDOW 600 → 700) — firmware_test.go:215: "the patch changes button.c outside lines 358–363 (the double-tap branch)"
  status: killed
- D3: a release CI could not build the package for still offers an earlier release's package
  kill_test: tests/api/firmware_test.go TestReleaseWithoutPackageServesNone
  negative_check: seen red (2026-12-01, go test ./tests/api, FetchFirmware keeping the root's firmware directory) — "a release without the package offers one: 200 {"firmware":"3.0.24",…}"
  status: killed
- D4: the update counts as installed once the transport finishes (the reset answered), not when the Omi comes back running the package
  kill_test: app/test/app_device/test_firmware_update_test.dart ("an update the Omi does not come back on is not counted installed")
  negative_check: seen red (2026-12-01, flutter test, the image check after the restart removed) — Expected: true / Actual: <null>
  status: killed
- D5: the card offers the package to an Omi of another model or firmware revision (G004)
  kill_test: app/test/app_device/test_firmware_update_test.dart ("the card offers the package only to the Omi it is built for, and not once it runs it")
  negative_check: seen red (2026-12-01, flutter test, the model and revision comparison removed) — Expected: null / Actual: <Instance of 'FirmwareOffer'> — another firmware revision
  status: killed
- D6: the update erases the Omi's app settings after the confirm, not before it (Nordic's library order Validate, Upload, EraseStorage, Confirm, Reset broken)
  kill_test: app/test/app_device/test_firmware_update_test.dart ("install runs Omi's update and the Omi comes back on the package")
  negative_check: seen red (2026-12-01, flutter test locally, the EraseStorage step moved after Confirm in dfu) — test_firmware_update_test.dart 67:5: Which: at location [7] is 'confirm' instead of 'erase'
  status: killed
- D7: each caller gets its own SMP client on the link (its own queue and sequence numbers), so the card's check and the update, or two checks, have two requests in flight (the code as of c929867)
  kill_test: app/test/app_device/test_firmware_update_test.dart ("install runs Omi's update and the Omi comes back on the package"; "a relink's firmware check still asking the server sends its request after the update's")
  negative_check: seen red (2026-12-01, flutter test locally, OmiDevice.smp a getter making a new Smp per use, as at c929867) — test_firmware_update_test.dart 77:5: Expected: <0> Actual: <1> one SMP request in flight; 87:5: Expected: <0> Actual: <2> one SMP request in flight on the link
  status: killed
- D8: the update asks the transport for a link of its own before it starts, as Nordic's manager opens its own GATT client
  kill_test: app/test/app_device/test_firmware_update_test.dart ("install runs Omi's update and the Omi comes back on the package"); at the radio, n.app_device D5
  negative_check: seen red (2026-12-01, flutter test locally, installFirmware calling d.t.connect() before dfu) — test_firmware_update_test.dart 78:5: Expected: <1> Actual: <2> the link is asked for only once the restart dropped it
  status: killed
- D9: moving firmware/omi.pin to another Omi release leaves the agent's omi skill describing the old one (its citations, its button times, link count, quiet pause, model and revision, default name, link parameters, dock flash)
  kill_test: tests/firmware/skill_test.go TestOmiSkillMatchesPin
  negative_check: seen red (2026-12-08, TMPDIR=/tmp/gt TZ=UTC go test -count=1 -run Skill ./tests/firmware/ on a scratch copy of the pin, the skill and tests/firmware at Omi_CV1_v3.0.26, omi.pin moved to Omi_CV1_v3.0.27 at commit 0123456789abcdef0123456789abcdef01234567) — skill_test.go:59: the omi skill has no line stating ["Omi_CV1_v3.0.27" "0123456789abcdef0123456789abcdef01234567"]; skill_test.go:61: the omi skill cites no omi@0123456; skill_test.go:135: the omi skill cites omi@23c002f, not the pinned commit. The copy's CONFIG_BT_DIS_FW_REV_STR written "3.0.27" — skill_test.go:75: the omi skill has no line stating ["\"Omi CV 1\"" "`3.0.27`" "CONFIG_BT_DIS_MODEL" "CONFIG_BT_DIS_FW_REV_STR"]. The skill's name line as it stood at 3.0.24 ("advertises as \"Omi\" unless a name was written") with the 3.0.26 copies — skill_test.go:79: the omi skill has no line stating ["advertises as `Omi XXXX`" "\"Omi\", a space and the last 4 hex digits" "CONFIG_BT_DEVICE_NAME" "prepare_default_device_name"]; the test as it stood before, on the same copy, ok (it read only CONFIG_BT_DEVICE_NAME, unchanged at 3.0.26)
  status: killed
- D10: a pin move changes a value the skill states to one it already states elsewhere (the tap's 300 ms to 500, the long buzz's length, the 5 s battery refresh to 10 s), and a check that finds the value anywhere in the skill passes while the line that states it is wrong
  kill_test: tests/firmware/skill_test.go TestOmiSkillMatchesPin
  negative_check: seen red (2026-12-08, TMPDIR=/tmp/gt TZ=UTC go test -count=1 -run Skill ./tests/firmware/ on scratch copies of the pin, the skill and tests/firmware at Omi_CV1_v3.0.26, one value falsified per copy) — button.c TAP_THRESHOLD 500: skill_test.go:65: the omi skill has no line stating ["shorter than 500 ms" "within 600 ms" "hold of 3000 ms" "TAP_THRESHOLD 500" "DOUBLE_TAP_WINDOW 600" "LONG_PRESS_TIME 3000"]; button.c's capture wait `frame ? 3000 : 0`: skill_test.go:70: no line stating ["at most 3 s after the tap" "up to 3 times, 100 ms apart" "notify_double_tap" "send_tap"]; transport.c's name format " %.6s": skill_test.go:79: no line stating ["advertises as `Omi XXXXXX`" "\"Omi\", a space and the last 6 hex digits" …]; omi.conf CONFIG_BT_PERIPHERAL_PREF_TIMEOUT 400: skill_test.go:90: no line stating ["every 45-60 ms" "given up after 4 s without one" … "CONFIG_BT_PERIPHERAL_PREF_TIMEOUT 400" "fast_conn_params interval 12"]; transport.c fast_conn_params 6: skill_test.go:90: no line stating [… "every 7.5 ms while the phone reads its stored audio" … "fast_conn_params interval 6"]; transport.c BATTERY_REFRESH_INTERVAL_CONNECTED 10000: skill_test.go:94: no line stating ["sends its level every 10 s" "BATTERY_REFRESH_INTERVAL_CONNECTED 10000"], skill_test.go:95: no line stating ["every 10 s while linked and every 10 s while not" …]; dock_wake.c DOCK_WAKE_ACK_MS 500U: skill_test.go:100: no line stating ["flashes green once, dim (10%), for 500 ms" "DOCK_WAKE_ACK_MS 500" "DOCK_WAKE_LED_DUTY_PCT 10" "play_dock_ack"]
  status: killed
- D11: the oracle's copy of a tag file is edited where neither the host oracle nor the skill reads it (button.c's POWEROFF_RELEASE_WAIT_MS 60000 written 6000), so the copy the oracle and the omi skill stand on is no longer the tag's while every Go test stays green
  kill_test: firmware/build.sh (commit check, cmp) (tests/demons/n.firmware-D11.patch; demons.yml firmware job)
  negative_check: seen red (2026-12-08, firmware/build.sh locally on a copy of the tree at Omi_CV1_v3.0.26 with the patch, which applies at offset 137, OMI_WORK in the session's scratchpad; go test ./tests/firmware's host oracle green with it) — "tests/firmware/omi/button.c …/omi/firmware/omi/src/lib/core/button.c differ: char 9691, line 283", exit 1; without it build.sh passed the commit check (23c002fe), every cmp, the patch and its commit (ecac91c4), prepare (3.0.26), and stopped at the build's docker run (no Docker daemon in this session), which CI's firmware.yml runs
  status: killed
- D12: the app's CBOR writes and reads a length of 256 or more least significant byte first, so every test that decodes with the app's own codec (MemSmp) passes while the Omi's SMP server reads other lengths: its 2475-byte reassembly buffer read as 43,785, every upload packet sized past it and dropped
  kill_test: app/test/support/seam_scenario.dart firmwareUpdate against `fixture omi` (app/test/app_device/fixture_seam_test.dart on the host; app/integration_test/device_seam_test.dart on the emulator) (tests/demons/n.firmware-D12.patch)
  negative_check: seen red (2026-12-02, flutter test on the host against the server under test and fixture omi built from wf/r5-proof, the patch on 3d7b51e, the package's image at Omi's release size, n.proof D21) — fixture_seam_test.dart: TimeoutException after 0:03:30.000000, the simulator noting "smp packet longer than the reassembly buffer, dropped" 445 times after its one "smp params"; app/test/app_device/test_firmware_update_test.dart (MemSmp) green with it (+6), and the seam itself green with it while the package held a 107-byte image (one upload request); the emulator half not run with it; app.yml's app job installs it after the suite (red n.firmware-D12, fixture_seam_test.dart against the server under test and fixture omi), not yet seen red there
  status: killed
- D13: the install waits for 30% while the Omi charges, stricter than Omi's app, which starts an update on the charger at any level (omi@2fd0a9d app/lib/utils/firmware_update_battery.dart canStartFirmwareUpdate; G097, G140); or the card's circle asks without the charging status while the install asks with it
  kill_test: app/test/app_device/test_firmware_update_test.dart ("a charging Omi below the battery line updates"); app/test/app/screens_test.dart ("the Omi page's firmware card: Plebian's build of the Omi's own revision, installed by its circle", the circle at 29% on the charger)
  negative_check: seen red (2026-12-04, flutter test on a whole-tree copy) — FirmwareOffer.batteryAllows ignoring charging (as before the fix): test_firmware_update_test.dart 117:5: Expected: non-empty / Actual: [] "the update started on the charger"; the card passing null for charging: screens_test.dart: Bad state: No element (no install circle at 29% on the charger)
  status: killed
- D14: the package's JSON names no bootloader, or not the tag's policy's (build.sh writing its JSON without firmware/meta.py on the tag's policy, or meta.py writing a list of its own), so the package Plebian offers only to a pendant whose bootloader it names is offered to none
  kill_test: tests/firmware/meta_test.go TestPackageMetaNamesApprovedBootloaders; tests/seams/firmware_proof_test.go TestFirmwareToProof
  negative_check: seen red (2026-12-08, TMPDIR=/tmp/gt TZ=UTC go test -count=1 ./tests/firmware/... ./tests/seams/... on whole-tree copies) — meta.py writing "bootloaders": []: meta_test.go:50: the package's JSON {"tag":"Omi_CV1_vX","commit":"c0ffee","model":"Omi CV 1","firmware":"3.0.0","bootloaders":[]} names bootloaders []; the tag's policy approves ["6cfd4a70a715c8885dd86db96eb97286590852dd4b0f28d9f7374faad235cad1" "c80cf2fd68b67328c9c7692391a21f87630b266698c2ae9e251967f3e43da086"]; build.sh writing the JSON with its former printf (tag, commit, model, firmware only): firmware_proof_test.go:74: firmware/build.sh does not write the package's JSON with firmware/meta.py on the tag's policy
  status: killed
- D15: the build takes a policy that approves no bootloader (no list, null, an empty list) or names one that is not a SHA-256 in 64 lowercase hex characters, and ships a package no pendant's reading can match
  kill_test: tests/firmware/meta_test.go TestPackageMetaRefusesPolicyWithoutLoaders; firmware/build.sh (meta.py before the build, set -e)
  negative_check: seen red (2026-12-08, TMPDIR=/tmp/gt TZ=UTC go test -count=1 ./tests/firmware/... on a whole-tree copy, meta.py's `not boot` check removed) — meta_test.go:76: an empty list: a policy {"approved_boot_sha256":[]} gave "{\"tag\":\"Omi_CV1_vX\",\"commit\":\"c0ffee\",\"model\":\"Omi CV 1\",\"firmware\":\"3.0.0\",\"bootloaders\":[]}\n" (<nil>)
  status: killed

## clauses
- [BINDING] origin: derived — C1: the package is Omi's own release build at the pinned tag and commit (its workflow's build-only path: prepare, the build in the tag's digest-pinned image with its MCUboot reproduction check, the CV1 simulator gate, stage) with the patch committed on top, and the oracle's copy of the source is the tag's (D2) kill_test: tests/firmware/firmware_test.go TestPatchTouchesOnlyDoubleTapBranch; firmware/build.sh (commit check, cmp)
- [BINDING] origin: derived — C2: the root's firmware directory holds exactly the release's package, checked by its .sha256 and read through, or nothing (D3) kill_test: tests/api/firmware_test.go TestReleaseWithoutPackageServesNone
- [BINDING] origin: derived — C3: the card shows only for a linked Omi whose DIS model and firmware revision are the package's and whose running image is not the package's (D5) kill_test: app/test/app_device/test_firmware_update_test.dart
- [BINDING] origin: derived — C4: installed means the Omi came back within Omi's app's three minutes with the package's hash as its active image (D4) kill_test: app/test/app_device/test_firmware_update_test.dart; app/test/support/seam_scenario.dart firmwareUpdate against `fixture omi`
- [BINDING] origin: derived — C5: the update is SMP write commands on the one link the app holds (DeviceTransport), in the order and sizes of Nordic's library as Omi's app sets it (confirm-only, app settings erased, one request in flight, 4-byte alignment), so it never asks Android for a second connection (n.app_device C2); one SMP client per linked Omi (OmiDevice.smp) carries the card's checks and the update, so one request is in flight on the link whoever asks (D6, D7, D8) kill_test: app/test/app_device/test_firmware_update_test.dart ("install runs Omi's update and the Omi comes back on the package"; "a relink's firmware check still asking the server sends its request after the update's"); app/test/support/seam_scenario.dart firmwareUpdate
- [BINDING] origin: derived — C6: the agent's omi skill (server/tools/skills/omi/SKILL.md) names the tag and commit firmware/omi.pin names, every omi@ citation is that commit, and every file it cites is named by its path from the repository's root; each value it takes from the tag's button.c, omi.conf, main.c, haptic.c, battery_guard.h, safe_mode.c, transport.c and dock_wake.c (copies firmware/build.sh checks equal to the tag's) is the copy's, in the line that states it beside the constant it cites (D9, D10) kill_test: tests/firmware/skill_test.go TestOmiSkillMatchesPin. What it cites from Omi's app and docs (30%, 20%, 5%, three minutes, the guide's estimates, 25.5 mm, 150 mAh, the support advice after an update that did not install) and from battery.c, mic.c, custody.h, capture_mute.c, rtc.c, unit_id.c and Kconfig is not held to the tag by a test

- [BINDING] origin: derived — C7: the install starts, and its circle shows, while the linked Omi charges or at 30% battery or more (FirmwareOffer.batteryAllows(battery, charging), the charging status required of every caller), as Omi's app's canStartFirmwareUpdate (D13) kill_test: app/test/app_device/test_firmware_update_test.dart; app/test/app/screens_test.dart

- [BINDING] origin: derived — C8: the package's JSON (firmware/meta.py, run by firmware/build.sh before the long build) names as "bootloaders" the tag's omi/firmware/bootloader/cv1-bootloader-policy.json approved_boot_sha256, every one in its order, read from the tag's file at build time (its copy here checked equal to it); a policy approving none, or naming anything but a SHA-256 in 64 lowercase hex characters, fails the build and writes no JSON (D14, D15) kill_test: tests/firmware/meta_test.go; tests/seams/firmware_proof_test.go TestFirmwareToProof

## open gaps
- G004 — the owner's Omi model and firmware version
