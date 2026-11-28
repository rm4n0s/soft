#!/usr/bin/env bash
# Installs a Glutter application on a real iOS Simulator of this Mac with soft and takes the
# Simulator's picture (docs/IMPLEMENTATION.md "Proof methods", method S; step 18.7). soft is
# built first; it runs in scripts/isolated.sh, whose proxy on disk serves the fixture module
# example.com/hello (cmd/soft/testdata/proxy/ios), and the Go command reaches the network only
# through the Go proxy, for Glutter and its dependencies, checked against the checksum database.
# soft installs the app on the Simulator (booting it), opens it, the picture is saved with
# xcrun simctl io <udid> screenshot, and soft removes the app. Whatever happened, the app is
# uninstalled, the Simulator is shut down unless it was already booted, and the app that shows the
# Simulators (the Simulator app, or DeviceHub in Xcode 27) is quit unless it was already running.
#
# Usage: scripts/ios-sim-proof.sh <out.png> [<Simulator name>]   (default: iPhone 17)
#
# Exit status: that of the first step that failed, else 0; 64 for a usage mistake.
set -euo pipefail

if [[ $# -lt 1 || $# -gt 2 || "$1" != *.png ]]; then
  echo "usage: $0 <out.png> [<Simulator name>]" >&2
  exit 64
fi
out="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
name="${2:-iPhone 17}"
repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# The UDID of the first available Simulator of that name: "    iPhone 17 (<udid>) (Shutdown)".
udid="$(xcrun simctl list devices available | sed -n "s/^    $(printf '%s' "$name" | sed 's/[][\.*^$/]/\\&/g') (\([0-9A-F-]\{36\}\)) (.*$/\1/p" | head -n 1)"
if [[ -z "$udid" ]]; then
  echo "$0: no available Simulator named $name" >&2
  exit 1
fi
booted=0
xcrun simctl list devices | grep -q "($udid) (Booted)" && booted=1
sim_running=0
pgrep -x Simulator >/dev/null && sim_running=1
hub_running=0
pgrep -x DeviceHub >/dev/null && hub_running=1

bin="$(mktemp -d "${TMPDIR:-/tmp}/soft-ios-proof.XXXXXX")"
cleanup() {
  xcrun simctl uninstall "$udid" io.example.hello >/dev/null 2>&1 || true
  if [[ $booted -eq 0 ]]; then
    # An app that ran since the Simulator booted comes back if the Simulator is shut down right
    # after it was uninstalled (Xcode 27.2); a moment later it stays gone.
    sleep 15
    xcrun simctl shutdown "$udid" >/dev/null 2>&1 || true
  fi
  if [[ $sim_running -eq 0 ]] && pgrep -x Simulator >/dev/null; then
    osascript -e 'quit app id "com.apple.iphonesimulator"' >/dev/null 2>&1 || true
  fi
  if [[ $hub_running -eq 0 ]] && pgrep -x DeviceHub >/dev/null; then
    osascript -e 'quit app id "com.apple.dt.Devices"' >/dev/null 2>&1 || true
  fi
  rm -rf "$bin"
}
trap cleanup EXIT
(cd "$repo" && CGO_ENABLED=0 go build -o "$bin/soft" ./cmd/soft)

script='set -e
export GOPROXY="$GOPROXY,https://proxy.golang.org" GOSUMDB=sum.golang.org GONOSUMDB=example.com
run() { printf "$ %s\n" "$*"; "$@"; }
run soft ios install --yes --device "$UDID" example.com/hello/cmd/hello
run soft ios list --device "$UDID"
run soft ios open --device "$UDID" hello
sleep 8
run xcrun simctl io "$UDID" screenshot "$OUT"
run soft ios remove --device "$UDID" hello
run soft ios list --device "$UDID"'
UDID="$udid" OUT="$out" PATH="$bin:$PATH" "$repo/scripts/isolated.sh" --proxy "$repo/cmd/soft/testdata/proxy/ios" -- bash -c "$script"
