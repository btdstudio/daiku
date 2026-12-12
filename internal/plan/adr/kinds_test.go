package adr

import (
	"testing"

	"github.com/btdstudio/daiku/internal/core/errs"
)

func TestAdrNotFoundKind(t *testing.T) {
	_, err := Show(t.TempDir(), DEFAULT_ADR_DIR, 9)
	if k, ok := errs.KindOf(err); !ok || k != "AdrNotFound" {
		t.Errorf("kind = %q, %v", k, ok)
	}
}
