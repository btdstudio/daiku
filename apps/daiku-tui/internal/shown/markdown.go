package shown

import (
	"strings"

	"charm.land/glamour/v2"
)

// Fallback says why a viewer fell back to plain text.
type Fallback int

const (
	FbNone         Fallback = iota // rendered
	FbNested                       // quotes or lists nested too deep
	FbTooLarge                     // rendered output over the cap
	FbFailed                       // the renderer failed or panicked
	FbSlow                         // set by the viewer: the render ran too long
	FbNotJSON                      // the text is not valid JSON
	FbJSONTooLarge                 // the indented text would pass the guard
)

// maxRendered caps the renderer's output in bytes. A var so a test can
// lower it.
var maxRendered = 8 << 20

// renderHook runs before rendering. Nil in production; a test sets it to
// panic.
var renderHook func()

// Markdown renders raw as styled terminal lines at most w cells wide. The
// body is escaped first and only Glamour's output through filterSGR becomes
// Shown. With links on, valid https links stay clickable. On a fallback it
// returns no lines.
func Markdown(raw []byte, w int, links bool) (lines []Shown, fb Fallback) {
	defer func() {
		if recover() != nil {
			lines, fb = nil, FbFailed
		}
	}()
	if w < 1 {
		w = 1
	}
	front, body, _ := splitFront(raw)
	doc := Doc(body)
	if nestDepth(doc) {
		return nil, FbNested
	}
	if renderHook != nil {
		renderHook()
	}
	doc.lines = escapeRefs(doc.lines)
	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(mdStyle()),
		glamour.WithWordWrap(w),
		glamour.WithChromaFormatter("terminal16"),
		glamour.WithInlineTableLinks(true),
	)
	if err != nil {
		return nil, FbFailed
	}
	out, err := r.Render(strings.Join(retagFences(doc.lines), "\n"))
	if err != nil {
		return nil, FbFailed
	}
	if len(out) > maxRendered {
		return nil, FbTooLarge
	}
	rest := filterSGR([]byte(out), w, links)
	rest = trimEmpty(rest)
	return append(frontLines(front, w), rest...), FbNone
}

// trimEmpty drops empty lines at both ends, keeping those inside.
func trimEmpty(l []Shown) []Shown {
	for len(l) > 0 && l[0] == (Shown{}) {
		l = l[1:]
	}
	for len(l) > 0 && l[len(l)-1] == (Shown{}) {
		l = l[:len(l)-1]
	}
	return l
}
