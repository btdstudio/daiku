//go:build unix

package terminal

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/ptyx"
)

// collector is a Sink that decodes frames. It can block or fail on command.
type collector struct {
	mu     sync.Mutex
	sids   map[uint32]bool
	got    []byte
	chunks []int
	times  []time.Time
	err    error
	calls  int

	entered chan struct{} // gate: receives once when a Send is waiting
	release chan struct{} // gate: a Send waits until this is closed
	ack     func(n int)   // called with each payload size, if set
}

func newCollector() *collector { return &collector{sids: map[uint32]bool{}} }

// gated is a collector whose Send blocks until release is closed.
func gated() *collector {
	c := newCollector()
	c.entered = make(chan struct{}, 1)
	c.release = make(chan struct{})
	return c
}

func (c *collector) Send(f []byte) error {
	if len(f) < 4 {
		return errors.New("short frame")
	}
	c.mu.Lock()
	c.calls++
	c.sids[binary.LittleEndian.Uint32(f)] = true
	c.chunks = append(c.chunks, len(f)-4)
	c.got = append(c.got, f[4:]...)
	c.times = append(c.times, time.Now())
	ack := c.ack
	c.mu.Unlock()
	if c.entered != nil {
		select {
		case c.entered <- struct{}{}:
		default:
		}
		<-c.release
	}
	if ack != nil {
		ack(len(f) - 4)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *collector) setErr(err error) {
	c.mu.Lock()
	c.err = err
	c.mu.Unlock()
}

func (c *collector) length() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.got)
}

func (c *collector) text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.got)
}

func (c *collector) has(s string) bool { return strings.Contains(c.text(), s) }

func (c *collector) bytes() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return bytes.Clone(c.got)
}

func (c *collector) callCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

// waitFor polls every 10 ms for up to 6 s.
func waitFor(cond func() bool) bool {
	for i := 0; i < 600; i++ {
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
	m := regexp.MustCompile(tag + `:(\d+)[\r\n]`).FindStringSubmatch(c.text())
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

// exitRec records an onExit call.
type exitRec struct {
	mu     sync.Mutex
	called bool
	code   *int
}

func (e *exitRec) fn(code *int) {
	e.mu.Lock()
	e.called, e.code = true, code
	e.mu.Unlock()
}

func (e *exitRec) result() (bool, *int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.called, e.code
}

// spawnWith runs /bin/sh with args. Cleanup ends the session.
func spawnWith(t *testing.T, onExit func(*int), args ...string) *Session {
	t.Helper()
	s, err := Spawn(ptyx.Spec{
		Program: "/bin/sh",
		Args:    args,
		Dir:     t.TempDir(),
		Env:     ShellEnv(os.Environ(), "/bin/sh"),
		Cols:    80,
		Rows:    24,
	}, onExit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.End)
	return s
}

// spawnSh runs script under /bin/sh -c.
func spawnSh(t *testing.T, script string) *Session {
	t.Helper()
	return spawnWith(t, nil, "-c", script)
}

// attached spawns script and attaches a new collector.
func attached(t *testing.T, script string) (*Session, *collector) {
	t.Helper()
	s := spawnSh(t, script)
	c := newCollector()
	s.attach(c)
	return s, c
}

// stubborn is an interactive shell whose foreground job ignores SIGHUP. It
// returns the job's pid.
func stubborn(t *testing.T) (*Session, int) {
	t.Helper()
	s := spawnWith(t, nil, "-i")
	c := newCollector()
	s.attach(c)
	s.Write([]byte("sh -c 'trap \"\" HUP; echo job:$$; while :; do sleep 1; done'\n"))
	var job int
	if !waitFor(func() bool { job = pidAfter(t, c, "job"); return job > 0 }) {
		t.Fatalf("no job pid: %q", c.text())
	}
	return s, job
}

func (s *Session) replayEndsWith(suffix string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return bytes.HasSuffix(s.replay, []byte(suffix))
}

const flood = "head -c 3000000 /dev/zero | tr '\\0' x"

// AC2: a flood that is never acked stays under the high water.
func TestAFloodNeverAckedStaysUnderTheHighWater(t *testing.T) {
	s, c := attached(t, flood)
	if !waitFor(func() bool { return c.length() >= LowWater }) {
		t.Fatal("no output")
	}
	// Nothing is acked, so nothing more may flow.
	time.Sleep(300 * time.Millisecond)
	limit := HighWater + MaxChunk + readBuf
	if n := c.length(); n > limit {
		t.Fatalf("%d > %d", n, limit)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, n := range c.chunks {
		if n > MaxChunk {
			t.Fatalf("chunk of %d", n)
		}
	}
	if len(c.sids) != 1 || !c.sids[s.SID()] {
		t.Fatalf("frames carried sids %v, want only %d", c.sids, s.SID())
	}
}

// AC2: acking drains a 3 MB flood in bounded chunks.
func TestAckingDrainsA3MBFloodInBoundedChunks(t *testing.T) {
	s, c := attached(t, flood)
	acked := 0
	t0 := time.Now()
	if !waitFor(func() bool {
		n := c.length()
		s.Ack(n - acked)
		acked = n
		return n >= 3_000_000
	}) {
		t.Fatalf("got only %d bytes", c.length())
	}
	t.Logf("3 MB drained in %v", time.Since(t0))
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, n := range c.chunks {
		if n > MaxChunk {
			t.Fatalf("chunk of %d", n)
		}
	}
}

// AC3: a hidden session holds output until shown, in order.
func TestAHiddenSessionHoldsOutputUntilShownInOrder(t *testing.T) {
	s, c := attached(t, "sleep 0.2; echo one; echo two; sleep 60")
	s.SetHidden(true)
	// The replay and the queue are fed together, so "two" in the replay
	// means it was queued, and held.
	if !waitFor(func() bool { return s.replayEndsWith("two\r\n") }) {
		t.Fatal("output never arrived")
	}
	if n := c.length(); n != 0 {
		t.Fatalf("%d bytes reached a hidden page", n)
	}
	s.SetHidden(false)
	if !waitFor(func() bool { return c.has("one\r\ntwo\r\n") }) {
		t.Fatalf("got %q", c.text())
	}
}

// AC3: hiding a session blocked at the high water unblocks it.
func TestHidingASessionBlockedAtTheHighWaterUnblocksIt(t *testing.T) {
	s, c := attached(t, flood+"; echo done; sleep 60")
	// Shown and never acked: the reader blocks at the high water.
	if !waitFor(func() bool { return c.length() >= LowWater }) {
		t.Fatal("no output")
	}
	time.Sleep(300 * time.Millisecond)
	s.SetHidden(true)
	// Hidden: the program must run to the end.
	if !waitFor(func() bool { return s.replayEndsWith("done\r\n") }) {
		t.Fatal("the program stayed blocked")
	}
}

// AC4: the replay repaints a reattached view.
func TestReplayRepaintsAReattachedView(t *testing.T) {
	s, c := attached(t, "printf '\\033[?2004h'; echo first; sleep 60")
	if !waitFor(func() bool { return c.has("first") }) {
		t.Fatal("no output")
	}
	c2 := newCollector()
	s.attach(c2)
	if !waitFor(func() bool { return c2.has("first") }) {
		t.Fatalf("got %q", c2.text())
	}
	g := c2.bytes()
	if !bytes.HasPrefix(g, []byte("\x1bc")) {
		t.Errorf("no reset first: %q", g)
	}
	if !bytes.HasSuffix(g, []byte("\x1b[?2004h")) {
		t.Errorf("modes not restored last: %q", g)
	}
}

const hiddenFlood = "yes xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx | head -c 12000000; echo done; "

// AC4: a hidden flood repaints with a reset, the tail and the modes.
func TestAHiddenFloodRepaintsWithResetTailAndModes(t *testing.T) {
	s, c := attached(t, "sleep 0.3; printf '\\033[?1049h\\033[?2004h\\033[?1006h'; "+hiddenFlood+"sleep 60")
	s.SetHidden(true)
	// The program is never blocked: it reaches "done" while hidden.
	if !waitFor(func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.overflow && bytes.HasSuffix(s.replay, []byte("done\r\n"))
	}) {
		t.Fatal("no overflow, or the program blocked")
	}
	if n := c.length(); n >= 100_000 {
		t.Fatalf("a hidden page was sent %d bytes", n)
	}
	s.SetHidden(false)
	tail := []byte("done\r\n\x1b[?1049h\x1b[?1006h\x1b[?2004h")
	if !waitFor(func() bool { return bytes.HasSuffix(c.bytes(), tail) }) {
		t.Fatal("no repaint tail")
	}
	g := c.bytes()
	if !bytes.HasPrefix(g, []byte("\x1bc")) {
		t.Error("no reset first")
	}
	if len(g) >= HiddenCap {
		t.Errorf("repaint of %d bytes should be the replay, not the queue", len(g))
	}
}

// AC4: showing after an overflow asks the program to redraw (SIGWINCH).
func TestShowingAfterAnOverflowRedraws(t *testing.T) {
	s, c := attached(t, "trap 'echo winch' WINCH; sleep 0.3; "+hiddenFlood+"while :; do sleep 0.1; done")
	s.SetHidden(true)
	if !waitFor(func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.overflow && bytes.Contains(s.replay, []byte("done"))
	}) {
		t.Fatal("no overflow, or the program blocked")
	}
	if c.has("winch") {
		t.Fatal("winch before show")
	}
	s.SetHidden(false)
	if !waitFor(func() bool { return c.has("winch") }) {
		t.Fatal("the program was not told to redraw")
	}
}

// AC6: ending a live session does not call onExit.
func TestEndingALiveSessionDoesNotCallOnExit(t *testing.T) {
	var rec exitRec
	s := spawnWith(t, rec.fn, "-c", "sleep 60")
	s.End()
	if !waitFor(s.Closed) {
		t.Fatal("not closed")
	}
	time.Sleep(300 * time.Millisecond)
	if called, _ := rec.result(); called {
		t.Fatal("onExit ran after End")
	}
}

// AC1: the shell runs as a login shell, in the root, with the terminal
// variables.
func TestTheShellRunsAsALoginShellInTheRootWithTheTerminalVariables(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// HOME is the root, so the login shell stays out of the developer's profile.
	environ := append(os.Environ(), "HOME="+root, "SHELL=/bin/sh")
	spec := ShellSpec(root, 80, 24, environ, "/bin/sh\n", func(string) bool { return true })
	if spec.Program != "/bin/sh" || spec.Argv0 != "-sh" {
		t.Fatalf("spec %q argv0 %q", spec.Program, spec.Argv0)
	}
	s, err := Spawn(spec, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.End)
	c := newCollector()
	s.attach(c)
	s.Write([]byte("echo \"$0|$PWD|$TERM|$COLORTERM|$TERM_PROGRAM\"; exit\n"))
	want := "-sh|" + root + "|xterm-256color|truecolor|daiku"
	if !waitFor(func() bool { return c.has(want) }) {
		t.Fatalf("want %q in %q", want, c.text())
	}
}

// AC5: an exit reports its code.
func TestAnExitReportsItsCodeAndTheNextStartSpawnsANewShell(t *testing.T) {
	var rec exitRec
	s := spawnWith(t, rec.fn, "-c", "exit 3")
	s.attach(newCollector())
	if !waitFor(func() bool { c, _ := rec.result(); return c }) {
		t.Fatal("onExit never ran")
	}
	_, code := rec.result()
	if code == nil || *code != 3 {
		t.Fatalf("code %v, want 3", code)
	}
	if !waitFor(s.Closed) {
		t.Fatal("not closed")
	}
	// The next start spawns a new shell with a new sid (the registry's half
	// is in registry_unix_test.go).
	s2 := spawnSh(t, "sleep 60")
	if s2.SID() == s.SID() || s2.Pid() == s.Pid() {
		t.Fatalf("sid %d/%d pid %d/%d", s.SID(), s2.SID(), s.Pid(), s2.Pid())
	}
}

// AC5: a killed shell reports no code.
func TestAKilledShellReportsNoCode(t *testing.T) {
	var rec exitRec
	s := spawnWith(t, rec.fn, "-c", "exec sleep 60")
	if err := syscall.Kill(s.Pid(), syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	if !waitFor(func() bool { c, _ := rec.result(); return c }) {
		t.Fatal("onExit never ran")
	}
	if _, code := rec.result(); code != nil {
		t.Fatalf("code %d, want nil", *code)
	}
}

// R12: later chunks wait out the coalesce.
func TestLaterChunksCoalesce(t *testing.T) {
	_, c := attached(t, "i=0; while [ $i -lt 100 ]; do echo line$i; sleep 0.002; i=$((i+1)); done; echo end; sleep 60")
	if !waitFor(func() bool { return c.has("end\r\n") }) {
		t.Fatal("no output")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.times) < 3 {
		t.Fatalf("only %d chunks", len(c.times))
	}
	for i := 1; i < len(c.times); i++ {
		if gap := c.times[i].Sub(c.times[i-1]); gap < 3*time.Millisecond {
			t.Fatalf("chunks %d and %d only %v apart", i-1, i, gap)
		}
	}
}

// R14, D7: a send error detaches, resets the credit and drops later output.
func TestASendErrorDetachesWithCreditReset(t *testing.T) {
	s := spawnSh(t, "sleep 0.3; echo a; sleep 0.3; echo b; sleep 60")
	c := newCollector()
	c.setErr(errors.New("page gone"))
	s.attach(c)
	if !waitFor(func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return c.callCount() == 1 && s.sink == nil && s.unacked == 0
	}) {
		t.Fatalf("calls %d: not detached with credit reset", c.callCount())
	}
	if !waitFor(func() bool { return s.replayEndsWith("b\r\n") }) {
		t.Fatal("no second output")
	}
	if n := c.callCount(); n != 1 {
		t.Fatalf("%d sends after the failure", n-1)
	}
	s.mu.Lock()
	queued := len(s.pending)
	s.mu.Unlock()
	if queued != 0 {
		t.Fatalf("%d bytes queued with no sink", queued)
	}
	// A later attach repaints everything.
	c2 := newCollector()
	s.attach(c2)
	if !waitFor(func() bool { return c2.has("a\r\nb\r\n") }) {
		t.Fatalf("got %q", c2.text())
	}
}

// D7: a stale send error leaves the new sink in place.
func TestAStaleSendErrorKeepsTheNewSink(t *testing.T) {
	s := spawnSh(t, "echo first; cat")
	c1 := gated()
	s.attach(c1)
	select {
	case <-c1.entered:
	case <-time.After(6 * time.Second):
		t.Fatal("the first sink was never sent to")
	}
	c2 := newCollector()
	s.attach(c2)
	c1.setErr(errors.New("old page gone"))
	close(c1.release)
	if !waitFor(func() bool { return c2.has("first") }) {
		t.Fatalf("new sink got %q", c2.text())
	}
	// Let the failed send finish, then prove the new sink survived it.
	time.Sleep(100 * time.Millisecond)
	s.mu.Lock()
	keeps := s.sink == Sink(c2)
	s.mu.Unlock()
	if !keeps {
		t.Fatal("the failed send of the old sink detached the new one")
	}
	s.Write([]byte("second\n"))
	if !waitFor(func() bool { return c2.has("second") }) {
		t.Fatalf("new sink got %q", c2.text())
	}
}

// AC2: Ctrl+C stops a flood within 200 ms.
func TestCtrlCStopsOutputWithin200ms(t *testing.T) {
	s := spawnWith(t, nil, "-i")
	c := newCollector()
	c.mu.Lock()
	c.ack = s.Ack // the page acks as it goes
	c.mu.Unlock()
	s.attach(c)
	s.Write([]byte("yes xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\n"))
	if !waitFor(func() bool { return c.length() >= 500_000 }) {
		t.Fatalf("no flood: %d bytes", c.length())
	}
	t0 := time.Now()
	s.Write([]byte{0x03})
	time.Sleep(200 * time.Millisecond)
	n := c.length()
	c.mu.Lock()
	last := c.times[len(c.times)-1]
	c.mu.Unlock()
	t.Logf("last frame %v after Ctrl+C; %d bytes at 200 ms", last.Sub(t0), n)
	time.Sleep(300 * time.Millisecond)
	if after := c.length(); after != n {
		t.Fatalf("%d bytes arrived after the 200 ms bound", after-n)
	}
}

// R16, D10: detach resets the credit and wakes a blocked reader.
func TestDetachResetsCreditAndWakesTheReader(t *testing.T) {
	s, c := attached(t, flood+"; echo done; sleep 60")
	if !waitFor(func() bool { return c.length() >= LowWater }) {
		t.Fatal("no output")
	}
	time.Sleep(300 * time.Millisecond) // the reader is blocked at the high water
	s.detach(newCollector())           // another sink: nothing changes
	s.mu.Lock()
	still := s.sink == Sink(c)
	s.mu.Unlock()
	if !still {
		t.Fatal("detaching a different sink cleared this one")
	}
	if s.replayEndsWith("done\r\n") {
		t.Fatal("the reader was not blocked")
	}
	s.detach(c)
	s.mu.Lock()
	if s.sink != nil || s.unacked != 0 {
		t.Errorf("sink %v unacked %d after detach", s.sink, s.unacked)
	}
	s.mu.Unlock()
	if !waitFor(func() bool { return s.replayEndsWith("done\r\n") }) {
		t.Fatal("the reader stayed blocked after detach")
	}
}

// R13: with no sink nothing queues.
func TestWithNoSinkNothingQueues(t *testing.T) {
	s := spawnSh(t, "echo hello; sleep 60")
	if !waitFor(func() bool { return s.replayEndsWith("hello\r\n") }) {
		t.Fatal("no output")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pending) != 0 || s.unacked != 0 {
		t.Fatalf("pending %d unacked %d", len(s.pending), s.unacked)
	}
}

// D8: Write never blocks once the session has ended.
func TestWriteAfterEndReturns(t *testing.T) {
	// The program never reads, so the writes back up and Write blocks.
	s := spawnSh(t, "sleep 60")
	done := make(chan struct{})
	go func() {
		defer close(done)
		chunk := bytes.Repeat([]byte("x"), 1024)
		for range 2000 {
			s.Write(chunk)
		}
	}()
	time.Sleep(200 * time.Millisecond)
	s.End()
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		t.Fatal("Write stayed blocked after End")
	}
	start := time.Now()
	for range 1000 {
		s.Write([]byte("late"))
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("Write after End took %v", d)
	}
}

// AC6: End kills a foreground job that ignores hangup, after the grace.
func TestEndKillsAForegroundJobThatIgnoresHangupAfterTheGrace(t *testing.T) {
	s, job := stubborn(t)
	if !alive(job) {
		t.Fatal("the job should be alive before End")
	}
	t0 := time.Now()
	s.End()
	took := time.Since(t0)
	if !waitFor(func() bool { return !alive(job) }) {
		t.Fatal("foreground job survived")
	}
	if took < ptyx.EndGrace-50*time.Millisecond {
		t.Fatalf("End took %v, less than the grace", took)
	}
	if !waitFor(func() bool { return !alive(s.Pid()) }) {
		t.Fatal("shell survived")
	}
}
