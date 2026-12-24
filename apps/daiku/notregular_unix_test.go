//go:build unix

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestUpdateHelperProcess is `daiku update` when re-run by update, so that one
// that blocks on a pipe can be killed.
func TestUpdateHelperProcess(t *testing.T) {
	if os.Getenv("GO_UPDATE_HELPER") == "1" {
		os.Exit(run([]string{"update"}))
	}
}

// hangLimit is how long a test waits before it calls something a hang.
const hangLimit = 20 * time.Second

// update runs `daiku update` in dir as a child process with a time limit.
func update(t *testing.T, dir string) (code int, output string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), hangLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestUpdateHelperProcess$")
	cmd.Dir = dir
	home := t.TempDir()
	// Under -race a process would sleep a second before it exits.
	cmd.Env = append(os.Environ(), "GO_UPDATE_HELPER=1", "HOME="+home, "XDG_CONFIG_HOME="+home, "GORACE=atexit_sleep_ms=0")
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("daiku update didn't return in %v", hangLimit)
	}
	if cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), string(out)
}

func scaffolded(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	if code := run([]string{"init", dir, "--no-git"}); code != 0 {
		t.Fatalf("init = %d", code)
	}
	return dir
}

// update refuses a pipe or a device in place of a file it reads. The device is
// /dev/null, which would read as an empty file if it were opened; a link to it
// where update writes is refused for being a link, as before.
func TestUpdateRefusesSpecialFiles(t *testing.T) {
	for _, file := range []string{".daiku/manifest.json", "AGENTS.md", "sync.md", ".gitignore"} {
		for _, target := range []string{"", os.DevNull} {
			t.Run(file+" "+target, func(t *testing.T) {
				dir := scaffolded(t)
				path := filepath.Join(dir, filepath.FromSlash(file))
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				var err error
				want := "not a regular file; replace it with an ordinary file"
				switch {
				case target == "":
					err = syscall.Mkfifo(path, 0o644)
				default:
					err = os.Symlink(target, path)
					if file != ".daiku/manifest.json" {
						want = file + " is a symlink"
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				if code, out := update(t, dir); code != 1 || !strings.Contains(out, want) || !strings.Contains(out, file) {
					t.Errorf("code %d, output %q, want %q", code, out, want)
				}
			})
		}
	}
}

// A link to a regular file that update leaves unwritten works as the file does.
func TestUpdateFollowsALinkToARegularFile(t *testing.T) {
	dir := scaffolded(t)
	code, out := update(t, dir)
	moved := filepath.Join(dir, "moved")
	if err := os.Rename(filepath.Join(dir, "sync.md"), moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, filepath.Join(dir, "sync.md")); err != nil {
		t.Fatal(err)
	}
	if gotCode, got := update(t, dir); gotCode != code || got != out {
		t.Errorf("through a link: %d, %q\nas a file: %d, %q", gotCode, got, code, out)
	}
}
