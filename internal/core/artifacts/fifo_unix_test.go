//go:build unix

package artifacts

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestReadTextCappedRefusesFIFO(t *testing.T) {
	root := ws(t)
	put(t, root, "docs/x.md", "x")
	if err := syscall.Mkfifo(filepath.Join(root, "docs", "pipe"), 0o644); err != nil {
		t.Skip("mkfifo:", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := ReadTextCapped(root, "docs/pipe", 1024)
		done <- err
	}()
	select {
	case err := <-done:
		if kindOf(err) != "CannotRead" || err.Error() != "daiku: cannot read docs/pipe: not a regular file" {
			t.Error(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("ReadTextCapped blocked on a FIFO")
	}
}
