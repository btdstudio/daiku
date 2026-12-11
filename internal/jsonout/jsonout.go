// Package jsonout holds the versioned --json envelope (ADR-0004) and its writer.
package jsonout

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/btdstudio/daiku/internal/core/errs"
)

// Schema is the envelope schema version.
const Schema = 1

// Usage is the kind of an argument error that never reached core.
const Usage = "Usage"

// Success is a successful read.
type Success[T any] struct {
	Schema   int      `json:"schema"`
	Data     T        `json:"data"`
	Warnings []string `json:"warnings"`
}

// ErrorBody is the typed error in a Failure.
type ErrorBody struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// Failure is a failed read.
type Failure struct {
	Schema int       `json:"schema"`
	Error  ErrorBody `json:"error"`
}

// Ok wraps data and warnings. Nil warnings become an empty list.
func Ok[T any](data T, warnings []string) Success[T] {
	if warnings == nil {
		warnings = []string{}
	}
	return Success[T]{Schema: Schema, Data: data, Warnings: warnings}
}

// Fail wraps err. The kind comes from errs.KindOf, else "Internal".
func Fail(err error) Failure {
	kind, ok := errs.KindOf(err)
	if !ok {
		kind = "Internal"
	}
	return Failure{Schema: Schema, Error: ErrorBody{Kind: kind, Message: err.Error()}}
}

// UsageFailure wraps an argument error message, trailing newlines trimmed.
func UsageFailure(message string) Failure {
	return Failure{Schema: Schema, Error: ErrorBody{Kind: Usage, Message: strings.TrimRight(message, "\n")}}
}

// Write writes v as two-space indented JSON plus a newline, without HTML escaping.
func Write(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
