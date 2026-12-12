//go:build windows

package artifacts

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestReadTextCappedRefusesJunction(t *testing.T) {
	root := ws(t)
	outside := t.TempDir()
	put(t, outside, "f.md", "secret")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "junc"), outside).CombinedOutput(); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("mklink /J: %v: %s", err, out) // CI must run it (AC7)
		}
		t.Skipf("mklink /J: %v: %s", err, out)
	}
	_, err := ReadTextCapped(root, "junc/f.md", 1024)
	if kindOf(err) != "ReadThroughSymlink" {
		t.Error(err)
	}
}
