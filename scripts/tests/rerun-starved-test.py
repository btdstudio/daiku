#!/usr/bin/env python3
"""Test scripts/rerun-starved.py by running it as a command.

    python3 scripts/tests/rerun-starved-test.py

Recorded cases copy the fields the script reads from real runs of btdstudio/daiku,
with each job's steps cut to one. Made-up cases cover what no run has shown yet.
Standard library only.
"""
import json
import pathlib
import subprocess
import sys
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parent.parent / "rerun-starved.py"


def job(id, name, label, conclusion="success", ran=True):
    """A job as the API returns it. One with no runner has no steps either."""
    return {
        "id": id,
        "name": name,
        "conclusion": conclusion,
        "runner_name": "GitHub Actions 1" if ran else "",
        "steps": [{"name": "Set up job"}] if ran else [],
        "labels": [label],
    }


def starved(id, name, label):
    return job(id, name, label, "cancelled", ran=False)


# CI run 51354169157, attempt 1.
CI_ONE_STARVED = [
    starved(158657238694, "go (macos-latest)", "macos-latest"),
    job(158657239140, "go (ubuntu-latest)", "ubuntu-latest"),
    job(158657239428, "go (windows-latest, core)", "windows-latest"),
    job(158657239512, "go (windows-latest, tui)", "windows-latest"),
]

# Release dry run 49373667198, attempt 1.
DRY_RUN_TWO_STARVED = [
    job(151952999619, "build", "ubuntu-latest"),
    job(151954185875, "installer (ubuntu-latest)", "ubuntu-latest"),
    starved(151954185901, "installer (macos-15-intel)", "macos-15-intel"),
    starved(151954185920, "installer (macos-15)", "macos-15"),
    job(151954185924, "installer (windows-latest)", "windows-latest"),
]

# Release smoke 51181005675, attempt 1.
SMOKE_DARWIN_ARM64 = [
    job(158075217787, "smoke (linux-amd64)", "ubuntu-22.04"),
    job(158075218568, "smoke (darwin-amd64)", "macos-15-intel"),
    job(158075218639, "smoke (windows-amd64)", "windows-2022"),
    starved(158075218702, "smoke (darwin-arm64)", "macos-15"),
]

# CI run 50517191788, attempt 1.
CI_REAL_FAILURE = [
    job(155874240929, "go (macos-latest)", "macos-latest"),
    job(155874241236, "go (windows-latest)", "windows-latest"),
    job(155874241280, "go (ubuntu-latest)", "ubuntu-latest", "failure"),
]

# Made up.
MAC = starved(1, "mac a", "macos-latest")
MAC_B = starved(2, "mac b", "macos-15")
PASSED = job(3, "linux", "ubuntu-latest")
FAILED = job(4, "windows", "windows-latest", "failure")
LINUX_STARVED = starved(5, "arm", "ubuntu-24.04-arm")


def run(args, stdin):
    return subprocess.run(
        [sys.executable, str(SCRIPT), *args],
        input=stdin,
        capture_output=True,
        text=True,
    )


class Decision(unittest.TestCase):
    def assertDecides(self, jobs, want, attempt=1):
        done = run([str(attempt)], json.dumps({"total_count": len(jobs), "jobs": jobs}))
        self.assertEqual((done.returncode, done.stderr), (0, ""))
        self.assertEqual(done.stdout, want + "\n")

    def test_one_starved(self):
        self.assertDecides(CI_ONE_STARVED, "--failed")

    def test_two_starved(self):
        self.assertDecides(DRY_RUN_TWO_STARVED, "--failed")

    def test_macos_label_without_macos_in_the_name(self):
        self.assertDecides(SMOKE_DARWIN_ARM64, "--failed")

    def test_only_a_real_failure(self):
        self.assertDecides(CI_REAL_FAILURE, "")

    def test_one_starved_and_one_failed(self):
        self.assertDecides([FAILED, MAC, PASSED], "--job 1")

    def test_pick_rotates_by_attempt(self):
        # Listed out of name order: the pick follows the names.
        jobs = [MAC_B, FAILED, MAC]
        for attempt, want in ((1, "--job 1"), (2, "--job 2"), (3, "--job 1")):
            with self.subTest(attempt=attempt):
                self.assertDecides(jobs, want, attempt)

    def test_cancelled_with_a_runner(self):
        cancelled = job(6, "mac c", "macos-latest", "cancelled")
        self.assertDecides([cancelled, PASSED], "")
        self.assertDecides([cancelled, MAC], "--job 1")

    def test_timed_out(self):
        # A job over its timeout-minutes had a runner. GitHub can report it as
        # cancelled, like a starved one, or as timed_out.
        for conclusion in ("cancelled", "timed_out"):
            with self.subTest(conclusion=conclusion):
                timed_out = job(6, "mac c", "macos-latest", conclusion)
                self.assertDecides([timed_out, PASSED], "")
                self.assertDecides([timed_out, MAC], "--job 1")

    def test_starved_linux_job(self):
        self.assertDecides([LINUX_STARVED, PASSED], "")
        self.assertDecides([LINUX_STARVED, MAC], "--job 1")

    def test_skipped_and_neutral_jobs_did_not_fail(self):
        skipped = job(6, "after mac", "ubuntu-latest", "skipped", ran=False)
        neutral = job(7, "note", "ubuntu-latest", "neutral")
        self.assertDecides([MAC, skipped, neutral], "--failed")

    def test_no_jobs(self):
        self.assertDecides([], "")


class BadInput(unittest.TestCase):
    def assertRejects(self, args, stdin):
        done = run(args, stdin)
        self.assertEqual((done.returncode, done.stdout), (1, ""))
        self.assertIn("rerun-starved.py", done.stderr)
        self.assertNotIn("Traceback", done.stderr)

    def test_bad_jobs(self):
        for stdin in (
            "",
            "not json",
            "[]",
            '{"message": "Not Found"}',
            '{"jobs": null}',
            '{"jobs": [{}]}',
        ):
            with self.subTest(stdin=stdin):
                self.assertRejects(["1"], stdin)

    def test_bad_attempt(self):
        for args in ([], [""], ["0"], ["-1"], ["one"], ["1", "2"]):
            with self.subTest(args=args):
                self.assertRejects(args, '{"jobs": []}')


if __name__ == "__main__":
    unittest.main()
