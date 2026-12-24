#!/usr/bin/env bash
# Builds daiku and daiku-tui and checks them on Linux, Windows and macOS. CI's go job
# and scripts/check-macos.sh both run this.
#
#   scripts/check-cli.sh [cases] [tui]     # at least one
#
# cases: builds daiku and the fixtures runner, checks both case folders, and checks that
#        every command has a case.
# tui:   builds daiku-tui. Except on Windows, also builds the panictest one and runs the
#        pty harness.
#
# Prints one line per step, and a step's output only if it fails.
set -uo pipefail

usage() {
  echo "usage: check-cli.sh [cases] [tui]" >&2
  exit 2
}
cases=0
tui=0
for arg in "$@"; do
  case "$arg" in
    cases) cases=1 ;;
    tui) tui=1 ;;
    *) usage ;;
  esac
done
[ $# -gt 0 ] || usage

cd "$(dirname "$0")/.." || exit 1
# Use this module only: a go.work above the repo must not change the build.
export GOWORK=off
exe=$(go env GOEXE) || exit 1
windows=0
[ "$exe" = .exe ] && windows=1

base=${RUNNER_TEMP:-${TMPDIR:-/tmp}}
# A Windows program needs a path such as D:/a/_temp, not Git Bash's /d/a/_temp.
if command -v cygpath >/dev/null; then
  base=$(cygpath -m "$base") || exit 1
fi
tmp=$(mktemp -d "${base%/}/check-cli.XXXXXX") || exit 1
# shellcheck disable=SC2329 # run by the trap
cleanup() { rm -rf "${tmp:?}"; }
trap cleanup EXIT
trap 'exit 130' INT TERM

# shellcheck source=scripts/step.sh
. scripts/step.sh

# daiku-tui gets its own folder: tui-not-found fails if it sits beside daiku.
daiku=$tmp/bin/daiku$exe
runner=$tmp/bin/daiku-fixtures$exe
viewer=$tmp/tui/daiku-tui$exe
panic=$tmp/tui/daiku-tui-panic$exe

# The pty harness has no Windows form: goldens and unit tests cover it there.
harness=0
[ "$tui" -eq 1 ] && [ "$windows" -eq 0 ] && harness=1

have_daiku=0
have_runner=0
if [ "$cases" -eq 1 ] || [ "$harness" -eq 1 ]; then
  step "build daiku" env CGO_ENABLED=0 go build -buildvcs=false -o "$daiku" ./apps/daiku && have_daiku=1
  step "build the fixtures runner" env CGO_ENABLED=0 go build -o "$runner" ./apps/daiku-fixtures && have_runner=1
fi

if [ "$cases" -eq 1 ] && [ "$have_runner" -eq 1 ]; then
  if [ "$have_daiku" -eq 1 ]; then
    step "fixture cases" "$runner" check --bin "$daiku" --cases fixtures/cases
    step "--json cases" "$runner" check --bin "$daiku" --cases fixtures/json-cases
  fi
  step "every command and verb has a case" "$runner" coverage --cases fixtures/cases
fi

# shellcheck disable=SC2329 # run by step
pty() {
  # Build the workspace in a copy: the runner writes next to its recipes.
  cp -R fixtures/workspaces "$tmp/workspaces" &&
    rm -rf "${tmp:?}/workspaces/next-mixed/tree" &&
    "$runner" workspaces --bin "$daiku" --workspaces "$tmp/workspaces" next-mixed &&
    python3 scripts/tui-pty-check.py --bin "$viewer" --panic-bin "$panic" \
      --workspace "$tmp/workspaces/next-mixed/tree"
}

if [ "$tui" -eq 1 ]; then
  have_viewer=0
  have_panic=0
  step "build daiku-tui" env CGO_ENABLED=0 go build -buildvcs=false -o "$viewer" ./apps/daiku-tui && have_viewer=1
  if [ "$harness" -eq 1 ]; then
    step "build daiku-tui with panictest" env CGO_ENABLED=0 go build -buildvcs=false -tags panictest -o "$panic" ./apps/daiku-tui && have_panic=1
    if [ "$have_daiku$have_runner$have_viewer$have_panic" = 1111 ]; then
      step "daiku-tui pty harness" pty
    fi
  fi
fi

exit "$fail"
