//go:build unix

package terminal

import (
	"os"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/ptyx"
)

// LoginShell builds the login shell spec for root from the process
// environment, /etc/shells and the file system.
func LoginShell(root string, cols, rows uint16) (ptyx.Spec, error) {
	etc, _ := os.ReadFile("/etc/shells") // missing file = empty text
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	return ShellSpec(root, cols, rows, os.Environ(), string(etc), exists), nil
}
