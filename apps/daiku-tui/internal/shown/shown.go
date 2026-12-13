// Package shown is the only place terminal text is made. Everything the TUI
// draws is a Shown: workspace data goes through Show (escaped), program text
// through Lit. It is also the only importer of Lip Gloss, x/ansi and
// internal/text.
package shown

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/btdstudio/daiku/internal/text"
)

const ellipsis = "…"

// Shown is text that is safe to write to a terminal. The zero value is empty.
type Shown struct{ s string }

// Show escapes raw workspace data: control characters, bidi marks and invalid
// bytes become visible escapes, and each tab becomes one space.
func Show(raw string) Shown {
	return Shown{strings.ReplaceAll(text.Display(raw, text.Field), "\t", " ")}
}

// Lit is text the program owns. Pass a string literal or a const only.
func Lit(s string) Shown { return Shown{s} }

// Join joins parts with sep.
func Join(sep Shown, parts ...Shown) Shown {
	var b strings.Builder
	for i, p := range parts {
		if i > 0 {
			b.WriteString(sep.s)
		}
		b.WriteString(p.s)
	}
	return Shown{b.String()}
}

// Width is the display width in cells.
func Width(s Shown) int { return ansi.StringWidth(s.s) }

// Cut limits s to w cells, ending in an ellipsis when it cuts. It never splits
// a wide character or a grapheme cluster.
func Cut(s Shown, w int) Shown {
	if w <= 0 {
		return Shown{}
	}
	return Shown{ansi.Truncate(s.s, w, ellipsis)}
}

// Pad appends spaces up to w cells. A wider s is returned unchanged.
func Pad(s Shown, w int) Shown {
	if n := w - Width(s); n > 0 {
		return Shown{s.s + strings.Repeat(" ", n)}
	}
	return s
}

// Frame is the screen: each line cut and padded to w cells, and exactly h
// lines. It is the one function that returns a plain string.
func Frame(lines []Shown, w, h int) string {
	rows := make([]string, 0, h)
	for i := 0; i < h; i++ {
		l := Shown{}
		if i < len(lines) {
			l = lines[i]
		}
		rows = append(rows, Pad(Cut(l, w), w).s)
	}
	return strings.Join(rows, "\n")
}

// Plain strips the styling from a frame. It is for tests that compare screens
// as text (goldens in internal/ui), so they need not import x/ansi.
func Plain(frame string) string { return ansi.Strip(frame) }

// Fprintln writes s and a newline to w. It is for stderr and stdout text
// outside the screen (messages, usage), so no string leaves the package.
func Fprintln(w io.Writer, s Shown) error {
	_, err := io.WriteString(w, s.s+"\n")
	return err
}

type panicError struct{ s string }

func (e panicError) Error() string { return e.s }

// Panic wraps a recovered panic value as an error whose text is escaped, so a
// panic can be raised again without a raw control character in its message.
func Panic(r any) error {
	return panicError{Show(fmt.Sprint(r)).s}
}
