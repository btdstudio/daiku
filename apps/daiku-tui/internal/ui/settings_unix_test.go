//go:build unix

package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/env"
)

// TestSettingsHelperProcess loads the settings when re-run by
// TestSettingsRefusesAPipe, so that a read that blocks can be killed.
func TestSettingsHelperProcess(t *testing.T) {
	root := os.Getenv("GO_SETTINGS_HELPER")
	if root == "" {
		return
	}
	m := openWithDirs(t, root, env.Dirs{Config: t.TempDir()}, 120, 40)
	if got := plainNote(m); !strings.Contains(got, "not a regular file") {
		t.Errorf("note %q", got)
	}
}

func TestSettingsRefusesAPipe(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	if err := syscall.Mkfifo(filepath.Join(root, ".daiku", "tui.json"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSettingsHelperProcess$")
	cmd.Env = append(os.Environ(), "GO_SETTINGS_HELPER="+root)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("loading settings: %v\n%s", err, out)
	}
}
