#!/usr/bin/env bash
# Checks cold-start.sh against stub binaries (N-0032). The App workflow runs it.
#
#   scripts/cold-start.test.sh
set -uo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
fail=0

stub() { printf '#!/usr/bin/env bash\n%s\n' "$2" >"$dir/$1"; chmod +x "$dir/$1"; }
now='$(perl -MTime::HiRes=time -e "printf \"%d\", time*1000")'

stub raf "echo \"ready $now raf\""
stub timer "echo \"ready $now timer\""
stub hang "exec sleep 30" # exec: a child would keep the output pipe open past the alarm
stub boom "echo 'measure: boom' >&2; exit 1"

# check <name> <stub> <want status> <want text in stderr> [want stdout digits]
check() {
  local name=$1 bin=$2 want=$3 text=$4 digits=${5:-}
  local out err status
  err=$(mktemp)
  out=$("$here/cold-start.sh" "$dir/$bin" "$dir" 3 2>"$err")
  status=$?
  if [ "$status" -ne "$want" ] || { [ -n "$text" ] && ! grep -q -- "$text" "$err"; }; then
    echo "FAIL $name (status $status, stderr: $(cat "$err"))"
    fail=1
  elif [ -n "$digits" ] && ! [[ $out =~ ^[0-9]+$ ]]; then
    echo "FAIL $name (stdout: $out)"
    fail=1
  else
    echo "PASS $name"
  fi
  rm -f "$err"
}

check "raf passes and prints the ms" raf 0 "" digits
check "timer fails" timer 1 "from the timer"
start=$SECONDS
check "no ready fails at the cap" hang 1 "no ready within 10 s"
elapsed=$((SECONDS - start))
if [ "$elapsed" -gt 20 ]; then echo "FAIL cap took ${elapsed}s"; fail=1; else echo "PASS cap took ${elapsed}s"; fi
check "exit without ready shows status and reason" boom 1 "status 1"
check "exit without ready shows the reason" boom 1 "boom"

exit "$fail"
