#!/usr/bin/env python3
"""Run daiku-tui in a pty and check its start, quit and terminal restore.

Usage: tui-pty-check.py --bin PATH --workspace DIR [--panic-bin PATH] [SCENARIO...]

Standard library only. Each scenario runs the binary in a fresh copy of
--workspace (or an empty folder), in a 120x40 pty, and writes only its own keys.
"""
import argparse
import errno
import fcntl
import os
import pty
import re
import select
import shutil
import signal
import struct
import sys
import tempfile
import termios
import time

ALT_ON = b"\x1b[?1049h"
ALT_OFF = b"\x1b[?1049l"
CURSOR_ON = b"\x1b[?25h"
OSC11_QUERY = b"\x1b]11;?"
FIRST_FRAME_S = 5.0
EXIT_S = 5.0
ROWS, COLS = 40, 120

# Escape queries are logged as info, never as failures.
QUERY_RES = [
    ("DA (CSI c)", re.compile(rb"\x1b\[[?>=]?[0-9;]*c")),
    ("DECRQM", re.compile(rb"\x1b\[\?[0-9;]*\$p")),
    ("kitty keyboard query", re.compile(rb"\x1b\[\?u")),
    ("XTVERSION", re.compile(rb"\x1b\[>[0-9]*q")),
    ("DSR (CSI n)", re.compile(rb"\x1b\[[?]?[0-9;]*n")),
    ("window size (CSI t)", re.compile(rb"\x1b\[[0-9;]*t")),
    ("OSC query", re.compile(rb"\x1b\][0-9]+;\?(?:\x07|\x1b\\)?")),
]


class Fail(Exception):
    pass


class Run:
    """One program run in a pty."""

    def __init__(self, binary, cwd, extra_env=None):
        self.out = b""
        self.status = None
        self.slave = None
        # Open the slave before the fork and keep it: reads after exit see data,
        # not EIO, and the terminal modes can be inspected.
        self.master, self.slave = pty.openpty()
        fcntl.ioctl(self.slave, termios.TIOCSWINSZ, struct.pack("HHHH", ROWS, COLS, 0, 0))
        pid = os.fork()
        if pid == 0:
            try:
                os.setsid()
                fcntl.ioctl(self.slave, termios.TIOCSCTTY, 0)
                for fd in (0, 1, 2):
                    os.dup2(self.slave, fd)
                os.close(self.master)
                os.close(self.slave)
                os.chdir(cwd)
                env = {
                    "TERM": "xterm-256color",
                    "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
                    "HOME": cwd,
                    "LANG": "en_US.UTF-8",
                }
                env.update(extra_env or {})
                os.execve(binary, [binary], env)
            except BaseException:
                os._exit(127)
        self.pid = pid
        os.set_blocking(self.master, False)

    def pump(self, timeout=0.05):
        r, _, _ = select.select([self.master], [], [], timeout)
        if not r:
            return
        while True:
            try:
                data = os.read(self.master, 65536)
            except BlockingIOError:
                return
            except OSError as e:
                if e.errno == errno.EIO:
                    return
                raise
            if not data:
                return
            self.out += data

    def poll(self):
        if self.status is None:
            pid, st = os.waitpid(self.pid, os.WNOHANG)
            if pid:
                self.status = st
        return self.status

    def wait_for(self, pred, seconds):
        end = time.monotonic() + seconds
        while time.monotonic() < end:
            self.pump()
            if pred(self.out):
                return True
            if self.poll() is not None:
                self.pump()
                return pred(self.out)
        return False

    def wait_exit(self, seconds):
        end = time.monotonic() + seconds
        while time.monotonic() < end:
            self.pump()
            if self.poll() is not None:
                break
        for _ in range(5):
            self.pump(0.02)
        return self.status

    def send(self, data):
        os.write(self.master, data)

    def exit_code(self):
        if self.status is not None and os.WIFEXITED(self.status):
            return os.WEXITSTATUS(self.status)
        return None

    def lflags(self):
        try:
            return termios.tcgetattr(self.slave)[3]
        except termios.error:
            # macOS revokes the slave once the session leader exits; the
            # master reports the same modes.
            return termios.tcgetattr(self.master)[3]

    def close(self):
        if self.poll() is None:
            os.kill(self.pid, signal.SIGKILL)
            os.waitpid(self.pid, 0)
        for fd in (self.master, self.slave):
            if fd is not None:
                os.close(fd)


def has_first_frame(out):
    low = out.lower()
    return ALT_ON in out and b"build" in low and re.search(rb"in ?build", low) is not None


def check(report, name, ok, detail=""):
    report.append((name, ok, detail))


def common_checks(run, report):
    """Checks every drawing scenario shares."""
    check(report, "no OSC 11 query", OSC11_QUERY not in run.out)
    for label, rx in QUERY_RES:
        for m in sorted(set(rx.findall(run.out))):
            print("    info: %s: %r" % (label, m))
    check(report, "alt screen left", ALT_OFF in run.out)
    check(report, "cursor shown", CURSOR_ON in run.out)
    lf = run.lflags()
    check(report, "ICANON restored", bool(lf & termios.ICANON))
    check(report, "ECHO restored", bool(lf & termios.ECHO))


def drawing(keys, code):
    """A scenario: wait for the first frame, send keys, expect exit code."""

    def scenario(a, ws):
        report = []
        run = Run(a.bin, ws)
        try:
            ok = run.wait_for(has_first_frame, FIRST_FRAME_S)
            check(report, "first frame within %gs" % FIRST_FRAME_S, ok)
            if ok:
                run.send(keys)
                run.wait_exit(EXIT_S)
            check(report, "exited", run.status is not None)
            check(report, "exit code %d" % code, run.exit_code() == code, "got %r" % run.exit_code())
            if run.status is not None:
                common_checks(run, report)
            return report, run.out
        finally:
            run.close()

    return scenario


def not_workspace(a, ws):
    report = []
    empty = tempfile.mkdtemp(prefix="tui-empty-")
    run = Run(a.bin, empty)
    try:
        run.wait_exit(EXIT_S)
        check(report, "exited", run.status is not None)
        check(report, "exit code 1", run.exit_code() == 1, "got %r" % run.exit_code())
        check(report, "no alt screen", ALT_ON not in run.out)
        check(report, "stderr message", b"not a daiku workspace" in run.out)
        check(report, "no OSC 11 query", OSC11_QUERY not in run.out)
        return report, run.out
    finally:
        run.close()
        shutil.rmtree(empty, ignore_errors=True)


# name: (function, retries). T12 adds sigterm, sighup, panic-update, panic-cmd.
SCENARIOS = {
    "start-q": (drawing(b"q", 0), 1),
    "ctrl-c": (drawing(b"\x03", 0), 0),
    "not-workspace": (not_workspace, 0),
}


def run_scenario(a, name):
    fn, retries = SCENARIOS[name]
    for attempt in range(retries + 1):
        ws = tempfile.mkdtemp(prefix="tui-ws-")
        shutil.rmtree(ws)
        shutil.copytree(a.workspace, ws, symlinks=True)
        try:
            report, out = fn(a, ws)
        finally:
            shutil.rmtree(ws, ignore_errors=True)
        failed = [r for r in report if not r[1]]
        if not failed or attempt == retries:
            break
        print("  retrying %s once" % name)
    for check_name, ok, detail in report:
        print("%s %s: %s%s" % ("ok  " if ok else "FAIL", name, check_name, (" (%s)" % detail) if detail and not ok else ""))
    if failed:
        sys.stderr.write("%s failed: %s\n" % (name, ", ".join(r[0] for r in failed)))
        sys.stderr.write("output: %r\n" % out)
        return False
    return True


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--bin", required=True)
    p.add_argument("--panic-bin")
    p.add_argument("--workspace", required=True)
    p.add_argument("scenarios", nargs="*")
    a = p.parse_args()
    names = a.scenarios or list(SCENARIOS)
    for n in names:
        if n not in SCENARIOS:
            p.error("unknown scenario %s" % n)
    a.bin = os.path.abspath(a.bin)
    a.workspace = os.path.abspath(a.workspace)
    ok = True
    for n in names:
        ok = run_scenario(a, n) and ok
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
