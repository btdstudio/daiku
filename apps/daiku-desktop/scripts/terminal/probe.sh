#!/usr/bin/env bash
# Runs the measure build with the frame-time probe (S-0029). For AC9: the probe
# records frame gaps while you flood the pane and scroll the list.
#
#   probe.sh <workspace> [--no-build]
#
# Needs a terminal (stdin). Stdout goes to a log this script names.
set -euo pipefail

if [ $# -lt 1 ] || [ $# -gt 2 ] || { [ $# -eq 2 ] && [ "$2" != "--no-build" ]; }; then
  echo "usage: probe.sh <workspace> [--no-build]" >&2
  exit 2
fi
if [ ! -d "$1/.daiku" ]; then
  echo "probe.sh: $1 is not a daiku workspace" >&2
  exit 2
fi
workspace=$(cd "$1" && pwd)
app_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
binary=$app_dir/src-tauri/target/release/bundle/macos/daiku.app/Contents/MacOS/daiku-desktop

cd "$app_dir"
if [ "${2:-}" != "--no-build" ]; then
  VITE_DAIKU_MEASURE=1 npm run tauri build -- --bundles app --features measure
fi
if [ ! -x "$binary" ]; then
  echo "probe.sh: no binary at $binary" >&2
  exit 1
fi

log=$(mktemp "${TMPDIR:-/tmp}/daiku-probe.XXXXXX")
cat <<MSG
Log: $log
1. Wait for the window and the "ready" line.
2. Press Enter here to start recording ("probe recording" prints).
3. Click daiku. Run the flood, scroll the ticket list, press Ctrl+C in the pane.
4. Press Enter here to stop: the "probe ..." report prints.
5. Quit daiku with Cmd+Q.
MSG

DAIKU_APP_MEASURE_ROOT=$workspace DAIKU_APP_MEASURE_STAY=1 "$binary" | tee "$log"

cat <<MSG
Report lines: grep '^probe' $log
target/release/bundle now holds a measure build. Restore the default with:
  npm run tauri build -- --bundles app
MSG
