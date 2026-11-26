#!/usr/bin/env bash
# Builds the Android APK: the Go gateway as a native library, then Gradle.
#
# The gateway stage is the part that is easy to get wrong from memory. Two
# flags are load-bearing and neither is guessable from the Gradle files:
#
#   CGO_ENABLED=0   Android has no libc the NDK free here would link against,
#                   and a cgo build would end the portable-single-binary
#                   guarantee the release pipeline depends on.
#   -tags tsnet     The embedded Tailscale node (internal/tunnel/tsnet_embedded.go
#                   is behind that tag). Without it the APK ships a gateway whose
#                   Tailscale card reports "this build has no embedded Tailscale",
#                   because there is no `tailscale` binary on the device to fall
#                   back to. `make cross-arm64` passes the same tag, so a binary
#                   installed through Settings -> Update carries it too.
#
# Usage:
#   scripts/build-android.sh            debug APK (default)
#   scripts/build-android.sh --release  release APK (needs signing config)
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

VARIANT="Debug"
GRADLE_TASK="assembleDebug"
if [[ "${1:-}" == "--release" ]]; then
    VARIANT="Release"
    GRADLE_TASK="assembleRelease"
fi

BIN="android/app/src/main/jniLibs/arm64-v8a/lib9router.so"
CLOUDFLARED="android/app/src/main/jniLibs/arm64-v8a/libcloudflared.so"

if [[ ! -f "$CLOUDFLARED" ]]; then
    echo "error: $CLOUDFLARED is missing." >&2
    echo "It is built from the patched cloudflared (see android/patches/) and is gitignored." >&2
    exit 1
fi

echo "==> gateway -> $BIN (android/arm64, -tags tsnet)"
mkdir -p "$(dirname "$BIN")"
CGO_ENABLED=0 GOOS=android GOARCH=arm64 \
    go build -tags tsnet -trimpath -ldflags="-s -w" -o "$BIN" ./cmd/9router-go/
ls -lh "$BIN"

# A build that silently lost the tag is the failure this checks for: the APK
# would install, the card would render, and only pressing Start would reveal
# that the node is not in the binary.
if ! strings "$BIN" | grep -q "tailscale.com/tsnet"; then
    echo "error: the built gateway does not contain tsnet; the tag was not applied." >&2
    exit 1
fi

echo "==> gradle $GRADLE_TASK"
cd android
./gradlew "$GRADLE_TASK"
echo "==> done: android/app/build/outputs/apk/$(echo "$VARIANT" | tr '[:upper:]' '[:lower:]')/"
