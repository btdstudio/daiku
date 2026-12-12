//go:build unix

package watch

import (
	"path/filepath"
	"syscall"
	"testing"
)

// A FIFO in a watched folder must not hang the start (fsnotify skips it).
func TestFIFOInAWatchedFolderDoesNotHang(t *testing.T) {
	root := workspace(t, "{}")
	mkdir(t, root, "plan/specs")
	if err := syscall.Mkfifo(filepath.Join(root, "plan", "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := start(t, root)
	r.first()
	put(t, root, "plan/specs/1-x/tickets/S-1.md", "x")
	r.until("the ticket", func(e Event) bool { return has(e, ticketLine) })
}
