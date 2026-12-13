#!/usr/bin/env bash
# The server under test on a fresh root beside its fixtures, for the app's seam drivers
# (app/test/seams, on the host) and its integration tests (on the emulator, which reaches
# the host's loopback as 10.0.2.2).
#
#   PLEBIAN_BIN=<server program> FIXTURE_BIN=<tests/fixtures CLI> serve.sh DIR
#   optional: SPEECH_DIR (the speech models), RESTIC_BIN (backups), PLEBIAN_TZ (the
#   server's zone; unset, the one whose clock stands half a day from the day's turn),
#   TAILNET_CONTROL (a test tailnet's control URL, app/tailnet/cmd/testnet: the server
#   joins it through its own tsnet, its sign-in opened as a browser would, and the
#   pairing link names its tailnet address)
#
# Prints one JSON line once the server answers: {"addr", "link", "root", "pids",
# "fixtures": {"time", "model", "s3", "omi"}} (each fixture's own line).
# Everything started keeps running; the caller kills "pids". On a failure everything
# started is stopped.
set -euo pipefail
dir=$(realpath -m "$1")
: "${PLEBIAN_BIN:?the server program}" "${FIXTURE_BIN:?the fixtures CLI}"
mkdir -p "$dir"
pids=()
trap '[ $? -eq 0 ] || { [ ${#pids[@]} -eq 0 ] || kill "${pids[@]}" 2>/dev/null; }' EXIT

# Waits for FILE to be written while PID runs: a loaded host only makes it slower, and a
# program that exits without writing it fails here, with its log.
await() { # pid file log
	while [ ! -s "$2" ]; do
		kill -0 "$1" 2>/dev/null || { echo "$3:" >&2 && cat "$3" >&2 && return 1; }
		sleep 0.1
	done
}

fixture() { # kind [args]
	local kind=$1 out="$dir/$1.json"
	shift
	: >"$out"
	"$FIXTURE_BIN" "$kind" -addr 127.0.0.1:0 "$@" >"$out" 2>"$dir/$kind.log" &
	pids+=($!)
	await $! "$out" "$dir/$kind.log"
}
fixture time
fixture model
fixture s3
fixture omi
clock=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["addr"])' "$dir/time.json")

# The root as install lays it out (server/ops/root.go), with the time fixture as its clock
# and, without TAILNET_CONTROL, no tailnet: the server listens on 127.0.0.1 alone.
root="$dir/root"
rm -rf "$root"
mkdir -p "$root/bin" "$root/data/blobs" "$root/run" "$root/secrets" "$root/home/server"
cp "$PLEBIAN_BIN" "$root/bin/plebian"
[ -n "${RESTIC_BIN:-}" ] && ln -s "$(realpath "$RESTIC_BIN")" "$root/bin/restic"
[ -n "${SPEECH_DIR:-}" ] && ln -s "$(realpath "$SPEECH_DIR")" "$root/speech"
# The release's Omi firmware package, built for the simulator's model and revision (fixture
# firmware), laid as install's FetchFirmware keeps it: the zip and its JSON in firmware/.
"$FIXTURE_BIN" firmware -out "$dir/release" >/dev/null
mkdir -p "$root/firmware" && cp "$dir/release/plebian-omi-firmware".{zip,json} "$root/firmware/"
# A page turns at 04:00 in the server's zone (PL-03). No driver's run, and no advance of
# the clock it makes, reaches a turn half a day off; in any one zone it does once a day.
tz=${PLEBIAN_TZ:-$("$FIXTURE_BIN" zone -cut 4h)}
if [ -n "${TAILNET_CONTROL:-}" ]; then tailnet='true,"control_url":"'$TAILNET_CONTROL'"'; else tailnet=false; fi
printf '{"tz":"%s","clock_source":"http://%s/now","tailnet":%s}\n' "$tz" "$clock" "$tailnet" >"$root/config.json"
# The tools runner on the same root, as its own service keeps it (the server reads the
# library and runs calls through it), up before the server.
mkdir -p "$root/workspace/outside" "$root/run/runner"
PLEBIAN_ROOT="$root" "$root/bin/plebian" runner >"$dir/runner.log" 2>&1 &
pids+=($!)
while [ ! -S "$root/run/runner/runner.sock" ]; do
	kill -0 "$!" 2>/dev/null || { echo "$dir/runner.log:" >&2 && cat "$dir/runner.log" >&2 && exit 1; }
	sleep 0.1
done
PLEBIAN_ROOT="$root" "$root/bin/plebian" serve >"$dir/serve.log" 2>&1 &
pids+=($!)
await $! "$root/run/api.json" "$dir/serve.log"
addr=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["addr"])' "$root/run/api.json")
# On the test tailnet: the box's sign-in link (api.json "login") opened at the control
# server as this host reaches it, then its tailnet address (api.json "tailnet") awaited.
api() { python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get(sys.argv[2], ""))' "$root/run/api.json" "$1" 2>/dev/null || true; }
if [ -n "${TAILNET_CONTROL:-}" ]; then
	# Bounded by tests/acceptance/tailnet_test.go's joinWait (60 s).
	signed="" joined=$((SECONDS + 60))
	while [ -z "$(api tailnet)" ]; do
		{ kill -0 "${pids[-1]}" 2>/dev/null && [ $SECONDS -lt $joined ]; } || { echo "$dir/serve.log:" >&2 && cat "$dir/serve.log" >&2 && exit 1; }
		login=$(api login)
		if [ -n "$login" ] && [ "$login" != "$signed" ]; then
			curl -sSf -o /dev/null "$TAILNET_CONTROL/auth/${login##*/auth/}" && signed=$login
		fi
		sleep 0.1
	done
fi
link=$(PLEBIAN_ROOT="$root" "$root/bin/plebian" pair | grep '^plebian://')
fx=""
for k in time model s3 omi; do fx="$fx${fx:+,}\"$k\":$(cat "$dir/$k.json")"; done
printf '{"addr":"%s","link":"%s","root":"%s","pids":[%s],"fixtures":{%s}}\n' "$addr" "$link" "$root" "$(IFS=,; echo "${pids[*]}")" "$fx"
