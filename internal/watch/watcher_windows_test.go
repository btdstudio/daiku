package watch

import (
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Stopping closes the watched folders' handles. Windows opens a folder without
// sharing only if nothing else holds it. A rename or a removal shows nothing:
// both work with the watcher's handles open.
func TestStopClosesHandles(t *testing.T) {
	root := workspace(t, "{}")
	mkdir(t, root, "plan/specs/1-x/tickets")
	free := func() error {
		p, err := windows.UTF16PtrFromString(filepath.Join(root, "plan"))
		if err != nil {
			t.Fatal(err)
		}
		h, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY, 0, nil,
			windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
		if err != nil {
			return err
		}
		return windows.CloseHandle(h)
	}
	r := start(t, root)
	r.first()
	if err := free(); err != windows.ERROR_SHARING_VIOLATION {
		t.Fatalf("with the watcher running: %v, want a sharing violation", err)
	}
	if err := r.close(); err != nil {
		t.Fatal(err)
	}
	// A virus scanner may hold the folder for a moment.
	var err error
	for range 20 {
		if err = free(); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("after the stop: %v", err)
}
