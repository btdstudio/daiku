package main

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestGatePass(t *testing.T) {
	var g gate
	t0 := time.Unix(1000, 0)
	if !g.pass(t0) {
		t.Error("first event should pass")
	}
	if g.pass(t0.Add(quiet - time.Millisecond)) {
		t.Error("event within quiet should not pass")
	}
	// The window runs from the last event, passed or not.
	if g.pass(t0.Add(2*quiet - 2*time.Millisecond)) {
		t.Error("event within quiet of the previous one should not pass")
	}
	if !g.pass(t0.Add(3 * quiet)) {
		t.Error("event after quiet should pass")
	}
}

func TestRunReportsEvents(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("timing is flaky on Windows")
	}
	root := t.TempDir()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	lines := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(outR)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	result := make(chan error, 1)
	go func() {
		err := run(root, inR, outW, time.Now)
		outW.Close()
		result <- err
	}()

	want := func(prefix string) {
		t.Helper()
		select {
		case l, ok := <-lines:
			if !ok || !strings.HasPrefix(l, prefix+" ") {
				t.Fatalf("got %q, want a %q line", l, prefix)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for a %q line", prefix)
		}
	}
	write := func(path string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	want("ready")
	write(filepath.Join(root, "a.txt"))
	want("event")

	time.Sleep(quiet + 200*time.Millisecond)
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	want("event")

	// A file in the new folder proves the folder was added to the watch.
	time.Sleep(quiet + 200*time.Millisecond)
	write(filepath.Join(sub, "b.txt"))
	want("event")

	inW.Close()
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return after stdin closed")
	}
}
