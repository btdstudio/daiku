#!/usr/bin/env bash
# Runs the measure build with the frame-time probe (S-0029). For AC9: the probe
# records frame gaps while you flood the pane and scroll the list.
#
#   probe.sh <workspace> [--no-build] [--tauri]
#
# Measures the Go app by default; --tauri measures the Tauri app (until S-0068).
#
# Needs a terminal (stdin). Stdout goes to a log this script names.
set -euo pipefail

if [ $# -lt 1 ]; then
  echo "usage: probe.sh <workspace> [--no-build] [--tauri]" >&2
  exit 2
fi
if [ ! -d "$1/.daiku" ]; then
  echo "probe.sh: $1 is not a daiku workspace" >&2
  exit 2
fi
workspace=$(cd "$1" && pwd)
shift
build=1
app=go
for arg in "$@"; do
  case "$arg" in
    --no-build) build=0 ;;
    --tauri) app=tauri ;;
    *)
      echo "usage: probe.sh <workspace> [--no-build] [--tauri]" >&2
      exit 2
      ;;
  esac
done
app_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
if [ "$app" = tauri ]; then
  binary=$app_dir/src-tauri/target/release/bundle/macos/daiku.app/Contents/MacOS/daiku-desktop
else
  binary=$app_dir/build/macos/daiku.app/Contents/MacOS/daiku-desktop
fi

cd "$app_dir"
if [ "$build" -eq 1 ]; then
  if [ "$app" = tauri ]; then
    VITE_DAIKU_MEASURE=1 npm run tauri build -- --bundles app --features measure
  else
    VITE_DAIKU_MEASURE=1 "$app_dir/../../scripts/bundle-macos.sh" --measure
  fi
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

if [ "$app" = tauri ]; then
  restore="npm run tauri build -- --bundles app"
  where="target/release/bundle"
else
  restore="scripts/bundle-macos.sh"
  where="build/macos"
fi
cat <<MSG
Report lines: grep '^probe' $log
$where now holds a measure build. Restore the default with:
  $restore
MSG
