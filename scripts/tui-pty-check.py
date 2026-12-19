#!/usr/bin/env python3
"""Run daiku-tui in a pty and check its start, quit and terminal restore.

Usage: tui-pty-check.py --bin PATH --workspace DIR [--panic-bin PATH]
       [--live-bound SECONDS] [SCENARIO...]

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
QUIET_S = 0.4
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

    def __init__(self, binary, cwd, extra_env=None, rows=ROWS, cols=COLS):
        self.out = b""
        self.status = None
        self.slave = None
        # Open the slave before the fork and keep it: reads after exit see data,
        # not EIO, and the terminal modes can be inspected.
        self.master, self.slave = pty.openpty()
        fcntl.ioctl(self.slave, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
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
    return ALT_ON in out and b"Build" in out and b"In build" in out


def check(report, name, ok, detail=""):
    report.append((name, ok, detail))


def common_checks(run, report, early=False):
    """Checks every drawing scenario shares."""
    check(report, "no OSC 11 query", OSC11_QUERY not in run.out)
    for label, rx in QUERY_RES:
        for m in sorted(set(rx.findall(run.out))):
            print("    info: %s: %r" % (label, m))
    if early:
        # Died before the first frame: nothing may be left on, but nothing
        # need have been turned on.
        check(report, "alt screen balanced", (ALT_ON in run.out) == (ALT_OFF in run.out))
        check(report, "cursor balanced", b"\x1b[?25l" not in run.out or CURSOR_ON in run.out)
    else:
        check(report, "alt screen left", ALT_OFF in run.out)
        check(report, "cursor shown", CURSOR_ON in run.out)
    lf = run.lflags()
    check(report, "ICANON restored", bool(lf & termios.ICANON))
    check(report, "ECHO restored", bool(lf & termios.ECHO))


def drawing(code, keys=None, sig=None, panic=None, binary="bin", at_start=False,
            rows=ROWS, cols=COLS):
    """A scenario: wait for the first frame, then send keys or a signal, and
    expect the exit code. panic names a DAIKU_TUI_PANIC mode and needs the
    panic binary. at_start: the program dies on its own at start, so wait for
    the exit, not for a frame. rows and cols set the pty size."""

    def scenario(a, ws):
        report = []
        path = getattr(a, binary)
        if path is None:
            print("skip: needs --%s" % binary.replace("_", "-"))
            return report, b""
        extra = {"DAIKU_TUI_PANIC": panic} if panic else None
        run = Run(path, ws, extra, rows=rows, cols=cols)
        try:
            if at_start:
                ok = True
            else:
                ok = run.wait_for(has_first_frame, FIRST_FRAME_S)
                check(report, "first frame within %gs" % FIRST_FRAME_S, ok)
            if ok:
                if at_start:
                    pass
                elif sig is not None:
                    os.kill(run.pid, sig)
                else:
                    run.send(keys)
                run.wait_exit(EXIT_S)
            check(report, "exited", run.status is not None)
            check(report, "exit code %d" % code, run.exit_code() == code, "got %r" % run.exit_code())
            if run.status is not None:
                common_checks(run, report, early=at_start)
                if panic:
                    # Bubble Tea writes its panic report, then ours, after the
                    # terminal is restored: no raw ESC may follow.
                    check(report, "stderr says internal error", b"internal error" in run.out)
                    i = run.out.rfind(b"Caught panic")
                    tail = run.out[i:] if i >= 0 else b""
                    check(report, "panic text found", i >= 0)
                    check(report, "no raw ESC in panic text", b"\x1b" not in tail)
                    check(report, "panic value shown escaped", b"\\x1b[31m" in tail)
            return report, run.out
        finally:
            run.close()

    return scenario


def wait_quiet(run, quiet, limit):
    """Pump until no output arrives for quiet seconds (or limit passes)."""
    end = time.monotonic() + limit
    last = time.monotonic()
    n = len(run.out)
    while time.monotonic() < end:
        run.pump()
        if len(run.out) != n:
            n = len(run.out)
            last = time.monotonic()
        elif time.monotonic() - last >= quiet:
            return True
    return False


# The draft ticket in the fixture: ready moves its row to another group.
LIVE_TICKET = "build/tickets/N-0001.md"
LIVE_ID = b"N-0001"


def live_update(a, ws):
    report = []
    run = Run(a.bin, ws)
    try:
        ok = run.wait_for(has_first_frame, FIRST_FRAME_S)
        check(report, "first frame within %gs" % FIRST_FRAME_S, ok)
        if ok:
            # The watcher's first line triggers one more reload at start.
            check(report, "output quiet after start", wait_quiet(run, QUIET_S, FIRST_FRAME_S))
            path = os.path.join(ws, LIVE_TICKET)
            with open(path) as f:
                text = f.read()
            check(report, "ticket is a draft", "status: draft" in text)
            mark = len(run.out)
            t0 = time.monotonic()
            with open(path, "w") as f:
                f.write(text.replace("status: draft", "status: ready", 1))
            seen = run.wait_for(lambda out: LIVE_ID in out[mark:], a.live_bound)
            dt = time.monotonic() - t0
            print("    info: live-update latency %.3fs (bound %gs)" % (dt, a.live_bound))
            check(report, "ticket id redrawn within %gs" % a.live_bound, seen, "%.3fs" % dt)
            run.send(b"q")
            run.wait_exit(EXIT_S)
        check(report, "exited", run.status is not None)
        check(report, "exit code 0", run.exit_code() == 0, "got %r" % run.exit_code())
        if run.status is not None:
            common_checks(run, report)
        return report, run.out
    finally:
        run.close()


LIVE_MARK = b"LIVEMARK7731"


def live_file(a, ws):
    """An open file re-reads when it changes on disk."""
    report = []
    run = Run(a.bin, ws)
    try:
        ok = run.wait_for(has_first_frame, FIRST_FRAME_S)
        check(report, "first frame within %gs" % FIRST_FRAME_S, ok)
        if ok:
            check(report, "output quiet after start", wait_quiet(run, QUIET_S, FIRST_FRAME_S))
            path = os.path.join(ws, LIVE_TICKET)
            with open(path) as f:
                text = f.read()
            # The draft ticket is the row above the last (Done) one: G, k, Enter.
            run.send(b"Gk")
            wait_quiet(run, QUIET_S, FIRST_FRAME_S)
            mark = len(run.out)
            run.send(b"\r")
            opened = run.wait_for(lambda out: b"noisy" in out[mark:], FIRST_FRAME_S)
            check(report, "draft ticket opened", opened)
            if opened:
                check(report, "output quiet after open", wait_quiet(run, QUIET_S, FIRST_FRAME_S))
                mark = len(run.out)
                t0 = time.monotonic()
                with open(path, "w") as f:
                    f.write(text + "\n" + LIVE_MARK.decode() + "\n")
                seen = run.wait_for(lambda out: LIVE_MARK in out[mark:], a.live_bound)
                dt = time.monotonic() - t0
                print("    info: live-file latency %.3fs (bound %gs)" % (dt, a.live_bound))
                check(report, "marker redrawn within %gs" % a.live_bound, seen, "%.3fs" % dt)
            run.send(b"q")
            run.wait_exit(EXIT_S)
        check(report, "exited", run.status is not None)
        check(report, "exit code 0", run.exit_code() == 0, "got %r" % run.exit_code())
        if run.status is not None:
            common_checks(run, report)
        return report, run.out
    finally:
        run.close()


OSC8_RE = re.compile(rb"\x1b\]8;[^\x1b]*(?:\x1b\\|\x07)")
# Bubble Tea's renderer re-encodes the viewer's ST-terminated links with BEL, so
# the pty output may end an OSC 8 with either.
OSC8_OPEN_RE = re.compile(rb"\x1b\]8;id=[0-9]+;[\x21-\x7e]+(?:\x1b\\|\x07)")
OSC8_CLOSES = (b"\x1b]8;;\x1b\\", b"\x1b]8;;\x07")
LINK_URL = re.compile(rb";https://example\.com/p(?:\x1b\\|\x07)")
LINK_FILE = b";file://"


def links_scenario(links, code, keys=None, sig=None):
    """Open the draft ticket, with an https link added, with DAIKU_TUI_LINKS
    set to 1 or 0, then quit or signal. With links on every OSC must be the
    allowed form and every link closed before the screen is restored (AC25);
    with links off there is no OSC at all."""

    def scenario(a, ws):
        report = []
        path = os.path.join(ws, LIVE_TICKET)
        with open(path, "a") as f:
            f.write("\nSee [the page](https://example.com/p) for more.\n")
        run = Run(a.bin, ws, {"DAIKU_TUI_LINKS": "1" if links else "0"})
        try:
            ok = run.wait_for(has_first_frame, FIRST_FRAME_S)
            check(report, "first frame within %gs" % FIRST_FRAME_S, ok)
            if ok:
                check(report, "output quiet after start", wait_quiet(run, QUIET_S, FIRST_FRAME_S))
                run.send(b"Gk")
                wait_quiet(run, QUIET_S, FIRST_FRAME_S)
                mark = len(run.out)
                run.send(b"\r")
                opened = run.wait_for(lambda out: b"noisy" in out[mark:], FIRST_FRAME_S)
                check(report, "draft ticket opened", opened)
                if opened:
                    wait_quiet(run, QUIET_S, FIRST_FRAME_S)
                if sig is not None:
                    os.kill(run.pid, sig)
                else:
                    run.send(keys)
                run.wait_exit(EXIT_S)
            check(report, "exited", run.status is not None)
            check(report, "exit code %d" % code, run.exit_code() == code, "got %r" % run.exit_code())
            if run.status is not None:
                common_checks(run, report)
                out = run.out
                oscs = OSC8_RE.findall(out)
                if links:
                    opens = [o for o in oscs if OSC8_OPEN_RE.fullmatch(o)]
                    closes = [o for o in oscs if o in OSC8_CLOSES]
                    check(report, "every OSC is an allowed open or close",
                          len(opens) + len(closes) == len(oscs) and out.count(b"\x1b]") == len(oscs))
                    check(report, "https link written", LINK_URL.search(out) is not None)
                    check(report, "file link written", LINK_FILE in out)
                    check(report, "opens and closes match", len(opens) == len(closes),
                          "%d opens, %d closes" % (len(opens), len(closes)))
                    off = out.rfind(ALT_OFF)
                    last = [m for m in OSC8_RE.finditer(out)]
                    ok_end = (not last) or (last[-1].group(0) in OSC8_CLOSES and last[-1].end() <= off)
                    check(report, "no link open when the screen is restored", off >= 0 and ok_end)
                else:
                    check(report, "no OSC 8 with links off", not oscs and b"\x1b]8" not in out)
            return report, run.out
        finally:
            run.close()

    return scenario


def tree_listing(root):
    """Every path under root, relative, with dirs and files."""
    found = set()
    for d, dirs, files in os.walk(root):
        for n in dirs + files:
            found.add(os.path.relpath(os.path.join(d, n), root))
    return found


def panic_tea_env(a, ws):
    """TEA_DEBUG and TEA_TRACE must not make the viewer write anywhere."""
    report = []
    if a.panic_bin is None:
        print("skip: needs --panic-bin")
        return report, b""
    tdir = tempfile.mkdtemp(prefix="tui-trace-")
    trace = os.path.join(tdir, "trace.log")
    before = tree_listing(ws)
    env = {"DAIKU_TUI_PANIC": "update", "TEA_DEBUG": "true", "TEA_TRACE": trace}
    run = Run(a.panic_bin, ws, env)
    try:
        ok = run.wait_for(has_first_frame, FIRST_FRAME_S)
        check(report, "first frame within %gs" % FIRST_FRAME_S, ok)
        if ok:
            run.send(b"!")
            run.wait_exit(EXIT_S)
        check(report, "exited", run.status is not None)
        check(report, "exit code 2", run.exit_code() == 2, "got %r" % run.exit_code())
        if run.status is not None:
            common_checks(run, report)
        new = sorted(tree_listing(ws) - before)
        check(report, "no new file under the workspace", not new, repr(new))
        check(report, "nothing at the trace path", not os.path.exists(trace))
        check(report, "trace dir empty", not os.listdir(tdir))
        return report, run.out
    finally:
        run.close()
        shutil.rmtree(tdir, ignore_errors=True)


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


def resize_mode(a, ws):
    """w shows [resize] in a 100x30 split, Right redraws, Enter leaves, q quits."""
    report = []
    run = Run(a.bin, ws, rows=30, cols=100)
    try:
        ok = run.wait_for(has_first_frame, FIRST_FRAME_S)
        check(report, "first frame within %gs" % FIRST_FRAME_S, ok)
        if ok:
            wait_quiet(run, QUIET_S, FIRST_FRAME_S)
            mark = len(run.out)
            run.send(b"w")
            seen = run.wait_for(lambda out: b"[resize]" in out[mark:], FIRST_FRAME_S)
            check(report, "w shows [resize]", seen)
            wait_quiet(run, QUIET_S, FIRST_FRAME_S)
            mark = len(run.out)
            run.send(b"\x1b[C")
            wait_quiet(run, QUIET_S, FIRST_FRAME_S)
            check(report, "Right redraws the frame", len(run.out) > mark)
            mark = len(run.out)
            run.send(b"\r")
            gone = run.wait_for(lambda out: b"[resize]" not in out[mark:] and len(out) > mark, FIRST_FRAME_S)
            check(report, "Enter redraws", gone)
            run.send(b"q")
            run.wait_exit(EXIT_S)
        check(report, "exited", run.status is not None)
        check(report, "exit code 0", run.exit_code() == 0, "got %r" % run.exit_code())
        if run.status is not None:
            common_checks(run, report)
        return report, run.out
    finally:
        run.close()


def resize_top(a, ws):
    """In the top layout (a temp tui.json), w shows [resize], Down redraws, Enter leaves."""
    os.makedirs(os.path.join(ws, ".daiku"), exist_ok=True)
    with open(os.path.join(ws, ".daiku", "tui.json"), "w") as f:
        f.write('{"layout": "top"}')
    report = []
    run = Run(a.bin, ws, rows=30, cols=100)
    try:
        ok = run.wait_for(has_first_frame, FIRST_FRAME_S)
        check(report, "first frame within %gs" % FIRST_FRAME_S, ok)
        if ok:
            wait_quiet(run, QUIET_S, FIRST_FRAME_S)
            mark = len(run.out)
            run.send(b"w")
            seen = run.wait_for(lambda out: b"Up/Down" in out[mark:], FIRST_FRAME_S)
            check(report, "w shows the Up/Down cue", seen)
            wait_quiet(run, QUIET_S, FIRST_FRAME_S)
            mark = len(run.out)
            run.send(b"\x1b[B")
            wait_quiet(run, QUIET_S, FIRST_FRAME_S)
            check(report, "Down redraws the frame", len(run.out) > mark)
            mark = len(run.out)
            run.send(b"\r")
            gone = run.wait_for(lambda out: b"[resize]" not in out[mark:] and len(out) > mark, FIRST_FRAME_S)
            check(report, "Enter redraws", gone)
            run.send(b"q")
            run.wait_exit(EXIT_S)
        check(report, "exited", run.status is not None)
        check(report, "exit code 0", run.exit_code() == 0, "got %r" % run.exit_code())
        if run.status is not None:
            common_checks(run, report)
        return report, run.out
    finally:
        run.close()


# name: (function, retries).
SCENARIOS = {
    "start-q": (drawing(0, keys=b"q"), 1),
    "resize": (resize_mode, 1),
    "resize-top": (resize_top, 1),
    "ctrl-c": (drawing(0, keys=b"\x03"), 0),
    "sigterm": (drawing(143, sig=signal.SIGTERM), 0),
    "sighup": (drawing(129, sig=signal.SIGHUP), 0),
    "sigint": (drawing(130, sig=signal.SIGINT), 0),
    "panic-update": (drawing(2, keys=b"!", panic="update", binary="panic_bin"), 0),
    "panic-cmd": (drawing(2, panic="cmd", binary="panic_bin", at_start=True), 0),
    "panic-watch": (drawing(2, panic="watch", binary="panic_bin", at_start=True), 0),
    "panic-tea-env": (panic_tea_env, 0),
    "live-update": (live_update, 1),
    "live-file": (live_file, 1),
    "links-quit": (links_scenario(True, 0, keys=b"q"), 1),
    "links-sigterm": (links_scenario(True, 143, sig=signal.SIGTERM), 0),
    "links-off": (links_scenario(False, 0, keys=b"q"), 1),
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
    p.add_argument("--panic-bin", dest="panic_bin")
    p.add_argument("--workspace", required=True)
    p.add_argument("--live-bound", dest="live_bound", type=float, default=1.0,
                   help="seconds a file change may take to redraw (live-update)")
    p.add_argument("scenarios", nargs="*")
    a = p.parse_args()
    names = a.scenarios or list(SCENARIOS)
    for n in names:
        if n not in SCENARIOS:
            p.error("unknown scenario %s" % n)
    a.bin = os.path.abspath(a.bin)
    if a.panic_bin:
        a.panic_bin = os.path.abspath(a.panic_bin)
    a.workspace = os.path.abspath(a.workspace)
    ok = True
    for n in names:
        ok = run_scenario(a, n) and ok
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
