#!/bin/bash
# SPIKE: sample CPU% and RSS once a second for the daiku spike app and for
# Ghostty, then print averages and sums per app (N4).
#
# The app's cost is its main process plus the WebKit helpers (WebContent, GPU,
# Networking) it is responsible for. WebKit helpers are children of launchd, not
# of the app, so they are matched by macOS's "responsible pid" (what Activity
# Monitor groups by). The shells and programs running inside the terminal
# (zsh, claude) are the same work in both apps, so they are listed apart and not
# added to the totals.
#
# Usage: idle-cost.sh <seconds> [daiku-path-substring] [ghostty-comm]
#   defaults: "daiku-spike.app/Contents/MacOS/" and "ghostty"
set -euo pipefail

secs="${1:?usage: idle-cost.sh <seconds> [daiku-path-substring] [ghostty-comm]}"
export DAIKU_MATCH="${2:-daiku-spike.app/Contents/MacOS/}"
export GHOSTTY_MATCH="${3:-ghostty}"
export SECS="$secs"

exec python3 - <<'PY'
import ctypes, os, subprocess, time

secs = int(os.environ["SECS"])
daiku_match = os.environ["DAIKU_MATCH"]
ghostty_match = os.environ["GHOSTTY_MATCH"].lower()

lib = ctypes.CDLL(None)
responsible = lib.responsibility_get_pid_responsible_for_pid
responsible.argtypes = [ctypes.c_int]
responsible.restype = ctypes.c_int


def procs():
    out = subprocess.run(
        ["ps", "-axo", "pid=,ppid=,pcpu=,rss=,command="], capture_output=True, text=True
    ).stdout
    rows = {}
    for line in out.splitlines():
        parts = line.split(None, 4)
        if len(parts) < 5:
            continue
        pid, ppid, cpu, rss, cmd = int(parts[0]), int(parts[1]), float(parts[2]), int(parts[3]), parts[4]
        rows[pid] = (ppid, cpu, rss, cmd)
    return rows


def descendants(rows, roots):
    found, frontier = set(), set(roots)
    while frontier:
        kids = {p for p, r in rows.items() if r[0] in frontier and p not in found and p not in roots}
        found |= kids
        frontier = kids
    return found


def classify(rows):
    d_roots = [p for p, r in rows.items() if daiku_match in r[3].split(" ")[0]]
    g_roots = [p for p, r in rows.items() if os.path.basename(r[3].split(" ")[0]).lower() == ghostty_match]
    d_host = set(d_roots)
    if d_roots:
        for p, r in rows.items():
            if "com.apple.WebKit." in r[3]:
                try:
                    if responsible(p) in d_roots:
                        d_host.add(p)
                except Exception:
                    pass
    g_host = set(g_roots)
    d_kids = descendants(rows, d_roots) - d_host
    g_kids = descendants(rows, g_roots) - g_host
    return {"daiku": d_host, "ghostty": g_host}, {"daiku": d_kids, "ghostty": g_kids}


print(f"sampling for {secs} s (daiku: '{daiku_match}', ghostty: '{ghostty_match}') ...")
series = {"daiku": [], "ghostty": []}
last = {"daiku": {}, "ghostty": {}}
kids_last = {"daiku": {}, "ghostty": {}}
for _ in range(secs):
    rows = procs()
    host, kids = classify(rows)
    for app in series:
        cpu = sum(rows[p][1] for p in host[app] if p in rows)
        rss = sum(rows[p][2] for p in host[app] if p in rows)
        if host[app]:
            series[app].append((cpu, rss))
        last[app] = {p: rows[p][3].split(" ")[0].rsplit("/", 1)[-1] for p in host[app] if p in rows}
        kids_last[app] = {p: rows[p][3][:60] for p in kids[app] if p in rows}
    time.sleep(1)

print()
for app, label in (("daiku", "daiku (app + WebKit helpers)"), ("ghostty", "ghostty")):
    s = series[app]
    if not s:
        print(f"{label}: no process found")
        continue
    n = len(s)
    print(
        f"{label}: avg CPU {sum(c for c, _ in s) / n:.1f}% (sum), "
        f"avg RSS {sum(r for _, r in s) / n / 1024:.1f} MiB, "
        f"peak RSS {max(r for _, r in s) / 1024:.1f} MiB, {n} samples"
    )
    for p, name in sorted(last[app].items()):
        print(f"    pid {p}  {name}")
    for p, cmd in sorted(kids_last[app].items()):
        print(f"    (inside, not counted) pid {p}  {cmd}")

# footprint counts dirty and compressed memory, which RSS misses (one reading, at the end).
for app in ("daiku", "ghostty"):
    pids = sorted(last[app])
    if not pids:
        continue
    args = ["footprint"]
    for p in pids:
        args += ["-p", str(p)]
    out = subprocess.run(args, capture_output=True, text=True).stdout.splitlines()
    # The per-process "Footprint:" headers and the "Summary Footprint:" total. (The
    # TOTAL table row is Dirty/Clean/Reclaimable, not the footprint.)
    keep = [l.strip() for l in out if "Footprint:" in l and not l.startswith(" ")]
    if keep:
        print(f"\nfootprint [{app}] (end of run):")
        for line in keep:
            print("   ", line)
PY
