//go:build panictest

package ui

import (
	"strings"
	"testing"
)

// TestUpdatePanicIsEscaped runs the tagged Update trigger and checks the
// value that reaches Bubble Tea holds no raw ESC.
func TestUpdatePanicIsEscaped(t *testing.T) {
	old := panicMode
	panicMode = "update"
	defer func() { panicMode = old }()
	m := New("unused", testEnv())
	r := recovered(func() { press(m, "!") })
	err, ok := r.(error)
	if !ok || strings.ContainsRune(err.Error(), 0x1b) || !strings.Contains(err.Error(), `\x1b[31m`) {
		t.Errorf("Update panic value: %#v", r)
	}
}
