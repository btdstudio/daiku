#!/usr/bin/env bash
# Checks that a default build holds no frame-time probe (S-0029, N1).
#
#   scripts/check-no-probe.sh [binary]
#
# Builds the frontend with VITE_DAIKU_MEASURE unset and searches it for the probe's
# names. With a binary (a default build's daiku-desktop, Go in build/macos/daiku.app
# or Tauri), searches its strings too, for the Go measure names as well.
set -uo pipefail

app_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
names=(measure-probe measure_report)
# Not searched: MeasureRoot exists in both Go builds, and the embedded page's bridge
# table names MeasureShown, MeasureReady and MeasureFailed. MeasureReport and the env
# names are enough: all the Go measure methods live in one tagged file.
binary_names=("${names[@]}" MeasureReport DAIKU_APP_MEASURE_ROOT DAIKU_APP_MEASURE_STAY)
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
fail=0

# The caller's relative path must survive the cd below.
binary=${1:-}
case "$binary" in
  "" | /*) ;;
  *) binary=$PWD/$binary ;;
esac

cd "$app_dir" || exit 1
if ! log=$(unset VITE_DAIKU_MEASURE; npx vite build --outDir "$out" --emptyOutDir 2>&1); then
  echo "$log" >&2
  echo "FAIL: vite build failed" >&2
  exit 1
fi
for n in "${names[@]}"; do
  if grep -rl -- "$n" "$out" >/dev/null; then
    echo "FAIL: '$n' found in the default frontend bundle" >&2
    fail=1
  fi
done
echo "checked: default frontend bundle ($(find "$out" -type f | wc -l | tr -d ' ') files) for ${names[*]}"

if [ $# -ge 1 ]; then
  if [ ! -f "$binary" ]; then
    echo "FAIL: no binary at $binary" >&2
    exit 1
  fi
  # Read the strings once: `strings | grep -q` under pipefail reports a match as a
  # failure (grep exits early and strings gets SIGPIPE).
  found=$(strings "$binary")
  for n in "${binary_names[@]}"; do
    if grep -q -- "$n" <<<"$found"; then
      echo "FAIL: '$n' found in $binary" >&2
      fail=1
    fi
  done
  echo "checked: strings of $binary for ${binary_names[*]}"
fi
[ "$fail" -eq 0 ] && echo "ok: no probe in the default build"
exit "$fail"
