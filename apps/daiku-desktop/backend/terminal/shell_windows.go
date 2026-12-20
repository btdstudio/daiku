//go:build windows

package terminal

import (
	"errors"
	"fmt"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/ptyx"
)

// LoginShell is not supported on Windows yet.
func LoginShell(root string, cols, rows uint16) (ptyx.Spec, error) {
	return ptyx.Spec{}, fmt.Errorf("terminal: login shell: %w", errors.ErrUnsupported)
}
