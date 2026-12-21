#!/usr/bin/env bash
# Runs the measure build with the frame-time probe (S-0029). For AC9: the probe
# records frame gaps while you flood the pane and scroll the list.
#
#   probe.sh <workspace> [--no-build]
#
# Needs a terminal (stdin). Stdout goes to a log this script names.
set -euo pipefail

if [ $# -lt 1 ]; then
  echo "usage: probe.sh <workspace> [--no-build]" >&2
  exit 2
fi
if [ ! -d "$1/.daiku" ]; then
  echo "probe.sh: $1 is not a daiku workspace" >&2
  exit 2
fi
workspace=$(cd "$1" && pwd)
shift
build=1
for arg in "$@"; do
  case "$arg" in
    --no-build) build=0 ;;
    *)
      echo "usage: probe.sh <workspace> [--no-build]" >&2
      exit 2
      ;;
  esac
done
app_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
binary=$app_dir/build/macos/daiku.app/Contents/MacOS/daiku-desktop

cd "$app_dir"
if [ "$build" -eq 1 ]; then
  VITE_DAIKU_MEASURE=1 "$app_dir/../../scripts/bundle-macos.sh" --measure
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
build/macos now holds a measure build. Restore the default with:
  scripts/bundle-macos.sh
MSG
