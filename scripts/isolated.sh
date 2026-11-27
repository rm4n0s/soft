#!/usr/bin/env bash
# Runs a command away from the user's own files (docs/SPEC.md §18.1): Soft's folders, the home
# folder and the XDG folders (and with them the menu, the icons and the autostart folder) are in a
# new temporary folder, which is removed afterwards. The session bus is taken out of the
# environment, so that nothing reaches the user's tray or notifications.
#
# Usage: scripts/isolated.sh [--keep] -- <command> [args...]
#
#   --keep   do not remove the temporary folder; its path is printed on standard error
#
# Inside the command:
#   SOFT_STATE_DIR, SOFT_DATA_DIR, SOFT_BIN_DIR      Soft's folders
#   HOME, XDG_CONFIG_HOME, XDG_STATE_HOME,
#   XDG_CACHE_HOME, XDG_DATA_HOME, XDG_RUNTIME_DIR,
#   TMPDIR                                           folders inside the temporary folder
#   SOFT_ISOLATED_ROOT                               the temporary folder
#   DBUS_SESSION_BUS_ADDRESS                         unset
#   GOPATH, GOMODCACHE, GOCACHE                      Go's own, as before (when go is installed):
#                                                    under the new HOME, go would fill a module
#                                                    cache of its own for every run
#
# Exit status: the command's own; 64 for a usage mistake.
set -euo pipefail

usage() {
  echo "usage: $0 [--keep] -- <command> [args...]" >&2
  exit 64
}

keep=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --keep)
      keep=1
      shift
      ;;
    --)
      shift
      break
      ;;
    *) usage ;;
  esac
done
[[ $# -gt 0 ]] || usage

root="$(mktemp -d "${TMPDIR:-/tmp}/soft-iso.XXXXXX")"
chmod 700 "$root"
cleanup() {
  if [[ $keep -eq 1 ]]; then
    echo "isolated.sh: kept $root" >&2
  else
    # The Go command makes the files of a module cache read-only; give the rights back first.
    chmod -R u+w "$root" 2>/dev/null || true
    rm -rf "$root"
  fi
}
trap cleanup EXIT

mkdir -m 700 "$root/home" "$root/state" "$root/data" "$root/bin" "$root/xdg-config" \
  "$root/xdg-state" "$root/xdg-cache" "$root/xdg-data" "$root/run" "$root/tmp"

if command -v go >/dev/null 2>&1; then
  GOPATH="$(go env GOPATH)"
  GOMODCACHE="$(go env GOMODCACHE)"
  GOCACHE="$(go env GOCACHE)"
  export GOPATH GOMODCACHE GOCACHE
fi

export SOFT_ISOLATED_ROOT="$root"
export SOFT_STATE_DIR="$root/state"
export SOFT_DATA_DIR="$root/data"
export SOFT_BIN_DIR="$root/bin"
export HOME="$root/home"
export XDG_CONFIG_HOME="$root/xdg-config"
export XDG_STATE_HOME="$root/xdg-state"
export XDG_CACHE_HOME="$root/xdg-cache"
export XDG_DATA_HOME="$root/xdg-data"
export XDG_RUNTIME_DIR="$root/run"
export TMPDIR="$root/tmp"
unset DBUS_SESSION_BUS_ADDRESS GOBIN

# Run the command and keep its exit status; the trap removes the folder.
set +e
"$@"
status=$?
exit "$status"
