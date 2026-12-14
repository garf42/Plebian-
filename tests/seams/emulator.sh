#!/usr/bin/env bash
# The app's integration tests on the running emulator (emulator-5554), from the repository
# root, with what .github/workflows/app.yml put in the environment: the skeleton (SERVER,
# PAIR_CODE, OMI_SIM, MODEL, MODEL_KEY) and the device seam (SEAM_SERVER, SEAM_PAIR_CODE,
# OMI_SEAM_SIM) against the server under test, scenario A27 on the test tailnet (the
# TAILNET_* lines tailnet.sh prints) and the platform probe; then a fingerprint enrolled and the
# biometric_signature probe (KEY_PAIR_CODE on SEAM_SERVER), the sensor touched through the
# emulator console while the probe waits on BiometricPrompt. Then A27's world demons, each
# named in A27_DEMONS as <demon>:<the check that kills it> with its world's TAILNET_* lines
# in $RUNNER_TEMP/<demon>.world (app.yml makes each with the demon's patch installed):
# tailnet_test.dart must fail in each, on that check. Fails if any of them fails.
set -u
root=$(pwd)
base=(--dart-define=PLEBIAN_COMMIT="$GITHUB_SHA" --dart-define=SEAMS=true
	--dart-define=OMI_SIM="$OMI_SIM" --dart-define=SERVER="$SERVER" --dart-define=PAIR_CODE="$PAIR_CODE"
	--dart-define=MODEL="$MODEL" --dart-define=MODEL_KEY="$MODEL_KEY"
	--dart-define=OMI_SEAM_SIM="$OMI_SEAM_SIM" --dart-define=SEAM_SERVER="$SEAM_SERVER" --dart-define=SEAM_PAIR_CODE="$SEAM_PAIR_CODE"
	--dart-define=KEY_PAIR_CODE="$KEY_PAIR_CODE")
defines=("${base[@]}"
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
held=""
for d in ${A27_DEMONS:-}; do
	demon=${d%%:*} check=${d##*:} world="$RUNNER_TEMP/${d%%:*}.world" log="$RUNNER_TEMP/${d%%:*}.log"
	w=()
	while IFS= read -r line; do w+=(--dart-define="$line"); done <"$world"
	flutter test integration_test/tailnet_test.dart -d emulator-5554 "${base[@]}" "${w[@]}" >"$log" 2>&1
	r=$?
	grep -a '"pass":false' "$log" # the reds, for the log's reader and first_red.py
	if [ $r -eq 0 ]; then
		held="$held $demon(tailnet_test.dart passed in its world)"
	elif ! grep -aqE "\"assertion\":\"$check\",\"pass\":false|A27 $check: " "$log"; then
		tail -30 "$log"
		held="$held $demon(red, but not on $check)"
	else
		echo "$demon: A27 $check red in its world, as it must be"
	fi
done
echo "integration tests: exit $tests; fingerprint enrolled: exit $enrolled; biometric_signature probe: exit $probe; A27's world demons not killed:${held:- none}"
[ $tests -eq 0 ] && [ $enrolled -eq 0 ] && [ $probe -eq 0 ] && [ -z "$held" ]
