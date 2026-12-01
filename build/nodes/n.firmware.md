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
- when CI cannot build it, the build ships without it and the app hides the firmware card; nothing else depends on this node

## oracle
type: derivable
risk: semantic
fixtures: the button state machine compiled for the host with a fake haptic and a fake connection flag (`tests/firmware/`: the tag's own `button.c`, `button.h` and `omi.conf`, checked equal to the tag by `firmware/build.sh`, with `host/stubs.h` and `host/harness.c`; tap sequences recorded from Omi's own simulator suite at the tag); the Omi simulator's SMP server and MCUboot (`tests/fixtures/omi/smp.go`) for the app's update

## metamorphic relations
[BINDING] origin: specified
- MR-1: replay a recorded tap sequence with the connection flag on ⇒ identical notifications to the stock firmware

## demons
- D1: plays the long buzz on every double-tap, connected or not
  kill_test: tests/firmware/firmware_test.go TestLongBuzzOnlyDisconnected (and MR-1, TestConnectedTapsMatchStock)
  negative_check: seen red (2026-12-01, go test ./tests/firmware, the patch's condition replaced by `if (1)`) — "a double-tap with a phone connected buzzed long: [notify 5 notify 2 haptic 500 notify 5]"; MR-1 — "double-tap: stock [notify 5 notify 2 notify 5], patched [notify 5 notify 2 haptic 500 notify 5]"
  status: killed
- D2: the patch reaches outside the double-tap branch (a tap window or another branch changed), so the stock firmware's behaviour changes elsewhere
  kill_test: tests/firmware/firmware_test.go TestPatchTouchesOnlyDoubleTapBranch
  negative_check: seen red (2026-12-01, go test ./tests/firmware, the patch also moving DOUBLE_TAP_WINDOW 600 → 700) — "the patch changes button.c outside lines 220–226 (the double-tap branch)"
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

## clauses
- [BINDING] origin: derived — C1: the package is Omi's own release build at the pinned tag and commit (its workflow's build-only path: prepare, the CV1 simulator gate, the build in the tag's digest-pinned image, stage) with the patch committed on top, and the oracle's copy of the source is the tag's (D2) kill_test: tests/firmware/firmware_test.go TestPatchTouchesOnlyDoubleTapBranch; firmware/build.sh (commit check, cmp)
- [BINDING] origin: derived — C2: the root's firmware directory holds exactly the release's package, checked by its .sha256 and read through, or nothing (D3) kill_test: tests/api/firmware_test.go TestReleaseWithoutPackageServesNone
- [BINDING] origin: derived — C3: the card shows only for a linked Omi whose DIS model and firmware revision are the package's and whose running image is not the package's (D5) kill_test: app/test/app_device/test_firmware_update_test.dart
- [BINDING] origin: derived — C4: installed means the Omi came back within Omi's app's three minutes with the package's hash as its active image (D4) kill_test: app/test/app_device/test_firmware_update_test.dart; app/test/support/seam_scenario.dart firmwareUpdate against `fixture omi`
- [BINDING] origin: derived — C5: the update is SMP write commands on the one link the app holds (DeviceTransport), in the order and sizes of Nordic's library as Omi's app sets it (confirm-only, app settings erased, one request in flight, 4-byte alignment), so it never asks Android for a second connection (n.app_device C2) kill_test: app/test/app_device/test_firmware_update_test.dart ("install runs Omi's update and the Omi comes back on the package"); app/test/support/seam_scenario.dart firmwareUpdate

## open gaps
- G004 — the owner's Omi model and firmware version
