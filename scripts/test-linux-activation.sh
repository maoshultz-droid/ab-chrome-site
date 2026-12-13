#!/bin/bash
# Run under dbus-run-session and xvfb-run on an isolated display.
set -euo pipefail
tmp=$(mktemp -d)
export XDG_CONFIG_HOME="$tmp"
bin/abchrome-linux --background &
pid=$!
cleanup() {
  kill "$pid" 2>/dev/null || true
  wait "$pid" || true
  rm -rf "$tmp"
}
trap cleanup EXIT
gdbus wait --session --timeout 15 io.github.maoshultz.ABChrome
if xdotool search --onlyvisible --all --pid "$pid" --name '^AB Chrome$'; then
  echo 'Unexpected visible window at login' >&2
  exit 1
fi
# A second invocation must present the original process's window.
bin/abchrome-linux
timeout 10 xdotool search --sync --onlyvisible --all --pid "$pid" --name '^AB Chrome$'
