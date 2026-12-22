// Package printhtml turns a small subset of markdown and a timeline into one
// HTML page that prints. It refuses markdown it would show differently from a
// markdown preview, except raw HTML, which it shows as text.
package printhtml

import (
	"cmp"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Problem is a line of the source that can't be shown as written.
type Problem struct {
	Line       int    // from 1
	What, Text string // what is wrong, and the line without its ending
}

// mdBlock is one converted block and the source line it ends on.
type mdBlock struct {
	html string
	end  int
}

type mdDoc struct {
	blocks          []mdBlock
	refused, warned []Problem
	words           int    // of visible text
	title           string // the first heading's text, else the first block's
}

// mdPiece is a tag of the package's own, a link's address, or text. The last two
// are still to be escaped.
type mdPiece struct{ tag, href, text string }

// mdHidden stands for a comment, or one line's part of it. NUL can't be in the
// source by then. It counts as punctuation, as the comment's ends do.
const (
	mdHidden     = 0
	mdHiddenText = "\x00"
)

type mdParser struct {
	raw, lines []string // as written, and with comments hidden
	comment    []bool   // the line starts with a comment, or is inside one that does
	doc        mdDoc
	heading    string

	// The open block: a paragraph, a list or neither.
	para      []string
	paraStart int
	list      *mdList
}

type mdList struct {
	ordered bool
	mark    byte // the bullet, or what follows the number
	first   int
	items   [][]string
	starts  []int
	column  int  // where the last item's text starts
	blank   bool // a blank line followed the last item's text
	sealed  bool // a comment followed it
	end     int
}

func (p *mdParser) add(list *[]Problem, line int, what string) {
	n := Problem{Line: line + 1, What: what, Text: p.raw[line]}
	if !slices.Contains(*list, n) {
		*list = append(*list, n)
	}
}

// refuse and warn take a line counted from 0.
func (p *mdParser) refuse(line int, what string) { p.add(&p.doc.refused, line, what) }
func (p *mdParser) warn(line int, what string)   { p.add(&p.doc.warned, line, what) }

func convertMarkdown(source string) mdDoc {
	source = strings.ToValidUTF8(strings.TrimPrefix(source, "\ufeff"), "\ufffd")
	source = strings.ReplaceAll(source, mdHiddenText, "\ufffd")
	p := &mdParser{raw: strings.Split(source, "\n")}
	for i, l := range p.raw {
		p.raw[i] = strings.TrimSuffix(l, "\r")
	}
	for i, l := range p.raw {
		if strings.Contains(l, "\r") {
			p.refuse(i, "a carriage return inside a line")
		}
	}
	p.hideComments()
	p.blocks()
	byLine := func(a, b Problem) int { return cmp.Compare(a.Line, b.Line) }
	slices.SortStableFunc(p.doc.refused, byLine)
	slices.SortStableFunc(p.doc.warned, byLine)
	if p.heading != "" {
		p.doc.title = p.heading
	}
	return p.doc
}

// mdIndent is the width of a line's leading blanks, and what follows them.
func mdIndent(line string) (int, string) {
	col := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case ' ':
			col++
		case '\t':
			col += 4 - col%4
		default:
			return col, line[i:]
		}
	}
	return col, ""
}

var (
	mdATXRe    = regexp.MustCompile(`^(#{1,6})(?:[ \t]+|$)`)
	mdATXEndRe = regexp.MustCompile(`(?:^|[ \t])#+[ \t]*$`)
	mdSetextRe = regexp.MustCompile(`^(?:=+|-+)[ \t]*$`)
	mdRuleRe   = regexp.MustCompile(`^(?:(?:\*[ \t]*){3,}|(?:-[ \t]*){3,}|(?:_[ \t]*){3,})$`)
	mdFenceRe  = regexp.MustCompile("^(?:(```+)[^`]*|(~~~+).*)$")
	mdMarkerRe = regexp.MustCompile(`^([-+*]|[0-9]{1,9}[.)])([ \t]+|$)`)
	mdTaskRe   = regexp.MustCompile(`^\[[ \txX]\](?:[ \t]|$)`)
	mdDelimRe  = regexp.MustCompile(`^:?-+:?$`)
	mdFootRe   = regexp.MustCompile(`^\[\^(?:\\.|[^\[\]\\])+\]:`)
	mdDefRe    = regexp.MustCompile(`^\[(?:\\.|[^\[\]\\])+\]:[ \t]*\n?[ \t]*(?:<[^<>\n]*>|[^ \t\n<][^ \t\n]*)(?:[ \t]*(?:\n|$)|[ \t\n]+(?:"[^"]*"|'[^']*'|\([^()]*\))[ \t]*(?:\n|$))`)
)

// mdFence is the fence that opens a code block on this line, or "".
func mdFence(line string) string {
	ind, rest := mdIndent(line)
	if m := mdFenceRe.FindStringSubmatch(rest); m != nil && ind < 4 {
		return m[1] + m[2]
	}
	return ""
}

func mdFenceCloses(line, fence string) bool {
	ind, rest := mdIndent(line)
	rest = strings.TrimRight(rest, " \t")
	return ind < 4 && strings.HasPrefix(rest, fence) && strings.Trim(rest, fence[:1]) == ""
}

type mdItem struct {
	ordered  bool
	mark     byte
	number   int
	column   int // where its text starts
	text     string
	indented bool // its text is a code block
}

// mdMarker reads rest, which is indented by ind, as a list item's first line.
func mdMarker(ind int, rest string) (mdItem, bool) {
	m := mdMarkerRe.FindStringSubmatch(rest)
	if m == nil {
		return mdItem{}, false
	}
	it := mdItem{mark: m[1][len(m[1])-1], text: rest[len(m[0]):]}
	if len(m[1]) > 1 || m[1][0] >= '0' && m[1][0] <= '9' {
		it.ordered = true
		it.number, _ = strconv.Atoi(m[1][:len(m[1])-1])
	}
	width := 0
	for _, c := range m[2] {
		if c == '\t' {
			width += 4 - (ind+len(m[1])+width)%4
		} else {
			width++
		}
	}
	if width > 4 && it.text != "" {
		it.indented, width = true, 1
	}
	if it.text == "" {
		width = 1
	}
	it.column = ind + len(m[1]) + width
	return it, true
}

// interrupts says whether the item can end a paragraph it follows.
func (it mdItem) interrupts() bool { return it.text != "" && (!it.ordered || it.number == 1) }

// mdStartsBlock says whether a line ends a paragraph before it.
func mdStartsBlock(line string) bool {
	ind, rest := mdIndent(line)
	if rest == "" {
		return true
	}
	if ind > 3 {
		return false
	}
	it, ok := mdMarker(ind, rest)
	return ok && it.interrupts() || mdATXRe.MatchString(rest) || mdRuleRe.MatchString(rest) ||
		mdSetextRe.MatchString(rest) || mdFence(line) != "" || rest[0] == '>' || rest[0] == '|'
}

// hideComments replaces each comment with mdHidden, keeping the lines.
func (p *mdParser) hideComments() {
	p.lines = slices.Clone(p.raw)
	p.comment = make([]bool, len(p.raw))
	fence := ""
	textAfter := func(i int) {
		if p.comment[i] && strings.Trim(p.lines[i], " \t"+mdHiddenText) != "" {
			p.refuse(i, "text after a comment that starts its line")
		}
	}
	for i := 0; i < len(p.lines); i++ {
		if fence != "" {
			if mdFenceCloses(p.lines[i], fence) {
				fence = ""
			}
			continue
		}
		if fence = mdFence(p.lines[i]); fence != "" {
			continue
		}
		ind, rest := mdIndent(p.lines[i])
		// Indented text under other text only continues it.
		block := strings.HasPrefix(rest, "<!--") &&
			(ind < 4 || i == 0 || strings.Trim(p.raw[i-1], " \t") == "")
		p.comment[i] = block
		for at := 0; at < len(p.lines[i]); {
			l := p.lines[i]
			switch {
			case l[at] == '\\':
				at += 2
			case l[at] == '`':
				at = p.skipCode(i, at)
			case strings.HasPrefix(l[at:], "<!--"):
				end, col := p.commentEnd(i, at)
				if end < 0 {
					p.refuse(i, "a comment that is never closed")
					at += 4
					continue
				}
				if end == i {
					p.lines[i] = l[:at] + mdHiddenText + l[col:]
					at++
					continue
				}
				if !block && !p.fitsParagraph(i, end) {
					p.refuse(i, "a comment that starts mid-line and runs past its paragraph")
				}
				p.lines[i] = l[:at] + mdHiddenText
				for k := i + 1; k < end; k++ {
					p.lines[k], p.comment[k] = mdHiddenText, block
				}
				p.lines[end], p.comment[end] = mdHiddenText+p.lines[end][col:], block
				textAfter(i) // the loop is about to leave this line
				i, at = end, 1
			default:
				at++
			}
		}
		textAfter(i)
	}
}

// commentEnd finds the "-->" of the comment opened at column at of line i.
func (p *mdParser) commentEnd(i, at int) (line, col int) {
	from := at + 2 // "<!-->" is a whole comment
	for k := i; k < len(p.lines); k++ {
		if n := strings.Index(p.lines[k][from:], "-->"); n >= 0 {
			return k, from + n + 3
		}
		from = 0
	}
	return -1, 0
}

func (p *mdParser) fitsParagraph(first, last int) bool {
	ind, rest := mdIndent(p.raw[first])
	if ind < 4 && (mdATXRe.MatchString(rest) || strings.HasPrefix(rest, "|")) {
		return false
	}
	// A list marker ends a list item's text even where it wouldn't end a
	// paragraph, and a delimiter row starts a table.
	return !slices.ContainsFunc(p.raw[first+1:last+1], func(l string) bool {
		ind, rest := mdIndent(l)
		_, item := mdMarker(ind, rest)
		return item || ind < 4 && strings.HasPrefix(rest, "<") || mdStartsBlock(l) || mdDelim(l) != nil
	})
}

// skipCode passes a code span or a lone run of backticks at column at, so a
// comment opener inside code isn't one. A span over several lines is refused
// here, because hiding a comment could hide its end.
func (p *mdParser) skipCode(i, at int) int {
	n := mdRun(p.lines[i], at)
	if end := mdCodeEnd(p.lines[i], at+n, n); end >= 0 {
		return end
	}
	for k := i + 1; k < len(p.lines) && !mdStartsBlock(p.lines[k]); k++ {
		if mdCodeEnd(p.lines[k], 0, n) >= 0 {
			if strings.Contains(strings.Join(p.lines[i:k+1], ""), "<!--") {
				p.refuse(i, "a code span")
			}
			break
		}
	}
	return at + n
}

// mdRun counts the bytes equal to s[at] from at.
func mdRun(s string, at int) int {
	n := 1
	for at+n < len(s) && s[at+n] == s[at] {
		n++
	}
	return n
}

// mdCodeEnd is the index after the next run of exactly n backticks, or -1.
func mdCodeEnd(s string, from, n int) int {
	for i := from; i < len(s); i++ {
		if s[i] == '`' {
			m := mdRun(s, i)
			if m == n {
				return i + m
			}
			i += m - 1
		}
	}
	return -1
}

func (p *mdParser) blocks() {
	fence, quoted := "", false
	for i := 0; i < len(p.lines); i++ {
		line := p.lines[i]
		if fence != "" {
			if mdFenceCloses(line, fence) {
				fence = ""
			}
			continue
		}
		ind, rest := mdIndent(line)
		wasQuoted := quoted
		quoted = false
		if p.comment[i] {
			switch l := p.list; {
			case l != nil && ind >= l.column:
				l.sealed = true
			case ind < 4:
				p.flush()
			case p.para != nil || l != nil && !l.blank:
				p.text(i, rest)
			default:
				p.flush()
				p.refuse(i, "a code block")
			}
			continue
		}
		if rest == "" {
			p.flushPara()
			if p.list != nil {
				p.list.blank = true
			}
			continue
		}
		if l := p.list; l != nil {
			if p.inList(i, ind, rest) {
				continue
			}
			p.flush()
		}
		if ind > 3 {
			if p.para == nil {
				p.refuse(i, "a code block")
			} else {
				p.text(i, rest)
			}
			continue
		}
		switch {
		case mdFence(line) != "":
			p.flush()
			fence = mdFence(line)
			p.refuse(i, "a code block")
		case rest[0] == '>':
			p.flush()
			if !wasQuoted {
				p.refuse(i, "a quote")
			}
			quoted = true
		case mdATXRe.MatchString(rest):
			p.flush()
			p.addHeading(i, rest)
		case p.para != nil && mdSetextRe.MatchString(rest):
			p.refuse(i, "an underlined heading")
			p.flush()
		case mdRuleRe.MatchString(rest):
			p.flush()
			p.refuse(i, "a rule")
		case p.tableStarts(i):
			p.flush()
			i = p.table(i) - 1
		default:
			it, ok := mdMarker(ind, rest)
			if ok && (p.para == nil || it.interrupts()) {
				p.flush()
				p.list = &mdList{ordered: it.ordered, mark: it.mark, first: it.number}
				p.item(i, it)
				continue
			}
			p.text(i, rest)
		}
	}
	p.flush()
}

// text adds a line to the open paragraph or list item.
func (p *mdParser) text(i int, rest string) {
	// A preview may make a table of the line above.
	if (p.para != nil || p.list != nil) && mdDelim(rest) != nil {
		p.refuse(i, "a table delimiter row inside other text")
	}
	if p.list != nil {
		last := len(p.list.items) - 1
		p.list.items[last] = append(p.list.items[last], rest)
		p.list.end = i
		return
	}
	if p.para == nil {
		p.paraStart = i
	}
	p.para = append(p.para, rest)
}

// inList takes a line that belongs to the open list, and says whether it did.
func (p *mdParser) inList(i, ind int, rest string) bool {
	l := p.list
	inside := ind >= l.column
	after := l.blank || l.sealed
	it, ok := mdMarker(ind, rest)
	rule := mdRuleRe.MatchString(rest)
	if ok && !rule && inside && (after || it.interrupts()) {
		p.refuse(i, "a nested list")
		l.end = i
		return true
	}
	if ok && !rule && !inside && ind < 4 {
		if it.ordered != l.ordered || it.mark != l.mark {
			p.flush()
			p.list = &mdList{ordered: it.ordered, mark: it.mark, first: it.number}
		}
		p.item(i, it)
		return true
	}
	table := p.tableStarts(i)
	block := ind < 4 && (mdATXRe.MatchString(rest) || rule || rest[0] == '>' || mdFence(p.lines[i]) != "")
	switch {
	case inside && mdSetextRe.MatchString(rest) && !after:
		p.refuse(i, "an underlined heading")
	case inside && after:
		p.refuse(i, "a list item with several paragraphs")
	case inside && (table || mdStartsBlock(rest) && (!ok || rule)):
		p.refuse(i, "a block inside a list item")
	case table && !after:
		p.refuse(i, "a table straight after a list item, with no blank line")
	case after || block:
		return false
	default:
		p.text(i, rest)
		return true
	}
	l.end = i
	return true
}

func (p *mdParser) item(i int, it mdItem) {
	l := p.list
	l.column, l.blank, l.sealed, l.end = it.column, false, false, i
	l.items = append(l.items, []string{it.text})
	l.starts = append(l.starts, i)
	_, nested := mdMarker(0, it.text)
	switch {
	case it.indented:
		p.refuse(i, "a code block")
	case strings.Trim(it.text, " \t"+mdHiddenText) == "":
		p.refuse(i, "an empty list item")
	case it.text[0] == mdHidden:
		p.refuse(i, "text after a comment that starts its line")
	case mdTaskRe.MatchString(it.text):
		p.refuse(i, "a task list")
	case nested && !mdRuleRe.MatchString(it.text):
		p.refuse(i, "a nested list")
	case mdATXRe.MatchString(it.text) || mdRuleRe.MatchString(it.text) || it.text[0] == '>' ||
		mdFence(it.text) != "" || it.text[0] == '|' && i+1 < len(p.lines) && mdDelim(p.lines[i+1]) != nil:
		p.refuse(i, "a block inside a list item")
	}
}

func (p *mdParser) addHeading(i int, rest string) {
	m := mdATXRe.FindStringSubmatch(rest)
	text := strings.Trim(mdATXEndRe.ReplaceAllString(rest[len(m[0]):], ""), " \t")
	pieces := p.inline(text, i)
	tag := "h" + strconv.Itoa(len(m[1]))
	plain := p.count(pieces)
	if p.heading == "" {
		p.heading = plain
	}
	p.block(i, plain, mdWrap(tag, pieces))
}

func (p *mdParser) flush() {
	p.flushPara()
	l := p.list
	if l == nil {
		return
	}
	p.list = nil
	tag, open := "ul", "<ul>\n"
	if l.ordered {
		tag, open = "ol", "<ol>\n"
		if l.first != 1 {
			open = `<ol start="` + strconv.Itoa(l.first) + `">` + "\n"
		}
	}
	out := []mdPiece{{tag: open}}
	var plain []string
	for k, lines := range l.items {
		pieces := p.paragraph(lines, l.starts[k])
		plain = append(plain, p.count(pieces))
		out = append(out, mdWrap("li", pieces)...)
	}
	p.block(l.end, strings.Join(plain, " "), append(out, mdPiece{tag: "</" + tag + ">\n"}))
}

func (p *mdParser) flushPara() {
	if p.para == nil {
		return
	}
	lines, start := p.para, p.paraStart
	p.para = nil
	pieces := p.paragraph(lines, start)
	p.block(start+len(lines)-1, p.count(pieces), mdWrap("p", pieces))
}

// paragraph converts the text of a paragraph or list item, whose first line is
// line start.
func (p *mdParser) paragraph(lines []string, start int) []mdPiece {
	for k, l := range lines[:len(lines)-1] {
		slashes := len(l) - len(strings.TrimRight(l, `\`))
		if strings.HasSuffix(l, "  ") || slashes%2 == 1 {
			p.refuse(start+k, "a hard line break")
		}
	}
	trimmed := make([]string, len(lines))
	for k, l := range lines {
		trimmed[k] = strings.TrimRight(l, " \t")
		// A footnote definition can interrupt a paragraph. The first line is
		// checked below.
		if k > 0 && mdFootRe.MatchString(l) {
			p.refuse(start+k, "a footnote")
		}
	}
	text := strings.Join(trimmed, "\n")
	if mdDefRe.MatchString(text) {
		if strings.HasPrefix(text, "[^") {
			p.refuse(start, "a footnote")
		} else {
			p.refuse(start, "a reference link definition")
		}
	} else if strings.HasPrefix(text, "[^") && strings.Contains(text, "]:") {
		p.refuse(start, "a footnote")
	}
	return p.inline(text, start)
}

// count adds the words of a run of text, and returns it on one line.
func (p *mdParser) count(pieces []mdPiece) string {
	var b strings.Builder
	for _, x := range pieces {
		b.WriteString(x.text)
	}
	words := strings.Fields(b.String())
	p.doc.words += len(words)
	return strings.Join(words, " ")
}

func mdWrap(tag string, pieces []mdPiece) []mdPiece {
	out := append([]mdPiece{{tag: "<" + tag + ">"}}, pieces...)
	return append(out, mdPiece{tag: "</" + tag + ">\n"})
}

// block writes out a block. It is the one place text is escaped.
func (p *mdParser) block(end int, plain string, pieces []mdPiece) {
	var b strings.Builder
	for _, x := range pieces {
		b.WriteString(x.tag)
		if x.href != "" {
			b.WriteString(`<a href="` + html.EscapeString(x.href) + `">`)
		}
		b.WriteString(html.EscapeString(x.text))
	}
	if p.doc.title == "" {
		p.doc.title = plain
	}
	p.doc.blocks = append(p.doc.blocks, mdBlock{html: b.String(), end: end + 1})
}

// mdCells splits a row on its unescaped pipes, and says whether it has both
// outer pipes. odd is set for "\\|", which previews read differently.
func mdCells(line string) (cells []string, outer, odd bool) {
	s := strings.Trim(line, " \t")
	from, slashes := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			slashes++
			continue
		case '|':
			odd = odd || slashes > 0 && slashes%2 == 0
			if slashes%2 == 0 {
				cells = append(cells, s[from:i])
				from = i + 1
			}
		}
		slashes = 0
	}
	cells = append(cells, s[from:])
	lead := len(cells) > 1 && cells[0] == ""
	if lead {
		cells = cells[1:]
	}
	trail := len(cells) > 1 && cells[len(cells)-1] == ""
	if trail {
		cells = cells[:len(cells)-1]
	}
	for i := range cells {
		cells[i] = strings.Trim(cells[i], " \t")
	}
	return cells, lead && trail, odd
}

// mdDelim is the alignment of each column if line is a table's delimiter row.
func mdDelim(line string) []string {
	ind, rest := mdIndent(line)
	if ind > 3 || !strings.ContainsAny(rest, "|:") {
		return nil
	}
	cells, _, _ := mdCells(rest)
	align := make([]string, len(cells))
	for i, c := range cells {
		if !mdDelimRe.MatchString(c) {
			return nil
		}
		switch left, right := c[0] == ':', c[len(c)-1] == ':'; {
		case left && right:
			align[i] = "center"
		case left:
			align[i] = "left"
		case right:
			align[i] = "right"
		}
	}
	return align
}

func (p *mdParser) tableStarts(i int) bool {
	if i+1 >= len(p.lines) || p.comment[i+1] || mdDelim(p.lines[i+1]) == nil {
		return false
	}
	ind, rest := mdIndent(p.lines[i])
	_, item := mdMarker(ind, rest)
	return ind < 4 && rest != "" && !item && !mdATXRe.MatchString(rest)
}

// table converts the table that starts at line i, and returns the line after it.
func (p *mdParser) table(i int) int {
	align := mdDelim(p.lines[i+1])
	var out []mdPiece
	var plain []string
	row := func(k int, tag string) {
		cells, outer, odd := mdCells(p.lines[k])
		switch {
		case !outer:
			p.refuse(k, "a table row without outer pipes")
		case odd:
			p.refuse(k, `a table cell with \\ before a pipe`)
		case len(cells) != len(align):
			p.refuse(k, "a table row with the wrong number of cells")
		}
		out = append(out, mdPiece{tag: "<tr>"})
		for c, cell := range cells[:min(len(cells), len(align))] {
			open := "<" + tag + ">"
			if align[c] != "" {
				open = "<" + tag + ` style="text-align:` + align[c] + `">`
			}
			pieces := p.inline(cell, k)
			plain = append(plain, p.count(pieces))
			out = append(append(append(out, mdPiece{tag: open}), pieces...), mdPiece{tag: "</" + tag + ">"})
		}
		out = append(out, mdPiece{tag: "</tr>\n"})
	}
	out = append(out, mdPiece{tag: "<table>\n<thead>\n"})
	row(i, "th")
	out = append(out, mdPiece{tag: "</thead>\n"})
	if _, outer, _ := mdCells(p.lines[i+1]); !outer {
		p.refuse(i+1, "a table row without outer pipes")
	} else if cells, _, _ := mdCells(p.lines[i]); len(cells) != len(align) {
		p.refuse(i+1, "a table row with the wrong number of cells")
	}
	k := i + 2
	for ; k < len(p.lines) && !p.comment[k]; k++ {
		ind, rest := mdIndent(p.lines[k])
		if rest == "" || ind < 4 && rest[0] != '|' && mdStartsBlock(p.lines[k]) {
			break
		}
		if k == i+2 {
			out = append(out, mdPiece{tag: "<tbody>\n"})
		}
		row(k, "td")
	}
	if k > i+2 {
		out = append(out, mdPiece{tag: "</tbody>\n"})
	}
	words := strings.Join(strings.Fields(strings.Join(plain, " ")), " ")
	p.block(k-1, words, append(out, mdPiece{tag: "</table>\n"}))
	return k
}

var (
	mdAutoRe   = regexp.MustCompile("^<(?:[A-Za-z][A-Za-z0-9+.-]{1,31}:[^<>\x00-\x20]*|[A-Za-z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?)>")
	mdTagRe    = regexp.MustCompile(`^(?:<[A-Za-z][A-Za-z0-9-]*(?:[ \t\n]+[A-Za-z_:][A-Za-z0-9_.:-]*(?:[ \t\n]*=[ \t\n]*(?:[^ \t\n"'=<>\x60]+|'[^']*'|"[^"]*"))?)*[ \t\n]*/?>|</[A-Za-z][A-Za-z0-9-]*[ \t\n]*>|<\?(?s:.*?)\?>|<![A-Za-z][^>]*>|<!\[CDATA\[(?s:.*?)\]\]>)`)
	mdEntityRe = regexp.MustCompile(`&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{1,31});`)
)

// mdNode is a piece of inline text, or a run of *, _ or ~ that may pair up.
type mdNode struct {
	pieces        []mdPiece
	delim         byte
	left, total   int // delimiters unused, and in the run
	line          int
	opens, closes bool
	before, after []mdPiece // close and open tags
}

type mdBracket struct {
	node          int
	image, active bool
}

func mdPunct(r rune) bool { return r == mdHidden || unicode.IsPunct(r) || unicode.IsSymbol(r) }

// mdDelimiter reads the run of n delimiters at i, by CommonMark's flanking rules.
func mdDelimiter(s string, i, n int) *mdNode {
	before, after := '\n', '\n'
	if i > 0 {
		before, _ = utf8.DecodeLastRuneInString(s[:i])
	}
	if i+n < len(s) {
		after, _ = utf8.DecodeRuneInString(s[i+n:])
	}
	left := !unicode.IsSpace(after) && (!mdPunct(after) || unicode.IsSpace(before) || mdPunct(before))
	right := !unicode.IsSpace(before) && (!mdPunct(before) || unicode.IsSpace(after) || mdPunct(after))
	d := &mdNode{delim: s[i], left: n, total: n, opens: left, closes: right}
	if s[i] == '_' {
		d.opens = left && (!right || mdPunct(before))
		d.closes = right && (!left || mdPunct(after))
	}
	return d
}

// emphasis pairs the delimiters as CommonMark does. Only ** becomes a tag.
func (p *mdParser) emphasis(nodes []*mdNode) {
	for i, c := range nodes {
		for c.delim != 0 && c.closes && c.left > 0 {
			j := i - 1
			for ; j >= 0; j-- {
				o := nodes[j]
				if o.delim != c.delim || !o.opens || o.left == 0 {
					continue
				}
				// Previews disagree on runs of ~ of unequal length, so
				// any pair is refused.
				if c.delim == '~' {
					break
				} else if !((o.closes || c.opens) && (o.total+c.total)%3 == 0 && (o.total%3 != 0 || c.total%3 != 0)) {
					break
				}
			}
			if j < 0 {
				break
			}
			o := nodes[j]
			use := min(2, o.left, c.left)
			switch {
			case c.delim == '~':
				use = 0 // refused, so both runs may stay as they are
				c.closes = false
				p.refuse(o.line, "struck-through text")
			case c.delim == '_' && use == 2:
				p.refuse(o.line, "bold with underscores (use **)")
			case use == 1:
				p.refuse(o.line, "italics")
			default:
				o.after = append([]mdPiece{{tag: "<strong>"}}, o.after...)
				c.before = append(c.before, mdPiece{tag: "</strong>"})
			}
			o.left -= use
			c.left -= use
			// What lies between can no longer pair.
			for _, x := range nodes[j+1 : i] {
				x.opens, x.closes = false, false
			}
		}
	}
}

// inline converts the inline markdown of s, which starts on line start.
func (p *mdParser) inline(s string, start int) []mdPiece {
	var nodes []*mdNode
	var brackets []mdBracket
	var text strings.Builder
	line, counted := start, 0
	flush := func() {
		if text.Len() > 0 {
			nodes = append(nodes, &mdNode{pieces: []mdPiece{{text: text.String()}}})
			text.Reset()
		}
	}
	add := func(n *mdNode) {
		flush()
		n.line = line
		nodes = append(nodes, n)
	}
	for i := 0; i < len(s); {
		line += strings.Count(s[counted:i], "\n")
		counted = i
		n := 1 // bytes of s taken as written
		switch c := s[i]; c {
		case mdHidden:
			i++
			continue
		case '\n':
			// A line ending inside a comment goes with it.
			if i > 0 && s[i-1] == mdHidden && i+1 < len(s) && s[i+1] == mdHidden {
				i++
				continue
			}
		case '\\':
			if i+1 < len(s) && s[i+1] < utf8.RuneSelf && s[i+1] > ' ' && mdPunct(rune(s[i+1])) {
				i++
			}
		case '`':
			n = mdRun(s, i)
			if end := mdCodeEnd(s, i+n, n); end >= 0 {
				p.refuse(line, "a code span")
				n = end - i
			}
		case '<':
			if m := mdAutoRe.FindString(s[i:]); m != "" {
				p.refuse(line, "a link in angle brackets")
				n = len(m)
			} else if m := mdTagRe.FindString(s[i:]); m != "" {
				// Raw HTML is text, so no markdown inside it counts.
				text.WriteString(strings.ReplaceAll(m, mdHiddenText, ""))
				i += len(m)
				continue
			}
		case '&':
			if m := mdEntityRe.FindString(s[i:]); m != "" && mdIsEntity(m) {
				p.refuse(line, "an entity such as &nbsp;")
			}
		case '*', '_', '~':
			n = mdRun(s, i)
			if c != '~' || n <= 2 {
				add(mdDelimiter(s, i, n))
				i += n
				continue
			}
		case '!', '[':
			image := c == '!'
			if image {
				if i+1 >= len(s) || s[i+1] != '[' {
					break
				}
				n = 2
			}
			add(&mdNode{pieces: []mdPiece{{text: s[i : i+n]}}})
			brackets = append(brackets, mdBracket{node: len(nodes) - 1, image: image, active: true})
			i += n
			continue
		case ']':
			if len(brackets) == 0 {
				break
			}
			b := brackets[len(brackets)-1]
			brackets = brackets[:len(brackets)-1]
			address, end := mdTail(s, i+1)
			if !b.active || end < 0 {
				break
			}
			flush()
			open := nodes[b.node]
			p.emphasis(nodes[b.node+1:])
			for _, x := range nodes[b.node+1:] {
				x.opens, x.closes = false, false
			}
			switch href := mdHref(address); {
			case b.image:
				p.refuse(open.line, "an image")
			case href == "":
				p.warn(open.line, "a link that isn't http, https or mailto, so only its text is kept")
				open.pieces = nil
			default:
				open.pieces = []mdPiece{{href: href}}
				nodes = append(nodes, &mdNode{pieces: []mdPiece{{tag: "</a>"}}})
			}
			// A link can't hold another link.
			if !b.image {
				for k := range brackets {
					brackets[k].active = brackets[k].active && brackets[k].image
				}
			}
			i = end
			continue
		}
		text.WriteString(s[i : i+n])
		i += n
	}
	flush()
	p.emphasis(nodes)
	var out []mdPiece
	for _, x := range nodes {
		if x.delim == 0 {
			out = append(out, x.pieces...)
			continue
		}
		out = append(out, x.before...)
		out = append(out, mdPiece{text: strings.Repeat(string(x.delim), x.left)})
		out = append(out, x.after...)
	}
	return out
}

// mdTail reads "(address "title")" at i. end is -1 when there is none.
func mdTail(s string, i int) (address string, end int) {
	space := func() bool {
		from := i
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n') {
			i++
		}
		return i > from
	}
	// until moves past the next unescaped close, or fails on a stop byte.
	until := func(close byte, stop string) bool {
		for ; i < len(s); i++ {
			switch {
			case s[i] == '\\':
				i++
			case s[i] == close:
				i++
				return true
			case strings.IndexByte(stop, s[i]) >= 0:
				return false
			}
		}
		return false
	}
	if i >= len(s) || s[i] != '(' {
		return "", -1
	}
	i++
	space()
	from := i
	if i < len(s) && s[i] == '<' {
		i++
		if !until('>', "<\n") {
			return "", -1
		}
		address = s[from+1 : i-1]
	} else {
		depth := 0
	scan:
		for ; i < len(s); i++ {
			switch c := s[i]; {
			case c == '\\' && i+1 < len(s) && s[i+1] > ' ':
				i++
			case c == '(':
				depth++
			case c == ')' && depth > 0:
				depth--
			case c == ')' || c <= ' ' && c != mdHidden || c == 0x7f:
				break scan
			}
		}
		if depth != 0 {
			return "", -1
		}
		address = s[from:i]
	}
	if space() && i < len(s) {
		var ok bool
		switch s[i] {
		case '"', '\'':
			i++
			ok = until(s[i-1], "")
		case '(':
			i++
			ok = until(')', "(")
		default:
			ok = true
		}
		if !ok {
			return "", -1
		}
		space()
	}
	if i >= len(s) || s[i] != ')' {
		return "", -1
	}
	return address, i + 1
}

// mdHref is the address to link to, or "" when it mustn't be one. Only http,
// https and mailto are, with no control character or entity.
func mdHref(address string) string {
	if mdEntityRe.MatchString(address) {
		return ""
	}
	var b strings.Builder
	for i := 0; i < len(address); i++ {
		if address[i] == '\\' && i+1 < len(address) && address[i+1] < utf8.RuneSelf && mdPunct(rune(address[i+1])) && address[i+1] > ' ' {
			i++
		}
		b.WriteByte(address[i])
	}
	href := b.String()
	if strings.ContainsFunc(href, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) {
		return ""
	}
	lower := strings.ToLower(href)
	if !slices.ContainsFunc([]string{"http://", "https://", "mailto:"}, func(s string) bool { return strings.HasPrefix(lower, s) }) {
		return ""
	}
	return strings.NewReplacer(" ", "%20", `\`, "%5C").Replace(href)
}

// mdIsEntity says whether a preview decodes m. Go also decodes some names by
// their start alone, as in "&nothing;", which keeps the ";".
func mdIsEntity(m string) bool {
	d := html.UnescapeString(m)
	return d != m && (d == ";" || !strings.HasSuffix(d, ";"))
}
