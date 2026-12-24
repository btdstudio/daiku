# shellcheck shell=bash
# Sourced by check-cli.sh and check-macos.sh.
#
# step <name> <command...> prints one line with the result and the time, and the
# command's output only if it fails. A failed step sets fail=1 and returns 1.
#
# Set tmp, a folder for the log, before sourcing.

log=${tmp:?set tmp before sourcing step.sh}/log
# shellcheck disable=SC2034 # fail is read by the script that sources this
fail=0

step() {
  local name=$1 start=$SECONDS
  shift
  if "$@" >"$log" 2>&1; then
    echo "ok   $name ($((SECONDS - start))s)"
  else
    echo "FAIL $name ($((SECONDS - start))s)"
    cat "$log"
    # shellcheck disable=SC2034
    fail=1
    return 1
  fi
}
