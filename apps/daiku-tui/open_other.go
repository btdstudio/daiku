//go:build !windows

package main

import "github.com/btdstudio/daiku/apps/daiku-tui/internal/ui"

// openHook is nil: these systems open a file by starting a program.
var openHook func(ui.Argv) error
