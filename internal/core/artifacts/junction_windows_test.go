//go:build windows

package artifacts

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestReadTextCappedRefusesJunction(t *testing.T) {
	root := ws(t)
	outside := t.TempDir()
	put(t, outside, "f.md", "secret")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "junc"), outside).CombinedOutput(); err != nil {
		t.Skipf("mklink /J: %v: %s", err, out)
	}
	_, err := ReadTextCapped(root, "junc/f.md", 1024)
	if kindOf(err) != "ReadThroughSymlink" {
		t.Error(err)
	}
}
