// Package text holds the rules for text shown to a person (ADR-0008) and for
// folding line breaks. It uses the standard library only.
package text

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Mode says how Display treats line breaks.
type Mode int

const (
	// Document keeps \n, \t and a \r that is followed by \n.
	Document Mode = iota
	// Field is a single-line field: line breaks are escaped too.
	Field
)

var lineBreakRE = regexp.MustCompile(`[\t\n\x0C\r ]*[\r\n]+[\t\n\x0C\r ]*`)

// OneLine turns each line break and the whitespace around it into one space,
// and trims the ends. Whitespace away from a break is kept.
func OneLine(s string) string {
	return strings.TrimSpace(lineBreakRE.ReplaceAllString(s, " "))
}

// Lossy returns s with one U+FFFD for each byte that does not start a valid
// rune. That is Go's decode rule, which Rust's ticket parse copies, so Go and
// Rust show the same text for a file that is not UTF-8.
func Lossy(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	return string([]rune(s))
}

// PathErrorText is err's text with Unix wording for the common kinds, so a
// missing file reads the same on every OS, as Rust's does. The path stays as
// given. Any other error keeps its own text.
func PathErrorText(err error) string { return pathErrorText(err, false) }

// ShownPathErrorText is PathErrorText with the path shown with forward
// slashes, as Rust's read_file, read_all and Io errors show it.
func ShownPathErrorText(err error) string { return pathErrorText(err, true) }

func pathErrorText(err error, slash bool) string {
	var pe *fs.PathError
	if !errors.As(err, &pe) {
		return err.Error()
	}
	path := pe.Path
	if slash {
		path = filepath.ToSlash(path)
	}
	var kind string
	switch {
	case errors.Is(pe.Err, fs.ErrNotExist):
		kind = "no such file or directory"
	case errors.Is(pe.Err, fs.ErrPermission):
		kind = "permission denied"
	case errors.Is(pe.Err, fs.ErrExist):
		kind = "file exists"
	default:
		kind = pe.Err.Error()
	}
	return pe.Op + " " + path + ": " + kind
}

// FoldReason returns reason unchanged when it has no line break, else OneLine of it.
func FoldReason(reason string) string {
	if strings.ContainsAny(reason, "\r\n") {
		return OneLine(reason)
	}
	return reason
}

// escaped reports the characters a terminal could act on, or that can hide
// text from a reader. Tab and ZWJ are not among them.
func escaped(r rune) bool {
	switch {
	case r <= 0x08, r >= 0x0A && r <= 0x1F, r >= 0x7F && r <= 0x9F:
		return true
	case r == 0x2028, r == 0x2029, r == 0x061C, r == 0x200E, r == 0x200F:
		return true
	case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069:
		return true
	case r == 0x200B, r == 0xFEFF, r >= 0xE0000 && r <= 0xE007F:
		return true
	}
	return false
}

// escape returns r's visible form.
func escape(r rune) string {
	switch r {
	case 7:
		return `\a`
	case 8:
		return `\b`
	case 0x0C:
		return `\f`
	case '\n':
		return `\n`
	case '\r':
		return `\r`
	case 0x0B:
		return `\v`
	}
	switch {
	case r < 0x20 || r == 0x7F:
		return fmt.Sprintf(`\x%02x`, r)
	case r < 0x10000:
		return fmt.Sprintf(`\u%04x`, r)
	}
	return fmt.Sprintf(`\U%08x`, r)
}

// Display shows control characters as visible escapes and each byte of invalid
// UTF-8 as \xNN. It returns s itself when nothing changes.
func Display(s string, m Mode) string {
	var b strings.Builder
	last := 0 // s[last:] is not yet written to b
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		var esc string
		switch {
		case r == utf8.RuneError && size == 1:
			esc = fmt.Sprintf(`\x%02x`, s[i])
		case r == '\n':
			if m != Document {
				esc = escape(r)
			}
		case r == '\r':
			if m != Document || i+1 >= len(s) || s[i+1] != '\n' {
				esc = escape(r)
			}
		case escaped(r):
			esc = escape(r)
		}
		if esc != "" {
			b.WriteString(s[last:i])
			b.WriteString(esc)
			last = i + size
		}
		i += size
	}
	if last == 0 && b.Len() == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}
