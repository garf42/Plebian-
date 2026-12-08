#!/usr/bin/env bash
# The server under test on a fresh root beside its fixtures, for the app's seam drivers
# (app/test/seams, on the host) and its integration tests (on the emulator, which reaches
# the host's loopback as 10.0.2.2).
#
#   PLEBIAN_BIN=<server program> FIXTURE_BIN=<tests/fixtures CLI> serve.sh DIR
#   optional: SPEECH_DIR (the speech models), RESTIC_BIN (backups), PLEBIAN_TZ (the
#   server's zone; unset, the one whose clock stands half a day from the day's turn)
#
# Prints one JSON line once the server answers: {"addr", "link", "root", "pids",
# "fixtures": {"time", "model", "mail", "ical", "s3", "omi"}} (each fixture's own line).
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
fixture mail -user owner@example.com
fixture ical
fixture s3
fixture omi
clock=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["addr"])' "$dir/time.json")

# The root as install lays it out (server/ops/root.go), with the time fixture as its clock
# and no tailnet: the server listens on 127.0.0.1 alone.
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
printf '{"tz":"%s","clock_source":"http://%s/now","tailnet":false}\n' "$tz" "$clock" >"$root/config.json"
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
link=$(PLEBIAN_ROOT="$root" "$root/bin/plebian" pair | grep '^plebian://')
fx=""
for k in time model mail ical s3 omi; do fx="$fx${fx:+,}\"$k\":$(cat "$dir/$k.json")"; done
printf '{"addr":"%s","link":"%s","root":"%s","pids":[%s],"fixtures":{%s}}\n' "$addr" "$link" "$root" "$(IFS=,; echo "${pids[*]}")" "$fx"
