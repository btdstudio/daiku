package fixtures

import (
	"fmt"
	"strings"
)

// The stored form of output that isn't valid UTF-8 (stdout_bytes, stderr_bytes): the
// text as it is, with \ written \\ and each byte that isn't part of valid UTF-8
// written \xNN. Valid UTF-8 output is stored as plain stdout/stderr instead.

// Escape returns bytes in the escaped form.
func Escape(b []byte) string {
	var out strings.Builder
	for _, c := range utf8Chunks(b) {
		out.WriteString(strings.ReplaceAll(string(c.valid), `\`, `\\`))
		for _, x := range c.invalid {
			fmt.Fprintf(&out, `\x%02x`, x)
		}
	}
	return out.String()
}

// Unescape returns the bytes an escaped string stands for; the error names the first
// bad escape.
func Unescape(text string) ([]byte, error) {
	out := make([]byte, 0, len(text))
	rest := text
	for {
		i := strings.IndexByte(rest, '\\')
		if i < 0 {
			break
		}
		out = append(out, rest[:i]...)
		after := rest[i+1:]
		switch {
		case strings.HasPrefix(after, `\`):
			out = append(out, '\\')
			rest = after[1:]
		case len(after) >= 3 && after[0] == 'x' && isHex(after[1]) && isHex(after[2]):
			out = append(out, hexVal(after[1])<<4|hexVal(after[2]))
			rest = after[3:]
		default:
			shown := []rune(rest[i:])
			if len(shown) > 4 {
				shown = shown[:4]
			}
			return nil, fmt.Errorf(`bad escape %s: use \\ or \xNN`, rustDebug(string(shown)))
		}
	}
	out = append(out, rest...)
	return out, nil
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func hexVal(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}
