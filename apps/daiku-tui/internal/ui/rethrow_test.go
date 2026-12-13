package ui

import (
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

func recovered(f func()) (r any) {
	defer func() { r = recover() }()
	f()
	return nil
}

// TestRethrowEscapes: a panic that passes through rethrow comes out as an
// escaped error, and is recorded for LastPanic.
func TestRethrowEscapes(t *testing.T) {
	r := recovered(func() {
		defer rethrow()
		panic("boom \x1b[31m")
	})
	err, ok := r.(error)
	if !ok {
		t.Fatalf("re-panic value is %T, want error", r)
	}
	if want := shown.Panic("boom \x1b[31m").Error(); err.Error() != want || want != `boom \x1b[31m` {
		t.Errorf("got %q", err.Error())
	}
	if LastPanic() == nil || LastPanic().Error() != err.Error() {
		t.Errorf("LastPanic = %v", LastPanic())
	}
	if recovered(func() { defer rethrow() }) != nil {
		t.Error("rethrow panicked without a panic")
	}
}
