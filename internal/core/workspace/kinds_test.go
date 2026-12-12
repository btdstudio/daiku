package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/btdstudio/daiku/internal/core/errs"
)

func TestWorkspaceKinds(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".zumen"), 0o755); err != nil {
		t.Fatal(err)
	}
	if k, _ := errs.KindOf(CheckLegacy(root)); k != "LegacyWorkspace" {
		t.Errorf("kind = %q", k)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(ActivePath(dir, "daiku"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := ReadActive(dir, "daiku")
	if k, _ := errs.KindOf(err); k != "CannotRead" {
		t.Errorf("kind = %q (%v)", k, err)
	}
}
