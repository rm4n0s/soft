#!/usr/bin/env bash
# Runs tsoft in a private tmux server, in an isolated run (scripts/isolated.sh), gives it keys
# and saves its screen as text (docs/IMPLEMENTATION.md "Proof methods", method U). soft and
# tsoft are built first, with the user's Go setup, and put in PATH.
#
# Usage: scripts/tui-proof.sh <out.txt> [--size 100x30] [--proxy <fixture folder>]
#                             [--before '<command>']...
#                             [--keys '<tmux keys>' | --text '<text>' | --wait '<regex>']...
#                             -- [tsoft args]
#
#   --size WxH        the terminal's size (default 100x30)
#   --proxy <dir>     a module proxy made from fixture modules (scripts/isolated.sh --proxy)
#   --before <cmd>    a command run with bash before tsoft starts, such as 'soft install …'
#   --keys <keys>     keys for tmux send-keys, separated by spaces: 'Down Down Enter', 'q'
#   --text <text>     text typed as it is
#   --wait <regex>    wait (60 s at most) until the screen matches the extended regex
#
# Before the first action, the script waits for tsoft to draw; after each --keys and --text, for
# the screen to stop changing. The screen is saved at the end, with the run's temporary folder
# written as <root>. Exit status: 0; 1 when a wait timed out or tsoft ended early; 64 for a
# usage mistake.
set -euo pipefail

usage() {
  echo "usage: $0 <out.txt> [--size WxH] [--proxy <dir>] [--before '<cmd>']... [--keys '<keys>' | --text '<text>' | --wait '<regex>']... -- [tsoft args]" >&2
  exit 64
}

# Inside the isolated run: tui-proof.sh --inner <out> <size> <actions...> -- [tsoft args]
if [[ "${1:-}" == "--inner" ]]; then
  out="$2"
  size="$3"
  shift 3
  width="${size%x*}"
  height="${size#*x}"
  sock="$SOFT_ISOLATED_ROOT/tmux.sock"
  tm() { tmux -S "$sock" -f /dev/null "$@"; }
  actions=()
  while [[ $# -gt 0 && "$1" != "--" ]]; do
    actions+=("$1" "$2")
    shift 2
  done
  shift # --
  for ((i = 0; i < ${#actions[@]}; i += 2)); do
    if [[ "${actions[i]}" == "--before" ]]; then
      bash -c "${actions[i + 1]}" >/dev/null
    fi
  done
  cleanup() { tm kill-server 2>/dev/null || true; }
  trap cleanup EXIT
  # The pane keeps tsoft's screen when it ends, so that an early end shows why.
  cmd="tsoft"
  if [[ $# -gt 0 ]]; then
    cmd+=" $(printf '%q ' "$@")"
  fi
  tm new-session -d -s proof -x "$width" -y "$height" -e TERM=xterm-256color "$cmd; sleep 600"
  capture() { tm capture-pane -p -t proof; }
  # wait_for waits until the screen matches the regex.
  wait_for() {
    for _ in $(seq 600); do
      if capture | grep -Eq -- "$1"; then
        return 0
      fi
      sleep 0.1
    done
    echo "tui-proof.sh: the screen never matched $1:" >&2
    capture >&2
    exit 1
  }
  # settle waits until two captures 0.3 s apart are the same.
  settle() {
    local before after
    before="$(capture)"
    for _ in $(seq 100); do
      sleep 0.3
      after="$(capture)"
      if [[ "$after" == "$before" ]]; then
        return 0
      fi
      before="$after"
    done
  }
  wait_for '[^[:space:]]'
  settle
  for ((i = 0; i < ${#actions[@]}; i += 2)); do
    case "${actions[i]}" in
      --keys)
        # shellcheck disable=SC2086 # the keys are words on purpose
        tm send-keys -t proof ${actions[i + 1]}
        settle
        ;;
      --text)
        tm send-keys -t proof -l -- "${actions[i + 1]}"
        settle
        ;;
      --wait) wait_for "${actions[i + 1]}" ;;
    esac
  done
  capture | sed "s|$SOFT_ISOLATED_ROOT|<root>|g" >"$out"
  exit 0
fi

[[ $# -ge 2 ]] || usage
out="$1"
shift
size="100x30"
fixture=()
actions=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --size)
      [[ $# -ge 2 && "$2" =~ ^[0-9]+x[0-9]+$ ]] || usage
      size="$2"
      shift 2
      ;;
    --proxy)
      [[ $# -ge 2 ]] || usage
      fixture=(--proxy "$2")
      shift 2
      ;;
    --before | --keys | --text | --wait)
      [[ $# -ge 2 ]] || usage
      actions+=("$1" "$2")
      shift 2
      ;;
    --)
      shift
      break
      ;;
    *) usage ;;
  esac
done
command -v tmux >/dev/null || {
  echo "tui-proof.sh: tmux is not installed" >&2
  exit 1
}

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
mkdir -p "$(dirname "$out")"
out="$(cd "$(dirname "$out")" && pwd)/$(basename "$out")"
bin="$(mktemp -d "${TMPDIR:-/tmp}/soft-tui-proof.XXXXXX")"
trap 'rm -rf "$bin"' EXIT
(cd "$repo" && CGO_ENABLED=0 go build -o "$bin/soft" ./cmd/soft && CGO_ENABLED=0 go build -o "$bin/tsoft" ./cmd/tsoft)
PATH="$bin:$PATH" timeout -k 10 300 "$repo/scripts/isolated.sh" "${fixture[@]}" -- \
  "$repo/scripts/tui-proof.sh" --inner "$out" "$size" "${actions[@]}" -- "$@"
