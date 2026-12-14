package shown

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// sgrAttrs lists the kept attribute codes, in the order a re-open emits them.
var sgrAttrs = [...]int{1, 2, 3, 4, 21, 7, 9}

// sgrState is the active kept SGR: attribute bits and a foreground code
// (30-37, 90-97), 0 for none.
type sgrState struct {
	attrs uint16
	fg    int
}

func attrBit(code int) uint16 {
	for i, c := range sgrAttrs {
		if c == code {
			return 1 << i
		}
	}
	return 0
}

func (s *sgrState) apply(p int) {
	switch {
	case p == 0:
		*s = sgrState{}
	case p == 22:
		s.attrs &^= attrBit(1) | attrBit(2)
	case p == 23:
		s.attrs &^= attrBit(3)
	case p == 24:
		s.attrs &^= attrBit(4) | attrBit(21)
	case p == 27:
		s.attrs &^= attrBit(7)
	case p == 29:
		s.attrs &^= attrBit(9)
	case p == 39:
		s.fg = 0
	case p >= 30 && p <= 37, p >= 90 && p <= 97:
		s.fg = p
	default:
		s.attrs |= attrBit(p)
	}
}

// open is the sequence that restores s, or "" when nothing is on.
func (s sgrState) open() string {
	var ps []string
	for i, c := range sgrAttrs {
		if s.attrs&(1<<i) != 0 {
			ps = append(ps, strconv.Itoa(c))
		}
	}
	if s.fg != 0 {
		ps = append(ps, strconv.Itoa(s.fg))
	}
	if len(ps) == 0 {
		return ""
	}
	return "\x1b[" + strings.Join(ps, ";") + "m"
}

// sgrParams parses the params of a CSI ... m body. ok is false when any param
// is outside the kept set.
func sgrParams(body string) (ps []int, ok bool) {
	for _, f := range strings.Split(body, ";") {
		if f == "" {
			ps = append(ps, 0)
			continue
		}
		if len(f) > 3 {
			return nil, false
		}
		n, err := strconv.Atoi(f)
		if err != nil {
			return nil, false
		}
		switch {
		case n == 0, n == 1, n == 2, n == 3, n == 4, n == 7, n == 9, n == 21,
			n == 22, n == 23, n == 24, n == 27, n == 29, n == 39,
			n >= 30 && n <= 37, n >= 90 && n <= 97:
			ps = append(ps, n)
		default:
			return nil, false
		}
	}
	return ps, true
}

// dropRune reports runes the filter never keeps besides C0, DEL and C1:
// bidi controls, line or paragraph separators, zero-width and tag runes. Escaped input has none.
func dropRune(r rune) bool {
	switch {
	case r >= 0x80 && r <= 0x9f:
		return true
	case r == 0x061c, r == 0x200e, r == 0x200f, r == 0x2028, r == 0x2029:
		return true
	case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
		return true
	case r == 0x200b, r == 0xfeff, r >= 0xe0000 && r <= 0xe007f:
		return true
	}
	return false
}

type seg struct {
	s   string
	esc bool
}

// filterSGR keeps printable text, newlines and a small set of SGR sequences
// from b, and drops every other escape, control or invalid byte. Each line
// closes its open styles and the next re-opens them, drops trailing spaces,
// and is cut to w cells (w < 1 counts as 1).
func filterSGR(b []byte, w int) []Shown {
	if w < 1 {
		w = 1
	}
	var (
		out     []Shown
		segs    []seg
		text    strings.Builder
		visible bool
		st      sgrState // state now
		lineSt  sgrState // state at the start of the line
	)
	flush := func() {
		if text.Len() > 0 {
			segs = append(segs, seg{s: text.String()})
			text.Reset()
		}
	}
	endLine := func() {
		flush()
		out = append(out, finishLine(segs, visible, lineSt, st, w))
		segs, visible, lineSt = nil, false, st
	}
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c == '\n':
			endLine()
			i++
		case c == 0x1b:
			i = escape(b, i, &st, func(s string) {
				flush()
				segs = append(segs, seg{s: s, esc: true})
			})
		case c < 0x20 || c == 0x7f:
			i++
		case c < 0x80:
			text.WriteByte(c)
			visible = visible || c != ' '
			i++
		default:
			r, n := utf8.DecodeRune(b[i:])
			if !(r == utf8.RuneError && n == 1) && !dropRune(r) {
				text.Write(b[i : i+n])
				visible = true
			}
			i += n
		}
	}
	flush()
	if visible {
		out = append(out, finishLine(segs, visible, lineSt, st, w))
	}
	return out
}

// escape handles the ESC at b[i] and returns the index after what it
// consumed. A kept SGR sequence is passed to keep and applied to st.
func escape(b []byte, i int, st *sgrState, keep func(string)) int {
	if i+1 >= len(b) {
		return i + 1
	}
	switch x := b[i+1]; {
	case x == '[':
		j := i + 2
		for j < len(b) && b[j] >= 0x20 && b[j] <= 0x3f {
			j++
		}
		if j >= len(b) || b[j] < 0x40 || b[j] > 0x7e {
			// Unterminated or broken by a control: drop what was read.
			return j
		}
		body := string(b[i+2 : j])
		if b[j] == 'm' && strings.Trim(body, "0123456789;") == "" {
			if ps, ok := sgrParams(body); ok {
				for _, p := range ps {
					st.apply(p)
				}
				keep(string(b[i : j+1]))
			}
		}
		return j + 1
	case x == ']':
		for j := i + 2; j < len(b); j++ {
			if b[j] == 0x07 {
				return j + 1
			}
			if b[j] == 0x1b && j+1 < len(b) && b[j+1] == '\\' {
				return j + 2
			}
		}
		return len(b)
	case x < 0x80 && x != '\n' && x != 0x1b:
		return i + 2
	}
	return i + 1
}

// finishLine joins one line's segments: trailing spaces gone, styles closed
// and re-opened, then cut to w.
func finishLine(segs []seg, visible bool, start, end sgrState, w int) Shown {
	if !visible {
		return Shown{}
	}
	trimming := true
	for i := len(segs) - 1; i >= 0 && trimming; i-- {
		if segs[i].esc {
			continue
		}
		segs[i].s = strings.TrimRight(segs[i].s, " ")
		trimming = segs[i].s == ""
	}
	var b strings.Builder
	b.WriteString(start.open())
	for _, s := range segs {
		b.WriteString(s.s)
	}
	if end.open() != "" {
		b.WriteString("\x1b[m")
	}
	return Cut(Shown{b.String()}, w)
}
