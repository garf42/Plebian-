#!/usr/bin/env bash
# v013.sh <dir>: fetches v0.1.3's release tarball for this machine's architecture, and the
# sha256 published beside it, from this repository's own release into <dir>, and prints the
# tarball's path: A28's PLEBIAN_V013_ARTIFACT. A28 checks the one against the other
# (root_made_by_v013). Reads GITHUB_REPOSITORY and, when set, GITHUB_SERVER_URL.
set -eu
dir=$1
arch=$(dpkg --print-architecture)
base="${GITHUB_SERVER_URL:-https://github.com}/${GITHUB_REPOSITORY:?}/releases/download/v0.1.3"
mkdir -p "$dir"
for f in "plebian-linux-$arch.tar.gz" "plebian-linux-$arch.tar.gz.sha256"; do
  curl -sSfL --retry 5 --retry-all-errors -o "$dir/$f" "$base/$f"
done
echo "$dir/plebian-linux-$arch.tar.gz"
