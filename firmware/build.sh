#!/usr/bin/env bash
# Plebian's Omi firmware package: Omi's own release build (.github/workflows/firmware_release.yml,
# build-only path) at the tag firmware/omi.pin names, with firmware/long-buzz.patch committed on
# top. Runs where that workflow runs: Linux amd64 with Docker (CI).
#
#   firmware/build.sh OUT_DIR
#
# Writes OUT_DIR/plebian-omi-firmware.zip (the OTA zip Omi's packaging makes), its .sha256, and
# plebian-omi-firmware.json (firmware/meta.py: the tag, the commit built, the DIS model and
# firmware revision the package is for, and the bootloaders the tag's policy approves). OMI_WORK
# (default: a temporary directory) keeps the Omi checkout, its nRF Connect SDK workspace and the
# simulator's cache between runs.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
repo=$(dirname "$here")
mkdir -p "$1"
out=$(cd "$1" && pwd)
. "$here/omi.pin"
work=${OMI_WORK:-$(mktemp -d)}
src=$work/omi
mkdir -p "$work"

# 1. The tag, at its pinned commit. The SDK workspace (omi/firmware/v2.9.0) survives a rerun.
[ -d "$src/.git" ] || git init -q "$src"
# The tag's .gitignore keeps the SDK workspace and Python's __pycache__ out of the source the
# simulator gate stamps, as in Omi's full checkout (the gate reports a changed tree as dirty).
git -C "$src" sparse-checkout set --no-cone /omi/firmware/ /.github/workflows/firmware_release.yml /.gitignore
git -C "$src" fetch -q --depth 1 "$OMI_REPO" "+refs/tags/$OMI_TAG:refs/tags/$OMI_TAG"
git -C "$src" checkout -qf --detach "refs/tags/$OMI_TAG"
git -C "$src" clean -qfdx -e /omi/firmware/v2.9.0/
built=$(git -C "$src" rev-parse HEAD)
[ "$built" = "$OMI_COMMIT" ] || { echo "$OMI_TAG is at $built, not the pinned $OMI_COMMIT" >&2; exit 1; }

# 2. The host oracle (tests/firmware) tests the tag's own files, the agent's omi skill states
#    the values of these (tests/firmware/skill_test.go), and firmware/meta.py is tested on the
#    tag's bootloader policy (tests/firmware/meta_test.go).
core=$src/omi/firmware/omi/src/lib/core
cmp "$repo/tests/firmware/omi/button.c" "$core/button.c"
cmp "$repo/tests/firmware/omi/button.h" "$core/button.h"
cmp "$repo/tests/firmware/omi/omi.conf" "$src/omi/firmware/omi/omi.conf"
cmp "$repo/tests/firmware/omi/battery_guard.h" "$core/battery_guard.h"
for f in main.c haptic.c safe_mode.c; do cmp "$repo/tests/firmware/omi/$f" "$src/omi/firmware/omi/src/$f"; done
cmp "$repo/tests/firmware/omi/transport.c" "$core/transport.c"
cmp "$repo/tests/firmware/omi/dock_wake.c" "$src/omi/firmware/omi/src/dock_wake.c"
policy=$src/omi/firmware/bootloader/cv1-bootloader-policy.json
cmp "$repo/tests/firmware/omi/cv1-bootloader-policy.json" "$policy"
cmp "$repo/tests/firmware/omi/Kconfig" "$src/omi/firmware/omi/Kconfig"
# Every file the omi skill cites under omi@<commit> (a backticked path after an omi@ citation,
# up to a plebian: one on the same line) is in the tag's tree. The checkout is sparse, so git's
# tree is asked, not the disk.
cited=$(python3 -I -B - "$repo/server/tools/skills/omi/SKILL.md" <<'PY'
import re, sys
for line in open(sys.argv[1]):
    omi = False
    for m in re.finditer(r"`([^`]*)`|omi@[0-9a-f]+|plebian:", line):
        if m.group(1) is None:
            omi = m.group(0) != "plebian:"
        elif omi and "/" in m.group(1) and not re.search(r"\s", m.group(1)):
            print(m.group(1))
PY
)
[ -n "$cited" ] || { echo "the omi skill cites no file of $OMI_TAG" >&2; exit 1; }
for p in $cited; do
  git -C "$src" cat-file -e "$OMI_COMMIT:$p" 2>/dev/null || { echo "the omi skill cites $p, which $OMI_TAG does not have" >&2; exit 1; }
done

# 3. The one change, as a commit on the tag (dated as the tag's commit, so its id is the same each run).
git -C "$src" apply "$here/long-buzz.patch"
when=$(git -C "$src" log -1 --format=%cI)
GIT_AUTHOR_DATE=$when GIT_COMMITTER_DATE=$when git -C "$src" -c user.name=Plebian -c user.email=plebian@users.noreply.github.com \
  commit -qam "Plebian: the longest buzz on a double-tap with no phone connected"
built=$(git -C "$src" rev-parse HEAD)

# 4. Omi's workflow, build-only path, step for step: prepare (stamps the version into omi.conf),
#    the build in its digest-pinned image (which also proves two clean MCUboot builds give the
#    same boot region), the CV1 simulator gate, and stage (packages the OTA zip, refusing without
#    the gate's passing report for exactly this source and version, or with a boot region the
#    tag's omi/firmware/bootloader policy does not pin).
cd "$src"
export GITHUB_OUTPUT=$work/meta VERSION_INPUT= PUBLISH= INCLUDE_NETWORK_CORE=false
: > "$GITHUB_OUTPUT"
python3 omi/firmware/scripts/ci/cv1_release.py prepare
ver=$(sed -n 's/^ver=//p' "$GITHUB_OUTPUT")
image=$(sed -n 's/^ *CI_IMAGE: *//p' .github/workflows/firmware_release.yml)
[ -n "$ver" ] && [ -n "$image" ] || { echo "the tag's workflow names no version or image" >&2; exit 1; }
# The package's JSON before the long build, so a policy naming no bootloader stops it here.
model=$(sed -n 's/^CONFIG_BT_DIS_MODEL="\(.*\)"$/\1/p' omi/firmware/omi/omi.conf)
python3 -I -B "$here/meta.py" "$OMI_TAG" "$built" "$model" "$ver" "$policy" > "$work/plebian-omi-firmware.json"
# The MCUboot proof's report names the commit built and the run, as the tag's workflow passes
# them (omi/firmware/scripts/ci/prove_cv1_bootloader.py source_sha, run_id, run_attempt).
docker run --rm -v "$src/omi/firmware:/omi/firmware" -e CMAKE_PREFIX_PATH=/opt/toolchains \
  -e GITHUB_SHA="$built" -e GITHUB_RUN_ID="${GITHUB_RUN_ID:-0}" -e GITHUB_RUN_ATTEMPT="${GITHUB_RUN_ATTEMPT:-0}" "$image" \
  bash /omi/firmware/scripts/ci/build-cv1.sh
if [ "$(stat -c %u omi/firmware/v2.9.0)" != "$(id -u)" ]; then sudo chown -R "$(id -u):$(id -g)" omi/firmware; fi
python3 omi/firmware/omi/sim/scenario_runner.py --cache "$work/cv1-sim" --jobs 4 --fuzz-seeds 40 \
  --firmware-version "$ver" --report "$work/sim-report.json"
rm -rf "$work/assets"
BUILD=omi/firmware/v2.9.0/build SIM_REPORT=$work/sim-report.json OUT=$work/assets GITHUB_SHA=$built \
  GITHUB_RUN_ID=${GITHUB_RUN_ID:-0} GITHUB_RUN_ATTEMPT=${GITHUB_RUN_ATTEMPT:-0} GITHUB_REPOSITORY=${GITHUB_REPOSITORY:-local} \
  python3 omi/firmware/scripts/ci/cv1_release.py stage

# 5. Plebian's release assets.
cp "$work/assets/Omi_CV1_OTA_v$ver.zip" "$out/plebian-omi-firmware.zip"
(cd "$out" && sha256sum plebian-omi-firmware.zip > plebian-omi-firmware.zip.sha256)
cp "$work/plebian-omi-firmware.json" "$out/plebian-omi-firmware.json"
ls -l "$out"
