#!/usr/bin/env python3
"""Test scripts/already-tested.py by running it as a command.

    python3 scripts/tests/already-tested-test.py

It runs in a shallow clone of a small git repo, with a fake `gh` on PATH. The answers
copy the fields the script reads from real ones of btdstudio/daiku (pull request #175,
CI run 51601363320), with each job's steps cut short and the marker step added. Made-up
cases cover the rest. No network. Unix only. Standard library only.
"""
import copy
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parent.parent / "already-tested.py"
MARKER = "tested files are the pull request's own"
LOCK = "apps/daiku-desktop/package-lock.json"

# Answers each path from answers.json. A list is one answer per call, the last repeating.
FAKE_GH = """\
#!{python}
import json, os, pathlib, sys, time
here = pathlib.Path(__file__).parent
path = sys.argv[2]
with open(here / "calls", "a") as calls:
    calls.write(path + "\\n")
answers = json.loads((here / "answers.json").read_text())
answer = answers.get(path, {{"exit": 1, "stderr": "gh: Not Found (HTTP 404)"}})
if isinstance(answer, list):
    seen = (here / "calls").read_text().splitlines().count(path)
    answer = answer[min(seen, len(answer)) - 1]
time.sleep(answer.get("sleep", 0))
sys.stdout.write(answer.get("stdout", ""))
sys.stderr.write(answer.get("stderr", ""))
sys.exit(answer.get("exit", 0))
"""

HEAD = "f6ab03630bcf9c0e341835d9f948dcd0ebe25d42"
RUN_ID = 51601363320


def step(name, conclusion="success"):
    return {"name": name, "conclusion": conclusion}


def job(name, label, conclusion="success", steps=("Set up job", "Complete job")):
    return {
        "name": name,
        "conclusion": conclusion,
        "labels": [label],
        "steps": [] if conclusion == "skipped" else [step(s) for s in steps],
    }


JOBS = [
    job("changes", "ubuntu-latest", steps=("Set up job", MARKER, "Complete job")),
    job("go (macos-latest)", "macos-latest", "skipped"),
    job("go (windows-latest, core)", "windows-latest"),
    job("go (windows-latest, tui)", "windows-latest"),
    job("go (ubuntu-latest)", "ubuntu-latest"),
    job("CI result", "ubuntu-latest"),
]


def environment(extra=()):
    env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
    env.update(
        GIT_CONFIG_GLOBAL=os.devnull,
        GIT_CONFIG_NOSYSTEM="1",
        GIT_AUTHOR_NAME="x",
        GIT_AUTHOR_EMAIL="x@x",
        GIT_COMMITTER_NAME="x",
        GIT_COMMITTER_EMAIL="x@x",
    )
    env.update(extra)
    return env


def git(where, *args):
    done = subprocess.run(
        ["git", *args], cwd=where, env=environment(), capture_output=True, text=True, check=True
    )
    return done.stdout.strip()


def commit(where, path):
    file = pathlib.Path(where, path)
    file.parent.mkdir(parents=True, exist_ok=True)
    with open(file, "a") as out:
        out.write("x\n")
    git(where, "add", "-A")
    git(where, "commit", "-qm", path)
    return git(where, "rev-parse", "HEAD")


def setUpModule():
    """A repo whose main is one push of two commits after `before`, and variants."""
    global ORIGIN, BEFORE, PUSHED
    folder = tempfile.TemporaryDirectory()
    unittest.addModuleCleanup(folder.cleanup)
    ORIGIN = pathlib.Path(folder.name, "origin")
    ORIGIN.mkdir()
    git(ORIGIN, "init", "-q", "-b", "main")
    for path in ("go.mod", "go.sum", LOCK):
        BEFORE = commit(ORIGIN, path)
    PUSHED = {}
    # The dependency file changes in the push's first commit, not its last.
    for name, first in (("main", "a"), ("go.mod", "go.mod"), ("go.sum", "go.sum"), ("lock", LOCK)):
        git(ORIGIN, "switch", "-q", "-C", name, BEFORE)
        commit(ORIGIN, first)
        PUSHED[name] = commit(ORIGIN, "b")


class Case(unittest.TestCase):
    def setUp(self):
        self.clone("main")

    def clone(self, branch):
        """Make the checkout and the answers for a push that can be skipped."""
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        root = pathlib.Path(folder.name)
        self.repo, self.bin = root / "repo", root / "bin"
        git(root, "clone", "-q", "--depth=1", "--branch", branch, ORIGIN.as_uri(), "repo")
        self.bin.mkdir()
        gh = self.bin / "gh"
        gh.write_text(FAKE_GH.format(python=sys.executable))
        gh.chmod(0o755)

        self.sha = PUSHED[branch]
        self.pulls_path = f"commits/{self.sha}/pulls?per_page=100"
        self.runs_path = (
            f"actions/workflows/ci.yml/runs?event=pull_request&head_sha={HEAD}&per_page=100"
        )
        self.jobs_path = f"actions/runs/{RUN_ID}/jobs?per_page=100"
        self.pull = {
            "number": 175,
            "merged_at": "2026-12-24T14:16:33Z",
            "merge_commit_sha": self.sha,
            "head": {"sha": HEAD},
        }
        self.run_ = {
            "id": RUN_ID,
            "created_at": "2026-12-24T14:08:23Z",
            "status": "completed",
            "conclusion": "success",
            "run_attempt": 1,
            "head_commit": {"tree_id": git(self.repo, "rev-parse", f"{self.sha}^{{tree}}")},
        }
        self.jobs = copy.deepcopy(JOBS)
        self.answers = {}

    def decide(self, args=None, env=()):
        """Run the script and return its `run=` value and reason."""
        bodies = {
            self.pulls_path: [self.pull],
            self.runs_path: {"total_count": 1, "workflow_runs": [self.run_]},
            self.jobs_path: {"total_count": len(self.jobs), "jobs": self.jobs},
        }
        answers = {path: {"stdout": json.dumps(body)} for path, body in bodies.items()}
        answers.update(self.answers)
        answers = {f"repos/o/r/{path}": answer for path, answer in answers.items()}
        (self.bin / "answers.json").write_text(json.dumps(answers))
        path = f"{self.bin}{os.pathsep}{os.environ['PATH']}"
        variables = {"PATH": path, "GH_REPO": "o/r", "ALREADY_TESTED_WAIT": "0", **dict(env)}
        done = subprocess.run(
            [sys.executable, str(SCRIPT), *(args or ["ci.yml", BEFORE, self.sha])],
            cwd=self.repo,
            env={k: v for k, v in environment(variables).items() if v is not None},
            capture_output=True,
            text=True,
            timeout=60,
        )
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertIn(done.stdout, ("run=true\n", "run=false\n"))
        self.assertNotIn("Traceback", done.stderr)
        return done.stdout[4:-1], done.stderr

    def assertRuns(self, reason, **how):
        needed, log = self.decide(**how)
        self.assertEqual(needed, "true", log)
        self.assertIn("the test jobs run: ", log)
        self.assertIn(reason, log)

    def assertSkips(self, **how):
        needed, log = self.decide(**how)
        self.assertEqual(needed, "false", log)
        self.assertIn("the test jobs are skipped: ", log)
        self.assertIn(f"#175: run {RUN_ID} passed on these same files", log)

    def calls(self):
        calls = self.bin / "calls"
        return calls.read_text().splitlines() if calls.exists() else []


class Skip(Case):
    def test_passed_on_these_files(self):
        self.assertSkips()

    def test_the_newest_run_counts_wherever_it_is_listed(self):
        older = dict(self.run_, id=1, created_at="2026-12-24T13:00:00Z", conclusion="failure")
        self.answers[self.runs_path] = {
            "stdout": json.dumps({"workflow_runs": [older, self.run_]})
        }
        self.assertSkips()

    def test_pull_request_found_on_the_third_try(self):
        empty = {"stdout": "[]"}
        self.answers[self.pulls_path] = [empty, empty, {"stdout": json.dumps([self.pull])}]
        self.assertSkips()
        self.assertEqual(len([c for c in self.calls() if "/pulls?" in c]), 3)


class Push(Case):
    def test_a_dependency_file_changed(self):
        for branch, path in (("go.mod", "go.mod"), ("go.sum", "go.sum"), ("lock", LOCK)):
            with self.subTest(path=path):
                self.clone(branch)
                self.assertRuns(f"the push changes {path}")

    def test_unknown_commit_before_the_push(self):
        self.assertRuns("git fetch failed", args=["ci.yml", "0" * 40, self.sha])

    def test_unknown_pushed_commit(self):
        self.assertRuns("git diff failed", args=["ci.yml", BEFORE, "1" * 40])

    def test_not_a_git_repo(self):
        shutil.rmtree(self.repo / ".git")
        self.assertRuns("git fetch failed", env={"GIT_CEILING_DIRECTORIES": str(self.repo.parent)})


class PullRequest(Case):
    def test_none(self):
        self.answers[self.pulls_path] = {"stdout": "[]"}
        self.assertRuns("found 0 merged pull requests")
        self.assertEqual(len(self.calls()), 3)

    def test_more_than_one(self):
        other = dict(self.pull, number=176)
        self.answers[self.pulls_path] = {"stdout": json.dumps([self.pull, other])}
        self.assertRuns("found 2 merged pull requests")

    def test_not_merged(self):
        self.pull["merged_at"] = None
        self.assertRuns("found 0 merged pull requests")

    def test_merged_as_another_commit(self):
        self.pull["merge_commit_sha"] = BEFORE
        self.assertRuns("found 0 merged pull requests")


class Run(Case):
    def test_no_run(self):
        self.answers[self.runs_path] = {"stdout": '{"total_count": 0, "workflow_runs": []}'}
        self.assertRuns("#175: no ci.yml run")

    def test_another_workflow(self):
        self.assertRuns("#175: GitHub didn't answer", args=["app.yml", BEFORE, self.sha])

    def test_other_files(self):
        self.run_["head_commit"]["tree_id"] = "2" * 40
        self.assertRuns("#175: main's files differ")

    def test_unfinished(self):
        self.run_.update(status="in_progress", conclusion=None)
        self.assertRuns(f"#175: run {RUN_ID} is in_progress")

    def test_unfinished_whatever_its_conclusion(self):
        self.run_["status"] = "queued"
        self.assertRuns(f"#175: run {RUN_ID} is queued")

    def test_did_not_pass(self):
        for conclusion in ("failure", "cancelled", "skipped", "timed_out", None):
            with self.subTest(conclusion=conclusion):
                self.run_["conclusion"] = conclusion
                self.assertRuns(f"#175: run {RUN_ID} ended in {conclusion}")

    def test_a_rerun_that_failed(self):
        self.run_.update(run_attempt=2, conclusion="failure")
        self.assertRuns("ended in failure")

    def test_the_newest_run_failed_after_one_passed(self):
        newer = dict(self.run_, id=2, created_at="2026-12-24T15:00:00Z", conclusion="failure")
        self.answers[self.runs_path] = {
            "stdout": json.dumps({"workflow_runs": [self.run_, newer]})
        }
        self.assertRuns("run 2 ended in failure")


class Jobs(Case):
    def test_a_job_did_not_pass(self):
        for conclusion in ("failure", "cancelled", "skipped", "neutral", None):
            with self.subTest(conclusion=conclusion):
                self.jobs[4]["conclusion"] = conclusion
                self.assertRuns(f"#175: job go (ubuntu-latest) is {conclusion}")

    def test_a_macos_job_that_ran_and_failed(self):
        self.jobs[1]["conclusion"] = "failure"
        self.assertRuns("job go (macos-latest) is failure")

    def test_more_than_one_page(self):
        body = {"total_count": 101, "jobs": self.jobs}
        self.answers[self.jobs_path] = {"stdout": json.dumps(body)}
        self.assertRuns(f"#175: got {len(self.jobs)} of 101 jobs")

    def test_no_jobs(self):
        self.jobs = []
        self.assertRuns(f"#175: run {RUN_ID} has no jobs")

    def test_no_marker_step(self):
        del self.jobs[0]["steps"][1]
        self.assertRuns("#175: its checks didn't record")

    def test_marker_step_skipped(self):
        self.jobs[0]["steps"][1]["conclusion"] = "skipped"
        self.assertRuns("its checks didn't record")

    def test_marker_step_in_another_job(self):
        self.jobs[4]["steps"].append(self.jobs[0]["steps"].pop(1))
        self.assertRuns("its checks didn't record")


class Doubts(Case):
    def paths(self):
        return (self.pulls_path, self.runs_path, self.jobs_path)

    def test_refused(self):
        for path in self.paths():
            with self.subTest(path=path):
                self.answers = {path: {"exit": 1, "stderr": "gh: API rate limit (HTTP 403)\n"}}
                self.assertRuns("API rate limit")

    def test_no_answer_in_time(self):
        self.answers[self.runs_path] = {"sleep": 30}
        self.assertRuns(
            "#175: gh api took over 3 seconds", env={"ALREADY_TESTED_TIMEOUT": "3"}
        )

    def test_odd_answers(self):
        odd = ("", "not json", "null", "{}", "[{}]", '"text"', '{"message": "Not Found"}')
        for path in self.paths():
            for body in odd:
                with self.subTest(path=path, body=body):
                    self.answers = {path: {"stdout": body}}
                    self.assertEqual(self.decide()[0], "true")

    def test_missing_or_null_keys(self):
        cases = []
        for key in ("number", "merged_at", "merge_commit_sha", "head"):
            cases.append((self.pull, key))
        for key in ("id", "created_at", "status", "conclusion", "head_commit"):
            cases.append((self.run_, key))
        for key in ("name", "conclusion", "labels", "steps"):
            cases.append((self.jobs[0], key))
        for record, key in cases:
            value = record[key]
            # A null number or id only shows up in the log, so only its absence counts.
            for change in ("missing", "null"):
                if change == "null" and key in ("number", "id", "created_at"):
                    continue
                with self.subTest(key=key, change=change):
                    if change == "missing":
                        del record[key]
                    else:
                        record[key] = None
                    self.assertEqual(self.decide()[0], "true")
                    record[key] = value
        self.assertSkips()

    def test_null_lists(self):
        for path, body in (
            (self.runs_path, {"workflow_runs": None}),
            (self.jobs_path, {"total_count": 0, "jobs": None}),
            (self.jobs_path, {"jobs": self.jobs}),
        ):
            with self.subTest(body=list(body)):
                self.answers = {path: {"stdout": json.dumps(body)}}
                self.assertRuns("#175: ")

    def test_no_gh(self):
        only_git = self.bin.parent / "only-git"
        only_git.mkdir()
        (only_git / "git").symlink_to(shutil.which("git"))
        self.assertRuns("unexpected error: FileNotFoundError", env={"PATH": str(only_git)})

    def test_another_repo(self):
        self.assertRuns("GitHub didn't answer", env={"GH_REPO": "o/other"})

    def test_no_repo_name(self):
        self.assertRuns("unexpected error: KeyError('GH_REPO')", env={"GH_REPO": None})

    def test_wrong_arguments(self):
        for args in (["ci.yml"], ["ci.yml", BEFORE, self.sha, "more"]):
            with self.subTest(args=args):
                self.assertRuns("usage: already-tested.py", args=args)


class Workflows(unittest.TestCase):
    """What the workflows must keep for the decision to be safe."""

    FILES = ("ci.yml", "app.yml")

    def read(self, name):
        return (SCRIPT.parent.parent / ".github" / "workflows" / name).read_text()

    def test_changes_sets_the_marker_step(self):
        marker = f"- name: {MARKER}\n        if: steps.own.outputs.same == 'true'\n"
        # HEAD^2 is the pull request's head.
        compare = """\
          git diff --quiet HEAD^2 HEAD || code=$?
          case $code in
            0) echo "same=true" >> "$GITHUB_OUTPUT" ;;
            1) echo "same=false" >> "$GITHUB_OUTPUT" ;;
"""
        for name in self.FILES:
            with self.subTest(workflow=name):
                changes = self.read(name).split("\n  changes:\n")[1]
                # The job ends at the next line indented two spaces.
                changes = re.split(r"(?m)^  (?=\S)", changes)[0]
                self.assertIn(marker, changes)
                self.assertIn(compare, changes)

    def test_only_a_clear_false_skips_the_test_jobs(self):
        # With == 'true', a `changes` that broke would skip them on main.
        want = "if: ${{ !cancelled() && needs.changes.outputs.run != 'false' }}"
        for name in self.FILES:
            with self.subTest(workflow=name):
                lines = [line.strip() for line in self.read(name).splitlines()]
                used = {line for line in lines if "needs.changes.outputs" in line}
                self.assertEqual(used, {want})


if __name__ == "__main__":
    unittest.main()
