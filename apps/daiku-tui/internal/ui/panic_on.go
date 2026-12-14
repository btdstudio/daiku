//go:build panictest

package ui

import (
	"os"

	tea "charm.land/bubbletea/v2"
)

// Test hooks, compiled only with -tags panictest. DAIKU_TUI_PANIC picks one:
// "update" panics in Update on the key "!", "cmd" panics in a command at
// start, "watch" panics in the watcher goroutine on its first event.
var panicMode = os.Getenv("DAIKU_TUI_PANIC")

func updateHook(msg tea.Msg) {
	if k, ok := msg.(tea.KeyPressMsg); ok && panicMode == "update" && k.String() == "!" {
		panic("panictest: update boom \x1b[31m")
	}
}

func initHook() tea.Cmd {
	if panicMode != "cmd" {
		return nil
	}
	return func() tea.Msg {
		defer rethrow()
		panic("panictest: cmd boom \x1b[31m")
	}
}

func watchHook() {
	if panicMode == "watch" {
		panic("panictest: watch boom \x1b[31m")
	}
}
