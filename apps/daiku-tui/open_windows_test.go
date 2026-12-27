package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/ui"
)

// The app registered for the file's type opens it: not a program beside it with
// the same name and .bat added, and not the file itself when it holds a program.
// The viewer also doesn't wait long for it.
func TestOpenFileNeverRunsAProgram(t *testing.T) {
	// A call that blocks comes back in time without an error. An early error, or
	// panic, is passed on.
	release := make(chan struct{})
	defer close(release)
	begin := time.Now()
	err := waitFor(50*time.Millisecond, func() error {
		select {
		case <-release:
		case <-time.After(10 * time.Second):
		}
		return errNoProgram
	})
	if d := time.Since(begin); err != nil || d > 5*time.Second {
		t.Errorf("blocked call: %v after %v", err, d)
	}
	if err := waitFor(time.Minute, func() error { return errNoProgram }); !errors.Is(err, errNoProgram) {
		t.Errorf("early error: got %v", err)
	}
	func() {
		defer func() {
			if p := recover(); p != "boom" {
				t.Errorf("panic: got %v", p)
			}
		}()
		_ = waitFor(time.Minute, func() error { panic("boom") })
	}()

	const class = "daikutuitest.file"
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	set := func(sub, val string) {
		path := `Software\Classes\` + sub
		k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil {
				t.Errorf("remove %s: %v", path, err)
			}
		})
		defer k.Close()
		if err := k.SetStringValue("", val); err != nil {
			t.Fatal(err)
		}
	}
	// Parents first: the cleanups run last to first.
	set(openTestExt, class)
	set(class, "")
	set(class+`\shell`, "")
	set(class+`\shell\open`, "")
	set(class+`\shell\open\command`, `"`+exe+`" -test.run=^TestHostHelperProcess$ "%1"`)
	t.Setenv("HOST_HELPER", "opened")

	// The long form of the folder, as the app may get it.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Each file writes <file>.ran if something runs instead of the app.
	beside, prog := filepath.Join(dir, "a b"+openTestExt), filepath.Join(dir, "prog"+openTestExt)
	self, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	for f, b := range map[string][]byte{
		beside:          []byte("x"),
		beside + ".bat": []byte("@echo ran> \"" + beside + ".ran\"\r\n"),
		prog:            self,
	} {
		if err := os.WriteFile(f, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	open := systemHost().Open
	for _, f := range []string{beside, prog} {
		if err := open(ui.Argv{f}); err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			if _, err := os.Stat(f + ".ran"); err == nil {
				t.Errorf("%s: a program ran, not the file's app", f)
				break
			}
			got, _ := os.ReadFile(f + ".opened")
			if string(got) == f {
				break
			}
			if time.Now().After(end) {
				t.Errorf("%s: its app didn't get it (got %q)", f, got)
				break
			}
		}
	}
}
