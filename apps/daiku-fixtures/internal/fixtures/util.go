// Package fixtures is the golden fixture runner for daiku binaries.
//
// A case is a folder holding case.toml: its inputs, then an [expect] table with the
// expected exit code, output and workspace changes. The runner copies its starting
// files (a shared workspace, then before/) into a sealed temp workspace, runs the
// binary, normalises what it saw, and compares that with [expect] and the changed
// files in expect/, or writes them. Shared workspaces are built from recipes.
package fixtures

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Error is a failure to load or run a case: where, and what went wrong.
type Error struct {
	Path    string
	HasPath bool
	Message string
}

func errAt(path string, message any) error {
	return &Error{Path: path, HasPath: true, Message: fmt.Sprint(message)}
}

func errMsg(message any) error {
	return &Error{Message: fmt.Sprint(message)}
}

func (e *Error) Error() string {
	if e.HasPath {
		return e.Path + ": " + e.Message
	}
	return e.Message
}

// ioErr words an OS error as Rust's io::Error does, for the common cases.
func ioErr(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "No such file or directory (os error 2)"
	case errors.Is(err, fs.ErrPermission):
		return "Permission denied (os error 13)"
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Err.Error()
	}
	return err.Error()
}

// pjoin joins path parts with a separator, without cleaning, as Rust's Path::join.
func pjoin(base string, parts ...string) string {
	for _, p := range parts {
		switch {
		case base == "":
			base = p
		case os.IsPathSeparator(base[len(base)-1]):
			base += p
		default:
			base += string(os.PathSeparator) + p
		}
	}
	return base
}

// parent is Path::parent: the path without its last component ("" for a bare name).
func parent(p string) string {
	end := len(p)
	for end > 1 && os.IsPathSeparator(p[end-1]) {
		end--
	}
	i := strings.LastIndexFunc(p[:end], func(r rune) bool { return r < utf8.RuneSelf && os.IsPathSeparator(byte(r)) })
	switch {
	case i < 0:
		return ""
	case i == 0:
		return p[:1]
	}
	for i > 1 && os.IsPathSeparator(p[i-1]) {
		i--
	}
	return p[:i]
}

// baseName is Path::file_name for the paths the runner builds.
func baseName(p string) string {
	end := len(p)
	for end > 0 && os.IsPathSeparator(p[end-1]) {
		end--
	}
	p = p[:end]
	for i := len(p) - 1; i >= 0; i-- {
		if os.IsPathSeparator(p[i]) {
			return p[i+1:]
		}
	}
	return p
}

// rustDebug quotes s as Rust's {:?} does for a str.
func rustDebug(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case 0:
			b.WriteString(`\0`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		case '\n':
			b.WriteString(`\n`)
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		default:
			if r == ' ' || unicode.IsPrint(r) {
				b.WriteRune(r)
			} else {
				fmt.Fprintf(&b, `\u{%x}`, r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// rustLines is str::lines: split on \n, drop a trailing \r from each, no final empty line.
func rustLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

type chunk struct {
	valid   []byte
	invalid []byte
}

// utf8Chunks splits b like Rust's utf8_chunks: a valid run, then the (maximal
// prefix of an) ill-formed sequence that ends it.
func utf8Chunks(b []byte) []chunk {
	var out []chunk
	for len(b) > 0 {
		i, bad := 0, 0
		for i < len(b) {
			n := validLen(b[i:])
			if n > 0 {
				i += n
				continue
			}
			bad = illFormedLen(b[i:])
			break
		}
		out = append(out, chunk{valid: b[:i], invalid: b[i : i+bad]})
		b = b[i+bad:]
	}
	return out
}

// validLen is the length of the valid UTF-8 sequence at the start of b, or 0.
func validLen(b []byte) int {
	r, n := utf8.DecodeRune(b)
	if r == utf8.RuneError && n <= 1 {
		return 0
	}
	return n
}

// illFormedLen is how many bytes at the start of b one invalid chunk takes.
func illFormedLen(b []byte) int {
	first := b[0]
	cont := func(i int, lo, hi byte) bool { return i < len(b) && b[i] >= lo && b[i] <= hi }
	switch {
	case first >= 0xC2 && first <= 0xDF:
		return 1
	case first >= 0xE0 && first <= 0xEF:
		lo, hi := byte(0x80), byte(0xBF)
		switch first {
		case 0xE0:
			lo = 0xA0
		case 0xED:
			hi = 0x9F
		}
		if !cont(1, lo, hi) {
			return 1
		}
		return 2
	case first >= 0xF0 && first <= 0xF4:
		lo, hi := byte(0x80), byte(0xBF)
		switch first {
		case 0xF0:
			lo = 0x90
		case 0xF4:
			hi = 0x8F
		}
		if !cont(1, lo, hi) {
			return 1
		}
		if !cont(2, 0x80, 0xBF) {
			return 2
		}
		return 3
	}
	return 1
}

// lossy is String::from_utf8_lossy.
func lossy(b []byte) string {
	var sb strings.Builder
	for _, c := range utf8Chunks(b) {
		sb.Write(c.valid)
		if len(c.invalid) > 0 {
			sb.WriteString("\xef\xbf\xbd")
		}
	}
	return sb.String()
}

// asciiLower is the lowercase of ASCII letters only.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// decodeRune is utf8.DecodeRuneInString.
func decodeRune(s string) (rune, int) { return utf8.DecodeRuneInString(s) }

// Quote quotes s as Rust's {:?} does for a str.
func Quote(s string) string { return rustDebug(s) }

// IOError words an OS error as Rust's io::Error does, for the common cases.
func IOError(err error) string { return ioErr(err) }
