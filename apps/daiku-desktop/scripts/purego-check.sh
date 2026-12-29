#!/usr/bin/env bash
# AC4 of S-0060: does the Wails desktop app hold up on purego (no cgo)?
#
#   purego-check.sh [--cgo] [--launches N]
#
# Builds the page and the check build, then:
#   1. runs the transport check once (100 MiB over a stream with credit, plus
#      the inline-script probe), cap 120 s;
#   2. runs the guard check once (S-0065: bound call, hash and pushState pass,
#      a navigation to https://example.com/ is refused), cap 30 s, one retry
#      (Wails #6698);
#   3. cold-launches the app N times (default 50), cap 15 s each.
# Prints one line per run and a summary. Exits 1 on any failure.
#
# --cgo builds with cgo instead (CGO_ENABLED=1, no purego tag): the fallback if
# purego fails. Run on a Mac with an awake, unlocked display.
set -uo pipefail

# Build from this module only: a go.work above the repo must not change the build.
export GOWORK=off

cgo=0
launches=50
while [ $# -gt 0 ]; do
  case "$1" in
    --cgo) cgo=1 ;;
    --launches)
      shift
      launches=${1:-}
      case "$launches" in '' | *[!0-9]*) echo "--launches needs a number" >&2; exit 2 ;; esac
      ;;
    *) echo "usage: purego-check.sh [--cgo] [--launches N]" >&2; exit 2 ;;
  esac
  shift
done

root=$(cd "$(dirname "$0")/../../.." && pwd)
app="$root/apps/daiku-desktop"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
binary="$tmp/daiku-desktop"
mkdir "$tmp/home"

cd "$app" || exit 1
[ -d node_modules ] || npm ci || exit 1
npm run build >/dev/null || { echo "page build failed" >&2; exit 1; }

cd "$root" || exit 1
if [ "$cgo" -eq 1 ]; then
  backend="cgo"
  CGO_ENABLED=1 go build -tags production,check -o "$binary" ./apps/daiku-desktop || exit 1
else
  backend="purego"
  CGO_ENABLED=0 go build -tags purego,production,check -o "$binary" ./apps/daiku-desktop || exit 1
fi

fail=0

# run <mode> <cap seconds> <result prefix>: sets $line to the result line (or
# empty) and returns the app's exit status. The app gets a HOME of its own, so it
# doesn't touch the developer's saved view state.
run() {
  HOME=$tmp/home DAIKU_APP_CHECK=$1 perl -e "alarm $2; exec @ARGV" "$binary" >"$tmp/out" 2>"$tmp/err"
  local status=$?
  line=$(grep -m1 "^$3" "$tmp/out" || true)
  return "$status"
}

echo "backend: $backend"

run transport 120 "transport "
status=$?
if [ "$status" -ne 0 ] || [ "${line#transport ok }" = "$line" ]; then
  fail=1
  transport="FAIL (exit $status) ${line:-no result line}"
  tail -n 5 "$tmp/err" >&2
else
  transport="ok"
fi
echo "transport: ${line:-none}"

# The guard check passes when the page reports guard:hash=1:push=1:call=1 and the
# guard logged a refusal of https://example.com on stderr, with no path.
guard="FAIL"
for attempt in 1 2; do
  run guard 30 "guard "
  status=$?
  if [ "$status" -eq 0 ] && [ "${line#guard ok }" != "$line" ] &&
    grep -q "^daiku: navigation refused: https://example.com$" "$tmp/err"; then
    guard="ok"
    break
  fi
  [ "$attempt" -eq 1 ] && echo "guard: retry after (exit $status) ${line:-no result line}"
done
if [ "$guard" != "ok" ]; then
  fail=1
  guard="FAIL (exit $status) ${line:-no result line}"
  tail -n 5 "$tmp/err" >&2
fi
echo "guard: ${line:-none}"

ok=0
for i in $(seq 1 "$launches"); do
  run launch 15 "loaded "
  status=$?
  if [ "$status" -eq 0 ] && [ "${line#loaded }" != "$line" ] && [ "${line##*errors=}" = "0" ]; then
    ok=$((ok + 1))
    echo "launch $i: $line"
  else
    fail=1
    echo "launch $i: FAIL (exit $status) ${line:-no loaded line}"
    tail -n 3 "$tmp/err" >&2
  fi
done

echo "summary: backend=$backend transport=$transport guard=$guard launches=$ok/$launches"
exit "$fail"
