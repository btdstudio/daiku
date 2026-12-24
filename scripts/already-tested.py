#!/usr/bin/env python3
"""Tell whether the files a push put on main already passed on their pull request.

    already-tested.py <workflow file> <before sha> <pushed sha>

Run it in a checkout that holds the pushed commit, with `GH_REPO` set and a `gh` that
can read that repo. It prints one line on stdout:

- `run=false`: the pull request's own run of the workflow passed on these same files,
  so the test jobs can be skipped.
- `run=true`: anything else, and any doubt. The test jobs run.

The reason goes to stderr. It always exits 0, so it never fails a job.
For the tests, `ALREADY_TESTED_WAIT` sets the seconds between tries to find the pull
request (default 5), and `ALREADY_TESTED_TIMEOUT` the seconds a command may take (default
10). Standard library only.
"""
import json
import os
import subprocess
import sys
import time

# The step that the workflow's `changes` job runs only when a pull request's checks
# test its own files.
MARKER_JOB = "changes"
MARKER_STEP = "tested files are the pull request's own"

# A push that changes one of these saves new caches, so it runs everything.
DEPENDENCY_FILES = ("go.mod", "go.sum", "apps/daiku-desktop/package-lock.json")

TRIES = 3


class Doubt(Exception):
    """Why the test jobs must run."""


def describe(error):
    return str(error) if isinstance(error, Doubt) else f"unexpected error: {error!r}"


def run(*command):
    limit = float(os.environ.get("ALREADY_TESTED_TIMEOUT", "10"))
    try:
        return subprocess.run(command, capture_output=True, text=True, timeout=limit)
    except subprocess.TimeoutExpired:
        raise Doubt(f"{command[0]} {command[1]} took over {limit:g} seconds")


def git(*args):
    done = run("git", *args)
    if done.returncode:
        raise Doubt(f"git {args[0]} failed: {done.stderr.strip()}")
    return done.stdout.strip()


def api(path):
    done = run("gh", "api", f"repos/{os.environ['GH_REPO']}/{path}")
    if done.returncode:
        raise Doubt(f"GitHub didn't answer {path}: {done.stderr.strip()}")
    return json.loads(done.stdout)


def check_dependencies(before, sha):
    """Compare the whole push, from the commit main had before it."""
    if run("git", "cat-file", "-e", f"{before}^{{commit}}").returncode:
        git("fetch", "--quiet", "--depth=1", "origin", before)
    changed = git("diff", "--name-only", before, sha, "--", *DEPENDENCY_FILES)
    if changed:
        raise Doubt(f"the push changes {', '.join(changed.split())}")


def find_pull_request(sha):
    """Return the one merged pull request whose result is this commit."""
    wait = float(os.environ.get("ALREADY_TESTED_WAIT", "5"))
    for attempt in range(1, TRIES + 1):
        found = [
            pull
            for pull in api(f"commits/{sha}/pulls?per_page=100")
            if pull["merged_at"] and pull["merge_commit_sha"] == sha
        ]
        # GitHub can link a merged commit to its pull request a moment late.
        if found or attempt == TRIES:
            break
        time.sleep(wait)
    if len(found) != 1:
        raise Doubt(f"found {len(found)} merged pull requests for {sha}, not one")
    return found[0]


def newest_run(workflow, head):
    runs = api(
        f"actions/workflows/{workflow}/runs?event=pull_request&head_sha={head}&per_page=100"
    )["workflow_runs"]
    if not runs:
        raise Doubt(f"no {workflow} run for its head commit")
    return max(runs, key=lambda item: item["created_at"])


def check_run(last, tree):
    if last["head_commit"]["tree_id"] != tree:
        raise Doubt("main's files differ from the pull request's")
    if last["status"] != "completed":
        raise Doubt(f"run {last['id']} is {last['status']}")
    if last["conclusion"] != "success":
        raise Doubt(f"run {last['id']} ended in {last['conclusion']}")


def check_jobs(run_id):
    """Every job must have passed. Only a macOS job may be skipped."""
    answer = api(f"actions/runs/{run_id}/jobs?per_page=100")
    jobs = answer["jobs"]
    if answer["total_count"] != len(jobs):
        raise Doubt(f"got {len(jobs)} of {answer['total_count']} jobs")
    if not jobs:
        raise Doubt(f"run {run_id} has no jobs")
    for job in jobs:
        macos = any(label.lower().startswith("macos") for label in job["labels"])
        if job["conclusion"] == "success" or (macos and job["conclusion"] == "skipped"):
            continue
        raise Doubt(f"job {job['name']} is {job['conclusion']}")
    if not any(
        step["name"] == MARKER_STEP and step["conclusion"] == "success"
        for job in jobs
        if job["name"] == MARKER_JOB
        for step in job["steps"]
    ):
        raise Doubt("its checks didn't record that they tested its own files")


def decide(workflow, before, sha):
    """Return why the test jobs can be skipped. Raise if they must run."""
    check_dependencies(before, sha)
    pull = find_pull_request(sha)
    number = pull["number"]
    try:
        last = newest_run(workflow, pull["head"]["sha"])
        check_run(last, git("rev-parse", f"{sha}^{{tree}}"))
        check_jobs(last["id"])
    except Exception as error:
        raise Doubt(f"#{number}: {describe(error)}")
    return f"#{number}: run {last['id']} passed on these same files"


def main():
    needed = "true"
    try:
        if len(sys.argv) != 4:
            raise Doubt("usage: already-tested.py <workflow file> <before sha> <pushed sha>")
        reason = decide(*sys.argv[1:])
        needed = "false"
    except Exception as error:
        reason = describe(error)
    decision = "the test jobs run" if needed == "true" else "the test jobs are skipped"
    print(f"already-tested.py: {decision}: {' '.join(reason.split())}", file=sys.stderr)
    print(f"run={needed}")


if __name__ == "__main__":
    main()
