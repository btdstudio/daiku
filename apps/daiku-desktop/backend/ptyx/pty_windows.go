//go:build windows

package ptyx

import (
	"errors"
	"fmt"
)

// Start reports that Windows has no backend yet.
func Start(s Spec) (Pty, error) {
	return nil, fmt.Errorf("ptyx: no ConPTY backend yet: %w", errors.ErrUnsupported)
}
