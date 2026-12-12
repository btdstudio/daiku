//go:build unix

package cli

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestReadJSONFIFO(t *testing.T) {
	root := workspace(t)
	if err := syscall.Mkfifo(filepath.Join(root, "pipe"), 0o644); err != nil {
		t.Skip("mkfifo:", err)
	}
	done := make(chan string, 1)
	go func() {
		_, e, _ := readJSON(t, root, "pipe")
		done <- e.Error.Kind
	}()
	select {
	case kind := <-done:
		if kind != "CannotRead" {
			t.Errorf("kind %s", kind)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("read blocked on a FIFO")
	}
}
