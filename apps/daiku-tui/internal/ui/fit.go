package ui

import (
	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/viewrules"
)

// fit draws l in w cells. A selected row is unpainted inside and reversed
// whole, so the reverse video is not cut by an inner reset.
//
// Rows lose parts in a fixed order (line.drop), then cut their title. The
// marker, icon, id and Next mark always stay.
func fit(l line, w int, sel bool) shown.Shown {
	switch l.kind {
	case kindBlank:
		return shown.Lit("")
	case kindHeader, kindBlock:
		return shown.Cut(l.head, w)
	}
	paint := func(r shown.Role, s shown.Shown) shown.Shown {
		if sel {
			return s
		}
		return shown.Paint(r, s)
	}
	left := []shown.Shown{shown.Lit("  ")}
	if sel {
		left[0] = shown.Lit("> ")
	}
	if shown.Width(l.icon) > 0 {
		left = append(left, paint(l.iconRole, l.icon), shown.Lit(" "))
	}
	if l.idW > 0 {
		left = append(left, shown.Pad(l.id, l.idW), shown.Lit(" "))
	}
	if l.nextW > 0 {
		n := shown.Lit("    ")
		if l.next {
			n = paint(shown.Next, shown.Lit("Next"))
		}
		left = append(left, n, shown.Lit(" "))
	}
	lead := shown.Join(shown.Lit(""), left...)
	lw := shown.Width(lead)

	var right shown.Shown
	var rw int
	var title shown.Shown
	for k := 0; k <= len(l.drop); k++ {
		gone := map[int]bool{}
		for _, d := range l.drop[:k] {
			gone[d] = true
		}
		var ps []shown.Shown
		for i, p := range l.right {
			if !gone[i] && shown.Width(p.s) > 0 {
				ps = append(ps, paint(p.role, p.s))
			}
		}
		right = shown.Join(shown.Lit(" "), ps...)
		rw = shown.Width(right)
		if rw > 0 {
			rw++ // the space before it
		}
		if lw+shown.Width(l.title)+rw <= w || k == len(l.drop) {
			break
		}
	}
	title = shown.Cut(l.title, w-lw-rw)
	title = shown.Pad(title, w-lw-rw)
	row := shown.Join(shown.Lit(""), lead, title)
	if rw > 0 {
		row = shown.Join(shown.Lit(" "), row, right)
	}
	row = shown.Pad(shown.Cut(row, w), w)
	if sel {
		return shown.Paint(shown.Selection, row)
	}
	return row
}

// status is the last line: the nudge, then the tab name and "? help" when they
// fit after it. The long nudge wins when it fits; else the short one, cut.
func status(v viewrules.View, tab shown.Shown, err error, w int) shown.Shown {
	if w <= 0 {
		return shown.Lit("")
	}
	nudge := shown.Show(v.Next.Nudge.Long)
	if 1+shown.Width(nudge) > w {
		nudge = shown.Cut(shown.Show(v.Next.Nudge.Short), w-1)
	}
	if err != nil {
		nudge = shown.Paint(shown.Error, shown.Lit("read error"))
	}
	left := shown.Join(shown.Lit(""), shown.Lit(" "), nudge)
	right := shown.Join(shown.Lit(""), tab, shown.Lit("  ? help "))
	if gap := w - shown.Width(left) - shown.Width(right); gap >= 2 {
		return shown.Join(shown.Lit(""), shown.Pad(left, w-shown.Width(right)), shown.Paint(shown.Dim, right))
	}
	return shown.Cut(left, w)
}
