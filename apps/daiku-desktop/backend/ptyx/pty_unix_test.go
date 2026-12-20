//go:build unix

package ptyx

import (
	"bytes"
	"errors"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// collector drains a Pty's output into a buffer.
type collector struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (c *collector) text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.b.String()
}

func (c *collector) has(s string) bool { return strings.Contains(c.text(), s) }

func (c *collector) drain(p Pty) {
	buf := make([]byte, 4096)
	for {
		n, err := p.Read(buf)
		c.mu.Lock()
		c.b.Write(buf[:n])
		c.mu.Unlock()
		if err != nil {
			return
		}
	}
}

// startRaw starts a shell with no collector. Cleanup ends what it started.
func startRaw(t *testing.T, args ...string) *unixPty {
	t.Helper()
	p, err := Start(Spec{
		Program: "/bin/sh",
		Args:    args,
		Dir:     t.TempDir(),
		Env:     append(os.Environ(), "TERM=dumb", "PS1=$ "),
		Cols:    200,
		Rows:    24,
	})
	if err != nil {
		t.Fatal(err)
	}
	u := p.(*unixPty)
	t.Cleanup(func() {
		_ = u.Kill()
		_, _ = u.Wait()
		_ = u.Close()
	})
	return u
}

// start is startRaw plus a collector.
func start(t *testing.T, args ...string) (*unixPty, *collector) {
	t.Helper()
	p := startRaw(t, args...)
	c := &collector{}
	go c.drain(p)
	return p, c
}

// waitFor polls every 10 ms for up to 5 s.
func waitFor(cond func() bool) bool {
	for i := 0; i < 500; i++ {
		if cond() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return cond()
}

func alive(pid int) bool { return syscall.Kill(pid, 0) != syscall.ESRCH }

// pidAfter is the pid printed as tag:<digits> at the end of a line. The
// shell's echo of the command (tag:$$) has no digits and is skipped. The pid
// is killed when the test ends.
func pidAfter(t *testing.T, c *collector, tag string) int {
	t.Helper()
	re := regexp.MustCompile(tag + `:(\d+)[\r\n]`)
	m := re.FindStringSubmatch(c.text())
	if m == nil {
		return 0
	}
	pid, _ := strconv.Atoi(m[1])
	t.Cleanup(func() {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		_ = syscall.Kill(pid, syscall.SIGKILL)
	})
	return pid
}

// stubborn is an interactive shell whose foreground job ignores SIGHUP
// (terminal.rs stubborn). It returns the job's pid.
func stubborn(t *testing.T) (*unixPty, int) {
	t.Helper()
	p, c := start(t, "-i")
	if _, err := p.Write([]byte("sh -c 'trap \"\" HUP; echo job:$$; while :; do sleep 1; done'\n")); err != nil {
		t.Fatal(err)
	}
	var job int
	if !waitFor(func() bool { job = pidAfter(t, c, "job"); return job > 0 }) {
		t.Fatalf("no job pid: %q", c.text())
	}
	return p, job
}

// ended runs End and returns how long it took.
func ended(p Pty) time.Duration {
	t0 := time.Now()
	End(p, EndGrace)
	return time.Since(t0)
}

// AC1: start, write, read.
func TestStartReadWrite(t *testing.T) {
	p, c := start(t, "-i")
	_, _ = p.Write([]byte("echo hi$((1+1))\n"))
	if !waitFor(func() bool { return c.has("hi2") }) {
		t.Fatalf("no output: %q", c.text())
	}
}

// AC1a: resize reaches the program.
func TestResize(t *testing.T) {
	p, c := start(t, "-i")
	if err := p.Resize(100, 30); err != nil {
		t.Fatal(err)
	}
	_, _ = p.Write([]byte("stty size\n"))
	if !waitFor(func() bool { return c.has("30 100") }) {
		t.Fatalf("size not seen: %q", c.text())
	}
}

// OQ1 (D3): an empty Program is an error.
func TestStartNeedsAProgram(t *testing.T) {
	if _, err := Start(Spec{}); err == nil {
		t.Fatal("want an error for an empty Program")
	}
}

// D5: the end of output is io.EOF, not EIO.
func TestReadEndsWithEOF(t *testing.T) {
	p := startRaw(t, "-c", "exit 0")
	res := make(chan error, 1)
	go func() {
		buf := make([]byte, 64)
		for {
			if _, err := p.Read(buf); err != nil {
				res <- err
				return
			}
		}
	}()
	select {
	case err := <-res:
		if !errors.Is(err, io.EOF) {
			t.Fatalf("got %v, want io.EOF", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Read did not end")
	}
}

// terminal.rs end_kills_a_background_job_in_the_shells_group.
func TestEndKillsABackgroundJobInTheShellsGroup(t *testing.T) {
	p, c := start(t, "-c", "sleep 60 & echo bg:$!; wait")
	var bg int
	if !waitFor(func() bool { bg = pidAfter(t, c, "bg"); return bg > 0 }) {
		t.Fatalf("no bg pid: %q", c.text())
	}
	shell := p.Pid()
	if !alive(bg) || !alive(shell) {
		t.Fatal("processes should be alive before End")
	}
	d := ended(p)
	t.Logf("End took %v", d)
	if alive(shell) {
		t.Error("shell still exists after End")
	}
	if !waitFor(func() bool { return !alive(bg) }) {
		t.Error("background job survived")
	}
}

// terminal.rs end_kills_a_foreground_job_that_ignores_hangup_after_the_grace.
func TestEndKillsAForegroundJobThatIgnoresHangupAfterTheGrace(t *testing.T) {
	p, job := stubborn(t)
	if !alive(job) {
		t.Fatal("job should be alive before End")
	}
	d := ended(p)
	t.Logf("End took %v", d)
	if !waitFor(func() bool { return !alive(job) }) {
		t.Error("foreground job survived")
	}
	if d < EndGrace-50*time.Millisecond || d >= 2*time.Second {
		t.Errorf("End took %v, want [%v, 2s)", d, EndGrace-50*time.Millisecond)
	}
	if !waitFor(func() bool { return !alive(p.Pid()) }) {
		t.Error("shell survived")
	}
}

// terminal.rs a_shell_that_exits_on_hangup_ends_well_before_the_grace.
func TestAShellThatExitsOnHangupEndsWellBeforeTheGrace(t *testing.T) {
	p, _ := start(t, "-c", "sleep 60")
	d := ended(p)
	t.Logf("End took %v", d)
	if d >= EndGrace/2 {
		t.Errorf("End took %v, want < %v", d, EndGrace/2)
	}
}

// terminal.rs ending_a_shell_that_already_exited_signals_nothing.
func TestEndingAShellThatAlreadyExitedSignalsNothing(t *testing.T) {
	p, _ := start(t, "-c", "exit 0")
	if !waitFor(func() bool { return !p.TreeAlive() }) {
		t.Fatal("shell did not exit")
	}
	d := ended(p)
	t.Logf("End took %v", d)
	p.mu.Lock()
	n := len(p.groups)
	p.mu.Unlock()
	if n != 0 {
		t.Errorf("recorded %d groups for a reaped shell", n)
	}
	if d >= EndGrace/4 {
		t.Errorf("End took %v, want < %v", d, EndGrace/4)
	}
}

// terminal.rs an_exit_reports_its_code_and_the_next_start_spawns_a_new_shell
// (the exit part).
func TestAnExitReportsItsCode(t *testing.T) {
	p, _ := start(t, "-c", "exit 3")
	e, err := p.Wait()
	if err != nil || e != (Exit{Code: 3}) {
		t.Fatalf("got %+v, %v", e, err)
	}
}

// terminal.rs a_killed_shell_reports_no_code.
func TestAKilledShellReportsSignaled(t *testing.T) {
	p, _ := start(t, "-c", "exec sleep 60")
	if err := syscall.Kill(p.Pid(), syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	e, err := p.Wait()
	if err != nil || e != (Exit{Code: -1, Signaled: true}) {
		t.Fatalf("got %+v, %v", e, err)
	}
}

// terminal.rs showing_after_an_overflow_sends_sigwinch_to_the_program (the
// signal part): the job is in its own group, so Redraw must reach it.
func TestRedrawReachesTheForegroundGroup(t *testing.T) {
	p, c := start(t, "-i")
	_, _ = p.Write([]byte("sh -c 'trap \"echo gotwinch\" WINCH; echo job:$$; while :; do sleep 0.1; done'\n"))
	var job int
	if !waitFor(func() bool { job = pidAfter(t, c, "job"); return job > 0 }) {
		t.Fatalf("no job pid: %q", c.text())
	}
	if fg := p.foreground(); fg != job {
		t.Fatalf("foreground group %d, want the job %d", fg, job)
	}
	if err := p.Redraw(); err != nil {
		t.Fatal(err)
	}
	if !waitFor(func() bool { return c.has("gotwinch\r") }) {
		t.Fatalf("job got no SIGWINCH: %q", c.text())
	}
}

// AC4a: with no job, Redraw signals the shell.
func TestRedrawWithNoForegroundJob(t *testing.T) {
	p, c := start(t, "-c", "trap 'echo gotwinch' WINCH; echo ready:$$; while :; do sleep 0.1; done")
	if !waitFor(func() bool { return pidAfter(t, c, "ready") > 0 }) {
		t.Fatalf("shell not ready: %q", c.text())
	}
	if err := p.Redraw(); err != nil {
		t.Fatal(err)
	}
	if !waitFor(func() bool { return c.has("gotwinch\r") }) {
		t.Fatalf("shell got no SIGWINCH: %q", c.text())
	}
}

// AC2d: Kill with no Hangup first ends the shell and its foreground job.
func TestKillWithoutHangupKillsTheTree(t *testing.T) {
	p, job := stubborn(t)
	if err := p.Kill(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Wait(); err != nil {
		t.Fatal(err)
	}
	if !waitFor(func() bool { return !alive(job) }) {
		t.Error("foreground job survived Kill")
	}
	if p.TreeAlive() && !waitFor(func() bool { return !p.TreeAlive() }) {
		t.Error("tree still alive")
	}
}

// AC2e, AC3: Kill is idempotent, Wait repeats, Close is idempotent.
func TestKillIsIdempotentAndWaitRepeats(t *testing.T) {
	p, _ := start(t, "-c", "sleep 60")
	if err := p.Kill(); err != nil {
		t.Fatal(err)
	}
	first, err := p.Wait()
	if err != nil || !first.Signaled {
		t.Fatalf("got %+v, %v", first, err)
	}
	for i := 0; i < 2; i++ {
		if err := p.Kill(); err != nil {
			t.Fatalf("Kill #%d after reap: %v", i+2, err)
		}
		if again, err := p.Wait(); err != nil || again != first {
			t.Fatalf("Wait #%d: %+v, %v", i+2, again, err)
		}
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

// AC2f: Hangup and Kill after the shell is reaped signal nothing.
func TestHangupAfterReapSignalsNothing(t *testing.T) {
	p, _ := start(t, "-c", "exit 0")
	if _, err := p.Wait(); err != nil {
		t.Fatal(err)
	}
	if err := p.Hangup(); err != nil {
		t.Fatal(err)
	}
	if err := p.Kill(); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	n := len(p.groups)
	p.mu.Unlock()
	if n != 0 {
		t.Errorf("recorded %d groups after reap", n)
	}
	if p.TreeAlive() {
		t.Error("TreeAlive after reap with no groups")
	}
}

func TestArgv0(t *testing.T) {
	p, err := Start(Spec{
		Program: "/bin/sh",
		Argv0:   "-sh",
		Args:    []string{"-c", "echo zero:$0"},
		Dir:     t.TempDir(),
		Env:     append(os.Environ(), "TERM=dumb"),
		Cols:    200,
		Rows:    24,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { End(p, time.Second) })
	var c collector
	go c.drain(p)
	deadline := time.Now().Add(6 * time.Second)
	for !c.has("zero:-sh") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !c.has("zero:-sh") {
		t.Fatalf("output %q lacks zero:-sh", c.text())
	}
}
