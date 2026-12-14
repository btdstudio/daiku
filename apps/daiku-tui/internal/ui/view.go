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
	return s
}

func (m *Model) tabBar() shown.Shown {
	b, p := shown.Lit(" Build "), shown.Lit(" Plan ")
	if m.tab == tabBuild {
		b = shown.Paint(shown.Header, shown.Lit("[Build]"))
	} else {
		p = shown.Paint(shown.Header, shown.Lit("[Plan]"))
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
		out = helpLines()
	case !m.done:
		out = []shown.Shown{shown.Lit(" Loading")}
	default:
		list = true
		if _, _, split := panes(m.w); !split && m.top() != nil {
			return detailLines(m.top(), m.w, bh)
		}
		ts := &m.tabs[m.tab]
		if ts.mode == modeBoard && m.err == nil {
			out = boardLines(&ts.brd, &ts.bd, m.leftW(), bh)
			break
		}
		for i := ts.scroll; i < len(ts.lines) && len(out) < bh; i++ {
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

func helpLines() []shown.Shown {
	out := []shown.Shown{shown.Paint(shown.Header, shown.Lit(" Keys")), shown.Lit("")}
	for _, b := range bindings {
		out = append(out, shown.Join(shown.Lit("  "), shown.Lit(""), shown.Pad(b.label, 14), b.help))
	}
	return out
}
