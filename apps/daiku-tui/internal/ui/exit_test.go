package ui

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/internal/watch"
)

// headless runs a real tea.Program on root with no TTY: input is a pipe that
// stays open, output a buffer. It returns the program, a channel with Run's
// error, and a func that closes the input.
func headless(t *testing.T, root string) (*tea.Program, <-chan error, func()) {
	t.Helper()
	in, out := io.Pipe()
	p := tea.NewProgram(New(root, testEnv()), tea.WithInput(in), tea.WithOutput(&bytes.Buffer{}),
		tea.WithoutSignalHandler(), tea.WithWindowSize(100, 30))
	done := make(chan error, 1)
	go func() { _, err := p.Run(); done <- err }()
	return p, done, func() { out.Close() }
}

// quietStderr sends os.Stderr to a temp file for the test: Bubble Tea prints
// a recovered panic and its stack there.
func quietStderr(t *testing.T) {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = f
	t.Cleanup(func() { os.Stderr = old; f.Close() })
}

func waitRun(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("p.Run did not return")
		return nil
	}
}

// AC5: after a q through the real program, stop joins both goroutines.
func TestExitPathQuit(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	p, done, closeIn := headless(t, root)
	defer closeIn()
	stop := StartLive(p.Send, root)
	p.Send(keyMsg("q"))
	if err := waitRun(t, done); err != nil {
		t.Fatalf("Run: %v", err)
	}
	stop()
	noLiveFrames(t)
}

// AC5: a panic in the watcher goroutine ends Run with ErrProgramPanic; stop
// still joins.
func TestExitPathWatcherPanic(t *testing.T) {
	quietStderr(t)
	swapWatch(t, func(string, func(watch.Event) error, <-chan struct{}) error { panic("watch boom") })
	root := copyFixture(t, "next-mixed")
	p, done, closeIn := headless(t, root)
	defer closeIn()
	stop := StartLive(p.Send, root)
	err := waitRun(t, done)
	if !errors.Is(err, tea.ErrProgramPanic) {
		t.Fatalf("Run returned %v", err)
	}
	stop()
	noLiveFrames(t)
}

// AC5: the same for a panic in the pump, which reaches the program as a
// watchPanic through send.
func TestExitPathPumpPanic(t *testing.T) {
	quietStderr(t)
	swapWatch(t, fakeWatch(func(emit func(watch.Event) error) { _ = emit(watch.Event{}) }))
	root := copyFixture(t, "next-mixed")
	p, done, closeIn := headless(t, root)
	defer closeIn()
	stop := StartLive(func(m tea.Msg) {
		if _, ok := m.(watchBatch); ok {
			panic("pump boom")
		}
		p.Send(m)
	}, root)
	err := waitRun(t, done)
	if !errors.Is(err, tea.ErrProgramPanic) {
		t.Fatalf("Run returned %v", err)
	}
	stop()
	noLiveFrames(t)
}
