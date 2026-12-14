package shown

import (
	"strings"

	"github.com/yuin/goldmark/util"

	"github.com/btdstudio/daiku/internal/text"
)

// refMaxName bounds a named reference's name (the longest HTML5 name is 31).
const refMaxName = 32

// escapeRefs rewrites character references whose decoded text ADR-0008 would
// escape, so the renderer never decodes them into a raw control. Other
// references stay for the renderer. One pass per line; l is not modified, and
// the result shares l when no line changes.
func escapeRefs(l []string) []string {
	out := l
	for i, line := range l {
		if n := rewriteRefs(line); n != line {
			if &out[0] == &l[0] {
				out = append([]string(nil), l...)
			}
			out[i] = n
		}
	}
	return out
}

func rewriteRefs(s string) string {
	var b strings.Builder
	last := 0
	for i := 0; i < len(s); i++ {
		if s[i] != '&' {
			continue
		}
		end, dec, ok := parseRef(s, i)
		if !ok {
			continue
		}
		if disp := text.Display(dec, text.Document); disp != dec {
			b.WriteString(s[last:i])
			b.WriteString(disp)
			last = end
			i = end - 1
		}
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

// parseRef reads a reference at s[i] == '&'. end is the index after the ';'
// and dec the decoded text. ok is false for a non-reference, an unknown name,
// a surrogate or a code point over U+10FFFF.
func parseRef(s string, i int) (end int, dec string, ok bool) {
	j := i + 1
	if j < len(s) && s[j] == '#' {
		j++
		base, maxDigits := 10, 7
		if j < len(s) && (s[j] == 'x' || s[j] == 'X') {
			base, maxDigits = 16, 6
			j++
		}
		start, v := j, 0
		for j < len(s) && j-start <= maxDigits {
			d := digit(s[j], base)
			if d < 0 {
				break
			}
			v = v*base + d
			j++
		}
		n := j - start
		if n < 1 || n > maxDigits || j >= len(s) || s[j] != ';' {
			return 0, "", false
		}
		if v > 0x10ffff || (v >= 0xd800 && v <= 0xdfff) {
			return 0, "", false
		}
		return j + 1, string(rune(v)), true
	}
	start := j
	for j < len(s) && j-start <= refMaxName && isAlnum(s[j]) {
		j++
	}
	if j == start || j-start > refMaxName || j >= len(s) || s[j] != ';' {
		return 0, "", false
	}
	e, found := util.LookUpHTML5EntityByName(s[start:j])
	if !found {
		return 0, "", false
	}
	return j + 1, string(e.Characters), true
}

func digit(c byte, base int) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case base == 16 && c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case base == 16 && c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
