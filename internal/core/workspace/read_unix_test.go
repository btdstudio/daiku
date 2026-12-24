//go:build unix

package workspace

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestReadHelperProcess reads one file when re-run by TestRefusesSpecialFiles,
// so that a read that blocks can be killed.
func TestReadHelperProcess(t *testing.T) {
	path := os.Getenv("GO_READ_HELPER")
	if path == "" {
		return
	}
	data, err := ReadFile(path)
	var pe *fs.PathError
	if !errors.Is(err, ErrNotRegular) || !errors.As(err, &pe) || pe.Path != path || len(data) != 0 {
		t.Fatalf("ReadFile(%s) = %d bytes, %v", path, len(data), err)
	}
}

func TestRefusesSpecialFiles(t *testing.T) {
	// Relative names keep the socket's path inside the system's short limit.
	t.Chdir(t.TempDir())
	if err := syscall.Mkfifo("pipe", 0o644); err != nil {
		t.Fatal(err)
	}
	socket, err := net.Listen("unix", "socket")
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	paths := []string{"pipe", "socket", os.DevNull}
	for _, target := range paths {
		link := "link-to-" + filepath.Base(target)
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, link)
	}
	for _, path := range paths {
		if err := CheckRegular(path); !errors.Is(err, ErrNotRegular) {
			t.Errorf("CheckRegular(%s) = %v", path, err)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestReadHelperProcess$")
		// Under -race a process sleeps a second before it exits, half the limit.
		cmd.Env = append(os.Environ(), "GO_READ_HELPER="+path, "GORACE=atexit_sleep_ms=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("ReadFile(%s): %v\n%s", path, err, out)
		}
		cancel()
	}
}
