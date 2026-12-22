package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

const tooSmallMsg = "window too small (need 40x20)"

// View draws the whole screen. It is the one caller of shown.Frame.
func (m *Model) View() tea.View {
	defer rethrow()
	var lines []shown.Shown
	if m.tooSmall() {
		lines = []shown.Shown{shown.Lit(tooSmallMsg)}
	} else {
		lines = append(lines, m.tabBar())
		lines = append(lines, m.body()...)
		lines = append(lines, status(m.statusIn(), m.w))
	}
	v := tea.NewView(shown.Frame(lines, m.w, m.h))
	v.AltScreen = true
	return v
}

// statusIn gathers what the status line shows. The first-load error is m.err
// only while no good view has loaded.
func (m *Model) statusIn() statusIn {
	s := statusIn{v: m.view, tab: m.tabName(), reloadErr: m.reloadErr, note: m.note, liveOff: m.liveOff, warns: len(m.warns)}
	if !m.good {
		s.firstErr = m.err
	}
	s.fplan, s.frepo = m.filterSeg()
	return s
}

const (
	resizeCue    = " Left/Right (h/l) move boundary, Enter/Esc done"
	resizeCueTop = " Up/Down (k/j) move boundary, Enter/Esc done"
	// Short cues, used when the full bar is wider than the terminal.
	resizeCueShort    = " Left/Right, Enter"
	resizeCueTopShort = " Up/Down, Enter"
)

func (m *Model) tabBar() shown.Shown {
	b, p := shown.Lit(" Build "), shown.Lit(" Plan ")
	if m.tab == tabBuild {
		b = shown.Paint(shown.Header, shown.Lit("[Build]"))
	} else {
		p = shown.Paint(shown.Header, shown.Lit("[Plan]"))
	}
	if m.zoomed() {
		return shown.Join(shown.Lit(" "), b, p, shown.Paint(shown.Dim, shown.Lit("[zoom]")))
	}
	if m.resize {
		bar := func(cue shown.Shown) shown.Shown {
			return shown.Join(shown.Lit(" "), b, p,
				shown.Paint(shown.Dim, shown.Lit("[resize]")),
				shown.Paint(shown.Dim, cue))
		}
		full, short := shown.Lit(resizeCue), shown.Lit(resizeCueShort)
		if m.layout == layoutTop {
			full, short = shown.Lit(resizeCueTop), shown.Lit(resizeCueTopShort)
		}
		if r := bar(full); shown.Width(r) <= m.w {
			return r
		}
		return bar(short)
	}
	return shown.Join(shown.Lit(" "), b, p)
}

// body is exactly bodyH lines: help, Loading, or the tab's visible slice.
func (m *Model) body() []shown.Shown {
	bh := m.bodyH()
	var out []shown.Shown
	list := false
	switch {
	case m.help:
		return helpFrame(m.helpRows(), m.helpOff, bh)
	case !m.done:
		out = []shown.Shown{shown.Lit(" Loading")}
	default:
		list = true
		if _, _, split := m.panes(m.w); m.top() != nil && (m.zoomed() || (!split && m.layout != layoutTop)) {
			return detailLines(m.top(), m.w, bh, m.maxWidth)
		}
		ts := &m.tabs[m.tab]
		lh := m.listH()
		if ts.mode == modeBoard && m.err == nil {
			out = boardLines(&ts.brd, &ts.bd, m.leftW(), lh)
			break
		}
		for i := ts.scroll; i < len(ts.lines) && len(out) < lh; i++ {
			l := ts.lines[i]
			out = append(out, fit(l, m.leftW(), l.selectable && l.key == ts.sel))
		}
	}
	for len(out) < bh {
		out = append(out, shown.Lit(""))
	}
	if list {
		return m.splitBody(out[:bh], bh)
	}
	return out[:bh]
}

func helpLine(label, help shown.Shown) shown.Shown {
	return shown.Join(shown.Lit("  "), shown.Lit(""), shown.Pad(label, 14), help)
}

func helpLines() []shown.Shown {
	out := []shown.Shown{shown.Paint(shown.Header, shown.Lit(" Keys")), shown.Lit("")}
	for _, b := range bindings {
		if shown.Width(b.label) == 0 {
			continue // covered by the row before
		}
		out = append(out, helpLine(b.label, b.help))
	}
	return out
}

// helpRows is the key rows, with the resize section first while the mode is
// active. The package helpLines stays unchanged for the key-table tests.
func (m *Model) helpRows() []shown.Shown {
	out := helpLines()
	if !m.resize {
		return out
	}
	keys := []shown.Shown{
		helpLine(shown.Lit("h, Left"), shown.Lit("move boundary left")),
		helpLine(shown.Lit("l, Right"), shown.Lit("move boundary right")),
	}
	if m.layout == layoutTop {
		keys = []shown.Shown{
			helpLine(shown.Lit("k, Up"), shown.Lit("move boundary up")),
			helpLine(shown.Lit("j, Down"), shown.Lit("move boundary down")),
		}
	}
	sec := append([]shown.Shown{shown.Paint(shown.Header, shown.Lit(" Resize")), shown.Lit("")}, keys...)
	sec = append(sec, helpLine(shown.Lit("Enter, Esc"), shown.Lit("done")), shown.Lit(""))
	return append(sec, out...)
}

// Dim markers on the first or last help row when rows are hidden there.
const (
	helpMoreDown = "  \u2193 more"
	helpMoreUp   = "  \u2191 more"
)

// helpMax is the largest offset: the end frame shows the last row.
func helpMax(n, bh int) int { return max(n-bh, 0) }

// helpFrame is bh rows of rows from off, padded, with a dim marker in place
// of the first row when rows are hidden above and of the last when below.
func helpFrame(rows []shown.Shown, off, bh int) []shown.Shown {
	off = max(min(off, helpMax(len(rows), bh)), 0)
	out := make([]shown.Shown, 0, bh)
	out = append(out, rows[off:min(off+bh, len(rows))]...)
	for len(out) < bh {
		out = append(out, shown.Lit(""))
	}
	if off > 0 && bh > 0 {
		out[0] = shown.Paint(shown.Dim, shown.Lit(helpMoreUp))
	}
	if off+bh < len(rows) && bh > 0 {
		out[bh-1] = shown.Paint(shown.Dim, shown.Lit(helpMoreDown))
	}
	return out
}

// helpMove scrolls the help for a move action, clamped to the rows.
func (m *Model) helpMove(a action) {
	bh := m.bodyH()
	top := helpMax(len(m.helpRows()), bh)
	page := max(bh-2, 1)
	switch a {
	case actDown:
		m.helpOff++
	case actUp:
		m.helpOff--
	case actPageDown:
		m.helpOff += page
	case actPageUp:
		m.helpOff -= page
	case actTop:
		m.helpOff = 0
	case actBottom:
		m.helpOff = top
	}
	m.helpOff = max(min(m.helpOff, top), 0)
}
