#!/usr/bin/env python3
"""Decide what to rerun in a finished run whose macOS jobs may have had no runner.

    rerun-starved.py <attempt> < jobs.json

`jobs.json` is what `repos/<repo>/actions/runs/<id>/attempts/<attempt>/jobs` returns.
A job is starved if it was cancelled, has no runner and no steps, and has a `macos`
runner label. Prints one line, the flags for `gh run rerun`:

- empty: no job is starved.
- `--failed`: every other job succeeded, was skipped or was neutral, so this reruns
  the starved jobs only, all at once.
- `--job <id>`: another job didn't pass and mustn't be rerun. GitHub takes one rerun
  at a time, so the pick rotates by attempt.

It makes no calls itself. Bad input writes a message to stderr and exits 1. Standard
library only.
"""
import json
import sys

PASSED = ("success", "skipped", "neutral")


def starved(job):
    return (
        job["conclusion"] == "cancelled"
        and not job.get("runner_name")
        and not job.get("steps")
        and any(label.lower().startswith("macos") for label in job["labels"])
    )


def decide(jobs, attempt):
    """Return the flags for `gh run rerun`, or an empty list to rerun nothing."""
    waiting = sorted((job for job in jobs if starved(job)), key=lambda job: job["name"])
    if not waiting:
        return []
    if all(starved(job) or job["conclusion"] in PASSED for job in jobs):
        return ["--failed"]
    return ["--job", str(waiting[(attempt - 1) % len(waiting)]["id"])]


def main():
    if len(sys.argv) != 2 or not sys.argv[1].isdecimal() or int(sys.argv[1]) < 1:
        print("usage: rerun-starved.py <attempt> < jobs.json", file=sys.stderr)
        sys.exit(1)
    try:
        flags = decide(json.load(sys.stdin)["jobs"], int(sys.argv[1]))
    except (AttributeError, KeyError, TypeError, ValueError) as error:
        print(f"rerun-starved.py: bad jobs JSON: {error!r}", file=sys.stderr)
        sys.exit(1)
    print(" ".join(flags))


if __name__ == "__main__":
    main()
