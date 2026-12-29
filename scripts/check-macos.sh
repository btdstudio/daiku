#!/usr/bin/env bash
# The macOS checks. macos.yml and .githooks/pre-push both run this.
#
#   scripts/check-macos.sh [core] [bundle] [desktop]     # default: all
#
# core:    go test, the file watcher with -race, then scripts/check-cli.sh (the fixture
#          cases and the pty harness).
# bundle:  builds daiku.app, checks it and launches the app. Needs Node, and a screen
#          that is awake and unlocked.
# desktop: vet, staticcheck and tests for the desktop's Go code.
#
# Prints one line per step, and a step's output only if it fails.
set -uo pipefail

core=0
bundle=0
desktop=0
[ $# -eq 0 ] && core=1 && bundle=1 && desktop=1
for arg in "$@"; do
  case "$arg" in
    core) core=1 ;;
    bundle) bundle=1 ;;
    desktop) desktop=1 ;;
    *) echo "usage: check-macos.sh [core] [bundle] [desktop]" >&2; exit 2 ;;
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
# shellcheck disable=SC2329 # run by the trap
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

# shellcheck source=scripts/step.sh
. scripts/step.sh

# Bad daiku and git settings, so a test that reads the developer's own fails. The fix is a
# blank import of internal/core/env/cleanenv in its package.
# -fullpath keeps go test from reusing a pass from a run without these settings.
bad=$PWD/scripts/bad-settings
gotest=(env "XDG_CONFIG_HOME=$bad" "GIT_CONFIG_GLOBAL=$bad/git/config" go test -fullpath)

if [ "$core" -eq 1 ]; then
  step "go test" "${gotest[@]}" ./apps/daiku/... ./apps/daiku-fixtures/... ./apps/daiku-tui/... ./internal/...
  step "go test -race on the file watcher" "${gotest[@]}" -race ./internal/watch/...
  # Not in a step, so that each of its lines shows as it comes.
  scripts/check-cli.sh cases tui || fail=1
fi

if [ "$bundle" -eq 1 ]; then
  scripts=apps/daiku-desktop/scripts
  bin=apps/daiku-desktop/build/macos/daiku.app/Contents/MacOS
  step "build daiku.app" scripts/bundle-macos.sh &&
    step "daiku.app holds the app" test -x "$bin/daiku-desktop" &&
    step "daiku.app holds the daiku command" test -x "$bin/daiku" &&
    step "daiku.app has no measure code" "$scripts/check-no-probe.sh" "$bin/daiku-desktop"
  step "launch the app" "$scripts/purego-check.sh" --launches 3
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
  step "desktop go test (purego)" "${gotest[@]}" -tags purego "${pkgs[@]}"
  # Only backend/app has files and tests for measure.
  step "desktop go test (purego,measure)" "${gotest[@]}" -tags purego,measure ./apps/daiku-desktop/backend/app
fi

exit "$fail"
