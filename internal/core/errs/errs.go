// Package errs holds the typed error core returns. Each area names its own kinds.
package errs

import "errors"

// Error is an error with a machine-readable kind.
type Error struct {
	kind string
	msg  string
	err  error
}

// New returns an Error of kind with message msg.
func New(kind, msg string) *Error { return &Error{kind: kind, msg: msg} }

// Wrap returns an Error of kind whose message is err's.
func Wrap(kind string, err error) *Error {
	return &Error{kind: kind, msg: err.Error(), err: err}
}

// WrapMsg returns an Error of kind with message msg that unwraps to err.
func WrapMsg(kind, msg string, err error) *Error {
	return &Error{kind: kind, msg: msg, err: err}
}

func (e *Error) Error() string { return e.msg }

// Kind returns the error's kind.
func (e *Error) Kind() string { return e.kind }

// Unwrap returns the wrapped error, if any.
func (e *Error) Unwrap() error { return e.err }

// KindOf returns the kind of the first Error in err's chain.
func KindOf(err error) (string, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e.kind, true
	}
	return "", false
}
