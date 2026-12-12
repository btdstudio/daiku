package errs

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"
)

func TestNewAndWrapKeepTheirKind(t *testing.T) {
	inner := errors.New("boom")
	for _, e := range []*Error{New("NotFound", "no such thing"), Wrap("Io", inner)} {
		wrapped := fmt.Errorf("x: %w", e)
		var got *Error
		if !errors.As(wrapped, &got) || got != e {
			t.Fatalf("errors.As did not find %v", e)
		}
		if got.Kind() != e.Kind() {
			t.Errorf("kind changed: %q", got.Kind())
		}
		k, ok := KindOf(wrapped)
		if !ok || k != e.Kind() {
			t.Errorf("KindOf = %q, %v", k, ok)
		}
	}
}

func TestWrapMessageAndUnwrap(t *testing.T) {
	inner := errors.New("boom")
	e := Wrap("Io", inner)
	if e.Error() != "boom" {
		t.Errorf("Error() = %q", e.Error())
	}
	if !errors.Is(e, inner) {
		t.Error("errors.Is does not reach the inner error")
	}
	if New("K", "m").Error() != "m" {
		t.Error("New message")
	}
}

func TestKindOfPlainError(t *testing.T) {
	if k, ok := KindOf(errors.New("plain")); k != "" || ok {
		t.Errorf("KindOf = %q, %v", k, ok)
	}
}

func TestWrapMsgKeepsKindMessageAndCause(t *testing.T) {
	inner := fs.ErrPermission
	e := WrapMsg("Io", "shown text", inner)
	if e.Kind() != "Io" || e.Error() != "shown text" {
		t.Errorf("kind %q, message %q", e.Kind(), e.Error())
	}
	if !errors.Is(e, inner) {
		t.Error("errors.Is does not reach the cause")
	}
	if k, ok := KindOf(fmt.Errorf("x: %w", e)); !ok || k != "Io" {
		t.Errorf("KindOf = %q, %v", k, ok)
	}
}
