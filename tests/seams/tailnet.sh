#!/usr/bin/env bash
# Scenario A27's world for the emulator, which reaches this host's loopback as 10.0.2.2:
# the test tailnet (app/tailnet/cmd/testnet: logins required, a GET of a login URL signs
# the node in), the server under test joined to it through its own tsnet beside its
# fixtures (serve.sh with TAILNET_CONTROL), a pairing code for the link that names the
# box's tailnet address, the model fixture's answer, and an Omi simulator of its own.
#
#   PLEBIAN_BIN=<server> FIXTURE_BIN=<tests/fixtures CLI> TESTNET_BIN=<testnet> tailnet.sh DIR
#   optional: SPEECH_DIR, as serve.sh takes it
#
# Prints what app/integration_test/tailnet_test.dart takes, as KEY=VALUE lines for
# GITHUB_ENV: TAILNET_CONTROL, TAILNET_BOX, TAILNET_PAIR_CODE, TAILNET_OMI_SIM,
# TAILNET_MODEL, TAILNET_MODEL_KEY. Everything started keeps running.
set -euo pipefail
dir=$(realpath -m "$1")
: "${PLEBIAN_BIN:?the server program}" "${FIXTURE_BIN:?the fixtures CLI}" "${TESTNET_BIN:?the test tailnet (app/tailnet/build.sh linux)}"
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$dir"

# testnet serves until its standard input closes: a sleep holds it open.
sleep infinity | "$TESTNET_BIN" -auth -host 10.0.2.2 -no-box >"$dir/testnet.json" 2>"$dir/testnet.log" &
while [ ! -s "$dir/testnet.json" ]; do
	jobs -r | grep -q . || { echo "$dir/testnet.log:" >&2 && cat "$dir/testnet.log" >&2 && exit 1; }
	sleep 0.1
done
j() { python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))[sys.argv[2]])' "$@"; }

TAILNET_CONTROL=$(j "$dir/testnet.json" control) "$here/serve.sh" "$dir/serve" >"$dir/serve.json"
python3 - "$dir/serve.json" "$(j "$dir/testnet.json" phone_control)" <<'EOF'
import json, sys, urllib.parse, urllib.request
s = json.load(open(sys.argv[1]))
model = s["fixtures"]["model"]
req = urllib.request.Request("http://%s/control/script" % model["addr"], method="POST", headers={"Content-Type": "application/json"},
                             data=json.dumps({"steps": [], "default": {"text": "Wednesday, down by the culvert."}}).encode())
urllib.request.urlopen(req).read()
link = urllib.parse.parse_qs(urllib.parse.urlparse(s["link"]).query)
print("TAILNET_CONTROL=%s" % sys.argv[2])
print("TAILNET_BOX=%s" % link["addr"][0])
print("TAILNET_PAIR_CODE=%s" % link["code"][0])
print("TAILNET_MODEL=http://%s/anthropic" % model["addr"])
print("TAILNET_MODEL_KEY=%s" % model["key"])
EOF

"$FIXTURE_BIN" omi -addr 0.0.0.0:0 >"$dir/omi.json" 2>"$dir/omi.log" &
while [ ! -s "$dir/omi.json" ]; do
	kill -0 $! 2>/dev/null || { echo "$dir/omi.log:" >&2 && cat "$dir/omi.log" >&2 && exit 1; }
	sleep 0.1
done
echo "TAILNET_OMI_SIM=http://10.0.2.2:$(j "$dir/omi.json" addr | sed 's/.*://')"
