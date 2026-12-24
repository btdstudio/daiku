//go:build unix

package estimate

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

// TestPipeHelperProcess runs one command when re-run by refusalAtPipe, so that
// one that blocks on a pipe can be killed.
func TestPipeHelperProcess(t *testing.T) {
	root := os.Getenv("GO_PIPE_HELPER_ROOT")
	if root == "" {
		return
	}
	var err error
	switch os.Getenv("GO_PIPE_HELPER_COMMAND") {
	case "export":
		_, err = Export(root, 1, "")
	case "revise":
		_, err = Revise(root, 1, "", "scope grew", today, time.UTC)
	}
	wantRefusal(t, err, "EstimatePath", "not a regular file; replace it with an ordinary file")
	if err != nil && strings.Contains(err.Error(), "replace the link") {
		t.Errorf("error %q speaks of a link", err)
	}
}

// refusalAtPipe puts a named pipe at rel and checks command's refusal.
func refusalAtPipe(t *testing.T, root, rel, command string) {
	t.Helper()
	if err := syscall.Mkfifo(filepath.Join(root, filepath.FromSlash(rel)), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPipeHelperProcess$")
	// Under -race a process sleeps a second before it exits, half the limit.
	cmd.Env = append(os.Environ(), "GO_PIPE_HELPER_ROOT="+root, "GO_PIPE_HELPER_COMMAND="+command, "GORACE=atexit_sleep_ms=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%s: %v\n%s", command, err, out)
	}
}

func TestExportRefusesAPipeForThePage(t *testing.T) {
	refusalAtPipe(t, filled(t), pagePath, "export")
}

func TestReviseRefusesAPipeForTheDocument(t *testing.T) {
	root := filled(t)
	give(t, root)
	refusalAtPipe(t, root, "estimates/1-portal/v2.md", "revise")
}

// A link keeps the advice about links.
func TestExportRefusesALinkForThePage(t *testing.T) {
	root := filled(t)
	symlink(t, filepath.Join(t.TempDir(), "page.html"), filepath.Join(root, filepath.FromSlash(pagePath)))
	cannotExport(t, root, "", "EstimatePath", "is a symlink", "; replace the link with a real folder or file")
}
