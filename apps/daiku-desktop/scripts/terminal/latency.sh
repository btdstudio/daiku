#!/bin/bash
# Build and run the keystroke latency tool (N1). Run it from a Ghostty
# window that is not the target. It needs Accessibility and Screen Recording for
# that terminal.
#
# 1. In the target, at an empty screen line, run (steady cursor):
#      Ghostty:  printf '\e[2 q'; cat >/dev/null
#      daiku:    printf '\e[2 q\e[?12l'; cat >/dev/null   (also no xterm.js blink)
# 2. Here:              latency.sh --label ghostty-idle
# 3. Click the target during the countdown, then leave keyboard and mouse alone.
#    Ctrl-C in the target ends cat afterwards.
#
# Options: --samples N (300), --label NAME, --csv FILE, --delay SECONDS (5)
set -euo pipefail

src="$(cd "$(dirname "$0")" && pwd)/latency.swift"
out="$(mktemp -d "${TMPDIR:-/tmp}/daiku-latency.XXXXXX")"
trap 'rm -rf "$out"' EXIT
swiftc -O -swift-version 5 "$src" -o "$out/latency"
"$out/latency" "$@"
