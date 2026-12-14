package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/internal/watch"
)

// swapWatch replaces watchRun for one test.
func swapWatch(t *testing.T, f func(string, func(watch.Event) error, <-chan struct{}) error) {
	t.Helper()
	old := watchRun
	watchRun = f
	t.Cleanup(func() { watchRun = old })
}

func swapJoin(t *testing.T, d time.Duration) {
	t.Helper()
	old := joinBound
	joinBound = d
	t.Cleanup(func() { joinBound = old })
}

// liveFrames reports whether a live goroutine frame is on any stack.
func liveFrames() bool {
	buf := make([]byte, 1<<20)
	s := string(buf[:runtime.Stack(buf, true)])
	return strings.Contains(s, "(*live).watch") || strings.Contains(s, "(*live).pump") ||
		strings.Contains(s, "fakeWatch")
}

func noLiveFrames(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(joinBound + time.Second)
	for liveFrames() {
		if time.Now().After(deadline) {
			t.Fatal("live goroutine frames remain after stop")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func recvMsg(t *testing.T, ch <-chan tea.Msg) tea.Msg {
	t.Helper()
	select {
	case m := <-ch:
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("no message")
		return nil
	}
}

func noMsg(t *testing.T, ch <-chan tea.Msg) {
	t.Helper()
	select {
	case m := <-ch:
		t.Fatalf("unexpected message %#v", m)
	case <-time.After(100 * time.Millisecond):
	}
}

// fakeWatch blocks until stop closes, after running body.
func fakeWatch(body func(emit func(watch.Event) error)) func(string, func(watch.Event) error, <-chan struct{}) error {
	return func(_ string, emit func(watch.Event) error, stop <-chan struct{}) error {
		if body != nil {
			body(emit)
		}
		<-stop
		return nil
	}
}

// AC13: emit never blocks on a blocked send, and the batches fold.
func TestLiveEmitNeverBlocks(t *testing.T) {
	ch := make(chan tea.Msg) // unbuffered, nobody reading
	var worst time.Duration
	finished := make(chan struct{})
	swapWatch(t, fakeWatch(func(emit func(watch.Event) error) {
		for i := 0; i < 10000; i++ {
			start := time.Now()
			_ = emit(watch.Event{ReloadAll: i == 5000})
			if d := time.Since(start); d > worst {
				worst = d
			}
		}
		close(finished)
	}))
	stop := StartLive(func(m tea.Msg) { ch <- m }, t.TempDir())
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("emit blocked")
	}
	t.Logf("worst emit %v", worst)
	if worst > time.Second {
		t.Errorf("emit took %v", worst)
	}
	// Release: one or two batches, OR of all.
	all := false
	n := 0
	for n < 2 {
		select {
		case m := <-ch:
			all = all || m.(watchBatch).all
			n++
			continue
		case <-time.After(300 * time.Millisecond):
		}
		break
	}
	if n < 1 || n > 2 || !all {
		t.Errorf("batches = %d, all = %v", n, all)
	}
	stop()
}

// AC12: watchEnded only when the watcher ends on its own.
func TestLiveWatchEnded(t *testing.T) {
	t.Run("error at once", func(t *testing.T) {
		swapWatch(t, func(string, func(watch.Event) error, <-chan struct{}) error { return os.ErrInvalid })
		ch := make(chan tea.Msg, 4)
		stop := StartLive(func(m tea.Msg) { ch <- m }, t.TempDir())
		defer stop()
		if _, ok := recvMsg(t, ch).(watchEnded); !ok {
			t.Error("want watchEnded")
		}
	})
	t.Run("nil before stop", func(t *testing.T) {
		swapWatch(t, func(string, func(watch.Event) error, <-chan struct{}) error { return nil })
		ch := make(chan tea.Msg, 4)
		stop := StartLive(func(m tea.Msg) { ch <- m }, t.TempDir())
		defer stop()
		if _, ok := recvMsg(t, ch).(watchEnded); !ok {
			t.Error("want watchEnded")
		}
	})
	t.Run("return after stop", func(t *testing.T) {
		swapWatch(t, fakeWatch(nil))
		ch := make(chan tea.Msg, 4)
		stop := StartLive(func(m tea.Msg) { ch <- m }, t.TempDir())
		stop()
		noMsg(t, ch)
	})
}

// AC14, live half: a first ReloadAll event is one watchBatch{all:true}.
func TestLiveFirstEventReloadsAll(t *testing.T) {
	swapWatch(t, fakeWatch(func(emit func(watch.Event) error) { _ = emit(watch.Event{ReloadAll: true}) }))
	ch := make(chan tea.Msg, 4)
	stop := StartLive(func(m tea.Msg) { ch <- m }, t.TempDir())
	defer stop()
	if b, ok := recvMsg(t, ch).(watchBatch); !ok || !b.all {
		t.Errorf("got %#v", b)
	}
}

// AC5: stop leaves no goroutine, panics reach send, a stuck watcher is bounded.
func TestLiveStopJoins(t *testing.T) {
	swapWatch(t, fakeWatch(nil))
	stop := StartLive(func(tea.Msg) {}, t.TempDir())
	stop()
	stop() // idempotent
	noLiveFrames(t)
}

func TestLiveWatcherPanic(t *testing.T) {
	swapWatch(t, func(string, func(watch.Event) error, <-chan struct{}) error { panic("raw \x1b[31m") })
	ch := make(chan tea.Msg, 4)
	stop := StartLive(func(m tea.Msg) { ch <- m }, t.TempDir())
	defer stop()
	p, ok := recvMsg(t, ch).(watchPanic)
	if !ok || p.v != "raw \x1b[31m" {
		t.Errorf("got %#v", p)
	}
}

func TestLivePumpPanic(t *testing.T) {
	swapWatch(t, fakeWatch(func(emit func(watch.Event) error) { _ = emit(watch.Event{}) }))
	ch := make(chan tea.Msg, 4)
	stop := StartLive(func(m tea.Msg) {
		if _, ok := m.(watchBatch); ok {
			panic("send boom")
		}
		ch <- m
	}, t.TempDir())
	defer stop()
	p, ok := recvMsg(t, ch).(watchPanic)
	if !ok || p.v != "send boom" {
		t.Errorf("got %#v", p)
	}
}

func TestLiveStopBounded(t *testing.T) {
	swapJoin(t, 50*time.Millisecond)
	release := make(chan struct{})
	started := make(chan struct{})
	var once sync.Once
	swapWatch(t, func(string, func(watch.Event) error, <-chan struct{}) error {
		once.Do(func() { close(started) })
		<-release // ignores stop
		return nil
	})
	stop := StartLive(func(tea.Msg) {}, t.TempDir())
	<-started
	start := time.Now()
	stop()
	d := time.Since(start)
	close(release)
	t.Logf("stop took %v", d)
	if d < 50*time.Millisecond || (d > 2*time.Second && !raceOn) {
		t.Errorf("stop took %v, want about 50ms", d)
	}
}

// Update raises a watchPanic, and rethrow records it escaped.
func TestUpdateWatchPanic(t *testing.T) {
	m := New(t.TempDir(), testEnv())
	r := recovered(func() { m.Update(watchPanic{v: "watch \x1b[31m"}) })
	err, ok := r.(error)
	if !ok {
		t.Fatalf("re-panic value is %T", r)
	}
	if strings.ContainsRune(err.Error(), 0x1b) || strings.ContainsRune(LastPanic().Error(), 0x1b) {
		t.Errorf("raw ESC in %q", err.Error())
	}
}

// The real watcher: a first batch, then one after a file is written.
func TestLiveRealWatcher(t *testing.T) {
	if testing.Short() {
		t.Skip("real watcher")
	}
	root := copyFixture(t, "next-mixed")
	ch := make(chan tea.Msg, 64)
	stop := StartLive(func(m tea.Msg) { ch <- m }, root)
	b, ok := recvMsg(t, ch).(watchBatch)
	if !ok || !b.all {
		t.Fatalf("first message %#v", b)
	}
	deadline := time.Now().Add(5 * time.Second)
	got := false
	for !got && time.Now().Before(deadline) {
		if err := os.WriteFile(filepath.Join(root, "build", "tickets", "N-9999.md"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		select {
		case m := <-ch:
			_, got = m.(watchBatch)
		case <-time.After(300 * time.Millisecond):
		}
	}
	if !got {
		t.Error("no batch after a write")
	}
	stop()
	noLiveFrames(t)
}

// nextBatch waits for a watchBatch, re-running poke now and then.
func nextBatch(t *testing.T, ch <-chan tea.Msg, poke func()) watchBatch {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case m := <-ch:
			if b, ok := m.(watchBatch); ok {
				return b
			}
		case <-time.After(400 * time.Millisecond):
			poke()
		}
	}
	t.Fatal("no batch")
	return watchBatch{}
}

// quiet drains the channel until nothing arrives for a while.
func quiet(ch <-chan tea.Msg) {
	for {
		select {
		case <-ch:
		case <-time.After(400 * time.Millisecond):
			return
		}
	}
}

// AC1: a real write that rewrites an existing draft to ready moves it.
func TestLiveRealWatcherRewriteMovesTicket(t *testing.T) {
	if testing.Short() {
		t.Skip("real watcher")
	}
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 120, 40)
	m.tabs[tabBuild].sel = draftPath
	ch := make(chan tea.Msg, 64)
	stop := StartLive(func(msg tea.Msg) { ch <- msg }, root)
	defer stop()
	quiet(ch)
	makeReady(t, root)
	b := nextBatch(t, ch, func() { makeReady(t, root) })
	_, c := m.Update(b)
	run(m, c)
	if !inColumn(m, "ready") || inColumn(m, "draft") {
		t.Error("N-0001 did not move to Ready")
	}
	if m.tabs[tabBuild].sel != draftPath || !strings.Contains(plain(m), "N-0001") {
		t.Errorf("selection %q, visible %v", m.tabs[tabBuild].sel, strings.Contains(plain(m), "N-0001"))
	}
}

// AC2: a real write to an open file re-reads it.
func TestLiveRealWatcherOpenFile(t *testing.T) {
	if testing.Short() {
		t.Skip("real watcher")
	}
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 100, 30)
	openFile(m, draftFile)
	if m.top().kind != lvFile {
		t.Fatalf("kind %v", m.top().kind)
	}
	ch := make(chan tea.Msg, 64)
	stop := StartLive(func(msg tea.Msg) { ch <- msg }, root)
	defer stop()
	quiet(ch)
	write := func() { writeFile(t, root, draftFile, mustRead(t, root, draftFile)+"\nLIVEMARK\n") }
	write()
	b := nextBatch(t, ch, write)
	_, c := m.Update(b)
	run(m, c)
	if l := m.top(); l.kind != lvFile || !strings.Contains(shownText(l), "LIVEMARK") {
		t.Errorf("kind %v text %q", l.kind, shownText(l))
	}
}
