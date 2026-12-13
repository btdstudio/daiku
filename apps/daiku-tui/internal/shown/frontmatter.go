package shown

import "bytes"

const gutter = "│ "

// splitFront splits leading front matter off raw, as the desktop viewer's
// splitFrontMatter does: line 1 is exactly `---` and a later line is exactly
// `---` (a trailing \r ignored on both). front holds the lines between, \r
// dropped; body is everything after the closing line's \n. With no front
// matter ok is false and body is raw.
func splitFront(raw []byte) (front [][]byte, body []byte, ok bool) {
	lines := bytes.Split(raw, []byte("\n"))
	if len(lines) < 2 || !isMarker(lines[0]) {
		return nil, raw, false
	}
	for i := 1; i < len(lines); i++ {
		if !isMarker(lines[i]) {
			continue
		}
		for _, l := range lines[1:i] {
			front = append(front, bytes.TrimSuffix(l, []byte("\r")))
		}
		return front, bytes.Join(lines[i+1:], []byte("\n")), true
	}
	return nil, raw, false
}

func isMarker(l []byte) bool {
	return string(bytes.TrimSuffix(l, []byte("\r"))) == "---"
}

// frontLines draws front matter lines in a Dim gutter, wrapped to w, with an
// empty line after. No lines draw nothing.
func frontLines(front [][]byte, w int) []Shown {
	if len(front) == 0 {
		return nil
	}
	inner := max(w-2, 1)
	var out []Shown
	for _, l := range front {
		pieces := Doc(l).Wrap(inner)
		if len(pieces) == 0 {
			pieces = []Shown{{}}
		}
		for _, p := range pieces {
			out = append(out, Cut(Join(Lit(""), Paint(Dim, Lit(gutter)), Paint(Dim, p)), w))
		}
	}
	return append(out, Shown{})
}
