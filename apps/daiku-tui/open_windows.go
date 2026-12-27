package main

import (
	"runtime"
	"time"

	"golang.org/x/sys/windows"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/ui"
)

// openWait is how long openHook waits for the Shell. e and s do nothing
// meanwhile.
const openWait = 2 * time.Second

// openHook is Host.Open: it takes the file's path alone.
var openHook = func(a ui.Argv) error {
	if len(a) != 1 {
		return errNoProgram
	}
	return waitFor(openWait, func() error { return openFile(a[0]) })
}

// waitFor runs call in a goroutine and gives its error if it ends within limit,
// else nil while it goes on. A panic in time is raised again in the caller, whose
// rethrow restores the terminal; raised in the goroutine, it would not. A later
// one is dropped.
func waitFor(limit time.Duration, call func() error) error {
	type result struct {
		err      error
		panicked any
	}
	done := make(chan result, 1) // buffered: the goroutine ends unread
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- result{panicked: p}
			}
		}()
		done <- result{err: call()}
	}()
	select {
	case r := <-done:
		if r.panicked != nil {
			panic(r.panicked)
		}
		return r.err
	case <-time.After(limit):
		return nil
	}
}

// openFile opens file in its default app. The Shell picks the app by the file's
// extension. cmd's start is not used: it can run a file that holds a program,
// whatever its name. Both may add .bat to a name with no extension, which
// winTextExts refuses.
func openFile(file string) error {
	p, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	// ShellExecute wants COM on its thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	return windows.ShellExecute(0, nil, p, nil, nil, windows.SW_SHOWNORMAL)
}
