package shown

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/btdstudio/daiku/internal/text"
)

const tabStop = 4

// Text is a whole document: escaped, tab-free lines.
type Text struct{ lines []string }

// Doc escapes raw file bytes and splits them into lines. A \r\n counts as one
// break, a lone \r shows as `\r`, and each tab pads to the next stop of 4
// cells. A final \n adds no empty line; empty input has no lines.
func Doc(raw []byte) Text {
	s := text.Display(string(raw), text.Document)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if s == "" {
		return Text{}
	}
	s = strings.TrimSuffix(s, "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = expandTabs(l)
	}
	return Text{lines}
}

// expandTabs replaces each tab with spaces up to the next stop, counted in
// display cells.
func expandTabs(l string) string {
	if !strings.Contains(l, "\t") {
		return l
	}
	var b strings.Builder
	col := 0
	for i, seg := range strings.Split(l, "\t") {
		if i > 0 {
			n := tabStop - col%tabStop
			b.WriteString(strings.Repeat(" ", n))
			col += n
		}
		b.WriteString(seg)
		col += ansi.StringWidth(seg)
	}
	return b.String()
}

// Lines is the number of unwrapped lines.
func (t Text) Lines() int { return len(t.lines) }

// Wrap breaks each line to at most w cells (w < 1 counts as 1). Empty lines
// stay. A line's leading spaces indent each of its pieces. A word that fits a
// line is not split; a longer one is broken at the edge.
func (t Text) Wrap(w int) []Shown {
	if w < 1 {
		w = 1
	}
	out := make([]Shown, 0, len(t.lines))
	for _, l := range t.lines {
		for _, p := range wrapLine(l, w) {
			out = append(out, Cut(Shown{p}, w))
		}
	}
	return out
}

// wrapLine wraps one line. ansi.Wrap drops a line's leading spaces, so the
// run is kept here and the rest wraps at w less its width. A run wider than
// half the pane hard-wraps the whole line instead.
func wrapLine(l string, w int) []string {
	if l == "" || ansi.StringWidth(l) <= w {
		return []string{l}
	}
	rest := strings.TrimLeft(l, " ")
	run := len(l) - len(rest)
	if run == 0 {
		return strings.Split(ansi.Wrap(l, w, ""), "\n")
	}
	if run > w/2 {
		return strings.Split(ansi.Hardwrap(l, w, true), "\n")
	}
	if rest == "" {
		return []string{l}
	}
	pad := l[:run]
	parts := strings.Split(ansi.Wrap(rest, w-run, ""), "\n")
	for i, p := range parts {
		parts[i] = pad + p
	}
	return parts
}

// Rule returns a Dim horizontal divider of w cells (empty when w <= 0).
func Rule(w int) Shown {
	if w <= 0 {
		return Shown{}
	}
	return Paint(Dim, Shown{strings.Repeat("─", w)})
}
