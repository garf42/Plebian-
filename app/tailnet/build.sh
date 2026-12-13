#!/usr/bin/env bash
# Builds the app's tailnet node (G301), a Go c-shared library, libplebian_tailnet.so.
#
#   app/tailnet/build.sh android   arm64-v8a, armeabi-v7a, x86_64 into
#                                  app/android/app/src/main/jniLibs/<abi>/ (needs ANDROID_NDK_HOME)
#   app/tailnet/build.sh linux     this host's library and the test tailnet
#                                  (cmd/testnet) into app/tailnet/build/linux/, for
#                                  app/test/device/tailnet_test.dart
#   app/tailnet/build.sh test      the Go tests, under the same tags
#   app/tailnet/build.sh tags      prints the build tags
#
# Go is the repository's (go.mod's go line, as CI installs it); cgo is required.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
cd "$here"

# The features the node keeps; tailscale.com's own registry (cmd/featuretags, v1.106.1)
# turns every other feature into its ts_omit_ tag. Kept:
#   netstack      tsnet itself (featuretags.TSNetMin)
#   nattraversal  STUN and disco hole punching for direct paths, and the re-STUN a poke
#                 asks for; without it every packet is relayed through DERP
#   ipnbus        the backend's state and login URL as they change (status, wait)
#   tailnetlock   a tailnet with Tailnet Lock on, as the box's node supports it
#   bakedroots    Let's Encrypt roots for control's TLS when the phone's store lacks them
# Left out among others: logtail (no log upload: the code is not in the library),
# portmapper (UPnP/NAT-PMP needs the gateway Android hides), useproxy, dns (the
# target is an address), serve, ssh, taildrop, osrouter (no TUN).
features=netstack,nattraversal,ipnbus,tailnetlock,bakedroots
tags() { go run tailscale.com/cmd/featuretags --min --add="$features"; }

# Reproducible: no paths, no VCS stamp; -s -w strips the symbol table and DWARF (the
# exported functions stay in the dynamic symbol table). Go's c-shared output here has no
# DT_SONAME (readelf -d); it is set to the file's own name, as the NDK's own libraries
# carry theirs.
flags=(-trimpath -buildvcs=false -buildmode=c-shared)
lib=libplebian_tailnet.so
wl="-Wl,-soname,$lib"

linux() {
	local t out=build/linux
	t=$(tags)
	mkdir -p "$out"
	CGO_ENABLED=1 go build -tags "$t" "${flags[@]}" -ldflags="-s -w -extldflags=$wl" -o "$out/$lib" .
	CGO_ENABLED=1 go build -tags "$t" -trimpath -buildvcs=false -o "$out/testnet" ./cmd/testnet
	rm -f "$out/${lib%.so}.h"
	echo "$out/$lib $(stat -c %s "$out/$lib") bytes"
}

android() {
	: "${ANDROID_NDK_HOME:?set ANDROID_NDK_HOME to the NDK}"
	local t api bin abi goarch cc ld out
	t=$(tags)
	# API level = the app's minSdk, read from its gradle file.
	api=$(sed -n 's/^[[:space:]]*minSdk[[:space:]]*=[[:space:]]*\([0-9][0-9]*\).*/\1/p' ../android/app/build.gradle.kts)
	[ -n "$api" ] || { echo "no minSdk in app/android/app/build.gradle.kts" >&2; exit 1; }
	bin="$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin"
	[ -d "$bin" ] || { echo "no NDK toolchain at $bin" >&2; exit 1; }
	for abi in arm64-v8a armeabi-v7a x86_64; do
		ld=$wl
		case $abi in
		# 16 KB pages: Android's page-size guide asks 64-bit libraries for LOAD segments
		# aligned to 16384 (developer.android.com/guide/practices/page-sizes).
		arm64-v8a) goarch=arm64 cc=aarch64-linux-android$api-clang ld="$ld,-z,max-page-size=16384" ;;
		armeabi-v7a) goarch=arm cc=armv7a-linux-androideabi$api-clang ;;
		x86_64) goarch=amd64 cc=x86_64-linux-android$api-clang ld="$ld,-z,max-page-size=16384" ;;
		esac
		out=../android/app/src/main/jniLibs/$abi
		mkdir -p "$out"
		# armeabi-v7a is ARMv7 by the ABI's definition: GOARM=7.
		GOOS=android GOARCH=$goarch GOARM=7 CGO_ENABLED=1 CC="$bin/$cc" \
			go build -tags "$t" "${flags[@]}" -ldflags="-s -w -extldflags=$ld" -o "$out/$lib" .
		rm -f "$out/${lib%.so}.h"
		# What the APK needs of it: the SONAME, and on 64-bit every LOAD segment aligned
		# to 16 KB (the page-size guide's check: readelf's LOAD alignment).
		"$bin/llvm-readelf" -d "$out/$lib" | grep -q "(SONAME).*\[$lib\]" || { echo "$out/$lib: no SONAME $lib" >&2; exit 1; }
		case $abi in arm64-v8a | x86_64)
			if "$bin/llvm-readelf" -lW "$out/$lib" | awk '$1 == "LOAD" { print $NF }' | grep -vqx 0x4000; then
				echo "$out/$lib: a LOAD segment is not 16 KB aligned" >&2
				exit 1
			fi ;;
		esac
		echo "$out/$lib $(stat -c %s "$out/$lib") bytes"
	done
}

case "${1:-}" in
tags) tags ;;
linux) linux ;;
android) android ;;
test) CGO_ENABLED=1 go test -tags "$(tags)" -p 2 -count=1 ./... ;;
*) echo "usage: $0 android|linux|test|tags" >&2; exit 2 ;;
esac
