package ui

import "github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"

// noWrap is a wrap width no line reaches, to split a note into its lines only.
const noWrap = 1 << 20

// detailLines is the level's h lines at width w, each no wider than w.
func detailLines(l *level, w, h int) []shown.Shown {
	var out []shown.Shown
	switch l.kind {
	case lvReading:
		out = append(out, shown.Cut(shown.Join(shown.Lit(""), shown.Paint(shown.Dim, shown.Lit("Reading ")), shown.Linked(l.link, l.title)), w))
	case lvStrip:
		for i := l.strip.scroll; i < len(l.strip.lines) && len(out) < h; i++ {
			s := l.strip.lines[i]
			out = append(out, fit(s, w, s.selectable && s.key == l.strip.sel))
		}
	case lvFile:
		out = append(out, shown.Paint(shown.Header, shown.Cut(shown.Linked(l.link, l.title), w)))
		for i := l.off; i < len(l.wrapped) && len(out) < h; i++ {
			out = append(out, shown.Cut(l.wrapped[i], w))
		}
	case lvNote:
		if l.errFirst {
			for i, s := range l.msg.Wrap(w) {
				if i == 0 {
					s = shown.Paint(shown.Error, s)
				}
				out = append(out, s)
			}
			break
		}
		for _, s := range l.msg.Wrap(noWrap) {
			out = append(out, shown.Cut(s, w))
		}
	}
	for len(out) < h {
		out = append(out, shown.Lit(""))
	}
	return out[:h]
}
