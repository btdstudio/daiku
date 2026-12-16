package ui

import "github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"

// splitW is the least window width that shows the detail pane beside the list.
const splitW = 80

const placeholder = " Enter opens the selected item"

// panes splits a w-wide body. From splitW up the left pane is 2/5 of w (never
// under minColW), then one separator cell, then the right pane. Below that
// there is one pane of w.
func panes(w int) (left, right int, split bool) {
	if w < splitW {
		return w, w, false
	}
	left = max(w*2/5, minColW)
	return left, w - left - 1, true
}

// leftW is the width the list or board gets.
func (m *Model) leftW() int {
	if m.zoom {
		return m.w
	}
	l, _, _ := panes(m.w)
	return l
}

// rightLines is the right pane's h lines at width w: the top level of the
// detail stack, or the placeholder when the stack is empty.
func (m *Model) rightLines(w, h int) []shown.Shown {
	if l := m.top(); l != nil {
		return detailLines(l, w, h)
	}
	out := []shown.Shown{shown.Paint(shown.Dim, shown.Lit(placeholder))}
	for len(out) < h {
		out = append(out, shown.Lit(""))
	}
	return out[:h]
}

// splitBody joins each left line, padded to the left width, with a Dim
// separator and the right pane.
func (m *Model) splitBody(left []shown.Shown, bh int) []shown.Shown {
	lw, rw, ok := panes(m.w)
	if m.zoom || !ok {
		return left
	}
	right := m.rightLines(rw, bh)
	sep := shown.Paint(shown.Dim, shown.Lit("│"))
	out := make([]shown.Shown, 0, bh)
	for i := 0; i < bh; i++ {
		l := shown.Lit("")
		if i < len(left) {
			l = left[i]
		}
		out = append(out, shown.Join(shown.Lit(""), shown.Pad(shown.Cut(l, lw), lw), sep, shown.Cut(right[i], rw)))
	}
	return out
}
