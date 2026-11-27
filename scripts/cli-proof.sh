#!/usr/bin/env bash
# Runs commands of soft in an isolated run with a module proxy made from fixture modules
# (docs/IMPLEMENTATION.md "Proof methods", method T): soft is built first, with the user's Go
# setup, and put in PATH; then each command is printed after "$ " and run with bash, one after
# the other, stopping at the first that fails. Wrap it in scripts/transcript.sh to keep the
# output as a proof.
#
# Usage: scripts/cli-proof.sh <fixture folder> -- '<command>' ['<command>'...]
#
# Exit status: that of the first command that failed, else 0; 64 for a usage mistake.
set -euo pipefail

if [[ $# -lt 3 || "$2" != "--" ]]; then
  echo "usage: $0 <fixture folder> -- '<command>' ['<command>'...]" >&2
  exit 64
fi
fixture="$1"
shift 2

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
bin="$(mktemp -d "${TMPDIR:-/tmp}/soft-proof-bin.XXXXXX")"
trap 'rm -rf "$bin"' EXIT
(cd "$repo" && CGO_ENABLED=0 go build -o "$bin/soft" ./cmd/soft)

script='set -e'
for cmd in "$@"; do
  script+=$'\n'"printf '%s\\n' $(printf '%q' "\$ $cmd")"$'\n'"$cmd"
done
PATH="$bin:$PATH" "$repo/scripts/isolated.sh" --proxy "$fixture" -- bash -c "$script"
