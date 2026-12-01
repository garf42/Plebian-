#!/usr/bin/env bash
# Probe for the Omi firmware pin (prefab "Omi CV1 firmware release"): the tag firmware/omi.pin
# names resolves to the pinned commit and is Omi's newest CV1 release tag (Omi's release
# workflow creates the tag only when it publishes the release), and the tag's own workflow and
# docs name the toolchain the build uses. Prints what it found; fails on a mismatch.
set -euo pipefail
repo=$(cd "$(dirname "$0")/../../.." && pwd)
. "$repo/firmware/omi.pin"

tags=$(git ls-remote --tags "$OMI_REPO" 'refs/tags/Omi_CV1_v*')
# A lightweight tag lists its commit; an annotated one also lists the commit it peels to (^{}).
at=$(awk -v t="refs/tags/$OMI_TAG" '$2==t {c=$1} $2==t"^{}" {p=$1} END {print p ? p : c}' <<<"$tags")
newest=$(awk '{print $2}' <<<"$tags" | grep -v '\^{}$' | sed 's#refs/tags/##' | grep -E '^Omi_CV1_v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1)
echo "pin: $OMI_TAG at $OMI_COMMIT; the tag resolves to ${at:-nothing}; newest CV1 tag: $newest"
[ "$at" = "$OMI_COMMIT" ] || { echo "the tag does not resolve to the pinned commit" >&2; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git init -q "$work"
git -C "$work" sparse-checkout set --no-cone /.github/workflows/firmware_release.yml /omi/firmware/omi/BUILD.md /omi/firmware/omi/omi.conf
git -C "$work" fetch -q --depth 1 --filter=blob:none "$OMI_REPO" "$OMI_COMMIT"
git -C "$work" checkout -q FETCH_HEAD
echo "image: $(sed -n 's/^ *CI_IMAGE: *//p' "$work/.github/workflows/firmware_release.yml")"
echo "sdk: $(grep -o 'nRF Connect SDK v[0-9.]*' "$work/omi/firmware/omi/BUILD.md" | head -1)"
echo "device: $(sed -n 's/^CONFIG_BT_DIS_MODEL="\(.*\)"$/\1/p' "$work/omi/firmware/omi/omi.conf") $(sed -n 's/^CONFIG_BT_DIS_FW_REV_STR="\(.*\)"$/\1/p' "$work/omi/firmware/omi/omi.conf")"
[ "$newest" = "$OMI_TAG" ] || { echo "Omi has released a newer CV1 firmware ($newest): move firmware/omi.pin" >&2; exit 1; }
