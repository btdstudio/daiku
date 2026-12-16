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

// statusIn is what the status line draws from.
type statusIn struct {
	v                   viewrules.View
	tab                 shown.Shown
	firstErr, reloadErr error
	note                shown.Shown // a hand-off message, ahead of the reload error
	liveOff             bool
	warns               int
	fplan, frepo        shown.Shown // the Build board's filters, both empty when no segment
}

// minErrCells is the least reload error text worth showing.
const minErrCells = 12

// minSegCells is the floor each filter value is cut to.
const minSegCells = 4

// filterSegment lays out "plan: P, repo: R" in room cells: whole, then
// "p: P, r: R", then the values cut, longest first, to minSegCells, else
// nothing.
func filterSegment(p, r shown.Shown, room int) shown.Shown {
	build := func(pl, rl shown.Shown, p, r shown.Shown) shown.Shown {
		return shown.Join(shown.Lit(""), pl, p, rl, r)
	}
	long := func(p, r shown.Shown) shown.Shown {
		return build(shown.Lit("plan: "), shown.Lit(", repo: "), p, r)
	}
	short := func(p, r shown.Shown) shown.Shown {
		return build(shown.Lit("p: "), shown.Lit(", r: "), p, r)
	}
	if s := long(p, r); shown.Width(s) <= room {
		return s
	}
	if s := short(p, r); shown.Width(s) <= room {
		return s
	}
	tp, tr := shown.Width(p), shown.Width(r)
	for shown.Width(short(shown.Cut(p, tp), shown.Cut(r, tr))) > room {
		switch {
		case tp >= tr && tp > minSegCells:
			tp--
		case tr > minSegCells:
			tr--
		case tp > minSegCells:
			tp--
		default:
			return shown.Lit("")
		}
	}
	return short(shown.Cut(p, tp), shown.Cut(r, tr))
}

// status is the last line: the nudge, then the alert (the reload error, else
// "live updates off"), then the tab name and "? help" when they fit, then the
// warning count in what is left. The long nudge wins when it fits; else the
// short one, cut. The nudge is never cut for another cell. Cells are whole
// except the reload error, which is cut (never below minErrCells of text).
func status(s statusIn, w int) shown.Shown {
	if w <= 0 {
		return shown.Lit("")
	}
	nudge := shown.Show(s.v.Next.Nudge.Long)
	if 1+shown.Width(nudge) > w {
		nudge = shown.Cut(shown.Show(s.v.Next.Nudge.Short), w-1)
	}
	if s.firstErr != nil {
		nudge = shown.Paint(shown.Error, shown.Lit("read error"))
	}
	left := shown.Join(shown.Lit(""), shown.Lit(" "), nudge)
	right := shown.Join(shown.Lit(""), s.tab, shown.Lit("  ? help "))
	lw, rw := shown.Width(left), shown.Width(right)
	const sep = 2
	parts := []shown.Shown{left}
	used := lw

	// The alert.
	var alert shown.Shown
	// cutAlert is prefix and msg in the error colour, msg cut to leave the
	// right segment, else to fit without it, else dropped (nothing under
	// minErrCells of text).
	cutAlert := func(prefix, msg shown.Shown) shown.Shown {
		pw := shown.Width(prefix)
		mw := shown.Width(msg)
		withRight := w - lw - sep - rw - sep - pw // text cells that leave the right segment
		noRight := w - lw - sep - pw
		switch {
		case mw <= withRight:
		case withRight >= minErrCells:
			msg = shown.Cut(msg, withRight)
		case noRight >= minErrCells:
			msg = shown.Cut(msg, min(mw, noRight))
		default:
			return shown.Lit("")
		}
		return shown.Paint(shown.Error, shown.Join(shown.Lit(""), prefix, msg))
	}
	switch {
	case shown.Width(s.note) > 0:
		alert = cutAlert(shown.Lit(""), s.note)
	case s.reloadErr != nil:
		alert = cutAlert(shown.Lit("reload failed: "), shown.Show(s.reloadErr.Error()))
	case s.liveOff:
		a := shown.Lit("live updates off")
		if lw+sep+shown.Width(a) <= w {
			alert = shown.Paint(shown.Error, a)
		}
	}
	if aw := shown.Width(alert); aw > 0 {
		parts = append(parts, shown.Lit("  "), alert)
		used += sep + aw
	}

	rightOn := w-used-rw >= sep
	// The filter segment, before the count, in the room before the right segment.
	if shown.Width(s.fplan) > 0 {
		room := w
		if rightOn {
			room = w - rw - sep
		}
		if seg := filterSegment(s.fplan, s.frepo, room-used-sep); shown.Width(seg) > 0 {
			parts = append(parts, shown.Lit("  "), seg)
			used += sep + shown.Width(seg)
		}
	}
	// The count, whole, in the room left before the right segment.
	if s.warns > 0 {
		label := shown.Lit(" warnings")
		if s.warns == 1 {
			label = shown.Lit(" warning")
		}
		c := shown.Join(shown.Lit(""), num(s.warns), label)
		room := w
		if rightOn {
			room = w - rw - sep
		}
		if used+sep+shown.Width(c) <= room {
			parts = append(parts, shown.Lit("  "), shown.Paint(shown.Dim, c))
			used += sep + shown.Width(c)
		}
	}
	body := shown.Join(shown.Lit(""), parts...)
	if rightOn {
		return shown.Join(shown.Lit(""), shown.Pad(body, w-rw), shown.Paint(shown.Dim, right))
	}
	return shown.Cut(body, w)
}
