package ui

import "github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"

// noWrap is a wrap width no line reaches, to split a note into its lines only.
const noWrap = 1 << 20

// detailLines is the level's h lines at width w, each no wider than w. A file is
// at most maxW wide, and centred; 0 is no limit.
func detailLines(l *level, w, h, maxW int) []shown.Shown {
	var out []shown.Shown
	switch l.kind {
	case lvReading:
		out = append(out, indent(shown.Cut(shown.Join(shown.Lit(""), shown.Paint(shown.Dim, shown.Lit("Reading ")), shown.Linked(l.link, l.title)), fileInner(w, maxW)), filePad(w, maxW)))
	case lvStrip:
		for i := l.strip.scroll; i < len(l.strip.lines) && len(out) < h; i++ {
			s := l.strip.lines[i]
			out = append(out, fit(s, w, s.selectable && s.key == l.strip.sel))
		}
	case lvFile:
		in := fileInner(w, maxW)
		out = append(out, indent(shown.Paint(shown.Header, shown.Cut(shown.Linked(l.link, l.title), in)), filePad(w, maxW)))
		for i := l.off; i < len(l.wrapped) && len(out) < h; i++ {
			out = append(out, indent(shown.Cut(l.wrapped[i], in), filePad(w, maxW)))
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

// indent puts pad blank cells before s. An empty s stays empty.
func indent(s shown.Shown, pad int) shown.Shown {
	if shown.Width(s) == 0 {
		return s
	}
	return shown.Join(shown.Lit(""), shown.Pad(shown.Lit(""), pad), s)
}
