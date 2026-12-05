#!/usr/bin/env bash
# Checks idle-cost.sh's default app match against the built daiku.app's binary (S-0029).
#
#   scripts/terminal/idle-cost.test.sh
set -uo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
match=$(sed -n 's/^export DAIKU_MATCH="\${2:-\(.*\)}"$/\1/p' "$here/idle-cost.sh")
if [ -z "$match" ]; then
  echo "FAIL: no default DAIKU_MATCH found in idle-cost.sh"
  exit 1
fi

fail=0
for path in \
  /Applications/daiku.app/Contents/MacOS/daiku-desktop \
  /x/apps/daiku-desktop/src-tauri/target/release/bundle/macos/daiku.app/Contents/MacOS/daiku-desktop; do
  case $path in
    *"$match"*) ;;
    *) echo "FAIL: match '$match' is not in $path"; fail=1 ;;
  esac
done
[ "$fail" -eq 0 ] && echo "ok: idle-cost.sh matches '$match'"
exit "$fail"
