//go:build !windows

package ui

import (
	"path/filepath"
	"syscall"
	"testing"
)

// D12: a file that is not regular (a FIFO) gets a note and starts nothing.
func TestHandoffNotRegular(t *testing.T) {
	f := &fakeHost{}
	m, root := handModel(t, f, "n.sock", "vi", "", "linux", readyFile)
	if err := syscall.Mkfifo(filepath.Join(root, "fifo"), 0o644); err != nil {
		t.Skip(err)
	}
	m.tabs[m.tab].targets[readyFile] = target{path: "fifo"}
	pressE(m)
	if got := noteIs(m); got != "fifo is not a regular file" {
		t.Errorf("note %q", got)
	}
	if len(f.runs)+len(f.starts)+len(f.fgs) != 0 {
		t.Errorf("a process started")
	}
}
