#!/usr/bin/env bash
# The macOS checks. CI's macOS jobs and .githooks/pre-push both run this.
#
#   scripts/check-macos.sh [core] [desktop]     # default: both
#
# core:    go test, the file watcher with -race, the fixture cases, the pty harness.
# desktop: vet, staticcheck and tests for the desktop's Go code.
#
# Prints one line per step, and a step's output only if it fails.
set -uo pipefail

core=0
desktop=0
[ $# -eq 0 ] && core=1 && desktop=1
for arg in "$@"; do
  case "$arg" in
    core) core=1 ;;
    desktop) desktop=1 ;;
    *) echo "usage: check-macos.sh [core] [desktop]" >&2; exit 2 ;;
  esac
done
if [ "$(uname)" != Darwin ]; then
  echo "check-macos.sh: needs macOS" >&2
  exit 2
fi

cd "$(dirname "$0")/.." || exit 1
# Use this module only: a go.work above the repo must not change the build.
export GOWORK=off
tmp=$(mktemp -d)
dist=apps/daiku-desktop/dist
stub='<!doctype html><!-- check-macos.sh stub -->'
cleanup() {
  # Remove the stub page, but never a real build.
  if [ "$(cat "$dist/index.html" 2>/dev/null)" = "$stub" ]; then
    rm -f "$dist/index.html"
    rmdir "$dist" 2>/dev/null
  fi
  rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

fail=0
step() {
  local name=$1 start=$SECONDS
  shift
  if "$@" >"$tmp/log" 2>&1; then
    echo "ok   $name ($((SECONDS - start))s)"
  else
    echo "FAIL $name ($((SECONDS - start))s)"
    cat "$tmp/log"
    fail=1
  fi
}

build() {
  # daiku-tui gets its own folder: tui-not-found fails if it sits beside daiku.
  mkdir -p "$tmp/bin" "$tmp/tui" &&
    CGO_ENABLED=0 go build -buildvcs=false -o "$tmp/bin/daiku" ./apps/daiku &&
    CGO_ENABLED=0 go build -o "$tmp/bin/daiku-fixtures" ./apps/daiku-fixtures &&
    CGO_ENABLED=0 go build -buildvcs=false -o "$tmp/tui/daiku-tui" ./apps/daiku-tui &&
    CGO_ENABLED=0 go build -buildvcs=false -tags panictest -o "$tmp/tui/daiku-tui-panic" ./apps/daiku-tui
}

cases() { "$tmp/bin/daiku-fixtures" check --bin "$tmp/bin/daiku" --cases "$1"; }

pty() {
  # Build the workspace in a copy: the runner writes next to its recipes.
  cp -R fixtures/workspaces "$tmp/workspaces" &&
    rm -rf "$tmp/workspaces/next-mixed/tree" &&
    "$tmp/bin/daiku-fixtures" workspaces --bin "$tmp/bin/daiku" --workspaces "$tmp/workspaces" next-mixed &&
    python3 scripts/tui-pty-check.py --bin "$tmp/tui/daiku-tui" \
      --panic-bin "$tmp/tui/daiku-tui-panic" --workspace "$tmp/workspaces/next-mixed/tree"
}

if [ "$core" -eq 1 ]; then
  step "go test" go test ./apps/daiku/... ./apps/daiku-fixtures/... ./apps/daiku-tui/... ./internal/...
  step "go test -race on the file watcher" go test -race ./internal/watch/...
  step "build" build
  step "fixture cases" cases fixtures/cases
  step "--json cases" cases fixtures/json-cases
  step "daiku-tui pty harness" pty
fi

if [ "$desktop" -eq 1 ]; then
  export CGO_ENABLED=0
  # go:embed needs a dist/ with a file.
  if [ ! -e "$dist/index.html" ]; then
    mkdir -p "$dist"
    printf '%s\n' "$stub" >"$dist/index.html"
  fi
  # Never apps/daiku-desktop/...: node_modules holds a Go package.
  pkgs=(./apps/daiku-desktop ./apps/daiku-desktop/backend/...)
  for tags in purego purego,check purego,measure; do
    step "desktop vet ($tags)" go vet -tags "$tags" "${pkgs[@]}"
    step "desktop staticcheck ($tags)" go tool staticcheck -tags "$tags" "${pkgs[@]}"
  done
  step "desktop go test (purego)" go test -tags purego "${pkgs[@]}"
  # Only backend/app has files and tests for measure.
  step "desktop go test (purego,measure)" go test -tags purego,measure ./apps/daiku-desktop/backend/app
fi

exit "$fail"
