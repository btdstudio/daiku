package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

const (
	eventually = 10 * time.Second
	quiet      = 700 * time.Millisecond
)

// sink counts calls and signals each one.
type sink struct {
	n  atomic.Int32
	ch chan struct{}
}

func newSink() *sink { return &sink{ch: make(chan struct{}, 64)} }

func (s *sink) call() { s.n.Add(1); s.ch <- struct{}{} }

// drain counts the calls that arrive within wait.
func (s *sink) drain(wait time.Duration) int {
	n := 0
	end := time.After(wait)
	for {
		select {
		case <-s.ch:
			n++
		case <-end:
			return n
		}
	}
}

func (s *sink) waitOne(t *testing.T, what string) {
	t.Helper()
	select {
	case <-s.ch:
	case <-time.After(eventually):
		t.Fatalf("%s: no call within %v", what, eventually)
	}
	s.drain(quiet)
}

func TestTheWatcherFiresForCreateRewriteRenameAndDeleteOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg")
	s := newSink()
	w, err := Watch(dir, s.call)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	file := filepath.Join(dir, File)

	// The OS may miss a change that lands before the watch is in place: retry.
	fired := false
	for i, end := 1, time.Now().Add(eventually); time.Now().Before(end) && !fired; i++ {
		if err := os.WriteFile(file, []byte(fmt.Sprintf(`{"a":%d}`, i)), 0o644); err != nil {
			t.Fatal(err)
		}
		select {
		case <-s.ch:
			fired = true
		case <-time.After(2 * time.Second):
		}
	}
	if !fired {
		t.Fatal("create: no call")
	}
	s.drain(quiet)

	if err := os.WriteFile(file, []byte(`{"theme":"tokyo-night"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s.waitOne(t, "rewrite")

	tmp := filepath.Join(dir, "settings.json.tmp")
	if err := os.WriteFile(tmp, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, file); err != nil {
		t.Fatal(err)
	}
	s.waitOne(t, "rename over")

	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	s.waitOne(t, "delete")

	if err := os.WriteFile(filepath.Join(dir, "view-state.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := s.drain(quiet); n != 0 {
		t.Fatalf("another file fired %d times", n)
	}
}

func TestTheWatcherCreatesTheDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	w, err := Watch(dir, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("dir not created: %v", err)
	}
}

func TestWatchFailsWhenTheDirCannotBeMade(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if w, err := Watch(filepath.Join(f, "sub"), func() {}); err == nil {
		w.Close()
		t.Fatal("want an error")
	}
}

func TestABurstFiresOnce(t *testing.T) {
	dir := t.TempDir()
	s := newSink()
	w, err := watchWith(dir, s.call, 400*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	file := filepath.Join(dir, File)
	// Retry the first write until the watch is live, then burst inside the debounce.
	for i := 0; ; i++ {
		os.WriteFile(file, []byte(fmt.Sprint(i)), 0o644)
		if s.n.Load() > 0 || i > 50 {
			break
		}
		select {
		case <-s.ch:
		case <-time.After(100 * time.Millisecond):
			continue
		}
		break
	}
	s.drain(quiet + 400*time.Millisecond)
	before := s.n.Load()
	for i := 0; i < 10; i++ {
		if err := os.WriteFile(file, []byte(fmt.Sprint("b", i)), 0o644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case <-s.ch:
	case <-time.After(eventually):
		t.Fatal("burst: no call")
	}
	if extra := s.drain(900 * time.Millisecond); extra != 0 {
		t.Fatalf("burst gave %d extra calls", extra)
	}
	if got := s.n.Load() - before; got != 1 {
		t.Fatalf("burst gave %d calls", got)
	}
}

func TestCloseStopsTheWatcher(t *testing.T) {
	dir := t.TempDir()
	s := newSink()
	w, err := watchWith(dir, s.call, 300*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, File)
	for i := 0; i < 5; i++ {
		os.WriteFile(file, []byte(fmt.Sprint(i)), 0o644)
		time.Sleep(20 * time.Millisecond)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	after := s.n.Load()
	os.WriteFile(file, []byte("late"), 0o644)
	time.Sleep(quiet)
	if s.n.Load() != after {
		t.Fatal("onChange ran after Close returned")
	}
}

func TestARewriteFiresWithinOneSecond(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg")
	s := newSink()
	w, err := Watch(dir, s.call)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	file := filepath.Join(dir, File)

	// Retry the create until the watch is live, then let it go quiet.
	fired := false
	for i, end := 1, time.Now().Add(eventually); time.Now().Before(end) && !fired; i++ {
		if err := os.WriteFile(file, []byte(fmt.Sprintf(`{"a":%d}`, i)), 0o644); err != nil {
			t.Fatal(err)
		}
		select {
		case <-s.ch:
			fired = true
		case <-time.After(2 * time.Second):
		}
	}
	if !fired {
		t.Fatal("create: no call")
	}
	s.drain(quiet)

	t0 := time.Now()
	if err := os.WriteFile(file, []byte(`{"theme":"tokyo-night"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.ch:
		got := time.Since(t0)
		t.Logf("rewrite latency %v", got)
		if got > time.Second {
			t.Fatalf("rewrite took %v, want within 1s", got)
		}
	case <-time.After(eventually):
		t.Fatalf("rewrite: no call within %v", eventually)
	}
}
