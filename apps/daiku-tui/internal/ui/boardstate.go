package ui

import "github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"

// minColW is a column's least width in cells, its separator included.
const minColW = 24

type viewMode int

const (
	modeList viewMode = iota
	modeBoard
)

// colState is what one column remembers: its card and its first visible card.
type colState struct {
	sel    key
	scroll int
}

// boardState is a tab's place on its board.
type boardState struct {
	focus, first int  // focused column, first visible column
	seen         bool // the board was shown once
	cols         []colState
}

// visible is how many columns fit in w cells, at least one.
func visible(n, w int) int {
	if n == 0 {
		return 0
	}
	return min(max(w/minColW, 1), n)
}

// window returns the first visible column that keeps focus in view, sliding
// by the least amount from first.
func window(n, vis, focus, first int) int {
	first = min(max(first, focus-vis+1), focus)
	return max(min(first, n-vis), 0)
}

func (c card) hasTitle() bool { return shown.Width(c.title) > 0 }
func (c card) hasBuild() bool { return len(c.build) > 0 }

// hasDeps is false when the first id can't show after "dep: " in the least
// card width, so the line is dropped whole, at every width (cardH has no width).
func (c card) hasDeps() bool {
	return len(c.deps) > 0 && shown.Width(depLabel)+shown.Width(c.deps[0]) <= minColW-2
}

func (c card) hasMeta() bool {
	for _, p := range c.meta {
		if shown.Width(p.s) > 0 {
			return true
		}
	}
	return false
}

// cardH is a card's line count. Drawing and reveal both use it.
func cardH(c card) int {
	if c.plan {
		return 2
	}
	n := 1
	for _, b := range []bool{c.hasTitle(), c.hasBuild(), c.hasMeta(), c.hasDeps()} {
		if b {
			n++
		}
	}
	return n
}

// span is the height of cards[a..b] with one blank line between them.
func span(cs []card, a, b int) int {
	n := 0
	for i := a; i <= b; i++ {
		n += cardH(cs[i])
		if i > a {
			n++
		}
	}
	return n
}

// whole counts the cards that fit wholly in h lines from card from.
func whole(cs []card, from, h int) int {
	n := 0
	for i := from; i < len(cs) && span(cs, from, i) <= h; i++ {
		n++
	}
	return n
}

func (c *column) index(k key) int {
	for i, cd := range c.cards {
		if k != "" && cd.key == k {
			return i
		}
	}
	return -1
}

// colH is the lines a column has for cards: the body less the header row, and
// less the nav line when columns are hidden.
func (m *Model) colH(n int) int {
	h := m.bodyH() - 1
	if visible(n, m.leftW()) < n {
		h--
	}
	return max(h, 1)
}

// revealCol scrolls column i so its selected card shows, and clamps.
func (m *Model) revealCol(ts *tabState, i int) {
	if i < 0 || i >= len(ts.brd.cols) {
		return
	}
	c, cs := &ts.brd.cols[i], &ts.bd.cols[i]
	h := m.colH(len(ts.brd.cols))
	if j := c.index(cs.sel); j >= 0 {
		cs.scroll = min(cs.scroll, j)
		for cs.scroll < j && span(c.cards, cs.scroll, j) > h {
			cs.scroll++
		}
	}
	last := len(c.cards) - 1
	for cs.scroll > 0 && span(c.cards, cs.scroll-1, last) <= h {
		cs.scroll--
	}
	cs.scroll = min(max(cs.scroll, 0), max(last, 0))
}

// relayout re-windows a tab's board and re-reveals its focused column.
func (m *Model) relayout(ts *tabState) {
	n := len(ts.brd.cols)
	if n == 0 {
		return
	}
	bs := &ts.bd
	bs.first = window(n, visible(n, m.leftW()), bs.focus, bs.first)
	m.revealCol(ts, bs.focus)
}

// pick selects the column's remembered card if it exists, else its first.
func (c *column) pick(cs *colState) {
	if c.index(cs.sel) >= 0 {
		return
	}
	cs.sel = ""
	if len(c.cards) > 0 {
		cs.sel = c.cards[0].key
	}
}

// toBoard focuses the column holding k and selects its card. Otherwise it
// keeps the last focus, or takes the first column with a card.
func (bs *boardState) toBoard(b *board, k key) {
	if len(b.cols) == 0 {
		return
	}
	found := -1
	for i := range b.cols {
		if b.cols[i].index(k) >= 0 {
			found = i
			break
		}
	}
	switch {
	case found >= 0:
		bs.focus = found
		bs.cols[found].sel = k
	case bs.seen:
		b.cols[bs.focus].pick(&bs.cols[bs.focus])
	default:
		bs.focus = 0
		for i := range b.cols {
			if len(b.cols[i].cards) > 0 {
				bs.focus = i
				break
			}
		}
		b.cols[bs.focus].pick(&bs.cols[bs.focus])
	}
	bs.seen = true
}

// toList is the focused card's key, when there is one.
func (bs *boardState) toList(b *board) (key, bool) {
	if bs.focus >= len(b.cols) || bs.focus >= len(bs.cols) {
		return "", false
	}
	k := bs.cols[bs.focus].sel
	return k, k != "" && b.cols[bs.focus].index(k) >= 0
}

// flip switches a tab between list and board, passing the selection across.
func (m *Model) flip(ts *tabState) {
	if ts.mode == modeList {
		ts.mode = modeBoard
		ts.bd.toBoard(&ts.brd, ts.sel)
		m.relayout(ts)
		return
	}
	ts.mode = modeList
	if k, ok := ts.bd.toList(&ts.brd); ok && ts.indexOf(k) >= 0 {
		ts.sel = k
		m.reveal(ts)
	}
}

// indexOf is the position of the selectable line with key k, or -1.
func (ts *tabState) indexOf(k key) int {
	for i, l := range ts.lines {
		if l.selectable && l.key == k {
			return i
		}
	}
	return -1
}

// focusStep moves board focus by d columns, stopping at the ends.
func (m *Model) focusStep(ts *tabState, d int) {
	n := len(ts.brd.cols)
	if n == 0 {
		return
	}
	bs := &ts.bd
	f := min(max(bs.focus+d, 0), n-1)
	if f == bs.focus {
		return
	}
	bs.focus = f
	ts.brd.cols[f].pick(&bs.cols[f])
	m.relayout(ts)
}

// cardStep moves the selection n cards within the focused column.
func (m *Model) cardStep(ts *tabState, n int) {
	if len(ts.brd.cols) == 0 {
		return
	}
	c, cs := &ts.brd.cols[ts.bd.focus], &ts.bd.cols[ts.bd.focus]
	if len(c.cards) == 0 {
		return
	}
	i := min(max(c.index(cs.sel)+n, 0), len(c.cards)-1) // -1 when sel is missing
	cs.sel = c.cards[i].key
	m.revealCol(ts, ts.bd.focus)
}

// pageStep is the cards wholly visible from the focused column's scroll.
func (m *Model) pageStep(ts *tabState) int {
	if len(ts.brd.cols) == 0 {
		return 1
	}
	c := &ts.brd.cols[ts.bd.focus]
	return max(whole(c.cards, ts.bd.cols[ts.bd.focus].scroll, m.colH(len(ts.brd.cols))), 1)
}

// colCards is the card count of column i, or 0.
func (b *board) colCards(i int) int {
	if i < 0 || i >= len(b.cols) {
		return 0
	}
	return len(b.cols[i].cards)
}
