//go:build !panictest

package ui

import tea "charm.land/bubbletea/v2"

// The shipped build has no panic trigger: these hooks do nothing and read
// nothing.
func updateHook(tea.Msg) {}

func initHook() tea.Cmd { return nil }

func watchHook() {}
