// Package testws holds test helpers: the real daiku binary, throwaway
// workspaces and shell stubs. Importing it also imports cleanenv, which hides the
// developer's daiku and git settings.
package testws

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	_ "github.com/btdstudio/daiku/internal/core/env/cleanenv"
)

var (
	bin    string
	tmpDir string
)

// Setup resolves the binary once: DAIKU_BIN when set and non-empty (absolute,
// a regular file), else it builds ./apps/daiku into a temp dir.
func Setup() error {
	if p := os.Getenv("DAIKU_BIN"); p != "" {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("DAIKU_BIN must be an absolute path, got %q", p)
		}
		fi, err := os.Stat(p)
		if err != nil {
			return fmt.Errorf("DAIKU_BIN %q: %w", p, err)
		}
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("DAIKU_BIN %q is not a regular file", p)
		}
		bin = p
		return nil
	}
	d, err := os.MkdirTemp("", "daiku-desktop-bin-")
	if err != nil {
		return err
	}
	tmpDir = d
	out := filepath.Join(d, "daiku")
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, "github.com/btdstudio/daiku/apps/daiku")
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go build ./apps/daiku: %w\n%s", err, b)
	}
	bin = out
	return nil
}

// Cleanup removes the temp dir Setup built into.
func Cleanup() {
	if tmpDir != "" {
		_ = os.RemoveAll(tmpDir)
		tmpDir = ""
	}
}

// Daiku returns the binary's path. It panics if Setup was not called.
func Daiku() string {
	if bin == "" {
		panic("testws: Setup was not called")
	}
	return bin
}

// Workspace is a temp folder holding a workspace made by the real binary.
type Workspace struct {
	t   *testing.T
	dir string
}

// New runs `daiku init --no-git` in a fresh temp folder.
func New(t *testing.T) *Workspace {
	t.Helper()
	ws := &Workspace{t: t, dir: t.TempDir()}
	ws.Run("init", "--no-git")
	return ws
}

// Path is the workspace folder.
func (w *Workspace) Path() string { return w.dir }

// Root is the workspace folder as a string, as the app takes a root.
func (w *Workspace) Root() string { return w.dir }

// Run runs `daiku <args>` in the workspace and fails the test with both
// streams on a non-zero exit. It returns stdout.
func (w *Workspace) Run(args ...string) string {
	w.t.Helper()
	cmd := exec.Command(Daiku(), args...)
	cmd.Dir = w.dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		w.t.Fatalf("daiku %v failed (%v):\nstdout: %s\nstderr: %s", args, err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

// JSON runs `daiku <args> --json` and decodes the answer.
func (w *Workspace) JSON(args ...string) map[string]any {
	w.t.Helper()
	out := w.Run(append(append([]string{}, args...), "--json")...)
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		w.t.Fatalf("daiku %v --json: %v\n%s", args, err, out)
	}
	return v
}

// ChangeNew makes a plan change and returns its name (for example 1-auth).
func (w *Workspace) ChangeNew(title string) string {
	w.t.Helper()
	w.Run("change", "new", title, "--body", "goal")
	v := w.JSON("status")
	data, _ := v["data"].(map[string]any)
	active, _ := data["active"].(map[string]any)
	change, _ := active["change"].(map[string]any)
	name, ok := change["name"].(string)
	if !ok {
		w.t.Fatalf("no active change in %v", v)
	}
	return name
}

// Gate runs `daiku gate <phase> <status>`.
func (w *Workspace) Gate(phase, status string) {
	w.t.Helper()
	w.Run("gate", phase, status)
}

// RepoAdd registers a repo with a placeholder remote.
func (w *Workspace) RepoAdd(name string) {
	w.t.Helper()
	w.Run("repo", "add", name, "https://example.com/x.git")
}

// TicketNew makes an inbox task. Call RepoAdd first.
func (w *Workspace) TicketNew(title, repo string) {
	w.t.Helper()
	w.Run("tickets", "new", "task", title, "--repo", repo, "--inbox")
}

// Put writes rel under the workspace, making folders.
func (w *Workspace) Put(rel string, b []byte) {
	w.t.Helper()
	p := filepath.Join(w.dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		w.t.Fatal(err)
	}
}
