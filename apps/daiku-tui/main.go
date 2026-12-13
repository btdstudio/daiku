// Command daiku-tui is a read-only terminal viewer for a daiku workspace.
package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/ui"
	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/workspace"
)

// readOnly refuses every process: the viewer never runs one.
type readOnly struct{}

func (readOnly) Output(env.Cmd) (env.Output, error) {
	return env.Output{}, errors.New("daiku-tui is read-only")
}

func (readOnly) RunAttached(env.Cmd) (int, error) {
	return 0, errors.New("daiku-tui is read-only")
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, "daiku-tui: takes no arguments")
		return 1
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "daiku-tui: %v\n", err)
		return 1
	}
	if !workspace.Is(cwd, "daiku") {
		fmt.Fprintf(os.Stderr, "daiku-tui: %s is not a daiku workspace\n", cwd)
		return 1
	}
	home, _ := os.UserHomeDir()
	e := env.Env{Now: time.Now, Process: readOnly{}, Dirs: env.Dirs{Home: home}}
	if _, err := tea.NewProgram(ui.New(cwd, e)).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "daiku-tui: %v\n", err)
		return 1
	}
	return 0
}
