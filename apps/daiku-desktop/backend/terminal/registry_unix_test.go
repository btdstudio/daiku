//go:build unix

package terminal

import (
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/ptyx"
)

func openAll(string) bool { return true }

// spawner returns a spawn func for script under /bin/sh -c. The session is
// ended by t.Cleanup.
func spawner(t *testing.T, script string) func() (*Session, error) {
	return func() (*Session, error) {
		s, err := Spawn(ptyx.Spec{
			Program: "/bin/sh",
			Args:    []string{"-c", script},
			Dir:     t.TempDir(),
			Env:     ShellEnv(os.Environ(), "/bin/sh"),
			Cols:    80,
			Rows:    24,
		}, nil)
		if err == nil {
			t.Cleanup(s.End)
		}
		return s, err
	}
}

func start(t *testing.T, r *Registry, root, script string) uint32 {
	t.Helper()
	sid, err := r.StartOrAttach(root, 80, 24, newCollector(), openAll, spawner(t, script))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.EndAll)
	return sid
}

// AC1e: a refused root starts nothing.
func TestARefusedRootStartsNothing(t *testing.T) {
	r := NewRegistry()
	var called atomic.Bool
	_, err := r.StartOrAttach("/nope", 80, 24, newCollector(),
		func(string) bool { return false },
		func() (*Session, error) { called.Store(true); return spawner(t, "sleep 60")() })
	if err == nil || err.Error() != "not an open workspace" {
		t.Fatalf("err %v", err)
	}
	if called.Load() {
		t.Fatal("spawn was called")
	}
	if r.Get("/nope") != nil {
		t.Fatal("a session was registered")
	}
}

func TestConcurrentStartsForOneRootSpawnOnce(t *testing.T) {
	r := NewRegistry()
	t.Cleanup(r.EndAll)
	var count atomic.Int32
	var wg sync.WaitGroup
	sids := make([]uint32, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sids[i], errs[i] = r.StartOrAttach("/r", 80, 24, newCollector(), openAll,
				func() (*Session, error) {
					count.Add(1)
					time.Sleep(100 * time.Millisecond)
					return spawner(t, "sleep 60")()
				})
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("%v", errs)
	}
	if count.Load() != 1 {
		t.Fatalf("spawned %d times", count.Load())
	}
	if sids[0] != sids[1] {
		t.Fatalf("sids %v", sids)
	}
}

// AC2e: re-attaching keeps the shell and the sid.
func TestReattachingKeepsTheSameShellAndSID(t *testing.T) {
	r := NewRegistry()
	sid := start(t, r, "/r", "sleep 60")
	pid := r.Get("/r").Pid()
	again, err := r.StartOrAttach("/r", 100, 30, newCollector(), openAll,
		func() (*Session, error) { t.Error("must not spawn"); return nil, os.ErrInvalid })
	if err != nil {
		t.Fatal(err)
	}
	if again != sid || r.Get("/r").Pid() != pid {
		t.Fatalf("sid %d/%d pid %d/%d", sid, again, pid, r.Get("/r").Pid())
	}
}

func TestTheNextStartAfterAnExitSpawnsANewShellWithANewSID(t *testing.T) {
	r := NewRegistry()
	var rec exitRec
	sid, err := r.StartOrAttach("/r", 80, 24, newCollector(), openAll, func() (*Session, error) {
		s, err := Spawn(ptyx.Spec{Program: "/bin/sh", Args: []string{"-c", "exit 3"},
			Dir: t.TempDir(), Env: ShellEnv(os.Environ(), "/bin/sh"), Cols: 80, Rows: 24}, rec.fn)
		if err == nil {
			t.Cleanup(s.End)
		}
		return s, err
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.EndAll)
	first := r.Get("/r")
	if !waitFor(func() bool { c, _ := rec.result(); return c }) {
		t.Fatal("onExit never ran")
	}
	if _, code := rec.result(); code == nil || *code != 3 {
		t.Fatalf("code %v, want 3", code)
	}
	if !waitFor(func() bool { return r.Get("/r").Closed() }) {
		t.Fatal("not closed")
	}
	sid2 := start(t, r, "/r", "sleep 60")
	if sid2 == sid || r.Get("/r").Pid() == first.Pid() {
		t.Fatalf("sid %d/%d pid %d/%d", sid, sid2, first.Pid(), r.Get("/r").Pid())
	}
}

func TestSyncEndsADroppedRootAndLeavesTheOther(t *testing.T) {
	r := NewRegistry()
	start(t, r, "/a", "sleep 60")
	start(t, r, "/b", "sleep 60")
	a, b := r.Get("/a").Pid(), r.Get("/b").Pid()
	r.Sync([]string{"/b"}, openAll)
	if !waitFor(func() bool { return !alive(a) }) {
		t.Fatal("/a survived")
	}
	if !alive(b) {
		t.Fatal("/b died")
	}
	if r.Get("/a") != nil {
		t.Fatal("/a still registered")
	}
	// An open root that is no longer allowed is ended too.
	r.Sync([]string{"/b"}, func(string) bool { return false })
	if !waitFor(func() bool { return !alive(b) }) {
		t.Fatal("/b survived")
	}
}

func TestSyncNeverStartsASession(t *testing.T) {
	r := NewRegistry()
	r.Sync([]string{"/new"}, openAll)
	if r.Get("/new") != nil {
		t.Fatal("Sync started a session")
	}
}

func TestHideAllHidesEverySessionAndNoneDies(t *testing.T) {
	r := NewRegistry()
	start(t, r, "/a", "sleep 60")
	start(t, r, "/b", "sleep 60")
	r.HideAll()
	for _, root := range []string{"/a", "/b"} {
		s := r.Get(root)
		s.mu.Lock()
		h := s.hidden
		s.mu.Unlock()
		if !h || !alive(s.Pid()) {
			t.Fatalf("%s hidden=%v alive=%v", root, h, alive(s.Pid()))
		}
	}
}

func TestDetachDetachesOnlyThatSink(t *testing.T) {
	r := NewRegistry()
	a, b := newCollector(), newCollector()
	for root, c := range map[string]*collector{"/a": a, "/b": b} {
		if _, err := r.StartOrAttach(root, 80, 24, c, openAll, spawner(t, "sleep 60")); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(r.EndAll)
	r.Detach(a)
	for root, want := range map[string]Sink{"/a": nil, "/b": b} {
		s := r.Get(root)
		s.mu.Lock()
		got := s.sink
		s.mu.Unlock()
		if got != want {
			t.Fatalf("%s sink %v, want %v", root, got, want)
		}
	}
}

func TestEndAllSharesOneGraceAndLeavesNothingAlive(t *testing.T) {
	r := NewRegistry()
	var jobs, shells []int
	for _, root := range []string{"/a", "/b", "/c"} {
		s, job := stubborn(t)
		r.mu.Lock()
		r.sessions[root] = s
		r.mu.Unlock()
		jobs = append(jobs, job)
		shells = append(shells, s.Pid())
	}
	t0 := time.Now()
	r.EndAll()
	took := time.Since(t0)
	if took < ptyx.EndGrace-50*time.Millisecond || took > 2*ptyx.EndGrace+300*time.Millisecond {
		t.Fatalf("EndAll took %v, want one grace", took)
	}
	t.Logf("EndAll of 3 stubborn sessions took %v", took)
	for _, pid := range append(jobs, shells...) {
		if !waitFor(func() bool { return !alive(pid) }) {
			t.Fatalf("pid %d survived", pid)
		}
	}
	if r.Get("/a") != nil {
		t.Fatal("sessions remain")
	}
}

// A sink whose Send never returns must not stall EndAll or Sync (D18).
func TestABlockedSinkDoesNotBlockEndAllOrSync(t *testing.T) {
	r := NewRegistry()
	c := gated()
	t.Cleanup(func() { close(c.release) })
	if _, err := r.StartOrAttach("/a", 80, 24, c, openAll, spawner(t, "echo hi; sleep 60")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.EndAll)
	select {
	case <-c.entered:
	case <-time.After(6 * time.Second):
		t.Fatal("Send never blocked")
	}
	start(t, r, "/b", "sleep 60")
	bpid := r.Get("/b").Pid()
	apid := r.Get("/a").Pid()

	done := make(chan struct{})
	go func() { r.Sync([]string{"/a"}, openAll); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Sync blocked")
	}
	if !waitFor(func() bool { return !alive(bpid) }) {
		t.Fatal("/b survived Sync")
	}

	done = make(chan struct{})
	go func() { r.EndAll(); close(done) }()
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		t.Fatal("EndAll blocked")
	}
	if !waitFor(func() bool { return !alive(apid) }) {
		t.Fatal("/a survived EndAll")
	}
}

func TestEndAllRefusesLaterStarts(t *testing.T) {
	r := NewRegistry()
	r.EndAll()
	var called atomic.Bool
	_, err := r.StartOrAttach("/r", 80, 24, newCollector(), openAll,
		func() (*Session, error) { called.Store(true); return nil, nil })
	if !errors.Is(err, ErrClosed) {
		t.Fatalf("err %v, want ErrClosed", err)
	}
	if called.Load() {
		t.Fatal("spawn was called")
	}
}

func TestEndAllRefusesReattach(t *testing.T) {
	r := NewRegistry()
	start(t, r, "/r", "sleep 60")
	r.EndAll()
	var called atomic.Bool
	_, err := r.StartOrAttach("/r", 80, 24, newCollector(), openAll,
		func() (*Session, error) { called.Store(true); return nil, nil })
	if !errors.Is(err, ErrClosed) {
		t.Fatalf("err %v, want ErrClosed", err)
	}
	if called.Load() {
		t.Fatal("spawn was called")
	}
}

func TestEndAllEndsAnInFlightStart(t *testing.T) {
	r := NewRegistry()
	release := make(chan struct{})
	entered := make(chan struct{})
	var started *Session
	type res struct {
		sid uint32
		err error
	}
	startDone := make(chan res, 1)
	go func() {
		sid, err := r.StartOrAttach("/r", 80, 24, newCollector(), openAll,
			func() (*Session, error) {
				close(entered)
				<-release
				s, err := spawner(t, "sleep 60")()
				started = s
				return s, err
			})
		startDone <- res{sid, err}
	}()
	<-entered
	endDone := make(chan struct{})
	go func() { r.EndAll(); close(endDone) }()
	select {
	case <-endDone:
		t.Fatal("EndAll returned before the in-flight start finished")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	got := <-startDone
	if got.err != nil {
		t.Fatalf("start: %v", got.err)
	}
	select {
	case <-endDone:
	case <-time.After(6 * time.Second):
		t.Fatal("EndAll never returned")
	}
	if started == nil || !started.Closed() {
		t.Fatal("the in-flight session was not ended")
	}
}
