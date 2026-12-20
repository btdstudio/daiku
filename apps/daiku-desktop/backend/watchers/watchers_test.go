package watchers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/internal/testws"
	"github.com/btdstudio/daiku/internal/watch"
)

func TestMain(m *testing.M) {
	if err := testws.Setup(); err != nil {
		fmt.Fprintln(os.Stderr, "watchers tests:", err)
		os.Exit(1)
	}
	code := m.Run()
	testws.Cleanup()
	os.Exit(code)
}

// recorder is a sink that keeps what it gets.
type recorder struct {
	mu  sync.Mutex
	got []Payload
}

func (r *recorder) sink(p Payload) {
	r.mu.Lock()
	r.got = append(r.got, p)
	r.mu.Unlock()
}

func (r *recorder) all() []Payload {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.got)
}

// forRoot returns the payloads for one root.
func (r *recorder) forRoot(root string) []Payload {
	var out []Payload
	for _, p := range r.all() {
		if p.Root == root {
			out = append(out, p)
		}
	}
	return out
}

func hasKind(p Payload, kind string) bool {
	for _, c := range p.Changed {
		if c.Kind == kind {
			return true
		}
	}
	return false
}

// waitFor polls until some payload for root satisfies pred, or fails.
func (r *recorder) waitFor(t *testing.T, root string, pred func(Payload) bool) Payload {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, p := range r.forRoot(root) {
			if pred(p) {
				return p
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no wanted event for %s; got %+v", root, r.forRoot(root))
	return Payload{}
}

func countState(ps []Payload) int {
	n := 0
	for _, p := range ps {
		if isState(p) {
			n++
		}
	}
	return n
}

func isReload(p Payload) bool { return p.ReloadAll }

func isState(p Payload) bool { return hasKind(p, "state") }

// start makes a registry over a recorder and stops it with the test.
func start(t *testing.T) (*Registry, *recorder) {
	t.Helper()
	rec := &recorder{}
	r := New(rec.sink)
	t.Cleanup(r.StopAll)
	return r, rec
}

// instant makes the registry's waits end at once and records their lengths.
func instant(r *Registry) chan time.Duration {
	waits := make(chan time.Duration, 64)
	r.after = func(d time.Duration) <-chan time.Time {
		waits <- d
		c := make(chan time.Time, 1)
		c <- time.Time{}
		return c
	}
	return waits
}

func TestPayloadMarshalsFlat(t *testing.T) {
	b, err := json.Marshal(payload("/r", watch.Event{ReloadAll: true}))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"root":"/r","changed":[],"reloadAll":true}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestAShutGateEmitsNothing(t *testing.T) {
	rec := &recorder{}
	g := &gate{sink: rec.sink}
	g.emit(Payload{Root: "a"})
	g.close()
	g.emit(Payload{Root: "b"})
	if got := rec.all(); len(got) != 1 || got[0].Root != "a" {
		t.Errorf("got %+v", got)
	}
}

func TestAStateWriteEmitsStateAndOneWriteOneEvent(t *testing.T) {
	ws := testws.New(t)
	r, rec := start(t)
	r.Sync([]string{ws.Root()})
	first := rec.waitFor(t, ws.Root(), isReload)
	if len(first.Changed) != 0 {
		t.Errorf("first event has changes: %+v", first)
	}
	// A second Sync of the same root starts nothing and sends no reload.
	r.Sync([]string{ws.Root()})
	ok := false
	for try := 0; try < 2 && !ok; try++ {
		seen := countState(rec.forRoot(ws.Root()))
		wrote := time.Now()
		ws.Put("STATE.json", []byte(fmt.Sprintf(`{"try":%d}`, try)))
		rec.waitFor(t, ws.Root(), func(Payload) bool {
			return countState(rec.forRoot(ws.Root())) > seen
		})
		ok = time.Since(wrote) < time.Second
		if !ok {
			t.Logf("event after %v, retrying", time.Since(wrote))
		}
	}
	if !ok {
		t.Error("state event took over 1 s twice")
	}
	time.Sleep(400 * time.Millisecond)
	reloads := 0
	for _, p := range rec.forRoot(ws.Root()) {
		if isReload(p) {
			reloads++
		}
	}
	if reloads != 1 {
		t.Errorf("reloadAll count %d, want 1", reloads)
	}
}

func TestTwoRootsStayIsolated(t *testing.T) {
	a, b := testws.New(t), testws.New(t)
	r, rec := start(t)
	r.Sync([]string{a.Root(), b.Root()})
	rec.waitFor(t, a.Root(), isReload)
	rec.waitFor(t, b.Root(), isReload)
	a.Put("STATE.json", []byte(`{"a":1}`))
	rec.waitFor(t, a.Root(), isState)
	if n := len(rec.forRoot(b.Root())); n != 1 {
		t.Errorf("root b has %d events after a change in a", n)
	}
	b.Put("STATE.json", []byte(`{"b":1}`))
	rec.waitFor(t, b.Root(), isState)
	if n := len(rec.forRoot(a.Root())); n != 2 {
		t.Errorf("root a has %d events after a change in b", n)
	}
}

func TestAClosedRootStopsItsEvents(t *testing.T) {
	ws := testws.New(t)
	r, rec := start(t)
	r.Sync([]string{ws.Root()})
	rec.waitFor(t, ws.Root(), isReload)
	r.Sync(nil)
	ws.Put("STATE.json", []byte(`{"x":1}`))
	time.Sleep(600 * time.Millisecond)
	if n := len(rec.forRoot(ws.Root())); n != 1 {
		t.Errorf("got %d events, want only the first reload", n)
	}
}

func TestStopAllEndsEveryWorker(t *testing.T) {
	r, _ := start(t)
	var started, exited atomic.Int32
	r.run = func(_ string, _ func(watch.Event) error, stop <-chan struct{}) error {
		started.Add(1)
		<-stop
		exited.Add(1)
		return nil
	}
	r.Sync([]string{"a", "b", "c"})
	for started.Load() < 3 {
		time.Sleep(time.Millisecond)
	}
	t0 := time.Now()
	r.StopAll()
	if n := exited.Load(); n != 3 {
		t.Errorf("%d workers exited, want 3", n)
	}
	if d := time.Since(t0); d > 900*time.Millisecond {
		t.Errorf("StopAll took %v", d)
	}
}

func TestAnInjectedErrorRestartsWithAReloadAll(t *testing.T) {
	ws := testws.New(t)
	r, rec := start(t)
	instant(r)
	kill := make(chan struct{})
	var calls atomic.Int32
	r.run = func(root string, emit func(watch.Event) error, stop <-chan struct{}) error {
		first := calls.Add(1) == 1
		inner := make(chan struct{})
		done := make(chan error, 1)
		go func() { done <- watch.Run(root, emit, inner) }()
		var wait <-chan struct{}
		if first {
			wait = kill
		}
		select {
		case <-stop:
			close(inner)
			return <-done
		case <-wait:
			close(inner)
			<-done
			return errors.New("injected")
		}
	}
	r.Sync([]string{ws.Root()})
	rec.waitFor(t, ws.Root(), isReload)
	close(kill)
	deadline := time.Now().Add(5 * time.Second)
	for calls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if calls.Load() < 2 {
		t.Fatal("worker was not restarted")
	}
	// The restarted run's first line is a reloadAll.
	deadline = time.Now().Add(5 * time.Second)
	for len(rec.forRoot(ws.Root())) < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := rec.forRoot(ws.Root()); len(got) < 2 || !isReload(got[1]) {
		t.Fatalf("no reloadAll after the restart: %+v", got)
	}
	ws.Put("STATE.json", []byte(`{"after":1}`))
	rec.waitFor(t, ws.Root(), isState)
}

// step is one fake run: it emits n events, advances the clock, then ends or
// blocks until stop.
type step struct {
	emit int
	took time.Duration
	hold bool
}

// script drives a registry with fake runs, a fake clock and instant waits.
func script(r *Registry, steps []step) (waits chan time.Duration) {
	waits = instant(r)
	var mu sync.Mutex
	clock := time.Unix(0, 0)
	r.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return clock
	}
	i := 0
	r.run = func(_ string, emit func(watch.Event) error, stop <-chan struct{}) error {
		s := step{hold: true}
		if i < len(steps) {
			s = steps[i]
		}
		i++
		for range s.emit {
			_ = emit(watch.Event{Changed: nil})
		}
		mu.Lock()
		clock = clock.Add(s.took)
		mu.Unlock()
		if s.hold {
			<-stop
			return nil
		}
		return errors.New("failed")
	}
	return waits
}

func TestBackoffDoublesToThirtyAndResetsAfterSixty(t *testing.T) {
	r, _ := start(t)
	steps := make([]step, 0, 8)
	for range 7 {
		steps = append(steps, step{})
	}
	steps = append(steps, step{emit: 1, took: 61 * time.Second})
	waits := script(r, steps)
	r.Sync([]string{"a"})
	want := []time.Duration{1, 2, 4, 8, 16, 30, 30, 1}
	for i, w := range want {
		select {
		case got := <-waits:
			if got != w*time.Second {
				t.Errorf("wait %d is %v, want %v", i, got, w*time.Second)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("wait %d never came", i)
		}
	}
}

func TestASpawnFailureReloadsAllOncePerStreak(t *testing.T) {
	r, rec := start(t)
	// Three failures, one run that emits (ends the streak), then two more.
	waits := script(r, []step{{}, {}, {}, {emit: 1, took: time.Second}, {}, {}})
	r.Sync([]string{"a"})
	for range 6 {
		select {
		case <-waits:
		case <-time.After(5 * time.Second):
			t.Fatal("a wait never came")
		}
	}
	// 2 extra reloads (one per streak) plus the 1 emitted event.
	if got := rec.all(); len(got) != 3 {
		t.Fatalf("got %d events, want 3: %+v", len(got), got)
	}
	for _, p := range rec.all() {
		if p.Root != "a" {
			t.Errorf("root %q", p.Root)
		}
	}
	if p := rec.all(); !isReload(p[0]) || isReload(p[1]) || !isReload(p[2]) {
		t.Errorf("order wrong: %+v", p)
	}
}

func TestStopDuringBackoffEndsAtOnce(t *testing.T) {
	r, rec := start(t)
	waits := make(chan time.Duration, 4)
	r.after = func(d time.Duration) <-chan time.Time {
		waits <- d
		return make(chan time.Time) // never fires
	}
	r.run = func(string, func(watch.Event) error, <-chan struct{}) error { return errors.New("failed") }
	r.Sync([]string{"a"})
	select {
	case <-waits:
	case <-time.After(5 * time.Second):
		t.Fatal("no backoff wait")
	}
	r.Sync(nil)
	done := make(chan struct{})
	go func() { r.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker still in its backoff wait")
	}
	if n := len(rec.all()); n != 1 {
		t.Errorf("got %d events, want the one start-failure reload", n)
	}
}

func TestDuplicateRootsRunOnce(t *testing.T) {
	r, _ := start(t)
	var starts atomic.Int32
	r.run = func(_ string, _ func(watch.Event) error, stop <-chan struct{}) error {
		starts.Add(1)
		<-stop
		return nil
	}
	r.Sync([]string{"a", "a", "a"})
	for starts.Load() < 1 {
		time.Sleep(time.Millisecond)
	}
	r.Sync([]string{"a"})
	time.Sleep(50 * time.Millisecond)
	if n := starts.Load(); n != 1 {
		t.Errorf("started %d times, want 1", n)
	}
}

func TestEscapedLikeTheCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("control characters are not valid in Windows names")
	}
	ws := testws.New(t)
	ws.Put("plan/specs/1-x/tickets/S-1.md", []byte("a"))
	r, rec := start(t)
	r.Sync([]string{ws.Root()})
	rec.waitFor(t, ws.Root(), isReload)
	ws.Put("plan/specs/1-x\x1by/tickets/S-\x1b2.md", []byte("a"))
	p := rec.waitFor(t, ws.Root(), func(p Payload) bool {
		for _, c := range p.Changed {
			if c.Kind == "ticket" && c.ID == `S-\x1b2` {
				return true
			}
		}
		return false
	})
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.ContainsRune(b, 0x1b) {
		t.Errorf("raw escape in %q", b)
	}
	if !bytes.Contains(b, []byte(`S-\\x1b2`)) {
		t.Errorf("no escaped id in %s", b)
	}
}
