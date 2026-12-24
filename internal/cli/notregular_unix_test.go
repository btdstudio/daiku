//go:build unix

package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestDaikuHelperProcess is the daiku command when re-run by daiku, so that one
// that blocks on a pipe can be killed.
func TestDaikuHelperProcess(t *testing.T) {
	if os.Getenv("GO_DAIKU_HELPER") != "1" {
		return
	}
	for i, a := range os.Args {
		if a == "--" {
			os.Exit(Run(os.Args[i+1:]))
		}
	}
	os.Exit(99)
}

// daiku runs `daiku <args>` in root as a child process with a time limit.
func daiku(t *testing.T, root string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=^TestDaikuHelperProcess$", "--"}, args...)...)
	cmd.Dir = root
	home := t.TempDir()
	// Under -race a process sleeps a second before it exits, half the limit.
	cmd.Env = append(os.Environ(), "GO_DAIKU_HELPER=1", "HOME="+home, "XDG_CONFIG_HOME="+home, "GORACE=atexit_sleep_ms=0")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("daiku %s didn't return in 2 seconds", strings.Join(args, " "))
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errOut.String()
}

// replace puts a named pipe at rel under root, or with target a link to it.
func replace(t *testing.T, root, rel, target string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var err error
	if target == "" {
		err = syscall.Mkfifo(path, 0o644)
	} else {
		err = os.Symlink(target, path)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// A special file is refused before it's written, and a refused LOG.md leaves
// STATE.json as it was. A link keeps the link refusal.
func TestRefusesToWriteSpecialFiles(t *testing.T) {
	const notRegular = "not a regular file; replace it with an ordinary file"
	for _, c := range []struct {
		file string
		args []string
	}{
		{"LOG.md", []string{"gate", "intake", "approved", "--force"}},
		{".daiku/active", []string{"switch", "1-auth-flow"}},
	} {
		for target, want := range map[string]string{
			"":         "daiku: won't write " + c.file + ": " + notRegular,
			os.DevNull: "daiku: won't write " + c.file + ": " + c.file + " is a symlink",
		} {
			t.Run(c.file+" "+target, func(t *testing.T) {
				root := workspace(t)
				before, err := os.ReadFile(filepath.Join(root, "STATE.json"))
				if err != nil {
					t.Fatal(err)
				}
				replace(t, root, c.file, target)
				code, _, stderr := daiku(t, root, c.args...)
				if code != 1 || !strings.Contains(stderr, want) {
					t.Errorf("code %d, stderr %q, want %q", code, stderr, want)
				}
				after, err := os.ReadFile(filepath.Join(root, "STATE.json"))
				if err != nil || !bytes.Equal(before, after) {
					t.Errorf("STATE.json changed: %v\n%s", err, after)
				}
			})
		}
	}
}
