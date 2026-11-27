#!/usr/bin/env bash
# Runs gsoft isolated (scripts/isolated.sh) in a headless Wayland compositor
# (scripts/headless-wayland.sh), waits until its window is mapped, and saves a screenshot of it
# (docs/IMPLEMENTATION.md "Proof methods", method D). soft and gsoft are built first, with the
# user's Go setup, and put in PATH.
#
# Usage: scripts/proof.sh <out.png> [--size 900x600] [--after <seconds>] [--x11]
#                         [--proxy <fixture folder>] [--before '<command>']...
#                         [--during '<command>']... -- [gsoft args]
#
#   --x11             run under a headless X server (scripts/headless-x11.sh) on Glutter's X11
#                     backend instead, so that --during can type and click with xdotool (no tool
#                     in this setup types into a Wayland window); the window is at 0,0
#   --size WxH        the output's size; the window fills it (default 900x600)
#   --after <s>       seconds to wait after the window appeared (default 1)
#   --proxy <dir>     a module proxy made from fixture modules (scripts/isolated.sh --proxy)
#   --before <cmd>    a command run with bash before gsoft starts, such as 'soft install …'
#   --during <cmd>    a command run with bash while the window is shown, before the wait of
#                     --after: swaymsg, a second gsoft and the like
#
# Needs sway, swaymsg, grim and jq; with --x11, Xvfb, xdotool and ImageMagick's import. Exit
# status: 0; 1 when no window appeared or gsoft ended early; 2 when a tool is missing; 64 for a
# usage mistake.
set -euo pipefail

usage() {
  echo "usage: $0 <out.png> [--size WxH] [--after <s>] [--proxy <dir>] [--before '<cmd>']... [--during '<cmd>']... -- [gsoft args]" >&2
  exit 64
}

# Inside the compositor: proof.sh --inner <out> <after> <wayland|x11> <actions...> -- [gsoft args]
if [[ "${1:-}" == "--inner" ]]; then
  out="$2"
  after="$3"
  display="$4"
  shift 4
  before=()
  during=()
  while [[ $# -gt 0 && "$1" != "--" ]]; do
    case "$1" in
      --before) before+=("$2") ;;
      --during) during+=("$2") ;;
    esac
    shift 2
  done
  shift # --
  for cmd in "${before[@]}"; do
    bash -c "$cmd" >/dev/null
  done
  gsoft "$@" &
  app=$!
  trap 'kill $app 2>/dev/null || true; wait $app 2>/dev/null || true' EXIT
  mapped=0
  for _ in $(seq 1 300); do
    if ! kill -0 "$app" 2>/dev/null; then
      wait "$app" 2>/dev/null || true
      echo "proof.sh: gsoft ended before it mapped a window" >&2
      exit 1
    fi
    if [[ "$display" == x11 ]]; then
      if xdotool search --onlyvisible --name '^Soft$' >/dev/null 2>&1; then
        mapped=1
        break
      fi
    elif [[ "$(swaymsg -t get_tree 2>/dev/null | jq '[.. | objects | select((.pid? // 0) > 0)] | length')" -gt 0 ]]; then
      mapped=1
      break
    fi
    sleep 0.1
  done
  if [[ "$mapped" -ne 1 ]]; then
    echo "proof.sh: no window was mapped within 30 seconds" >&2
    exit 1
  fi
  for cmd in "${during[@]}"; do
    bash -c "$cmd"
  done
  sleep "$after"
  if [[ "$display" == x11 ]]; then
    import -window root "$out"
  else
    grim "$out"
  fi
  exit 0
fi

[[ $# -ge 2 ]] || usage
out="$1"
shift
size="900x600"
after="1"
display="wayland"
fixture=()
actions=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --size)
      [[ $# -ge 2 && "$2" =~ ^[0-9]+x[0-9]+$ ]] || usage
      size="$2"
      shift 2
      ;;
    --after)
      [[ $# -ge 2 && "$2" =~ ^[0-9.]+$ ]] || usage
      after="$2"
      shift 2
      ;;
    --x11)
      display="x11"
      shift
      ;;
    --proxy)
      [[ $# -ge 2 ]] || usage
      fixture=(--proxy "$2")
      shift 2
      ;;
    --before | --during)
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
tools=(sway swaymsg grim jq)
[[ "$display" == x11 ]] && tools=(Xvfb xdotool import)
for tool in "${tools[@]}"; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "proof.sh: $tool is not installed" >&2
    exit 2
  fi
done

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
mkdir -p "$(dirname "$out")"
out="$(cd "$(dirname "$out")" && pwd)/$(basename "$out")"
bin="$(mktemp -d "${TMPDIR:-/tmp}/soft-proof.XXXXXX")"
trap 'rm -rf "$bin"' EXIT
(cd "$repo" && CGO_ENABLED=0 go build -o "$bin/soft" ./cmd/soft && CGO_ENABLED=0 go build -o "$bin/gsoft" ./cmd/gsoft)
headless=("$repo/scripts/headless-wayland.sh")
[[ "$display" == x11 ]] && headless=(env GLUTTER_BACKEND=x11 "$repo/scripts/headless-x11.sh")
PATH="$bin:$PATH" HEADLESS_SIZE="$size" HEADLESS_FLOATING=0 timeout -k 10 300 \
  "$repo/scripts/isolated.sh" "${fixture[@]}" -- \
  "${headless[@]}" -- \
  "$repo/scripts/proof.sh" --inner "$out" "$after" "$display" "${actions[@]}" -- "$@"
