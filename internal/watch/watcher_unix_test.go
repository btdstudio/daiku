//go:build unix

package watch

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Stopping closes what the watcher opened: inotify's descriptor on Linux, one
// for each watched path on a Mac. A rename or a removal shows nothing: both
// work with the watcher open. Go opens a few descriptors of its own on the way
// and keeps them, so one more proves nothing: a leak adds one in every round.
func TestStopClosesDescriptors(t *testing.T) {
	open := func() int {
		t.Helper()
		d, err := os.ReadDir("/dev/fd")
		if err != nil {
			t.Skip(err)
		}
		return len(d)
	}
	root := workspace(t, "{}")
	mkdir(t, root, "plan/specs/1-x/tickets")
	const rounds = 10
	before := open()
	for range rounds {
		r := start(t, root)
		r.first()
		if err := r.close(); err != nil {
			t.Fatal(err)
		}
	}
	if after := open(); after >= before+rounds {
		t.Errorf("%d open after %d stops, %d before", after, rounds, before)
	}
}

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
