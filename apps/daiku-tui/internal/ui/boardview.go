package ui

import "github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"

var (
	depLabel = shown.Lit("dep: ")
	sep      = shown.Lit("│")
	space    = shown.Lit(" ")
)

func blank(w int) shown.Shown { return shown.Pad(shown.Lit(""), w) }

// exact cuts and pads s to exactly w cells.
func exact(s shown.Shown, w int) shown.Shown { return shown.Pad(shown.Cut(s, w), w) }

func join(parts ...shown.Shown) shown.Shown { return shown.Join(shown.Lit(""), parts...) }

// boardLines draws b in a pane of w by h cells: exactly h lines, each w wide.
// It lays out vis columns from bs.first, a nav line when some are hidden, a
// header row, then each column's cards from its scroll.
func boardLines(b *board, bs *boardState, w, h int) []shown.Shown {
	out := make([]shown.Shown, 0, h)
	n := len(b.cols)
	if n == 0 || w < 1 || len(bs.cols) < n {
		for len(out) < h {
			out = append(out, blank(w))
		}
		return out
	}
	vis := visible(n, w)
	first := window(n, vis, bs.focus, bs.first)
	if vis < n {
		out = append(out, navLine(b, bs, first, vis, w))
	}
	colH := max(h-1-len(out), 0)
	cols := make([][]shown.Shown, vis)
	for i := range cols {
		cw := w / vis
		if i < w%vis {
			cw++
		}
		last := i == vis-1
		ci := first + i
		cols[i] = columnLines(&b.cols[ci], bs.cols[ci], ci == bs.focus, cw, colH, !last)
	}
	for r := 0; r < colH+1 && len(out) < h; r++ {
		row := make([]shown.Shown, vis)
		for i := range cols {
			row[i] = cols[i][r]
		}
		out = append(out, join(row...))
	}
	for len(out) < h {
		out = append(out, blank(w))
	}
	return out[:h]
}

// navLine is "< Ready 2/5 >": the focused column and the hidden sides.
func navLine(b *board, bs *boardState, first, vis, w int) shown.Shown {
	left, right := space, space
	if first > 0 {
		left = shown.Lit("<")
	}
	if first+vis < len(b.cols) {
		right = shown.Lit(">")
	}
	pos := join(space, num(bs.focus+1), shown.Lit("/"), num(len(b.cols)))
	label := shown.Cut(b.cols[bs.focus].label, w-3-shown.Width(pos))
	mid := join(shown.Paint(shown.Header, label), pos)
	return join(left, space, shown.Pad(mid, w-3), right)
}

// columnLines is a column's header row and colH lines of cards, each cw wide
// (the last cell is the separator when sepCell is set).
func columnLines(c *column, cs colState, focused bool, cw, colH int, sepCell bool) []shown.Shown {
	cwc := cw
	if sepCell {
		cwc--
	}
	tw := max(cwc-1, 0)
	var lines []shown.Shown
	add := func(s shown.Shown) { lines = append(lines, exact(s, cwc)) }
	add(headerCell(c, focused, cwc))
	for i := min(cs.scroll, len(c.cards)); i < len(c.cards) && len(lines) < colH+1; i++ {
		if i > cs.scroll {
			add(blank(cwc))
		}
		sel := focused && c.cards[i].key == cs.sel
		for _, l := range fitCard(c.cards[i], tw, sel) {
			if len(lines) == colH+1 {
				break
			}
			if sel {
				add(shown.Paint(shown.Selection, join(shown.Lit(">"), l)))
			} else {
				add(join(space, l))
			}
		}
	}
	for len(lines) < colH+1 {
		add(blank(cwc))
	}
	if sepCell {
		for i := range lines {
			lines[i] = join(lines[i], sep)
		}
	}
	return lines
}

// headerCell is icon, label and count, in brackets when focused. It is cut
// inside the brackets.
func headerCell(c *column, focused bool, w int) shown.Shown {
	inner := max(w-2, 0)
	var icon shown.Shown
	if shown.Width(c.icon) > 0 {
		icon = join(shown.Paint(c.role, c.icon), space)
	}
	label := shown.Paint(shown.Header, shown.Cut(count(c.label, len(c.cards)), inner-shown.Width(icon)))
	h := shown.Pad(join(icon, label), inner)
	if focused {
		return join(shown.Lit("["), h, shown.Lit("]"))
	}
	return join(space, h, space)
}

// fitCard draws a card in w cells, one entry per line. A selected card is
// unpainted inside, so the caller's reverse video is not cut by an inner reset.
func fitCard(c card, w int, sel bool) []shown.Shown {
	paint := func(r shown.Role, s shown.Shown) shown.Shown {
		if sel {
			return s
		}
		return shown.Paint(r, s)
	}
	var out []shown.Shown
	add := func(s shown.Shown) { out = append(out, exact(s, w)) }
	icon := paint(c.iconRole, c.icon)
	nextW := shown.Width(shown.Lit("Next"))
	if c.plan {
		lead := join(icon, space)
		if c.next {
			lead = join(lead, paint(shown.Next, shown.Lit("Next")), space)
		}
		add(join(lead, shown.Cut(c.name, w-shown.Width(lead))))
		add(phaseGate(c, w, paint))
		return out
	}
	var tail shown.Shown
	tw := 0
	if c.next {
		tail = join(tail, space, paint(shown.Next, shown.Lit("Next")))
		tw += 1 + nextW
	}
	if c.lock {
		tail = join(tail, space, paint(shown.InBuild, shown.Lit("lock")))
		tw += 1 + shown.Width(shown.Lit("lock"))
	}
	lead := join(icon, space)
	add(join(lead, shown.Cut(c.id, w-shown.Width(lead)-tw), tail))
	if c.hasTitle() {
		add(shown.Cut(c.title, w))
	}
	if c.hasBuild() {
		add(phaseGate(c, w, paint))
	}
	if c.hasMeta() {
		add(metaLine(c, w, paint))
	}
	if c.hasDeps() {
		ids := shown.Join(shown.Lit(", "), c.deps...)
		add(paint(shown.Dim, shown.Cut(join(depLabel, ids), w)))
	}
	return out
}

// phaseGate is the phase, then the gate; the gate is cut, the phase kept.
func phaseGate(c card, w int, paint func(shown.Role, shown.Shown) shown.Shown) shown.Shown {
	ph, gate := c.build[0], c.build[1]
	p := shown.Cut(ph.s, w)
	out := paint(ph.role, p)
	if room := w - shown.Width(p) - 1; room > 0 && shown.Width(gate.s) > 0 {
		out = join(out, space, paint(gate.role, shown.Cut(gate.s, room)))
	}
	return out
}

// metaLine is type, repo and badges. Type then repo drop before the rest is
// cut.
func metaLine(c card, w int, paint func(shown.Role, shown.Shown) shown.Shown) shown.Shown {
	var line shown.Shown
	for k := 0; k <= len(c.metaDrop); k++ {
		gone := map[int]bool{}
		for _, d := range c.metaDrop[:k] {
			gone[d] = true
		}
		var ps []shown.Shown
		for i, p := range c.meta {
			if !gone[i] && shown.Width(p.s) > 0 {
				ps = append(ps, p.s)
			}
		}
		line = shown.Join(space, ps...)
		if shown.Width(line) > 0 && shown.Width(line) <= w {
			break
		}
	}
	if shown.Width(line) == 0 { // everything dropped: keep the cut start
		var all []shown.Shown
		for _, p := range c.meta {
			if shown.Width(p.s) > 0 {
				all = append(all, p.s)
			}
		}
		line = shown.Join(space, all...)
	}
	return paint(shown.Dim, shown.Cut(line, w))
}
