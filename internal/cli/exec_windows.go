//go:build windows

package cli

import "github.com/btdstudio/daiku/internal/core/env"

// Exec runs c attached, waits, and returns its exit code. Windows can't
// replace a process, so an abnormal end gives 1.
func (realProcess) Exec(c env.Cmd) (int, error) {
	code, err := realProcess{}.RunAttached(c)
	return attachedCode(code), err
}
