//go:build panictest

package ui

import (
	"os"

	tea "charm.land/bubbletea/v2"
)

// Test hooks, compiled only with -tags panictest. DAIKU_TUI_PANIC picks one:
// "update" panics in Update on the key "!", "cmd" panics in a command at start.
var panicMode = os.Getenv("DAIKU_TUI_PANIC")

func updateHook(msg tea.Msg) {
	if k, ok := msg.(tea.KeyPressMsg); ok && panicMode == "update" && k.String() == "!" {
		panic("panictest: update")
	}
}

func initHook() tea.Cmd {
	if panicMode != "cmd" {
		return nil
	}
	return func() tea.Msg { panic("panictest: cmd") }
}
