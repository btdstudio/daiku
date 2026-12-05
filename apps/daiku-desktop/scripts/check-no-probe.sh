#!/usr/bin/env bash
# Checks that a default build holds no frame-time probe (S-0029, N1).
#
#   scripts/check-no-probe.sh [binary]
#
# Builds the frontend with VITE_DAIKU_MEASURE unset and searches it for the probe's
# names. With a binary (a default build's daiku-desktop), searches its strings too.
set -uo pipefail

app_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
names=(measure-probe measure_report)
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
fail=0

cd "$app_dir"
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
  if [ ! -f "$1" ]; then
    echo "FAIL: no binary at $1" >&2
    exit 1
  fi
  # Read the strings once: `strings | grep -q` under pipefail reports a match as a
  # failure (grep exits early and strings gets SIGPIPE).
  found=$(strings "$1")
  for n in "${names[@]}"; do
    if grep -q -- "$n" <<<"$found"; then
      echo "FAIL: '$n' found in $1" >&2
      fail=1
    fi
  done
  echo "checked: strings of $1 for ${names[*]}"
fi
[ "$fail" -eq 0 ] && echo "ok: no probe in the default build"
exit "$fail"
