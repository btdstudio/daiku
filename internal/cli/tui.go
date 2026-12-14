package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/btdstudio/daiku/internal/core/env"
)

// viewer is the terminal viewer's program name.
const viewer = "daiku-tui"

// findViewer returns the absolute path of daiku-tui: the one beside self (after
// symlinks), else the first on PATH. An empty self skips the first step.
func findViewer(self string) (string, bool) {
	if self != "" {
		if resolved, err := filepath.EvalSymlinks(self); err == nil {
			if p, err := exec.LookPath(filepath.Join(filepath.Dir(resolved), viewer)); err == nil {
				return absPath(p), true
			}
		}
	}
	if p, err := exec.LookPath(viewer); err == nil {
		return absPath(p), true
	}
	return "", false
}

// absPath makes p absolute, since an exec needs a path it can use from any folder.
func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// runTUI starts the viewer with args as given and returns its exit code.
func runTUI(args []string) int {
	self, _ := os.Executable()
	path, ok := findViewer(self)
	if !ok {
		fmt.Fprintln(Stderr, "daiku-tui not found; reinstall daiku")
		return 1
	}
	Flush() // an exec skips the deferred Flush
	code, err := Env.Process.Exec(env.Cmd{Program: path, Args: args})
	if err != nil {
		fmt.Fprintf(Stderr, "daiku tui: %s: %v\n", path, err)
		return 1
	}
	return code
}
