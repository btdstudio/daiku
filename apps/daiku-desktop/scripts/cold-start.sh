#!/usr/bin/env bash
# One cold start of the measure build (N-0032). Prints the run's ready epoch-ms.
#
#   cold-start.sh <binary> <workspace> <run>
#
# Fails with a message on stderr when ready doesn't come, or comes from the timer.
set -uo pipefail

if [ $# -ne 3 ]; then
  echo "usage: cold-start.sh <binary> <workspace> <run>" >&2
  exit 2
fi
binary=$1
workspace=$2
run=$3

# measureFallback (3 s, backend/app/measure.go) is the app's own wait for a
# frame. Keep this cap well above it plus start-up. COLD_START_CAP_S is for the test.
cap_s=${COLD_START_CAP_S:-10}

err=$(mktemp)
trap 'rm -f "$err"' EXIT

out=$(DAIKU_APP_MEASURE_ROOT="$workspace" perl -e "alarm $cap_s; exec @ARGV" "$binary" 2>"$err")
status=$?
line=$(grep -m1 '^ready ' <<<"$out" || true)

if [ -z "$line" ]; then
  if [ "$status" -eq 142 ]; then
    echo "cold start run $run: no ready within $cap_s s. Is the display awake and unlocked?" >&2
  else
    echo "cold start run $run: the app exited (status $status) without ready" >&2
    tail -n 5 "$err" >&2
  fi
  exit 1
fi

read -r _ ms source <<<"$line"
case "$source" in
  raf)
    echo "$ms"
    ;;
  timer)
    echo "cold start run $run: ready came from the timer, so no frame painted within 3 s. Is the display awake and unlocked?" >&2
    exit 1
    ;;
  *)
    echo "cold start run $run: unexpected ready line: $line" >&2
    exit 1
    ;;
esac
