//go:build windows

package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestJunctionIsLink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "f.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(root, "junc")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, outside).CombinedOutput(); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("mklink /J: %v: %s", err, out) // CI must run it (AC7)
		}
		t.Skipf("mklink /J: %v: %s", err, out)
	}
	if got := ThroughSymlink(root, "junc/f.md"); got != junction {
		t.Errorf("ThroughSymlink = %q, want %q", got, junction)
	}
	if err := CheckPath(root, filepath.Join(junction, "f.md")); err == nil || !strings.Contains(err.Error(), "is a symlink") {
		t.Errorf("CheckPath through a junction = %v", err)
	}
	if err := WriteFile(root, filepath.Join(junction, "new.md"), []byte("x"), 0o644); err == nil {
		t.Error("WriteFile through a junction succeeded")
	}
	if _, err := os.Stat(filepath.Join(outside, "new.md")); err == nil {
		t.Error("write went through the junction")
	}
}
