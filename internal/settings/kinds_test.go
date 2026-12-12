package settings

import (
	"testing"

	"github.com/btdstudio/daiku/internal/core/errs"
)

func TestSettingsValidationKinds(t *testing.T) {
	_, err := MergeSettings(map[string]any{"overview": "x"})
	if k, _ := errs.KindOf(err); k != "InvalidOverview" {
		t.Errorf("kind = %q", k)
	}
	_, err = MergeSettings(map[string]any{"adrDir": "../out"})
	if k, _ := errs.KindOf(err); k != "DirOutsideWorkspace" {
		t.Errorf("kind = %q", k)
	}
	_, err = MergeSettings(map[string]any{"gates": "x"})
	if k, _ := errs.KindOf(err); k != "InvalidGates" {
		t.Errorf("kind = %q", k)
	}
}
