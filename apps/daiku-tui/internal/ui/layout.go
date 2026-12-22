package ui

import "github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"

// splitW is the least window width that shows the detail pane beside the list.
const splitW = 80

const placeholder = " Enter opens the selected item"

// panes splits a w-wide body. From splitW up the left pane is pct percent of w,
// clamped to minColW on each side, then one separator cell. Below splitW there
// is one pane of w.
func panes(w int, pct int) (left, right int, split bool) {
	if w < splitW {
		return w, w, false
	}
	pct = max(min(pct, 100), 0)
	left = max(w*pct/100, minColW)
	left = min(left, w-1-minColW)
	return left, w - left - 1, true
}

// panes supplies the model's session split to the pure width calculation.
func (m *Model) panes(w int) (left, right int, split bool) {
	return panes(w, m.leftPct)
}

// leftW is the width the list or board gets.
func (m *Model) leftW() int {
	if m.zoomed() || m.layout == layoutTop {
		return m.w
	}
	l, _, _ := m.panes(m.w)
	return l
}

// rightLines is the right pane's h lines at width w: the top level of the
// detail stack, or the placeholder when the stack is empty.
func (m *Model) rightLines(w, h int) []shown.Shown {
	if l := m.top(); l != nil {
		return detailLines(l, w, h, m.maxWidth)
	}
	out := []shown.Shown{shown.Paint(shown.Dim, shown.Lit(placeholder))}
	for len(out) < h {
		out = append(out, shown.Lit(""))
	}
	return out[:h]
}

// splitBody joins the list/board and detail panes according to m.layout.
func (m *Model) splitBody(left []shown.Shown, bh int) []shown.Shown {
	if m.zoomed() {
		return left
	}
	if m.layout == layoutTop {
		topH, botH := m.splitV()
		out := make([]shown.Shown, 0, bh)
		for i := 0; i < topH; i++ {
			if i < len(left) {
				out = append(out, shown.Cut(left[i], m.w))
			} else {
				out = append(out, shown.Lit(""))
			}
		}
		out = append(out, shown.Rule(m.w))
		right := m.rightLines(m.w, botH)
		for i := 0; i < botH; i++ {
			out = append(out, shown.Cut(right[i], m.w))
		}
		return out
	}
	lw, rw, ok := m.panes(m.w)
	if !ok {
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
		if m.layout == layoutRight {
			out = append(out, shown.Join(shown.Lit(""), shown.Pad(shown.Cut(right[i], rw), rw), sep, shown.Cut(l, lw)))
		} else {
			out = append(out, shown.Join(shown.Lit(""), shown.Pad(shown.Cut(l, lw), lw), sep, shown.Cut(right[i], rw)))
		}
	}
	return out
}
