// Package jsonout holds the versioned --json envelope (ADR-0004) and its writer.
package jsonout

import (
	"bytes"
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
	// Bytes is the size of a TooLarge file; nil (omitted) for every other kind.
	Bytes *int64 `json:"bytes,omitempty"`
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
// Go escapes invalid UTF-8 as \ufffd and U+2028 and U+2029 as \u2028 and \u2029;
// Rust writes the characters themselves, so they are put back (see unescape).
func Write(w io.Writer, v any) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	_, err := w.Write(unescape(b.Bytes()))
	return err
}

// unescape turns the escapes \ufffd, \u2028 and \u2029 into their characters. It
// walks escapes pairwise, so a "\\ufffd" (a backslash then text) is left alone.
func unescape(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' || i+1 >= len(b) {
			out = append(out, b[i])
			continue
		}
		if b[i+1] == 'u' && i+6 <= len(b) {
			switch string(b[i+2 : i+6]) {
			case "fffd":
				out = append(out, "\uFFFD"...)
				i += 5
				continue
			case "2028":
				out = append(out, "\u2028"...)
				i += 5
				continue
			case "2029":
				out = append(out, "\u2029"...)
				i += 5
				continue
			}
		}
		out = append(out, b[i], b[i+1])
		i++
	}
	return out
}
