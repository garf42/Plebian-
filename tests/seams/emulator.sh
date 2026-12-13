#!/usr/bin/env bash
# The app's integration tests on the running emulator (emulator-5554), from the repository
# root, with what .github/workflows/app.yml put in the environment: the skeleton (SERVER,
# PAIR_CODE, OMI_SIM, MODEL, MODEL_KEY) and the device seam (SEAM_SERVER, SEAM_PAIR_CODE,
# OMI_SEAM_SIM) against the server under test, scenario A27 on the test tailnet (the
# TAILNET_* lines tailnet.sh prints) and the platform probe; then a fingerprint enrolled and the
# biometric_signature probe (KEY_PAIR_CODE on SEAM_SERVER), the sensor touched through the
# emulator console while the probe waits on BiometricPrompt. Fails if any of them fails.
set -u
root=$(pwd)
defines=(--dart-define=PLEBIAN_COMMIT="$GITHUB_SHA" --dart-define=SEAMS=true
	--dart-define=OMI_SIM="$OMI_SIM" --dart-define=SERVER="$SERVER" --dart-define=PAIR_CODE="$PAIR_CODE"
	--dart-define=MODEL="$MODEL" --dart-define=MODEL_KEY="$MODEL_KEY"
	--dart-define=OMI_SEAM_SIM="$OMI_SEAM_SIM" --dart-define=SEAM_SERVER="$SEAM_SERVER" --dart-define=SEAM_PAIR_CODE="$SEAM_PAIR_CODE"
	--dart-define=KEY_PAIR_CODE="$KEY_PAIR_CODE"
	--dart-define=TAILNET_CONTROL="${TAILNET_CONTROL:-}" --dart-define=TAILNET_BOX="${TAILNET_BOX:-}" --dart-define=TAILNET_PAIR_CODE="${TAILNET_PAIR_CODE:-}"
	--dart-define=TAILNET_OMI_SIM="${TAILNET_OMI_SIM:-}" --dart-define=TAILNET_MODEL="${TAILNET_MODEL:-}" --dart-define=TAILNET_MODEL_KEY="${TAILNET_MODEL_KEY:-}")
cd app || exit 1
flutter test integration_test/skeleton_test.dart integration_test/device_seam_test.dart integration_test/tailnet_test.dart integration_test/platform_probe_test.dart -d emulator-5554 "${defines[@]}"
tests=$?
# gap: the emulator's PIN and the enrollment's rounds (one a second) have no source (proposed gap).
python3 "$root/tests/seams/enroll_finger.py" 1111 180
enrolled=$?
(while :; do adb emu finger touch 1 >/dev/null; sleep 1; adb emu finger remove 1 >/dev/null; done) &
toucher=$!
flutter test integration_test/keystore_probe_test.dart -d emulator-5554 "${defines[@]}"
probe=$?
kill $toucher
echo "integration tests: exit $tests; fingerprint enrolled: exit $enrolled; biometric_signature probe: exit $probe"
[ $tests -eq 0 ] && [ $enrolled -eq 0 ] && [ $probe -eq 0 ]
