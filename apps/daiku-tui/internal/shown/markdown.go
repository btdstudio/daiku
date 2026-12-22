package shown

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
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
	out, err := renderMD(strings.Join(retagFences(doc.lines), "\n"), w)
	if err != nil {
		return nil, FbFailed
	}
	if len(out) > maxRendered {
		return nil, FbTooLarge
	}
	rest := filterSGR([]byte(listItems(out, w)), w, links)
	rest = trimEmpty(rest)
	return append(frontLines(front, w), rest...), FbNone
}

// The renderer's output carries control bytes in lists. An item's first line
// has two: itemMark after the item's lead (its list's indent, then a number or a
// task box when it has one) and textMark where its text starts. paraMark
// starts each later paragraph of an item. noGap and oneGap, each on a line of
// its own, say how many blank lines go there. File text never carries them: Doc
// and escapeRefs turn controls into visible escapes, and filterSGR drops any
// left.
const (
	itemMark = "\x1f"
	textMark = "\x1e"
	paraMark = "\x1d"
	noGap    = "\x1c"
	oneGap   = "\x17"
)

const (
	taskTicked   = "[x] "
	taskUnticked = "[ ] "
)

// minHang is the least width an item's text is rewrapped at; a narrower item
// keeps the renderer's lines.
const minHang = 10

// listItems lays out the list items in the renderer's w-wide output and drops
// the marks. An item's wrapped lines start under its text. Hard line breaks
// inside an item become spaces. An item's later paragraphs start under its text
// after a blank line.
func listItems(out string, w int) string {
	if !strings.ContainsAny(out, itemMark+noGap+oneGap) {
		return out
	}
	lines := setGaps(strings.Split(out, "\n"))
	res := make([]string, 0, len(lines))
	heads := map[string]string{} // an item's lead to its latest head, both plain
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if p := strings.Index(l, paraMark); p >= 0 {
			lead := l[:p]
			res = append(dropBlank(res, lead), blankLine(lead))
			body, orig, n := itemText(lines[i:], lead, p+len(paraMark))
			i += n - 1
			col := max(ansi.StringWidth(heads[ansi.Strip(lead)]), ansi.StringWidth(lead))
			head := lead + strings.Repeat(" ", col-ansi.StringWidth(lead))
			res = append(res, hang(head, lead, body, w, orig)...)
			continue
		}
		m := strings.Index(l, itemMark)
		if m < 0 {
			res = append(res, l)
			continue
		}
		lead := itemLead(l[:m])
		t := strings.Index(l, textMark)
		if t < m {
			res = append(res, unmark(l))
			continue
		}
		head := unmark(l[:t])
		heads[ansi.Strip(lead)] = ansi.Strip(head)
		body, orig, n := itemText(lines[i:], lead, t+len(textMark))
		i += n - 1
		res = append(res, hang(head, lead, body, w, orig)...)
	}
	return strings.Join(res, "\n")
}

// setGaps replaces each noGap or oneGap line, and the blank lines around it,
// with the blank lines it asks for.
func setGaps(lines []string) []string {
	res := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		m := strings.IndexAny(lines[i], noGap+oneGap)
		if m < 0 {
			res = append(res, lines[i])
			continue
		}
		lead := lines[i][:m]
		res = dropBlank(res, lead)
		if strings.HasPrefix(lines[i][m:], oneGap) {
			res = append(res, blankLine(lead))
		}
		for i+1 < len(lines) && bare(lines[i+1]) == bare(lead) &&
			!strings.ContainsAny(lines[i+1], noGap+oneGap+paraMark+itemMark) {
			i++
		}
	}
	return res
}

// blankLine is a line of only the lead. The lead stops inside a styled run, so
// a reset keeps its colour off the next line.
func blankLine(lead string) string {
	l := strings.TrimRight(lead, " ")
	if strings.Contains(l, "\x1b") {
		l += "\x1b[m"
	}
	return l
}

// dropBlank drops the blank lines at the end of l. A line of only the lead
// counts as blank.
func dropBlank(l []string, lead string) []string {
	for len(l) > 0 && bare(l[len(l)-1]) == bare(lead) {
		l = l[:len(l)-1]
	}
	return l
}

// itemText joins the text that starts at lines[0][from:] with the lines that
// carry it on. orig is those lines without marks, and n their count.
func itemText(lines []string, lead string, from int) (body string, orig []string, n int) {
	parts := []string{trimPad(lines[0][from:])}
	orig = []string{unmark(lines[0])}
	for n = 1; n < len(lines) && continues(lines[n], lead); n++ {
		orig = append(orig, lines[n])
		parts = append(parts, trimPad(lines[n][len(lead):]))
	}
	return strings.Join(parts, " "), orig, n
}

// itemLead is the list's indent in front of an item mark: the text before it
// without a number or task box.
func itemLead(s string) string {
	s = strings.TrimSuffix(strings.TrimSuffix(s, taskTicked), taskUnticked)
	return strings.TrimRight(s, "0123456789")
}

// continues reports whether l carries on the item whose lead is lead: it
// starts with the lead, then text at once. Deeper lines, such as a code block
// in the item, and blank lines end the item.
func continues(l, lead string) bool {
	if !strings.HasPrefix(l, lead) || strings.ContainsAny(l, itemMark+paraMark) {
		return false
	}
	rest := ansi.Strip(l[len(lead):])
	return rest != "" && rest[0] != ' '
}

// hang wraps an item's body after head, its later lines indented to the
// body's column. When that leaves under minHang cells, the item keeps orig.
func hang(head, lead, body string, w int, orig []string) []string {
	col := ansi.StringWidth(head)
	if w-col < minHang {
		return orig
	}
	pad := lead + strings.Repeat(" ", col-ansi.StringWidth(lead))
	out := strings.Split(ansi.Wrap(body, w-col, ""), "\n")
	out[0] = head + out[0]
	for i := 1; i < len(out); i++ {
		out[i] = pad + out[i]
	}
	return out
}

// trimPad drops the renderer's padding: the spaces at the end of l, also
// those between and inside its last SGR sequences, which it keeps.
func trimPad(l string) string {
	var tail []string
	for {
		switch {
		case strings.HasSuffix(l, " "):
			l = l[:len(l)-1]
			continue
		case strings.HasSuffix(l, "m"):
			if i := strings.LastIndex(l, "\x1b["); i >= 0 && strings.Trim(l[i+2:len(l)-1], "0123456789;") == "" {
				tail = append(tail, l[i:])
				l = l[:i]
				continue
			}
		}
		for j := len(tail) - 1; j >= 0; j-- {
			l += tail[j]
		}
		return l
	}
}

// bare is s's visible text without surrounding spaces.
func bare(s string) string { return strings.TrimSpace(ansi.Strip(s)) }

var unmarker = strings.NewReplacer(itemMark, "", textMark, "", paraMark, "")

func unmark(s string) string { return unmarker.Replace(s) }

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
