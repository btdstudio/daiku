package ui

// rows is a list of lines with a selection and a scroll offset.
type rows struct {
	lines  []line
	sel    key
	scroll int
}

// index is the position of the selected line, or -1.
func (r *rows) index() int {
	for i, l := range r.lines {
		if l.selectable && l.key == r.sel {
			return i
		}
	}
	return -1
}

// move steps the selection n selectable lines, stopping at the ends. With no
// selected line, it counts from before the first, so j and k pick the first.
func (r *rows) move(n, h int) {
	s := selectable(r.lines)
	if len(s) == 0 {
		return
	}
	p := -1
	for i, idx := range s {
		if r.lines[idx].key == r.sel {
			p = i
		}
	}
	p = min(max(p+n, 0), len(s)-1)
	r.sel = r.lines[s[p]].key
	r.reveal(h)
}

// reveal scrolls so the selection is visible in h rows, and clamps the scroll.
func (r *rows) reveal(h int) {
	if i := r.index(); i >= 0 {
		if i < r.scroll {
			r.scroll = i
		}
		if i >= r.scroll+h {
			r.scroll = i - h + 1
		}
		if s := selectable(r.lines); i == s[0] && i < h {
			r.scroll = 0
		}
	}
	r.scroll = min(max(r.scroll, 0), max(len(r.lines)-h, 0))
}
