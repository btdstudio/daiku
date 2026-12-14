//go:build unix

package cli

import (
	"errors"
	"os"
	"syscall"

	"github.com/btdstudio/daiku/internal/core/env"
)

// Exec replaces this process with c, so the program owns the terminal. It
// returns only on failure. Exec inherits the folder, so c.Dir must be empty.
func (realProcess) Exec(c env.Cmd) (int, error) {
	if c.Dir != "" {
		return 0, errors.New("exec: Dir is not supported")
	}
	argv := append([]string{c.Program}, c.Args...)
	return 0, syscall.Exec(c.Program, argv, append(os.Environ(), c.Env...))
}
