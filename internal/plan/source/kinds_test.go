package source

import (
	"testing"

	"github.com/btdstudio/daiku/internal/core/errs"
)

func TestSourceNotFoundKind(t *testing.T) {
	_, err := ReadSource(t.TempDir(), DEFAULT_SOURCE_DIR, 9)
	if k, ok := errs.KindOf(err); !ok || k != "SourceNotFound" {
		t.Errorf("kind = %q, %v", k, ok)
	}
}
