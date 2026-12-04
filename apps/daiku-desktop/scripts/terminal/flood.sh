#!/bin/bash
# Make the two 100 MB flood files for the throughput test (N2) and print
# the commands to time in each terminal. Usage: flood.sh [dir]
set -euo pipefail

dir="${1:-$(mktemp -d "${TMPDIR:-/tmp}/daiku-flood.XXXXXX")}"
mkdir -p "$dir"
mib=100
bytes=$((mib * 1024 * 1024))

# Plain text: numbered lines, about 80 columns.
python3 - "$dir/plain.txt" "$bytes" <<'PY'
import sys
path, limit = sys.argv[1], int(sys.argv[2])
line = "{:09d} the quick brown fox jumps over the lazy dog 0123456789 abcdefghijklmnopqrstuvwxyz\n"
written, n = 0, 0
with open(path, "w") as f:
    while written < limit:
        s = line.format(n)
        f.write(s)
        written += len(s)
        n += 1
PY

# SGR colour: long lines (about 600 columns), a colour change every few characters.
python3 - "$dir/sgr-long.txt" "$bytes" <<'PY'
import sys
path, limit = sys.argv[1], int(sys.argv[2])
written, n = 0, 0
with open(path, "w") as f:
    while written < limit:
        parts = []
        for i in range(60):
            c = 31 + (n + i) % 7
            parts.append("\x1b[1;%dmword%02d\x1b[0m " % (c, i))
        s = "".join(parts) + "\n"
        f.write(s)
        written += len(s)
        n += 1
PY

ls -l "$dir"
cat <<MSG

Run in each terminal (Ghostty, then the daiku app's terminal pane). Note the wall time and
whether the last line is on screen within 1 s of the prompt returning.

  time cat "$dir/plain.txt"
  time cat "$dir/sgr-long.txt"

Responsiveness: scroll the ticket list while a cat above runs, and watch for
dropped frames. Also try Ctrl-C during 'yes' and count how long output takes to
stop (bar: 200 ms).

Remove the files with: rm -r "$dir"
MSG
